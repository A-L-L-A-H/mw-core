import { useState, type FormEvent } from "react";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import { pb } from "../../lib/pb";

interface Props {
    readonly authorId: string;
    readonly organizationId: string;
    readonly projectId: string;
    readonly canOperate: boolean;
    readonly isMaintainer: boolean;
    readonly onCreated: () => Promise<void>;
    readonly notify: (message: string) => void;
    readonly notifyError: (err: unknown) => void;
}

type Scope = "organization" | "workspace";

/** Quick ticket composer for org- and workspace-level work inside Control Room. */
export function TicketComposer({
    authorId, organizationId, projectId, canOperate, isMaintainer, onCreated, notify, notifyError,
}: Props) {
    const [open, setOpen] = useState(false);
    const [scope, setScope] = useState<Scope>("workspace");

    // tasks.createRule allows non-maintainers only when neither organization nor
    // assignee/milestone/labels are supplied, so the org scope is a maintainer
    // action. Hiding it avoids a form that can only fail.
    const scopes: readonly Scope[] = isMaintainer ? ["workspace", "organization"] : ["workspace"];
    const [title, setTitle] = useState("");

    if (!canOperate) return null;

    async function create(e: FormEvent) {
        e.preventDefault();
        if (!title.trim()) return;
        try {
            await pb.collection("tasks").create({
                title: title.trim(),
                type: "task",
                status: "todo",
                priority: "medium",
                author: authorId,
                scope,
                ...(scope === "organization" ? { organization: organizationId } : { project: projectId }),
            });
            setTitle("");
            setOpen(false);
            notify("Ticket created");
            await onCreated();
        } catch (err) {
            notifyError(err);
        }
    }

    if (!open) {
        return (
            <div className="db-row">
                <Button size="xs" onClick={() => setOpen(true)}>+ New Ticket</Button>
            </div>
        );
    }

    return (
        <Card padding="sm">
            <CardHeader>
                <div className="db-between">
                    <CardTitle>New ticket</CardTitle>
                    <Button size="xs" variant="outline" onClick={() => setOpen(false)}>Close</Button>
                </div>
                <CardDescription>Organization and workspace tickets skip the repository lease.</CardDescription>
            </CardHeader>
            <CardContent>
                <form className="db-stack" onSubmit={(e) => void create(e)}>
                    <div className="db-row">
                        <label className="db-muted">Scope</label>
                        <select
                            className="db-select"
                            value={scope}
                            onChange={(e) => setScope(e.target.value as Scope)}
                        >
                            {scopes.map((option) => (
                                <option key={option} value={option}>
                                    {option === "organization" ? "Organization" : "Workspace"}
                                </option>
                            ))}
                        </select>
                    </div>
                    <Input
                        size="sm"
                        value={title}
                        onChange={(e) => setTitle(e.target.value)}
                        placeholder="What needs doing?"
                    />
                    <Button size="xs" type="submit" disabled={!title.trim()}>Create</Button>
                </form>
            </CardContent>
        </Card>
    );
}
