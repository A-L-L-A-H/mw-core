package hooks

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// taskBoardView is the wire shape of one board row. It lives here so the board
// handler stays a single line per task: `agent_leases.go` is frozen by the
// code-minimalism ratchet, and the Control Room needs the identity fields
// (`urn`, `planId`) to join proofs and verdicts.
func taskBoardView(r *core.Record, globs, deps []string) map[string]any {
	return map[string]any{
		"id": r.Id, "urn": r.GetString("urn"), "planId": r.GetString("planId"),
		"code": r.GetString("code"), "title": r.GetString("title"),
		"wave": r.GetString("wave"), "status": r.GetString("status"),
		"priority": r.GetString("priority"), "riskTier": r.GetString("riskTier"),
		"modelTier": r.GetString("modelTier"), "attempts": r.GetInt("attempts"),
		"ownerGlobs": globs, "dependsOn": deps,
		"leasedBy": r.GetString("leasedBy"), "leaseExpiresAt": r.GetString("leaseExpiresAt"),
		"proofHash": r.GetString("proofHash"), "commitRef": r.GetString("commitRef"),
		"scope": r.GetString("scope"), "organization": r.GetString("organization"),
		"project": r.GetString("project"), "repository": r.GetString("repository"),
	}
}
