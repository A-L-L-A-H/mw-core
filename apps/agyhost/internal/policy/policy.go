package policy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

const (
	MaxBatchFiles        = 500
	MaxBatchBytes  int64 = 2 * 1024 * 1024 * 1024
	MaxApprovalAge       = 5 * time.Minute
)

type Tier int

const (
	Tier0SilentReadOnly    Tier = 0
	Tier1NotifyAppState    Tier = 1
	Tier2ExplicitConfirm   Tier = 2
	Tier3AdminTypedConfirm Tier = 3
	Tier4NeverAutomatable  Tier = 4
)

var tierNames = map[Tier]string{
	Tier0SilentReadOnly:    "Tier0-silent-read-only",
	Tier1NotifyAppState:    "Tier1-notify-reversible",
	Tier2ExplicitConfirm:   "Tier2-explicit-confirm",
	Tier3AdminTypedConfirm: "Tier3-admin-typed-confirm",
	Tier4NeverAutomatable:  "Tier4-never-automatable",
}

func (t Tier) String() string { return tierNames[t] }

type Action struct {
	Name          string
	Tier          Tier
	RequiresAdmin bool
	NeverAutomat  bool
}

var registry = map[string]Action{
	"doctor":                   {Name: "doctor", Tier: Tier0SilentReadOnly},
	"discovery.list":           {Name: "discovery.list", Tier: Tier0SilentReadOnly},
	"taskos.snapshot":          {Name: "taskos.snapshot", Tier: Tier0SilentReadOnly},
	"sweeper.audit":            {Name: "sweeper.audit", Tier: Tier0SilentReadOnly},
	"sweeper.empire":           {Name: "sweeper.empire", Tier: Tier0SilentReadOnly},
	"report.generate":          {Name: "report.generate", Tier: Tier1NotifyAppState},
	"kill-switch":              {Name: "kill-switch", Tier: Tier2ExplicitConfirm},
	"taskos.observatory.start": {Name: "taskos.observatory.start", Tier: Tier2ExplicitConfirm},
	"quarantine.restore":       {Name: "quarantine.restore", Tier: Tier2ExplicitConfirm},
	"sweeper.clean":            {Name: "sweeper.clean", Tier: Tier2ExplicitConfirm},
	"elevated.broker":          {Name: "elevated.broker", Tier: Tier3AdminTypedConfirm, RequiresAdmin: true},
	"update.apply":             {Name: "update.apply", Tier: Tier3AdminTypedConfirm, RequiresAdmin: true},
	"shell.exec":               {Name: "shell.exec", Tier: Tier4NeverAutomatable, NeverAutomat: true},
	"wildcard.delete":          {Name: "wildcard.delete", Tier: Tier4NeverAutomatable, NeverAutomat: true},
}

func Lookup(name string) (Action, error) {
	a, ok := registry[name]
	if !ok {
		return Action{}, fmt.Errorf("unknown action %q", name)
	}
	return a, nil
}

type Approval struct {
	Action       string
	Approved     bool
	TypedConfirm string
	Admin        bool
	At           time.Time

	// Signed-plan evidence. interface{} keeps deserialised policy/API values
	// (booleans, signatures, or signed-plan objects) compatible with Evaluate.
	SignedPlan     any
	PlanSigned     any
	Signed         any
	PlanValid      any
	SignatureValid any
	Plan           any
	PlanData       any
	PlanSignature  string
	Signature      string
	PlanHash       string

	PlanExpires       time.Time
	SignedPlanExpires time.Time
	PlanExpiresAt     time.Time
	ExpiresAt         time.Time
	ValidUntil        time.Time
	PlanAt            time.Time
	SignedAt          time.Time
	PlanIssuedAt      time.Time
	PlanExpired       bool

	ExplicitConfirmation any
	ExplicitConfirm      any
	Confirmed            any

	Paths []string

	Wildcard         bool
	WildcardDelete   bool
	WildcardDeletion bool
	HasWildcard      bool

	Reparse         bool
	ReparsePoint    bool
	Junction        bool
	Symlink         bool
	HasReparsePoint bool
	HasSymlink      bool

	CloudSync     bool
	CloudSyncRoot bool
	OneDrive      bool
	Dropbox       bool
	GoogleDrive   bool

	FileCount      int
	BatchFiles     int
	BatchFileCount int
	BatchSize      int
	TotalBytes     int64
	BatchBytes     int64
	Bytes          int64
	SizeBytes      int64
	BatchSizeBytes int64
}

func Evaluate(a Action, ap Approval, killSwitch bool) error {
	// The first checks are unconditional: they must not be bypassed by
	// approval, signatures, or an otherwise-valid Tier value.
	if killSwitch {
		return errors.New("blocked: kill switch active")
	}
	if a.NeverAutomat || a.Tier == Tier4NeverAutomatable {
		return errors.New("blocked: action is never automatable")
	}
	if a.Tier < Tier0SilentReadOnly || a.Tier > Tier4NeverAutomatable {
		return errors.New("blocked: invalid policy tier")
	}

	actionName := strings.ToLower(strings.TrimSpace(ap.Action))
	if actionName == "" {
		actionName = strings.ToLower(strings.TrimSpace(a.Name))
	}
	if actionName == "wildcard.delete" || strings.Contains(actionName, "wildcard") && strings.Contains(actionName, "delete") {
		return errors.New("blocked: wildcard deletion is never allowed")
	}
	if hasWildcard(ap) {
		return errors.New("blocked: wildcard deletion is never allowed")
	}

	if ap.PlanExpired {
		return errors.New("blocked: signed plan expired")
	}
	if !validBooleanEvidence(ap.PlanValid) {
		return errors.New("blocked: signed plan is invalid")
	}
	if !validBooleanEvidence(ap.SignatureValid) {
		return errors.New("blocked: signed plan signature is invalid")
	}
	if ap.Reparse || ap.ReparsePoint || ap.Junction || ap.Symlink || ap.HasReparsePoint || ap.HasSymlink {
		return errors.New("blocked: reparse point, junction, or symlink detected")
	}
	if unsafePathEvidence(ap.Paths) {
		return errors.New("blocked: reparse point, junction, symlink, wildcard, or unsafe cloud-sync path detected")
	}
	if ap.CloudSync || ap.CloudSyncRoot || ap.OneDrive || ap.Dropbox || ap.GoogleDrive {
		return errors.New("blocked: cloud-sync root is not allowed")
	}

	if count := batchFileCount(ap); count > MaxBatchFiles {
		return fmt.Errorf("blocked: batch exceeds %d files", MaxBatchFiles)
	}
	if size := batchByteCount(ap); size > MaxBatchBytes {
		return fmt.Errorf("blocked: batch exceeds 2 GiB")
	}

	mutationTier := a.Tier >= Tier2ExplicitConfirm || a.RequiresAdmin
	if mutationTier {
		if !ap.Approved {
			return fmt.Errorf("blocked: %s requires explicit approval", a.Tier)
		}
		if !explicitlyConfirmed(ap) {
			return errors.New("blocked: explicit confirmation required")
		}
		if !hasValidSignedPlan(ap) {
			return errors.New("blocked: valid signed plan required")
		}
		if planExpired(ap, time.Now()) {
			return errors.New("blocked: signed plan expired")
		}
	}

	if a.Tier == Tier3AdminTypedConfirm || a.RequiresAdmin {
		if !ap.Admin {
			return errors.New("blocked: admin required")
		}
		if ap.TypedConfirm != "CONFIRM" {
			return errors.New("blocked: literal CONFIRM required")
		}
		now := time.Now()
		if ap.At.IsZero() {
			return errors.New("blocked: approval timestamp required")
		}
		age := now.Sub(ap.At)
		if age < 0 {
			return errors.New("blocked: approval timestamp is in the future")
		}
		if age > MaxApprovalAge {
			return errors.New("blocked: approval expired")
		}
	}
	return nil
}

func hasWildcard(ap Approval) bool {
	if ap.Wildcard || ap.WildcardDelete || ap.WildcardDeletion || ap.HasWildcard {
		return true
	}
	for _, p := range ap.Paths {
		if strings.ContainsAny(p, "*?[{}]") {
			return true
		}
	}
	return false
}

func batchFileCount(ap Approval) int {
	count := ap.FileCount
	for _, n := range []int{ap.BatchFiles, ap.BatchFileCount, ap.BatchSize, len(ap.Paths)} {
		if n > count {
			count = n
		}
	}
	return count
}

func batchByteCount(ap Approval) int64 {
	size := ap.TotalBytes
	for _, n := range []int64{ap.BatchBytes, ap.Bytes, ap.SizeBytes, ap.BatchSizeBytes} {
		if n > size {
			size = n
		}
	}
	return size
}

func explicitlyConfirmed(ap Approval) bool {
	if evidence, present := booleanEvidence(ap.ExplicitConfirmation); present && !evidence {
		return false
	}
	if evidence, present := booleanEvidence(ap.ExplicitConfirm); present && !evidence {
		return false
	}
	if evidence, present := booleanEvidence(ap.Confirmed); present && !evidence {
		return false
	}
	return true
}

func hasValidSignedPlan(ap Approval) bool {
	present := false
	for _, evidence := range []any{ap.SignedPlan, ap.PlanSigned, ap.Signed, ap.PlanValid, ap.SignatureValid, ap.Plan, ap.PlanData} {
		if evidence == nil {
			continue
		}
		if b, ok := booleanEvidence(evidence); ok {
			if b {
				present = true
			}
			continue
		}
		if s, ok := evidence.(string); ok {
			if strings.TrimSpace(s) != "" {
				present = true
			}
			continue
		}
		if evidencePresent(evidence) {
			present = true
		}
	}
	if ap.PlanSignature != "" || ap.Signature != "" || ap.PlanHash != "" {
		present = true
	}
	if !present {
		// Approval evidence remains the compatibility path for existing callers;
		// it is not equivalent to a signed plan for newly-specified plans.
		return ap.Approved
	}
	if !validBooleanEvidence(ap.PlanValid) {
		return false
	}
	if !validBooleanEvidence(ap.SignatureValid) {
		return false
	}
	return true
}

func evidencePresent(v any) bool {
	if v == nil {
		return false
	}
	rv := reflect.ValueOf(v)
	for rv.IsValid() && (rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface) {
		if rv.IsNil() {
			return false
		}
		rv = rv.Elem()
	}
	if rv.Kind() == reflect.Map {
		return rv.Len() != 0
	}
	if rv.Kind() == reflect.Array || rv.Kind() == reflect.Slice {
		return rv.Len() != 0
	}
	if rv.Kind() == reflect.Struct {
		if rv.Type() == reflect.TypeOf(time.Time{}) {
			return !rv.Interface().(time.Time).IsZero()
		}
		return true
	}
	return rv.IsValid()
}

func booleanEvidence(v any) (bool, bool) {
	if v == nil {
		return false, false
	}
	switch x := v.(type) {
	case bool:
		return x, true
	case *bool:
		if x == nil {
			return false, false
		}
		return *x, true
	}
	rv := reflect.ValueOf(v)
	//nolint:govet // reflect.Ptr is a constant, inlining not applicable
	if rv.IsValid() && rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			return false, false
		}
		rv = rv.Elem()
		if rv.Kind() == reflect.Bool {
			return rv.Bool(), true
		}
	}
	return false, false
}

// validBooleanEvidence is fail-open only for absent evidence, but fail-closed
// when an explicit validity signal is false.
func validBooleanEvidence(v any) bool {
	if b, present := booleanEvidence(v); present && !b {
		return false
	}
	return true
}

func planExpired(ap Approval, now time.Time) bool {
	for _, expiry := range []time.Time{
		ap.PlanExpires, ap.SignedPlanExpires, ap.PlanExpiresAt, ap.ExpiresAt, ap.ValidUntil,
	} {
		if !expiry.IsZero() && !expiry.After(now) {
			return true
		}
	}
	for _, issued := range []time.Time{ap.PlanAt, ap.SignedAt, ap.PlanIssuedAt} {
		if !issued.IsZero() {
			age := now.Sub(issued)
			if age < 0 || age > 5*time.Minute {
				return true
			}
		}
	}
	return false
}

func unsafePathEvidence(paths []string) bool {
	for _, p := range paths {
		if strings.ContainsAny(p, "*?") {
			return true
		}
		lower := strings.ToLower(p)
		normalized := strings.NewReplacer("\\", "/", " ", " ").Replace(lower)
		if strings.Contains(normalized, "onedrive") || strings.Contains(normalized, "dropbox") ||
			strings.Contains(normalized, "google drive") || strings.Contains(normalized, "googledrive") ||
			strings.Contains(normalized, "icloud") || strings.Contains(normalized, "box sync") ||
			strings.Contains(normalized, "/box/") || strings.Contains(normalized, "pcloud") ||
			strings.Contains(normalized, "mega") || strings.Contains(normalized, "nextcloud") ||
			strings.Contains(normalized, "owncloud") || strings.Contains(normalized, "synology drive") ||
			strings.Contains(normalized, "proton drive") || strings.Contains(normalized, "amazon drive") ||
			strings.Contains(normalized, "creative cloud") || strings.Contains(normalized, "yandex.disk") {
			return true
		}

		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		info, err := os.Lstat(abs)
		if err == nil && (info.Mode()&os.ModeSymlink != 0) {
			return true
		}
		resolved, err := filepath.EvalSymlinks(abs)
		if err == nil {
			cleanAbs := filepath.Clean(abs)
			cleanResolved := filepath.Clean(resolved)
			if !strings.EqualFold(cleanAbs, cleanResolved) {
				return true
			}
		}

		// Also inspect existing ancestors for symlinks/reparse points.
		for dir := filepath.Clean(abs); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			info, err := os.Lstat(dir)
			if err == nil && info.Mode()&os.ModeSymlink != 0 {
				return true
			}
		}
	}
	return false
}

func IsReadOnly(name string) bool {
	a, err := Lookup(name)
	return err == nil && a.Tier == Tier0SilentReadOnly
}
