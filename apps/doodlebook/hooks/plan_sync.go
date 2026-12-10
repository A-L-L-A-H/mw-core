package hooks

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The plan bundle is the single source of truth for plan content (see
// ADR-001: split-authority). This file only projects it into the `tasks`
// collection; nothing here ever writes back to `.plan`.
//
// Identity lives in columns, never in `content`: `content` is the human-written
// task body and the importer must not touch it. `urn` (added by migration
// 1794000014_plan_sync.go) is the idempotency key, `planId` names the bundle the
// task came from, `ownerFiles`/`ownerGlobs` carry the scope guard and
// `evidenceRef` points at the artifact the task has to produce.
const (
	// planRootEnvVar points the sync route at the directory that owns `.plan/`.
	planRootEnvVar = "DOODLEBOOK_PLAN_ROOT"

	// planProjectAccentColor matches the default settings accent color, used
	// only when the plan project has to be created on the fly.
	planProjectAccentColor = "#7445FF"
)

var (
	planIDPattern         = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
	planProjectPattern    = regexp.MustCompile(`^[a-z0-9_-]+$`)
	planProjectInvalid    = regexp.MustCompile(`[^a-z0-9_-]+`)
	planProjectRepeatedDs = regexp.MustCompile(`-{2,}`)
)

// ImportResult reports what one ImportPlanBundle run changed.
type ImportResult struct {
	PlanID  string   `json:"planId"`
	Project string   `json:"project"`
	Created int      `json:"created"`
	Updated int      `json:"updated"`
	Skipped int      `json:"skipped"`
	Errors  []string `json:"errors"`
	// Stale lists projected task ids that are absent from the bundle. They are
	// reported, never deleted: lifecycle state is owned by the board, not the plan.
	Stale []string `json:"stale"`
}

// legacyPlanEnvelope is the retired `content` projection marker. It is only ever
// read: pre-column projections are adopted into the `urn`/`planId` columns while
// their human-written `content` is left byte-identical.
type legacyPlanEnvelope struct {
	Marker string `json:"marker"`
	PlanID string `json:"planId"`
	URN    string `json:"urn"`
}

type planBundleManifest struct {
	SchemaVersion string `json:"schema_version"`
	PlanID        string `json:"plan_id"`
	Title         string `json:"title"`
	Repo          struct {
		Org  string `json:"org"`
		Name string `json:"name"`
	} `json:"repo"`
	Projections struct {
		TaskosProject  string `json:"taskos_project"`
		OrmProjectCode string `json:"orm_project_code"`
	} `json:"projections"`
	Waves []struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		WaveFile string `json:"wave_file"`
	} `json:"waves"`
}

type planBundleTask struct {
	URN       string `json:"urn"`
	Code      string `json:"code"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Lifecycle struct {
		Status        string `json:"status"`
		DeliveryStage string `json:"delivery_stage"`
		ModelTier     string `json:"model_tier"`
		RiskTier      string `json:"risk_tier"`
		Attempts      int    `json:"attempts"`
	} `json:"lifecycle"`
	Governance struct {
		OwnerFiles []string `json:"owner_files"`
		OwnerGlobs []string `json:"owner_globs"`
		Invariants []string `json:"invariants"`
		DoNot      []string `json:"do_not"`
	} `json:"governance"`
	Graph struct {
		DependsOn []string `json:"depends_on"`
	} `json:"graph"`
	Knowledge struct {
		SpecFiles     []string `json:"spec_files"`
		ADRFiles      []string `json:"adr_files"`
		InvariantURNs []string `json:"invariant_urns"`
		DocURNs       []string `json:"doc_urns"`
	} `json:"knowledge"`
	Verification struct {
		Commands []struct {
			Cmd              string `json:"cmd"`
			ExpectedExitCode int    `json:"expected_exit_code"`
		} `json:"commands"`
		AcceptanceCriteria []string `json:"acceptance_criteria"`
	} `json:"verification"`
	Projections struct {
		TaskosCode  string `json:"taskos_code"`
		EvidenceRef string `json:"evidence_ref"`
	} `json:"projections"`
}

type planBundleWave struct {
	PlanID string           `json:"plan_id"`
	WaveID string           `json:"wave_id"`
	Title  string           `json:"title"`
	Tasks  []planBundleTask `json:"tasks"`
}

// planBundleEntry couples a bundle task with the wave it came from.
type planBundleEntry struct {
	waveID string
	task   planBundleTask
}

// ImportPlanBundle projects `.plan/<planID>/manifest.json` and its wave files
// into the `tasks` collection.
//
// The import is keyed by the task `urn` column and idempotent: a re-import only
// refreshes projection fields (urn, planId, title, wave, priority, ownerFiles,
// ownerGlobs, evidenceRef, dependencies) and never touches execution fields
// (status, leasedBy, leaseExpiresAt, proofHash, commitRef) or the human-written
// `content`. All writes happen in one transaction.
func ImportPlanBundle(app core.App, root string, planID string) (ImportResult, error) {
	result := ImportResult{Errors: []string{}, Stale: []string{}}

	planID = strings.TrimSpace(planID)
	result.PlanID = planID
	if planID == "" {
		return result, errors.New("planId is required")
	}
	if !planIDPattern.MatchString(planID) {
		return result, fmt.Errorf("invalid planId %q: expected lowercase letters, digits, '-' or '_'", planID)
	}
	if strings.TrimSpace(root) == "" {
		return result, errors.New("plan bundle root is not configured")
	}

	manifest, waves, err := loadPlanBundle(root, planID)
	if err != nil {
		result.Errors = append(result.Errors, err.Error())
		return result, err
	}

	entries := make([]planBundleEntry, 0)
	for _, wave := range waves {
		for _, task := range wave.Tasks {
			if strings.TrimSpace(task.URN) == "" {
				result.Errors = append(result.Errors, fmt.Sprintf("wave %s has a task without urn", wave.WaveID))
				continue
			}
			entries = append(entries, planBundleEntry{waveID: wave.WaveID, task: task})
		}
	}

	err = app.RunInTransaction(func(txApp core.App) error {
		return importPlanEntries(txApp, planID, manifest, entries, &result)
	})
	if err != nil {
		result.Errors = append(result.Errors, err.Error())
		return result, err
	}
	return result, nil
}

// ImportPlanInline projects an inline manifest and task list into the `tasks`
// collection without reading `.plan/<planID>/manifest.json` from disk.
func ImportPlanInline(app core.App, planID string, manifest *planBundleManifest, tasks []planBundleTask) (ImportResult, error) {
	result := ImportResult{Errors: []string{}, Stale: []string{}}

	planID = strings.TrimSpace(planID)
	result.PlanID = planID
	if planID == "" {
		return result, errors.New("planId is required")
	}
	if !planIDPattern.MatchString(planID) {
		return result, fmt.Errorf("invalid planId %q: expected lowercase letters, digits, '-' or '_'", planID)
	}
	if manifest == nil {
		manifest = &planBundleManifest{PlanID: planID}
	} else if strings.TrimSpace(manifest.PlanID) == "" {
		manifest.PlanID = planID
	}

	entries := make([]planBundleEntry, 0, len(tasks))
	for _, task := range tasks {
		if strings.TrimSpace(task.URN) == "" {
			result.Errors = append(result.Errors, "inline task without urn")
			continue
		}
		entries = append(entries, planBundleEntry{waveID: "", task: task})
	}

	err := app.RunInTransaction(func(txApp core.App) error {
		return importPlanEntries(txApp, planID, manifest, entries, &result)
	})
	if err != nil {
		result.Errors = append(result.Errors, err.Error())
		return result, err
	}
	return result, nil
}

func importPlanEntries(txApp core.App, planID string, manifest *planBundleManifest, entries []planBundleEntry, result *ImportResult) error {
	project, err := ensurePlanProject(txApp, planID, manifest)
	if err != nil {
		return err
	}
	result.Project = project.Id

	authorID, err := resolvePlanAuthor(txApp)
	if err != nil {
		return err
	}

	tasksCol, err := txApp.FindCollectionByNameOrId("tasks")
	if err != nil {
		return fmt.Errorf("find tasks collection: %w", err)
	}

	all, err := txApp.FindAllRecords("tasks")
	if err != nil {
		return fmt.Errorf("load existing tasks: %w", err)
	}

	bundleURNs := make(map[string]bool, len(entries))
	for _, entry := range entries {
		bundleURNs[entry.task.URN] = true
	}

	byURN := make(map[string]*core.Record, len(entries))
	for _, rec := range all {
		urn := strings.TrimSpace(rec.GetString("urn"))
		recPlanID := strings.TrimSpace(rec.GetString("planId"))

		if urn == "" {
			// Adoption path for projections written before the urn column existed:
			// read the retired marker, never rewrite it.
			if legacy, ok := legacyPlanProjection(rec); ok && legacy.PlanID == planID && bundleURNs[legacy.URN] {
				urn = legacy.URN
			}
		}
		if urn == "" {
			continue
		}
		if !bundleURNs[urn] {
			if recPlanID == planID {
				result.Stale = append(result.Stale, rec.Id)
			}
			continue
		}
		if recPlanID != "" && recPlanID != planID {
			continue
		}
		byURN[urn] = rec
	}

	// Pass 1: create the records that are not projected yet, so every URN has a
	// record id that dependencies can point at.
	dependencyIndex := newPlanDependencyIndex(entries)
	createdThisRun := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if _, ok := byURN[entry.task.URN]; ok {
			continue
		}
		rec := core.NewRecord(tasksCol)
		rec.Set("project", project.Id)
		rec.Set("author", authorID)
		rec.Set("type", planTaskType(entry.task.Kind))
		rec.Set("status", planTaskStatus(entry.task.Lifecycle.Status))
		rec.Set("priority", planTaskPriority(entry.task.Lifecycle.RiskTier))
		rec.Set("title", planTaskTitle(entry.task, planID))
		rec.Set("urn", entry.task.URN)
		rec.Set("planId", planID)
		rec.Set("wave", entry.waveID)
		rec.Set("ownerFiles", planJSONArray(planTaskOwnerFiles(entry.task)))
		rec.Set("ownerGlobs", planJSONArray(planTaskGlobs(entry.task)))
		rec.Set("evidenceRef", planTaskEvidenceRef(entry.task))

		if err := txApp.Save(rec); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("create task %s: %v", entry.task.URN, err))
			continue
		}
		byURN[entry.task.URN] = rec
		createdThisRun[entry.task.URN] = true
		result.Created++
	}

	// Pass 2: refresh projection fields only, and resolve dependency references to
	// the record ids the lease board understands.
	idsByURN := make(map[string]string, len(byURN))
	for urn, rec := range byURN {
		idsByURN[urn] = rec.Id
	}
	for _, entry := range entries {
		rec, ok := byURN[entry.task.URN]
		if !ok {
			continue
		}
		resolved := dependencyIndex.resolveAll(entry.task.Graph.DependsOn)
		for _, reference := range resolved.missing {
			result.Errors = append(result.Errors, fmt.Sprintf("task %s depends on %s, which is not in this plan bundle", entry.task.URN, reference))
		}
		deps := make([]string, 0, len(resolved.urns))
		for _, urn := range resolved.urns {
			if id, ok := idsByURN[urn]; ok {
				deps = append(deps, id)
			}
		}

		changed := applyPlanProjection(rec, planID, entry, deps)
		if createdThisRun[entry.task.URN] {
			if changed {
				if err := txApp.Save(rec); err != nil {
					result.Errors = append(result.Errors, fmt.Sprintf("update task %s: %v", entry.task.URN, err))
				}
			}
			continue
		}
		if !changed {
			result.Skipped++
			continue
		}
		if err := txApp.Save(rec); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("update task %s: %v", entry.task.URN, err))
			continue
		}
		result.Updated++
	}

	return nil
}

// applyPlanProjection writes projection fields only and reports whether anything
// changed. Execution fields (status, leasedBy, leaseExpiresAt, proofHash,
// commitRef) and the human-written `content` are deliberately never touched here.
func applyPlanProjection(rec *core.Record, planID string, entry planBundleEntry, deps []string) bool {
	changed := false

	if want := entry.task.URN; rec.GetString("urn") != want {
		rec.Set("urn", want)
		changed = true
	}
	if want := planID; rec.GetString("planId") != want {
		rec.Set("planId", want)
		changed = true
	}
	if want := planTaskOwnerFiles(entry.task); !planStringSliceEqual(rec, "ownerFiles", want) {
		rec.Set("ownerFiles", planJSONArray(want))
		changed = true
	}
	if want := planTaskEvidenceRef(entry.task); rec.GetString("evidenceRef") != want {
		rec.Set("evidenceRef", want)
		changed = true
	}
	if want := planTaskTitle(entry.task, planID); rec.GetString("title") != want {
		rec.Set("title", want)
		changed = true
	}
	if want := entry.waveID; rec.GetString("wave") != want {
		rec.Set("wave", want)
		changed = true
	}
	if want := planTaskPriority(entry.task.Lifecycle.RiskTier); rec.GetString("priority") != want {
		rec.Set("priority", want)
		changed = true
	}
	if want := planTaskGlobs(entry.task); !planStringSliceEqual(rec, "ownerGlobs", want) {
		rec.Set("ownerGlobs", planJSONArray(want))
		changed = true
	}
	if want := deps; !planStringSliceEqual(rec, "dependsOn", want) {
		rec.Set("dependsOn", planJSONArray(want))
		changed = true
	}
	return changed
}

// legacyPlanProjection reads the retired content marker without modifying it.
func legacyPlanProjection(rec *core.Record) (legacyPlanEnvelope, bool) {
	raw := rec.GetString("content")
	if !strings.Contains(raw, `"marker":"plan-bundle-projection"`) {
		return legacyPlanEnvelope{}, false
	}
	var legacy legacyPlanEnvelope
	if err := json.Unmarshal([]byte(raw), &legacy); err != nil {
		return legacyPlanEnvelope{}, false
	}
	if legacy.Marker != "plan-bundle-projection" || strings.TrimSpace(legacy.URN) == "" {
		return legacyPlanEnvelope{}, false
	}
	return legacy, true
}

// planDependencyIndex resolves the three shapes a bundle may use for a
// dependency: a full task URN, a "<wave>/<code>" reference, or a bare task code.
type planDependencyIndex struct {
	byURN  map[string]string
	byRef  map[string]string
	byCode map[string][]string
}

type planResolvedDeps struct {
	urns    []string
	missing []string
}

func newPlanDependencyIndex(entries []planBundleEntry) *planDependencyIndex {
	index := &planDependencyIndex{
		byURN:  make(map[string]string, len(entries)),
		byRef:  make(map[string]string, len(entries)),
		byCode: make(map[string][]string, len(entries)),
	}
	for _, entry := range entries {
		urn := entry.task.URN
		index.byURN[urn] = urn
		code := planFirstNonEmpty(entry.task.Code, entry.task.Projections.TaskosCode)
		if code == "" {
			continue
		}
		index.byRef[entry.waveID+"/"+code] = urn
		index.byCode[code] = append(index.byCode[code], urn)
	}
	return index
}

// resolveAll maps dependency references onto bundle URNs, preserving order and
// reporting the references the bundle does not contain.
func (index *planDependencyIndex) resolveAll(references []string) planResolvedDeps {
	resolved := planResolvedDeps{urns: make([]string, 0, len(references)), missing: make([]string, 0)}
	seen := make(map[string]bool, len(references))
	for _, reference := range references {
		urn, ok := index.resolve(reference)
		if !ok {
			resolved.missing = append(resolved.missing, reference)
			continue
		}
		if seen[urn] {
			continue
		}
		seen[urn] = true
		resolved.urns = append(resolved.urns, urn)
	}
	return resolved
}

func (index *planDependencyIndex) resolve(reference string) (string, bool) {
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return "", false
	}
	if urn, ok := index.byURN[reference]; ok {
		return urn, true
	}
	if urn, ok := index.byRef[reference]; ok {
		return urn, true
	}
	if candidates := index.byCode[reference]; len(candidates) == 1 {
		return candidates[0], true
	}
	// Tolerate longer URN flavours such as "<plan>:W2/S0".
	matches := make([]string, 0, 1)
	for urn := range index.byURN {
		if strings.HasSuffix(urn, ":"+reference) {
			matches = append(matches, urn)
		}
	}
	if len(matches) == 1 {
		return matches[0], true
	}
	return "", false
}

func planTaskOwnerFiles(task planBundleTask) []string {
	if task.Governance.OwnerFiles == nil {
		return []string{}
	}
	return task.Governance.OwnerFiles
}

// planTaskGlobs merges owner_files and owner_globs into the tasks.ownerGlobs
// conflict-guard list.
func planTaskGlobs(task planBundleTask) []string {
	globs := make([]string, 0, len(task.Governance.OwnerFiles)+len(task.Governance.OwnerGlobs))
	globs = append(globs, task.Governance.OwnerFiles...)
	globs = append(globs, task.Governance.OwnerGlobs...)
	return globs
}

func planTaskEvidenceRef(task planBundleTask) string {
	return strings.TrimSpace(task.Projections.EvidenceRef)
}

func planTaskTitle(task planBundleTask, planID string) string {
	title := strings.TrimSpace(task.Title)
	if title == "" {
		title = planFirstNonEmpty(task.Code, task.URN, planID)
	}
	return planTruncate(title, 300)
}

func planTaskType(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "bug":
		return "bug"
	case "feature":
		return "feature"
	case "ticket":
		return "ticket"
	default:
		return "task"
	}
}

// planTaskStatus maps a bundle lifecycle status onto the tasks.status select
// values. Only used on create; re-imports never overwrite the live status.
func planTaskStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "todo":
		return "todo"
	case "in_progress", "in-progress", "active":
		return "in_progress"
	case "review":
		return "review"
	case "done", "complete", "completed":
		return "done"
	case "canceled", "cancelled":
		return "canceled"
	default:
		return "backlog"
	}
}

func planTaskPriority(riskTier string) string {
	switch strings.ToUpper(strings.TrimSpace(riskTier)) {
	case "R1":
		return "low"
	case "R3":
		return "high"
	case "R4":
		return "urgent"
	default:
		return "medium"
	}
}

func planStringSliceEqual(rec *core.Record, field string, want []string) bool {
	var current []string
	if err := rec.UnmarshalJSONField(field, &current); err != nil {
		return false
	}
	if len(current) != len(want) {
		return false
	}
	for i := range current {
		if current[i] != want[i] {
			return false
		}
	}
	return true
}

func planJSONArray(values []string) string {
	if values == nil {
		values = []string{}
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

func planFirstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func planTruncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max]
}

// ensurePlanProject resolves the project that hosts the plan projection, creating
// it when the plan has never been synced. tasks.project is a required relation, so
// every projected task needs this container.
func ensurePlanProject(app core.App, planID string, manifest *planBundleManifest) (*core.Record, error) {
	candidates := planProjectCandidates(planID, manifest)
	for _, candidate := range candidates {
		if rec, err := app.FindRecordById("projects", candidate); err == nil {
			return rec, nil
		}
		if rec, err := app.FindFirstRecordByData("projects", "name", candidate); err == nil {
			return rec, nil
		}
	}

	collection, err := app.FindCollectionByNameOrId("projects")
	if err != nil {
		return nil, fmt.Errorf("find projects collection: %w", err)
	}
	rec := core.NewRecord(collection)
	rec.Set("name", planProjectName(candidates[0]))
	rec.Set("title", planTruncate(planFirstNonEmpty(manifest.Title, planID), 100))
	rec.Set("accentColor", planProjectAccentColor)
	if err := app.Save(rec); err != nil {
		return nil, fmt.Errorf("create project for plan %s: %w", planID, err)
	}
	return rec, nil
}

func planProjectCandidates(planID string, manifest *planBundleManifest) []string {
	raw := []string{planID, manifest.Projections.TaskosProject, manifest.Projections.OrmProjectCode, manifest.Repo.Name}
	candidates := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, value := range raw {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		candidates = append(candidates, trimmed)
	}
	if len(candidates) == 0 {
		candidates = append(candidates, planProjectName(planID))
	}
	return candidates
}

// planProjectName normalizes a plan id into the projects.name pattern.
func planProjectName(value string) string {
	name := strings.ToLower(strings.TrimSpace(value))
	name = planProjectInvalid.ReplaceAllString(name, "-")
	name = planProjectRepeatedDs.ReplaceAllString(name, "-")
	name = strings.Trim(name, "-")
	name = planTruncate(name, 100)
	if name == "" || !planProjectPattern.MatchString(name) {
		return "plan-bundle"
	}
	return name
}

// resolvePlanAuthor picks the user the projection attributes tasks to. The sync
// route is admin-only, but the import contract takes no actor, so the first
// maintainer (else the first user) acts as the system author.
func resolvePlanAuthor(app core.App) (string, error) {
	if maintainers, err := app.FindAllRecords("maintainers"); err == nil {
		for _, maintainer := range maintainers {
			if userID := strings.TrimSpace(maintainer.GetString("user")); userID != "" {
				return userID, nil
			}
		}
	}
	if users, err := app.FindAllRecords("users"); err == nil && len(users) > 0 {
		return users[0].Id, nil
	}
	return "", errors.New("plan sync requires at least one user to attribute imported tasks")
}

// loadPlanBundle reads the manifest and every wave file it references. Bundle
// files are read-only; nothing here opens them for writing.
func loadPlanBundle(root string, planID string) (*planBundleManifest, []planBundleWave, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve plan root: %w", err)
	}
	planDir := filepath.Join(absRoot, ".plan", planID)
	manifestPath := filepath.Join(planDir, "manifest.json")

	rawManifest, err := readLocalPlanFile(absRoot, manifestPath)
	if err != nil {
		return nil, nil, fmt.Errorf("read plan manifest %s: %w", manifestPath, err)
	}
	var manifest planBundleManifest
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		return nil, nil, fmt.Errorf("parse plan manifest %s: %w", manifestPath, err)
	}
	if manifest.PlanID != "" && manifest.PlanID != planID {
		return nil, nil, fmt.Errorf("plan manifest %s declares plan_id %q", manifestPath, manifest.PlanID)
	}

	if len(manifest.Waves) > 100 { return nil, nil, fmt.Errorf("plan exceeds 100 waves") }
	totalBytes := len(rawManifest)
	waves := make([]planBundleWave, 0, len(manifest.Waves))
	for _, wave := range manifest.Waves {
		if strings.TrimSpace(wave.ID) == "" {
			return nil, nil, fmt.Errorf("plan manifest %s has a wave without id", manifestPath)
		}
		wavePath := planWavePath(absRoot, planDir, wave.ID, wave.WaveFile)
		rawWave, err := readLocalPlanFile(planDir, wavePath)
		if err != nil {
			return nil, nil, fmt.Errorf("read plan wave %s: %w", wavePath, err)
		}
		totalBytes += len(rawWave)
		if totalBytes > 16<<20 { return nil, nil, fmt.Errorf("plan exceeds 16 MiB") }
		var parsed planBundleWave
		if err := json.Unmarshal(rawWave, &parsed); err != nil {
			return nil, nil, fmt.Errorf("parse plan wave %s: %w", wavePath, err)
		}
		if strings.TrimSpace(parsed.WaveID) == "" {
			parsed.WaveID = wave.ID
		}
		waves = append(waves, parsed)
	}
	if len(waves) == 0 {
		return nil, nil, fmt.Errorf("plan %s has no waves in %s", planID, manifestPath)
	}
	return &manifest, waves, nil
}

// planWavePath prefers the manifest wave_file when it stays inside the bundle
// root, and otherwise falls back to the conventional waves/<id>.json location.
func planWavePath(absRoot, planDir, waveID, waveFile string) string {
	fallback := filepath.Join(planDir, "waves", waveID+".json")
	cleaned := strings.TrimSpace(waveFile)
	if cleaned == "" {
		return fallback
	}
	candidate := filepath.Clean(filepath.Join(absRoot, filepath.FromSlash(cleaned)))
	if !strings.HasPrefix(candidate, absRoot+string(os.PathSeparator)) {
		return fallback
	}
	if info, err := os.Stat(candidate); err != nil || info.IsDir() {
		return fallback
	}
	return candidate
}

// PlanRoot returns the directory that contains the `.plan` bundle tree.
// DOODLEBOOK_PLAN_ROOT overrides it; the process working directory is the default.
func PlanRoot() string {
	if configured := strings.TrimSpace(os.Getenv(planRootEnvVar)); configured != "" {
		if abs, err := filepath.Abs(configured); err == nil {
			return abs
		}
		return configured
	}
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	return wd
}

// PlanSync registers POST /api/agents/plan/sync, the one-way `.plan` -> tasks
// projection trigger.
//
// The method is explicit on purpose: a wildcard route here would shadow the
// static GET /{path...} fallback registered in doodlebook.go.
func PlanSync(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.POST("/api/agents/plan/sync", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, ""), "admin") {
				return e.ForbiddenError("Admin role required to sync a plan bundle.", nil)
			}

			var body struct {
				PlanID   string              `json:"planId"`
				Manifest *planBundleManifest `json:"manifest"`
				Tasks    []planBundleTask    `json:"tasks"`
				Title    string              `json:"title"`
				Project  string              `json:"project"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("planId is required", err)
			}
			if strings.TrimSpace(body.PlanID) == "" {
				return e.BadRequestError("planId is required", nil)
			}

			var (
				result ImportResult
				err    error
			)
			if body.Manifest != nil || body.Tasks != nil {
				manifest := body.Manifest
				if manifest == nil {
					manifest = &planBundleManifest{}
				}
				if strings.TrimSpace(body.Title) != "" && strings.TrimSpace(manifest.Title) == "" {
					manifest.Title = strings.TrimSpace(body.Title)
				}
				if strings.TrimSpace(body.Project) != "" && strings.TrimSpace(manifest.Projections.TaskosProject) == "" {
					manifest.Projections.TaskosProject = strings.TrimSpace(body.Project)
				}
				result, err = ImportPlanInline(e.App, body.PlanID, manifest, body.Tasks)
			} else {
				result, err = ImportPlanBundle(e.App, PlanRoot(), body.PlanID)
			}
			if err != nil {
				status := http.StatusBadRequest
				if errors.Is(err, fs.ErrNotExist) {
					status = http.StatusNotFound
				}
				return e.JSON(status, map[string]any{"error": err.Error(), "result": result})
			}
			return e.JSON(http.StatusOK, map[string]any{"result": result})
		})

		return se.Next()
	})
}
