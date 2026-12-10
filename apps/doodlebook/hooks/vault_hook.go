package hooks

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

var vaultSessions sync.Map

// GetVaultSession returns the per-instance isolated VaultSession keyed by DataDir.
func GetVaultSession(app core.App) *VaultSession {
	key := app.DataDir()
	if existing, ok := vaultSessions.Load(key); ok {
		return existing.(*VaultSession)
	}
	vs := NewVaultSession()
	actual, _ := vaultSessions.LoadOrStore(key, vs)
	return actual.(*VaultSession)
}

// Vault registers /api/vault endpoints and transparent workflowSecrets encryption.
func Vault(app core.App) {
	GetVaultSession(app)

	encryptHook := func(e *core.RecordEvent) error {
		vs := GetVaultSession(e.App)
		if unlocked, _ := vs.Status(); unlocked {
			if val := e.Record.GetString("value"); val != "" && !strings.HasPrefix(val, VaultCipherPrefix) {
				enc, err := vs.Encrypt(val)
				if err != nil {
					return err
				}
				e.Record.Set("value", enc)
			}
		}
		return e.Next()
	}
	app.OnRecordCreate("workflowSecrets").BindFunc(encryptHook)
	app.OnRecordUpdate("workflowSecrets").BindFunc(encryptHook)

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		g := se.Router.Group("/api/vault")

		g.GET("/status", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, e.Request.URL.Query().Get("project")), "admin") {
				return e.ForbiddenError("Admin role required.", nil)
			}
			vs := GetVaultSession(e.App)
			unlocked, auto := vs.Status()
			count, _ := e.App.CountRecords("vaultEntries")
			return e.JSON(http.StatusOK, map[string]any{
				"unlocked":     unlocked,
				"autoUnlocked": auto,
				"entryCount":   count,
			})
		})

		g.GET("/entries", func(e *core.RequestEvent) error {
			proj := e.Request.URL.Query().Get("project")
			if !HasMinRole(ResolveRequestRole(e, proj), "admin") {
				return e.ForbiddenError("Admin role required.", nil)
			}
			recs, err := e.App.FindAllRecords("vaultEntries")
			if err != nil {
				return e.InternalServerError("Failed to list vault entries", err)
			}
			out := make([]map[string]any, 0, len(recs))
			for _, r := range recs {
				if proj != "" && r.GetString("project") != "" && r.GetString("project") != proj {
					continue
				}
				out = append(out, map[string]any{
					"id": r.Id, "project": r.GetString("project"), "name": r.GetString("name"),
					"kind": r.GetString("kind"), "hasTotp": r.GetString("totpSecret") != "",
					"notes": r.GetString("notes"), "created": r.GetString("created"),
				})
			}
			return e.JSON(http.StatusOK, map[string]any{"entries": out})
		})

		g.DELETE("/entries/{id}", func(e *core.RequestEvent) error {
			rec, err := e.App.FindRecordById("vaultEntries", e.Request.PathValue("id"))
			if err != nil {
				return e.NotFoundError("Vault entry not found", err)
			}
			if !HasMinRole(ResolveRequestRole(e, rec.GetString("project")), "admin") {
				return e.ForbiddenError("Admin role required.", nil)
			}
			if err := e.App.Delete(rec); err != nil {
				return err
			}
			recordVaultAudit(e.App, "delete", rec.Id, actorID(e), "Deleted vault entry "+rec.GetString("name"))
			return e.JSON(http.StatusOK, map[string]any{"deleted": true})
		})

		g.GET("/audit", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, e.Request.URL.Query().Get("project")), "admin") {
				return e.ForbiddenError("Admin role required.", nil)
			}
			recs, err := e.App.FindRecordsByFilter("vaultAudit", "", "-created", 30, 0)
			if err != nil {
				return e.InternalServerError("Failed to load audit", err)
			}
			return e.JSON(http.StatusOK, map[string]any{"audit": recs})
		})

		g.POST("/unlock", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, ""), "owner") {
				return e.ForbiddenError("Owner role required to unlock vault.", nil)
			}
			var body struct {
				Passphrase string `json:"passphrase"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("Invalid JSON body", err)
			}
			vs := GetVaultSession(e.App)
			if err := vs.Unlock(body.Passphrase, nil); err != nil {
				return e.BadRequestError(err.Error(), nil)
			}
			recordVaultAudit(e.App, "unlock", "", actorID(e), "Vault unlocked")
			return e.JSON(http.StatusOK, map[string]any{"unlocked": true})
		})

		g.POST("/lock", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, ""), "owner") {
				return e.ForbiddenError("Owner role required to lock vault.", nil)
			}
			GetVaultSession(e.App).Lock()
			recordVaultAudit(e.App, "lock", "", actorID(e), "Vault locked")
			return e.JSON(http.StatusOK, map[string]any{"unlocked": false})
		})

		g.POST("/entries", func(e *core.RequestEvent) error {
			var body struct {
				Project    string `json:"project"`
				Name       string `json:"name"`
				Kind       string `json:"kind"`
				Secret     string `json:"secret"`
				TotpSecret string `json:"totpSecret"`
				Notes      string `json:"notes"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("Invalid JSON body", err)
			}
			if !HasMinRole(ResolveRequestRole(e, body.Project), "admin") {
				return e.ForbiddenError("Admin role required.", nil)
			}
			vs := GetVaultSession(e.App)
			if unlocked, _ := vs.Status(); !unlocked {
				return e.BadRequestError("Vault is locked; unlock first.", nil)
			}
			encSecret, err := vs.Encrypt(body.Secret)
			if err != nil {
				return e.InternalServerError("Encryption failed", err)
			}
			encTotp := ""
			if body.TotpSecret != "" {
				if encTotp, err = vs.Encrypt(body.TotpSecret); err != nil {
					return e.InternalServerError("TOTP encryption failed", err)
				}
			}
			col, err := e.App.FindCollectionByNameOrId("vaultEntries")
			if err != nil {
				return err
			}
			rec := core.NewRecord(col)
			rec.Set("project", body.Project)
			rec.Set("name", body.Name)
			rec.Set("kind", defaultString(body.Kind, "generic"))
			rec.Set("ciphertext", encSecret)
			rec.Set("totpSecret", encTotp)
			rec.Set("notes", body.Notes)
			if err := e.App.Save(rec); err != nil {
				return e.BadRequestError("Failed to save vault entry", err)
			}
			recordVaultAudit(e.App, "create", rec.Id, actorID(e), "Created vault entry "+body.Name)
			return e.JSON(http.StatusOK, map[string]any{
				"id":     rec.Id,
				"name":   body.Name,
				"kind":   rec.GetString("kind"),
				"masked": MaskSecret(body.Secret),
			})
		})

		g.GET("/entries/{id}/secret", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, ""), "owner") {
				return e.ForbiddenError("Owner role required to reveal raw secret.", nil)
			}
			rec, err := e.App.FindRecordById("vaultEntries", e.Request.PathValue("id"))
			if err != nil {
				return e.NotFoundError("Vault entry not found", err)
			}
			plain, err := GetVaultSession(e.App).Decrypt(rec.GetString("ciphertext"))
			if err != nil {
				return e.BadRequestError(err.Error(), nil)
			}
			recordVaultAudit(e.App, "read_secret", rec.Id, actorID(e), "Decrypted "+rec.GetString("name"))
			return e.JSON(http.StatusOK, map[string]any{
				"id":     rec.Id,
				"name":   rec.GetString("name"),
				"secret": plain,
			})
		})

		g.GET("/entries/{id}/totp", func(e *core.RequestEvent) error {
			rec, err := e.App.FindRecordById("vaultEntries", e.Request.PathValue("id"))
			if err != nil {
				return e.NotFoundError("Vault entry not found", err)
			}
			if !HasMinRole(ResolveRequestRole(e, rec.GetString("project")), "admin") {
				return e.ForbiddenError("Admin role required.", nil)
			}
			secret, err := GetVaultSession(e.App).Decrypt(rec.GetString("totpSecret"))
			if err != nil {
				return e.BadRequestError(err.Error(), nil)
			}
			code, remaining, err := GenerateTOTP(secret, time.Now())
			if err != nil {
				return e.BadRequestError(err.Error(), nil)
			}
			return e.JSON(http.StatusOK, map[string]any{"code": code, "remainingSeconds": remaining})
		})

		g.POST("/export", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, ""), "owner") {
				return e.ForbiddenError("Owner role required to export vault.", nil)
			}
			var body struct {
				Path string `json:"path"`
			}
			_ = e.BindBody(&body)
			target := strings.TrimSpace(body.Path)
			if target == "" {
				target = filepath.Join(e.App.DataDir(), "exported.secrets.json")
			}
			entries, _ := e.App.FindAllRecords("vaultEntries")
			vs := GetVaultSession(e.App)
			out := map[string]string{}
			for _, rec := range entries {
				if p, err := vs.Decrypt(rec.GetString("ciphertext")); err == nil {
					out[rec.GetString("name")] = p
				}
			}
			raw, _ := json.MarshalIndent(out, "", "  ")
			if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
				return err
			}
			if err := os.WriteFile(target, raw, 0o600); err != nil {
				return err
			}
			recordVaultAudit(e.App, "export", "", actorID(e), "Exported secrets to "+filepath.Base(target))
			return e.JSON(http.StatusOK, map[string]any{"exported": true, "count": len(out), "path": target})
		})

		return se.Next()
	})
}

func actorID(e *core.RequestEvent) string {
	if e.Auth != nil {
		return e.Auth.Id
	}
	return "token"
}

func recordVaultAudit(app core.App, action, entryId, actor, summary string) {
	col, err := app.FindCollectionByNameOrId("vaultAudit")
	if err != nil {
		return
	}
	rec := core.NewRecord(col)
	rec.Set("action", action)
	rec.Set("entryId", entryId)
	rec.Set("actor", actor)
	rec.Set("summary", summary)
	_ = app.Save(rec)
}

// DecryptWorkflowSecret transparently decrypts vault-encrypted strings using app's active session.
func DecryptWorkflowSecret(app core.App, raw string) string {
	if !strings.HasPrefix(raw, VaultCipherPrefix) {
		return raw
	}
	plain, err := GetVaultSession(app).Decrypt(raw)
	if err != nil {
		return raw
	}
	return plain
}
