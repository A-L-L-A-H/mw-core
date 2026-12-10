package hooks

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// ProofPlanRootEnv names the environment variable pointing at the workspace root
// that owns the ".plan" directory. Tests use it to write proofs into a temporary
// directory instead of the real workspace.
const ProofPlanRootEnv = "DOODLEBOOK_PLAN_ROOT"

// ErrProofConflict is returned when a proof file already exists for the task with
// a different proof_hash. The existing file is never overwritten.
var ErrProofConflict = errors.New("proof file already exists with a different hash")

// proofNameRe restricts plan ids and task codes to a single safe path segment so
// a proof can never be written outside .plan/<plan-id>/evidence/.
var proofNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// ProofCommand is a single verification command and the exit code observed for it.
type ProofCommand struct {
	Cmd      string `json:"cmd"`
	ExitCode int    `json:"exit_code"`
}

// CriterionState records whether one acceptance criterion of the task is satisfied.
type CriterionState struct {
	Criterion string `json:"criterion"`
	Met       bool   `json:"met"`
}

// TaskProof is the TaskOS-compatible evidence document written on task completion.
type TaskProof struct {
	TaskURN                 string           `json:"task_urn"`
	PlanID                  string           `json:"plan_id"`
	TaskCode                string           `json:"task_code"`
	WaveID                  string           `json:"wave_id,omitempty"`
	Agent                   string           `json:"agent"`
	Commands                []ProofCommand   `json:"commands"`
	DiffFiles               []string         `json:"diff_files"`
	AcceptanceCriteriaState []CriterionState `json:"acceptance_criteria_state"`
	CommitSHA               *string          `json:"commit_sha"`
	ProofHash               string           `json:"proof_hash"`
	RecordedAt              string           `json:"recorded_at"`
	VerifyExitCode          int              `json:"verify_exit_code"`
}

// ProofContext carries the plan location and the agent-reported diff for a
// completion. Every field is optional: empty values are resolved from the task
// record and from the ".plan" bundle.
type ProofContext struct {
	PlanRoot  string
	PlanID    string
	TaskCode  string
	TaskURN   string
	DiffFiles []string
}

// proofPlanTask is the subset of a plan wave task definition used for evidence.
type proofPlanTask struct {
	URN          string `json:"urn"`
	Code         string `json:"code"`
	Title        string `json:"title"`
	Verification struct {
		Commands []struct {
			Cmd string `json:"cmd"`
		} `json:"commands"`
		AcceptanceCriteria []string `json:"acceptance_criteria"`
	} `json:"verification"`
}

type proofPlanWave struct {
	PlanID string          `json:"plan_id"`
	WaveID string          `json:"wave_id"`
	Tasks  []proofPlanTask `json:"tasks"`
}

// ProofPlanRoot returns the workspace root that owns the .plan directory.
func ProofPlanRoot() string {
	if root := strings.TrimSpace(os.Getenv(ProofPlanRootEnv)); root != "" {
		return root
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return "."
}

// ProofEvidencePath validates planID/taskCode and returns the only path where the
// evidence of that task may be written:
// <root>/.plan/<plan-id>/evidence/<task-code>.evidence.json
//
// The suffix is .evidence.json and not .proof.json on purpose: "plan-taskos lint"
// treats any *.proof.json under the evidence dir as its own completion proof and
// fails the plan when the document does not match that schema.
func ProofEvidencePath(root, planID, taskCode string) (string, error) {
	if !proofNameRe.MatchString(planID) || strings.Contains(planID, "..") {
		return "", fmt.Errorf("invalid plan id %q", planID)
	}
	if !proofNameRe.MatchString(taskCode) || strings.Contains(taskCode, "..") {
		return "", fmt.Errorf("invalid task code %q", taskCode)
	}
	name := taskCode + ".evidence.json"
	evidenceDir := filepath.Join(root, ".plan", planID, "evidence")
	path := filepath.Join(evidenceDir, name)
	if filepath.Dir(path) != filepath.Clean(evidenceDir) || filepath.Base(path) != name {
		return "", fmt.Errorf("refusing to write proof outside %q", evidenceDir)
	}
	return path, nil
}

// WriteTaskProof writes the TaskOS-compatible evidence document of a completed
// task. The export is skipped (empty path, nil error) when the task carries no
// plan context, so completions that are not part of a plan bundle keep working.
//
// An existing proof recorded with a different proof_hash is never overwritten:
// ErrProofConflict is returned instead. The created flag reports whether this
// call created the file; it is false for an idempotent repeat of the same proof.
func WriteTaskProof(task *core.Record, agent string, verifyExit int, commitSha, proofHash string, ctx ProofContext) (path string, created bool, err error) {
	ctx = resolveProofContext(task, ctx)
	if ctx.PlanID == "" || ctx.TaskCode == "" {
		return "", false, nil
	}

	path, err = ProofEvidencePath(ctx.PlanRoot, ctx.PlanID, ctx.TaskCode)
	if err != nil {
		return "", false, err
	}

	proof := buildTaskProof(task, agent, verifyExit, commitSha, proofHash, ctx)
	raw, err := json.MarshalIndent(proof, "", "  ")
	if err != nil {
		return "", false, fmt.Errorf("marshal proof: %w", err)
	}
	raw = append(raw, '\n')

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", false, fmt.Errorf("create evidence dir: %w", err)
	}

	// O_EXCL keeps the write create-only: an existing proof is compared, never replaced.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return path, false, checkExistingProof(path, proofHash)
		}
		return "", false, fmt.Errorf("create proof file: %w", err)
	}
	if _, err := f.Write(raw); err != nil {
		f.Close()
		os.Remove(path)
		return "", false, fmt.Errorf("write proof file: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return "", false, fmt.Errorf("close proof file: %w", err)
	}
	return path, true, nil
}

// RemoveTaskProof deletes a proof file that this process just created, so a failed
// completion leaves no evidence behind.
func RemoveTaskProof(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	_ = os.Remove(path)
}

// checkExistingProof accepts an already recorded proof only when its hash matches.
func checkExistingProof(path, proofHash string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("%w: unreadable proof %s: %v", ErrProofConflict, path, err)
	}
	var existing TaskProof
	if err := json.Unmarshal(raw, &existing); err != nil {
		return fmt.Errorf("%w: unparseable proof %s", ErrProofConflict, path)
	}
	if existing.ProofHash == "" || existing.ProofHash != proofHash {
		return fmt.Errorf("%w: %s", ErrProofConflict, path)
	}
	return nil
}

// resolveProofContext fills the gaps of ctx from the task record and the plan root.
func resolveProofContext(task *core.Record, ctx ProofContext) ProofContext {
	if strings.TrimSpace(ctx.PlanRoot) == "" {
		ctx.PlanRoot = ProofPlanRoot()
	}
	if ctx.PlanID == "" {
		ctx.PlanID = recordFirstString(task, "planId", "planID", "plan")
	}
	if ctx.TaskCode == "" {
		ctx.TaskCode = recordFirstString(task, "taskCode", "code")
	}
	if ctx.TaskURN == "" {
		ctx.TaskURN = recordFirstString(task, "taskUrn", "urn")
	}
	// A task projected from a plan bundle only needs its urn to be exportable.
	if ctx.PlanID == "" {
		ctx.PlanID = planIDFromURN(ctx.TaskURN)
	}
	if ctx.TaskCode == "" {
		ctx.TaskCode = taskCodeFromURN(ctx.TaskURN)
	}
	if len(ctx.DiffFiles) == 0 && task != nil {
		var files []string
		if err := task.UnmarshalJSONField("diffFiles", &files); err == nil {
			ctx.DiffFiles = files
		}
	}
	return ctx
}

// buildTaskProof assembles the evidence payload from the plan bundle and the task.
func buildTaskProof(task *core.Record, agent string, verifyExit int, commitSha, proofHash string, ctx ProofContext) TaskProof {
	waveID, planTask, found := findPlanTask(ctx.PlanRoot, ctx.PlanID, ctx.TaskCode)

	if waveID == "" && task != nil {
		waveID = recordFirstString(task, "wave")
	}

	urn := ctx.TaskURN
	if urn == "" && found {
		urn = planTask.URN
	}
	if urn == "" {
		urn = synthesizeTaskURN(ctx.PlanID, waveID, ctx.TaskCode)
	}

	// verifyExit is the aggregate exit code of the task verification run, so every
	// command of the task carries it and the criteria are met only when it is 0.
	commands := make([]ProofCommand, 0)
	criteria := make([]CriterionState, 0)
	if found {
		for _, c := range planTask.Verification.Commands {
			if strings.TrimSpace(c.Cmd) == "" {
				continue
			}
			commands = append(commands, ProofCommand{Cmd: c.Cmd, ExitCode: verifyExit})
		}
		for _, c := range planTask.Verification.AcceptanceCriteria {
			criteria = append(criteria, CriterionState{Criterion: c, Met: verifyExit == 0})
		}
	}

	diffFiles := ctx.DiffFiles
	if diffFiles == nil {
		diffFiles = []string{}
	}

	var commit *string
	if commitSha = strings.TrimSpace(commitSha); commitSha != "" {
		commit = &commitSha
	}

	return TaskProof{
		TaskURN:                 urn,
		PlanID:                  ctx.PlanID,
		TaskCode:                ctx.TaskCode,
		WaveID:                  waveID,
		Agent:                   agent,
		Commands:                commands,
		DiffFiles:               diffFiles,
		AcceptanceCriteriaState: criteria,
		CommitSHA:               commit,
		ProofHash:               proofHash,
		RecordedAt:              time.Now().UTC().Format(time.RFC3339),
		VerifyExitCode:          verifyExit,
	}
}

// synthesizeTaskURN builds the TaskOS urn shape when the bundle has no definition
// for the task.
func synthesizeTaskURN(planID, waveID, taskCode string) string {
	if waveID == "" {
		return "urn:mw:work:" + planID + ":" + taskCode
	}
	return "urn:mw:work:" + planID + ":" + waveID + "/" + taskCode
}

// taskCodeFromURN returns the trailing code of a TaskOS urn
// (urn:mw:work:<org>/<repo>:<plan-id>:<wave>/<code>).
func taskCodeFromURN(urn string) string {
	tail := strings.TrimSpace(urn)
	if i := strings.LastIndex(tail, ":"); i >= 0 {
		tail = tail[i+1:]
	}
	if i := strings.LastIndex(tail, "/"); i >= 0 {
		tail = tail[i+1:]
	}
	return tail
}

// planIDFromURN returns the plan id segment of a TaskOS urn.
func planIDFromURN(urn string) string {
	parts := strings.Split(strings.TrimSpace(urn), ":")
	if len(parts) < 4 {
		return ""
	}
	planID := strings.TrimSpace(parts[len(parts)-2])
	if !proofNameRe.MatchString(planID) || strings.Contains(planID, "..") {
		return ""
	}
	return planID
}

// findPlanTask reads <root>/.plan/<plan-id>/waves/*.json and returns the wave id
// and the task definition whose code matches.
func findPlanTask(root, planID, taskCode string) (string, proofPlanTask, bool) {
	files, err := filepath.Glob(filepath.Join(root, ".plan", planID, "waves", "*.json"))
	if err != nil {
		return "", proofPlanTask{}, false
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		var wave proofPlanWave
		if err := json.Unmarshal(raw, &wave); err != nil {
			continue
		}
		for _, t := range wave.Tasks {
			if strings.EqualFold(strings.TrimSpace(t.Code), taskCode) {
				return wave.WaveID, t, true
			}
		}
	}
	return "", proofPlanTask{}, false
}

// recordFirstString returns the first non-empty text value among the given task fields.
func recordFirstString(task *core.Record, fields ...string) string {
	if task == nil {
		return ""
	}
	for _, f := range fields {
		if v := strings.TrimSpace(task.GetString(f)); v != "" {
			return v
		}
	}
	return ""
}
