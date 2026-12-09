package hooks

import (
	"encoding/json"
	"fmt"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/spf13/cast"
)

type MCPRequest struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      any            `json:"id"`
	Method  string         `json:"method"`
	Params  map[string]any `json:"params"`
}

// MCPServer registers Streamable HTTP JSON-RPC 2.0 at POST /mcp.
func MCPServer(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.POST("/mcp", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, ""), "operator") {
				return e.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			}
			var req MCPRequest
			if err := e.BindBody(&req); err != nil {
				return e.JSON(http.StatusBadRequest, mcpError(nil, -32700, "parse error"))
			}
			return e.JSON(http.StatusOK, HandleMCPRequest(e.App, req))
		})
		return se.Next()
	})
}

// HandleMCPRequest dispatches a single MCP JSON-RPC 2.0 request (used by HTTP /mcp and CLI mcp-stdio).
func HandleMCPRequest(app core.App, req MCPRequest) map[string]any {
	switch req.Method {
	case "initialize":
		return mcpResult(req.ID, map[string]any{
			"protocolVersion": "2024-11-05",
			"serverInfo":      map[string]any{"name": "doodlebook-sovereign", "version": "1.0.0"},
			"capabilities":    map[string]any{"tools": map[string]any{}},
		})
	case "tools/list":
		return mcpResult(req.ID, map[string]any{"tools": mcpToolDefinitions()})
	case "tools/call":
		name := cast.ToString(req.Params["name"])
		args, _ := req.Params["arguments"].(map[string]any)
		out, err := dispatchMCPTool(app, name, args)
		if err != nil {
			return mcpResult(req.ID, map[string]any{
				"isError": true,
				"content": []map[string]any{{"type": "text", "text": err.Error()}},
			})
		}
		raw, _ := json.Marshal(out)
		return mcpResult(req.ID, map[string]any{
			"content": []map[string]any{{"type": "text", "text": string(raw)}},
		})
	default:
		return mcpError(req.ID, -32601, fmt.Sprintf("method not found: %s", req.Method))
	}
}

func dispatchMCPTool(app core.App, name string, args map[string]any) (any, error) {
	switch name {
	case "tasks_next":
		return ListReadyAgentTasks(app, cast.ToString(args["project"]))
	case "tasks_claim":
		globs := cast.ToStringSlice(args["ownerGlobs"])
		rec, status, msg := ClaimAgentTask(app, cast.ToString(args["taskId"]), cast.ToString(args["agent"]), globs, cast.ToInt(args["ttlSeconds"]))
		if status != http.StatusOK {
			return nil, fmt.Errorf("%d: %s", status, msg)
		}
		return rec, nil
	case "tasks_complete":
		rec, status, msg := CompleteAgentTask(app, cast.ToString(args["taskId"]), cast.ToString(args["agent"]), cast.ToInt(args["verifyExit"]), cast.ToString(args["verifyOutput"]), cast.ToString(args["commitSha"]))
		if status != http.StatusOK {
			return nil, fmt.Errorf("%d: %s", status, msg)
		}
		return map[string]any{"id": rec.Id, "proofHash": rec.GetString("proofHash")}, nil
	case "brain_recall":
		return RecallAgentBrain(app, cast.ToString(args["query"]), cast.ToInt(args["limit"]))
	case "brain_record":
		return AppendAgentEpisode(app, cast.ToString(args["project"]), cast.ToString(args["taskId"]), cast.ToString(args["agent"]), defaultString(cast.ToString(args["kind"]), "fact"), cast.ToString(args["summary"]), cast.ToStringSlice(args["tags"]))
	case "ai_router_status":
		return BuildAIRouterStatus(app), nil
	case "vault_status":
		unlocked, auto := GetVaultSession(app).Status()
		count, _ := app.CountRecords("vaultEntries")
		return map[string]any{"unlocked": unlocked, "autoUnlocked": auto, "entryCount": count}, nil
	case "ai_chat":
		return ExecuteAIChat(app, cast.ToString(args["model"]), cast.ToString(args["prompt"]), cast.ToString(args["system"]))
	default:
		return nil, fmt.Errorf("unknown MCP tool: %s", name)
	}
}

func mcpToolDefinitions() []map[string]any {
	return []map[string]any{
		{"name": "tasks_next", "description": "List ready tasks with satisfied dependencies and no active lease"},
		{"name": "tasks_claim", "description": "Atomically claim a task with ownerGlobs conflict guard"},
		{"name": "tasks_complete", "description": "Complete a claimed task behind verifyExit=0 proof gate"},
		{"name": "brain_recall", "description": "Query episodic memory and 1-hop knowledge graph"},
		{"name": "brain_record", "description": "Append a Merkle-chained episodic memory entry"},
		{"name": "ai_router_status", "description": "Inspect masked AI provider and circuit-breaker health"},
		{"name": "vault_status", "description": "Check vault lock status and entry count"},
		{"name": "ai_chat", "description": "Run a chat completion via Sovereign AI Router"},
	}
}

func mcpResult(id, res any) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "result": res}
}

func mcpError(id any, code int, msg string) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": msg}}
}
