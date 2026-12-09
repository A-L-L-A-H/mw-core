import { useEffect, useState } from "react";
import { Alert, AlertDescription, AlertTitle } from "@moonwitness/ui/components/alert";
import { Badge } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@moonwitness/ui/components/tabs";
import { useApp } from "../context/AppContext";
import { apiSend } from "../lib/pb";

interface AgentTask {
    readonly id: string;
    readonly title: string;
    readonly wave?: string;
    readonly status: string;
    readonly ownerGlobs?: readonly string[];
    readonly leasedBy?: string;
    readonly proofHash?: string;
}

interface BrainEpisode {
    readonly id: string;
    readonly kind: string;
    readonly summary: string;
    readonly hash?: string;
}

export function AgentsPage() {
    const { activeProject, rbac, notify, notifyError } = useApp();
    const canOperate = !!rbac.permissions.canOperateAgents;
    const canForce = !!rbac.permissions.canForceReleaseLease;

    const [tasks, setTasks] = useState<readonly AgentTask[]>([]);
    const [agentName, setAgentName] = useState("agent-alpha");
    const [globsText, setGlobsText] = useState("");
    const [commitSha, setCommitSha] = useState("");
    const [query, setQuery] = useState("");
    const [episodes, setEpisodes] = useState<readonly BrainEpisode[]>([]);
    const [newSummary, setNewSummary] = useState("");

    async function loadBoard() {
        if (!activeProject?.id) return;
        try {
            const res = await apiSend<{ tasks: AgentTask[] }>(`/api/agents/board?project=${encodeURIComponent(activeProject.id)}`);
            setTasks(res.tasks ?? []);
        } catch (err) {
            notifyError(err);
        }
    }

    async function loadBrain(q = query) {
        if (!canOperate) return;
        try {
            const res = await apiSend<{ episodes: BrainEpisode[] }>(`/api/agents/recall?q=${encodeURIComponent(q)}&limit=15`);
            setEpisodes(res.episodes ?? []);
        } catch {
            setEpisodes([]);
        }
    }

    useEffect(() => {
        void loadBoard();
        void loadBrain("");
    }, [activeProject?.id, canOperate]);

    async function claimTask(taskId: string) {
        try {
            const globs = globsText.split(",").map((s) => s.trim()).filter(Boolean);
            await apiSend("/api/agents/claim", "POST", { taskId, agent: agentName.trim() || "agent-alpha", ownerGlobs: globs, ttlSeconds: 300 });
            notify(`Lease claimed by ${agentName}`);
            await loadBoard();
        } catch (err) {
            notifyError(err);
        }
    }

    async function releaseTask(taskId: string, force: boolean) {
        try {
            await apiSend("/api/agents/release", "POST", { taskId, agent: agentName, force });
            notify(force ? "Lease force-released" : "Lease released");
            await loadBoard();
        } catch (err) {
            notifyError(err);
        }
    }

    async function completeTask(taskId: string) {
        try {
            await apiSend("/api/agents/complete", "POST", {
                taskId, agent: agentName, verifyExit: 0, verifyOutput: "UI verified completion", commitSha: commitSha.trim() || "HEAD",
            });
            notify("Task completed & proof recorded");
            await loadBoard();
            await loadBrain(query);
        } catch (err) {
            notifyError(err);
        }
    }

    async function recordEpisode() {
        if (!newSummary.trim()) return;
        try {
            await apiSend("/api/agents/episodes", "POST", {
                project: activeProject?.id ?? "", agent: agentName, kind: "decision", summary: newSummary.trim(),
            });
            setNewSummary("");
            notify("Episode appended to Merkle Brain");
            await loadBrain(query);
        } catch (err) {
            notifyError(err);
        }
    }

    const mcpSnippet = JSON.stringify({
        mcpServers: { doodlebook: { url: `${window.location.origin}/mcp`, stdioCommand: "doodlebook mcp-stdio" } },
    }, null, 2);

    return (
        <div className="db-stack">
            <div className="db-between">
                <div>
                    <h2 style={{ margin: 0 }}>24-Agent Leases, Proof Gate &amp; Brain</h2>
                    <span className="db-muted">Replaces legacy mw-taskos inside DoodleBook</span>
                </div>
                <Button size="sm" variant="outline" onClick={() => void loadBoard()}>Refresh</Button>
            </div>

            {!canOperate && (
                <Alert variant="info">
                    <AlertTitle>Read-only Mode</AlertTitle>
                    <AlertDescription>Operator or Admin role is required to claim leases or record proofs.</AlertDescription>
                </Alert>
            )}

            <Tabs defaultValue="leases">
                <TabsList>
                    <TabsTrigger value="leases">Leases &amp; Proof Gate</TabsTrigger>
                    <TabsTrigger value="brain">Merkle Brain ({episodes.length})</TabsTrigger>
                    <TabsTrigger value="mcp">MCP Endpoint</TabsTrigger>
                </TabsList>

                <TabsContent value="leases" className="db-stack">
                    {canOperate && (
                        <Card padding="sm">
                            <div className="db-row">
                                <Input size="sm" value={agentName} onChange={(e) => setAgentName(e.target.value)} placeholder="Agent ID (agent-alpha)" />
                                <Input size="sm" value={globsText} onChange={(e) => setGlobsText(e.target.value)} placeholder="Globs (hooks/*.go)" />
                                <Input size="sm" value={commitSha} onChange={(e) => setCommitSha(e.target.value)} placeholder="Commit SHA" />
                            </div>
                        </Card>
                    )}
                    <div className="db-grid-2">
                        {tasks.map((task) => (
                            <Card key={task.id} padding="sm">
                                <CardHeader>
                                    <div className="db-row">
                                        <CardTitle>{task.title}</CardTitle>
                                        {task.wave && <Badge variant="cyan">{task.wave}</Badge>}
                                        <Badge variant={task.status === "done" ? "success" : "default"}>{task.status}</Badge>
                                    </div>
                                    <CardDescription className="db-mono">#{task.id}</CardDescription>
                                </CardHeader>
                                <CardContent className="db-stack">
                                    {task.ownerGlobs?.length ? <div className="db-mono">Globs: {task.ownerGlobs.join(", ")}</div> : null}
                                    {task.leasedBy && <Badge variant="warning">Leased: {task.leasedBy}</Badge>}
                                    {task.proofHash && <Badge variant="success">Proof: {task.proofHash.slice(0, 12)}</Badge>}
                                    {canOperate && task.status !== "done" && (
                                        <div className="db-row">
                                            {!task.leasedBy && <Button size="xs" onClick={() => void claimTask(task.id)}>Claim Lease</Button>}
                                            {task.leasedBy === agentName && (
                                                <>
                                                    <Button size="xs" onClick={() => void completeTask(task.id)}>Complete (Proof=0)</Button>
                                                    <Button size="xs" variant="outline" onClick={() => void releaseTask(task.id, false)}>Release</Button>
                                                </>
                                            )}
                                            {task.leasedBy && task.leasedBy !== agentName && canForce && (
                                                <Button size="xs" variant="destructive" onClick={() => void releaseTask(task.id, true)}>Force Release</Button>
                                            )}
                                        </div>
                                    )}
                                </CardContent>
                            </Card>
                        ))}
                    </div>
                </TabsContent>

                <TabsContent value="brain" className="db-stack">
                    <div className="db-row">
                        <Input size="sm" value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Search Merkle brain..." />
                        <Button size="sm" onClick={() => void loadBrain(query)}>Recall</Button>
                    </div>
                    {canOperate && (
                        <div className="db-row">
                            <Input size="sm" value={newSummary} onChange={(e) => setNewSummary(e.target.value)} placeholder="Record decision or fact..." />
                            <Button size="sm" variant="secondary" onClick={() => void recordEpisode()}>Append Episode</Button>
                        </div>
                    )}
                    {episodes.map((ep) => (
                        <Card key={ep.id} padding="sm">
                            <div className="db-row">
                                <Badge variant="primary">{ep.kind}</Badge>
                                {ep.hash && <span className="db-mono">{ep.hash.slice(0, 16)}</span>}
                            </div>
                            <div>{ep.summary}</div>
                        </Card>
                    ))}
                </TabsContent>

                <TabsContent value="mcp">
                    <Card padding="sm">
                        <CardHeader>
                            <CardTitle>Native MCP Server Config</CardTitle>
                            <CardDescription>Connect Antigravity, Claude, or Cursor via HTTP or CLI stdio.</CardDescription>
                        </CardHeader>
                        <CardContent><pre className="db-pre">{mcpSnippet}</pre></CardContent>
                    </Card>
                </TabsContent>
            </Tabs>
        </div>
    );
}
