import { useEffect, useState, type FormEvent } from "react";
import { Badge } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@moonwitness/ui/components/select";
import { Textarea } from "@moonwitness/ui/components/textarea";
import { useApp } from "../context/AppContext";
import { pb } from "../lib/pb";
import type { CommentRecord, TaskRecord } from "../lib/types";
import { useWorkspaceOrg } from "./agents/useWorkspaceOrg";

const STATUSES: readonly TaskRecord["status"][] = ["backlog", "todo", "in_progress", "review", "done"];
const SCOPES = ["all", "organization", "workspace", "repository"] as const;
type ScopeFilter = typeof SCOPES[number];

export function TasksPage() {
    const { activeProject, user, isMaintainer, notify, notifyError } = useApp();
    const [tasks, setTasks] = useState<readonly TaskRecord[]>([]);
    const [view, setView] = useState<"kanban" | "list">("kanban");
    const [selected, setSelected] = useState<TaskRecord | null>(null);
    const [comments, setComments] = useState<readonly CommentRecord[]>([]);
    const [newComment, setNewComment] = useState("");
    const [showNew, setShowNew] = useState(false);
    const [title, setTitle] = useState("");
    const [wave, setWave] = useState("W1");
    const [globs, setGlobs] = useState("");
    const [priority, setPriority] = useState<TaskRecord["priority"]>("medium");
    const [scopeFilter, setScopeFilter] = useState<ScopeFilter>("all");
    const orgId = useWorkspaceOrg(activeProject?.id);

    async function loadTasks() {
        if (!activeProject) return;
        try {
            // Organization tickets carry no workspace, so the list has to ask for
            // both or the org scope chip would always be empty.
            const list = await pb.collection("tasks").getFullList<TaskRecord>({
                sort: "-created",
                filter: orgId
                    ? pb.filter("project={:p} || organization={:o}", { p: activeProject.id, o: orgId })
                    : pb.filter("project={:p}", { p: activeProject.id }),
            });
            setTasks(list);
        } catch (err) {
            notifyError(err);
        }
    }

    useEffect(() => {
        void loadTasks();
    }, [activeProject?.id, orgId]);

    async function createTask(e: FormEvent) {
        e.preventDefault();
        if (!activeProject || !user || !title.trim()) return;
        try {
            await pb.collection("tasks").create({
                project: activeProject.id,
                author: user.id,
                title: title.trim(),
                type: "task",
                status: "todo",
                priority,
                wave: wave.trim(),
                ownerGlobs: globs.split(",").map((s) => s.trim()).filter(Boolean),
            });
            setTitle("");
            setGlobs("");
            setShowNew(false);
            notify("Task created");
            await loadTasks();
        } catch (err) {
            notifyError(err);
        }
    }

    async function moveStatus(task: TaskRecord, status: TaskRecord["status"]) {
        try {
            await pb.collection("tasks").update(task.id, { status });
            notify(`Moved to ${status}`);
            await loadTasks();
        } catch (err) {
            notifyError(err);
        }
    }

    async function openTaskDetail(task: TaskRecord) {
        setSelected(task);
        try {
            const list = await pb.collection("taskComments").getFullList<CommentRecord>({
                sort: "created",
                filter: pb.filter("task={:t}", { t: task.id }),
            });
            setComments(list);
        } catch {
            setComments([]);
        }
    }

    async function postComment(e: FormEvent) {
        e.preventDefault();
        if (!selected || !user || !newComment.trim()) return;
        try {
            await pb.collection("taskComments").create({ task: selected.id, author: user.id, content: newComment.trim() });
            setNewComment("");
            await openTaskDetail(selected);
        } catch (err) {
            notifyError(err);
        }
    }

    const filteredTasks = tasks.filter((task) => {
        if (scopeFilter === "all") return true;
        return task.scope === scopeFilter;
    });

    return (
        <div className="db-stack">
            <div className="db-between">
                <div className="db-row">
                    <h2 style={{ margin: 0 }}>Tasks &amp; Kanban</h2>
                    <Button size="xs" variant={view === "kanban" ? "default" : "outline"} onClick={() => setView("kanban")}>Kanban</Button>
                    <Button size="xs" variant={view === "list" ? "default" : "outline"} onClick={() => setView("list")}>List</Button>
                </div>
                <div className="db-row">
                    <Select value={scopeFilter} onValueChange={(v) => setScopeFilter(v as ScopeFilter)}>
                        <SelectTrigger className="w-[160px]">
                            <SelectValue placeholder="Scope" />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem value="all">All</SelectItem>
                            <SelectItem value="organization">Organization</SelectItem>
                            <SelectItem value="workspace">Workspace</SelectItem>
                            <SelectItem value="repository">Repository</SelectItem>
                        </SelectContent>
                    </Select>
                </div>
                {user && <Button size="sm" onClick={() => setShowNew((v) => !v)}>{showNew ? "Cancel" : "New Task"}</Button>}
            </div>

            {showNew && (
                <Card padding="sm">
                    <form className="db-row" onSubmit={(e) => void createTask(e)}>
                        <Input size="sm" required value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Task title" />
                        <Input size="sm" value={wave} onChange={(e) => setWave(e.target.value)} placeholder="Wave (W1)" />
                        <Input size="sm" value={globs} onChange={(e) => setGlobs(e.target.value)} placeholder="ownerGlobs (src/*.go)" />
                        <select className="db-select" value={priority} onChange={(e) => setPriority(e.target.value as TaskRecord["priority"])}>
                            <option value="low">low</option>
                            <option value="medium">medium</option>
                            <option value="high">high</option>
                            <option value="urgent">urgent</option>
                        </select>
                        <Button size="sm" type="submit">Add Task</Button>
                    </form>
                </Card>
            )}

            {view === "kanban" ? (
                <div className="db-kanban">
                    {STATUSES.map((colStatus) => {
                        const colTasks = filteredTasks.filter((t) => t.status === colStatus);
                        return (
                            <div key={colStatus} className="db-kanban-col">
                                <div className="db-between">
                                    <strong>{colStatus.replace("_", " ").toUpperCase()}</strong>
                                    <Badge variant="default">{colTasks.length}</Badge>
                                </div>
                                {colTasks.map((task) => (
                                    <Card key={task.id} padding="sm" onClick={() => void openTaskDetail(task)} style={{ cursor: "pointer" }}>
                                        <div className="db-stack">
                                            <div className="db-row">
                                                {task.wave && <Badge variant="cyan">{task.wave}</Badge>}
                                                <Badge variant={task.priority === "urgent" ? "destructive" : "default"}>{task.priority}</Badge>
                                            </div>
                                            <strong>{task.title}</strong>
                                            {task.leasedBy && <Badge variant="warning">Agent: {task.leasedBy}</Badge>}
                                            {task.proofHash && <Badge variant="success">Proof: {task.proofHash.slice(0, 8)}</Badge>}
                                            {isMaintainer && (
                                                <div className="db-row" onClick={(e) => e.stopPropagation()}>
                                                    {colStatus !== "done" && (
                                                        <Button size="xs" variant="outline" onClick={() => void moveStatus(task, STATUSES[Math.min(STATUSES.indexOf(colStatus) + 1, STATUSES.length - 1)]!)}>
                                                            Advance -&gt;
                                                        </Button>
                                                    )}
                                                </div>
                                            )}
                                        </div>
                                    </Card>
                                ))}
                            </div>
                        );
                    })}
                </div>
            ) : (
                <Card padding="sm">
                    <table className="db-table">
                        <thead><tr><th>ID</th><th>Title</th><th>Wave</th><th>Status</th><th>Lease / Proof</th></tr></thead>
                        <tbody>
                            {filteredTasks.map((task) => (
                                <tr key={task.id} onClick={() => void openTaskDetail(task)} style={{ cursor: "pointer" }}>
                                    <td className="db-mono">{task.id}</td>
                                    <td>{task.title}</td>
                                    <td>{task.wave || "-"}</td>
                                    <td><Badge variant="primary">{task.status}</Badge></td>
                                    <td className="db-mono">{task.proofHash ? `proof:${task.proofHash.slice(0, 8)}` : task.leasedBy || "-"}</td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </Card>
            )}

            {selected && (
                <Card padding="md">
                    <CardHeader>
                        <div className="db-between">
                            <CardTitle>{selected.title}</CardTitle>
                            <Button size="xs" variant="ghost" onClick={() => setSelected(null)}>Close</Button>
                        </div>
                        <CardDescription className="db-mono">#{selected.id} · globs: {selected.ownerGlobs?.join(", ") || "(none)"}</CardDescription>
                    </CardHeader>
                    <CardContent className="db-stack">
                        {comments.map((c) => (
                            <div key={c.id} className="db-clone-box"><span>{c.content}</span></div>
                        ))}
                        {user && (
                            <form className="db-stack" onSubmit={(e) => void postComment(e)}>
                                <Textarea size="sm" rows={2} value={newComment} onChange={(e) => setNewComment(e.target.value)} placeholder="Write a comment..." />
                                <div><Button size="sm" type="submit">Post Comment</Button></div>
                            </form>
                        )}
                    </CardContent>
                </Card>
            )}
        </div>
    );
}
