import { useState } from "react";
import { Badge } from "@moonwitness/ui/components/badge";
import { Card, CardContent } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import type { AgentEvent } from "./useAgentBoard";

interface Props {
    readonly events: readonly AgentEvent[];
}

const STATUS_TONE: Record<string, "success" | "warning" | "destructive" | "default"> = {
    ok: "success",
    warn: "warning",
    fail: "destructive",
};

function shortTs(ts?: string): string {
    if (!ts) return "";
    const parsed = Date.parse(ts);
    return Number.isNaN(parsed) ? ts : new Date(parsed).toLocaleTimeString();
}

/**
 * The live feed of gates, hooks and task transitions. Everything the control
 * plane records lands here, so a stalled or looping workflow is visible without
 * tailing a log file.
 */
export function EventFeed({ events }: Props) {
    const [filter, setFilter] = useState("");
    const needle = filter.trim().toLowerCase();
    const shown = needle
        ? events.filter((e) => `${e.kind} ${e.actor} ${e.summary}`.toLowerCase().includes(needle))
        : events;

    return (
        <div className="db-stack">
            <Input
                size="sm"
                value={filter}
                onChange={(e) => setFilter(e.target.value)}
                placeholder="Filter by kind, actor or text..."
            />
            {!shown.length && <CardContent className="db-muted">No events recorded yet.</CardContent>}
            {shown.map((ev) => (
                <Card key={ev.id} padding="sm">
                    <CardContent className="db-row" style={{ gap: 8 }}>
                        <Badge variant={STATUS_TONE[ev.status] ?? "default"}>{ev.status}</Badge>
                        <Badge variant="primary">{ev.kind}</Badge>
                        <span className="db-mono db-muted">{shortTs(ev.ts)}</span>
                        <span style={{ flex: "1 1 auto" }}>{ev.summary}</span>
                        {ev.actor && <span className="db-mono db-muted">{ev.role}·{ev.actor}</span>}
                    </CardContent>
                </Card>
            ))}
        </div>
    );
}
