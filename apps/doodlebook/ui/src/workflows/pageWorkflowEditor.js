import { nodeCatalog, nodeDefinition, defaultNodeConfig } from "./workflowNodeModal";

function syncTriggerMetadataFromNodes(data) {
    const triggerNode = data.nodes.find((n) => n.type?.startsWith("trigger_"));
    if (!triggerNode) {
        data.triggerType = "manual";
        data.cronExpr = "";
        return;
    }

    switch (triggerNode.type) {
        case "trigger_webhook":
            data.triggerType = "webhook";
            data.cronExpr = "";
            break;
        case "trigger_cron":
            data.triggerType = "cron";
            data.cronExpr = triggerNode.config?.cronExpr || "*/15 * * * *";
            break;
        case "trigger_git_push":
            data.triggerType = "git_push";
            data.cronExpr = "";
            break;
        case "trigger_task_event":
            data.triggerType = triggerNode.config?.event || "task_created";
            data.cronExpr = "";
            break;
        case "trigger_discussion_event":
            data.triggerType = "discussion_created";
            data.cronExpr = "";
            break;
        default:
            data.triggerType = "manual";
            data.cronExpr = "";
    }
}

export function pageWorkflowEditor(route) {
    const workflowId = route.params.workflowId;

    const data = store({
        isLoading: true,
        isSaving: false,
        isRunning: false,
        workflow: {},
        name: "",
        triggerType: "manual",
        cronExpr: "",
        webhookSecret: "",
        active: false,
        nodes: [],
        edges: [],
        selectedNodeId: "",
        zoom: 1,
        panX: 0,
        panY: 0,
        connectionFrom: null,
        lastExecution: null,
        showLogs: false,
        history: [],
        future: [],
        get selectedNode() {
            return data.nodes.find((n) => n.id == data.selectedNodeId) || null;
        },
    });

    load();

    function snapshotGraph() {
        return {
            nodes: JSON.parse(JSON.stringify(data.nodes.map(({ _runLog, ...rest }) => rest))),
            edges: JSON.parse(JSON.stringify(data.edges)),
        };
    }

    function commitHistory(before) {
        data.history.push(before || snapshotGraph());
        if (data.history.length > 50) data.history.shift();
        data.future = [];
    }

    function pushHistory() {
        commitHistory();
    }

    function undo() {
        if (!data.history.length) return;
        data.future.push(snapshotGraph());
        const state = data.history.pop();
        data.nodes = state.nodes;
        data.edges = state.edges;
        data.selectedNodeId = "";
        data.connectionFrom = null;
        app.toasts.info("Undo");
    }

    function redo() {
        if (!data.future.length) return;
        data.history.push(snapshotGraph());
        const state = data.future.pop();
        data.nodes = state.nodes;
        data.edges = state.edges;
        data.selectedNodeId = "";
        data.connectionFrom = null;
        app.toasts.info("Redo");
    }

    function onKeyDown(e) {
        const tag = (e.target.tagName || "").toLowerCase();
        if (tag == "input" || tag == "textarea" || tag == "select" || e.target.isContentEditable) return;

        const key = (e.key || "").toLowerCase();
        if ((e.ctrlKey || e.metaKey) && key == "z") {
            e.preventDefault();
            if (e.shiftKey) redo(); else undo();
        } else if ((e.ctrlKey || e.metaKey) && key == "y") {
            e.preventDefault();
            redo();
        } else if ((e.key == "Delete" || e.key == "Backspace") && data.selectedNodeId) {
            e.preventDefault();
            pushHistory();
            removeSelectedNode();
        }
    }

    function applyExecutionOverlay(execution) {
        if (!execution?.nodeLogs) return;
        const statusMap = {};
        for (const log of execution.nodeLogs) statusMap[log.nodeId] = log;
        data.nodes.forEach((n) => n._runLog = statusMap[n.id]);
    }

    async function load() {
        data.isLoading = true;
        try {
            const [wf, executions] = await Promise.all([
                app.pb.collection("workflows").getOne(workflowId),
                app.pb.collection("workflowExecutions").getList(1, 1, {
                    filter: app.pb.filter("workflow={:id}", { id: workflowId }),
                    sort: "-created",
                }),
            ]);
            data.workflow = wf;
            data.name = wf.name;
            data.triggerType = wf.triggerType || "manual";
            data.cronExpr = wf.cronExpr || "";
            data.webhookSecret = wf.webhookSecret || "";
            data.active = !!wf.active;
            data.nodes = Array.isArray(wf.nodes) ? wf.nodes : [];
            data.edges = Array.isArray(wf.edges) ? wf.edges : [];
            data.lastExecution = executions.items[0] || null;
            applyExecutionOverlay(data.lastExecution);
            data.isLoading = false;
        } catch (err) {
            if (!err?.isAbort) {
                app.checkApiError(err);
                data.isLoading = false;
            }
        }
    }

    async function save(closeAfter = false) {
        if (data.isSaving) return;
        data.isSaving = true;
        syncTriggerMetadataFromNodes(data);

        try {
            const cleanNodes = data.nodes.map((n) => {
                const copy = { ...n };
                delete copy._runLog;
                return copy;
            });

            const updated = await app.pb.collection("workflows").update(workflowId, {
                name: data.name,
                triggerType: data.triggerType,
                cronExpr: data.cronExpr,
                webhookSecret: data.workflow.webhookSecret ?? data.webhookSecret,
                active: data.active,
                nodes: cleanNodes,
                edges: data.edges,
            });
            Object.assign(data.workflow, updated);
            app.toasts.success("Workflow saved");
            data.isSaving = false;
            if (closeAfter) navigation.navigate(app.store.activeProjectWorkflowsURL);
        } catch (err) {
            if (!err?.isAbort) {
                data.isSaving = false;
                app.checkApiError(err);
            }
        }
    }

    function deleteWorkflow() {
        app.modals.confirm(
            `Delete workflow "${data.name}" and its execution history?`,
            async () => {
                try {
                    await app.pb.collection("workflows").delete(workflowId);
                    app.toasts.success("Deleted workflow");
                    navigation.navigate(app.store.activeProjectWorkflowsURL);
                } catch (err) {
                    if (!err?.isAbort) app.checkApiError(err);
                }
            },
        );
    }

    function exportWorkflow() {
        syncTriggerMetadataFromNodes(data);
        const exported = {
            name: data.name,
            description: data.workflow.description || "",
            triggerType: data.triggerType,
            cronExpr: data.cronExpr,
            nodes: data.nodes.map(({ _runLog, ...rest }) => rest),
            edges: data.edges,
        };
        const blob = new Blob([JSON.stringify(exported, null, 2)], { type: "application/json" });
        const url = URL.createObjectURL(blob);
        app.utils.download(url, (app.utils.slugify(data.name) || "workflow") + ".json");
        setTimeout(() => URL.revokeObjectURL(url), 1000);
    }

    async function runWorkflow() {
        await save();
        data.isRunning = true;
        try {
            const res = await app.pb.send("/api/workflows/run/" + encodeURIComponent(workflowId), {
                method: "POST",
                body: JSON.stringify({ title: "Test run", status: "todo", priority: "urgent", project: app.store.activeProject.id }),
                headers: { "Content-Type": "application/json" },
            });
            data.lastExecution = res.execution;
            data.showLogs = true;
            applyExecutionOverlay(res.execution);
            app.toasts.success("Workflow executed: " + res.execution.status);
        } catch (err) {
            if (!err?.isAbort) app.checkApiError(err);
        } finally {
            data.isRunning = false;
        }
    }

    function addNode(type, x = 200, y = 150) {
        pushHistory();
        const def = nodeDefinition(type);
        const node = {
            id: "n" + app.utils.randomString(8),
            type,
            label: def.label,
            position: { x, y },
            config: defaultNodeConfig(type),
        };
        data.nodes.push(node);
        data.selectedNodeId = node.id;
        openNodeConfig(node);
    }

    function openNodeConfig(node) {
        const before = snapshotGraph();
        app.modals.openWorkflowNode(node, {
            workflow: data.workflow,
            onsave: () => {
                commitHistory(before);
                syncTriggerMetadataFromNodes(data);
            },
        });
    }

    function removeSelectedNode() {
        const id = data.selectedNodeId;
        if (!id) return;
        data.nodes = data.nodes.filter((n) => n.id != id);
        data.edges = data.edges.filter((e) => e.source != id && e.target != id);
        data.selectedNodeId = "";
    }

    function removeEdge(edgeId) {
        pushHistory();
        data.edges = data.edges.filter((e) => e.id != edgeId);
        app.toasts.info("Connection removed");
    }

    function startNodeDrag(e, node) {
        if (e.target.closest(".wf-port")) return;
        e.preventDefault();
        data.selectedNodeId = node.id;

        const startX = e.clientX;
        const startY = e.clientY;
        const origX = node.position.x || 0;
        const origY = node.position.y || 0;
        let moved = false;
        let beforeSnapshot = null;

        function onMove(ev) {
            if (!moved) {
                moved = true;
                beforeSnapshot = snapshotGraph();
            }
            node.position.x = Math.max(0, origX + (ev.clientX - startX) / data.zoom);
            node.position.y = Math.max(0, origY + (ev.clientY - startY) / data.zoom);
        }
        function onUp() {
            if (moved && beforeSnapshot) commitHistory(beforeSnapshot);
            document.removeEventListener("mousemove", onMove);
            document.removeEventListener("mouseup", onUp);
        }
        document.addEventListener("mousemove", onMove);
        document.addEventListener("mouseup", onUp);
    }

    function handlePortClick(node, port, isInput) {
        if (isInput) {
            if (data.connectionFrom && data.connectionFrom.nodeId != node.id) {
                const exists = data.edges.some((ed) => ed.source == data.connectionFrom.nodeId && ed.target == node.id && ed.sourcePort == data.connectionFrom.port);
                if (!exists) {
                    pushHistory();
                    data.edges.push({
                        id: "e" + app.utils.randomString(8),
                        source: data.connectionFrom.nodeId,
                        sourcePort: data.connectionFrom.port,
                        target: node.id,
                    });
                }
                data.connectionFrom = null;
            }
            return;
        }
        data.connectionFrom = { nodeId: node.id, port: port || "out" };
        app.toasts.info("Now click the input port of the target node.");
    }

    return t.div(
        {
            className: "app-body workflow-editor-page",
            onmount: () => document.addEventListener("keydown", onKeyDown),
            onunmount: () => document.removeEventListener("keydown", onKeyDown),
        },
        app.components.activeProjectHeader(),
        t.div(
            { className: "page workflow-editor" },
            // toolbar
            t.div(
                { className: "wf-toolbar" },
                t.a(
                    { href: app.store.activeProjectWorkflowsURL, className: "btn circle sm secondary transparent" },
                    t.i({ className: "ri-arrow-left-line", ariaHidden: true }),
                ),
                t.div(
                    { className: "field wf-name-field" },
                    t.input({
                        type: "text",
                        value: () => data.name,
                        oninput: (e) => data.name = e.target.value,
                    }),
                ),
                t.label(
                    { className: "wf-active-toggle" },
                    t.input({
                        type: "checkbox",
                        checked: () => data.active,
                        onchange: (e) => data.active = e.target.checked,
                    }),
                    t.span({ textContent: "Active" }),
                ),
                t.div({ className: "flex-fill" }),
                t.button(
                    { type: "button", className: "btn circle sm secondary transparent", title: "Undo (Ctrl+Z)", disabled: () => !data.history.length, onclick: undo },
                    t.i({ className: "ri-arrow-go-back-line", ariaHidden: true }),
                ),
                t.button(
                    { type: "button", className: "btn circle sm secondary transparent", title: "Redo (Ctrl+Y)", disabled: () => !data.future.length, onclick: redo },
                    t.i({ className: "ri-arrow-go-forward-line", ariaHidden: true }),
                ),
                t.button(
                    { type: "button", className: "btn sm secondary", title: "Export JSON", onclick: exportWorkflow },
                    t.i({ className: "ri-download-2-line", ariaHidden: true }),
                    t.span({ textContent: "Export" }),
                ),
                t.button(
                    { type: "button", className: "btn sm secondary", onclick: () => data.showLogs = !data.showLogs },
                    t.i({ className: "ri-file-list-3-line", ariaHidden: true }),
                    t.span({ textContent: "Logs" }),
                ),
                t.button(
                    { type: "button", className: () => `btn sm secondary ${data.isRunning ? "loading" : ""}`, onclick: runWorkflow },
                    t.i({ className: "ri-play-line", ariaHidden: true }),
                    t.span({ textContent: "Test run" }),
                ),
                t.button(
                    { type: "button", className: () => `btn sm ${data.isSaving ? "loading" : ""}`, onclick: () => save(false) },
                    t.span({ textContent: "Save" }),
                ),
                t.button(
                    { type: "button", className: "btn circle sm danger transparent", title: "Delete workflow", onclick: deleteWorkflow },
                    t.i({ className: "ri-delete-bin-7-line", ariaHidden: true }),
                ),
            ),
            () => {
                if (data.isLoading) return t.div({ className: "txt-center p-20" }, t.span({ className: "loader lg" }));

                return t.div(
                    { className: "wf-main" },
                    // node palette
                    t.aside(
                        { className: "wf-palette" },
                        t.h4({ className: "wf-palette-title" }, "Add node"),
                        ...["trigger", "logic", "action"].map((group) => t.div(
                            { className: "wf-palette-group" },
                            t.div({ className: "wf-palette-group-title", textContent: group.toUpperCase() }),
                            nodeCatalog.filter((n) => n.group == group).map((def) => t.button(
                                {
                                    type: "button",
                                    className: "wf-palette-item",
                                    title: def.desc,
                                    onclick: () => addNode(def.type, 240 + (data.nodes.length % 3) * 60, 120 + (data.nodes.length % 5) * 70),
                                },
                                t.i({ className: def.icon, ariaHidden: true }),
                                t.span({ textContent: def.label }),
                            )),
                        )),
                    ),
                    // canvas
                    t.div(
                        {
                            className: "wf-canvas",
                            onwheel: (e) => {
                                if (!e.ctrlKey) return;
                                e.preventDefault();
                                data.zoom = Math.min(2, Math.max(0.3, data.zoom + (e.deltaY < 0 ? 0.1 : -0.1)));
                            },
                            onmousedown: (e) => {
                                if (e.target != e.currentTarget && !e.target.classList.contains("wf-canvas-content")) return;
                                const startX = e.clientX - data.panX;
                                const startY = e.clientY - data.panY;
                                function onMove(ev) {
                                    data.panX = ev.clientX - startX;
                                    data.panY = ev.clientY - startY;
                                }
                                function onUp() {
                                    document.removeEventListener("mousemove", onMove);
                                    document.removeEventListener("mouseup", onUp);
                                }
                                document.addEventListener("mousemove", onMove);
                                document.addEventListener("mouseup", onUp);
                            },
                        },
                        t.div(
                            {
                                className: "wf-canvas-content",
                                style: () => `transform: translate(${data.panX}px, ${data.panY}px) scale(${data.zoom})`,
                            },
                            // SVG edges (clickable to remove)
                            t.svg(
                                { className: "wf-edges", width: "100%", height: "100%" },
                                () => data.edges.map((edge) => {
                                    const source = data.nodes.find((n) => n.id == edge.source);
                                    const target = data.nodes.find((n) => n.id == edge.target);
                                    if (!source || !target) return;
                                    const portOffset = edge.sourcePort == "true" ? 24 : (edge.sourcePort == "false" ? 56 : 42);
                                    const x1 = (source.position.x || 0) + 220;
                                    const y1 = (source.position.y || 0) + portOffset;
                                    const x2 = target.position.x || 0;
                                    const y2 = (target.position.y || 0) + 42;
                                    const cx = Math.max(60, Math.abs(x2 - x1) / 2);
                                    return t.path({
                                        d: `M ${x1} ${y1} C ${x1 + cx} ${y1}, ${x2 - cx} ${y2}, ${x2} ${y2}`,
                                        className: `wf-edge ${edge.sourcePort == "false" ? "edge-false" : ""}`,
                                        title: "Click to remove connection",
                                        onclick: (e) => {
                                            e.stopPropagation();
                                            removeEdge(edge.id);
                                        },
                                    });
                                }),
                            ),
                            // nodes
                            () => data.nodes.map((node) => {
                                const def = nodeDefinition(node.type);
                                return t.div(
                                    {
                                        className: () => `wf-node group-${def.group} ${data.selectedNodeId == node.id ? "selected" : ""} ${node._runLog ? "run-" + node._runLog.status : ""}`,
                                        style: () => `left:${node.position.x || 0}px;top:${node.position.y || 0}px`,
                                        onmousedown: (e) => startNodeDrag(e, node),
                                        ondblclick: (e) => {
                                            e.stopPropagation();
                                            openNodeConfig(node);
                                        },
                                    },
                                    t.div(
                                        { className: "wf-node-header" },
                                        t.i({ className: def.icon, ariaHidden: true }),
                                        t.span({ className: "txt", textContent: node.label || def.label }),
                                        () => node._runLog && t.span({
                                            className: "wf-node-status",
                                            textContent: node._runLog.status == "success" ? "✓" : "✗",
                                            title: node._runLog.durationMs + " ms",
                                        }),
                                    ),
                                    t.div({ className: "wf-node-body txt-sm", textContent: def.desc }),
                                    // input port
                                    t.button({
                                        type: "button",
                                        className: "wf-port wf-port-in",
                                        title: "Input",
                                        onclick: (e) => { e.stopPropagation(); handlePortClick(node, "in", true); },
                                    }),
                                    // output ports (condition gets true/false with badges)
                                    ...(node.type == "node_condition"
                                        ? [
                                            t.button({ type: "button", className: "wf-port wf-port-out port-true", title: "True", onclick: (e) => { e.stopPropagation(); handlePortClick(node, "true", false); } }, t.span({ className: "wf-port-label" }, "T")),
                                            t.button({ type: "button", className: "wf-port wf-port-out port-false", title: "False", onclick: (e) => { e.stopPropagation(); handlePortClick(node, "false", false); } }, t.span({ className: "wf-port-label" }, "F")),
                                        ]
                                        : [t.button({ type: "button", className: "wf-port wf-port-out", title: "Output", onclick: (e) => { e.stopPropagation(); handlePortClick(node, "out", false); } })]),
                                );
                            }),
                        ),
                        t.div(
                            { className: "wf-canvas-controls" },
                            t.button({ type: "button", title: "Zoom in", onclick: () => data.zoom = Math.min(2, data.zoom + 0.1) }, t.i({ className: "ri-add-line", ariaHidden: true })),
                            t.button({ type: "button", title: "Zoom out", onclick: () => data.zoom = Math.max(0.3, data.zoom - 0.1) }, t.i({ className: "ri-subtract-line", ariaHidden: true })),
                            t.button({ type: "button", title: "Reset view", onclick: () => { data.zoom = 1; data.panX = 0; data.panY = 0; } }, t.i({ className: "ri-focus-3-line", ariaHidden: true })),
                        ),
                    ),
                    // inspector panel
                    () => data.selectedNode && t.aside(
                        { className: "wf-inspector" },
                        t.h4({ className: "wf-palette-title" }, "Node details"),
                        t.div({ className: "wf-inspector-meta" }, t.span({ className: "txt-sm txt-hint", textContent: "Type: " + data.selectedNode.type })),
                        t.div({ className: "wf-inspector-meta" }, t.strong({ textContent: data.selectedNode.label })),
                        t.div(
                            { className: "wf-inspector-actions" },
                            t.button(
                                { type: "button", className: "btn sm secondary block", onclick: () => openNodeConfig(data.selectedNode) },
                                t.i({ className: "ri-settings-3-line", ariaHidden: true }),
                                t.span({ textContent: "Configure node" }),
                            ),
                            t.button(
                                { type: "button", className: "btn sm danger outline block", onclick: removeSelectedNode },
                                t.i({ className: "ri-delete-bin-7-line", ariaHidden: true }),
                                t.span({ textContent: "Delete node" }),
                            ),
                        ),
                    ),
                );
            },
            // execution logs with expandable JSON input/output
            () => data.showLogs && t.div(
                { className: "wf-logs" },
                t.div(
                    { className: "wf-logs-header" },
                    t.strong({ textContent: () => `Execution log (${data.lastExecution?.status || "none"})` }),
                    t.button({ type: "button", className: "btn circle sm secondary transparent", onclick: () => data.showLogs = false }, t.i({ className: "ri-close-line", ariaHidden: true })),
                ),
                () => {
                    const logs = data.lastExecution?.nodeLogs || [];
                    if (!logs.length) return t.div({ className: "txt-hint p-15" }, "No logs yet.");
                    return logs.map((log) => t.details(
                        { className: `wf-log-item status-${log.status}` },
                        t.summary(
                            { className: "wf-log-summary" },
                            t.span({ className: "wf-log-status", textContent: log.status }),
                            t.span({ textContent: log.nodeLabel }),
                            t.span({ className: "txt-sm txt-hint", textContent: log.durationMs + " ms" }),
                            () => log.error && t.span({ className: "txt-sm txt-danger", textContent: log.error }),
                        ),
                        t.pre(
                            { className: "wf-log-json" },
                            t.code(null, JSON.stringify({ input: log.input, output: log.output }, null, 2)),
                        ),
                    ));
                },
            ),
        ),
    );
}
