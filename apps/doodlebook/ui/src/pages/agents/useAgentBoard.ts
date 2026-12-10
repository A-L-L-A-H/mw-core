import { useCallback, useEffect, useState } from "react";
import { apiSend, pb } from "../../lib/pb";
import type { TaskScope } from "../../lib/types";

export interface AgentTask {
    readonly id: string;
    readonly urn?: string;
    readonly title: string;
    readonly wave?: string;
    readonly status: string;
    readonly ownerGlobs?: readonly string[];
    readonly leasedBy?: string;
    readonly leaseExpiresAt?: string;
    readonly proofHash?: string;
    readonly planId?: string;
    readonly attempts?: number;
    readonly scope?: TaskScope;
    readonly organization?: string;
    readonly project?: string;
    readonly repository?: string;
}

export interface AgentEvent {
    readonly id: string;
    readonly ts?: string;
    readonly kind: string;
    readonly actor?: string;
    readonly role?: string;
    readonly status: string;
    readonly summary: string;
    readonly taskUrn?: string;
    readonly planId?: string;
}

export interface TaskProof {
    readonly id: string;
    readonly taskUrn: string;
    readonly code?: string;
    readonly agentRuntime?: string;
    readonly verifiedAt?: string;
    readonly envelopeSha256?: string;
}

export interface TaskReview {
    readonly id: string;
    readonly taskUrn: string;
    readonly verdict: string;
    readonly reviewerAgent?: string;
    readonly proofSha256?: string;
    readonly reviewedAt?: string;
    readonly notes?: string;
}

/** Collections whose changes must wake the dashboard. */
const LIVE_COLLECTIONS = ["tasks", "agentEvents", "taskProofs", "taskReviews"] as const;
const DEBOUNCE_MS = 200;

export interface AgentBoard {
    readonly tasks: readonly AgentTask[];
    readonly events: readonly AgentEvent[];
    readonly proofs: readonly TaskProof[];
    readonly reviews: readonly TaskReview[];
    readonly live: boolean;
    readonly reload: () => Promise<void>;
}

async function readList<T>(path: string, key: string): Promise<readonly T[]> {
    try {
        const res = await apiSend<Record<string, unknown>>(path);
        const list = res[key];
        return Array.isArray(list) ? (list as T[]) : [];
    } catch {
        return [];
    }
}

/**
 * Live control-room state. One initial fetch plus PocketBase realtime on the
 * four collections the room renders; every event coalesces into a single
 * refetch so a burst of writes cannot flood the API.
 */
export function useAgentBoard(projectId: string | undefined, organizationId?: string): AgentBoard {
    const [tasks, setTasks] = useState<readonly AgentTask[]>([]);
    const [events, setEvents] = useState<readonly AgentEvent[]>([]);
    const [proofs, setProofs] = useState<readonly TaskProof[]>([]);
    const [reviews, setReviews] = useState<readonly TaskReview[]>([]);
    const [live, setLive] = useState(false);

    const reload = useCallback(async () => {
        if (!projectId) return;
        const [board, ev, pr, rv] = await Promise.all([
            readList<AgentTask>("/api/agents/board", "tasks"),
            readList<AgentEvent>("/api/agents/events", "events"),
            readList<TaskProof>("/api/agents/proofs", "proofs"),
            readList<TaskReview>("/api/agents/reviews", "reviews"),
        ]);
        // The room is workspace-scoped: keep this workspace's tasks plus the
        // organization tickets that belong to no workspace.
        setTasks(board.filter((t) =>
            t.project === projectId || (t.scope === "organization" && t.organization === organizationId)));
        setEvents(ev);
        setProofs(pr);
        setReviews(rv);
    }, [projectId, organizationId]);

    useEffect(() => {
        void reload();
        let alive = true;
        let timer: ReturnType<typeof setTimeout> | undefined;
        const offs: Array<() => Promise<void>> = [];

        const schedule = () => {
            if (timer) clearTimeout(timer);
            timer = setTimeout(() => {
                if (alive) void reload();
            }, DEBOUNCE_MS);
        };

        void (async () => {
            for (const name of LIVE_COLLECTIONS) {
                if (!alive) return;
                try {
                    offs.push(await pb.collection(name).subscribe("*", schedule));
                } catch {
                    // A role that cannot read a collection keeps its initial snapshot.
                }
            }
            if (alive) setLive(offs.length > 0);
        })();

        return () => {
            alive = false;
            if (timer) clearTimeout(timer);
            for (const off of offs) void off().catch(() => undefined);
        };
    }, [reload]);

    return { tasks, events, proofs, reviews, live, reload };
}
