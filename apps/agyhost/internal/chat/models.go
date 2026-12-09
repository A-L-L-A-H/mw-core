package chat

// ModelInfo describes a model exposed by a local provider.
type ModelInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	OwnedBy string `json:"owned_by,omitempty"`
	Group   bool   `json:"group,omitempty"`
	FS      bool   `json:"fs,omitempty"`
}

// ModelsResponse is the model catalogue plus the currently selected model.
type ModelsResponse struct {
	Provider string      `json:"provider"`
	Models   []ModelInfo `json:"models"`
	Selected string      `json:"selected"`
	Warnings []string    `json:"warnings"`
}
