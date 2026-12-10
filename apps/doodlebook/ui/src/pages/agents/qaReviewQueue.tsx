import { useState } from "react";
import { Badge } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import type { AgentTask, TaskReview } from "./useAgentBoard";

export type Verdict = "QA_PASS" | "QA_FAIL" | "QA_ESCALATE";

interface Props {
    readonly tasks: readonly AgentTask[];
    readonly reviews: readonly TaskReview[];
    readonly reviewer: string;
    readonly canOperate: boolean;
    readonly onVerdict: (taskId: string, verdict: Verdict, notes: string) => Promise<void>;
}

const VERDICT_TONE: Record<string, "success" | "warning" | "default"> = {
    QA_PASS: "success",
    QA_FAIL: "warning",
};

function latestFor(reviews: readonly TaskReview[], urn: string | undefined): TaskReview | undefined {
    if (!urn) return undefined;
    return reviews.find((r) => r.taskUrn === urn);
}

/**
 * The review queue: plan-bound work parked in `review` waits here for an
 * independent verdict. The worker never appears as their own reviewer — the
 * server rejects that, so the button is simply not offered for them.
 */
export function QaReviewQueue({ tasks, reviews, reviewer, canOperate, onVerdict }: Props) {
    const [notes, setNotes] = useState("");
    const queue = tasks.filter((t) => t.status === "review");

    if (!queue.length) {
        return (
            <Card padding="sm">
                <CardContent className="db-muted">Nothing awaiting QA. Submitted proofs appear here.</CardContent>
            </Card>
        );
    }

    return (
        <div className="db-stack">
            <Input
                size="sm"
                value={notes}
                onChange={(e) => setNotes(e.target.value)}
                placeholder="Review notes shared by every verdict below..."
            />
            {queue.map((task) => {
                const last = latestFor(reviews, task.urn);
                const isWorker = !!task.leasedBy && task.leasedBy === reviewer;
                return (
                    <Card key={task.id} padding="sm">
                        <CardHeader>
                            <div className="db-row">
                                <CardTitle>{task.title}</CardTitle>
                                {task.wave && <Badge variant="cyan">{task.wave}</Badge>}
                                {task.attempts ? <Badge variant="warning">attempt {task.attempts}</Badge> : null}
                            </div>
                            <CardDescription className="db-mono">{task.urn ?? task.id}</CardDescription>
                        </CardHeader>
                        <CardContent className="db-stack">
                            {last && (
                                <div className="db-row">
                                    <Badge variant={VERDICT_TONE[last.verdict] ?? "default"}>{last.verdict}</Badge>
                                    <span className="db-muted">{last.reviewerAgent} · {last.reviewedAt}</span>
                                </div>
                            )}
                            {!canOperate && <span className="db-muted">Operator role required to rule.</span>}
                            {canOperate && (
                                <div className="db-row">
                                    <Button size="xs" disabled={isWorker} onClick={() => void onVerdict(task.id, "QA_PASS", notes)}>
                                        QA_PASS
                                    </Button>
                                    <Button size="xs" variant="outline" disabled={isWorker} onClick={() => void onVerdict(task.id, "QA_FAIL", notes)}>
                                        QA_FAIL
                                    </Button>
                                    <Button size="xs" variant="destructive" disabled={isWorker} onClick={() => void onVerdict(task.id, "QA_ESCALATE", notes)}>
                                        Escalate
                                    </Button>
                                    {isWorker && <span className="db-muted">you authored this — pick another reviewer</span>}
                                </div>
                            )}
                        </CardContent>
                    </Card>
                );
            })}
        </div>
    );
}
