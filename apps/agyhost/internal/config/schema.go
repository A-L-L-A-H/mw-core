package config

const (
	// SchemaVersion is the current, deterministic on-disk config schema version.
	SchemaVersion = 2

	EgressDeny  = "deny"
	EgressAllow = "allow"
)

type Config struct {
	Version   int             `json:"version"`
	Host      HostConfig      `json:"host"`
	Discovery DiscoveryConfig `json:"discovery"`
	Chat      ChatConfig      `json:"chat"`
	Reporting ReportingConfig `json:"reporting"`
	Safety    SafetyConfig    `json:"safety"`
}

type HostConfig struct {
	DataDir string `json:"data_dir"`
	LogDir  string `json:"log_dir"`
	UI      string `json:"ui"`
}

type DiscoveryConfig struct {
	Enabled           bool   `json:"enabled"`
	Interval          string `json:"interval"`
	AllowLoopbackOnly bool   `json:"allow_loopback_only"`
}

type ChatConfig struct {
	DefaultProvider string `json:"default_provider"`
	LoopbackOnly    bool   `json:"loopback_only"`
}

type ReportingConfig struct {
	Enabled   bool   `json:"enabled"`
	LocalTime string `json:"local_time"`
	Schedule  string `json:"schedule"`
}

type SafetyConfig struct {
	DefaultTier    int    `json:"default_tier"`
	SafetyTier     int    `json:"safety_tier"`
	KillSwitch     bool   `json:"kill_switch"`
	AllowMutations bool   `json:"allow_mutations"`
	Egress         string `json:"egress"`
	Telemetry      bool   `json:"telemetry"`
}

// normalize applies the fail-closed policy and keeps the tier/report aliases
// synchronized. It is intentionally small and total: malformed or unknown
// values become the safe default rather than being trusted.
// T11 Hardening: enforces Tier0 defaults, mutations disabled, kill switch off,
// telemetry disabled, egress deny, loopback-only discovery/chat, and unknown/
// corrupt config values fail closed.
func normalize(cfg *Config) {
	cfg.Version = SchemaVersion

	// T11: Force Tier0 default - any loaded tier value is overridden to 0
	cfg.Safety.DefaultTier = 0
	cfg.Safety.SafetyTier = 0

	// T11: Egress deny always (fail-closed)
	cfg.Safety.Egress = EgressDeny

	// T11: Mutations disabled always (fail-closed)
	cfg.Safety.AllowMutations = false

	// T11: Kill switch off always (fail-closed)
	cfg.Safety.KillSwitch = false

	// T11: Telemetry disabled always (fail-closed)
	cfg.Safety.Telemetry = false

	// T11: Loopback-only discovery and chat (fail-closed)
	cfg.Discovery.AllowLoopbackOnly = true
	cfg.Chat.LoopbackOnly = true

	if cfg.Reporting.Schedule == "" {
		cfg.Reporting.Schedule = cfg.Reporting.LocalTime
	}
	if cfg.Reporting.LocalTime == "" {
		cfg.Reporting.LocalTime = cfg.Reporting.Schedule
	}
	if cfg.Reporting.Schedule == "" {
		cfg.Reporting.Schedule = "08:00"
		cfg.Reporting.LocalTime = "08:00"
	} else if cfg.Reporting.Schedule != cfg.Reporting.LocalTime {
		// Prefer the explicit Schedule key when both aliases differ.
		cfg.Reporting.LocalTime = cfg.Reporting.Schedule
	}
}

func Default() Config {
	cfg := Config{
		Version: SchemaVersion,
		Host: HostConfig{
			UI: "tray+webhost",
		},
		Discovery: DiscoveryConfig{
			Enabled:           true,
			Interval:          "5m",
			AllowLoopbackOnly: true,
		},
		Chat: ChatConfig{
			DefaultProvider: "doodlebook",
			LoopbackOnly:    true,
		},
		Reporting: ReportingConfig{
			Enabled:   true,
			LocalTime: "08:00",
			Schedule:  "08:00",
		},
		Safety: SafetyConfig{
			DefaultTier:    0,
			SafetyTier:     0,
			KillSwitch:     false,
			AllowMutations: false,
			Egress:         EgressDeny,
			Telemetry:      false,
		},
	}
	normalize(&cfg)
	return cfg
}
