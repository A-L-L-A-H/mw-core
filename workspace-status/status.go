package workspacestatus

type Status string

const (
	StatusClean    Status = "clean"
	StatusDirty    Status = "dirty"
	StatusMissing  Status = "missing"
	StatusMismatch Status = "mismatch"
	StatusOrphan   Status = "orphan"
)

type RepoStatus struct {
	Repo           string `json:"repo"`
	Profile        string `json:"profile"`
	Status         Status `json:"status"`
	Branch         string `json:"branch"`
	Head           string `json:"head"`
	DirtyCount     int    `json:"dirtyCount"`
	RemoteURL      string `json:"remoteUrl"`
	ExpectedRemote string `json:"expectedRemote"`
	RemoteMatch    bool   `json:"remoteMatch"`
	BranchMatch    bool   `json:"branchMatch"`
	ManifestBranch string `json:"manifestBranch"`
	Port           int    `json:"port,omitempty"`
	Path           string `json:"path,omitempty"`
}

type WorkspaceStatus struct {
	SchemaVersion string        `json:"schemaVersion"`
	GeneratedAt   string        `json:"generatedAt"`
	Workspace     string        `json:"workspace"`
	Organization  string        `json:"organization"`
	Repositories  []RepoStatus  `json:"repositories"`
	Summary       SummaryCounts `json:"summary"`
}

type SummaryCounts struct {
	Total    int `json:"total"`
	Clean    int `json:"clean"`
	Dirty    int `json:"dirty"`
	Missing  int `json:"missing"`
	Mismatch int `json:"mismatch"`
	Orphan   int `json:"orphan"`
}