package hooks

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// EvidenceRecord is the verbatim archive of a pre-contract proof or review JSON
// document. The old `.plan/` envelopes carry fields (`status`, `handoff`,
// `reviewer_verdict`, …) that the v2 `SchemaProof` contract has no place for.
// Rather than flattening them and losing evidence, the raw document is stored
// with its own SHA-256 and the task urn that ties it to a work order.
type EvidenceRecord struct {
	Raw       string `json:"raw"`
	Urn       string `json:"urn"`
	Kind      string `json:"kind"`
	SHA256    string `json:"sha256"`
	SourceRel string `json:"sourceRel"`
}

// ImportEvidence copies `.plan/**/evidence/*.proof.json` and `*.review.json`
// into the append-only `agentEvents` stream as `plan.evidence` events. It never
// creates a taskProof/taskReview: those collections are reserved for the new
// claim → submit-proof → review contract.
func ImportEvidence(app core.App, root string) (map[string]any, error) {
	col, err := app.FindCollectionByNameOrId("agentEvents")
	if err != nil {
		return nil, err
	}
	imported, skipped, failed := 0, 0, 0
	for _, suffix := range []string{".proof.json", ".review.json"} {
		for _, file := range walkEvidence(filepath.Join(root, ".plan"), suffix) {
			raw, err := os.ReadFile(file)
			if err != nil {
				failed++
				continue
			}
			record, err := parseEvidence(file, raw, suffix)
			if err != nil {
				failed++
				continue
			}
			rel, _ := filepath.Rel(root, file)
			source := filepath.ToSlash(rel)
			if hasEvidence(app, record.SHA256, record.Urn, source) {
				skipped++
				continue
			}
			payload, _ := json.Marshal(map[string]any{
				"kind": record.Kind, "sha256": record.SHA256,
				"task_urn": record.Urn, "source": source, "document": json.RawMessage(record.Raw),
			})
			ev := core.NewRecord(col)
			ev.Set("kind", "plan.evidence")
			ev.Set("actor", "migration")
			ev.Set("role", "system")
			ev.Set("status", "ok")
			ev.Set("ts", time.Now().UTC().Format(time.RFC3339))
			ev.Set("summary", "archived "+record.Kind+" evidence "+record.Urn)
			ev.Set("taskUrn", record.Urn)
			ev.Set("payload", string(payload))
			if err := app.Save(ev); err != nil {
				failed++
				continue
			}
			imported++
		}
	}
	return map[string]any{"imported": imported, "skipped": skipped, "failed": failed}, nil
}

func parseEvidence(file string, raw []byte, suffix string) (EvidenceRecord, error) {
	sum := sha256.Sum256(raw)
	record := EvidenceRecord{
		Raw:       string(raw),
		SHA256:    hex.EncodeToString(sum[:]),
		SourceRel: filepath.ToSlash(file),
		Kind:      "review",
	}
	if strings.HasSuffix(suffix, "proof.json") {
		record.Kind = "proof"
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return record, err
	}
	urn, _ := doc["task_urn"].(string)
	if urn == "" {
		// Two frozen legacy proofs predate the urn contract. Keep their evidence
		// under a deterministic urn derived from the file path instead of dropping
		// them — the SHA-256 still identifies the exact original document.
		sum := strings.ToLower(record.SHA256)
		urn = "urn:mw:work:legacy:" + record.Kind + ":" + sum[:16]
	}
	record.Urn = urn
	return record, nil
}

func walkEvidence(dir, suffix string) []string {
	var out []string
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(d.Name(), suffix) {
			out = append(out, path)
		}
		return nil
	})
	return out
}

func hasEvidence(app core.App, sum, urn, source string) bool {
	recs, err := app.FindRecordsByFilter("agentEvents",
		"kind = 'plan.evidence' && taskUrn = {:u}", "", 10, 0, dbx.Params{"u": urn})
	if err != nil {
		return false
	}
	for _, rec := range recs {
		var payload struct {
			SHA256 string `json:"sha256"`
			Source string `json:"source"`
		}
		if json.Unmarshal([]byte(rec.GetString("payload")), &payload) == nil &&
			payload.SHA256 == sum && payload.Source == source {
			return true
		}
	}
	return false
}
