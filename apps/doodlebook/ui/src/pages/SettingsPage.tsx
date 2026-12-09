import { useEffect, useState, type FormEvent } from "react";
import { Badge } from "@moonwitness/ui/components/badge";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import { Textarea } from "@moonwitness/ui/components/textarea";
import { useApp, type SkinId } from "../context/AppContext";
import { pb } from "../lib/pb";
import type { SSHKeyRecord } from "../lib/types";

export function SettingsPage() {
    const { user, rbac, skin, theme, setSkin, setTheme, notify, notifyError } = useApp();
    const [sshKeys, setSshKeys] = useState<readonly SSHKeyRecord[]>([]);
    const [keyName, setKeyName] = useState("");
    const [pubKey, setPubKey] = useState("");

    async function loadKeys() {
        if (!user) return;
        try {
            const list = await pb.collection("sshKeys").getFullList<SSHKeyRecord>({ sort: "-created" });
            setSshKeys(list);
        } catch {
            setSshKeys([]);
        }
    }

    useEffect(() => {
        void loadKeys();
    }, [user?.id]);

    async function addKey(e: FormEvent) {
        e.preventDefault();
        if (!user || !keyName.trim() || !pubKey.trim()) return;
        try {
            await pb.collection("sshKeys").create({
                user: user.id,
                name: keyName.trim(),
                key: pubKey.trim(),
            });
            setKeyName("");
            setPubKey("");
            notify("SSH key added for Git port :8022");
            await loadKeys();
        } catch (err) {
            notifyError(err);
        }
    }

    async function deleteKey(id: string) {
        try {
            await pb.collection("sshKeys").delete(id);
            notify("SSH key removed");
            await loadKeys();
        } catch (err) {
            notifyError(err);
        }
    }

    return (
        <div className="db-stack">
            <div className="db-between">
                <h2 style={{ margin: 0 }}>Account, SSH Keys &amp; Appearance</h2>
                <Badge variant="primary">Role: {rbac.role.toUpperCase()}</Badge>
            </div>

            <div className="db-grid-2">
                <Card padding="md">
                    <CardHeader>
                        <CardTitle>Profile &amp; Theme</CardTitle>
                        <CardDescription>{user ? `${user.username || user.id} (${user.email || "no email"})` : "Guest mode"}</CardDescription>
                    </CardHeader>
                    <CardContent className="db-stack">
                        <div className="db-row">
                            <span className="db-muted">Color Mode:</span>
                            <Button size="xs" variant={theme === "light" ? "default" : "outline"} onClick={() => setTheme("light")}>Light</Button>
                            <Button size="xs" variant={theme === "dark" ? "default" : "outline"} onClick={() => setTheme("dark")}>Dark</Button>
                        </div>
                        <div className="db-row">
                            <span className="db-muted">@moonwitness/ui Skin:</span>
                            <select className="db-select" value={skin} onChange={(e) => setSkin(e.target.value as SkinId)}>
                                <option value="doodlebook">DoodleBook (24 Crayon)</option>
                                <option value="moonwitness-compact">MW Compact</option>
                                <option value="arcade-neon">Arcade Neon</option>
                                <option value="moonwitness-ink">Archival Ink</option>
                            </select>
                        </div>
                    </CardContent>
                </Card>

                <Card padding="md">
                    <CardHeader>
                        <CardTitle>Git SSH Keys (Port 8022)</CardTitle>
                        <CardDescription>Required for pushing commits over ssh://{window.location.hostname}:8022/...</CardDescription>
                    </CardHeader>
                    <CardContent className="db-stack">
                        {user ? (
                            <>
                                <form className="db-stack" onSubmit={(e) => void addKey(e)}>
                                    <Input size="sm" required value={keyName} onChange={(e) => setKeyName(e.target.value)} placeholder="Key label (e.g. Windows Dev Laptop)" />
                                    <Textarea size="sm" required rows={2} value={pubKey} onChange={(e) => setPubKey(e.target.value)} placeholder="ssh-ed25519 AAAA..." />
                                    <div><Button size="sm" type="submit">Add SSH Key</Button></div>
                                </form>
                                {sshKeys.map((k) => (
                                    <div key={k.id} className="db-between">
                                        <div>
                                            <strong>{k.name}</strong>
                                            <div className="db-mono db-muted">{k.fingerprint || k.key.slice(0, 32)}</div>
                                        </div>
                                        <Button size="xs" variant="destructive" onClick={() => void deleteKey(k.id)}>Remove</Button>
                                    </div>
                                ))}
                            </>
                        ) : (
                            <p className="db-muted">Sign in to manage SSH keys.</p>
                        )}
                    </CardContent>
                </Card>
            </div>
        </div>
    );
}
