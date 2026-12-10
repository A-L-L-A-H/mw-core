package hooks

import (
	"encoding/json"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func requireOIDCAdmin(e *core.RequestEvent, tenantID string) (*oidcCaller, error) {
	caller, err := resolveOIDCCaller(e)
	if err != nil {
		return nil, e.UnauthorizedError("Authentication required", err)
	}
	if caller.IsPBAdmin || caller.PlatformAdmin {
		return caller, nil
	}
	if tenantID != "" {
		role, err := checkOIDCMembershipOrAdmin(e.App, caller.UserID, tenantID)
		if err != nil || (role != "owner" && role != "admin") {
			return nil, e.ForbiddenError("Admin or owner role required", nil)
		}
		return caller, nil
	}
	if caller.Role != "owner" && caller.Role != "admin" {
		return nil, e.ForbiddenError("Admin or owner role required", nil)
	}
	return caller, nil
}

func handleOIDCListClients(e *core.RequestEvent) error {
	caller, err := requireOIDCAdmin(e, "")
	if err != nil {
		return err
	}
	filter := "status != 'deleted'"
	params := dbx.Params{}
	if !caller.IsPBAdmin && !caller.PlatformAdmin && caller.TenantID != "" {
		filter += " && tenantId = {:t}"
		params["t"] = caller.TenantID
	}
	recs, err := e.App.FindRecordsByFilter("oidcClients", filter, "-created", 100, 0, params)
	if err != nil {
		return e.InternalServerError("Failed to list OAuth clients", err)
	}
	return e.JSON(http.StatusOK, map[string]any{"clients": recs})
}

func handleOIDCCreateClient(e *core.RequestEvent) error {
	var body struct {
		TenantID     string   `json:"tenant_id"`
		Name         string   `json:"name"`
		RedirectURIs []string `json:"redirect_uris"`
		Scopes       []string `json:"scopes"`
		GrantTypes   []string `json:"grant_types"`
		AuthMethod   string   `json:"token_endpoint_auth_method"`
	}
	if err := e.BindBody(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		return e.BadRequestError("name is required", err)
	}
	caller, err := requireOIDCAdmin(e, body.TenantID)
	if err != nil {
		return err
	}
	tid := defaultString(body.TenantID, caller.TenantID)
	cid := newOpaqueOIDCToken("cli_", 12)
	csec := newOpaqueOIDCToken("sec_", 24)
	scopes := body.Scopes
	if len(scopes) == 0 {
		scopes = []string{"openid", "profile", "email", "tenant"}
	}
	grants := body.GrantTypes
	if len(grants) == 0 {
		grants = []string{"authorization_code", "refresh_token"}
	}
	col, err := e.App.FindCollectionByNameOrId("oidcClients")
	if err != nil {
		return err
	}
	rec := core.NewRecord(col)
	rec.Set("tenantId", tid)
	rec.Set("clientId", cid)
	rec.Set("clientSecretHash", sha256HexStr(csec))
	rec.Set("name", strings.TrimSpace(body.Name))
	rRaw, _ := json.Marshal(body.RedirectURIs)
	sRaw, _ := json.Marshal(scopes)
	gRaw, _ := json.Marshal(grants)
	rec.Set("redirectUris", string(rRaw))
	rec.Set("scopes", string(sRaw))
	rec.Set("grantTypes", string(gRaw))
	rec.Set("tokenEndpointAuthMethod", defaultString(body.AuthMethod, "client_secret_post"))
	rec.Set("status", "active")
	if err := e.App.Save(rec); err != nil {
		return e.BadRequestError("Failed to save OAuth client", err)
	}
	appendOIDCAudit(e.App, tid, caller.UserID, "oauth_client_created", "oauth_client", rec.Id, map[string]any{"client_id": cid, "name": body.Name})
	return e.JSON(http.StatusOK, map[string]any{"id": rec.Id, "client_id": cid, "client_secret": csec})
}

func handleOIDCDeleteClient(e *core.RequestEvent) error {
	rec, err := e.App.FindRecordById("oidcClients", e.Request.PathValue("id"))
	if err != nil {
		return e.NotFoundError("Client not found", err)
	}
	caller, err := requireOIDCAdmin(e, rec.GetString("tenantId"))
	if err != nil {
		return err
	}
	rec.Set("status", "deleted")
	_ = e.App.Save(rec)
	appendOIDCAudit(e.App, rec.GetString("tenantId"), caller.UserID, "oauth_client_deleted", "oauth_client", rec.Id, map[string]any{})
	return e.JSON(http.StatusOK, map[string]any{"ok": true})
}

func handleOIDCListTenants(e *core.RequestEvent) error {
	caller, err := resolveOIDCCaller(e)
	if err != nil {
		return e.UnauthorizedError("Authentication required", err)
	}
	if caller.IsPBAdmin || caller.PlatformAdmin {
		recs, _ := e.App.FindRecordsByFilter("oidcTenants", "status != 'deleted'", "-created", 100, 0, dbx.Params{})
		return e.JSON(http.StatusOK, map[string]any{"tenants": recs})
	}
	mems, _ := e.App.FindRecordsByFilter("oidcMemberships", "userId = {:u}", "", 50, 0, dbx.Params{"u": caller.UserID})
	var out []*core.Record
	for _, m := range mems {
		if t, err := e.App.FindRecordById("oidcTenants", m.GetString("tenantId")); err == nil && t.GetString("status") != "deleted" {
			out = append(out, t)
		}
	}
	return e.JSON(http.StatusOK, map[string]any{"tenants": out})
}

func handleOIDCCreateTenant(e *core.RequestEvent) error {
	caller, err := resolveOIDCCaller(e)
	if err != nil {
		return e.UnauthorizedError("Authentication required", err)
	}
	var body struct {
		Slug     string         `json:"slug"`
		Name     string         `json:"name"`
		Settings map[string]any `json:"settings"`
	}
	if err := e.BindBody(&body); err != nil || strings.TrimSpace(body.Slug) == "" || strings.TrimSpace(body.Name) == "" {
		return e.BadRequestError("slug and name are required", err)
	}
	col, _ := e.App.FindCollectionByNameOrId("oidcTenants")
	rec := core.NewRecord(col)
	rec.Set("slug", strings.TrimSpace(body.Slug))
	rec.Set("name", strings.TrimSpace(body.Name))
	rec.Set("status", "active")
	sRaw, _ := json.Marshal(body.Settings)
	rec.Set("settings", string(sRaw))
	if err := e.App.Save(rec); err != nil {
		return e.JSON(http.StatusConflict, map[string]any{"error": "TENANT_EXISTS"})
	}
	mCol, _ := e.App.FindCollectionByNameOrId("oidcMemberships")
	m := core.NewRecord(mCol)
	m.Set("tenantId", rec.Id)
	m.Set("userId", caller.UserID)
	m.Set("role", "owner")
	_ = e.App.Save(m)
	return e.JSON(http.StatusOK, rec)
}

func handleOIDCGetTenant(e *core.RequestEvent) error {
	rec, err := e.App.FindRecordById("oidcTenants", e.Request.PathValue("id"))
	if err != nil {
		return e.NotFoundError("Tenant not found", err)
	}
	if _, err := requireOIDCAdmin(e, rec.Id); err != nil {
		return err
	}
	return e.JSON(http.StatusOK, rec)
}

func handleOIDCUpdateTenant(e *core.RequestEvent) error {
	rec, err := e.App.FindRecordById("oidcTenants", e.Request.PathValue("id"))
	if err != nil {
		return e.NotFoundError("Tenant not found", err)
	}
	caller, err := requireOIDCAdmin(e, rec.Id)
	if err != nil {
		return err
	}
	var body map[string]any
	if err := e.BindBody(&body); err != nil {
		return e.BadRequestError("Invalid JSON", err)
	}
	if n, ok := body["name"].(string); ok && n != "" {
		rec.Set("name", n)
	}
	if st, ok := body["status"].(string); ok && st != "" {
		rec.Set("status", st)
	}
	_ = e.App.Save(rec)
	appendOIDCAudit(e.App, rec.Id, caller.UserID, "tenant_updated", "tenant", rec.Id, body)
	return e.JSON(http.StatusOK, rec)
}

func handleOIDCDeleteTenant(e *core.RequestEvent) error {
	rec, err := e.App.FindRecordById("oidcTenants", e.Request.PathValue("id"))
	if err != nil {
		return e.NotFoundError("Tenant not found", err)
	}
	caller, err := requireOIDCAdmin(e, rec.Id)
	if err != nil {
		return err
	}
	rec.Set("status", "deleted")
	_ = e.App.Save(rec)
	appendOIDCAudit(e.App, rec.Id, caller.UserID, "tenant_deleted", "tenant", rec.Id, map[string]any{})
	return e.JSON(http.StatusOK, map[string]any{"ok": true})
}
