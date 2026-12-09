import { useEffect, useState } from "react";
import { Alert, AlertDescription, AlertTitle } from "@moonwitness/ui/components/alert";
import { Badge } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import { useApp } from "../context/AppContext";
import { apiSend } from "../lib/pb";

interface VaultEntryItem {
    readonly id: string;
    readonly name: string;
    readonly kind: string;
    readonly hasTotp: boolean;
}

interface AuditItem {
    readonly id: string;
    readonly action: string;
    readonly actor: string;
    readonly summary: string;
    readonly created: string;
}

export function VaultPage() {
    const { activeProject, rbac, notify, notifyError } = useApp();
    const isOwner = !!rbac.permissions.canUnlockVault;
    const canManage = !!rbac.permissions.canManageVault;

    const [unlocked, setUnlocked] = useState(false);
    const [passphrase, setPassphrase] = useState("");
    const [entries, setEntries] = useState<readonly VaultEntryItem[]>([]);
    const [audit, setAudit] = useState<readonly AuditItem[]>([]);
    const [name, setName] = useState("");
    const [kind, setKind] = useState("api_key");
    const [secret, setSecret] = useState("");
    const [totpSecret, setTotpSecret] = useState("");
    const [revealed, setRevealed] = useState<{ id: string; value: string } | null>(null);
    const [totpOut, setTotpOut] = useState<{ id: string; code: string; remaining: number } | null>(null);

    async function refresh() {
        if (!canManage) return;
        const proj = activeProject?.id ? `?project=${encodeURIComponent(activeProject.id)}` : "";
        try {
            const [st, list, aud] = await Promise.all([
                apiSend<{ unlocked: boolean }>(`/api/vault/status${proj}`),
                apiSend<{ entries: VaultEntryItem[] }>(`/api/vault/entries${proj}`),
                apiSend<{ audit: AuditItem[] }>(`/api/vault/audit${proj}`),
            ]);
            setUnlocked(st.unlocked);
            setEntries(list.entries ?? []);
            setAudit(aud.audit ?? []);
        } catch (err) {
            notifyError(err);
        }
    }

    useEffect(() => {
        void refresh();
    }, [canManage, activeProject?.id]);

    async function unlockVault() {
        try {
            await apiSend("/api/vault/unlock", "POST", { passphrase });
            setPassphrase("");
            notify("Vault unlocked (Argon2id + XChaCha20-Poly1305)");
            await refresh();
        } catch (err) {
            notifyError(err);
        }
    }

    async function lockVault() {
        try {
            await apiSend("/api/vault/lock", "POST");
            setRevealed(null);
            notify("Vault locked");
            await refresh();
        } catch (err) {
            notifyError(err);
        }
    }

    async function addEntry() {
        try {
            await apiSend("/api/vault/entries", "POST", {
                project: activeProject?.id ?? "", name: name.trim(), kind, secret, totpSecret: totpSecret.trim(),
            });
            setName("");
            setSecret("");
            setTotpSecret("");
            notify("Encrypted entry saved");
            await refresh();
        } catch (err) {
            notifyError(err);
        }
    }

    async function readTotp(id: string) {
        try {
            const res = await apiSend<{ code: string; remainingSeconds: number }>(`/api/vault/entries/${id}/totp`);
            setTotpOut({ id, code: res.code, remaining: res.remainingSeconds });
        } catch (err) {
            notifyError(err);
        }
    }

    async function revealSecret(id: string) {
        try {
            const res = await apiSend<{ secret: string }>(`/api/vault/entries/${id}/secret`);
            setRevealed({ id, value: res.secret });
            await refresh();
        } catch (err) {
            notifyError(err);
        }
    }

    async function removeEntry(id: string) {
        try {
            await apiSend(`/api/vault/entries/${id}`, "DELETE");
            notify("Entry deleted");
            await refresh();
        } catch (err) {
            notifyError(err);
        }
    }

    if (!canManage) {
        return (
            <Alert variant="destructive">
                <AlertTitle>Admin or Owner Role Required</AlertTitle>
                <AlertDescription>Your current role ({rbac.role}) cannot access encrypted Vault custody.</AlertDescription>
            </Alert>
        );
    }

    return (
        <div className="db-stack">
            <div className="db-between">
                <div>
                    <h2 style={{ margin: 0 }}>Sovereign Encrypted Vault &amp; TOTP</h2>
                    <span className="db-muted">Argon2id + XChaCha20-Poly1305 custody replacing legacy vault/</span>
                </div>
                <Badge variant={unlocked ? "success" : "warning"}>{unlocked ? "UNLOCKED" : "LOCKED"}</Badge>
            </div>

            {isOwner && (
                <Card padding="sm">
                    <div className="db-row">
                        {!unlocked ? (
                            <>
                                <Input size="sm" type="password" value={passphrase} onChange={(e) => setPassphrase(e.target.value)} placeholder="Master passphrase" />
                                <Button size="sm" onClick={() => void unlockVault()}>Unlock Vault</Button>
                            </>
                        ) : (
                            <Button size="sm" variant="destructive" onClick={() => void lockVault()}>Lock Vault</Button>
                        )}
                    </div>
                </Card>
            )}

            <div className="db-grid-2">
                <Card padding="sm">
                    <CardHeader><CardTitle>Store Encrypted Secret</CardTitle></CardHeader>
                    <CardContent className="db-stack">
                        <Input size="sm" value={name} onChange={(e) => setName(e.target.value)} placeholder="Entry name (COOLIFY_TOKEN)" />
                        <select className="db-select" value={kind} onChange={(e) => setKind(e.target.value)}>
                            <option value="api_key">api_key</option>
                            <option value="coolify">coolify</option>
                            <option value="ssh">ssh</option>
                            <option value="totp">totp</option>
                            <option value="generic">generic</option>
                        </select>
                        <Input size="sm" type="password" value={secret} onChange={(e) => setSecret(e.target.value)} placeholder="Secret value" />
                        <Input size="sm" value={totpSecret} onChange={(e) => setTotpSecret(e.target.value)} placeholder="Optional Base32 TOTP secret" />
                        <Button size="sm" disabled={!unlocked} onClick={() => void addEntry()}>Encrypt &amp; Save</Button>
                    </CardContent>
                </Card>

                <Card padding="sm">
                    <CardHeader><CardTitle>Stored Entries ({entries.length})</CardTitle></CardHeader>
                    <CardContent className="db-stack">
                        {entries.map((item) => (
                            <div key={item.id} className="db-row">
                                <strong>{item.name}</strong>
                                <Badge variant="cyan">{item.kind}</Badge>
                                {item.hasTotp && <Button size="xs" variant="outline" onClick={() => void readTotp(item.id)}>TOTP</Button>}
                                {isOwner && <Button size="xs" variant="secondary" onClick={() => void revealSecret(item.id)}>Reveal</Button>}
                                <Button size="xs" variant="destructive" onClick={() => void removeEntry(item.id)}>Delete</Button>
                            </div>
                        ))}
                        {totpOut && <Badge variant="primary">TOTP: {totpOut.code} ({totpOut.remaining}s)</Badge>}
                        {revealed && <pre className="db-pre">{revealed.value}</pre>}
                    </CardContent>
                </Card>
            </div>

            <Card padding="sm">
                <CardHeader><CardTitle>Append-Only Audit Log</CardTitle></CardHeader>
                <CardContent>
                    <table className="db-table">
                        <thead><tr><th>Action</th><th>Actor</th><th>Summary</th><th>Time</th></tr></thead>
                        <tbody>
                            {audit.map((a) => (
                                <tr key={a.id}><td>{a.action}</td><td className="db-mono">{a.actor}</td><td>{a.summary}</td><td>{a.created}</td></tr>
                            ))}
                        </tbody>
                    </table>
                </CardContent>
            </Card>
        </div>
    );
}
