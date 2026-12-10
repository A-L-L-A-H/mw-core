import { Badge } from "@moonwitness/ui/components/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import type { AgentTask } from "./useAgentBoard";

interface Props {
    readonly tasks: readonly AgentTask[];
    readonly live: boolean;
}

interface Stat {
    readonly label: string;
    readonly count: number;
    readonly tone: "success" | "warning" | "cyan" | "default";
}

function tally(tasks: readonly AgentTask[]): readonly Stat[] {
    const by = (status: string) => tasks.filter((t) => t.status === status).length;
    return [
        { label: "Active leases", count: tasks.filter((t) => !!t.leasedBy).length, tone: "warning" },
        { label: "Awaiting QA", count: by("review"), tone: "cyan" },
        { label: "Done", count: by("done"), tone: "success" },
        { label: "Open", count: tasks.filter((t) => t.status !== "done").length, tone: "default" },
    ];
}

/** Live counters across the board — the at-a-glance row at the top of the room. */
export function LeaseStrip({ tasks, live }: Props) {
    return (
        <div className="db-row" style={{ alignItems: "stretch" }}>
            <Card padding="sm" style={{ flex: "0 0 auto" }}>
                <CardContent className="db-stack" style={{ gap: 4 }}>
                    <span className="db-muted">Realtime</span>
                    <Badge variant={live ? "success" : "default"}>{live ? "connected" : "polling"}</Badge>
                </CardContent>
            </Card>
            {tally(tasks).map((stat) => (
                <Card key={stat.label} padding="sm" style={{ flex: "1 1 0" }}>
                    <CardHeader style={{ paddingBottom: 4 }}>
                        <CardTitle style={{ fontSize: 13 }} className="db-muted">{stat.label}</CardTitle>
                    </CardHeader>
                    <CardContent style={{ paddingTop: 0 }}>
                        <span style={{ fontSize: 26, fontWeight: 700 }}>{stat.count}</span>
                    </CardContent>
                </Card>
            ))}
        </div>
    );
}
