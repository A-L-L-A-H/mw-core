import { useState } from "react";
import { Badge } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import { Textarea } from "@moonwitness/ui/components/textarea";
import type { AgentTask, TaskProof, TaskReview } from "./useAgentBoard";

export interface ProofDraft {
    readonly command: string;
    readonly exitCode: number;
    readonly diffFiles: string;
    readonly commitSha: string;
    readonly criteria: string;
}

interface Props {
    readonly task: AgentTask | null;
    readonly proofs: readonly TaskProof[];
    readonly reviews: readonly TaskReview[];
    readonly agentName: string;
    readonly canOperate: boolean;
    readonly canForce: boolean;
    readonly onClose: () => void;
    readonly onClaim: (taskId: string) => Promise<void>;
    readonly onRelease: (taskId: string, force: boolean) => Promise<void>;
    readonly onProof: (taskId: string, draft: ProofDraft) => Promise<void>;
}

const EMPTY: ProofDraft = { command: "", exitCode: 0, diffFiles: "", commitSha: "", criteria: "" };

/**
 * Work-order detail. Completing work means submitting evidence, never flipping
 * a status: the form posts to the proof contract and the task parks in `review`
 * until an independent QA_PASS.
 */
export function WorkOrderDrawer({
    task, proofs, reviews, agentName, canOperate, canForce, onClose, onClaim, onRelease, onProof,
}: Props) {
    const [draft, setDraft] = useState<ProofDraft>(EMPTY);
    if (!task) return null;

    const proof = proofs.find((p) => p.taskUrn === task.urn);
    const history = reviews.filter((r) => r.taskUrn === task.urn);
    const mine = task.leasedBy === agentName;
    const set = (patch: Partial<ProofDraft>) => setDraft((prev) => ({ ...prev, ...patch }));

    async function submitProof() {
        if (!task) return;
        await onProof(task.id, { ...draft, command: draft.command.trim() || "node tools/doctor.mjs" });
        setDraft(EMPTY);
    }

    return (
        <Card padding="sm">
            <CardHeader>
                <div className="db-between">
                    <div className="db-row">
                        <CardTitle>{task.title}</CardTitle>
                        <Badge variant={task.status === "done" ? "success" : "default"}>{task.status}</Badge>
                        {task.wave && <Badge variant="cyan">{task.wave}</Badge>}
                    </div>
                    <Button size="xs" variant="outline" onClick={onClose}>Close</Button>
                </div>
                <CardDescription className="db-mono">{task.urn ?? task.id}</CardDescription>
            </CardHeader>

            <CardContent className="db-stack">
                <div className="db-mono db-muted">
                    plan: {task.planId || "none"} · lease: {task.leasedBy || "unclaimed"}
                    {task.leaseExpiresAt ? ` · expires ${task.leaseExpiresAt}` : ""}
                    {task.proofHash ? ` · proof ${task.proofHash.slice(0, 12)}` : ""}
                </div>
                {task.ownerGlobs?.length ? (
                    <div className="db-mono">owner_files: {task.ownerGlobs.join(", ")}</div>
                ) : null}

                {proof && (
                    <div className="db-mono db-muted">
                        evidence by {proof.agentRuntime} at {proof.verifiedAt} · sha {proof.envelopeSha256?.slice(0, 16)}
                    </div>
                )}
                {history.map((rev) => (
                    <div key={rev.id} className="db-row">
                        <Badge variant={rev.verdict === "QA_PASS" ? "success" : "warning"}>{rev.verdict}</Badge>
                        <span className="db-muted">{rev.reviewerAgent} · {rev.reviewedAt}</span>
                        {rev.notes && <span>{rev.notes}</span>}
                    </div>
                ))}

                {canOperate && (
                    <div className="db-row">
                        {!task.leasedBy && (
                            <Button size="xs" onClick={() => void onClaim(task.id)}>Claim Lease</Button>
                        )}
                        {task.leasedBy && !mine && canForce && (
                            <Button size="xs" variant="destructive" onClick={() => void onRelease(task.id, true)}>
                                Force Release
                            </Button>
                        )}
                        {mine && (
                            <Button size="xs" variant="outline" onClick={() => void onRelease(task.id, false)}>
                                Release
                            </Button>
                        )}
                    </div>
                )}

                {canOperate && mine && task.status !== "done" && (
                    <div className="db-stack">
                        <span className="db-muted">Submit proof — this never marks the task done on its own.</span>
                        <Input size="sm" value={draft.command} onChange={(e) => set({ command: e.target.value })}
                            placeholder="Command (node tools/doctor.mjs)" />
                        <div className="db-row">
                            <Input size="sm" type="number" value={draft.exitCode}
                                onChange={(e) => set({ exitCode: Number(e.target.value) })} placeholder="Exit code" />
                            <Input size="sm" value={draft.commitSha} onChange={(e) => set({ commitSha: e.target.value })}
                                placeholder="Commit SHA" />
                        </div>
                        <Input size="sm" value={draft.diffFiles} onChange={(e) => set({ diffFiles: e.target.value })}
                            placeholder="diff_files (comma separated, must stay in owner_files)" />
                        <Textarea rows={2} value={draft.criteria} onChange={(e) => set({ criteria: e.target.value })}
                            placeholder="Acceptance criteria, one per line" />
                        <Button size="xs" onClick={() => void submitProof()}>Submit Proof</Button>
                    </div>
                )}
            </CardContent>
        </Card>
    );
}
