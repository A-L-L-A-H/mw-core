import { useEffect, useState, type FormEvent } from "react";
import { Alert, AlertDescription, AlertTitle } from "@moonwitness/ui/components/alert";
import { Badge } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@moonwitness/ui/components/tabs";
import { ArchiveIcon, BookOpenIcon, DocumentIcon, KeyIcon } from "@moonwitness/ui/icons";
import { useApp } from "../context/AppContext";
import { apiSend, getArchiveUrl, getHttpCloneUrl, getSshCloneUrl, pb } from "../lib/pb";
import { Link } from "../lib/router";
import type { RepoRef, RepoTreeEntry } from "../lib/types";
import { CodeCommitsReleases } from "./CodeCommitsReleases";

export function CodePage({ initialRepoName }: { readonly initialRepoName?: string }) {
    const { activeProject, isMaintainer, fileToken, loadProject, notify, notifyError } = useApp();
    const repos = activeProject?.expand?.repositories_via_project ?? [];
    const [selectedRepoName, setSelectedRepoName] = useState(initialRepoName ?? "");
    const activeRepo = repos.find((r) => r.name === selectedRepoName) ?? repos[0] ?? null;

    const [refs, setRefs] = useState<{ branches: RepoRef[]; tags: RepoRef[] }>({ branches: [], tags: [] });
    const [rev, setRev] = useState("HEAD");
    const [dirPath, setDirPath] = useState("");
    const [tree, setTree] = useState<RepoTreeEntry | null>(null);
    const [filePath, setFilePath] = useState("");
    const [fileText, setFileText] = useState("");
    const [cloneProto, setCloneProto] = useState<"ssh" | "http">(() => (isMaintainer ? "ssh" : "http"));
    const [showNewRepo, setShowNewRepo] = useState(false);
    const [newRepoName, setNewRepoName] = useState("");
    const [newRepoPrivate, setNewRepoPrivate] = useState(false);

    useEffect(() => {
        if (initialRepoName) setSelectedRepoName(initialRepoName);
    }, [initialRepoName]);

    useEffect(() => {
        if (!activeProject || !activeRepo) return;
        const p = encodeURIComponent(activeProject.name);
        const r = encodeURIComponent(activeRepo.name);
        void apiSend<{ branches?: RepoRef[]; tags?: RepoRef[] }>(`/api/git/${p}/${r}/refs`)
            .then((res) => setRefs({ branches: res.branches ?? [], tags: res.tags ?? [] }))
            .catch(() => setRefs({ branches: [], tags: [] }));
    }, [activeProject?.name, activeRepo?.name]);

    useEffect(() => {
        if (!activeProject || !activeRepo) return;
        const p = encodeURIComponent(activeProject.name);
        const r = encodeURIComponent(activeRepo.name);
        const cleanPath = dirPath.replace(/^\/+/, "");
        void apiSend<RepoTreeEntry>(`/api/git/${p}/${r}/tree/${cleanPath}?rev=${encodeURIComponent(rev || "HEAD")}`)
            .then((res) => setTree(res))
            .catch((err) => {
                setTree(null);
                notifyError(err);
            });
    }, [activeProject?.name, activeRepo?.name, dirPath, rev]);

    async function openFile(path: string) {
        if (!activeProject || !activeRepo) return;
        setFilePath(path);
        const p = encodeURIComponent(activeProject.name);
        const r = encodeURIComponent(activeRepo.name);
        let url = pb.buildURL(`/api/git/${p}/${r}/content/${path}?rev=${encodeURIComponent(rev || "HEAD")}`);
        if (activeRepo.private && fileToken) url += `&token=${encodeURIComponent(fileToken)}`;
        try {
            const res = await fetch(url);
            setFileText(await res.text());
        } catch (err) {
            notifyError(err);
        }
    }

    async function createRepo(e: FormEvent) {
        e.preventDefault();
        if (!activeProject || !newRepoName.trim()) return;
        try {
            const slug = newRepoName.trim().toLowerCase().replace(/[^a-z0-9._-]/g, "-");
            await pb.collection("repositories").create({
                project: activeProject.id,
                name: slug,
                private: newRepoPrivate,
            });
            setNewRepoName("");
            setShowNewRepo(false);
            notify(`Repository "${slug}" initialized on disk`);
            await loadProject(activeProject.name);
            setSelectedRepoName(slug);
        } catch (err) {
            notifyError(err);
        }
    }

    if (!activeProject) return null;

    const cloneUrl = activeRepo
        ? cloneProto === "ssh"
            ? getSshCloneUrl(activeProject.name, activeRepo.name)
            : getHttpCloneUrl(activeProject.name, activeRepo.name)
        : "";

    async function copyClone() {
        await navigator.clipboard.writeText(`git clone ${cloneUrl}`);
        notify("Copied git clone command");
    }

    return (
        <div className="db-stack">
            <div className="db-between">
                <div className="db-row">
                    <h2 style={{ margin: 0 }}>Git Repositories</h2>
                    {repos.length > 0 && (
                        <select className="db-select" value={activeRepo?.name ?? ""} onChange={(e) => { setSelectedRepoName(e.target.value); setDirPath(""); setFilePath(""); }}>
                            {repos.map((r) => <option key={r.id} value={r.name}>{r.name}{r.private ? " (private)" : ""}</option>)}
                        </select>
                    )}
                    {activeRepo && (
                        <select className="db-select" value={rev} onChange={(e) => { setRev(e.target.value); setFilePath(""); }}>
                            <option value="HEAD">HEAD (default branch)</option>
                            {refs.branches.map((b) => <option key={b.name} value={b.name}>branch: {b.name.replace("refs/heads/", "")}</option>)}
                            {refs.tags.map((t) => <option key={t.name} value={t.name}>tag: {t.name.replace("refs/tags/", "")}</option>)}
                        </select>
                    )}
                </div>
                {isMaintainer && (
                    <Button size="sm" onClick={() => setShowNewRepo((v) => !v)}>{showNewRepo ? "Cancel" : "New Repository"}</Button>
                )}
            </div>

            {showNewRepo && isMaintainer && (
                <Card padding="sm">
                    <form className="db-row" onSubmit={(e) => void createRepo(e)}>
                        <Input size="sm" required value={newRepoName} onChange={(e) => setNewRepoName(e.target.value)} placeholder="Repository name (e.g. core)" />
                        <label className="db-row"><input type="checkbox" checked={newRepoPrivate} onChange={(e) => setNewRepoPrivate(e.target.checked)} /> Private</label>
                        <Button size="sm" type="submit">Create Git Repo</Button>
                    </form>
                </Card>
            )}

            {!activeRepo ? (
                <Alert variant="info">
                    <AlertTitle>No Git Repositories Yet</AlertTitle>
                    <AlertDescription>Create a repository above to push code via SSH (:8022) or HTTP.</AlertDescription>
                </Alert>
            ) : (
                <>
                    <div className="db-clone-box">
                        <Badge variant="primary">{cloneProto.toUpperCase()}</Badge>
                        <Button size="xs" variant={cloneProto === "ssh" ? "default" : "outline"} onClick={() => setCloneProto("ssh")}>SSH (Push)</Button>
                        <Button size="xs" variant={cloneProto === "http" ? "default" : "outline"} onClick={() => setCloneProto("http")}>HTTP (Read)</Button>
                        <code className="db-mono" style={{ flex: 1 }}>git clone {cloneUrl}</code>
                        <Button size="xs" variant="secondary" onClick={() => void copyClone()}>Copy</Button>
                        <a className="db-nav-tab" href={getArchiveUrl(activeProject.name, activeRepo.name, rev, !!activeRepo.private, fileToken)}>
                            <ArchiveIcon style={{ width: 15, height: 15 }} aria-hidden="true" /> ZIP
                        </a>
                        <Link href="/settings" className="db-nav-tab"><KeyIcon style={{ width: 15, height: 15 }} aria-hidden="true" /> SSH Keys</Link>
                    </div>

                    <Tabs defaultValue="files">
                        <TabsList>
                            <TabsTrigger value="files">Files</TabsTrigger>
                            <TabsTrigger value="commits">Commits</TabsTrigger>
                            <TabsTrigger value="releases">Releases</TabsTrigger>
                        </TabsList>

                        <TabsContent value="files" className="db-stack">
                            {tree && !tree.children?.length && !dirPath ? (
                                <Card padding="sm">
                                    <CardHeader><CardTitle>Empty Repository — Quick Push</CardTitle></CardHeader>
                                    <CardContent>
                                        <pre className="db-pre">{`git init\ngit add .\ngit commit -m "chore: initial commit"\ngit branch -M main\ngit remote add origin ${getSshCloneUrl(activeProject.name, activeRepo.name)}\ngit push -u origin main`}</pre>
                                    </CardContent>
                                </Card>
                            ) : (
                                <div className="db-grid-2">
                                    <Card padding="sm">
                                        <CardHeader>
                                            <div className="db-between">
                                                <CardTitle>Tree: /{dirPath}</CardTitle>
                                                {dirPath && (
                                                    <Button size="xs" variant="outline" onClick={() => setDirPath(dirPath.split("/").slice(0, -1).join("/"))}>Up ..</Button>
                                                )}
                                            </div>
                                        </CardHeader>
                                        <CardContent>
                                            {(tree?.children ?? []).map((entry) => (
                                                <button
                                                    key={entry.path}
                                                    type="button"
                                                    className="db-tree-row"
                                                    onClick={() => (entry.isDir ? setDirPath(entry.path) : void openFile(entry.path))}
                                                >
                                                    {entry.isDir
                                                        ? <BookOpenIcon style={{ width: 15, height: 15 }} aria-hidden="true" />
                                                        : <DocumentIcon style={{ width: 15, height: 15 }} aria-hidden="true" />}
                                                    <span>{entry.path.split("/").pop()}</span>
                                                </button>
                                            ))}
                                        </CardContent>
                                    </Card>

                                    <Card padding="sm">
                                        <CardHeader><CardTitle>{filePath || "Select a file to view"}</CardTitle></CardHeader>
                                        <CardContent>
                                            {filePath ? <pre className="db-pre">{fileText}</pre> : <p className="db-muted">Click any file on the left to inspect its contents.</p>}
                                        </CardContent>
                                    </Card>
                                </div>
                            )}
                        </TabsContent>

                        <TabsContent value="commits">
                            <CodeCommitsReleases mode="commits" project={activeProject} repo={activeRepo} rev={rev} />
                        </TabsContent>

                        <TabsContent value="releases">
                            <CodeCommitsReleases mode="releases" project={activeProject} repo={activeRepo} rev={rev} />
                        </TabsContent>
                    </Tabs>
                </>
            )}
        </div>
    );
}
