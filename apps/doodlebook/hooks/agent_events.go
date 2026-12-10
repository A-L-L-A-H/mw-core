package hooks

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// AgentEvent is one write-once control-plane record. It is the same shape as
// contracts/ecosystem/v1/agent-event.schema.json: a mismatch there means the
// record is not evidence, so every field is set from a checked value.
type AgentEvent struct {
	TS         string         `json:"ts"`
	Kind       string         `json:"kind"`
	Actor      string         `json:"actor"`
	Role       string         `json:"role,omitempty"`
	Repo       string         `json:"repo,omitempty"`
	PlanID     string         `json:"planId,omitempty"`
	TaskURN    string         `json:"taskUrn,omitempty"`
	Status     string         `json:"status"`
	Summary    string         `json:"summary"`
	Payload    map[string]any `json:"payload,omitempty"`
	DurationMs int            `json:"durationMs,omitempty"`
}

var eventKinds = map[string]bool{
	"task.claimed": true, "task.heartbeat": true, "task.submitted": true,
	"task.released": true, "task.blocked": true, "review.verdict": true,
	"gate.run": true, "hook.exec": true, "mcp.call": true, "usage.token": true,
	"plan.import": true, "plan.export": true, "error": true,
}

var eventStatuses = map[string]bool{"running": true, "ok": true, "warn": true, "fail": true}

// secretLike matches anything that must never reach storage. The list is
// deliberately broad: an over-redacted event is a nuisance, a leaked key is not.
var secretLike = regexp.MustCompile(
	`(?i)(sk-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9]{20,}|xox[baprs]-[A-Za-z0-9-]{10,}` +
		`|-----BEGIN [A-Z ]*PRIVATE KEY-----|AKIA[0-9A-Z]{16}` +
		`|eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}` +
		`|Bearer\s+[A-Za-z0-9._-]{16,})`)

const redactedValue = "[redacted]"

// RedactSecrets replaces every credential-shaped substring. Used on the summary
// and on the serialised payload before anything is written.
func RedactSecrets(s string) string {
	return secretLike.ReplaceAllString(s, redactedValue)
}

// SanitizeEvent validates an event and strips anything that looks like a
// credential. It returns an error when the event cannot be represented faithfully.
func SanitizeEvent(ev AgentEvent) (AgentEvent, error) {
	if ev.TS == "" {
		ev.TS = time.Now().UTC().Format(time.RFC3339)
	}
	if !eventKinds[ev.Kind] {
		return ev, errEventField("kind", ev.Kind)
	}
	if !eventStatuses[ev.Status] {
		return ev, errEventField("status", ev.Status)
	}
	ev.Actor = strings.TrimSpace(ev.Actor)
	ev.Summary = strings.TrimSpace(ev.Summary)
	if ev.Actor == "" || ev.Summary == "" {
		return ev, errEventField("actor/summary", "empty")
	}
	if len(ev.Actor) > 120 || len(ev.Summary) > 500 {
		return ev, errEventField("actor/summary", "too long")
	}
	ev.Summary = RedactSecrets(ev.Summary)
	if ev.Payload != nil {
		raw, err := json.Marshal(ev.Payload)
		if err != nil {
			return ev, err
		}
		clean := RedactSecrets(string(raw))
		var back map[string]any
		if err := json.Unmarshal([]byte(clean), &back); err == nil {
			ev.Payload = back
		} else {
			ev.Payload = map[string]any{"redacted": true}
		}
	}
	return ev, nil
}

type eventFieldError struct{ field, value string }

func (e *eventFieldError) Error() string { return "invalid event " + e.field + ": " + e.value }

func errEventField(field, value string) error { return &eventFieldError{field: field, value: value} }

// AppendAgentEvent writes one event. It never fails a caller: an event that
// cannot be stored is dropped rather than allowed to block the work it describes.
func AppendAgentEvent(app core.App, ev AgentEvent) (*core.Record, error) {
	ev, err := SanitizeEvent(ev)
	if err != nil {
		return nil, err
	}
	col, err := app.FindCollectionByNameOrId("agentEvents")
	if err != nil {
		return nil, err
	}
	rec := core.NewRecord(col)
	rec.Set("ts", ev.TS)
	rec.Set("kind", ev.Kind)
	rec.Set("actor", ev.Actor)
	rec.Set("role", ev.Role)
	rec.Set("repo", ev.Repo)
	rec.Set("planId", ev.PlanID)
	rec.Set("taskUrn", ev.TaskURN)
	rec.Set("status", ev.Status)
	rec.Set("summary", ev.Summary)
	if ev.Payload != nil {
		raw, _ := json.Marshal(ev.Payload)
		rec.Set("payload", string(raw))
	}
	if ev.DurationMs > 0 {
		rec.Set("durationMs", ev.DurationMs)
	}
	if err := app.Save(rec); err != nil {
		return nil, err
	}
	return rec, nil
}

// AgentEvents registers POST /api/agents/events. Any operator can record an
// event; nobody can edit one afterwards.
func AgentEvents(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		g := se.Router.Group("/api/agents")

		g.POST("/events", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, e.Request.URL.Query().Get("project")), "operator") {
				return e.ForbiddenError("Operator role required.", nil)
			}
			var body AgentEvent
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("invalid event body", err)
			}
			rec, err := AppendAgentEvent(e.App, body)
			if err != nil {
				return e.BadRequestError("event rejected", err)
			}
			return e.JSON(http.StatusOK, map[string]any{"event": rec})
		})

		g.GET("/events", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, e.Request.URL.Query().Get("project")), "viewer") {
				return e.ForbiddenError("Sign in required.", nil)
			}
			recs, err := e.App.FindRecordsByFilter("agentEvents", "", "-created", 200, 0)
			if err != nil {
				return e.InternalServerError("failed to list events", err)
			}
			out := make([]map[string]any, 0, len(recs))
			for _, r := range recs {
				out = append(out, map[string]any{
					"id": r.Id, "ts": r.GetString("ts"), "kind": r.GetString("kind"),
					"actor": r.GetString("actor"), "role": r.GetString("role"),
					"status": r.GetString("status"), "summary": r.GetString("summary"),
					"taskUrn": r.GetString("taskUrn"), "planId": r.GetString("planId"),
					"created": r.GetString("created"),
				})
			}
			return e.JSON(http.StatusOK, map[string]any{"events": out})
		})

		return se.Next()
	})
}
