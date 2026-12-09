import { useEffect, useState, type FormEvent } from "react";
import { Badge } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import { Textarea } from "@moonwitness/ui/components/textarea";
import { useApp } from "../context/AppContext";
import { apiSend, pb } from "../lib/pb";
import type { WorkflowExecutionRecord, WorkflowNode, WorkflowRecord } from "../lib/types";

export function WorkflowsPage() {
    const { activeProject, isMaintainer, notify, notifyError } = useApp();
    const [workflows, setWorkflows] = useState<readonly WorkflowRecord[]>([]);
    const [selected, setSelected] = useState<WorkflowRecord | null>(null);
    const [execs, setExecs] = useState<readonly WorkflowExecutionRecord[]>([]);
    const [nodeType, setNodeType] = useState("node_ai_chat");
    const [nodeLabel, setNodeLabel] = useState("AI Triage");
    const [nodeConfigJson, setNodeConfigJson] = useState('{"model":"calo-fast","prompt":"Summarize: {{$input.title}}"}');
    const [secretKey, setSecretKey] = useState("");
    const [secretVal, setSecretVal] = useState("");

    async function load() {
        if (!activeProject) return;
        try {
            const [wfList, exPage] = await Promise.all([
                pb.collection("workflows").getFullList<WorkflowRecord>({
                    sort: "-created",
                    filter: pb.filter("project={:p}", { p: activeProject.id }),
                }),
                pb.collection("workflowExecutions").getList<WorkflowExecutionRecord>(1, 15, { sort: "-created" }),
            ]);
            setWorkflows(wfList);
            setExecs(exPage.items);
        } catch (err) {
            notifyError(err);
        }
    }

    useEffect(() => {
        void load();
    }, [activeProject?.id]);

    async function createTemplateWorkflow(mode: "ai" | "webhook") {
        if (!activeProject) return;
        const nodes: WorkflowNode[] = mode === "ai"
            ? [
                { id: "n1", type: "trigger_manual", label: "Manual Trigger", position: { x: 80, y: 120 }, config: {} },
                { id: "n2", type: "node_ai_chat", label: "Sovereign AI Triage", position: { x: 340, y: 120 }, config: { model: "calo-fast", prompt: "Summarize {{$input.title}}" } },
            ]
            : [
                { id: "n1", type: "trigger_webhook", label: "Webhook", position: { x: 80, y: 120 }, config: {} },
                { id: "n2", type: "node_task_action", label: "Create Ticket", position: { x: 340, y: 120 }, config: { action: "create", status: "todo", title: "{{$input.title}}" } },
            ];
        try {
            const wf = await pb.collection("workflows").create<WorkflowRecord>({
                project: activeProject.id,
                name: mode === "ai" ? "AI Triage (Sovereign)" : "Webhook -> Task",
                triggerType: mode === "ai" ? "manual" : "webhook",
                active: true,
                nodes,
                edges: [{ id: "e1", source: "n1", target: "n2" }],
            });
            setSelected(wf);
            notify("Workflow created");
            await load();
        } catch (err) {
            notifyError(err);
        }
    }

    async function runNow(wfId: string) {
        try {
            const res = await apiSend<{ execution: { status: string } }>(`/api/workflows/run/${wfId}`, "POST", { title: "Manual run from React UI" });
            notify(`Workflow finished: ${res.execution.status}`);
            await load();
        } catch (err) {
            notifyError(err);
        }
    }

    async function appendNode(e: FormEvent) {
        e.preventDefault();
        if (!selected) return;
        try {
            const parsed = JSON.parse(nodeConfigJson) as Record<string, unknown>;
            const nextId = `n${selected.nodes.length + 1}`;
            const nodes = [...selected.nodes, { id: nextId, type: nodeType, label: nodeLabel || nodeType, position: { x: 100 + selected.nodes.length * 180, y: 140 }, config: parsed }];
            const prev = selected.nodes[selected.nodes.length - 1];
            const edges = prev ? [...selected.edges, { id: `e${selected.edges.length + 1}`, source: prev.id, target: nextId }] : selected.edges;
            const updated = await pb.collection("workflows").update<WorkflowRecord>(selected.id, { nodes, edges });
            setSelected(updated);
            notify("Node appended to workflow graph");
            await load();
        } catch (err) {
            notifyError(err);
        }
    }

    async function saveWorkflowSecret(e: FormEvent) {
        e.preventDefault();
        if (!activeProject || !secretKey.trim() || !secretVal) return;
        try {
            await pb.collection("workflowSecrets").create({ project: activeProject.id, key: secretKey.trim().toUpperCase(), value: secretVal });
            setSecretKey("");
            setSecretVal("");
            notify("Workflow secret saved (encrypted with XChaCha20-Poly1305 when Vault unlocked)");
        } catch (err) {
            notifyError(err);
        }
    }

    return (
        <div className="db-stack">
            <div className="db-between">
                <h2 style={{ margin: 0 }}>Visual Workflows &amp; AI Nodes</h2>
                {isMaintainer && (
                    <div className="db-row">
                        <Button size="sm" onClick={() => void createTemplateWorkflow("ai")}>+ AI Chat Workflow</Button>
                        <Button size="sm" variant="secondary" onClick={() => void createTemplateWorkflow("webhook")}>+ Webhook Workflow</Button>
                    </div>
                )}
            </div>

            <div className="db-grid-2">
                <div className="db-stack">
                    {workflows.map((wf) => (
                        <Card key={wf.id} padding="sm">
                            <div className="db-between">
                                <div>
                                    <strong>{wf.name}</strong>
                                    <div className="db-muted">{wf.triggerType} · {wf.nodes.length} nodes · last: {wf.lastRunStatus || "never"}</div>
                                </div>
                                <div className="db-row">
                                    <Badge variant={wf.active ? "success" : "default"}>{wf.active ? "active" : "off"}</Badge>
                                    <Button size="xs" variant="outline" onClick={() => setSelected(wf)}>Edit</Button>
                                    {isMaintainer && <Button size="xs" onClick={() => void runNow(wf.id)}>Run</Button>}
                                </div>
                            </div>
                        </Card>
                    ))}
                </div>

                {selected && (
                    <Card padding="sm">
                        <CardHeader>
                            <CardTitle>{selected.name} — Pipeline</CardTitle>
                            <CardDescription>Supports node_ai_chat, node_http_request, node_js_code, node_task_action</CardDescription>
                        </CardHeader>
                        <CardContent className="db-stack">
                            {selected.nodes.map((n, idx) => (
                                <div key={n.id} className="db-clone-box">
                                    <Badge variant="primary">{idx + 1}</Badge>
                                    <strong>{n.label}</strong>
                                    <span className="db-mono">{n.type}</span>
                                </div>
                            ))}
                            {isMaintainer && (
                                <form className="db-stack" onSubmit={(e) => void appendNode(e)}>
                                    <div className="db-row">
                                        <select className="db-select" value={nodeType} onChange={(e) => setNodeType(e.target.value)}>
                                            <option value="node_ai_chat">node_ai_chat</option>
                                            <option value="node_http_request">node_http_request</option>
                                            <option value="node_js_code">node_js_code</option>
                                            <option value="node_task_action">node_task_action</option>
                                            <option value="node_condition">node_condition</option>
                                        </select>
                                        <Input size="sm" value={nodeLabel} onChange={(e) => setNodeLabel(e.target.value)} placeholder="Label" />
                                    </div>
                                    <Textarea size="sm" rows={2} value={nodeConfigJson} onChange={(e) => setNodeConfigJson(e.target.value)} />
                                    <div><Button size="sm" type="submit">Append Node</Button></div>
                                </form>
                            )}
                        </CardContent>
                    </Card>
                )}
            </div>

            {isMaintainer && (
                <Card padding="sm">
                    <CardHeader><CardTitle>Encrypted Workflow Secrets &amp; Recent Executions ({execs.length})</CardTitle></CardHeader>
                    <CardContent className="db-stack">
                        <form className="db-row" onSubmit={(e) => void saveWorkflowSecret(e)}>
                            <Input size="sm" value={secretKey} onChange={(e) => setSecretKey(e.target.value)} placeholder="SECRET_KEY" />
                            <Input size="sm" type="password" value={secretVal} onChange={(e) => setSecretVal(e.target.value)} placeholder="Value" />
                            <Button size="sm" type="submit">Store Encrypted Secret</Button>
                        </form>
                    </CardContent>
                </Card>
            )}
        </div>
    );
}
