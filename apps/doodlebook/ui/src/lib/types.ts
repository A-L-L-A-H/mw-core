export type RoleName = "owner" | "admin" | "operator" | "viewer" | "guest";

export interface RBACPermissions {
    readonly canUnlockVault?: boolean;
    readonly canManageVault?: boolean;
    readonly canManageAIRouter?: boolean;
    readonly canUseAIRouter?: boolean;
    readonly canOperateAgents?: boolean;
    readonly canForceReleaseLease?: boolean;
    readonly canManageMembers?: boolean;
    readonly canManageWorkflows?: boolean;
    readonly canViewWebhooks?: boolean;
    readonly canManageWebhooks?: boolean;
    readonly canManageIdentity?: boolean;
}

export interface RBACState {
    readonly authenticated?: boolean;
    readonly userId?: string;
    readonly role: RoleName;
    readonly permissions: RBACPermissions;
}

export interface UserRecord {
    readonly id: string;
    readonly username?: string;
    readonly name?: string;
    readonly email?: string;
}

export interface RepositoryRecord {
    readonly id: string;
    readonly project: string;
    readonly name: string;
    readonly description?: string;
    readonly private?: boolean;
    readonly order?: number;
}

export interface CategoryRecord {
    readonly id: string;
    readonly project: string;
    readonly name: string;
    readonly description?: string;
    readonly order?: number;
}

export interface ProjectRecord {
    readonly id: string;
    readonly name: string;
    readonly title: string;
    readonly description?: string;
    readonly expand?: {
        readonly repositories_via_project?: readonly RepositoryRecord[];
        readonly categories_via_project?: readonly CategoryRecord[];
    };
}

export interface RepoRef {
    readonly name: string;
    readonly hash: string;
    readonly isHead?: boolean;
}

export interface RepoTreeEntry {
    readonly path: string;
    readonly isDir: boolean;
    readonly children?: readonly RepoTreeEntry[];
}

export interface CommitData {
    readonly hash: string;
    readonly date: string;
    readonly message: string;
    readonly author: string;
    readonly isRoot?: boolean;
}

export interface ReleaseRecord {
    readonly id: string;
    readonly project: string;
    readonly repository: string;
    readonly tag: string;
    readonly title: string;
    readonly description?: string;
    readonly prerelease?: boolean;
    readonly created: string;
}

export interface ReviewRecord {
    readonly id: string;
    readonly project: string;
    readonly repository: string;
    readonly title: string;
    readonly description?: string;
    readonly sourceBranch: string;
    readonly targetBranch: string;
    readonly status: "open" | "merged" | "closed";
    readonly mergeCommit?: string;
    readonly created: string;
}

export interface ReviewDiffFile {
    readonly path: string;
    readonly patch: string;
}

export interface DiscussionRecord {
    readonly id: string;
    readonly category: string;
    readonly author: string;
    readonly title: string;
    readonly content?: string;
    readonly closed?: boolean;
    readonly created: string;
}

export interface CommentRecord {
    readonly id: string;
    readonly author: string;
    readonly content: string;
    readonly created: string;
    readonly expand?: { readonly author?: UserRecord };
}

export type TaskScope = "organization" | "workspace" | "repository";

export interface TaskRecord {
    readonly id: string;
    readonly project?: string;
    readonly organization?: string;
    readonly repository?: string;
    readonly scope?: TaskScope;
    readonly title: string;
    readonly content?: string;
    readonly type: "task" | "ticket" | "bug" | "feature";
    readonly status: "backlog" | "todo" | "in_progress" | "review" | "done" | "canceled";
    readonly priority: "low" | "medium" | "high" | "urgent";
    readonly wave?: string;
    readonly ownerGlobs?: readonly string[];
    readonly leasedBy?: string;
    readonly leaseExpiresAt?: string;
    readonly proofHash?: string;
    readonly commitRef?: string;
}

export interface WorkflowNode {
    readonly id: string;
    readonly type: string;
    readonly label: string;
    readonly position: { readonly x: number; readonly y: number };
    readonly config: Record<string, unknown>;
}

export interface WorkflowEdge {
    readonly id: string;
    readonly source: string;
    readonly sourcePort?: string;
    readonly target: string;
}

export interface WorkflowRecord {
    readonly id: string;
    readonly project: string;
    readonly name: string;
    readonly description?: string;
    readonly active: boolean;
    readonly triggerType: string;
    readonly cronExpr?: string;
    readonly lastRunStatus?: string;
    readonly nodes: readonly WorkflowNode[];
    readonly edges: readonly WorkflowEdge[];
}

export interface WorkflowExecutionRecord {
    readonly id: string;
    readonly workflow: string;
    readonly triggerEvent: string;
    readonly status: string;
    readonly durationMs?: number;
    readonly created: string;
}

export interface SSHKeyRecord {
    readonly id: string;
    readonly user: string;
    readonly name: string;
    readonly key: string;
    readonly fingerprint?: string;
    readonly created: string;
}

export interface ToastItem {
    readonly id: number;
    readonly variant: "success" | "destructive" | "info";
    readonly message: string;
}

export interface WebhookDeliveryItem {
    readonly id: string;
    readonly eventId: string;
    readonly provider: string;
    readonly eventType: string;
    readonly consumer: string;
    readonly targetUrl: string;
    readonly status: "pending" | "delivered" | "failed" | "dlq";
    readonly attempts: number;
    readonly maxAttempts: number;
    readonly lastStatus: number;
    readonly lastError: string;
    readonly created: string;
}

export interface WebhookProviderItem {
    readonly id: string;
    readonly slug: string;
    readonly providerType: "midtrans" | "mw-pay-outbox" | "hmac-sha256";
    readonly active: boolean;
    readonly secretMask: string;
}

export interface WebhookConsumerItem {
    readonly id: string;
    readonly name: string;
    readonly url: string;
    readonly eventPattern: string;
    readonly active: boolean;
    readonly secretMask: string;
}

export interface OIDCTenantItem {
    readonly id: string;
    readonly slug: string;
    readonly name: string;
    readonly status: string;
}

export interface OIDCClientItem {
    readonly id: string;
    readonly clientId: string;
    readonly name: string;
    readonly redirectUris: readonly string[];
    readonly scopes: readonly string[];
    readonly grantTypes: readonly string[];
    readonly status: string;
}

export interface OIDCApiKeyItem {
    readonly id: string;
    readonly label: string;
    readonly appId: string;
    readonly prefix: string;
    readonly last4: string;
    readonly scopes: readonly string[];
    readonly status: string;
}

export interface OIDCSigningKeyItem {
    readonly kid: string;
    readonly status: string;
    readonly expires_at: string;
    readonly retired_at: string;
}
