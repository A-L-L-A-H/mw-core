import { useEffect } from "react";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { AppShell } from "./components/AppShell";
import { AppProvider, useApp } from "./context/AppContext";
import { Link, navigate, parseRoute, usePathname } from "./lib/router";
import { AccessPage } from "./pages/AccessPage";
import { AgentsPage } from "./pages/AgentsPage";
import { AIRouterPage } from "./pages/AIRouterPage";
import { CodePage } from "./pages/CodePage";
import { DiscussionsPage } from "./pages/DiscussionsPage";
import { HomePage } from "./pages/HomePage";
import { IdentityPage } from "./pages/IdentityPage";
import { OrgPage } from "./pages/OrgPage";
import { ReviewsPage } from "./pages/ReviewsPage";
import { SettingsPage } from "./pages/SettingsPage";
import { TasksPage } from "./pages/TasksPage";
import { VaultPage } from "./pages/VaultPage";
import { WebhooksPage } from "./pages/WebhooksPage";
import { WorkflowsPage } from "./pages/WorkflowsPage";

function RouteView() {
    const pathname = usePathname();
    const match = parseRoute(pathname);
    const { activeProject, projects, loadProject } = useApp();

    useEffect(() => {
        if (match.kind === "access" && projects[0]?.name) {
            navigate(`/${encodeURIComponent(projects[0].name)}/access`);
            return;
        }
        if (match.kind === "project") {
            if (activeProject?.name !== match.projectName) {
                void loadProject(match.projectName);
            }
        } else if (activeProject !== null) {
            void loadProject("");
        }
    }, [match.kind === "project" ? match.projectName : match.kind, projects[0]?.name]);

    if (match.kind === "home") return <HomePage />;
    if (match.kind === "org") return <OrgPage />;
    if (match.kind === "settings") return <SettingsPage />;
    if (match.kind === "webhooks") return <WebhooksPage />;
    if (match.kind === "identity") return <IdentityPage />;
    if (match.kind === "access") {
        return (
            <Card padding="md">
                <CardHeader><CardTitle>Project Required for Access Management</CardTitle></CardHeader>
                <CardContent className="db-stack">
                    <p className="db-muted">RBAC member roles are scoped per project. Select or create a project first.</p>
                    <Link href="/"><Button size="sm">Go to Projects</Button></Link>
                </CardContent>
            </Card>
        );
    }
    if (!activeProject || activeProject.name !== match.projectName) {
        return <p className="db-muted">Loading project {match.projectName}...</p>;
    }

    switch (match.section) {
        case "reviews":
            return <ReviewsPage />;
        case "tasks":
            return <TasksPage />;
        case "discussions":
            return <DiscussionsPage />;
        case "workflows":
            return <WorkflowsPage />;
        case "agents":
            return <AgentsPage />;
        case "ai":
            return <AIRouterPage />;
        case "webhooks":
            return <WebhooksPage />;
        case "identity":
            return <IdentityPage />;
        case "vault":
            return <VaultPage />;
        case "access":
            return <AccessPage />;
        default:
            return <CodePage {...(match.repoName ? { initialRepoName: match.repoName } : {})} />;
    }
}

export function App() {
    return (
        <AppProvider>
            <AppShell>
                <RouteView />
            </AppShell>
        </AppProvider>
    );
}
