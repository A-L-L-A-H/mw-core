package workspacestatus

type Manifest struct {
	SchemaVersion string         `json:"schemaVersion"`
	Workspace     string         `json:"workspace"`
	Organization  string         `json:"organization"`
	CargoTargetRoot string       `json:"cargoTargetRoot,omitempty"`
	Repositories  []ManifestRepo `json:"repositories"`
}

type ManifestRepo struct {
	Name          string `json:"name"`
	GitHub        string `json:"github"`
	DefaultBranch string `json:"defaultBranch"`
	Stack         string `json:"stack"`
	Port          *int   `json:"port,omitempty"`
	Profile       string `json:"profile"`
	Pillar        string `json:"pillar,omitempty"`
	BuildCmd      string `json:"buildCmd,omitempty"`
	TestCmd       string `json:"testCmd,omitempty"`
	Path          string `json:"path,omitempty"`
	Root          string `json:"root,omitempty"`
	Notes         string `json:"notes,omitempty"`
}