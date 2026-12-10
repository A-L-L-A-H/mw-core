package hooks

import (
 "crypto/sha256"
 "encoding/hex"
 "fmt"
 "net"
 "net/http"
 "os"
 "path/filepath"
 "strings"

 "ganigeorgiev.com/pocketbase/pocketbase/core"
)

const maxLocalPlanFile = 2 << 20

// readLocalPlanFile rejects traversal and symlink components before bounded reads.
// Explicit invalid wave paths fail; they are never silently replaced by a fallback.
func readLocalPlanFile(root, path string) ([]byte, error) {
 base, err := filepath.Abs(root)
 if err != nil { return nil, err }
 absolute, err := filepath.Abs(path)
 if err != nil { return nil, err }
 rel, err := filepath.Rel(base, absolute)
 if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
  return nil, fmt.Errorf("plan path outside configured root")
 }
 // Check root too: an allowlisted path must not redirect through a symlink.
 part := filepath.VolumeName(base) + string(os.PathSeparator)
 for _, name := range strings.Split(strings.TrimPrefix(base, part), string(os.PathSeparator)) {
  part = filepath.Join(part, name)
  info, err := os.Lstat(part)
  if err != nil { return nil, err }
  if info.Mode()&os.ModeSymlink != 0 { return nil, fmt.Errorf("symlinks are not allowed in plan paths") }
 }
 part = base
 for _, name := range strings.Split(rel, string(os.PathSeparator)) {
  part = filepath.Join(part, name)
  info, err := os.Lstat(part)
  if err != nil { return nil, err }
  if info.Mode()&os.ModeSymlink != 0 { return nil, fmt.Errorf("symlinks are not allowed in plan paths") }
 }
 info, err := os.Stat(absolute)
 if err != nil { return nil, err }
 if !info.Mode().IsRegular() || info.Size() > maxLocalPlanFile { return nil, fmt.Errorf("plan file must be a regular file <= 2 MiB") }
 return os.ReadFile(absolute)
}

type LocalPlanTask struct {
 ID string `json:"id"`
 URN string `json:"urn"`
 PlanID string `json:"planId"`
 Title string `json:"title"`
 Type string `json:"type"`
 SourceKind string `json:"sourceKind"`
 Status string `json:"status"`
 Priority string `json:"priority"`
 Wave string `json:"wave"`
 OwnerGlobs []string `json:"ownerGlobs"`
 EvidenceRef string `json:"evidenceRef"`
 DependsOn []string `json:"dependsOn"`
}

type LocalPlanView struct {
 SchemaVersion string `json:"schema_version"`
 Source struct {
  Kind string `json:"kind"`
  Format string `json:"format"`
  Ref string `json:"ref"`
  Revision string `json:"revision"`
  ReadOnly bool `json:"readOnly"`
 } `json:"source"`
 Project struct {
  ID string `json:"id"`
  Title string `json:"title"`
  PlanID string `json:"planId"`
 } `json:"project"`
 Tasks []LocalPlanTask `json:"tasks"`
}

// ReadLocalPlan is a read-only view; it never touches PocketBase or execution state.
func ReadLocalPlan(root, id string) (LocalPlanView, error) {
 var view LocalPlanView
 if !planIDPattern.MatchString(id) || len(id) > 64 { return view, fmt.Errorf("invalid plan id") }
 manifest, waves, err := loadPlanBundle(root, id)
 if err != nil { return view, err }
 view.SchemaVersion = "1.0.0"
 view.Source.Kind, view.Source.Format, view.Source.Ref = "local-plan", "workspace-bundle", ".plan/"+id
 view.Source.ReadOnly = true
 view.Project.ID, view.Project.Title, view.Project.PlanID = "local:"+id, manifest.Title, id
 view.Tasks = []LocalPlanTask{}
 digest := sha256.New()
 raw, err := readLocalPlanFile(root, filepath.Join(root, ".plan", id, "manifest.json"))
 if err != nil { return view, err }
 digest.Write(raw)
 for _, wave := range manifest.Waves {
  raw, err = readLocalPlanFile(root, planWavePath(root, filepath.Join(root, ".plan", id), wave.ID, wave.WaveFile))
  if err != nil { return view, err }
  digest.Write(raw)
 }
 view.Source.Revision = hex.EncodeToString(digest.Sum(nil))
 for _, wave := range waves {
  for _, task := range wave.Tasks {
   status := planTaskStatus(task.Lifecycle.Status)
   if task.Lifecycle.Status == "blocked" { status = "blocked" }
   view.Tasks = append(view.Tasks, LocalPlanTask{ID: task.URN, URN: task.URN, PlanID: id, Title: planTaskTitle(task,id),
    Type: planTaskType(task.Kind), SourceKind: task.Kind, Status: status,
    Priority: planTaskPriority(task.Lifecycle.RiskTier), Wave: wave.WaveID,
    OwnerGlobs: planTaskGlobs(task), EvidenceRef: planTaskEvidenceRef(task), DependsOn: task.Graph.DependsOn})
   if len(view.Tasks) > 5000 { return LocalPlanView{}, fmt.Errorf("local plan exceeds 5000 tasks") }
  }
 }
 return view, nil
}

func localPlanAccessEnabled(remoteAddr string) bool {
 if os.Getenv("DOODLEBOOK_LOCAL_PLANS") != "1" || strings.TrimSpace(os.Getenv(planRootEnvVar)) == "" { return false }
 host, _, err := net.SplitHostPort(remoteAddr)
 if err != nil { return false }
 ip := net.ParseIP(host)
 return ip != nil && ip.IsLoopback()
}

// LocalPlans is an explicitly enabled, loopback-only dev endpoint. No directory
// or file path comes from the request. An admin can read the configured allowlist.
func LocalPlans(app core.App) {
 app.OnServe().BindFunc(func(se *core.ServeEvent) error {
  se.Router.GET("/api/local/plans", func(e *core.RequestEvent) error {
   e.Response.Header().Set("Cache-Control", "no-store")
   if !localPlanAccessEnabled(e.Request.RemoteAddr) { return e.NotFoundError("Local plans are disabled.", nil) }
   if !HasMinRole(ResolveRequestRole(e, ""), "admin") { return e.ForbiddenError("Admin role required.", nil) }
   root := PlanRoot()
   entries, err := os.ReadDir(filepath.Join(root, ".plan"))
   if os.IsNotExist(err) { return e.JSON(http.StatusOK, map[string]any{"plans": []LocalPlanView{}, "errors": []string{}}) }
   if err != nil { return e.InternalServerError("Unable to read local plan index.", nil) }
   views, failures := []LocalPlanView{}, []string{}
   count := 0
   for _, entry := range entries {
    if !entry.IsDir() || !planIDPattern.MatchString(entry.Name()) { continue }
    if _, err := os.Stat(filepath.Join(root,".plan",entry.Name(),"manifest.json")); os.IsNotExist(err) { continue }
    count++
    if count > 64 { failures = append(failures, "Local plan limit reached (64); narrow the configured root."); break }
    view, err := ReadLocalPlan(root, entry.Name())
    if err != nil { failures = append(failures, entry.Name()+": invalid or unreadable bundle"); continue }
    views = append(views, view)
   }
   return e.JSON(http.StatusOK, map[string]any{"plans": views, "errors": failures})
  })
  return se.Next()
 })
}

