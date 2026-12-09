package hooks

import (
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func handleOIDCListMembers(e *core.RequestEvent) error {
	tid := e.Request.PathValue("id")
	if _, err := requireOIDCAdmin(e, tid); err != nil {
		return err
	}
	recs, err := e.App.FindRecordsByFilter("oidcMemberships", "tenantId = {:t}", "created", 200, 0, dbx.Params{"t": tid})
	if err != nil {
		return e.InternalServerError("Failed to list members", err)
	}
	out := make([]map[string]any, 0, len(recs))
	for _, r := range recs {
		email, name, _ := lookupUserSummary(e.App, r.GetString("userId"))
		out = append(out, map[string]any{
			"id": r.Id, "user_id": r.GetString("userId"), "role": r.GetString("role"),
			"email": email, "name": name, "created": r.GetString("created"),
		})
	}
	return e.JSON(http.StatusOK, map[string]any{"members": out})
}

func handleOIDCAddMember(e *core.RequestEvent) error {
	tid := e.Request.PathValue("id")
	caller, err := requireOIDCAdmin(e, tid)
	if err != nil {
		return err
	}
	var body struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := e.BindBody(&body); err != nil || body.Email == "" {
		return e.BadRequestError("email and role required", err)
	}
	u, err := e.App.FindAuthRecordByEmail("users", strings.TrimSpace(body.Email))
	if err != nil {
		return e.NotFoundError("User not found", err)
	}
	role := defaultString(body.Role, "member")
	col, _ := e.App.FindCollectionByNameOrId("oidcMemberships")
	var rec *core.Record
	if existing, err := e.App.FindRecordsByFilter("oidcMemberships", "tenantId = {:t} && userId = {:u}", "", 1, 0, dbx.Params{"t": tid, "u": u.Id}); err == nil && len(existing) > 0 {
		rec = existing[0]
	} else {
		rec = core.NewRecord(col)
		rec.Set("tenantId", tid)
		rec.Set("userId", u.Id)
		rec.Set("invitedBy", caller.UserID)
	}
	rec.Set("role", role)
	if err := e.App.Save(rec); err != nil {
		return e.BadRequestError("Failed to save membership", err)
	}
	return e.JSON(http.StatusOK, map[string]any{"id": rec.Id, "user_id": u.Id, "role": role})
}

func handleOIDCUpdateMember(e *core.RequestEvent) error {
	tid, uid := e.Request.PathValue("id"), e.Request.PathValue("userId")
	caller, err := requireOIDCAdmin(e, tid)
	if err != nil {
		return err
	}
	var body struct {
		Role string `json:"role"`
	}
	if err := e.BindBody(&body); err != nil || body.Role == "" {
		return e.BadRequestError("role required", err)
	}
	recs, err := e.App.FindRecordsByFilter("oidcMemberships", "tenantId = {:t} && userId = {:u}", "", 1, 0, dbx.Params{"t": tid, "u": uid})
	if err != nil || len(recs) == 0 {
		return e.NotFoundError("Membership not found", err)
	}
	if body.Role != "owner" {
		owners, _ := e.App.FindRecordsByFilter("oidcMemberships", "tenantId = {:t} && role = 'owner'", "", 5, 0, dbx.Params{"t": tid})
		if len(owners) == 1 && owners[0].GetString("userId") == uid {
			return e.JSON(http.StatusConflict, map[string]any{"error": "LAST_OWNER"})
		}
	}
	recs[0].Set("role", body.Role)
	_ = e.App.Save(recs[0])
	appendOIDCAudit(e.App, tid, caller.UserID, "user_role_changed", "membership", recs[0].Id, map[string]any{"user_id": uid, "role": body.Role})
	return e.JSON(http.StatusOK, recs[0])
}

func handleOIDCDeleteMember(e *core.RequestEvent) error {
	tid, uid := e.Request.PathValue("id"), e.Request.PathValue("userId")
	caller, err := requireOIDCAdmin(e, tid)
	if err != nil {
		return err
	}
	recs, err := e.App.FindRecordsByFilter("oidcMemberships", "tenantId = {:t} && userId = {:u}", "", 1, 0, dbx.Params{"t": tid, "u": uid})
	if err != nil || len(recs) == 0 {
		return e.NotFoundError("Membership not found", err)
	}
	owners, _ := e.App.FindRecordsByFilter("oidcMemberships", "tenantId = {:t} && role = 'owner'", "", 5, 0, dbx.Params{"t": tid})
	if len(owners) == 1 && owners[0].GetString("userId") == uid {
		return e.JSON(http.StatusConflict, map[string]any{"error": "LAST_OWNER"})
	}
	_ = e.App.Delete(recs[0])
	appendOIDCAudit(e.App, tid, caller.UserID, "user_removed", "membership", recs[0].Id, map[string]any{"user_id": uid})
	return e.JSON(http.StatusOK, map[string]any{"ok": true})
}

func handleOIDCTenantAudit(e *core.RequestEvent) error {
	tid := e.Request.PathValue("id")
	if _, err := requireOIDCAdmin(e, tid); err != nil {
		return err
	}
	recs, err := e.App.FindRecordsByFilter("oidcAudit", "tenantId = {:t}", "-created", 100, 0, dbx.Params{"t": tid})
	if err != nil {
		return e.InternalServerError("Failed to load audit", err)
	}
	return e.JSON(http.StatusOK, map[string]any{"entries": recs})
}

func handleOIDCListKeys(e *core.RequestEvent) error {
	if _, err := requireOIDCAdmin(e, ""); err != nil {
		return err
	}
	if _, err := ensureOIDCSigningKey(e.App); err != nil {
		return e.InternalServerError("Failed to ensure signing key", err)
	}
	recs, err := e.App.FindRecordsByFilter("oidcKeys", "", "-created", 50, 0, dbx.Params{})
	if err != nil {
		return e.InternalServerError("Failed to list signing keys", err)
	}
	out := make([]map[string]any, 0, len(recs))
	for _, r := range recs {
		out = append(out, map[string]any{
			"kid": r.GetString("kid"), "status": r.GetString("status"),
			"expires_at": r.GetString("expiresAt"), "retired_at": r.GetString("retiredAt"), "created_at": r.GetString("created"),
		})
	}
	return e.JSON(http.StatusOK, map[string]any{"keys": out})
}

func handleOIDCRotateKeys(e *core.RequestEvent) error {
	caller, err := requireOIDCAdmin(e, "")
	if err != nil {
		return err
	}
	prev, _ := ensureOIDCSigningKey(e.App)
	prevKid := ""
	if prev != nil {
		prevKid = prev.Kid
	}
	rotated, err := rotateOIDCSigningKey(e.App)
	if err != nil {
		return e.InternalServerError("Failed to rotate key", err)
	}
	appendOIDCAudit(e.App, caller.TenantID, caller.UserID, "key_rotated", "jwks_key", rotated.Kid, map[string]any{"previous_kid": prevKid, "new_kid": rotated.Kid})
	return e.JSON(http.StatusOK, map[string]any{
		"kid": rotated.Kid, "previous_kid": prevKid,
		"created_at": rotated.CreatedAt.Format("2006-01-02T15:04:05Z"),
		"expires_at": rotated.ExpiresAt.Format("2006-01-02T15:04:05Z"),
	})
}
