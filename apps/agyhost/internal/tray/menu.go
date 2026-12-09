// Package tray implements the native AGY Host systray shell.
package tray

// ActionFunc is invoked when a menu action is triggered.
type ActionFunc func()

// MenuItem is a single entry in the tray context menu.
type MenuItem struct {
	// Action is the stable action identifier (chat, integrations, approvals,
	// report, settings, doctor, quit).
	Action string
	// Label is the human-readable menu label.
	Label string
	// ActionFunc is invoked when the item is activated. It may be nil.
	ActionFunc ActionFunc
}

// Standard action identifiers.
const (
	ActionChat         = "chat"
	ActionIntegrations = "integrations"
	ActionApprovals    = "approvals"
	ActionReport       = "report"
	ActionSettings     = "settings"
	ActionDoctor       = "doctor"
	ActionQuit         = "quit"
)

// DefaultLabels returns the default human-readable labels for each action.
func DefaultLabels() map[string]string {
	return map[string]string{
		ActionChat:         "Chat",
		ActionIntegrations: "Integrations",
		ActionApprovals:    "Approvals",
		ActionReport:       "Report",
		ActionSettings:     "Settings",
		ActionDoctor:       "Doctor",
		ActionQuit:         "Quit",
	}
}

// Menu is the platform-neutral tray context menu model.
type Menu struct {
	items []MenuItem
}

// NewMenu builds a menu with all standard actions, each wired to a no-op
// callback unless overridden via SetAction.
func NewMenu() *Menu {
	labels := DefaultLabels()
	actions := []string{
		ActionChat,
		ActionIntegrations,
		ActionApprovals,
		ActionReport,
		ActionSettings,
		ActionDoctor,
		ActionQuit,
	}
	items := make([]MenuItem, 0, len(actions))
	for _, a := range actions {
		items = append(items, MenuItem{Action: a, Label: labels[a]})
	}
	return &Menu{items: items}
}

// SetAction assigns an ActionFunc to the named action. It is a no-op for
// unknown actions.
func (m *Menu) SetAction(action string, fn ActionFunc) {
	for i := range m.items {
		if m.items[i].Action == action {
			m.items[i].ActionFunc = fn
			return
		}
	}
}

// Action returns the ActionFunc registered for the named action, or nil if
// the action is unknown or has no callback.
func (m *Menu) Action(action string) ActionFunc {
	for i := range m.items {
		if m.items[i].Action == action {
			return m.items[i].ActionFunc
		}
	}
	return nil
}

// Menu returns a copy of the menu items in registration order.
func (m *Menu) Menu() []MenuItem {
	out := make([]MenuItem, len(m.items))
	copy(out, m.items)
	return out
}

// Actions returns the ordered list of action identifiers.
func (m *Menu) Actions() []string {
	out := make([]string, len(m.items))
	for i := range m.items {
		out[i] = m.items[i].Action
	}
	return out
}
