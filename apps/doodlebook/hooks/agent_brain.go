package hooks

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// AgentBrain registers Merkle-chained episodic memory & knowledge graph recall endpoints.
func AgentBrain(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		g := se.Router.Group("/api/agents")

		g.POST("/episodes", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, e.Request.URL.Query().Get("project")), "operator") {
				return e.ForbiddenError("Operator role required.", nil)
			}
			var body struct {
				Project string   `json:"project"`
				TaskID  string   `json:"taskId"`
				Agent   string   `json:"agent"`
				Kind    string   `json:"kind"`
				Summary string   `json:"summary"`
				Tags    []string `json:"tags"`
			}
			if err := e.BindBody(&body); err != nil || strings.TrimSpace(body.Summary) == "" {
				return e.BadRequestError("summary is required", err)
			}
			rec, err := AppendAgentEpisode(e.App, body.Project, body.TaskID, body.Agent, defaultString(body.Kind, "fact"), body.Summary, body.Tags)
			if err != nil {
				return e.BadRequestError("Failed to record episode", err)
			}
			return e.JSON(http.StatusOK, map[string]any{"episode": rec})
		})

		g.GET("/recall", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, e.Request.URL.Query().Get("project")), "operator") {
				return e.ForbiddenError("Operator role required.", nil)
			}
			q := e.Request.URL.Query().Get("q")
			limit, _ := strconv.Atoi(e.Request.URL.Query().Get("limit"))
			res, err := RecallAgentBrain(e.App, q, limit)
			if err != nil {
				return e.InternalServerError("Recall failed", err)
			}
			return e.JSON(http.StatusOK, res)
		})

		g.POST("/edges", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, e.Request.URL.Query().Get("project")), "operator") {
				return e.ForbiddenError("Operator role required.", nil)
			}
			var body struct {
				Source   string  `json:"source"`
				Relation string  `json:"relation"`
				Target   string  `json:"target"`
				Weight   float64 `json:"weight"`
			}
			if err := e.BindBody(&body); err != nil || body.Source == "" || body.Relation == "" || body.Target == "" {
				return e.BadRequestError("source, relation, and target are required", err)
			}
			col, err := e.App.FindCollectionByNameOrId("agentKnowledgeEdges")
			if err != nil {
				return err
			}
			rec := core.NewRecord(col)
			rec.Set("source", body.Source)
			rec.Set("relation", body.Relation)
			rec.Set("target", body.Target)
			rec.Set("weight", body.Weight)
			if err := e.App.Save(rec); err != nil {
				return e.BadRequestError("Failed to save edge", err)
			}
			return e.JSON(http.StatusOK, map[string]any{"edge": rec})
		})

		return se.Next()
	})
}

// AppendAgentEpisode stores a Merkle-chained episodic memory entry.
func AppendAgentEpisode(app core.App, project, taskId, agent, kind, summary string, tags []string) (*core.Record, error) {
	col, err := app.FindCollectionByNameOrId("agentEpisodes")
	if err != nil {
		return nil, err
	}
	prevHash := "genesis"
	if latest, err := app.FindRecordsByFilter("agentEpisodes", "", "-created", 1, 0); err == nil && len(latest) > 0 {
		if h := latest[0].GetString("hash"); h != "" {
			prevHash = h
		}
	}
	sum := sha256.Sum256([]byte(prevHash + "|" + kind + "|" + summary))
	hash := hex.EncodeToString(sum[:])

	rec := core.NewRecord(col)
	rec.Set("project", project)
	rec.Set("taskId", taskId)
	rec.Set("agent", agent)
	rec.Set("kind", kind)
	rec.Set("summary", summary)
	if len(tags) > 0 {
		rawTags, _ := json.Marshal(tags)
		rec.Set("tags", string(rawTags))
	}
	rec.Set("prevHash", prevHash)
	rec.Set("hash", hash)
	if err := app.Save(rec); err != nil {
		return nil, err
	}
	return rec, nil
}

// RecallAgentBrain scores episodes and expands matching 1-hop knowledge graph edges.
func RecallAgentBrain(app core.App, query string, limit int) (map[string]any, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	terms := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	episodes, err := app.FindAllRecords("agentEpisodes")
	if err != nil {
		return nil, err
	}

	type scored struct {
		rec   *core.Record
		score int
	}
	var hits []scored
	for _, ep := range episodes {
		hay := strings.ToLower(ep.GetString("summary") + " " + ep.GetString("taskId") + " " + ep.GetString("tags"))
		score := 0
		if len(terms) == 0 {
			score = 1
		} else {
			for _, t := range terms {
				if strings.Contains(hay, t) {
					score++
				}
			}
		}
		if score > 0 {
			hits = append(hits, scored{rec: ep, score: score})
		}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	if len(hits) > limit {
		hits = hits[:limit]
	}

	epOut := make([]map[string]any, 0, len(hits))
	for _, h := range hits {
		epOut = append(epOut, map[string]any{
			"id": h.rec.Id, "taskId": h.rec.GetString("taskId"), "kind": h.rec.GetString("kind"),
			"summary": h.rec.GetString("summary"), "hash": h.rec.GetString("hash"),
			"prevHash": h.rec.GetString("prevHash"), "score": h.score,
		})
	}

	edges, _ := app.FindAllRecords("agentKnowledgeEdges")
	edgeOut := make([]map[string]any, 0)
	for _, ed := range edges {
		hay := strings.ToLower(ed.GetString("source") + " " + ed.GetString("relation") + " " + ed.GetString("target"))
		matched := len(terms) == 0
		for _, t := range terms {
			if strings.Contains(hay, t) {
				matched = true
				break
			}
		}
		if matched {
			edgeOut = append(edgeOut, map[string]any{
				"source": ed.GetString("source"), "relation": ed.GetString("relation"), "target": ed.GetString("target"),
			})
		}
	}

	return map[string]any{"episodes": epOut, "edges": edgeOut}, nil
}
