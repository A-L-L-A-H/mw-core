import { useEffect, useState } from "react";
import { Alert, AlertDescription, AlertTitle } from "@moonwitness/ui/components/alert";
import { Badge, type BadgeVariant } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@moonwitness/ui/components/tabs";
import { useApp } from "../context/AppContext";
import { apiSend } from "../lib/pb";
import type { WebhookConsumerItem, WebhookDeliveryItem, WebhookProviderItem } from "../lib/types";

function statusVariant(status: WebhookDeliveryItem["status"]): BadgeVariant {
    if (status === "delivered") return "success";
    if (status === "pending") return "warning";
    if (status === "dlq") return "magenta";
    return "destructive";
}

export function WebhooksPage() {
    const { rbac, notify, notifyError } = useApp();
    const canView = !!rbac.permissions.canViewWebhooks;
    const canManage = !!rbac.permissions.canManageWebhooks;

    const [deliveries, setDeliveries] = useState<readonly WebhookDeliveryItem[]>([]);
    const [providers, setProviders] = useState<readonly WebhookProviderItem[]>([]);
    const [consumers, setConsumers] = useState<readonly WebhookConsumerItem[]>([]);
    const [statusFilter, setStatusFilter] = useState("");
    const [slug, setSlug] = useState("");
    const [providerType, setProviderType] = useState<"midtrans" | "mw-pay-outbox" | "hmac-sha256">("midtrans");
    const [provSecret, setProvSecret] = useState("");
    const [consName, setConsName] = useState("");
    const [consUrl, setConsUrl] = useState("");
    const [consPattern, setConsPattern] = useState("*");
    const [consSecret, setConsSecret] = useState("");

    async function refresh() {
        if (!canView) return;
        try {
            const q = statusFilter ? `?status=${encodeURIComponent(statusFilter)}` : "";
            const delRes = await apiSend<{ deliveries: WebhookDeliveryItem[] }>(`/deliveries${q}`);
            setDeliveries(delRes.deliveries ?? []);
            if (canManage) {
                const [pRes, cRes] = await Promise.all([
                    apiSend<{ providers: WebhookProviderItem[] }>("/api/webhooks/providers"),
                    apiSend<{ consumers: WebhookConsumerItem[] }>("/api/webhooks/consumers"),
                ]);
                setProviders(pRes.providers ?? []);
                setConsumers(cRes.consumers ?? []);
            }
        } catch (err) {
            notifyError(err);
        }
    }

    useEffect(() => {
        void refresh();
    }, [canView, canManage, statusFilter]);

    async function addProvider() {
        if (!slug.trim()) return;
        try {
            await apiSend("/api/webhooks/providers", "POST", {
                slug: slug.trim(), providerType, secret: provSecret.trim(), active: true,
            });
            setSlug("");
            setProvSecret("");
            notify("Webhook provider saved");
            await refresh();
        } catch (err) {
            notifyError(err);
        }
    }

    async function deleteProvider(id: string) {
        try {
            await apiSend(`/api/webhooks/providers/${encodeURIComponent(id)}`, "DELETE");
            notify("Webhook provider deleted");
            await refresh();
        } catch (err) {
            notifyError(err);
        }
    }

    async function addConsumer() {
        if (!consName.trim() || !consUrl.trim()) return;
        try {
            await apiSend("/api/webhooks/consumers", "POST", {
                name: consName.trim(),
                url: consUrl.trim(),
                eventPattern: consPattern.trim() || "*",
                secret: consSecret.trim(),
                active: true,
            });
            setConsName("");
            setConsUrl("");
            setConsSecret("");
            notify("Webhook consumer saved");
            await refresh();
        } catch (err) {
            notifyError(err);
        }
    }

    async function deleteConsumer(id: string) {
        try {
            await apiSend(`/api/webhooks/consumers/${encodeURIComponent(id)}`, "DELETE");
            notify("Webhook consumer deleted");
            await refresh();
        } catch (err) {
            notifyError(err);
        }
    }

    async function replayDelivery(id: string) {
        try {
            await apiSend(`/api/webhooks/deliveries/${encodeURIComponent(id)}/replay`, "POST");
            notify("Delivery replayed");
            await refresh();
        } catch (err) {
            notifyError(err);
        }
    }

    if (!canView) {
        return (
            <Alert variant="warning">
                <AlertTitle>Operator Role Required</AlertTitle>
                <AlertDescription>Sign in as Operator, Admin, or Owner to inspect webhook deliveries.</AlertDescription>
            </Alert>
        );
    }

    return (
        <div className="db-stack">
            <div className="db-between">
                <div>
                    <h2 style={{ margin: 0 }}>Webhook Broker &amp; Fan-Out</h2>
                    <span className="db-muted">Verified ingress (/webhooks/:provider), dedupe, retries &amp; DLQ</span>
                </div>
                <Button size="sm" variant="outline" onClick={() => void refresh()}>Refresh</Button>
            </div>

            <Tabs defaultValue="deliveries">
                <TabsList>
                    <TabsTrigger value="deliveries">Deliveries ({deliveries.length})</TabsTrigger>
                    {canManage && <TabsTrigger value="providers">Providers ({providers.length})</TabsTrigger>}
                    {canManage && <TabsTrigger value="consumers">Consumers ({consumers.length})</TabsTrigger>}
                </TabsList>

                <TabsContent value="deliveries">
                    <Card padding="sm">
                        <CardHeader>
                            <div className="db-between">
                                <CardTitle>Delivery Log</CardTitle>
                                <select className="db-select" aria-label="Filter delivery status" value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)}>
                                    <option value="">All Statuses</option>
                                    <option value="pending">pending</option>
                                    <option value="delivered">delivered</option>
                                    <option value="failed">failed</option>
                                    <option value="dlq">dlq</option>
                                </select>
                            </div>
                        </CardHeader>
                        <CardContent>
                            <table className="db-table">
                                <thead><tr><th>Status</th><th>Event Type</th><th>Target URL</th><th>Attempts</th><th>Error</th>{canManage && <th>Action</th>}</tr></thead>
                                <tbody>
                                    {deliveries.map((d) => (
                                        <tr key={d.id}>
                                            <td><Badge variant={statusVariant(d.status)}>{d.status}</Badge></td>
                                            <td className="db-mono">{d.eventType}</td>
                                            <td className="db-mono">{d.targetUrl}</td>
                                            <td>{d.attempts}/{d.maxAttempts}</td>
                                            <td className="db-muted">{d.lastError || (d.lastStatus ? `HTTP ${d.lastStatus}` : "—")}</td>
                                            {canManage && (
                                                <td><Button size="xs" variant="outline" onClick={() => void replayDelivery(d.id)}>Replay</Button></td>
                                            )}
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </CardContent>
                    </Card>
                </TabsContent>

                {canManage && (
                    <TabsContent value="providers">
                        <Card padding="sm">
                            <CardHeader><CardTitle>Webhook Providers</CardTitle></CardHeader>
                            <CardContent className="db-stack">
                                <div className="db-row">
                                    <Input size="sm" value={slug} onChange={(e) => setSlug(e.target.value)} placeholder="slug (midtrans)" />
                                    <select className="db-select" aria-label="Provider type" value={providerType} onChange={(e) => setProviderType(e.target.value as WebhookProviderItem["providerType"])}>
                                        <option value="midtrans">midtrans</option>
                                        <option value="mw-pay-outbox">mw-pay-outbox</option>
                                        <option value="hmac-sha256">hmac-sha256</option>
                                    </select>
                                    <Input size="sm" type="password" value={provSecret} onChange={(e) => setProvSecret(e.target.value)} placeholder="Signing secret" />
                                    <Button size="sm" onClick={() => void addProvider()}>Save Provider</Button>
                                </div>
                                <table className="db-table">
                                    <thead><tr><th>Slug</th><th>Type</th><th>Secret</th><th>Active</th><th>Action</th></tr></thead>
                                    <tbody>
                                        {providers.map((p) => (
                                            <tr key={p.id}>
                                                <td className="db-mono">{p.slug}</td>
                                                <td><Badge variant="cyan">{p.providerType}</Badge></td>
                                                <td className="db-mono">{p.secretMask}</td>
                                                <td><Badge variant={p.active ? "success" : "default"}>{p.active ? "active" : "off"}</Badge></td>
                                                <td><Button size="xs" variant="destructive" onClick={() => void deleteProvider(p.id)}>Delete</Button></td>
                                            </tr>
                                        ))}
                                    </tbody>
                                </table>
                            </CardContent>
                        </Card>
                    </TabsContent>
                )}

                {canManage && (
                    <TabsContent value="consumers">
                        <Card padding="sm">
                            <CardHeader><CardTitle>Webhook Consumers</CardTitle></CardHeader>
                            <CardContent className="db-stack">
                                <div className="db-row">
                                    <Input size="sm" value={consName} onChange={(e) => setConsName(e.target.value)} placeholder="Consumer name" />
                                    <Input size="sm" value={consUrl} onChange={(e) => setConsUrl(e.target.value)} placeholder="https://example.com/hook" />
                                    <Input size="sm" value={consPattern} onChange={(e) => setConsPattern(e.target.value)} placeholder="Pattern (*, midtrans.*)" />
                                    <Input size="sm" type="password" value={consSecret} onChange={(e) => setConsSecret(e.target.value)} placeholder="Outbound secret" />
                                    <Button size="sm" onClick={() => void addConsumer()}>Add Consumer</Button>
                                </div>
                                <table className="db-table">
                                    <thead><tr><th>Name</th><th>Pattern</th><th>URL</th><th>Secret</th><th>Action</th></tr></thead>
                                    <tbody>
                                        {consumers.map((c) => (
                                            <tr key={c.id}>
                                                <td>{c.name}</td>
                                                <td className="db-mono">{c.eventPattern}</td>
                                                <td className="db-mono">{c.url}</td>
                                                <td className="db-mono">{c.secretMask}</td>
                                                <td><Button size="xs" variant="destructive" onClick={() => void deleteConsumer(c.id)}>Delete</Button></td>
                                            </tr>
                                        ))}
                                    </tbody>
                                </table>
                            </CardContent>
                        </Card>
                    </TabsContent>
                )}
            </Tabs>
        </div>
    );
}
