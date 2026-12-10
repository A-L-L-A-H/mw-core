import { useEffect, useState } from "react";
import { Badge } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import { useApp } from "../context/AppContext";
import { apiSend } from "../lib/pb";

interface MemberItem {
    readonly id: string;
    readonly username: string;
    readonly email: string;
    readonly role: string;
}

const RBAC_MATRIX = [
    ["Owner (Maintainer)", "All permissions, Vault Unlock/Reveal/Export, Merge MRs, Manage Repos"],
    ["Admin", "Vault Metadata/Create/TOTP, AI Provider/Route Config, Force-Release Leases, Manage Operators"],
    ["Operator / Agent", "Claim & Complete Task Leases, Proof Gate, Brain Recall, Use AI Router, MCP Calls"],
    ["Viewer", "Read-only Repositories, Discussions, Tasks, and Agents Board"],
] as const;

export function AccessPage() {
    const { activeProject, rbac, notify, notifyError } = useApp();
    const canManage = !!rbac.permissions.canManageMembers;

    const [members, setMembers] = useState<readonly MemberItem[]>([]);
    const [identifier, setIdentifier] = useState("");
    const [role, setRole] = useState("operator");

    async function loadMembers() {
        if (!activeProject?.id || rbac.role === "guest") return;
        try {
            const res = await apiSend<{ members: MemberItem[] }>(`/api/rbac/members?project=${encodeURIComponent(activeProject.id)}`);
            setMembers(res.members ?? []);
        } catch (err) {
            notifyError(err);
        }
    }

    useEffect(() => {
        void loadMembers();
    }, [activeProject?.id, rbac.role]);

    async function assignMember() {
        if (!activeProject?.id || !identifier.trim()) return;
        try {
            await apiSend("/api/rbac/members", "POST", { project: activeProject.id, identifier: identifier.trim(), role });
            setIdentifier("");
            notify(`Assigned ${role} role`);
            await loadMembers();
        } catch (err) {
            notifyError(err);
        }
    }

    async function removeMember(id: string) {
        try {
            await apiSend(`/api/rbac/members/${id}`, "DELETE");
            notify("Member removed");
            await loadMembers();
        } catch (err) {
            notifyError(err);
        }
    }

    return (
        <div className="db-stack">
            <div className="db-between">
                <div>
                    <h2 style={{ margin: 0 }}>4-Tier RBAC &amp; Project Access</h2>
                    <span className="db-muted">Scoped per project + global Maintainer Owner</span>
                </div>
                <Badge variant="primary">Your Role: {rbac.role.toUpperCase()}</Badge>
            </div>

            <Card padding="sm">
                <CardHeader><CardTitle>Permission Matrix</CardTitle></CardHeader>
                <CardContent>
                    <table className="db-table">
                        <thead><tr><th>Tier</th><th>Capabilities</th></tr></thead>
                        <tbody>
                            {RBAC_MATRIX.map(([tier, caps]) => (
                                <tr key={tier}><td><strong>{tier}</strong></td><td>{caps}</td></tr>
                            ))}
                        </tbody>
                    </table>
                </CardContent>
            </Card>

            <Card padding="sm">
                <CardHeader><CardTitle>Project Members ({members.length})</CardTitle></CardHeader>
                <CardContent className="db-stack">
                    {canManage && (
                        <div className="db-row">
                            <Input size="sm" value={identifier} onChange={(e) => setIdentifier(e.target.value)} placeholder="User email, username, or ID" />
                            <select className="db-select" value={role} onChange={(e) => setRole(e.target.value)}>
                                <option value="operator">operator</option>
                                <option value="admin">admin</option>
                                <option value="viewer">viewer</option>
                            </select>
                            <Button size="sm" onClick={() => void assignMember()}>Assign Role</Button>
                        </div>
                    )}
                    <table className="db-table">
                        <thead><tr><th>User</th><th>Email</th><th>Role</th>{canManage && <th>Action</th>}</tr></thead>
                        <tbody>
                            {members.map((m) => (
                                <tr key={m.id}>
                                    <td>{m.username || m.id}</td>
                                    <td>{m.email}</td>
                                    <td><Badge variant="cyan">{m.role}</Badge></td>
                                    {canManage && <td><Button size="xs" variant="destructive" onClick={() => void removeMember(m.id)}>Remove</Button></td>}
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </CardContent>
            </Card>
        </div>
    );
}
