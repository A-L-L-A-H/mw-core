import { useState } from "react";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardDescription, CardHeader } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import { apiSend } from "../../lib/pb";

interface BrainEpisode {
    readonly id: string;
    readonly kind: string;
    readonly summary: string;
    readonly hash?: string;
}

interface Props {
    readonly canOperate: boolean;
    readonly agentName: string;
    readonly projectId: string;
}

/** Merkle Brain recall and append — preserved verbatim from the original page. */
export function BrainPanel({ canOperate, agentName, projectId }: Props) {
    const [query, setQuery] = useState("");
    const [episodes, setEpisodes] = useState<readonly BrainEpisode[]>([]);
    const [draft, setDraft] = useState("");

    async function recall(q: string) {
        if (!canOperate) return;
        try {
            const res = await apiSend<{ episodes: BrainEpisode[] }>(`/api/agents/recall?q=${encodeURIComponent(q)}&limit=15`);
            setEpisodes(res.episodes ?? []);
        } catch {
            setEpisodes([]);
        }
    }

    async function append() {
        if (!draft.trim()) return;
        try {
            await apiSend("/api/agents/episodes", "POST", {
                project: projectId, agent: agentName, kind: "decision", summary: draft.trim(),
            });
            setDraft("");
            await recall(query);
        } catch {
            // Recall below shows the outcome; the toast lives on the parent page.
        }
    }

    return (
        <div className="db-stack">
            <div className="db-row">
                <Input size="sm" value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Search Merkle brain..." />
                <Button size="sm" onClick={() => void recall(query)}>Recall</Button>
            </div>
            {canOperate && (
                <div className="db-row">
                    <Input size="sm" value={draft} onChange={(e) => setDraft(e.target.value)} placeholder="Record decision or fact..." />
                    <Button size="sm" variant="secondary" onClick={() => void append()}>Append Episode</Button>
                </div>
            )}
            {!episodes.length && <CardContent className="db-muted">No episodes recalled yet.</CardContent>}
            {episodes.map((ep) => (
                <Card key={ep.id} padding="sm">
                    <CardHeader>
                        <CardDescription className="db-mono">{ep.hash?.slice(0, 16) ?? ep.kind}</CardDescription>
                    </CardHeader>
                    <CardContent>{ep.summary}</CardContent>
                </Card>
            ))}
        </div>
    );
}
