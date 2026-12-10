import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { apiSend, getErrorMessage, pb } from "../lib/pb";
import type { ProjectRecord, RBACState, ToastItem, UserRecord } from "../lib/types";

export type SkinId = "doodlebook" | "moonwitness-compact" | "arcade-neon" | "moonwitness-ink";
export type ThemeMode = "light" | "dark";

interface AppContextValue {
    readonly user: UserRecord | null;
    readonly isMaintainer: boolean;
    readonly fileToken: string;
    readonly rbac: RBACState;
    readonly projects: readonly ProjectRecord[];
    readonly activeProject: ProjectRecord | null;
    readonly theme: ThemeMode;
    readonly skin: SkinId;
    readonly toasts: readonly ToastItem[];
    readonly authModalOpen: boolean;
    readonly setAuthModalOpen: (open: boolean) => void;
    readonly setTheme: (t: ThemeMode) => void;
    readonly setSkin: (s: SkinId) => void;
    readonly notify: (message: string, variant?: ToastItem["variant"]) => void;
    readonly notifyError: (err: unknown, fallback?: string) => void;
    readonly refreshAuth: () => Promise<void>;
    readonly loadProjects: () => Promise<void>;
    readonly loadProject: (name: string) => Promise<void>;
    readonly logout: () => void;
}

const AppContext = createContext<AppContextValue | null>(null);
const EMPTY_RBAC: RBACState = { role: "guest", permissions: {} };

export function AppProvider({ children }: { readonly children: ReactNode }) {
    const [user, setUser] = useState<UserRecord | null>(() => (pb.authStore.record as UserRecord | null) ?? null);
    const [fileToken, setFileToken] = useState("");
    const [rbac, setRbac] = useState<RBACState>(EMPTY_RBAC);
    const [projects, setProjects] = useState<readonly ProjectRecord[]>([]);
    const [activeProject, setActiveProject] = useState<ProjectRecord | null>(null);
    const [authModalOpen, setAuthModalOpen] = useState(false);
    const [toasts, setToasts] = useState<readonly ToastItem[]>([]);
    const [theme, setThemeState] = useState<ThemeMode>(() => (window.localStorage.getItem("mw-ui-theme") === "dark" ? "dark" : "light"));
    const [skin, setSkinState] = useState<SkinId>(() => (window.localStorage.getItem("mw-ui-skin") as SkinId | null) || "doodlebook");

    const setTheme = useCallback((next: ThemeMode) => {
        setThemeState(next);
        window.localStorage.setItem("mw-ui-theme", next);
    }, []);

    const setSkin = useCallback((next: SkinId) => {
        setSkinState(next);
        window.localStorage.setItem("mw-ui-skin", next);
    }, []);

    useEffect(() => {
        document.documentElement.setAttribute("data-theme", theme);
        document.documentElement.setAttribute("data-skin", skin);
    }, [theme, skin]);

    const notify = useCallback((message: string, variant: ToastItem["variant"] = "success") => {
        const id = Date.now() + Math.floor(Math.random() * 1000);
        setToasts((prev) => [...prev.slice(-3), { id, variant, message }]);
        window.setTimeout(() => {
            setToasts((prev) => prev.filter((item) => item.id !== id));
        }, 4000);
    }, []);

    const notifyError = useCallback((err: unknown, fallback = "Operation failed") => {
        notify(getErrorMessage(err, fallback), "destructive");
    }, [notify]);

    const loadRBAC = useCallback(async (projectId = "") => {
        try {
            const q = projectId ? `?project=${encodeURIComponent(projectId)}` : "";
            const state = await apiSend<RBACState>(`/api/rbac/me${q}`);
            setRbac(state);
        } catch {
            setRbac(EMPTY_RBAC);
        }
    }, []);

    const refreshAuth = useCallback(async () => {
        if (!pb.authStore.isValid || !pb.authStore.record) {
            setUser(null);
            setFileToken("");
            await loadRBAC(activeProject?.id ?? "");
            return;
        }
        try {
            const res = await pb.collection("users").authRefresh();
            setUser(res.record as unknown as UserRecord);
            const tok = await pb.files.getToken().catch(() => "");
            setFileToken(tok);
        } catch {
            pb.authStore.clear();
            setUser(null);
        }
        await loadRBAC(activeProject?.id ?? "");
    }, [activeProject?.id, loadRBAC]);

    const loadProjects = useCallback(async () => {
        try {
            const list = await pb.collection("projects").getFullList<ProjectRecord>({ sort: "created" });
            setProjects(list);
        } catch {
            setProjects([]);
        }
    }, []);

    const loadProject = useCallback(async (name: string) => {
        if (!name) {
            setActiveProject(null);
            await loadRBAC("");
            return;
        }
        try {
            const rec = await pb.collection("projects").getFirstListItem<ProjectRecord>(
                pb.filter("name={:name}", { name }),
                { expand: "repositories_via_project,categories_via_project" },
            );
            setActiveProject(rec);
            await loadRBAC(rec.id);
        } catch (err) {
            setActiveProject(null);
            notifyError(err, `Project "${name}" not found`);
        }
    }, [loadRBAC, notifyError]);

    const logout = useCallback(() => {
        pb.authStore.clear();
        setUser(null);
        setFileToken("");
        void loadRBAC(activeProject?.id ?? "");
        notify("Signed out", "info");
    }, [activeProject?.id, loadRBAC, notify]);

    useEffect(() => {
        void refreshAuth();
        void loadProjects();
    }, []);

    const isMaintainer = rbac.role === "owner";

    return (
        <AppContext.Provider
            value={{
                user,
                isMaintainer,
                fileToken,
                rbac,
                projects,
                activeProject,
                theme,
                skin,
                toasts,
                authModalOpen,
                setAuthModalOpen,
                setTheme,
                setSkin,
                notify,
                notifyError,
                refreshAuth,
                loadProjects,
                loadProject,
                logout,
            }}
        >
            {children}
        </AppContext.Provider>
    );
}

export function useApp(): AppContextValue {
    const ctx = useContext(AppContext);
    if (!ctx) throw new Error("useApp must be used inside AppProvider");
    return ctx;
}
