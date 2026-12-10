import type { ReactNode } from "react";
import { Alert, AlertDescription } from "@moonwitness/ui/components/alert";
import { Badge } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import {
    BoltIcon,
    CheckSquareIcon,
    CodeIcon,
    ColumnsIcon,
    KeyIcon,
    LockIcon,
    MessageIcon,
    MoonIcon,
    RadarPingIcon,
    SecurityIcon,
    SignalIcon,
    SunIcon,
    UsersIcon,
    WorkflowIcon,
} from "@moonwitness/ui/icons";
import { useApp, type SkinId } from "../context/AppContext";
import { Link, navigate, usePathname } from "../lib/router";
import { AuthModal } from "./AuthModal";

export function AppShell({ children }: { readonly children: ReactNode }) {
    const {
        user,
        rbac,
        projects,
        activeProject,
        theme,
        skin,
        setTheme,
        setSkin,
        toasts,
        setAuthModalOpen,
        logout,
    } = useApp();
    const pathname = usePathname();
    const pBase = activeProject ? `/${encodeURIComponent(activeProject.name)}` : "";

    const navItem = (label: string, icon: ReactNode, href: string, exact = false) => {
        const isActive = exact ? pathname === href : pathname === href || pathname.startsWith(href + "/");
        return (
            <Link key={href} href={href} className={`db-nav-tab${isActive ? " active" : ""}`}>
                {icon}
                <span>{label}</span>
            </Link>
        );
    };
    const ico = { width: 15, height: 15 } as const;

    const isCodeActive = !!activeProject && pathname.startsWith(pBase) && !["reviews", "tasks", "discussions", "workflows", "agents", "ai", "webhooks", "identity", "vault", "access"].some((s) => pathname.startsWith(`${pBase}/${s}`));

    return (
        <div className="db-shell" data-skin={skin} data-theme={theme}>
            <header className="db-topbar">
                <div className="db-row">
                    <Link href="/" className="db-brand">
                        <span className="db-brand-dot" />
                        <span>DoodleBook</span>
                    </Link>

                    <select
                        className="db-select"
                        aria-label="App Switcher"
                        value="doodlebook"
                        onChange={(e) => {
                            const targets: Record<string, string> = {
                                isp: "https://isp.apps.e-isp.id",
                                ops: "https://moonwitness.e-isp.id",
                                calo: "https://calo.e-isp.id",
                            };
                            const dest = targets[e.target.value];
                            if (dest) window.open(dest, "_blank", "noopener,noreferrer");
                        }}
                    >
                        <option value="doodlebook">Hub: DoodleBook</option>
                        <option value="isp">NOC: E-ISP RADIUS</option>
                        <option value="ops">OPS: MoonWitness</option>
                        <option value="calo">AI: CALO Gateway</option>
                    </select>

                    {projects.length > 0 && (
                        <select
                            className="db-select"
                            aria-label="Switch project"
                            value={activeProject?.name ?? ""}
                            onChange={(e) => {
                                if (e.target.value) navigate(`/${encodeURIComponent(e.target.value)}`);
                                else navigate("/");
                            }}
                        >
                            <option value="">All Projects</option>
                            {projects.map((p) => (
                                <option key={p.id} value={p.name}>{p.title || p.name}</option>
                            ))}
                        </select>
                    )}
                </div>

                <div className="db-row">
                    <select
                        className="db-select"
                        aria-label="Select UI Skin"
                        value={skin}
                        onChange={(e) => setSkin(e.target.value as SkinId)}
                    >
                        <option value="doodlebook">Skin: DoodleBook</option>
                        <option value="moonwitness-compact">Skin: MW Compact</option>
                        <option value="arcade-neon">Skin: Arcade Neon</option>
                        <option value="moonwitness-ink">Skin: Archival Ink</option>
                    </select>

                    <Button size="sm" variant="outline" onClick={() => setTheme(theme === "dark" ? "light" : "dark")}>
                        {theme === "dark" ? <SunIcon style={ico} aria-hidden="true" /> : <MoonIcon style={ico} aria-hidden="true" />}
                    </Button>

                    <Badge variant={rbac.role === "owner" ? "primary" : rbac.role === "guest" ? "default" : "cyan"}>
                        {rbac.role.toUpperCase()}
                    </Badge>

                    {!activeProject && navItem("Organization", <UsersIcon style={ico} aria-hidden="true" />, "/org")}
                    {!activeProject && rbac.permissions.canViewWebhooks && navItem("Webhooks", <BoltIcon style={ico} aria-hidden="true" />, "/webhooks")}
                    {!activeProject && rbac.permissions.canManageIdentity && navItem("Identity", <SecurityIcon style={ico} aria-hidden="true" />, "/identity")}

                    {user ? (
                        <>
                            <Link href="/settings" className="db-nav-tab">
                                <KeyIcon style={ico} aria-hidden="true" />
                                <span>{user.username || user.email || "Settings"}</span>
                            </Link>
                            <Button size="sm" variant="ghost" onClick={logout}>Sign out</Button>
                        </>
                    ) : (
                        <Button size="sm" onClick={() => setAuthModalOpen(true)}>Sign in</Button>
                    )}
                </div>
            </header>

            {activeProject && (
                <nav className="db-nav-bar" aria-label="Project sections">
                    <Link href={pBase} className={`db-nav-tab${isCodeActive ? " active" : ""}`}>
                        <CodeIcon style={ico} aria-hidden="true" />
                        <span>Code &amp; Git</span>
                    </Link>
                    {navItem("Reviews", <ColumnsIcon style={ico} aria-hidden="true" />, `${pBase}/reviews`)}
                    {navItem("Tasks", <CheckSquareIcon style={ico} aria-hidden="true" />, `${pBase}/tasks`)}
                    {navItem("Discussions", <MessageIcon style={ico} aria-hidden="true" />, `${pBase}/discussions`)}
                    {navItem("Workflows", <WorkflowIcon style={ico} aria-hidden="true" />, `${pBase}/workflows`)}

                    {(rbac.permissions.canOperateAgents || rbac.permissions.canUseAIRouter || rbac.permissions.canViewWebhooks || rbac.permissions.canManageIdentity || rbac.permissions.canManageVault || user) && (
                        <span className="db-nav-divider" />
                    )}

                    {rbac.permissions.canOperateAgents && navItem("Agents", <RadarPingIcon style={ico} aria-hidden="true" />, `${pBase}/agents`)}
                    {rbac.permissions.canUseAIRouter && navItem("AI Router", <SignalIcon style={ico} aria-hidden="true" />, `${pBase}/ai`)}
                    {rbac.permissions.canViewWebhooks && navItem("Webhooks", <BoltIcon style={ico} aria-hidden="true" />, `${pBase}/webhooks`)}
                    {rbac.permissions.canManageIdentity && navItem("Identity", <SecurityIcon style={ico} aria-hidden="true" />, `${pBase}/identity`)}
                    {rbac.permissions.canManageVault && navItem("Vault", <LockIcon style={ico} aria-hidden="true" />, `${pBase}/vault`)}
                    {user && navItem("Access", <UsersIcon style={ico} aria-hidden="true" />, `${pBase}/access`)}
                </nav>
            )}

            <main className="db-main">{children}</main>

            <div className="db-toast-stack">
                {toasts.map((toast) => (
                    <Alert key={toast.id} variant={toast.variant}>
                        <AlertDescription>{toast.message}</AlertDescription>
                    </Alert>
                ))}
            </div>

            <AuthModal />
        </div>
    );
}
