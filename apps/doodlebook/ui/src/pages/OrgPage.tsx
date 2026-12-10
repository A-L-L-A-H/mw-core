import { useEffect, useState } from "react";
import { Alert, AlertDescription, AlertTitle } from "@moonwitness/ui/components/alert";
import { Badge } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { useApp } from "../context/AppContext";
import { apiSend } from "../lib/pb";
import { Link } from "../lib/router";

interface Repository {
    readonly id: string;
    readonly name: string;
    readonly private?: boolean;
}

interface Workspace {
    readonly id: string;
    readonly name: string;
    readonly title: string;
    readonly repositories?: readonly Repository[];
    readonly tasks?: number;
    readonly plans?: number;
}

interface Organization {
    readonly id: string;
    readonly name: string;
    readonly title: string;
    readonly kind?: string;
    readonly workspaces?: readonly Workspace[];
}

/**
 * Organization landing. One card per workspace, one chip per repository, and the
 * task/plan counters, so the hierarchy the board actually uses is visible instead
 * of a flat project list.
 */
export function OrgPage() {
    const { notifyError } = useApp();
    const [orgs, setOrgs] = useState<readonly Organization[]>([]);
    const [loading, setLoading] = useState(true);

    useEffect(() => {
        let alive = true;
        void (async () => {
            try {
                const res = await apiSend<{ organizations: Organization[] }>("/api/orgs");
                if (alive) setOrgs(res.organizations ?? []);
            } catch (err) {
                if (alive) notifyError(err, "Cannot read organizations");
            } finally {
                if (alive) setLoading(false);
            }
        })();
        return () => { alive = false; };
    }, [notifyError]);

    if (loading) return <p className="db-muted">Loading organization tree...</p>;
    if (!orgs.length) {
        return (
            <Alert variant="info">
                <AlertTitle>No organization yet</AlertTitle>
                <AlertDescription>
                    Run <code>node tools/doodlebook-seed-org.mjs --seed</code> to create one from workspace.json.
                </AlertDescription>
            </Alert>
        );
    }

    return (
        <div className="db-stack">
            <div>
                <h2 style={{ margin: 0 }}>Organization</h2>
                <span className="db-muted">Company → workspace → repository → plan → task</span>
            </div>

            {orgs.map((org) => (
                <Card key={org.id} padding="sm">
                    <CardHeader>
                        <div className="db-row">
                            <CardTitle>{org.title}</CardTitle>
                            {org.kind && <Badge variant="primary">{org.kind}</Badge>}
                            <Badge variant="cyan">{org.workspaces?.length ?? 0} workspace(s)</Badge>
                        </div>
                        <CardDescription className="db-mono">{org.name}</CardDescription>
                    </CardHeader>
                    <CardContent className="db-stack">
                        {(org.workspaces ?? []).map((ws) => (
                            <Card key={ws.id} padding="sm">
                                <CardHeader>
                                    <div className="db-between">
                                        <div className="db-row">
                                            <CardTitle>{ws.title}</CardTitle>
                                            <Badge variant="success">{ws.tasks ?? 0} tasks</Badge>
                                            <Badge variant="cyan">{ws.plans ?? 0} plans</Badge>
                                        </div>
                                        <Link href={`/${encodeURIComponent(ws.name)}/agents`}>
                                            <Button size="xs" variant="outline">Control Room</Button>
                                        </Link>
                                    </div>
                                    <CardDescription className="db-mono">{ws.name}</CardDescription>
                                </CardHeader>
                                <CardContent className="db-row">
                                    {(ws.repositories ?? []).map((repo) => (
                                        <Link key={repo.id} href={`/${encodeURIComponent(ws.name)}/${encodeURIComponent(repo.name)}`}>
                                            <Badge variant="default">{repo.name}</Badge>
                                        </Link>
                                    ))}
                                    {!(ws.repositories ?? []).length && (
                                        <span className="db-muted">No repository registered.</span>
                                    )}
                                </CardContent>
                            </Card>
                        ))}
                        {!(org.workspaces ?? []).length && (
                            <span className="db-muted">No workspace in this organization.</span>
                        )}
                    </CardContent>
                </Card>
            ))}
        </div>
    );
}
