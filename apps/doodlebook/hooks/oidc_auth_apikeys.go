package hooks

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/golang-jwt/jwt/v5"
)

func handleOIDCLogin(e *core.RequestEvent) error {
	var body struct {
		Email      string `json:"email"`
		Password   string `json:"password"`
		TenantSlug string `json:"tenant_slug"`
	}
	if err := e.BindBody(&body); err != nil || body.Email == "" || body.Password == "" {
		return e.BadRequestError("email and password required", err)
	}
	u, err := e.App.FindAuthRecordByEmail("users", strings.TrimSpace(body.Email))
	if err != nil || !u.ValidatePassword(body.Password) {
		return e.UnauthorizedError("Invalid email or password", nil)
	}
	tenant, role, err := findLoginTenant(e.App, u.Id, body.TenantSlug)
	if err != nil {
		return e.ForbiddenError("No active tenant membership", err)
	}
	_, name, padmin := lookupUserSummary(e.App, u.Id)
	scopes := "tenant"
	if role == "owner" || role == "admin" {
		scopes = "admin tenant"
	}
	tok, err := signOIDCJWT(e.App, jwt.MapClaims{
		"sub": u.Id, "tid": tenant.Id, "role": role, "email": u.GetString("email"),
		"padmin": padmin, "scope": scopes, "typ": "session",
	}, resolveOIDCIssuer(e), oidcAudience(), oidcAccessTTL)
	if err != nil {
		return e.InternalServerError("Failed to sign session token", err)
	}
	return e.JSON(http.StatusOK, map[string]any{
		"access_token": tok, "token_type": "Bearer", "expires_in": oidcAccessTTL,
		"user":   map[string]any{"id": u.Id, "email": u.GetString("email"), "name": name},
		"tenant": map[string]any{"id": tenant.Id, "slug": tenant.GetString("slug"), "role": role},
	})
}

func findLoginTenant(app core.App, userID, slug string) (*core.Record, string, error) {
	if slug != "" {
		t, err := app.FindFirstRecordByData("oidcTenants", "slug", slug)
		if err != nil {
			return nil, "", err
		}
		role, err := checkOIDCMembershipOrAdmin(app, userID, t.Id)
		return t, role, err
	}
	recs, err := app.FindRecordsByFilter("oidcMemberships", "userId = {:u}", "created", 1, 0, dbx.Params{"u": userID})
	if err != nil || len(recs) == 0 {
		return nil, "", http.ErrNoCookie
	}
	t, err := app.FindRecordById("oidcTenants", recs[0].GetString("tenantId"))
	return t, recs[0].GetString("role"), err
}

func handleOIDCRegister(e *core.RequestEvent) error {
	var body struct {
		Email      string `json:"email"`
		Password   string `json:"password"`
		Name       string `json:"name"`
		TenantSlug string `json:"tenant_slug"`
		TenantName string `json:"tenant_name"`
	}
	if err := e.BindBody(&body); err != nil || body.Email == "" || len(body.Password) < 8 || body.TenantSlug == "" || body.TenantName == "" {
		return e.BadRequestError("email, password (>=8), tenant_slug, and tenant_name are required", err)
	}
	if _, err := e.App.FindAuthRecordByEmail("users", strings.TrimSpace(body.Email)); err == nil {
		return e.JSON(http.StatusConflict, map[string]any{"error": "EMAIL_EXISTS"})
	}
	if _, err := e.App.FindFirstRecordByData("oidcTenants", "slug", strings.TrimSpace(body.TenantSlug)); err == nil {
		return e.JSON(http.StatusConflict, map[string]any{"error": "TENANT_SLUG_EXISTS"})
	}
	uCol, _ := e.App.FindCollectionByNameOrId("users")
	u := core.NewRecord(uCol)
	u.SetEmail(strings.ToLower(strings.TrimSpace(body.Email)))
	u.SetPassword(body.Password)
	u.Set("name", body.Name)
	u.SetVerified(true)
	if err := e.App.Save(u); err != nil {
		return e.BadRequestError("Failed to create user", err)
	}
	tCol, _ := e.App.FindCollectionByNameOrId("oidcTenants")
	t := core.NewRecord(tCol)
	t.Set("slug", strings.TrimSpace(body.TenantSlug))
	t.Set("name", strings.TrimSpace(body.TenantName))
	t.Set("status", "active")
	t.Set("settings", "{}")
	if err := e.App.Save(t); err != nil {
		return e.BadRequestError("Failed to create tenant", err)
	}
	mCol, _ := e.App.FindCollectionByNameOrId("oidcMemberships")
	m := core.NewRecord(mCol)
	m.Set("tenantId", t.Id)
	m.Set("userId", u.Id)
	m.Set("role", "owner")
	_ = e.App.Save(m)

	tok, _ := signOIDCJWT(e.App, jwt.MapClaims{
		"sub": u.Id, "tid": t.Id, "role": "owner", "email": u.GetString("email"), "scope": "admin tenant", "typ": "session",
	}, resolveOIDCIssuer(e), oidcAudience(), oidcAccessTTL)
	return e.JSON(http.StatusOK, map[string]any{
		"access_token": tok, "token_type": "Bearer", "expires_in": oidcAccessTTL,
		"tenant": map[string]any{"id": t.Id, "slug": t.GetString("slug"), "role": "owner"},
	})
}

func handleOIDCCreateApiKey(e *core.RequestEvent) error {
	caller, err := resolveOIDCCaller(e)
	if err != nil || caller.TenantID == "" {
		return e.UnauthorizedError("Authenticated tenant session required", err)
	}
	var body struct {
		AppID         string   `json:"app_id"`
		Label         string   `json:"label"`
		Scopes        []string `json:"scopes"`
		ExpiresInDays int      `json:"expires_in_days"`
	}
	if err := e.BindBody(&body); err != nil || strings.TrimSpace(body.Label) == "" {
		return e.BadRequestError("label is required", err)
	}
	raw := newOpaqueOIDCToken("mwi_live_", 24)
	prefix := raw[:14]
	last4 := raw[len(raw)-4:]
	scopes := body.Scopes
	if len(scopes) == 0 {
		scopes = []string{"default"}
	}
	appID := defaultString(strings.TrimSpace(body.AppID), "default")
	col, err := e.App.FindCollectionByNameOrId("oidcApiKeys")
	if err != nil {
		return err
	}
	rec := core.NewRecord(col)
	rec.Set("tenantId", caller.TenantID)
	rec.Set("userId", caller.UserID)
	rec.Set("appId", appID)
	rec.Set("label", strings.TrimSpace(body.Label))
	rec.Set("prefix", prefix)
	rec.Set("keyHash", sha256HexStr(raw))
	rec.Set("last4", last4)
	sRaw, _ := json.Marshal(scopes)
	rec.Set("scopes", string(sRaw))
	rec.Set("status", "active")
	if body.ExpiresInDays > 0 {
		rec.Set("expiresAt", time.Now().UTC().Add(time.Duration(body.ExpiresInDays)*24*time.Hour).Format(time.RFC3339Nano))
	}
	if err := e.App.Save(rec); err != nil {
		return e.InternalServerError("Failed to create API key", err)
	}
	appendOIDCAudit(e.App, caller.TenantID, caller.UserID, "apikey_created", "api_key", rec.Id, map[string]any{"label": body.Label, "app_id": appID, "scopes": scopes})
	return e.JSON(http.StatusOK, map[string]any{"id": rec.Id, "key": raw, "label": body.Label, "prefix": prefix, "last4": last4, "scopes": scopes, "app_id": appID})
}

func handleOIDCListApiKeys(e *core.RequestEvent) error {
	caller, err := resolveOIDCCaller(e)
	if err != nil {
		return e.UnauthorizedError("Authentication required", err)
	}
	filter := "tenantId = {:t}"
	params := dbx.Params{"t": caller.TenantID}
	if !caller.IsPBAdmin && !caller.PlatformAdmin && caller.Role != "owner" && caller.Role != "admin" {
		filter += " && userId = {:u}"
		params["u"] = caller.UserID
	}
	recs, err := e.App.FindRecordsByFilter("oidcApiKeys", filter, "-created", 100, 0, params)
	if err != nil {
		return e.InternalServerError("Failed to list API keys", err)
	}
	return e.JSON(http.StatusOK, map[string]any{"keys": recs})
}

func handleOIDCRevokeApiKey(e *core.RequestEvent) error {
	caller, err := resolveOIDCCaller(e)
	if err != nil {
		return e.UnauthorizedError("Authentication required", err)
	}
	rec, err := e.App.FindRecordById("oidcApiKeys", e.Request.PathValue("id"))
	if err != nil || rec.GetString("status") != "active" {
		return e.NotFoundError("API key not found", err)
	}
	if !caller.IsPBAdmin && !caller.PlatformAdmin && rec.GetString("userId") != caller.UserID && caller.Role != "owner" && caller.Role != "admin" {
		return e.ForbiddenError("Cannot revoke another user's API key", nil)
	}
	rec.Set("status", "revoked")
	rec.Set("revokedAt", time.Now().UTC().Format(time.RFC3339Nano))
	_ = e.App.Save(rec)
	appendOIDCAudit(e.App, rec.GetString("tenantId"), caller.UserID, "apikey_revoked", "api_key", rec.Id, map[string]any{})
	return e.JSON(http.StatusOK, map[string]any{"ok": true})
}

func handleOIDCIntrospectApiKey(e *core.RequestEvent) error {
	var body struct {
		Token string `json:"token"`
	}
	if err := e.BindBody(&body); err != nil || body.Token == "" {
		return e.JSON(http.StatusOK, map[string]any{"active": false})
	}
	return introspectMwiKeyResponse(e, body.Token, true)
}

func introspectMwiKeyResponse(e *core.RequestEvent, token string, detailed bool) error {
	rec, err := e.App.FindFirstRecordByData("oidcApiKeys", "keyHash", sha256HexStr(token))
	if err != nil || rec.GetString("status") != "active" {
		return e.JSON(http.StatusOK, map[string]any{"active": false})
	}
	var expUnix *int64
	if rawExp := rec.GetString("expiresAt"); rawExp != "" {
		if t, err := time.Parse(time.RFC3339Nano, rawExp); err == nil {
			if t.Before(time.Now().UTC()) {
				return e.JSON(http.StatusOK, map[string]any{"active": false})
			}
			u := t.Unix()
			expUnix = &u
		}
	}
	var tSlug, tName string
	if tRec, err := e.App.FindRecordById("oidcTenants", rec.GetString("tenantId")); err == nil {
		tSlug = tRec.GetString("slug")
		tName = tRec.GetString("name")
	}
	scopes := jsonStringSlice(rec, "scopes")
	if !detailed {
		return e.JSON(http.StatusOK, map[string]any{
			"active": true, "token_type": "api_key", "sub": rec.GetString("userId"),
			"tenant_id": rec.GetString("tenantId"), "tenant_slug": tSlug, "app_id": rec.GetString("appId"),
			"scope": strings.Join(scopes, " "), "exp": expUnix,
		})
	}
	return e.JSON(http.StatusOK, map[string]any{
		"active": true, "key_id": rec.Id, "tenant_id": rec.GetString("tenantId"), "tenant_slug": tSlug,
		"tenant_name": tName, "user_id": rec.GetString("userId"), "app_id": rec.GetString("appId"),
		"label": rec.GetString("label"), "prefix": rec.GetString("prefix"), "last4": rec.GetString("last4"),
		"scopes": scopes, "expires_at": rec.GetString("expiresAt"),
	})
}
