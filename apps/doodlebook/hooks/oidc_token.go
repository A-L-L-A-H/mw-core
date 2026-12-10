package hooks

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/golang-jwt/jwt/v5"
)

func handleOIDCToken(e *core.RequestEvent) error {
	vals := readRequestParams(e)
	clientID, clientSecret := extractClientCreds(e, vals)
	client, err := verifyOIDCClient(e.App, clientID, clientSecret)
	if err != nil {
		return e.UnauthorizedError("Invalid client credentials", err)
	}
	iss := resolveOIDCIssuer(e)
	aud := oidcAudience()

	switch vals["grant_type"] {
	case "authorization_code":
		return handleGrantAuthCode(e, client, vals, iss, aud)
	case "refresh_token":
		return handleGrantRefresh(e, client, vals, iss, aud)
	case "client_credentials":
		return handleGrantClientCreds(e, client, vals, iss, aud)
	default:
		return e.BadRequestError("Unsupported grant_type", nil)
	}
}

func handleGrantAuthCode(e *core.RequestEvent, client *core.Record, vals map[string]string, iss, aud string) error {
	if vals["code"] == "" || vals["code_verifier"] == "" || vals["redirect_uri"] == "" {
		return e.BadRequestError("code, code_verifier, and redirect_uri are required", nil)
	}
	ac, err := e.App.FindFirstRecordByData("oidcAuthCodes", "codeHash", sha256HexStr(vals["code"]))
	if err != nil || ac.GetBool("used") || ac.GetString("clientId") != client.GetString("clientId") || ac.GetString("redirectUri") != vals["redirect_uri"] {
		return e.BadRequestError("Invalid authorization code", nil)
	}
	if exp, err := time.Parse(time.RFC3339Nano, ac.GetString("expiresAt")); err == nil && exp.Before(time.Now().UTC()) {
		return e.BadRequestError("Expired authorization code", nil)
	}
	if !verifyPKCEChallenge(vals["code_verifier"], ac.GetString("codeChallenge"), ac.GetString("codeChallengeMethod")) {
		return e.BadRequestError("PKCE verification failed", nil)
	}
	ac.Set("used", true)
	_ = e.App.Save(ac)

	scopes := jsonStringSlice(ac, "scopes")
	return mintAndStoreTokenPair(e, client, ac.GetString("userId"), ac.GetString("tenantId"), scopes, iss, aud, true)
}

func handleGrantRefresh(e *core.RequestEvent, client *core.Record, vals map[string]string, iss, aud string) error {
	if vals["refresh_token"] == "" {
		return e.BadRequestError("refresh_token is required", nil)
	}
	oldTok, err := e.App.FindFirstRecordByData("oidcTokens", "refreshTokenHash", sha256HexStr(vals["refresh_token"]))
	if err != nil || oldTok.GetBool("revoked") || oldTok.GetString("clientId") != client.GetString("clientId") {
		return e.BadRequestError("Invalid refresh token", nil)
	}
	if exp, err := time.Parse(time.RFC3339Nano, oldTok.GetString("refreshExpiresAt")); err == nil && exp.Before(time.Now().UTC()) {
		return e.BadRequestError("Expired refresh token", nil)
	}
	oldTok.Set("revoked", true)
	_ = e.App.Save(oldTok)

	scopes := jsonStringSlice(oldTok, "scopes")
	return mintAndStoreTokenPair(e, client, oldTok.GetString("userId"), oldTok.GetString("tenantId"), scopes, iss, aud, false)
}

func handleGrantClientCreds(e *core.RequestEvent, client *core.Record, vals map[string]string, iss, aud string) error {
	if !sliceContains(jsonStringSlice(client, "grantTypes"), "client_credentials") {
		return e.BadRequestError("Client is not allowed client_credentials grant", nil)
	}
	allowed := jsonStringSlice(client, "scopes")
	req := strings.Fields(vals["scope"])
	if len(req) == 0 {
		req = allowed
	}
	var scopes []string
	for _, s := range req {
		if sliceContains(allowed, s) {
			scopes = append(scopes, s)
		}
	}
	scopeStr := strings.Join(scopes, " ")
	tok, err := signOIDCJWT(e.App, jwt.MapClaims{
		"sub": client.Id, "tid": client.GetString("tenantId"), "role": "service",
		"scope": scopeStr, "typ": "access", "client_id": client.GetString("clientId"), "m2m": true,
	}, iss, aud, oidcAccessTTL)
	if err != nil {
		return e.InternalServerError("Failed to sign token", err)
	}
	return e.JSON(http.StatusOK, map[string]any{"access_token": tok, "token_type": "Bearer", "expires_in": oidcAccessTTL, "scope": scopeStr})
}

func mintAndStoreTokenPair(e *core.RequestEvent, client *core.Record, userID, tenantID string, scopes []string, iss, aud string, withID bool) error {
	email, name, padmin := lookupUserSummary(e.App, userID)
	role, _ := checkOIDCMembershipOrAdmin(e.App, userID, tenantID)
	scopeStr := strings.Join(scopes, " ")
	cid := client.GetString("clientId")
	accTok, err := signOIDCJWT(e.App, jwt.MapClaims{
		"sub": userID, "tid": tenantID, "role": role, "email": email,
		"scope": scopeStr, "typ": "access", "client_id": cid, "padmin": padmin,
	}, iss, aud, oidcAccessTTL)
	if err != nil {
		return e.InternalServerError("Failed to sign access token", err)
	}
	rt := newOpaqueOIDCToken("rt_", 32)
	col, err := e.App.FindCollectionByNameOrId("oidcTokens")
	if err != nil {
		return err
	}
	rec := core.NewRecord(col)
	rec.Set("clientId", cid)
	rec.Set("userId", userID)
	rec.Set("tenantId", tenantID)
	rec.Set("accessTokenHash", sha256HexStr(accTok))
	rec.Set("refreshTokenHash", sha256HexStr(rt))
	sRaw, _ := json.Marshal(scopes)
	rec.Set("scopes", string(sRaw))
	rec.Set("revoked", false)
	rec.Set("accessExpiresAt", time.Now().UTC().Add(oidcAccessTTL*time.Second).Format(time.RFC3339Nano))
	rec.Set("refreshExpiresAt", time.Now().UTC().Add(oidcRefreshTTL*time.Second).Format(time.RFC3339Nano))
	if err := e.App.Save(rec); err != nil {
		return e.InternalServerError("Failed to store token", err)
	}
	appendOIDCAudit(e.App, tenantID, userID, "oauth_token_issued", "oauth_client", client.Id, map[string]any{"client_id": cid, "scopes": scopes})
	resp := map[string]any{"access_token": accTok, "token_type": "Bearer", "expires_in": oidcAccessTTL, "refresh_token": rt, "scope": scopeStr}
	if withID {
		idTok, _ := signOIDCJWT(e.App, jwt.MapClaims{"sub": userID, "tid": tenantID, "email": email, "name": name, "scope": scopeStr, "typ": "id"}, iss, cid, oidcAccessTTL)
		resp["id_token"] = idTok
	}
	return e.JSON(http.StatusOK, resp)
}

func verifyPKCEChallenge(verifier, challenge, method string) bool {
	if method == "plain" {
		return timingSafeEqualHex(sha256HexStr(verifier), sha256HexStr(challenge))
	}
	sum := sha256.Sum256([]byte(verifier))
	encoded := base64.RawURLEncoding.EncodeToString(sum[:])
	return timingSafeEqualHex(sha256HexStr(encoded), sha256HexStr(challenge))
}

func appendOIDCAudit(app core.App, tenantId, actorId, action, targetType, targetId string, metadata map[string]any) {
	col, err := app.FindCollectionByNameOrId("oidcAudit")
	if err != nil {
		return
	}
	prevHash := "genesis"
	prevRecs, err := app.FindRecordsByFilter("oidcAudit", "tenantId = {:t}", "-created", 1, 0, dbx.Params{"t": tenantId})
	if err == nil && len(prevRecs) > 0 && prevRecs[0].GetString("entryHash") != "" {
		prevHash = prevRecs[0].GetString("entryHash")
	}
	metaRaw, _ := json.Marshal(metadata)
	ts := time.Now().UTC().Format(time.RFC3339Nano)
	chainInput := strings.Join([]string{prevHash, tenantId, actorId, action, targetType, targetId, string(metaRaw), ts}, "|")
	sum := sha256.Sum256([]byte(chainInput))
	rec := core.NewRecord(col)
	rec.Set("tenantId", tenantId)
	rec.Set("actorId", actorId)
	rec.Set("action", action)
	rec.Set("targetType", targetType)
	rec.Set("targetId", targetId)
	rec.Set("metadata", string(metaRaw))
	rec.Set("prevHash", prevHash)
	rec.Set("entryHash", hex.EncodeToString(sum[:]))
	_ = app.Save(rec)
}
