import { useEffect, useState } from "react";
import { Alert, AlertDescription, AlertTitle } from "@moonwitness/ui/components/alert";
import { Badge } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import { Textarea } from "@moonwitness/ui/components/textarea";
import { useApp } from "../context/AppContext";
import { apiSend } from "../lib/pb";

interface ProviderStatus {
    readonly id: string;
    readonly kind: string;
    readonly enabled: boolean;
    readonly models: readonly string[];
    readonly accounts: readonly {
        readonly id: string;
        readonly keyMask: string;
        readonly circuit: { readonly state: string; readonly failures: number };
    }[];
}

interface RouterStatusResponse {
    readonly ok: boolean;
    readonly providers: readonly ProviderStatus[];
    readonly routes: Readonly<Record<string, { readonly strategy: string; readonly targets: readonly string[] }>>;
}

export function AIRouterPage() {
    const { rbac, notify, notifyError } = useApp();
    const canManage = !!rbac.permissions.canManageAIRouter;
    const canUse = !!rbac.permissions.canUseAIRouter;

    const [status, setStatus] = useState<RouterStatusResponse | null>(null);
    const [slug, setSlug] = useState("gemini");
    const [kind, setKind] = useState("gemini");
    const [baseUrl, setBaseUrl] = useState("https://generativelanguage.googleapis.com");
    const [modelsCsv, setModelsCsv] = useState("gemini-2.5-flash,gemini-2.5-pro");
    const [apiKey, setApiKey] = useState("");
    const [alias, setAlias] = useState("calo-fast");
    const [targetsCsv, setTargetsCsv] = useState("gemini/gemini-2.5-flash");
    const [prompt, setPrompt] = useState("Ping! Confirm active router route.");
    const [chatModel, setChatModel] = useState("calo-fast");
    const [reply, setReply] = useState("");

    async function loadStatus() {
        try {
            const res = await apiSend<RouterStatusResponse>("/v1/router/status");
            setStatus(res);
        } catch (err) {
            notifyError(err);
        }
    }

    useEffect(() => {
        if (canUse) void loadStatus();
    }, [canUse]);

    async function saveProvider() {
        try {
            const res = await apiSend<RouterStatusResponse>("/api/ai/providers", "POST", {
                slug: slug.trim(),
                kind,
                baseUrl: baseUrl.trim(),
                models: modelsCsv.split(",").map((s) => s.trim()).filter(Boolean),
                accountId: "primary",
                apiKey: apiKey.trim(),
                enabled: true,
            });
            setStatus(res);
            setApiKey("");
            notify(`Provider ${slug} saved`);
        } catch (err) {
            notifyError(err);
        }
    }

    async function saveRoute() {
        try {
            const res = await apiSend<RouterStatusResponse>("/api/ai/routes", "POST", {
                alias: alias.trim(),
                strategy: "priority",
                targets: targetsCsv.split(",").map((s) => s.trim()).filter(Boolean),
            });
            setStatus(res);
            notify(`Route ${alias} saved`);
        } catch (err) {
            notifyError(err);
        }
    }

    async function sendPlayground() {
        try {
            setReply("Routing request...");
            const res = await apiSend<{ choices?: { message?: { content?: string } }[] }>("/v1/chat/completions", "POST", {
                model: chatModel,
                messages: [{ role: "user", content: prompt }],
            });
            setReply(res.choices?.[0]?.message?.content ?? JSON.stringify(res, null, 2));
        } catch (err) {
            setReply("");
            notifyError(err);
        }
    }

    return (
        <div className="db-stack">
            <div className="db-between">
                <div>
                    <h2 style={{ margin: 0 }}>Sovereign AI Router &amp; CALO Engine</h2>
                    <span className="db-muted">Drop-in /v1/chat/completions replacing Magpie / 9Router</span>
                </div>
                <Button size="sm" variant="outline" onClick={() => void loadStatus()}>Refresh Status</Button>
            </div>

            {!canUse && (
                <Alert variant="warning">
                    <AlertTitle>Operator Role Required</AlertTitle>
                    <AlertDescription>Sign in as Operator, Admin, or Owner to inspect routes and run completions.</AlertDescription>
                </Alert>
            )}

            <div className="db-grid-2">
                {(status?.providers ?? []).map((p) => (
                    <Card key={p.id} padding="sm">
                        <CardHeader>
                            <div className="db-row">
                                <CardTitle>{p.id}</CardTitle>
                                <Badge variant="cyan">{p.kind}</Badge>
                                <Badge variant={p.enabled ? "success" : "default"}>{p.enabled ? "enabled" : "disabled"}</Badge>
                            </div>
                            <CardDescription className="db-mono">{p.models.join(", ")}</CardDescription>
                        </CardHeader>
                        <CardContent className="db-stack">
                            {p.accounts.map((a) => (
                                <div key={a.id} className="db-row">
                                    <span className="db-mono">{a.id} ({a.keyMask})</span>
                                    <Badge variant={a.circuit.state === "closed" ? "success" : "destructive"}>
                                        {a.circuit.state} · fail={a.circuit.failures}
                                    </Badge>
                                </div>
                            ))}
                        </CardContent>
                    </Card>
                ))}
            </div>

            {canManage && (
                <div className="db-grid-2">
                    <Card padding="sm">
                        <CardHeader><CardTitle>Add / Update Provider</CardTitle></CardHeader>
                        <CardContent className="db-stack">
                            <div className="db-row">
                                <Input size="sm" value={slug} onChange={(e) => setSlug(e.target.value)} placeholder="slug (gemini)" />
                                <select className="db-select" value={kind} onChange={(e) => setKind(e.target.value)}>
                                    <option value="openai">openai</option>
                                    <option value="anthropic">anthropic</option>
                                    <option value="gemini">gemini</option>
                                    <option value="ollama">ollama</option>
                                </select>
                            </div>
                            <Input size="sm" value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} placeholder="Base URL" />
                            <Input size="sm" value={modelsCsv} onChange={(e) => setModelsCsv(e.target.value)} placeholder="Models CSV" />
                            <Input size="sm" type="password" value={apiKey} onChange={(e) => setApiKey(e.target.value)} placeholder="API Key (stored encrypted)" />
                            <Button size="sm" onClick={() => void saveProvider()}>Save Provider</Button>
                        </CardContent>
                    </Card>

                    <Card padding="sm">
                        <CardHeader><CardTitle>Failover Route Alias</CardTitle></CardHeader>
                        <CardContent className="db-stack">
                            <Input size="sm" value={alias} onChange={(e) => setAlias(e.target.value)} placeholder="Alias (calo-fast)" />
                            <Input size="sm" value={targetsCsv} onChange={(e) => setTargetsCsv(e.target.value)} placeholder="provider/model CSV chain" />
                            <Button size="sm" onClick={() => void saveRoute()}>Save Route</Button>
                            <pre className="db-pre">
                                {Object.entries(status?.routes ?? {}).map(([k, v]) => `${k} -> ${v.targets.join(" | ")}`).join("\n") || "No routes configured"}
                            </pre>
                        </CardContent>
                    </Card>
                </div>
            )}

            {canUse && (
                <Card padding="sm">
                    <CardHeader><CardTitle>Live AI Chat Playground</CardTitle></CardHeader>
                    <CardContent className="db-stack">
                        <div className="db-row">
                            <Input size="sm" value={chatModel} onChange={(e) => setChatModel(e.target.value)} placeholder="Model / alias" />
                            <Button size="sm" onClick={() => void sendPlayground()}>Send Completion</Button>
                        </div>
                        <Textarea size="sm" value={prompt} onChange={(e) => setPrompt(e.target.value)} rows={3} />
                        {reply && <pre className="db-pre">{reply}</pre>}
                    </CardContent>
                </Card>
            )}
        </div>
    );
}
