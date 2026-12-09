import { useEffect, useState } from "react";
import { Alert, AlertDescription, AlertTitle } from "@moonwitness/ui/components/alert";
import { Badge } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@moonwitness/ui/components/tabs";
import { useApp } from "../context/AppContext";
import { apiSend } from "../lib/pb";
import type { OIDCApiKeyItem, OIDCClientItem, OIDCSigningKeyItem, OIDCTenantItem } from "../lib/types";

export function IdentityPage() {
    const { rbac, notify, notifyError } = useApp();
    const canManage = !!rbac.permissions.canManageIdentity;

    const [tenants, setTenants] = useState<readonly OIDCTenantItem[]>([]);
    const [clients, setClients] = useState<readonly OIDCClientItem[]>([]);
    const [apiKeys, setApiKeys] = useState<readonly OIDCApiKeyItem[]>([]);
    const [signingKeys, setSigningKeys] = useState<readonly OIDCSigningKeyItem[]>([]);

    const [tSlug, setTSlug] = useState("");
    const [tName, setTName] = useState("");
    const [cName, setCName] = useState("");
    const [cRedirects, setCRedirects] = useState("http://localhost:3000/callback");
    const [cTenantId, setCTenantId] = useState("");
    const [mintedClient, setMintedClient] = useState<{ id: string; secret: string } | null>(null);
    const [kLabel, setKLabel] = useState("");
    const [kAppId, setKAppId] = useState("default");
    const [kScopes, setKScopes] = useState("tenant");
    const [mintedKey, setMintedKey] = useState("");

    async function refresh() {
        if (!canManage) return;
        try {
            const [tRes, cRes, kRes, jRes] = await Promise.all([
                apiSend<{ tenants: OIDCTenantItem[] }>("/v1/admin/tenants"),
                apiSend<{ clients: OIDCClientItem[] }>("/v1/admin/clients"),
                apiSend<{ keys: OIDCApiKeyItem[] }>("/v1/apikeys"),
                apiSend<{ keys: OIDCSigningKeyItem[] }>("/v1/admin/keys"),
            ]);
            setTenants(tRes.tenants ?? []);
            setClients(cRes.clients ?? []);
            setApiKeys(kRes.keys ?? []);
            setSigningKeys(jRes.keys ?? []);
            if (!cTenantId && tRes.tenants?.[0]?.id) setCTenantId(tRes.tenants[0].id);
        } catch (err) {
            notifyError(err);
        }
    }

    useEffect(() => {
        void refresh();
    }, [canManage]);

    async function createTenant() {
        if (!tSlug.trim() || !tName.trim()) return;
        try {
            await apiSend("/v1/admin/tenants", "POST", { slug: tSlug.trim(), name: tName.trim() });
            setTSlug("");
            setTName("");
            notify("Tenant created");
            await refresh();
        } catch (err) {
            notifyError(err);
        }
    }

    async function createClient() {
        if (!cName.trim()) return;
        try {
            const uris = cRedirects.split(",").map((s) => s.trim()).filter(Boolean);
            const res = await apiSend<{ client_id: string; client_secret: string }>("/v1/admin/clients", "POST", {
                tenant_id: cTenantId, name: cName.trim(), redirect_uris: uris,
            });
            setCName("");
            setMintedClient({ id: res.client_id, secret: res.client_secret });
            notify("OAuth client created");
            await refresh();
        } catch (err) {
            notifyError(err);
        }
    }

    async function deleteClient(id: string) {
        try { await apiSend(`/v1/admin/clients/${encodeURIComponent(id)}`, "DELETE"); notify("OAuth client deleted"); await refresh(); }
        catch (err) { notifyError(err); }
    }

    async function mintApiKey() {
        if (!kLabel.trim()) return;
        try {
            const res = await apiSend<{ key: string }>("/v1/apikeys", "POST", {
                label: kLabel.trim(), app_id: kAppId.trim() || "default", scopes: kScopes.split(",").map((s) => s.trim()).filter(Boolean),
            });
            setKLabel(""); setMintedKey(res.key); notify("API key minted"); await refresh();
        } catch (err) { notifyError(err); }
    }

    async function revokeApiKey(id: string) {
        try { await apiSend(`/v1/apikeys/${encodeURIComponent(id)}`, "DELETE"); notify("API key revoked"); await refresh(); }
        catch (err) { notifyError(err); }
    }

    async function rotateKey() {
        try { const res = await apiSend<{ kid: string }>("/v1/admin/keys/rotate", "POST"); notify(`Rotated key -> ${res.kid}`); await refresh(); }
        catch (err) { notifyError(err); }
    }

    if (!canManage) {
        return (
            <Alert variant="destructive">
                <AlertTitle>Admin or Owner Role Required</AlertTitle>
                <AlertDescription>Your current role ({rbac.role}) cannot manage OIDC identity &amp; SSO.</AlertDescription>
            </Alert>
        );
    }

    return (
        <div className="db-stack">
            <div className="db-between">
                <div>
                    <h2 style={{ margin: 0 }}>Sovereign OIDC Identity &amp; SSO</h2>
                    <span className="db-muted">Discovery /.well-known/openid-configuration, RS256 JWKS, tenants &amp; mwi_ keys</span>
                </div>
                <Button size="sm" variant="outline" onClick={() => void refresh()}>Refresh</Button>
            </div>

            <Tabs defaultValue="tenants">
                <TabsList>
                    <TabsTrigger value="tenants">Tenants ({tenants.length})</TabsTrigger>
                    <TabsTrigger value="clients">OAuth Clients ({clients.length})</TabsTrigger>
                    <TabsTrigger value="apikeys">API Keys ({apiKeys.length})</TabsTrigger>
                    <TabsTrigger value="jwks">JWKS / Signing Keys ({signingKeys.length})</TabsTrigger>
                </TabsList>

                <TabsContent value="tenants">
                    <Card padding="sm">
                        <CardHeader><CardTitle>Tenants</CardTitle></CardHeader>
                        <CardContent className="db-stack">
                            <div className="db-row">
                                <Input size="sm" value={tSlug} onChange={(e) => setTSlug(e.target.value)} placeholder="slug (acme)" />
                                <Input size="sm" value={tName} onChange={(e) => setTName(e.target.value)} placeholder="Display name" />
                                <Button size="sm" onClick={() => void createTenant()}>Create Tenant</Button>
                            </div>
                            <table className="db-table">
                                <thead><tr><th>Slug</th><th>Name</th><th>ID</th><th>Status</th></tr></thead>
                                <tbody>
                                    {tenants.map((t) => (
                                        <tr key={t.id}>
                                            <td className="db-mono">{t.slug}</td><td>{t.name}</td>
                                            <td className="db-mono">{t.id}</td>
                                            <td><Badge variant={t.status === "active" ? "success" : "warning"}>{t.status}</Badge></td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </CardContent>
                    </Card>
                </TabsContent>

                <TabsContent value="clients">
                    <Card padding="sm">
                        <CardHeader><CardTitle>OAuth 2.0 / PKCE Clients</CardTitle></CardHeader>
                        <CardContent className="db-stack">
                            <div className="db-row">
                                <Input size="sm" value={cName} onChange={(e) => setCName(e.target.value)} placeholder="Client name" />
                                <Input size="sm" value={cRedirects} onChange={(e) => setCRedirects(e.target.value)} placeholder="Redirect URIs CSV" />
                                <select className="db-select" aria-label="Client tenant" value={cTenantId} onChange={(e) => setCTenantId(e.target.value)}>
                                    <option value="">Default Tenant</option>
                                    {tenants.map((t) => <option key={t.id} value={t.id}>{t.slug}</option>)}
                                </select>
                                <Button size="sm" onClick={() => void createClient()}>Create Client</Button>
                            </div>
                            {mintedClient && (
                                <Alert variant="info">
                                    <AlertTitle>New Client Secret (shown once)</AlertTitle>
                                    <AlertDescription className="db-mono">{mintedClient.id} / {mintedClient.secret}</AlertDescription>
                                </Alert>
                            )}
                            <table className="db-table">
                                <thead><tr><th>Name</th><th>Client ID</th><th>Redirects</th><th>Status</th><th>Action</th></tr></thead>
                                <tbody>
                                    {clients.map((c) => (
                                        <tr key={c.id}>
                                            <td>{c.name}</td><td className="db-mono">{c.clientId}</td>
                                            <td className="db-mono">{(c.redirectUris ?? []).join(", ")}</td>
                                            <td><Badge variant="cyan">{c.status}</Badge></td>
                                            <td><Button size="xs" variant="destructive" onClick={() => void deleteClient(c.id)}>Delete</Button></td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </CardContent>
                    </Card>
                </TabsContent>

                <TabsContent value="apikeys">
                    <Card padding="sm">
                        <CardHeader><CardTitle>Scoped mwi_ API Keys</CardTitle></CardHeader>
                        <CardContent className="db-stack">
                            <div className="db-row">
                                <Input size="sm" value={kLabel} onChange={(e) => setKLabel(e.target.value)} placeholder="Key label" />
                                <Input size="sm" value={kAppId} onChange={(e) => setKAppId(e.target.value)} placeholder="app_id" />
                                <Input size="sm" value={kScopes} onChange={(e) => setKScopes(e.target.value)} placeholder="Scopes CSV" />
                                <Button size="sm" onClick={() => void mintApiKey()}>Mint API Key</Button>
                            </div>
                            {mintedKey && (
                                <Alert variant="info">
                                    <AlertTitle>New API Key (shown once)</AlertTitle>
                                    <AlertDescription className="db-mono">{mintedKey}</AlertDescription>
                                </Alert>
                            )}
                            <table className="db-table">
                                <thead><tr><th>Label</th><th>Key</th><th>App</th><th>Status</th><th>Action</th></tr></thead>
                                <tbody>
                                    {apiKeys.map((k) => (
                                        <tr key={k.id}>
                                            <td>{k.label}</td><td className="db-mono">{k.prefix}...{k.last4}</td>
                                            <td>{k.appId}</td>
                                            <td><Badge variant={k.status === "active" ? "success" : "destructive"}>{k.status}</Badge></td>
                                            <td>{k.status === "active" && <Button size="xs" variant="destructive" onClick={() => void revokeApiKey(k.id)}>Revoke</Button>}</td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </CardContent>
                    </Card>
                </TabsContent>

                <TabsContent value="jwks">
                    <Card padding="sm">
                        <CardHeader>
                            <div className="db-between">
                                <CardTitle>RS256 Signing Keys (JWKS)</CardTitle>
                                <Button size="sm" onClick={() => void rotateKey()}>Rotate Signing Key</Button>
                            </div>
                        </CardHeader>
                        <CardContent>
                            <table className="db-table">
                                <thead><tr><th>Key ID</th><th>Status</th><th>Expires</th><th>Retired</th></tr></thead>
                                <tbody>
                                    {signingKeys.map((k) => (
                                        <tr key={k.kid}>
                                            <td className="db-mono">{k.kid}</td>
                                            <td><Badge variant={k.status === "active" ? "success" : "warning"}>{k.status}</Badge></td>
                                            <td>{k.expires_at || "—"}</td><td>{k.retired_at || "—"}</td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </CardContent>
                    </Card>
                </TabsContent>
            </Tabs>
        </div>
    );
}
