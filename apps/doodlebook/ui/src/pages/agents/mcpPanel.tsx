import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@moonwitness/ui/components/card";

const SNIPPET = JSON.stringify({
    mcpServers: { doodlebook: { url: `${window.location.origin}/mcp`, stdioCommand: "doodlebook mcp-stdio" } },
}, null, 2);

/** Native MCP endpoint config, unchanged from the original page. */
export function McpPanel() {
    return (
        <Card padding="sm">
            <CardHeader>
                <CardTitle>Native MCP Server Config</CardTitle>
                <CardDescription>Connect Antigravity, Claude, or Cursor via HTTP or CLI stdio.</CardDescription>
            </CardHeader>
            <CardContent><pre className="db-pre">{SNIPPET}</pre></CardContent>
        </Card>
    );
}
