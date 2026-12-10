package hooks

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"os"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

var roleLevel = map[string]int{
	"guest":    0,
	"viewer":   1,
	"operator": 2,
	"admin":    3,
	"owner":    4,
}

// HasMinRole reports whether actual role meets or exceeds minRole.
func HasMinRole(actual, minRole string) bool {
	return roleLevel[actual] >= roleLevel[minRole]
}

// RolePermissions builds the UI/API capability matrix for a resolved role.
func RolePermissions(role string) map[string]bool {
	return map[string]bool{
		"canUnlockVault":       HasMinRole(role, "owner"),
		"canManageVault":       HasMinRole(role, "admin"),
		"canManageAIRouter":    HasMinRole(role, "admin"),
		"canUseAIRouter":       HasMinRole(role, "operator"),
		"canOperateAgents":     HasMinRole(role, "operator"),
		"canForceReleaseLease": HasMinRole(role, "admin"),
		"canManageMembers":     HasMinRole(role, "admin"),
		"canManageWorkflows":   HasMinRole(role, "admin"),
		"canViewWebhooks":      HasMinRole(role, "operator"),
		"canManageWebhooks":    HasMinRole(role, "admin"),
		"canManageIdentity":    HasMinRole(role, "admin"),
	}
}

func envTokenMatches(token, envName string) bool {
	expected := strings.TrimSpace(os.Getenv(envName))
	if expected == "" || token == "" {
		return false
	}
	h1 := sha256.Sum256([]byte(token))
	h2 := sha256.Sum256([]byte(expected))
	return subtle.ConstantTimeCompare(h1[:], h2[:]) == 1
}

// machineToken returns the caller's env token. `X-Doodlebook-Token` is preferred
// because PocketBase's auth middleware answers 401 to any unparsable
// `Authorization` header before a route handler runs — so a machine token sent
// as a bearer there could never reach this check.
func machineToken(e *core.RequestEvent) string {
	if token := strings.TrimSpace(e.Request.Header.Get("X-Doodlebook-Token")); token != "" {
		return token
	}
	authHeader := e.Request.Header.Get("Authorization")
	if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		return strings.TrimSpace(authHeader[7:])
	}
	return ""
}

// ResolveRequestRole computes the 4-tier RBAC role (owner > admin > operator > viewer > guest).
func ResolveRequestRole(e *core.RequestEvent, projectId string) string {
	token := machineToken(e)
	if envTokenMatches(token, "DOODLEBOOK_VAULT_ADMIN_TOKEN") {
		return "owner"
	}
	if envTokenMatches(token, "DOODLEBOOK_AGENT_TOKEN") || envTokenMatches(token, "DOODLEBOOK_AI_ROUTER_KEY") {
		return "operator"
	}
	if e.Auth == nil {
		return "guest"
	}
	if e.Auth.IsSuperuser() {
		return "owner"
	}
	if _, err := e.App.FindFirstRecordByData("maintainers", "user", e.Auth.Id); err == nil {
		return "owner"
	}

	if projectId != "" {
		recs, err := e.App.FindRecordsByFilter("projectMembers", "project = {:p} && user = {:u}", "", 1, 0, dbx.Params{"p": projectId, "u": e.Auth.Id})
		if err == nil && len(recs) > 0 {
			return recs[0].GetString("role")
		}
		return "viewer"
	}

	recs, err := e.App.FindRecordsByFilter("projectMembers", "user = {:u}", "", 50, 0, dbx.Params{"u": e.Auth.Id})
	if err == nil && len(recs) > 0 {
		best := "viewer"
		for _, r := range recs {
			cand := r.GetString("role")
			if roleLevel[cand] > roleLevel[best] {
				best = cand
			}
		}
		return best
	}
	return "viewer"
}

// RBAC registers /api/rbac endpoints for resolving caller roles and managing project members.
func RBAC(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		g := se.Router.Group("/api/rbac")

		g.GET("/me", func(e *core.RequestEvent) error {
			projectId := e.Request.URL.Query().Get("project")
			role := ResolveRequestRole(e, projectId)
			userId := ""
			if e.Auth != nil {
				userId = e.Auth.Id
			}
			return e.JSON(http.StatusOK, map[string]any{
				"authenticated": e.Auth != nil || role != "guest",
				"userId":        userId,
				"role":          role,
				"permissions":   RolePermissions(role),
			})
		})

		g.GET("/members", func(e *core.RequestEvent) error {
			projectId := e.Request.URL.Query().Get("project")
			if projectId == "" {
				return e.BadRequestError("project query param is required", nil)
			}
			if !HasMinRole(ResolveRequestRole(e, projectId), "viewer") {
				return e.ForbiddenError("Sign in required.", nil)
			}
			recs, err := e.App.FindRecordsByFilter("projectMembers", "project = {:p}", "created", 200, 0, dbx.Params{"p": projectId})
			if err != nil {
				return e.InternalServerError("Failed to load project members", err)
			}
			out := make([]map[string]any, 0, len(recs))
			for _, r := range recs {
				u, _ := e.App.FindRecordById("users", r.GetString("user"))
				username, email, name := "", "", ""
				if u != nil {
					username = u.GetString("username")
					email = u.GetString("email")
					name = u.GetString("name")
				}
				out = append(out, map[string]any{
					"id": r.Id, "project": projectId, "userId": r.GetString("user"),
					"username": username, "email": email, "name": name, "role": r.GetString("role"), "created": r.GetString("created"),
				})
			}
			return e.JSON(http.StatusOK, map[string]any{"members": out})
		})

		g.POST("/members", func(e *core.RequestEvent) error {
			var body struct {
				Project    string `json:"project"`
				Identifier string `json:"identifier"`
				Role       string `json:"role"`
			}
			if err := e.BindBody(&body); err != nil || body.Project == "" || strings.TrimSpace(body.Identifier) == "" {
				return e.BadRequestError("project, identifier, and role are required", err)
			}
			if !HasMinRole(ResolveRequestRole(e, body.Project), "admin") {
				return e.ForbiddenError("Admin role required to manage project members.", nil)
			}
			if body.Role != "admin" && body.Role != "operator" && body.Role != "viewer" {
				return e.BadRequestError("role must be admin, operator, or viewer", nil)
			}
			user, err := findUserByIdentifier(e.App, strings.TrimSpace(body.Identifier))
			if err != nil {
				return e.NotFoundError("User not found", err)
			}
			col, err := e.App.FindCollectionByNameOrId("projectMembers")
			if err != nil {
				return err
			}
			var rec *core.Record
			if existing, err := e.App.FindRecordsByFilter("projectMembers", "project = {:p} && user = {:u}", "", 1, 0, dbx.Params{"p": body.Project, "u": user.Id}); err == nil && len(existing) > 0 {
				rec = existing[0]
			} else {
				rec = core.NewRecord(col)
				rec.Set("project", body.Project)
				rec.Set("user", user.Id)
			}
			rec.Set("role", body.Role)
			if err := e.App.Save(rec); err != nil {
				return e.BadRequestError("Failed to save member role", err)
			}
			return e.JSON(http.StatusOK, map[string]any{"member": rec})
		})

		g.DELETE("/members/{id}", func(e *core.RequestEvent) error {
			rec, err := e.App.FindRecordById("projectMembers", e.Request.PathValue("id"))
			if err != nil {
				return e.NotFoundError("Member not found", err)
			}
			if !HasMinRole(ResolveRequestRole(e, rec.GetString("project")), "admin") {
				return e.ForbiddenError("Admin role required to remove member.", nil)
			}
			if err := e.App.Delete(rec); err != nil {
				return err
			}
			return e.JSON(http.StatusOK, map[string]any{"deleted": true})
		})

		return se.Next()
	})
}

func findUserByIdentifier(app core.App, ident string) (*core.Record, error) {
	if u, err := app.FindRecordById("users", ident); err == nil {
		return u, nil
	}
	if u, err := app.FindAuthRecordByEmail("users", ident); err == nil {
		return u, nil
	}
	return app.FindFirstRecordByData("users", "username", ident)
}
