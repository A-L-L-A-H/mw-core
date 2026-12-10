package doodlebook

import (
	"encoding/json"
	"testing"

	"doodlebook/hooks"
)

// The embedded AI router HTTP surface is retired. Helper functions remain for
// workflow/MCP callers; this test proves BuildAIRouterStatus still compiles.
func TestAIRouterHelpersDisabledHTTPSurface(t *testing.T) {
	t.Parallel()

	app := setupMigratedTestApp(t)
	st, _ := json.Marshal(hooks.BuildAIRouterStatus(app))
	if len(st) == 0 {
		t.Fatal("BuildAIRouterStatus returned empty JSON")
	}
}
