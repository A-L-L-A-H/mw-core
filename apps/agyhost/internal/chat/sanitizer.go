package chat

import (
	"encoding/json"
	"errors"
	"strings"
)

const (
	UntrustedStart = "<<<UNTRUSTED_MODEL_OUTPUT_START>>>"
	UntrustedEnd   = "<<<UNTRUSTED_MODEL_OUTPUT_END>>>"
)

type CapabilityProposal struct {
	Capability string         `json:"capability"`
	Args       map[string]any `json:"args,omitempty"`
	Reason     string         `json:"reason,omitempty"`
}

var allowedReadOnlyTools = map[string]bool{
	"host.status":     true,
	"discovery.list":  true,
	"taskos.snapshot": true,
	"report.latest":   true,
	"doctor.check":    true,
	"sweeper.audit":   true,
	"sweeper.empire":  true,
}

func WrapUntrusted(content string) string {
	return UntrustedStart + "\n" + content + "\n" + UntrustedEnd
}

func ParseProposal(raw string) (*CapabilityProposal, error) {
	trimmed := strings.TrimSpace(raw)
	start := strings.Index(trimmed, "{")
	end := strings.LastIndex(trimmed, "}")
	if start == -1 || end == -1 || end <= start {
		return nil, errors.New("no JSON proposal found")
	}
	var p CapabilityProposal
	if err := json.Unmarshal([]byte(trimmed[start:end+1]), &p); err != nil {
		return nil, err
	}
	if p.Capability == "" {
		return nil, errors.New("empty capability")
	}
	return &p, nil
}

func IsReadOnlyAllowed(capability string) bool {
	return allowedReadOnlyTools[capability]
}

// mutatingCapabilities are capabilities that change host state. A chat
// proposal is an untrusted AI artifact: it may only ever name a read-only
// tool. Mutating capabilities require a signed DryRunPlan and explicit
// approval through the approval broker, so they are rejected here as well as
// being absent from the read-only allowlist (defence in depth).
var mutatingCapabilities = map[string]bool{
	"elevated.broker":          true,
	"update.apply":             true,
	"quarantine.restore":       true,
	"taskos.observatory.start": true,
	"report.generate":          true,
	"sweeper.clean":            true,
}

// RejectShellProposals rejects any proposal that names a shell, wildcard, or
// otherwise mutating capability. It fails closed: only capabilities that are
// absent from both the mutating set and the banned-substring list survive.
func RejectShellProposals(p *CapabilityProposal) error {
	if p == nil {
		return nil
	}
	lower := strings.ToLower(strings.TrimSpace(p.Capability))
	for _, banned := range []string{"exec", "shell", "cmd", "powershell", "bash", "delete", "rm", "format"} {
		if strings.Contains(lower, banned) {
			return errors.New("shell or destructive capability rejected")
		}
	}
	if mutatingCapabilities[lower] {
		return errors.New("mutating capability requires signed approval, not a chat proposal")
	}
	return nil
}
