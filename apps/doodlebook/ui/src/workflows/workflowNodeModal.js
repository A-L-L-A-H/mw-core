window.app = window.app || {};
window.app.modals = window.app.modals || {};

export const nodeCatalog = [
    { type: "trigger_manual", label: "Manual Trigger", group: "trigger", icon: "ri-play-circle-line", desc: "Run the workflow manually" },
    { type: "trigger_webhook", label: "Webhook", group: "trigger", icon: "ri-webhook-line", desc: "Receive HTTP requests" },
    { type: "trigger_cron", label: "Schedule (Cron)", group: "trigger", icon: "ri-calendar-check-line", desc: "Run on a schedule" },
    { type: "trigger_git_push", label: "Git Push", group: "trigger", icon: "ri-git-pull-request-line", desc: "When code is pushed" },
    { type: "trigger_task_event", label: "Task Event", group: "trigger", icon: "ri-checkbox-line", desc: "When a task changes" },
    { type: "trigger_discussion_event", label: "Discussion Event", group: "trigger", icon: "ri-question-answer-line", desc: "When a discussion is created" },
    { type: "node_condition", label: "If / Condition", group: "logic", icon: "ri-git-branch-line", desc: "Branch based on a value" },
    { type: "node_http_request", label: "HTTP Request", group: "action", icon: "ri-global-line", desc: "Call an external API" },
    { type: "node_js_code", label: "JavaScript Code", group: "action", icon: "ri-code-line", desc: "Transform data with JS" },
    { type: "node_task_action", label: "Task Action", group: "action", icon: "ri-checkbox-circle-line", desc: "Create or update a task" },
    { type: "node_send_email", label: "Send Email", group: "action", icon: "ri-mail-send-line", desc: "Send an email notification" },
    { type: "node_webhook_response", label: "Webhook Response", group: "action", icon: "ri-send-plane-2-line", desc: "Custom webhook status & JSON body" },
    { type: "node_delay", label: "Delay", group: "logic", icon: "ri-time-line", desc: "Wait for N seconds (max 30)" },
    { type: "node_split_items", label: "Split Items", group: "logic", icon: "ri-node-tree", desc: "Iterate an array to downstream nodes" },
    { type: "node_pb_query", label: "PocketBase Query", group: "action", icon: "ri-database-2-line", desc: "Query project records (read-only)" },
    { type: "node_chat_webhook", label: "Chat Webhook", group: "action", icon: "ri-chat-3-line", desc: "Notify Slack, Discord or Telegram" },
];

export function nodeDefinition(type) {
    return nodeCatalog.find((n) => n.type == type) || { type, label: type, group: "action", icon: "ri-puzzle-line", desc: "" };
}

export function triggerDefinitionForType(triggerType) {
    const map = {
        manual: "trigger_manual",
        webhook: "trigger_webhook",
        cron: "trigger_cron",
        git_push: "trigger_git_push",
        task_created: "trigger_task_event",
        task_status_changed: "trigger_task_event",
        discussion_created: "trigger_discussion_event",
    };
    return nodeDefinition(map[triggerType] || triggerType);
}

export function defaultNodeConfig(type) {
    switch (type) {
        case "trigger_cron": return { cronExpr: "*/15 * * * *" };
        case "trigger_task_event": return { event: "task_created" };
        case "node_condition": return { field: "status", operator: "==", value: "done" };
        case "node_http_request": return { method: "GET", url: "https://example.com", headers: {}, body: "" };
        case "node_js_code": return { code: "({ ...$input, processed: true })" };
        case "node_task_action": return { action: "create", type: "task", status: "todo", priority: "medium", title: "{{$input.title}}" };
        case "node_send_email": return { to: "", subject: "DoodleBook workflow notification", text: "{{$input.title}}" };
        case "node_webhook_response": return { statusCode: 200, body: '{"ok":true}' };
        case "node_delay": return { seconds: 1 };
        case "node_split_items": return { field: "" };
        case "node_pb_query": return { collection: "tasks", filter: "", limit: 50 };
        case "node_chat_webhook": return { provider: "slack", webhookUrl: "", message: "{{$input.title}}" };
        default: return {};
    }
}

/**
 * Opens the node configuration inspector modal.
 *
 * @param {Object} node  the node object (mutated in place on save)
 * @param {Object} opts  { workflow, onsave: function(node) }
 */
window.app.modals.openWorkflowNode = function(node, opts = {}) {
    const modal = nodeModal(node, opts);
    document.body.appendChild(modal);
    app.modals.open(modal);
};

function nodeModal(node, opts) {
    const formId = "workflowNode" + app.utils.randomString();
    const def = nodeDefinition(node.type);

    const local = store({
        label: node.label || def.label,
        config: { ...defaultNodeConfig(node.type), ...(node.config || {}) },
        webhookSecret: opts.workflow?.webhookSecret || "",
    });

    const modal = t.div(
        {
            pbEvent: "workflowNodeModal",
            className: "modal workflow-node-modal",
            onafterclose: (el) => el?.remove(),
        },
        t.header(
            { className: "modal-header" },
            t.div(
                { className: "flex" },
                t.i({ className: def.icon, style: "font-size:20px;margin-right:8px" }),
                t.h5({ className: "modal-title" }, def.label),
            ),
        ),
        t.form(
            {
                id: formId,
                className: "modal-content",
                onsubmit: (e) => {
                    e.preventDefault();
                    node.label = local.label;
                    node.config = JSON.parse(JSON.stringify(local.config));
                    if (node.type == "trigger_webhook" && opts.workflow) {
                        opts.workflow.webhookSecret = local.webhookSecret;
                    }
                    opts.onsave?.(node);
                    app.modals.close(modal, true);
                },
            },
            t.div(
                { className: "grid sm" },
                t.div(
                    { className: "col-sm-12" },
                    t.div(
                        { className: "field" },
                        t.label(null, "Node label"),
                        t.input({
                            type: "text",
                            value: () => local.label,
                            oninput: (e) => local.label = e.target.value,
                        }),
                    ),
                ),
                ...configFields(local, node.type, opts.workflow),
                t.div(
                    { className: "col-sm-12 txt-sm txt-hint" },
                    "Use {{$input.fieldName}} to reference values from the previous node.",
                ),
            ),
        ),
        t.footer(
            { className: "modal-footer" },
            t.button({ type: "button", className: "btn transparent m-r-auto", onclick: () => app.modals.close(modal) }, t.span({ textContent: "Cancel" })),
            t.button({ type: "submit", "html-form": formId, className: "btn" }, t.span({ textContent: "Save node" })),
        ),
    );

    return modal;
}

function configField(local, key, label, type = "text", placeholder = "") {
    return t.div(
        { className: "col-sm-12" },
        t.div(
            { className: "field" },
            t.label(null, label),
            type == "textarea"
                ? t.textarea({ rows: 5, placeholder, value: () => local.config[key] || "", oninput: (e) => local.config[key] = e.target.value })
                : t.input({
                    type: type == "number" ? "number" : "text",
                    placeholder,
                    value: () => local.config[key] ?? "",
                    oninput: (e) => local.config[key] = e.target.value,
                }),
        ),
    );
}

function configFields(local, type, workflow) {
    switch (type) {
        case "trigger_webhook": {
            const webhookURL = workflow?.id ? app.pb.buildURL("/api/workflows/webhook/" + encodeURIComponent(workflow.id)) : "(save workflow to get URL)";
            return [
                t.div(
                    { className: "col-sm-12" },
                    t.div(
                        { className: "fields" },
                        t.div(
                            { className: "field" },
                            t.label(null, "Webhook URL"),
                            t.input({ type: "text", readOnly: true, value: webhookURL }),
                        ),
                        t.div(
                            { className: "field addon" },
                            app.components.copyButton({ value: webhookURL }),
                        ),
                    ),
                ),
                t.div(
                    { className: "col-sm-12" },
                    t.div(
                        { className: "field" },
                        t.label(null, "Webhook secret (optional, header X-Webhook-Secret or ?secret=)"),
                        t.input({
                            type: "text",
                            placeholder: "Leave blank for open webhook",
                            value: () => local.webhookSecret,
                            oninput: (e) => local.webhookSecret = e.target.value,
                        }),
                    ),
                ),
            ];
        }
        case "trigger_cron":
            return [configField(local, "cronExpr", "Cron expression (e.g. */15 * * * *)", "text", "*/15 * * * *")];
        case "trigger_task_event":
            return [
                t.div(
                    { className: "col-sm-12" },
                    t.div(
                        { className: "field" },
                        t.label(null, "Task event"),
                        app.components.select({
                            options: [
                                { value: "task_created", label: "When a task is created" },
                                { value: "task_status_changed", label: "When task status changes" },
                            ],
                            value: () => local.config.event || "task_created",
                            onchange: (opts) => local.config.event = opts[0]?.value || "task_created",
                        }),
                    ),
                ),
            ];
        case "node_condition":
            return [
                configField(local, "field", "Input field", "text", "status"),
                t.div(
                    { className: "col-sm-12" },
                    t.div(
                        { className: "field" },
                        t.label(null, "Operator"),
                        app.components.select({
                            options: [
                                { value: "==", label: "Equals (==)" },
                                { value: "!=", label: "Not equals (!=)" },
                                { value: "contains", label: "Contains" },
                                { value: ">", label: "Greater than (>)" },
                                { value: "<", label: "Less than (<)" },
                            ],
                            value: () => local.config.operator || "==",
                            onchange: (opts) => local.config.operator = opts[0]?.value || "==",
                        }),
                    ),
                ),
                configField(local, "value", "Compare value", "text", "done"),
            ];
        case "node_http_request":
            return [
                t.div(
                    { className: "col-sm-12" },
                    t.div(
                        { className: "field" },
                        t.label(null, "HTTP Method"),
                        app.components.select({
                            options: ["GET", "POST", "PUT", "PATCH", "DELETE"].map((m) => ({ value: m, label: m })),
                            value: () => local.config.method || "GET",
                            onchange: (opts) => local.config.method = opts[0]?.value || "GET",
                        }),
                    ),
                ),
                configField(local, "url", "URL", "text", "https://example.com"),
                configField(local, "body", "JSON body (optional)", "textarea", '{"key":"{{$input.title}}"}'),
            ];
        case "node_js_code":
            return [
                t.div(
                    { className: "col-sm-12" },
                    t.div(
                        { className: "field" },
                        t.label(null, "JavaScript code ($input, $env, $log)"),
                        app.components.codeEditor({
                            language: "js",
                            value: () => local.config.code || "",
                            placeholder: "({ ...$input, processed: true })",
                            oninput: (val) => local.config.code = val,
                        }),
                    ),
                ),
            ];
        case "node_task_action":
            return [
                t.div(
                    { className: "col-sm-12" },
                    t.div(
                        { className: "field" },
                        t.label(null, "Action"),
                        app.components.select({
                            options: [
                                { value: "create", label: "Create new task" },
                                { value: "update", label: "Update existing task" },
                            ],
                            value: () => local.config.action || "create",
                            onchange: (opts) => local.config.action = opts[0]?.value || "create",
                        }),
                    ),
                ),
                configField(local, "taskId", "Task ID (only for update)", "text", "{{$input.taskId}}"),
                configField(local, "title", "Title", "text", "{{$input.title}}"),
                configField(local, "type", "Type (task/ticket/bug/feature)", "text", "task"),
                configField(local, "status", "Status (backlog/todo/in_progress/review/done)", "text", "todo"),
                configField(local, "priority", "Priority (low/medium/high/urgent)", "text", "medium"),
            ];
        case "node_send_email":
            return [
                configField(local, "to", "Recipient", "text", "user@example.com"),
                configField(local, "subject", "Subject", "text", "Notification"),
                configField(local, "text", "Text body", "textarea", "{{$input.title}}"),
            ];
        case "node_webhook_response":
            return [
                configField(local, "statusCode", "HTTP status code", "number", "200"),
                configField(local, "body", "JSON response body", "textarea", '{"ok":true}'),
            ];
        case "node_delay":
            return [
                configField(local, "seconds", "Delay in seconds (max 30)", "number", "1"),
            ];
        case "node_split_items":
            return [
                configField(local, "field", "Input field containing array (blank = full input)", "text", "items"),
            ];
        case "node_pb_query":
            return [
                t.div(
                    { className: "col-sm-12" },
                    t.div(
                        { className: "field" },
                        t.label(null, "Collection"),
                        app.components.select({
                            options: ["tasks", "discussions", "milestones", "repositories"].map((c) => ({ value: c, label: c })),
                            value: () => local.config.collection || "tasks",
                            onchange: (opts) => local.config.collection = opts[0]?.value || "tasks",
                        }),
                    ),
                ),
                configField(local, "filter", "Additional filter (PocketBase syntax)", "text", 'status="todo"'),
                configField(local, "limit", "Max records (max 500)", "number", "50"),
            ];
        case "node_chat_webhook":
            return [
                t.div(
                    { className: "col-sm-12" },
                    t.div(
                        { className: "field" },
                        t.label(null, "Provider"),
                        app.components.select({
                            options: [
                                { value: "slack", label: "Slack" },
                                { value: "discord", label: "Discord" },
                                { value: "telegram", label: "Telegram" },
                            ],
                            value: () => local.config.provider || "slack",
                            onchange: (opts) => local.config.provider = opts[0]?.value || "slack",
                        }),
                    ),
                ),
                configField(local, "webhookUrl", "Webhook URL", "text", "https://hooks.slack.com/..."),
                configField(local, "message", "Message", "textarea", "{{$input.title}}"),
            ];
        default:
            return [];
    }
}
