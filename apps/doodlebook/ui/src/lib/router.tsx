import { useEffect, useState, type MouseEvent, type ReactNode } from "react";

const ROUTE_EVENT = "mw-doodlebook:navigate";

export function navigate(to: string): void {
    if (window.location.pathname + window.location.search === to) return;
    window.history.pushState({}, "", to);
    window.dispatchEvent(new Event(ROUTE_EVENT));
    window.scrollTo({ top: 0, behavior: "instant" });
}

export function usePathname(): string {
    const [path, setPath] = useState(() => window.location.pathname);

    useEffect(() => {
        const sync = () => setPath(window.location.pathname);
        window.addEventListener("popstate", sync);
        window.addEventListener(ROUTE_EVENT, sync);
        return () => {
            window.removeEventListener("popstate", sync);
            window.removeEventListener(ROUTE_EVENT, sync);
        };
    }, []);

    return path;
}

export interface LinkProps {
    readonly href: string;
    readonly className?: string;
    readonly children: ReactNode;
    readonly onClick?: () => void;
}

export function Link({ href, className, children, onClick }: LinkProps) {
    function handleClick(e: MouseEvent<HTMLAnchorElement>) {
        if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
        if (href.startsWith("http")) return;
        e.preventDefault();
        onClick?.();
        navigate(href);
    }

    return (
        <a href={href} className={className} onClick={handleClick}>
            {children}
        </a>
    );
}

export type RouteMatch =
    | { kind: "home" }
    | { kind: "org" }
    | { kind: "settings" }
    | { kind: "webhooks" }
    | { kind: "identity" }
    | { kind: "access" }
    | { kind: "project"; projectName: string; section: string; repoName?: string; tail?: string; id?: string };

const PROJECT_SECTIONS = new Set(["reviews", "tasks", "discussions", "workflows", "agents", "ai", "webhooks", "identity", "vault", "access"]);

export function parseRoute(pathname: string): RouteMatch {
    const parts = pathname.split("/").filter(Boolean).map((p) => decodeURIComponent(p));
    if (parts.length === 0) return { kind: "home" };
    if (parts[0] === "org") return { kind: "org" };
    if (parts[0] === "settings") return { kind: "settings" };
    if (parts[0] === "webhooks") return { kind: "webhooks" };
    if (parts[0] === "identity") return { kind: "identity" };
    if (parts[0] === "access") return { kind: "access" };

    const projectName = parts[0] ?? "";
    const second = parts[1] ?? "";
    if (!second) return { kind: "project", projectName, section: "code" };

    if (PROJECT_SECTIONS.has(second)) {
        const third = parts[2];
        return {
            kind: "project",
            projectName,
            section: second,
            ...(third ? { id: third } : {}),
        };
    }

    const sub = parts[2] ?? "files";
    const tail = parts.slice(3).join("/");
    return {
        kind: "project",
        projectName,
        section: "code",
        repoName: second,
        ...(tail ? { tail } : {}),
        ...(sub ? { id: sub } : {}),
    };
}
