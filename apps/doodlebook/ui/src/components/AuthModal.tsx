import { useState, type FormEvent } from "react";
import { Button } from "@moonwitness/ui/components/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@moonwitness/ui/components/card";
import { Input } from "@moonwitness/ui/components/input";
import { useApp } from "../context/AppContext";
import { pb } from "../lib/pb";

export function AuthModal() {
    const { authModalOpen, setAuthModalOpen, refreshAuth, notify, notifyError } = useApp();
    const [mode, setMode] = useState<"login" | "register">("login");
    const [identity, setIdentity] = useState("");
    const [email, setEmail] = useState("");
    const [password, setPassword] = useState("");
    const [busy, setBusy] = useState(false);

    if (!authModalOpen) return null;

    async function handleSubmit(e: FormEvent) {
        e.preventDefault();
        setBusy(true);
        try {
            if (mode === "register") {
                await pb.collection("users").create({
                    username: identity.trim(),
                    email: email.trim(),
                    password,
                    passwordConfirm: password,
                });
                await pb.collection("users").authWithPassword(email.trim() || identity.trim(), password);
                notify("Account created and signed in");
            } else {
                await pb.collection("users").authWithPassword(identity.trim(), password);
                notify("Signed in");
            }
            setAuthModalOpen(false);
            setPassword("");
            await refreshAuth();
        } catch (err) {
            notifyError(err, "Authentication failed");
        } finally {
            setBusy(false);
        }
    }

    return (
        <div className="db-modal-backdrop" onClick={() => setAuthModalOpen(false)}>
            <div className="db-modal-box" onClick={(e) => e.stopPropagation()}>
                <Card padding="md">
                    <CardHeader>
                        <CardTitle>{mode === "login" ? "Sign in to DoodleBook" : "Create Account"}</CardTitle>
                        <CardDescription>Access Git repositories, agent leases, and workflows.</CardDescription>
                    </CardHeader>
                    <CardContent>
                        <form className="db-stack" onSubmit={(e) => void handleSubmit(e)}>
                            {mode === "register" && (
                                <Input
                                    size="sm"
                                    type="email"
                                    required
                                    value={email}
                                    onChange={(e) => setEmail(e.target.value)}
                                    placeholder="Email address"
                                />
                            )}
                            <Input
                                size="sm"
                                required
                                value={identity}
                                onChange={(e) => setIdentity(e.target.value)}
                                placeholder={mode === "login" ? "Email or username" : "Username"}
                            />
                            <Input
                                size="sm"
                                type="password"
                                required
                                value={password}
                                onChange={(e) => setPassword(e.target.value)}
                                placeholder="Password"
                            />
                            <div className="db-between">
                                <Button type="submit" size="sm" disabled={busy}>
                                    {mode === "login" ? "Sign in" : "Register"}
                                </Button>
                                <Button
                                    type="button"
                                    size="sm"
                                    variant="ghost"
                                    onClick={() => setMode(mode === "login" ? "register" : "login")}
                                >
                                    {mode === "login" ? "Need an account?" : "Have an account?"}
                                </Button>
                            </div>
                        </form>
                    </CardContent>
                </Card>
            </div>
        </div>
    );
}
