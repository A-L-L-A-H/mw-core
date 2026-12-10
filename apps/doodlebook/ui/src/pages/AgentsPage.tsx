import { useState } from "react";
import { Alert, AlertDescription, AlertTitle } from "@moonwitness/ui/components/alert";
import { Badge } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@moonwitness/ui/components/select";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@moonwitness/ui/components/tabs";
import { useApp } from "../context/AppContext";
import { apiSend } from "../lib/pb";
import { BrainPanel } from "./agents/brainPanel";
import { EventFeed } from "./agents/eventFeed";
import { EvidencePanel } from "./agents/evidencePanel";
import { LeaseStrip } from "./agents/leaseStrip";
import { McpPanel } from "./agents/mcpPanel";
import { QaReviewQueue, type Verdict } from "./agents/qaReviewQueue";
import { useAgentBoard, type AgentTask } from "./agents/useAgentBoard";
import { useWorkspaceOrg } from "./agents/useWorkspaceOrg";
import { TicketComposer } from "./agents/ticketComposer";
import { WorkOrderDrawer, type ProofDraft } from "./agents/workOrderDrawer";

const SCOPES = ["all", "organization", "workspace", "repository"] as const;
type ScopeFilter = typeof SCOPES[number];

function criteriaLines(raw: string): Array<{ criterion: string; satisfied: boolean }> {
    return raw.split("\n").map((s) => s.trim()).filter(Boolean)
        .map((criterion) => ({ criterion, satisfied: true }));
}

function splitList(raw: string): string[] {
    return raw.split(",").map((s) => s.trim()).filter(Boolean);
}

/**
 * Control Room. Replaces the legacy "Complete (Proof=0)" shortcut: a task only
 * ever finishes through submitted evidence plus an independent QA_PASS, so the
 * page offers claim → submit proof → review and nothing else.
 */
export function AgentsPage() {
    const { activeProject, rbac, notify, notifyError, user, isMaintainer } = useApp();
    const canOperate = !!rbac.permissions.canOperateAgents;
    const canForce = !!rbac.permissions.canForceReleaseLease;

    const [agentName, setAgentName] = useState("agent-alpha");
    const [selectedId, setSelectedId] = useState<string | null>(null);
        const [scopeFilter, setScopeFilter] = useState<ScopeFilter>("all");
    const orgId = useWorkspaceOrg(activeProject?.id);
        const board = useAgentBoard(activeProject?.id, orgId);

    const selected: AgentTask | null = board.tasks.find((t) => t.id === selectedId) ?? null;

        const filteredTasks = board.tasks.filter((task) => {
            if (scopeFilter === "all") return true;
            return task.scope === scopeFilter;
        });

    async function claimTask(taskId: string) {
        try {
            await apiSend("/api/agents/claim", "POST", {
                taskId, agent: agentName.trim() || "agent-alpha", ownerGlobs: [], ttlSeconds: 300,
            });
            notify(`Lease claimed by ${agentName}`);
            await board.reload();
        } catch (err) {
            notifyError(err);
        }
    }

    async function releaseTask(taskId: string, force: boolean) {
        try {
            await apiSend("/api/agents/release", "POST", { taskId, agent: agentName, force });
            notify(force ? "Lease force-released" : "Lease released");
            await board.reload();
        } catch (err) {
            notifyError(err);
        }
    }

    async function submitProof(taskId: string, draft: ProofDraft) {
        try {
            await apiSend("/api/agents/submit-proof", "POST", {
                taskId,
                agent: agentName.trim() || "agent-alpha",
                commands: [{ cmd: draft.command, exit_code: draft.exitCode }],
                diffFiles: splitList(draft.diffFiles),
                acceptanceCriteria: criteriaLines(draft.criteria),
                commitSha: draft.commitSha.trim(),
                modelTier: "standard",
                ownerFilesVerified: false,
                parentProofHashes: [],
            });
            notify("Proof submitted — task parked in review");
            await board.reload();
        } catch (err) {
            notifyError(err);
        }
    }

    async function reviewTask(taskId: string, verdict: Verdict, notes: string) {
        try {
            await apiSend("/api/agents/review", "POST", {
                taskId, reviewer: agentName.trim() || "agent-alpha", verdict, notes,
            });
            notify(`${verdict} recorded`);
            await board.reload();
        } catch (err) {
            notifyError(err);
        }
    }

    return (
        <div className="db-stack">
            <div className="db-between">
                <div>
                    <h2 style={{ margin: 0 }}>Control Room</h2>
                    <span className="db-muted">Leases, proof gate, QA verdicts and live telemetry</span>
                </div>
                <div className="db-row">
                    <TicketComposer
                        authorId={user?.id ?? ""}
                        organizationId={orgId}
                        projectId={activeProject?.id ?? ""}
                        canOperate={canOperate && !!user}
                        isMaintainer={isMaintainer}
                        onCreated={board.reload}
                        notify={notify}
                        notifyError={notifyError}
                    />
                    <Input size="sm" value={agentName} onChange={(e) => setAgentName(e.target.value)} placeholder="Agent ID" />
                        <Select value={scopeFilter} onValueChange={(v) => setScopeFilter(v as ScopeFilter)}>
                            <SelectTrigger className="w-[160px]">
                                <SelectValue placeholder="Scope" />
                            </SelectTrigger>
                            <SelectContent>
                                <SelectItem value="all">All</SelectItem>
                                <SelectItem value="organization">Organization</SelectItem>
                                <SelectItem value="workspace">Workspace</SelectItem>
                                <SelectItem value="repository">Repository</SelectItem>
                            </SelectContent>
                        </Select>
                    <Button size="sm" variant="outline" onClick={() => void board.reload()}>Refresh</Button>
                </div>
            </div>

            {!canOperate && (
                <Alert variant="info">
                    <AlertTitle>Read-only Mode</AlertTitle>
                    <AlertDescription>Operator or Admin role is required to claim leases or submit proofs.</AlertDescription>
                </Alert>
            )}

            <LeaseStrip tasks={board.tasks} live={board.live} />

            <Tabs defaultValue="board">
                <TabsList>
                    <TabsTrigger value="board">Board</TabsTrigger>
                    <TabsTrigger value="qa">QA Queue</TabsTrigger>
                    <TabsTrigger value="events">Live Feed</TabsTrigger>
                    <TabsTrigger value="evidence">Evidence</TabsTrigger>
                    <TabsTrigger value="brain">Brain</TabsTrigger>
                    <TabsTrigger value="mcp">MCP</TabsTrigger>
                </TabsList>

                <TabsContent value="board" className="db-stack">
                    <WorkOrderDrawer
                        task={selected}
                        proofs={board.proofs}
                        reviews={board.reviews}
                        agentName={agentName.trim() || "agent-alpha"}
                        canOperate={canOperate}
                        canForce={canForce}
                        onClose={() => setSelectedId(null)}
                        onClaim={claimTask}
                        onRelease={releaseTask}
                        onProof={submitProof}
                    />
                    <div className="db-grid-2">
                                        {filteredTasks.map((task) => (
                            <Card key={task.id} padding="sm" style={{ cursor: "pointer" }} onClick={() => setSelectedId(task.id)}>
                                <CardHeader>
                                    <div className="db-row">
                                        <CardTitle>{task.title}</CardTitle>
                                        {task.wave && <Badge variant="cyan">{task.wave}</Badge>}
                                        <Badge variant={task.status === "done" ? "success" : "default"}>{task.status}</Badge>
                                    </div>
                                    <CardDescription className="db-mono">{task.urn ?? task.id}</CardDescription>
                                </CardHeader>
                                <CardContent className="db-row">
                                    {task.leasedBy && <Badge variant="warning">Leased: {task.leasedBy}</Badge>}
                                    {task.proofHash && <Badge variant="success">Proof: {task.proofHash.slice(0, 12)}</Badge>}
                                    <span className="db-muted">open detail →</span>
                                </CardContent>
                            </Card>
                        ))}
                    </div>
                </TabsContent>

                <TabsContent value="qa">
                    <QaReviewQueue
                        tasks={board.tasks}
                        reviews={board.reviews}
                        reviewer={agentName.trim() || "agent-alpha"}
                        canOperate={canOperate}
                        onVerdict={reviewTask}
                    />
                </TabsContent>

                <TabsContent value="events"><EventFeed events={board.events} /></TabsContent>
                <TabsContent value="evidence"><EvidencePanel proofs={board.proofs} reviews={board.reviews} /></TabsContent>
                <TabsContent value="brain">
                    <BrainPanel canOperate={canOperate} agentName={agentName} projectId={activeProject?.id ?? ""} />
                </TabsContent>
                <TabsContent value="mcp"><McpPanel /></TabsContent>
            </Tabs>
        </div>
    );
}
