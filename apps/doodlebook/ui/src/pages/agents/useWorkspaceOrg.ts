import { useEffect, useState } from "react";
import { apiSend } from "../../lib/pb";

interface OrgRef {
    readonly id: string;
    readonly name: string;
}

interface WorkspaceRef {
    readonly id: string;
    readonly name: string;
    readonly organization: string;
}

interface OrgTree {
    readonly organizations: readonly OrgRef[];
    readonly workspaces: readonly WorkspaceRef[];
}

/** Resolves the organization id that owns a workspace. */
export function useWorkspaceOrg(projectId: string | undefined): string {
    const [orgId, setOrgId] = useState("");
    useEffect(() => {
        let alive = true;
        if (!projectId) { setOrgId(""); return; }
        void (async () => {
            try {
                // The org tree exposes workspaces with their organization id;
                // no extra server route is needed for this lookup.
                const res = await apiSend<OrgTree>("/api/org/tree");
                const workspace = res.workspaces.find((w) => w.id === projectId);
                if (alive) setOrgId(workspace?.organization ?? "");
            } catch {
                if (alive) setOrgId("");
            }
        })();
        return () => { alive = false; };
    }, [projectId]);
    return orgId;
}
