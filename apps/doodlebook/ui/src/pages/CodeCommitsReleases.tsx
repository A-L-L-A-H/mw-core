import { useEffect, useState, type FormEvent } from "react";
import { Badge } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import { Textarea } from "@moonwitness/ui/components/textarea";
import { useApp } from "../context/AppContext";
import { apiSend, pb } from "../lib/pb";
import type { CommitData, ProjectRecord, ReleaseRecord, RepositoryRecord } from "../lib/types";

interface Props {
    readonly mode: "commits" | "releases";
    readonly project: ProjectRecord;
    readonly repo: RepositoryRecord;
    readonly rev: string;
}

export function CodeCommitsReleases({ mode, project, repo, rev }: Props) {
    const { isMaintainer, fileToken, notify, notifyError } = useApp();
    const [commits, setCommits] = useState<readonly CommitData[]>([]);
    const [selectedHash, setSelectedHash] = useState("");
    const [diffText, setDiffText] = useState("");
    const [releases, setReleases] = useState<readonly ReleaseRecord[]>([]);
    const [tag, setTag] = useState("");
    const [title, setTitle] = useState("");
    const [description, setDescription] = useState("");

    useEffect(() => {
        if (mode !== "commits") return;
        const p = encodeURIComponent(project.name);
        const r = encodeURIComponent(repo.name);
        void apiSend<CommitData[]>(`/api/git/${p}/${r}/commits?rev=${encodeURIComponent(rev || "HEAD")}`)
            .then((res) => setCommits(res ?? []))
            .catch(() => setCommits([]));
    }, [mode, project.name, repo.name, rev]);

    async function loadReleases() {
        try {
            const list = await pb.collection("releases").getFullList<ReleaseRecord>({
                sort: "-created",
                filter: pb.filter("project={:p} && repository={:r}", { p: project.id, r: repo.id }),
            });
            setReleases(list);
        } catch {
            setReleases([]);
        }
    }

    useEffect(() => {
        if (mode === "releases") void loadReleases();
    }, [mode, project.id, repo.id]);

    async function viewDiff(hash: string) {
        setSelectedHash(hash);
        const p = encodeURIComponent(project.name);
        const r = encodeURIComponent(repo.name);
        let url = pb.buildURL(`/api/git/${p}/${r}/commits/${hash}/diff`);
        if (repo.private && fileToken) url += `?token=${encodeURIComponent(fileToken)}`;
        try {
            const res = await fetch(url);
            setDiffText(await res.text());
        } catch (err) {
            notifyError(err);
        }
    }

    async function createRelease(e: FormEvent) {
        e.preventDefault();
        if (!tag.trim()) return;
        try {
            await pb.collection("releases").create({
                project: project.id,
                repository: repo.id,
                tag: tag.trim(),
                title: title.trim() || tag.trim(),
                description: description.trim(),
            });
            setTag("");
            setTitle("");
            setDescription("");
            notify("Release published");
            await loadReleases();
        } catch (err) {
            notifyError(err);
        }
    }

    if (mode === "commits") {
        return (
            <div className="db-stack">
                {commits.length === 0 ? (
                    <p className="db-muted">No commits on this branch yet.</p>
                ) : (
                    commits.map((c) => (
                        <Card key={c.hash} padding="sm">
                            <div className="db-between">
                                <div>
                                    <strong>{c.message.split("\n")[0]}</strong>
                                    <div className="db-muted">{c.author} · {c.date}</div>
                                </div>
                                <div className="db-row">
                                    <Badge variant="cyan" className="db-mono">{c.hash.slice(0, 7)}</Badge>
                                    {!c.isRoot && (
                                        <Button size="xs" variant="outline" onClick={() => void viewDiff(c.hash)}>Diff</Button>
                                    )}
                                </div>
                            </div>
                            {selectedHash === c.hash && diffText && (
                                <pre className="db-pre" style={{ marginTop: 8 }}>
                                    {diffText.split("\n").map((line, i) => {
                                        const cls = line.startsWith("+") ? "db-diff-add" : line.startsWith("-") ? "db-diff-del" : line.startsWith("@@") ? "db-diff-hunk" : "";
                                        return <span key={i} className={`db-diff-line ${cls}`}>{line}</span>;
                                    })}
                                </pre>
                            )}
                        </Card>
                    ))
                )}
            </div>
        );
    }

    return (
        <div className="db-stack">
            {isMaintainer && (
                <Card padding="sm">
                    <CardHeader><CardTitle>Publish Release</CardTitle></CardHeader>
                    <CardContent>
                        <form className="db-stack" onSubmit={(e) => void createRelease(e)}>
                            <div className="db-row">
                                <Input size="sm" required value={tag} onChange={(e) => setTag(e.target.value)} placeholder="Tag (e.g. v1.0.0)" />
                                <Input size="sm" value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Release title" />
                            </div>
                            <Textarea size="sm" rows={2} value={description} onChange={(e) => setDescription(e.target.value)} placeholder="Release notes" />
                            <div><Button size="sm" type="submit">Create Release</Button></div>
                        </form>
                    </CardContent>
                </Card>
            )}
            {releases.length === 0 ? (
                <p className="db-muted">No releases yet.</p>
            ) : (
                releases.map((rel) => (
                    <Card key={rel.id} padding="sm">
                        <CardHeader>
                            <div className="db-between">
                                <CardTitle>{rel.title || rel.tag}</CardTitle>
                                <Badge variant="primary">{rel.tag}</Badge>
                            </div>
                            <CardDescription>{rel.created}</CardDescription>
                        </CardHeader>
                        {rel.description && <CardContent><pre className="db-pre">{rel.description}</pre></CardContent>}
                    </Card>
                ))
            )}
        </div>
    );
}
