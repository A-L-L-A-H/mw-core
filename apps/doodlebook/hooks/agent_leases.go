package hooks

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// AgentLeases registers 24-agent task claim, lease TTL, glob conflict check, and proof-gated completion.
func AgentLeases(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		g := se.Router.Group("/api/agents")

		g.GET("/board", func(e *core.RequestEvent) error {
			proj := e.Request.URL.Query().Get("project")
			if !HasMinRole(ResolveRequestRole(e, proj), "viewer") {
				return e.ForbiddenError("Sign in required.", nil)
			}
			all, err := e.App.FindAllRecords("tasks")
			if err != nil {
				return e.InternalServerError("Failed to query board tasks", err)
			}
			out := make([]map[string]any, 0, len(all))
			for _, r := range all {
				if proj != "" && r.GetString("project") != proj {
					continue
				}
				var globs, deps []string
				_ = r.UnmarshalJSONField("ownerGlobs", &globs)
				_ = r.UnmarshalJSONField("dependsOn", &deps)
				out = append(out, taskBoardView(r, globs, deps))
			}
			return e.JSON(http.StatusOK, map[string]any{"tasks": out})
		})

		g.GET("/next", func(e *core.RequestEvent) error {
			proj := e.Request.URL.Query().Get("project")
			if !HasMinRole(ResolveRequestRole(e, proj), "operator") {
				return e.ForbiddenError("Operator role required.", nil)
			}
			ready, err := ListReadyAgentTasks(e.App, proj)
			if err != nil {
				return e.InternalServerError("Failed to query ready tasks", err)
			}
			return e.JSON(http.StatusOK, map[string]any{"tasks": ready})
		})

		g.POST("/claim", func(e *core.RequestEvent) error {
			var body struct {
				TaskID     string   `json:"taskId"`
				Agent      string   `json:"agent"`
				OwnerGlobs []string `json:"ownerGlobs"`
				TTLSeconds int      `json:"ttlSeconds"`
			}
			if err := e.BindBody(&body); err != nil || body.TaskID == "" || body.Agent == "" {
				return e.BadRequestError("taskId and agent are required", err)
			}
			targetRec, err := e.App.FindRecordById("tasks", body.TaskID)
			if err != nil {
				return e.NotFoundError("Task not found", err)
			}
			if !HasMinRole(ResolveRequestRole(e, targetRec.GetString("project")), "operator") {
				return e.ForbiddenError("Operator role required.", nil)
			}
			rec, status, msg := ClaimAgentTask(e.App, body.TaskID, body.Agent, body.OwnerGlobs, body.TTLSeconds)
			if status != http.StatusOK {
				return e.JSON(status, map[string]any{"error": msg})
			}
			return e.JSON(http.StatusOK, map[string]any{"task": rec})
		})

		g.POST("/heartbeat", func(e *core.RequestEvent) error {
			var body struct {
				TaskID     string `json:"taskId"`
				Agent      string `json:"agent"`
				TTLSeconds int    `json:"ttlSeconds"`
			}
			if err := e.BindBody(&body); err != nil || body.TaskID == "" || body.Agent == "" {
				return e.BadRequestError("taskId and agent are required", err)
			}
			rec, err := e.App.FindRecordById("tasks", body.TaskID)
			if err != nil {
				return e.NotFoundError("Task not found", err)
			}
			if !HasMinRole(ResolveRequestRole(e, rec.GetString("project")), "operator") {
				return e.ForbiddenError("Operator role required.", nil)
			}
			if rec.GetString("leasedBy") != body.Agent {
				return e.JSON(http.StatusConflict, map[string]any{"error": "lease owned by another agent"})
			}
			ttl := body.TTLSeconds
			if ttl <= 0 {
				ttl = 300
			}
			rec.Set("leaseExpiresAt", time.Now().UTC().Add(time.Duration(ttl)*time.Second).Format(time.RFC3339))
			if err := e.App.Save(rec); err != nil {
				return err
			}
			return e.JSON(http.StatusOK, map[string]any{"ok": true, "leaseExpiresAt": rec.GetString("leaseExpiresAt")})
		})

		g.POST("/release", func(e *core.RequestEvent) error {
			var body struct {
				TaskID string `json:"taskId"`
				Agent  string `json:"agent"`
				Force  bool   `json:"force"`
			}
			if err := e.BindBody(&body); err != nil || body.TaskID == "" {
				return e.BadRequestError("taskId is required", err)
			}
			rec, err := e.App.FindRecordById("tasks", body.TaskID)
			if err != nil {
				return e.NotFoundError("Task not found", err)
			}
			role := ResolveRequestRole(e, rec.GetString("project"))
			if !HasMinRole(role, "operator") {
				return e.ForbiddenError("Operator role required.", nil)
			}
			if body.Force && !HasMinRole(role, "admin") {
				return e.ForbiddenError("Admin role required to force-release.", nil)
			}
			if !body.Force && body.Agent != "" && rec.GetString("leasedBy") != "" && rec.GetString("leasedBy") != body.Agent {
				return e.JSON(http.StatusConflict, map[string]any{"error": "lease owned by another agent"})
			}
			rec.Set("leasedBy", "")
			rec.Set("leaseExpiresAt", "")
			if err := e.App.Save(rec); err != nil {
				return err
			}
			return e.JSON(http.StatusOK, map[string]any{"released": true})
		})

		g.POST("/complete", func(e *core.RequestEvent) error {
			var body struct {
				TaskID       string   `json:"taskId"`
				Agent        string   `json:"agent"`
				VerifyExit   int      `json:"verifyExit"`
				VerifyOutput string   `json:"verifyOutput"`
				CommitSHA    string   `json:"commitSha"`
				PlanID       string   `json:"planId"`
				TaskCode     string   `json:"taskCode"`
				TaskURN      string   `json:"taskUrn"`
				DiffFiles    []string `json:"diffFiles"`
			}
			if err := e.BindBody(&body); err != nil || body.TaskID == "" || body.Agent == "" {
				return e.BadRequestError("taskId and agent are required", err)
			}
			targetRec, err := e.App.FindRecordById("tasks", body.TaskID)
			if err != nil {
				return e.NotFoundError("Task not found", err)
			}
			if !HasMinRole(ResolveRequestRole(e, targetRec.GetString("project")), "operator") {
				return e.ForbiddenError("Operator role required.", nil)
			}
			proofCtx := ProofContext{
				PlanID:    body.PlanID,
				TaskCode:  body.TaskCode,
				TaskURN:   body.TaskURN,
				DiffFiles: body.DiffFiles,
			}
			rec, status, msg := CompleteAgentTaskWithProof(e.App, body.TaskID, body.Agent, body.VerifyExit, body.VerifyOutput, body.CommitSHA, proofCtx)
			if status != http.StatusOK {
				return e.JSON(status, map[string]any{"error": msg})
			}
			return e.JSON(http.StatusOK, map[string]any{"task": rec, "proofHash": rec.GetString("proofHash")})
		})

		return se.Next()
	})
}

// ListReadyAgentTasks returns tasks not done/canceled, with satisfied dependencies and no active lease.
func ListReadyAgentTasks(app core.App, projectId string) ([]map[string]any, error) {
	all, err := app.FindAllRecords("tasks")
	if err != nil {
		return nil, err
	}
	statusByID := map[string]string{}
	for _, r := range all {
		statusByID[r.Id] = r.GetString("status")
	}
	now := time.Now().UTC()
	ready := make([]map[string]any, 0)
	for _, r := range all {
		if projectId != "" && r.GetString("project") != projectId {
			continue
		}
		st := r.GetString("status")
		if st == "done" || st == "canceled" {
			continue
		}
		if hasActiveLease(r, now) {
			continue
		}
		var deps []string
		_ = r.UnmarshalJSONField("dependsOn", &deps)
		blocked := false
		for _, dep := range deps {
			if statusByID[dep] != "done" {
				blocked = true
				break
			}
		}
		if !blocked {
			var globs []string
			_ = r.UnmarshalJSONField("ownerGlobs", &globs)
			ready = append(ready, map[string]any{
				"id": r.Id, "title": r.GetString("title"), "wave": r.GetString("wave"),
				"status": st, "priority": r.GetString("priority"), "ownerGlobs": globs,
			})
		}
	}
	return ready, nil
}

// ClaimAgentTask atomically acquires a task lease while checking dependency & glob conflicts.
func ClaimAgentTask(app core.App, taskId, agent string, overrideGlobs []string, ttlSeconds int) (*core.Record, int, string) {
	if ttlSeconds <= 0 {
		ttlSeconds = 300
	}
	var claimed *core.Record
	var failStatus int
	var failMsg string

	_ = app.RunInTransaction(func(tx core.App) error {
		rec, err := tx.FindRecordById("tasks", taskId)
		if err != nil {
			failStatus, failMsg = http.StatusNotFound, "task not found"
			return err
		}
		now := time.Now().UTC()
		if hasActiveLease(rec, now) && rec.GetString("leasedBy") != agent {
			failStatus, failMsg = http.StatusConflict, "task already leased by "+rec.GetString("leasedBy")
			return fmt.Errorf("%s", failMsg)
		}
		var deps []string
		_ = rec.UnmarshalJSONField("dependsOn", &deps)
		for _, dep := range deps {
			dRec, err := tx.FindRecordById("tasks", dep)
			if err != nil || dRec.GetString("status") != "done" {
				failStatus, failMsg = http.StatusConflict, "blocked by unfinished dependency "+dep
				return fmt.Errorf("%s", failMsg)
			}
		}
		var taskGlobs []string
		_ = rec.UnmarshalJSONField("ownerGlobs", &taskGlobs)
		if len(overrideGlobs) > 0 {
			taskGlobs = overrideGlobs
		}
		if len(taskGlobs) > 0 {
			others, _ := tx.FindAllRecords("tasks")
			for _, other := range others {
				if other.Id == rec.Id || !hasActiveLease(other, now) || other.GetString("leasedBy") == agent {
					continue
				}
				var otherGlobs []string
				_ = other.UnmarshalJSONField("ownerGlobs", &otherGlobs)
				if globsOverlap(taskGlobs, otherGlobs) {
					failStatus = http.StatusConflict
					failMsg = fmt.Sprintf("ownerGlobs conflict with active lease on %s by %s", other.Id, other.GetString("leasedBy"))
					return fmt.Errorf("%s", failMsg)
				}
			}
		}

		if len(overrideGlobs) > 0 {
			rawGlobs, _ := json.Marshal(overrideGlobs)
			rec.Set("ownerGlobs", string(rawGlobs))
		}
		rec.Set("leasedBy", agent)
		rec.Set("leaseExpiresAt", now.Add(time.Duration(ttlSeconds)*time.Second).Format(time.RFC3339))
		if rec.GetString("status") == "todo" || rec.GetString("status") == "backlog" {
			rec.Set("status", "in_progress")
		}
		if err := tx.Save(rec); err != nil {
			failStatus, failMsg = http.StatusInternalServerError, err.Error()
			return err
		}
		claimed = rec
		return nil
	})
	if failStatus != 0 {
		return nil, failStatus, failMsg
	}
	return claimed, http.StatusOK, ""
}

// CompleteAgentTask enforces verifyExit == 0 proof gate and records an immutable Merkle episode.
func CompleteAgentTask(app core.App, taskId, agent string, verifyExit int, verifyOutput, commitSha string) (*core.Record, int, string) {
	return CompleteAgentTaskWithProof(app, taskId, agent, verifyExit, verifyOutput, commitSha, ProofContext{})
}

// CompleteAgentTaskWithProof is CompleteAgentTask plus the TaskOS proof export: the
// evidence file of the task is written before the task is recorded as completed, and
// an existing proof recorded with a different hash refuses the completion with 409.
func CompleteAgentTaskWithProof(app core.App, taskId, agent string, verifyExit int, verifyOutput, commitSha string, proofCtx ProofContext) (*core.Record, int, string) {
	if verifyExit != 0 {
		return nil, http.StatusBadRequest, fmt.Sprintf("proof gate rejected: verifyExit=%d (must be 0)", verifyExit)
	}
	rec, err := app.FindRecordById("tasks", taskId)
	if err != nil {
		return nil, http.StatusNotFound, "task not found"
	}
	if owner := rec.GetString("leasedBy"); owner != "" && owner != agent {
		return nil, http.StatusConflict, "task leased by another agent: " + owner
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%s", taskId, agent, commitSha, verifyOutput)))
	proofHash := hex.EncodeToString(sum[:])

	proofPath, proofCreated, proofErr := WriteTaskProof(rec, agent, verifyExit, commitSha, proofHash, proofCtx)
	if errors.Is(proofErr, ErrProofConflict) {
		return nil, http.StatusConflict, "proof refused: " + proofErr.Error()
	}
	if proofErr != nil {
		return nil, http.StatusInternalServerError, "proof export failed: " + proofErr.Error()
	}

	rec.Set("status", "done")
	rec.Set("leasedBy", "")
	rec.Set("leaseExpiresAt", "")
	rec.Set("proofHash", proofHash)
	if commitSha != "" {
		rec.Set("commitRef", commitSha)
	}
	if verifyOutput != "" {
		if len(verifyOutput) > 3900 {
			verifyOutput = verifyOutput[:3900]
		}
		rec.Set("verifySummary", verifyOutput)
	}
	if err := app.Save(rec); err != nil {
		if proofCreated {
			RemoveTaskProof(proofPath)
		}
		return nil, http.StatusInternalServerError, err.Error()
	}
	// An idempotent replay of an already recorded proof does not chain a second episode.
	if proofCreated || proofPath == "" {
		_, _ = AppendAgentEpisode(app, rec.GetString("project"), taskId, agent, "proof", "Verified completion proof "+proofHash[:12], []string{"proof", rec.GetString("wave")})
	}
	return rec, http.StatusOK, ""
}

func hasActiveLease(r *core.Record, now time.Time) bool {
	if strings.TrimSpace(r.GetString("leasedBy")) == "" {
		return false
	}
	exp := strings.TrimSpace(r.GetString("leaseExpiresAt"))
	if exp == "" {
		return true
	}
	t, err := time.Parse(time.RFC3339, exp)
	return err == nil && t.After(now)
}

func globsOverlap(a, b []string) bool {
	for _, ga := range a {
		na := strings.TrimSuffix(filepath.ToSlash(strings.TrimSpace(ga)), "/**")
		for _, gb := range b {
			nb := strings.TrimSuffix(filepath.ToSlash(strings.TrimSpace(gb)), "/**")
			if na == "" || nb == "" {
				continue
			}
			if na == nb || strings.HasPrefix(na, nb+"/") || strings.HasPrefix(nb, na+"/") {
				return true
			}
			if ok, _ := filepath.Match(na, nb); ok {
				return true
			}
			if ok, _ := filepath.Match(nb, na); ok {
				return true
			}
		}
	}
	return false
}
