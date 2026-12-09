import { useEffect, useState, type FormEvent } from "react";
import { Badge } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import { Textarea } from "@moonwitness/ui/components/textarea";
import { useApp } from "../context/AppContext";
import { apiSend, pb } from "../lib/pb";
import type { ReviewDiffFile, ReviewRecord } from "../lib/types";

export function ReviewsPage() {
    const { activeProject, user, isMaintainer, notify, notifyError } = useApp();
    const repos = activeProject?.expand?.repositories_via_project ?? [];
    const [reviews, setReviews] = useState<readonly ReviewRecord[]>([]);
    const [filter, setFilter] = useState<"open" | "merged" | "closed" | "all">("open");
    const [selected, setSelected] = useState<ReviewRecord | null>(null);
    const [diffs, setDiffs] = useState<readonly ReviewDiffFile[]>([]);
    const [showNew, setShowNew] = useState(false);
    const [repoId, setRepoId] = useState("");
    const [title, setTitle] = useState("");
    const [sourceBranch, setSourceBranch] = useState("dev");
    const [targetBranch, setTargetBranch] = useState("main");
    const [description, setDescription] = useState("");

    async function load() {
        if (!activeProject) return;
        try {
            const list = await pb.collection("reviews").getFullList<ReviewRecord>({
                sort: "-created",
                filter: pb.filter("project={:p}", { p: activeProject.id }),
            });
            setReviews(list);
        } catch (err) {
            notifyError(err);
        }
    }

    useEffect(() => {
        void load();
        if (!repoId && repos[0]?.id) setRepoId(repos[0].id);
    }, [activeProject?.id]);

    async function createReview(e: FormEvent) {
        e.preventDefault();
        if (!activeProject || !user || !repoId || !title.trim()) return;
        try {
            await pb.collection("reviews").create({
                project: activeProject.id,
                repository: repoId,
                author: user.id,
                title: title.trim(),
                description: description.trim(),
                sourceBranch: sourceBranch.trim(),
                targetBranch: targetBranch.trim(),
                status: "open",
            });
            setTitle("");
            setDescription("");
            setShowNew(false);
            notify("Code review opened");
            await load();
        } catch (err) {
            notifyError(err);
        }
    }

    async function inspectReview(rev: ReviewRecord) {
        setSelected(rev);
        try {
            const res = await apiSend<ReviewDiffFile[]>(`/api/reviews/${encodeURIComponent(rev.id)}/diff`);
            setDiffs(Array.isArray(res) ? res : []);
        } catch (err) {
            setDiffs([]);
            notifyError(err);
        }
    }

    async function mergeReview(reviewId: string) {
        try {
            const res = await apiSend<{ mergeCommit: string }>(`/api/reviews/${encodeURIComponent(reviewId)}/merge`, "POST");
            notify(`Merged cleanly (${res.mergeCommit.slice(0, 7)})`);
            setSelected(null);
            await load();
        } catch (err) {
            notifyError(err);
        }
    }

    const visible = reviews.filter((r) => filter === "all" || r.status === filter);

    return (
        <div className="db-stack">
            <div className="db-between">
                <div className="db-row">
                    <h2 style={{ margin: 0 }}>Code Reviews &amp; Merge Requests</h2>
                    {(["open", "merged", "closed", "all"] as const).map((s) => (
                        <Button key={s} size="xs" variant={filter === s ? "default" : "outline"} onClick={() => setFilter(s)}>{s}</Button>
                    ))}
                </div>
                {user && <Button size="sm" onClick={() => setShowNew((v) => !v)}>{showNew ? "Cancel" : "New Review"}</Button>}
            </div>

            {showNew && (
                <Card padding="sm">
                    <form className="db-stack" onSubmit={(e) => void createReview(e)}>
                        <div className="db-row">
                            <select className="db-select" value={repoId} onChange={(e) => setRepoId(e.target.value)}>
                                {repos.map((r) => <option key={r.id} value={r.id}>{r.name}</option>)}
                            </select>
                            <Input size="sm" required value={sourceBranch} onChange={(e) => setSourceBranch(e.target.value)} placeholder="Source branch (dev)" />
                            <Input size="sm" required value={targetBranch} onChange={(e) => setTargetBranch(e.target.value)} placeholder="Target branch (main)" />
                        </div>
                        <Input size="sm" required value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Review title" />
                        <Textarea size="sm" rows={2} value={description} onChange={(e) => setDescription(e.target.value)} placeholder="Description" />
                        <div><Button size="sm" type="submit">Open Merge Request</Button></div>
                    </form>
                </Card>
            )}

            <div className="db-grid-2">
                <div className="db-stack">
                    {visible.map((rev) => (
                        <Card key={rev.id} padding="sm">
                            <div className="db-between">
                                <div>
                                    <strong>{rev.title}</strong>
                                    <div className="db-mono db-muted">{rev.sourceBranch} -&gt; {rev.targetBranch}</div>
                                </div>
                                <div className="db-row">
                                    <Badge variant={rev.status === "merged" ? "success" : "primary"}>{rev.status}</Badge>
                                    <Button size="xs" variant="outline" onClick={() => void inspectReview(rev)}>View Diff</Button>
                                </div>
                            </div>
                        </Card>
                    ))}
                </div>

                {selected && (
                    <Card padding="sm">
                        <CardHeader>
                            <div className="db-between">
                                <CardTitle>{selected.title}</CardTitle>
                                {isMaintainer && selected.status === "open" && (
                                    <Button size="xs" onClick={() => void mergeReview(selected.id)}>Merge Now</Button>
                                )}
                            </div>
                            <CardDescription className="db-mono">{selected.sourceBranch} -&gt; {selected.targetBranch}</CardDescription>
                        </CardHeader>
                        <CardContent className="db-stack">
                            {diffs.length === 0 ? <p className="db-muted">No file diff lines returned.</p> : diffs.map((d) => (
                                <div key={d.path}>
                                    <strong className="db-mono">{d.path}</strong>
                                    <pre className="db-pre">{d.patch}</pre>
                                </div>
                            ))}
                        </CardContent>
                    </Card>
                )}
            </div>
        </div>
    );
}
