package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

const (
	agentEpisodesCollectionId = "pbc_dlbk_agent_episodes"
	agentEdgesCollectionId    = "pbc_dlbk_agent_edges"
)

func init() {
	m.Register(upAgentBrain, downAgentBrain)
}

func upAgentBrain(app core.App) error {
	episodes, err := app.FindCollectionByNameOrId("agentEpisodes")
	if err != nil {
		episodes = core.NewBaseCollection("agentEpisodes", agentEpisodesCollectionId)
	}
	episodes.ListRule = stringPtr(maintainerRule)
	episodes.ViewRule = stringPtr(maintainerRule)
	episodes.CreateRule = stringPtr(maintainerRule)
	episodes.UpdateRule = nil
	episodes.DeleteRule = nil

	addFieldIfMissing(&episodes.Fields, &core.TextField{Name: "project", Max: 64})
	addFieldIfMissing(&episodes.Fields, &core.TextField{Name: "taskId", Max: 80})
	addFieldIfMissing(&episodes.Fields, &core.TextField{Name: "agent", Max: 120})
	addFieldIfMissing(&episodes.Fields, &core.SelectField{
		Name:      "kind",
		Required:  true,
		Values:    []string{"fact", "decision", "error", "proof"},
		MaxSelect: 1,
	})
	addFieldIfMissing(&episodes.Fields, &core.TextField{Name: "summary", Required: true, Max: 8000})
	addFieldIfMissing(&episodes.Fields, &core.JSONField{Name: "tags", MaxSize: 20000})
	addFieldIfMissing(&episodes.Fields, &core.TextField{Name: "prevHash", Max: 128})
	addFieldIfMissing(&episodes.Fields, &core.TextField{Name: "hash", Max: 128})
	addAutodatesIfMissing(&episodes.Fields)
	if err := app.Save(episodes); err != nil {
		return err
	}

	edges, err := app.FindCollectionByNameOrId("agentKnowledgeEdges")
	if err != nil {
		edges = core.NewBaseCollection("agentKnowledgeEdges", agentEdgesCollectionId)
	}
	edges.ListRule = stringPtr(maintainerRule)
	edges.ViewRule = stringPtr(maintainerRule)
	edges.CreateRule = stringPtr(maintainerRule)
	edges.UpdateRule = stringPtr(maintainerRule)
	edges.DeleteRule = stringPtr(maintainerRule)

	addFieldIfMissing(&edges.Fields, &core.TextField{Name: "source", Required: true, Max: 200})
	addFieldIfMissing(&edges.Fields, &core.TextField{Name: "relation", Required: true, Max: 100})
	addFieldIfMissing(&edges.Fields, &core.TextField{Name: "target", Required: true, Max: 200})
	addFieldIfMissing(&edges.Fields, &core.NumberField{Name: "weight", Min: floatPtr(0)})
	addAutodatesIfMissing(&edges.Fields)
	edges.AddIndex("idx_dlbk_agent_edges_srt", true, "source, relation, target", "")

	return app.Save(edges)
}

func downAgentBrain(app core.App) error {
	for _, name := range []string{"agentKnowledgeEdges", "agentEpisodes"} {
		if c, err := app.FindCollectionByNameOrId(name); err == nil {
			if err := app.Delete(c); err != nil {
				return err
			}
		}
	}
	return nil
}
