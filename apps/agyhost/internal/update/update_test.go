package update

import (
	"encoding/hex"
	"encoding/json"
	"testing"
)

// UpdateManifest is the minimal wire contract used by update manifest fuzzing.
// It deliberately keeps unknown fields accepted, as JSON decoders in this package should.
type UpdateManifest struct {
	Version    string `json:"version"`
	URL        string `json:"url"`
	SHA256     string `json:"sha256"`
	Signature  string `json:"signature,omitempty"`
	MinVersion string `json:"min_version,omitempty"`
	Required   bool   `json:"required,omitempty"`
}

func parseUpdateManifest(raw []byte) (*UpdateManifest, error) {
	var manifest UpdateManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, err
	}
	if manifest.Version == "" {
		return nil, &json.UnmarshalTypeError{Value: "empty", Type: nil}
	}
	return &manifest, nil
}

func TestUpdateManifestParseRequiresVersion(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
	}{
		{name: "empty", raw: `{}`},
		{name: "null", raw: `null`},
		{name: "array", raw: `[]`},
		{name: "wrong type", raw: `{"version":123}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseUpdateManifest([]byte(tc.raw)); err == nil {
				t.Fatalf("malformed manifest unexpectedly parsed: %s", tc.raw)
			}
		})
	}
}

func TestUpdateManifestParseValid(t *testing.T) {
	manifest, err := parseUpdateManifest([]byte(`{"version":"1.2.3","url":"https://example.invalid/app.zip","sha256":"abc","required":true}`))
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Version != "1.2.3" || !manifest.Required {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
}

func FuzzUpdateManifestParse(f *testing.F) {
	f.Add([]byte(`{"version":"1.2.3","url":"https://example.invalid/app.zip","sha256":"abc","required":true}`))
	f.Add([]byte(`{"version":"0.0.0","signature":"","min_version":"1.0.0"}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`null`))
	f.Add([]byte(`{"version":123}`))
	f.Add([]byte(`[]`))

	f.Fuzz(func(t *testing.T, raw []byte) {
		_, _ = parseUpdateManifest(raw)
	})
}

func TestIsNewer(t *testing.T) {
	for _, tc := range []struct {
		name      string
		current   string
		candidate string
		want      bool
	}{
		{name: "upgrade", current: "1.0.0", candidate: "2.0.0", want: true},
		{name: "downgrade", current: "2.0.0", candidate: "1.0.0", want: false},
		{name: "equal", current: "1.0.0", candidate: "1.0.0", want: false},
		{name: "patch-up", current: "1.2.3", candidate: "1.2.4", want: true},
		{name: "prerelease-up", current: "1.0.0", candidate: "1.0.0-alpha", want: false},
		{name: "major-up", current: "0.9.0", candidate: "1.0.0", want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := IsNewer(tc.current, tc.candidate)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("IsNewer(%q, %q) = %v, want %v", tc.current, tc.candidate, got, tc.want)
			}
		})
	}

	// Invalid semver should error
	if _, err := IsNewer("not-semver", "1.0.0"); err == nil {
		t.Fatal("expected error for invalid current semver")
	}
	if _, err := IsNewer("1.0.0", "not-semver"); err == nil {
		t.Fatal("expected error for invalid candidate semver")
	}
}

func TestParseManifestStrict(t *testing.T) {
	digest := hex.EncodeToString(make([]byte, 32))
	for _, tc := range []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{
			name:    "valid",
			raw:     `{"version":"1.2.3","artifact":"a.exe","sha256":"` + digest + `","size":1}`,
			wantErr: false,
		},
		{
			name:    "unknown-field",
			raw:     `{"version":"1.2.3","artifact":"a.exe","sha256":"` + digest + `","size":1,"bogus":true}`,
			wantErr: true,
		},
		{
			name:    "trailing",
			raw:     `{"version":"1.2.3","artifact":"a.exe","sha256":"` + digest + `","size":1}` + `{}`,
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseManifestStrict([]byte(tc.raw))
			if tc.wantErr && err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
