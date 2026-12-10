import { useEffect, useState, type FormEvent } from "react";
import { Badge } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import { Textarea } from "@moonwitness/ui/components/textarea";
import { useApp } from "../context/AppContext";
import { pb } from "../lib/pb";
import type { CommentRecord, DiscussionRecord } from "../lib/types";

export function DiscussionsPage() {
    const { activeProject, user, isMaintainer, loadProject, notify, notifyError } = useApp();
    const categories = activeProject?.expand?.categories_via_project ?? [];
    const [selectedCatId, setSelectedCatId] = useState("");
    const [discussions, setDiscussions] = useState<readonly DiscussionRecord[]>([]);
    const [activeDisc, setActiveDisc] = useState<DiscussionRecord | null>(null);
    const [comments, setComments] = useState<readonly CommentRecord[]>([]);
    const [newTitle, setNewTitle] = useState("");
    const [newContent, setNewContent] = useState("");
    const [newCatName, setNewCatName] = useState("");
    const [reply, setReply] = useState("");

    async function loadDiscussions() {
        if (!activeProject) return;
        try {
            const list = await pb.collection("discussions").getFullList<DiscussionRecord>({
                sort: "-created",
                filter: pb.filter("category.project={:p}", { p: activeProject.id }),
            });
            setDiscussions(list);
        } catch (err) {
            notifyError(err);
        }
    }

    useEffect(() => {
        void loadDiscussions();
        if (!selectedCatId && categories[0]?.id) setSelectedCatId(categories[0].id);
    }, [activeProject?.id]);

    async function createCategory(e: FormEvent) {
        e.preventDefault();
        if (!activeProject || !newCatName.trim()) return;
        try {
            await pb.collection("categories").create({ project: activeProject.id, name: newCatName.trim() });
            setNewCatName("");
            notify("Category added");
            await loadProject(activeProject.name);
        } catch (err) {
            notifyError(err);
        }
    }

    async function createDiscussion(e: FormEvent) {
        e.preventDefault();
        const cat = selectedCatId || categories[0]?.id;
        if (!user || !cat || !newTitle.trim()) return;
        try {
            await pb.collection("discussions").create({
                category: cat,
                author: user.id,
                title: newTitle.trim(),
                content: newContent.trim(),
            });
            setNewTitle("");
            setNewContent("");
            notify("Discussion created");
            await loadDiscussions();
        } catch (err) {
            notifyError(err);
        }
    }

    async function openThread(d: DiscussionRecord) {
        setActiveDisc(d);
        try {
            const list = await pb.collection("comments").getFullList<CommentRecord>({
                sort: "created",
                filter: pb.filter("discussion={:id}", { id: d.id }),
            });
            setComments(list);
        } catch {
            setComments([]);
        }
    }

    async function sendReply(e: FormEvent) {
        e.preventDefault();
        if (!user || !activeDisc || !reply.trim()) return;
        try {
            await pb.collection("comments").create({ discussion: activeDisc.id, author: user.id, content: reply.trim() });
            setReply("");
            await openThread(activeDisc);
        } catch (err) {
            notifyError(err);
        }
    }

    return (
        <div className="db-stack">
            <div className="db-between">
                <h2 style={{ margin: 0 }}>Discussions &amp; RFCs</h2>
                {isMaintainer && (
                    <form className="db-row" onSubmit={(e) => void createCategory(e)}>
                        <Input size="sm" value={newCatName} onChange={(e) => setNewCatName(e.target.value)} placeholder="New category" />
                        <Button size="sm" type="submit" variant="outline">Add Category</Button>
                    </form>
                )}
            </div>

            {user && categories.length > 0 && (
                <Card padding="sm">
                    <form className="db-stack" onSubmit={(e) => void createDiscussion(e)}>
                        <div className="db-row">
                            <select className="db-select" value={selectedCatId || categories[0]?.id || ""} onChange={(e) => setSelectedCatId(e.target.value)}>
                                {categories.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
                            </select>
                            <Input size="sm" required value={newTitle} onChange={(e) => setNewTitle(e.target.value)} placeholder="Discussion title" />
                        </div>
                        <Textarea size="sm" rows={2} value={newContent} onChange={(e) => setNewContent(e.target.value)} placeholder="Body (Markdown)" />
                        <div><Button size="sm" type="submit">Start Discussion</Button></div>
                    </form>
                </Card>
            )}

            <div className="db-grid-2">
                <div className="db-stack">
                    {discussions.map((d) => (
                        <Card key={d.id} padding="sm" onClick={() => void openThread(d)} style={{ cursor: "pointer" }}>
                            <div className="db-between">
                                <strong>{d.title}</strong>
                                <Badge variant={d.closed ? "default" : "success"}>{d.closed ? "closed" : "open"}</Badge>
                            </div>
                        </Card>
                    ))}
                </div>

                {activeDisc && (
                    <Card padding="md">
                        <CardHeader>
                            <CardTitle>{activeDisc.title}</CardTitle>
                            <CardDescription>{activeDisc.created}</CardDescription>
                        </CardHeader>
                        <CardContent className="db-stack">
                            {activeDisc.content && <pre className="db-pre">{activeDisc.content}</pre>}
                            {comments.map((c) => <div key={c.id} className="db-clone-box">{c.content}</div>)}
                            {user && (
                                <form className="db-stack" onSubmit={(e) => void sendReply(e)}>
                                    <Textarea size="sm" rows={2} value={reply} onChange={(e) => setReply(e.target.value)} placeholder="Add comment..." />
                                    <div><Button size="sm" type="submit">Reply</Button></div>
                                </form>
                            )}
                        </CardContent>
                    </Card>
                )}
            </div>
        </div>
    );
}
