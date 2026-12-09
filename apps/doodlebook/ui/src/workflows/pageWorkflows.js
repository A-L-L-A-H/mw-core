import { triggerDefinitionForType } from "./workflowNodeModal";

const workflowTemplates = [
    {
        id: "webhook_task",
        name: "Webhook -> Create Task",
        description: "Receives an HTTP webhook and creates a new ticket/task.",
        triggerType: "webhook",
        nodes: [
            { id: "n1", type: "trigger_webhook", label: "Webhook", position: { x: 80, y: 140 }, config: {} },
            { id: "n2", type: "node_task_action", label: "Create Ticket", position: { x: 380, y: 140 }, config: { action: "create", type: "ticket", status: "todo", priority: "medium", title: "{{$input.title}}" } },
        ],
        edges: [{ id: "e1", source: "n1", sourcePort: "out", target: "n2" }],
    },
    {
        id: "git_webhook",
        name: "Git Push -> HTTP Notification",
        description: "Posts commit details to an external webhook on SSH git push.",
        triggerType: "git_push",
        nodes: [
            { id: "n1", type: "trigger_git_push", label: "Git Push", position: { x: 80, y: 140 }, config: {} },
            { id: "n2", type: "node_http_request", label: "Notify Endpoint", position: { x: 380, y: 140 }, config: { method: "POST", url: "https://example.com/hook", body: '{"repo":"{{$input.repositoryName}}","commit":"{{$input.commitHash}}"}' } },
        ],
        edges: [{ id: "e1", source: "n1", sourcePort: "out", target: "n2" }],
    },
    {
        id: "urgent_email",
        name: "Urgent Task -> Email Alert",
        description: "Checks if a newly created task has urgent priority and sends an email.",
        triggerType: "task_created",
        nodes: [
            { id: "n1", type: "trigger_task_event", label: "Task Created", position: { x: 60, y: 140 }, config: { event: "task_created" } },
            { id: "n2", type: "node_condition", label: "Is Urgent?", position: { x: 340, y: 140 }, config: { field: "priority", operator: "==", value: "urgent" } },
            { id: "n3", type: "node_send_email", label: "Email Alert", position: { x: 640, y: 90 }, config: { to: "", subject: "Urgent task: {{$input.title}}", text: "Task {{$input.taskId}} requires immediate attention." } },
        ],
        edges: [
            { id: "e1", source: "n1", sourcePort: "out", target: "n2" },
            { id: "e2", source: "n2", sourcePort: "true", target: "n3" },
        ],
    },
];

export function pageWorkflows(route) {
    const data = store({
        isLoading: true,
        workflows: [],
        executions: [],
    });

    load();

    async function load() {
        data.isLoading = true;
        try {
            const [workflows, executions] = await Promise.all([
                app.pb.collection("workflows").getFullList({
                    sort: "-created",
                    filter: app.pb.filter("project={:id}", { id: app.store.activeProject.id }),
                    requestKey: "loadWorkflows",
                }),
                app.pb.collection("workflowExecutions").getList(1, 20, {
                    sort: "-created",
                    expand: "workflow",
                    requestKey: "loadWorkflowExecutions",
                }),
            ]);
            data.workflows = workflows;
            data.executions = executions.items.filter((e) => e.expand?.workflow?.project == app.store.activeProject.id);
            data.isLoading = false;
        } catch (err) {
            if (!err?.isAbort) {
                app.checkApiError(err, false);
                data.isLoading = false;
            }
        }
    }

    async function createWorkflow(template = null) {
        try {
            const wf = await app.pb.collection("workflows").create({
                project: app.store.activeProject.id,
                name: template ? template.name : "New workflow",
                description: template ? template.description : "",
                active: false,
                triggerType: template ? template.triggerType : "manual",
                cronExpr: template?.cronExpr || "",
                nodes: template ? structuredClone(template.nodes) : [{ id: "trigger1", type: "trigger_manual", label: "Manual Trigger", position: { x: 120, y: 180 }, config: {} }],
                edges: template ? structuredClone(template.edges) : [],
            });
            navigation.navigate(app.store.activeProjectWorkflowsURL + "/" + wf.id);
        } catch (err) {
            if (!err?.isAbort) app.checkApiError(err);
        }
    }

    function importWorkflowFile() {
        const input = document.createElement("input");
        input.type = "file";
        input.accept = ".json,application/json";
        input.onchange = async (e) => {
            const file = e.target.files?.[0];
            if (!file) return;
            try {
                const parsed = JSON.parse(await file.text());
                await createWorkflow({
                    name: parsed.name || file.name.replace(/\.json$/i, ""),
                    description: parsed.description || "",
                    triggerType: parsed.triggerType || "manual",
                    cronExpr: parsed.cronExpr || "",
                    nodes: Array.isArray(parsed.nodes) ? parsed.nodes : [],
                    edges: Array.isArray(parsed.edges) ? parsed.edges : [],
                });
            } catch (err) {
                app.toasts.error("Invalid workflow JSON file: " + (err?.message || err));
            }
        };
        input.click();
    }

    async function toggleActive(wf) {
        try {
            const updated = await app.pb.collection("workflows").update(wf.id, { active: !wf.active });
            Object.assign(wf, updated);
            app.toasts.success(wf.active ? "Workflow activated" : "Workflow deactivated");
        } catch (err) {
            if (!err?.isAbort) app.checkApiError(err);
        }
    }

    async function rerunExecution(execution) {
        try {
            const res = await app.pb.send("/api/workflows/rerun/" + encodeURIComponent(execution.id), {
                method: "POST",
                headers: { "Content-Type": "application/json" },
            });
            app.toasts.success("Re-run started: " + res.execution.status);
            load();
        } catch (err) {
            if (!err?.isAbort) app.checkApiError(err);
        }
    }

    return t.div(
        { className: "app-body workflows-page" },
        app.components.activeProjectHeader(),
        t.div(
            { className: "page" },
            t.div(
                { className: "workflows-toolbar" },
                t.h2({ className: "section-title" }, "Workflows"),
                t.div({ className: "flex-fill" }),
                t.button(
                    { type: "button", className: "btn sm secondary", onclick: () => app.modals.openWorkflowSecrets() },
                    t.i({ className: "ri-key-2-line", ariaHidden: true }),
                    t.span({ textContent: "Secrets" }),
                ),
                t.button(
                    { type: "button", className: "btn sm secondary", onclick: importWorkflowFile },
                    t.i({ className: "ri-upload-2-line", ariaHidden: true }),
                    t.span({ textContent: "Import JSON" }),
                ),
                t.button(
                    { type: "button", className: "btn sm", onclick: () => createWorkflow(null) },
                    t.i({ className: "ri-add-line", ariaHidden: true }),
                    t.span({ textContent: "New workflow" }),
                ),
            ),
            t.div(
                { className: "wf-templates-bar" },
                t.span({ className: "txt-sm txt-hint", textContent: "Starter templates:" }),
                ...workflowTemplates.map((tpl) => t.button(
                    {
                        type: "button",
                        className: "btn sm secondary outline",
                        title: tpl.description,
                        onclick: () => createWorkflow(tpl),
                    },
                    t.i({ className: triggerDefinitionForType(tpl.triggerType).icon, ariaHidden: true }),
                    t.span({ textContent: tpl.name }),
                )),
            ),
            () => {
                if (data.isLoading) return t.div({ className: "txt-center p-20" }, t.span({ className: "loader lg" }));

                return [
                    t.div(
                        { className: "workflows-list" },
                        () => data.workflows.map((wf) => {
                            const triggerDef = triggerDefinitionForType(wf.triggerType);
                            return t.div(
                                { className: "workflow-card" },
                                t.div(
                                    { className: "workflow-card-icon" },
                                    t.i({ className: triggerDef.icon, ariaHidden: true }),
                                ),
                                t.div(
                                    { className: "workflow-card-body" },
                                    t.a(
                                        {
                                            href: app.store.activeProjectWorkflowsURL + "/" + wf.id,
                                            className: "workflow-card-title",
                                        },
                                        wf.name,
                                    ),
                                    t.div({ className: "workflow-card-meta txt-sm txt-hint" }, () => wf.description || "No description"),
                                    t.div(
                                        { className: "workflow-card-status txt-sm" },
                                        t.span({ textContent: "Trigger: " + wf.triggerType }),
                                        t.span({ textContent: " • Last run: " + (wf.lastRunStatus || "never") }),
                                    ),
                                ),
                                t.button(
                                    {
                                        type: "button",
                                        className: () => `btn sm ${wf.active ? "success" : "secondary"}`,
                                        onclick: () => toggleActive(wf),
                                    },
                                    t.span({ textContent: () => wf.active ? "Active" : "Inactive" }),
                                ),
                                t.a(
                                    {
                                        href: app.store.activeProjectWorkflowsURL + "/" + wf.id,
                                        className: "btn sm secondary",
                                    },
                                    t.i({ className: "ri-settings-3-line", ariaHidden: true }),
                                ),
                            );
                        }),
                        () => !data.workflows.length && t.div({ className: "placeholder-card full-width" }, "No workflows yet. Create one or pick a starter template above."),
                    ),
                    t.h3({ className: "section-title m-t-20 m-b-10" }, "Recent executions"),
                    t.div(
                        { className: "workflow-executions" },
                        () => data.executions.map((ex) => t.div(
                            {
                                className: "execution-item",
                                onclick: () => navigation.navigate(app.store.activeProjectWorkflowsURL + "/" + ex.workflow),
                            },
                            t.span({ className: `execution-status status-${ex.status}` }, ex.status),
                            t.span({ textContent: ex.triggerEvent }),
                            t.span({ className: "txt-sm txt-hint", textContent: app.utils.sinceNow(ex.created) }),
                            t.span({ className: "txt-sm", textContent: ex.durationMs + " ms" }),
                            t.button(
                                {
                                    type: "button",
                                    className: "btn circle sm secondary transparent",
                                    title: "Re-run with the original payload",
                                    onclick: (e) => { e.stopPropagation(); rerunExecution(ex); },
                                },
                                t.i({ className: "ri-repeat-2-line", ariaHidden: true }),
                            ),
                        )),
                        () => !data.executions.length && t.div({ className: "txt-hint" }, "No executions recorded."),
                    ),
                ];
            },
        ),
    );
}
