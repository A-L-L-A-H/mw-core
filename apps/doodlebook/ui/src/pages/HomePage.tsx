import { useState, type FormEvent } from "react";
import { Alert, AlertDescription, AlertTitle } from "@moonwitness/ui/components/alert";
import { Badge } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import { CheckSquareIcon, CodeIcon, KeyIcon, WorkflowIcon } from "@moonwitness/ui/icons";
import { useApp } from "../context/AppContext";
import { pb } from "../lib/pb";
import { Link, navigate } from "../lib/router";

export function HomePage() {
    const { projects, isMaintainer, loadProjects, notify, notifyError } = useApp();
    const [showNew, setShowNew] = useState(false);
    const [name, setName] = useState("");
    const [title, setTitle] = useState("");
    const [description, setDescription] = useState("");
    const [busy, setBusy] = useState(false);

    async function createProject(e: FormEvent) {
        e.preventDefault();
        if (!name.trim()) return;
        setBusy(true);
        try {
            const slug = name.trim().toLowerCase().replace(/[^a-z0-9-_]/g, "-");
            const created = await pb.collection("projects").create({
                name: slug,
                title: title.trim() || slug,
                description: description.trim(),
            });
            setName("");
            setTitle("");
            setDescription("");
            setShowNew(false);
            notify("Project created");
            await loadProjects();
            navigate(`/${encodeURIComponent(String(created.name ?? slug))}`);
        } catch (err) {
            notifyError(err);
        } finally {
            setBusy(false);
        }
    }

    return (
        <div className="db-stack">
            <div className="db-between">
                <div>
                    <h1 style={{ margin: 0 }}>Sovereign Projects &amp; Git Hub</h1>
                    <p className="db-muted" style={{ margin: "4px 0 0" }}>
                        Self-hosted Git (HTTP &amp; SSH :8022), Code Reviews, Kanban + Agent Leases, Workflows, AI Router, and Encrypted Vault.
                    </p>
                </div>
                <div className="db-row">
                    <Link href="/settings" className="db-nav-tab">
                        <KeyIcon style={{ width: 15, height: 15 }} aria-hidden="true" />
                        <span>Manage SSH Keys</span>
                    </Link>
                    {isMaintainer && (
                        <Button size="sm" onClick={() => setShowNew((v) => !v)}>
                            {showNew ? "Cancel" : "New Project"}
                        </Button>
                    )}
                </div>
            </div>

            {showNew && isMaintainer && (
                <Card padding="md">
                    <CardHeader><CardTitle>Create Project</CardTitle></CardHeader>
                    <CardContent>
                        <form className="db-row" onSubmit={(e) => void createProject(e)}>
                            <Input size="sm" required value={name} onChange={(e) => setName(e.target.value)} placeholder="Slug (e.g. moonwitness)" />
                            <Input size="sm" value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Display title" />
                            <Input size="sm" value={description} onChange={(e) => setDescription(e.target.value)} placeholder="Short description" />
                            <Button size="sm" type="submit" disabled={busy}>Create</Button>
                        </form>
                    </CardContent>
                </Card>
            )}

            {projects.length === 0 ? (
                <Alert variant="info">
                    <AlertTitle>No Projects Yet</AlertTitle>
                    <AlertDescription>Sign in as maintainer/owner to create your first project and Git repository.</AlertDescription>
                </Alert>
            ) : (
                <div className="db-grid-3">
                    {projects.map((p) => {
                        const base = `/${encodeURIComponent(p.name)}`;
                        return (
                            <Card key={p.id} padding="md">
                                <CardHeader>
                                    <div className="db-between">
                                        <CardTitle>
                                            <Link href={base}>{p.title || p.name}</Link>
                                        </CardTitle>
                                        <Badge variant="primary">@{p.name}</Badge>
                                    </div>
                                    <CardDescription>{p.description || "Git, Kanban, Workflows & Sovereign Ops"}</CardDescription>
                                </CardHeader>
                                <CardContent className="db-row">
                                    <Link href={base} className="db-nav-tab active"><CodeIcon style={{ width: 15, height: 15 }} aria-hidden="true" /> Code</Link>
                                    <Link href={`${base}/tasks`} className="db-nav-tab"><CheckSquareIcon style={{ width: 15, height: 15 }} aria-hidden="true" /> Tasks</Link>
                                    <Link href={`${base}/workflows`} className="db-nav-tab"><WorkflowIcon style={{ width: 15, height: 15 }} aria-hidden="true" /> Workflows</Link>
                                </CardContent>
                            </Card>
                        );
                    })}
                </div>
            )}
        </div>
    );
}
