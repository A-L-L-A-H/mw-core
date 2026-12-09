import PocketBase from "pocketbase";

export const pb = new PocketBase(window.location.origin);
pb.autoCancellation(false);

export async function apiSend<T>(path: string, method = "GET", body?: unknown): Promise<T> {
    const opts: { method: string; body?: string; headers?: Record<string, string> } = { method };
    if (body !== undefined) {
        opts.body = typeof body === "string" ? body : JSON.stringify(body);
        opts.headers = { "Content-Type": "application/json" };
    }
    return pb.send<T>(path, opts);
}

export function getHttpCloneUrl(projectName: string, repoName: string): string {
    const origin = window.location.origin.replace(/\/+$/, "");
    return `${origin}/git/${encodeURIComponent(projectName)}/${encodeURIComponent(repoName)}`;
}

export function getSshCloneUrl(projectName: string, repoName: string): string {
    return `ssh://${window.location.hostname}:8022/${encodeURIComponent(projectName)}/${encodeURIComponent(repoName)}`;
}

export function getArchiveUrl(
    projectName: string,
    repoName: string,
    rev: string,
    isPrivate: boolean,
    fileToken: string,
): string {
    let url = `/api/git/${encodeURIComponent(projectName)}/${encodeURIComponent(repoName)}/archive?rev=${encodeURIComponent(rev || "HEAD")}`;
    if (isPrivate && fileToken) {
        url += `&token=${encodeURIComponent(fileToken)}`;
    }
    return pb.buildURL(url);
}

export function getErrorMessage(err: unknown, fallback = "Request failed"): string {
    if (err instanceof Error && err.message) return err.message;
    if (typeof err === "object" && err !== null && "message" in err) {
        const msg = (err as { message?: unknown }).message;
        if (typeof msg === "string" && msg) return msg;
    }
    return fallback;
}
