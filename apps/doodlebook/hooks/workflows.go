package hooks

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/mailer"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/routine"
	"github.com/dop251/goja"
	"github.com/spf13/cast"
)

// -------------------------------------------------------------------
// Node graph types
// -------------------------------------------------------------------

type workflowNode struct {
	Id       string         `json:"id"`
	Type     string         `json:"type"`
	Label    string         `json:"label"`
	Position map[string]any `json:"position"`
	Config   map[string]any `json:"config"`
}

type workflowEdge struct {
	Id         string `json:"id"`
	Source     string `json:"source"`
	SourcePort string `json:"sourcePort"`
	Target     string `json:"target"`
}

type workflowNodeLog struct {
	NodeId     string `json:"nodeId"`
	NodeLabel  string `json:"nodeLabel"`
	Status     string `json:"status"`
	DurationMs int64  `json:"durationMs"`
	Input      any    `json:"input"`
	Output     any    `json:"output"`
	Error      string `json:"error"`
}

var templatePattern = regexp.MustCompile(`\{\{\s*\$?input\.([a-zA-Z0-9_.]+)\s*\}\}`)
var secretPattern = regexp.MustCompile(`\{\{\s*\$secrets\.([A-Z0-9_]+)\s*\}\}`)

// maxWebhookResponseSize limits how large a custom webhook response body can be.
const maxWebhookResponseSize = 1 << 20 // 1MB

// Workflows registers the workflow engine, API endpoints and event bindings.
func Workflows(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		// register cron jobs for all active schedule workflows
		syncWorkflowCronJobs(se.App)

		apiGroup := se.Router.Group("/api/workflows")

		// manual run endpoint (maintainers only)
		apiGroup.POST("/run/{workflowId}", func(e *core.RequestEvent) error {
			if !isWorkflowMaintainer(e) {
				return e.ForbiddenError("Only maintainers can run workflows.", nil)
			}

			payload := map[string]any{}
			_ = e.BindBody(&payload)

			workflow, err := e.App.FindRecordById("workflows", e.Request.PathValue("workflowId"))
			if err != nil {
				return e.NotFoundError("Missing or invalid workflow", err)
			}

			execution, err := executeWorkflow(e.App, workflow, "manual", payload)
			if err != nil {
				return e.InternalServerError("Failed to run workflow", err)
			}

			return e.JSON(200, map[string]any{"execution": execution})
		})

		// re-run endpoint (maintainers only) - replays a previous execution's input payload
		apiGroup.POST("/rerun/{executionId}", func(e *core.RequestEvent) error {
			if !isWorkflowMaintainer(e) {
				return e.ForbiddenError("Only maintainers can re-run workflows.", nil)
			}

			previous, err := e.App.FindRecordById("workflowExecutions", e.Request.PathValue("executionId"))
			if err != nil {
				return e.NotFoundError("Missing or invalid execution", err)
			}
			workflow, err := e.App.FindRecordById("workflows", previous.GetString("workflow"))
			if err != nil {
				return e.NotFoundError("Missing or invalid workflow", err)
			}

			payload := asMap(previous.Get("inputPayload"))
			execution, err := executeWorkflow(e.App, workflow, "rerun", payload)
			if err != nil {
				return e.InternalServerError("Failed to re-run workflow", err)
			}

			return e.JSON(200, map[string]any{"execution": execution})
		})

		// public webhook endpoint (optionally protected by a webhook secret).
		// note: explicit methods are used because Go's ServeMux rejects an
		// any-method pattern when a catch-all GET route is also registered.
		webhookHandler := func(e *core.RequestEvent) error {
			workflow, err := e.App.FindRecordById("workflows", e.Request.PathValue("workflowId"))
			if err != nil {
				return e.NotFoundError("Missing or invalid workflow", err)
			}
			if !workflow.GetBool("active") {
				return e.BadRequestError("The workflow is not active.", nil)
			}

			secret := workflow.GetString("webhookSecret")
			if secret != "" {
				provided := e.Request.Header.Get("X-Webhook-Secret")
				if provided == "" {
					provided = e.Request.URL.Query().Get("secret")
				}
				if provided != secret {
					return e.ForbiddenError("Invalid webhook secret.", nil)
				}
			}

			payload := map[string]any{}
			contentType := e.Request.Header.Get("Content-Type")
			if strings.Contains(contentType, "application/json") {
				_ = e.BindBody(&payload)
			}
			payload["_query"] = queryParamsMap(e.Request.URL.Query())
			payload["_headers"] = headerMap(e.Request.Header)

			execution, err := executeWorkflow(e.App, workflow, "webhook", payload)
			if err != nil {
				return e.InternalServerError("Failed to run workflow", err)
			}

			// check if a node_webhook_response node provided a custom response
			output := asMap(execution.Get("outputPayload"))
			if custom, ok := output["_webhookResponse"]; ok {
				resp := asMap(custom)
				statusCode := cast.ToInt(resp["statusCode"])
				if statusCode < 100 || statusCode > 599 {
					statusCode = 200
				}
				body := resp["body"]
				if body == nil {
					body = resp["json"]
				}
				if body == nil {
					body = map[string]any{
						"status":      execution.GetString("status"),
						"executionId": execution.Id,
					}
				}
				return e.JSON(statusCode, body)
			}

			return e.JSON(200, map[string]any{
				"status":      execution.GetString("status"),
				"executionId": execution.Id,
			})
		}
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			apiGroup.Route(method, "/webhook/{workflowId}", webhookHandler)
		}

		return se.Next()
	})

	// keep cron jobs in sync with workflow changes
	bindCronSync(app)
}

func isWorkflowMaintainer(e *core.RequestEvent) bool {
	if e.Auth == nil {
		return false
	}
	if e.Auth.IsSuperuser() {
		return true
	}
	_, err := e.App.FindFirstRecordByData("maintainers", "user", e.Auth.Id)
	return err == nil
}

func queryParamsMap(values map[string][]string) map[string]any {
	result := map[string]any{}
	for k, v := range values {
		if len(v) == 1 {
			result[k] = v[0]
		} else {
			result[k] = v
		}
	}
	return result
}

func headerMap(headers http.Header) map[string]any {
	result := map[string]any{}
	for k, v := range headers {
		if len(v) == 1 {
			result[k] = v[0]
		} else {
			result[k] = v
		}
	}
	return result
}

// -------------------------------------------------------------------
// Cron scheduling
// -------------------------------------------------------------------

func bindCronSync(app core.App) {
	onChange := func(e *core.RecordEvent) error {
		syncWorkflowCronJobs(e.App)
		return e.Next()
	}
	app.OnRecordAfterCreateSuccess("workflows").BindFunc(onChange)
	app.OnRecordAfterUpdateSuccess("workflows").BindFunc(onChange)
	app.OnRecordAfterDeleteSuccess("workflows").BindFunc(onChange)
}

func syncWorkflowCronJobs(app core.App) {
	// remove all workflow cron jobs before re-registering
	for _, job := range listWorkflowIds(app) {
		app.Cron().Remove("workflow_" + job)
	}

	records, err := app.FindAllRecords("workflows")
	if err != nil {
		app.Logger().Warn("Failed to load workflows for cron sync", "error", err)
		return
	}

	for _, wf := range records {
		if !wf.GetBool("active") || wf.GetString("triggerType") != "cron" {
			continue
		}
		expr := wf.GetString("cronExpr")
		if expr == "" {
			continue
		}
		workflowId := wf.Id
		if err := app.Cron().Add("workflow_"+workflowId, expr, func() {
			routine.FireAndForget(func() {
				latest, err := app.FindRecordById("workflows", workflowId)
				if err != nil || !latest.GetBool("active") || latest.GetString("triggerType") != "cron" {
					return
				}
				if _, err := executeWorkflow(app, latest, "cron", map[string]any{
					"workflowId":  workflowId,
					"project":     latest.GetString("project"),
					"scheduledAt": time.Now().UTC().Format(time.RFC3339),
				}); err != nil {
					app.Logger().Warn("Scheduled workflow execution failed", "workflow", workflowId, "error", err)
				}
			})
		}); err != nil {
			app.Logger().Warn("Failed to register workflow cron job", "workflow", workflowId, "error", err)
		}
	}
}

func listWorkflowIds(app core.App) []string {
	records, err := app.FindAllRecords("workflows")
	if err != nil {
		return nil
	}
	ids := make([]string, 0, len(records))
	for _, r := range records {
		ids = append(ids, r.Id)
	}
	return ids
}

// -------------------------------------------------------------------
// Event emission
// -------------------------------------------------------------------

// EmitWorkflowEvent triggers all active workflows matching the provided event type
// (isolated by payload["project"] when present).
func EmitWorkflowEvent(app core.App, triggerEvent string, payload map[string]any) {
	routine.FireAndForget(func() {
		filter := dbx.HashExp{
			"active":      true,
			"triggerType": triggerEvent,
		}
		if projectId := cast.ToString(payload["project"]); projectId != "" {
			filter["project"] = projectId
		}

		records, err := app.FindAllRecords("workflows", filter)
		if err != nil {
			app.Logger().Warn("Failed to load workflows for event", "event", triggerEvent, "error", err)
			return
		}
		for _, wf := range records {
			if _, err := executeWorkflow(app, wf, triggerEvent, payload); err != nil {
				app.Logger().Warn("Workflow execution failed", "workflow", wf.Id, "error", err)
			}
		}
	})
}

// -------------------------------------------------------------------
// Workflow execution engine
// -------------------------------------------------------------------

func executeWorkflow(app core.App, workflow *core.Record, triggerEvent string, payload map[string]any) (*core.Record, error) {
	collection, err := app.FindCollectionByNameOrId("workflowExecutions")
	if err != nil {
		return nil, err
	}

	execution := core.NewRecord(collection)
	execution.Set("workflow", workflow.Id)
	execution.Set("triggerEvent", triggerEvent)
	execution.Set("status", "running")
	execution.Set("inputPayload", payload)
	if err := app.Save(execution); err != nil {
		return nil, err
	}

	start := time.Now()
	nodes, edges := parseWorkflowGraph(workflow)

	// load project-scoped secrets for {{$secrets.KEY}} and Goja $secrets
	secrets := loadWorkflowSecrets(app, workflow.GetString("project"))

	nodeById := map[string]workflowNode{}
	for _, n := range nodes {
		nodeById[n.Id] = n
	}

	// find the trigger node (first node with a trigger_ type, otherwise first node)
	var startNode *workflowNode
	for i := range nodes {
		if strings.HasPrefix(nodes[i].Type, "trigger_") {
			startNode = &nodes[i]
			break
		}
	}
	if startNode == nil && len(nodes) > 0 {
		startNode = &nodes[0]
	}

	logs := []workflowNodeLog{}
	finalStatus := "success"
	var finalOutput any = payload

	if startNode != nil {
		queue := []graphTask{{node: *startNode, input: payload}}
		visited := map[string]int{}

		for len(queue) > 0 {
			task := queue[0]
			queue = queue[1:]

			visited[task.node.Id]++
			if visited[task.node.Id] > 20 {
				logs = append(logs, workflowNodeLog{
					NodeId: task.node.Id, NodeLabel: task.node.Label,
					Status: "failed", Error: "loop detected (node executed more than 20 times)",
					Input: task.input,
				})
				finalStatus = "failed"
				continue
			}

			nodeStart := time.Now()
			output, branch, nodeErr := runWorkflowNode(app, task.node, task.input, workflow, secrets)
			logEntry := workflowNodeLog{
				NodeId:     task.node.Id,
				NodeLabel:  task.node.Label,
				DurationMs: time.Since(nodeStart).Milliseconds(),
				Input:      task.input,
				Output:     output,
			}
			if nodeErr != nil {
				logEntry.Status = "failed"
				logEntry.Error = nodeErr.Error()
				finalStatus = "failed"
			} else {
				logEntry.Status = "success"
				finalOutput = output
			}
			logs = append(logs, logEntry)

			if nodeErr != nil {
				continue
			}

			// follow outgoing edges
			for _, edge := range edges {
				if edge.Source != task.node.Id {
					continue
				}
				if branch != "" && edge.SourcePort != "" && edge.SourcePort != branch {
					continue
				}
				target, ok := nodeById[edge.Target]
				if !ok {
					continue
				}

				// node_split_items: enqueue the target once per array element
				if task.node.Type == "node_split_items" {
					if items, ok := output.([]any); ok {
						for _, item := range items {
							queue = append(queue, graphTask{node: target, input: item})
						}
						continue
					}
				}

				queue = append(queue, graphTask{node: target, input: output})
			}
		}
	}

	execution.Set("status", finalStatus)
	execution.Set("nodeLogs", logs)
	execution.Set("outputPayload", finalOutput)
	execution.Set("durationMs", time.Since(start).Milliseconds())
	if err := app.Save(execution); err != nil {
		return execution, err
	}

	workflow.Set("lastRunAt", time.Now().UTC().Format(time.RFC3339))
	workflow.Set("lastRunStatus", finalStatus)
	_ = app.Save(workflow)

	return execution, nil
}

type graphTask struct {
	node  workflowNode
	input any
}

func parseWorkflowGraph(workflow *core.Record) ([]workflowNode, []workflowEdge) {
	nodes := []workflowNode{}
	edges := []workflowEdge{}

	rawNodes := workflow.Get("nodes")
	rawEdges := workflow.Get("edges")
	marshalAndParse(rawNodes, &nodes)
	marshalAndParse(rawEdges, &edges)

	return nodes, edges
}

func marshalAndParse(raw any, target any) {
	if raw == nil {
		return
	}
	var data []byte
	switch v := raw.(type) {
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		data, _ = json.Marshal(v)
	}
	if len(data) == 0 {
		return
	}
	_ = json.Unmarshal(data, target)
}

func asMap(input any) map[string]any {
	if m, ok := input.(map[string]any); ok {
		return m
	}
	if input == nil {
		return map[string]any{}
	}

	// PocketBase JSON fields (types.JSON) are named byte slices, so normalize
	// through encoding/json instead of a []byte type assertion.
	encoded, err := json.Marshal(input)
	if err != nil {
		return map[string]any{}
	}
	result := map[string]any{}
	if json.Unmarshal(encoded, &result) != nil {
		return map[string]any{}
	}
	return result
}

// -------------------------------------------------------------------
// Node implementations
// -------------------------------------------------------------------

func runWorkflowNode(app core.App, node workflowNode, input any, workflow *core.Record, secrets map[string]any) (any, string, error) {
	switch node.Type {
	case "trigger_webhook", "trigger_cron", "trigger_git_push",
		"trigger_task_event", "trigger_discussion_event", "trigger_manual":
		return input, "", nil

	case "node_condition":
		cfg := asMap(node.Config)
		field := cast.ToString(cfg["field"])
		op := cast.ToString(cfg["operator"])
		value := cast.ToString(cfg["value"])
		actual := cast.ToString(lookupInput(input, field))

		result := false
		switch op {
		case "==", "equals":
			result = actual == value
		case "!=", "not_equals":
			result = actual != value
		case "contains":
			result = strings.Contains(actual, value)
		case ">":
			result = cast.ToFloat64(actual) > cast.ToFloat64(value)
		case "<":
			result = cast.ToFloat64(actual) < cast.ToFloat64(value)
		default:
			result = actual == value
		}
		if result {
			return input, "true", nil
		}
		return input, "false", nil

	case "node_http_request":
		cfg := asMap(node.Config)
		method := strings.ToUpper(cast.ToString(cfg["method"]))
		if method == "" {
			method = http.MethodGet
		}
		url := renderTemplate(cast.ToString(cfg["url"]), input, secrets)
		if url == "" {
			return nil, "", fmt.Errorf("HTTP request node requires a URL")
		}

		var body io.Reader
		if rawBody := cast.ToString(cfg["body"]); rawBody != "" {
			body = strings.NewReader(renderTemplate(rawBody, input, secrets))
		}
		req, err := http.NewRequest(method, url, body)
		if err != nil {
			return nil, "", err
		}
		for key, val := range asMap(cfg["headers"]) {
			req.Header.Set(key, renderTemplate(cast.ToString(val), input, secrets))
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		client := &http.Client{Timeout: 30 * time.Second}
		res, err := client.Do(req)
		if err != nil {
			return nil, "", err
		}
		defer res.Body.Close()
		resBody, _ := io.ReadAll(res.Body)

		output := map[string]any{
			"status": res.StatusCode,
			"body":   string(resBody),
		}
		var jsonBody any
		if json.Unmarshal(resBody, &jsonBody) == nil {
			output["json"] = jsonBody
		}
		if res.StatusCode >= 400 {
			return output, "", fmt.Errorf("HTTP request failed with status %d", res.StatusCode)
		}
		return output, "", nil

	case "node_js_code":
		cfg := asMap(node.Config)
		script := cast.ToString(cfg["code"])
		if script == "" {
			return nil, "", fmt.Errorf("JavaScript node requires code")
		}
		out, err := runGojaScript(app, script, input, workflow, secrets)
		return out, "", err

	case "node_task_action":
		cfg := asMap(node.Config)
		action := cast.ToString(cfg["action"])
		tasksCollection, err := app.FindCollectionByNameOrId("tasks")
		if err != nil {
			return nil, "", err
		}

		if action == "update" {
			taskId := renderTemplate(cast.ToString(cfg["taskId"]), input, secrets)
			record, err := app.FindRecordById("tasks", taskId)
			if err != nil {
				return nil, "", err
			}
			for _, field := range []string{"status", "priority", "title", "content", "assignee"} {
				if raw, ok := cfg[field]; ok && cast.ToString(raw) != "" {
					record.Set(field, renderTemplate(cast.ToString(raw), input, secrets))
				}
			}
			if err := app.Save(record); err != nil {
				return nil, "", err
			}
			return record, "", nil
		}

		// default: create
		record := core.NewRecord(tasksCollection)
		projectId := renderTemplate(cast.ToString(cfg["project"]), input, secrets)
		if projectId == "" {
			projectId = cast.ToString(lookupInput(input, "project"))
		}
		if projectId == "" {
			projectId = workflow.GetString("project")
		}
		authorId := renderTemplate(cast.ToString(cfg["author"]), input, secrets)
		if authorId == "" {
			authorId = cast.ToString(lookupInput(input, "author"))
		}
		if authorId == "" {
			if m, err := app.FindFirstRecordByFilter("maintainers", ""); err == nil {
				authorId = m.GetString("user")
			}
		}
		record.Set("project", projectId)
		record.Set("author", authorId)
		record.Set("type", defaultString(cast.ToString(cfg["type"]), "task"))
		record.Set("status", defaultString(cast.ToString(cfg["status"]), "todo"))
		record.Set("priority", defaultString(cast.ToString(cfg["priority"]), "medium"))
		record.Set("title", renderTemplate(cast.ToString(cfg["title"]), input, secrets))
		record.Set("content", renderTemplate(cast.ToString(cfg["content"]), input, secrets))
		record.Set("assignee", renderTemplate(cast.ToString(cfg["assignee"]), input, secrets))
		if err := app.Save(record); err != nil {
			return nil, "", err
		}
		return record, "", nil

	case "node_send_email":
		cfg := asMap(node.Config)
		to := renderTemplate(cast.ToString(cfg["to"]), input, secrets)
		if to == "" {
			return nil, "", fmt.Errorf("Email node requires a recipient")
		}
		message := &mailer.Message{
			To:      []mail.Address{{Address: to}},
			Subject: renderTemplate(cast.ToString(cfg["subject"]), input, secrets),
			HTML:    renderTemplate(cast.ToString(cfg["html"]), input, secrets),
			Text:    renderTemplate(cast.ToString(cfg["text"]), input, secrets),
		}
		if err := app.NewMailClient().Send(message); err != nil {
			return nil, "", err
		}
		return map[string]any{"sent": true, "to": to}, "", nil

	case "node_webhook_response":
		cfg := asMap(node.Config)
		statusCode := cast.ToInt(cfg["statusCode"])
		if statusCode < 100 || statusCode > 599 {
			statusCode = 200
		}
		body := map[string]any{}
		if rawBody := cast.ToString(cfg["body"]); rawBody != "" {
			rendered := renderTemplate(rawBody, input, secrets)
			var parsed any
			if json.Unmarshal([]byte(rendered), &parsed) == nil {
				body = asMap(parsed)
			} else {
				body = map[string]any{"message": rendered}
			}
		}
		// store the custom response in the output so the webhook handler can pick it up
		return map[string]any{
			"_webhookResponse": map[string]any{
				"statusCode": statusCode,
				"body":       body,
			},
			"statusCode": statusCode,
			"body":       body,
		}, "", nil

	case "node_delay":
		cfg := asMap(node.Config)
		seconds := cast.ToInt(cfg["seconds"])
		if seconds < 0 {
			seconds = 0
		}
		if seconds > 30 {
			seconds = 30 // safety cap
		}
		if seconds > 0 {
			time.Sleep(time.Duration(seconds) * time.Second)
		}
		return map[string]any{"delayed": seconds}, "", nil

	case "node_split_items":
		cfg := asMap(node.Config)
		field := cast.ToString(cfg["field"])
		source := input
		if field != "" {
			source = lookupInput(input, field)
		}
		items, ok := source.([]any)
		if !ok {
			// try to coerce from a JSON string
			if raw := cast.ToString(source); raw != "" {
				var parsed any
				if json.Unmarshal([]byte(raw), &parsed) == nil {
					items, ok = parsed.([]any)
				}
			}
		}
		if !ok {
			return nil, "", fmt.Errorf("Split Items node requires an array input")
		}
		return items, "", nil

	case "node_pb_query":
		cfg := asMap(node.Config)
		collectionName := cast.ToString(cfg["collection"])
		allowed := map[string]bool{"tasks": true, "discussions": true, "milestones": true, "repositories": true}
		if !allowed[collectionName] {
			return nil, "", fmt.Errorf("PocketBase Query node: unsupported collection %q", collectionName)
		}
		projectId := workflow.GetString("project")
		if projectId == "" {
			projectId = cast.ToString(lookupInput(input, "project"))
		}
		if projectId == "" {
			return nil, "", fmt.Errorf("PocketBase Query node requires a project")
		}
		limit := cast.ToInt(cfg["limit"])
		if limit <= 0 {
			limit = 50
		}
		if limit > 500 {
			limit = 500
		}
		filter := "project = {:project}"
		if extra := renderTemplate(cast.ToString(cfg["filter"]), input, secrets); extra != "" {
			filter += " && (" + extra + ")"
		}
		records, err := app.FindRecordsByFilter(collectionName, filter, "-created", limit, 0, dbx.Params{"project": projectId})
		if err != nil {
			return nil, "", err
		}
		result := make([]map[string]any, 0, len(records))
		for _, r := range records {
			result = append(result, map[string]any{"id": r.Id, "data": r})
		}
		return result, "", nil

	case "node_chat_webhook":
		cfg := asMap(node.Config)
		provider := strings.ToLower(cast.ToString(cfg["provider"]))
		webhookURL := renderTemplate(cast.ToString(cfg["webhookUrl"]), input, secrets)
		if webhookURL == "" {
			webhookURL = renderTemplate(cast.ToString(cfg["url"]), input, secrets)
		}
		if webhookURL == "" {
			return nil, "", fmt.Errorf("Chat Webhook node requires a webhook URL")
		}
		message := renderTemplate(cast.ToString(cfg["message"]), input, secrets)
		if message == "" {
			message = renderTemplate(cast.ToString(cfg["text"]), input, secrets)
		}
		var payload map[string]any
		switch provider {
		case "discord":
			payload = map[string]any{"content": message}
		case "telegram":
			payload = map[string]any{"text": message, "parse_mode": "Markdown"}
		default: // slack
			payload = map[string]any{"text": message}
		}
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, "", err
		}
		req, err := http.NewRequest(http.MethodPost, webhookURL, strings.NewReader(string(encoded)))
		if err != nil {
			return nil, "", err
		}
		req.Header.Set("Content-Type", "application/json")
		client := &http.Client{Timeout: 15 * time.Second}
		res, err := client.Do(req)
		if err != nil {
			return nil, "", err
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(res.Body, maxWebhookResponseSize))
		if res.StatusCode >= 400 {
			return nil, "", fmt.Errorf("Chat webhook failed with status %d: %s", res.StatusCode, string(body))
		}
		return map[string]any{"sent": true, "provider": provider, "status": res.StatusCode}, "", nil

	case "node_ai_chat":
		cfg := asMap(node.Config)
		model := defaultString(renderTemplate(cast.ToString(cfg["model"]), input, secrets), "calo-fast")
		prompt := renderTemplate(cast.ToString(cfg["prompt"]), input, secrets)
		if prompt == "" {
			return nil, "", fmt.Errorf("AI Chat node requires a prompt")
		}
		system := renderTemplate(cast.ToString(cfg["system"]), input, secrets)
		out, err := ExecuteAIChat(app, model, prompt, system)
		return out, "", err

	default:
		return input, "", fmt.Errorf("unknown workflow node type %q", node.Type)
	}
}

func defaultString(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func runGojaScript(app core.App, script string, input any, workflow *core.Record, secrets map[string]any) (any, error) {
	vm := goja.New()

	// expose the input payload as `$input` and a helper to get nested values
	inputValue := vm.ToValue(asMap(input))
	if err := vm.Set("$input", inputValue); err != nil {
		return nil, err
	}
	if err := vm.Set("$env", map[string]any{
		"appUrl":     app.Settings().Meta.AppURL,
		"workflowId": workflow.Id,
	}); err != nil {
		return nil, err
	}
	if err := vm.Set("$secrets", secrets); err != nil {
		return nil, err
	}
	if err := vm.Set("$log", func(args ...any) {
		for _, arg := range args {
			app.Logger().Info("[workflow js]", "value", cast.ToString(arg))
		}
	}); err != nil {
		return nil, err
	}

	vm.SetTimeSource(func() time.Time { return time.Now() })
	vm.SetMaxCallStackSize(64)

	value, err := vm.RunString(script)
	if err != nil {
		return nil, err
	}

	exported := value.Export()
	if exported == nil {
		return input, nil
	}
	// normalize goja objects to plain maps
	encoded, err := json.Marshal(exported)
	if err != nil {
		return nil, err
	}
	var result any
	if err := json.Unmarshal(encoded, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// -------------------------------------------------------------------
// Template + lookup helpers
// -------------------------------------------------------------------

func renderTemplate(template string, input any, secretMaps ...map[string]any) string {
	result := templatePattern.ReplaceAllStringFunc(template, func(match string) string {
		parts := templatePattern.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		val := lookupInput(input, parts[1])
		if val == nil {
			return ""
		}
		return cast.ToString(val)
	})

	var secrets map[string]any
	if len(secretMaps) > 0 {
		secrets = secretMaps[0]
	}
	if len(secrets) == 0 {
		return result
	}

	return secretPattern.ReplaceAllStringFunc(result, func(match string) string {
		parts := secretPattern.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		val, ok := secrets[parts[1]]
		if !ok {
			return ""
		}
		return cast.ToString(val)
	})
}

// loadWorkflowSecrets loads all secrets that belong to the workflow's project.
func loadWorkflowSecrets(app core.App, projectId string) map[string]any {
	secrets := map[string]any{}
	if projectId == "" {
		return secrets
	}
	records, err := app.FindAllRecords("workflowSecrets", dbx.HashExp{"project": projectId})
	if err != nil {
		return secrets
	}
	for _, r := range records {
		secrets[r.GetString("key")] = DecryptWorkflowSecret(app, r.GetString("value"))
	}
	return secrets
}

func lookupInput(input any, path string) any {
	if path == "" {
		return input
	}
	var current any = asMap(input)
	for _, part := range strings.Split(path, ".") {
		m, ok := current.(map[string]any)
		if !ok {
			return nil
		}
		current, ok = m[part]
		if !ok {
			return nil
		}
	}
	return current
}
