import { Badge } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import type { TaskProof, TaskReview } from "./useAgentBoard";

interface Props {
    readonly proofs: readonly TaskProof[];
    readonly reviews: readonly TaskReview[];
}

/**
 * Evidence ledger with the export route for each proof. Exports are the
 * hand-off artifact: the offline gates re-validate a downloaded envelope
 * without a live DoodleBook.
 */
export function EvidencePanel({ proofs, reviews }: Props) {
    if (!proofs.length) {
        return (
            <Card padding="sm">
                <CardContent className="db-muted">No proofs recorded yet.</CardContent>
            </Card>
        );
    }

    return (
        <div className="db-stack">
            <div className="db-between">
                <span className="db-muted">{proofs.length} proof(s) · {reviews.length} verdict(s)</span>
                <Button size="xs" variant="outline" onClick={() => window.location.reload()}>Refresh</Button>
            </div>
            {proofs.map((proof) => {
                const verdict = reviews.find((r) => r.taskUrn === proof.taskUrn);
                return (
                    <Card key={proof.id} padding="sm">
                        <CardHeader>
                            <div className="db-row">
                                <CardTitle className="db-mono" style={{ fontSize: 13 }}>{proof.taskUrn}</CardTitle>
                                {verdict && (
                                    <Badge variant={verdict.verdict === "QA_PASS" ? "success" : "warning"}>
                                        {verdict.verdict}
                                    </Badge>
                                )}
                            </div>
                            <CardDescription className="db-mono">
                                {proof.code || "—"} · {proof.agentRuntime} · {proof.verifiedAt}
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="db-row">
                            <span className="db-mono db-muted">sha {proof.envelopeSha256?.slice(0, 24) || "—"}</span>
                            <Button size="xs" variant="outline" onClick={() => window.open(`/api/agents/proofs/export/${proof.id}`, "_blank")}>
                                Export envelope
                            </Button>
                        </CardContent>
                    </Card>
                );
            })}
        </div>
    );
}
