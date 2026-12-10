package hooks

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// SchemaProof is contracts/ecosystem/v1/proof.schema.json, field for field. The
// JSON tags are the contract, so a record produced here validates offline
// without a translator. Reordering a tag breaks that guarantee.
type SchemaProof struct {
	SchemaVersion           string            `json:"schema_version,omitempty"`
	TaskURN                 string            `json:"task_urn"`
	Code                    string            `json:"code,omitempty"`
	ParentProofHashes       []string          `json:"parent_proof_hashes,omitempty"`
	Commands                []StoredCommand   `json:"commands"`
	DiffFiles               []string          `json:"diff_files"`
	OwnerFilesVerified      bool              `json:"owner_files_verified,omitempty"`
	AcceptanceCriteriaState []StoredCriterion `json:"acceptance_criteria_state"`
	CommitSHA               *string           `json:"commit_sha,omitempty"`
	AgentRuntime            string            `json:"agent_runtime"`
	ModelTier               string            `json:"model_tier,omitempty"`
	VerifiedAt              string            `json:"verified_at"`
	EnvelopeSHA256          string            `json:"envelope_sha256,omitempty"`
}

type StoredCommand struct {
	Cmd             string `json:"cmd"`
	ExitCode        int    `json:"exit_code"`
	DurationMs      int    `json:"duration_ms,omitempty"`
	StdoutSHA256    string `json:"stdout_sha256,omitempty"`
	StderrSHA256    string `json:"stderr_sha256,omitempty"`
	RedactedExcerpt string `json:"redacted_excerpt,omitempty"`
}

type StoredCriterion struct {
	Criterion string `json:"criterion"`
	Satisfied bool   `json:"satisfied"`
	Evidence  string `json:"evidence,omitempty"`
}

// ProofInput is the submit-proof body. Field names match SchemaProof where the
// caller supplies contract-shaped data directly.
type ProofInput struct {
	TaskID             string            `json:"taskId"`
	Agent              string            `json:"agent"`
	Commands           []StoredCommand   `json:"commands"`
	DiffFiles          []string          `json:"diffFiles"`
	AcceptanceState    []StoredCriterion `json:"acceptanceCriteria"`
	CommitSHA          string            `json:"commitSha"`
	ModelTier          string            `json:"modelTier"`
	OwnerFilesVerified bool              `json:"ownerFilesVerified"`
	ParentProofHashes  []string          `json:"parentProofHashes"`
}

// ErrProofEnvelopeConflict is returned when a different proof already exists for
// the same task and envelope. The existing record is never overwritten. It is
// distinct from proof_export.go's ErrProofConflict, which guards the legacy
// on-disk evidence file.
var ErrProofEnvelopeConflict = errors.New("a different proof is already recorded for this task")

// EnvelopeHash hashes the record with envelope_sha256 blanked, so an edit to any
// other field changes the hash and a replay of an unchanged record does not.
// Go marshals struct fields in declaration order, so the bytes are stable.
func EnvelopeHash(p SchemaProof) string {
	blanked := p
	blanked.EnvelopeSHA256 = ""
	raw, err := json.Marshal(blanked)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func proofFromInput(in ProofInput, task *core.Record, agent string) (SchemaProof, error) {
	urn := strings.TrimSpace(task.GetString("urn"))
	if urn == "" {
		return SchemaProof{}, errors.New("task has no urn; import the plan bundle first")
	}
	if len(in.Commands) == 0 {
		return SchemaProof{}, errors.New("at least one command is required")
	}
	for _, c := range in.Commands {
		if strings.TrimSpace(c.Cmd) == "" {
			return SchemaProof{}, errors.New("a command is empty")
		}
	}
	if in.AcceptanceState == nil {
		in.AcceptanceState = []StoredCriterion{}
	}
	if in.DiffFiles == nil {
		in.DiffFiles = []string{}
	}
	proof := SchemaProof{
		SchemaVersion:           "1.0.0",
		TaskURN:                 urn,
		Code:                    strings.TrimSpace(task.GetString("code")),
		ParentProofHashes:       in.ParentProofHashes,
		Commands:                in.Commands,
		DiffFiles:               in.DiffFiles,
		OwnerFilesVerified:      in.OwnerFilesVerified,
		AcceptanceCriteriaState: in.AcceptanceState,
		AgentRuntime:            agent,
		ModelTier:               in.ModelTier,
		VerifiedAt:              time.Now().UTC().Format(time.RFC3339),
	}
	if sha := strings.TrimSpace(in.CommitSHA); sha != "" {
		proof.CommitSHA = &sha
	}
	proof.EnvelopeSHA256 = EnvelopeHash(proof)
	return proof, nil
}

// ScopeViolation reports the first diff file outside the declared scope. An
// absent or unparseable governance block means no scope is declared, and a scope
// check with no scope enforces nothing rather than everything.
func ScopeViolation(governanceJSON string, diff []string) string {
	var governance map[string]any
	if err := json.Unmarshal([]byte(governanceJSON), &governance); err != nil {
		return ""
	}
	raw, ok := governance["owner_files"]
	if !ok {
		return ""
	}
	owners, ok := raw.([]any)
	if !ok || len(owners) == 0 {
		return ""
	}
	allowed := make([]string, 0, len(owners))
	for _, o := range owners {
		if s, ok := o.(string); ok && s != "" {
			allowed = append(allowed, strings.TrimPrefix(s, "./"))
		}
	}
	for _, f := range diff {
		if !ownedBy(strings.TrimPrefix(f, "./"), allowed) {
			return f
		}
	}
	return ""
}

// ownedBy matches a path against a scope entry. `/**` covers everything beneath
// the directory, a literal entry covers its subtree, and shell globs are matched
// with path.Match so `tools/*.mjs` behaves the way a reader expects.
func ownedBy(p string, allowed []string) bool {
	for _, a := range allowed {
		if a == p {
			return true
		}
		if strings.HasSuffix(a, "/**") {
			base := strings.TrimSuffix(a, "/**")
			if p == base || strings.HasPrefix(p, base+"/") {
				return true
			}
			continue
		}
		if !strings.ContainsAny(a, "*?[") {
			if strings.HasPrefix(p, a+"/") {
				return true
			}
			continue
		}
		if ok, _ := path.Match(a, p); ok {
			return true
		}
	}
	return false
}
