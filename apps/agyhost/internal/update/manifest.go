package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	ErrEmptyManifest        = errors.New("update manifest is empty")
	ErrInvalidSemver        = errors.New("update manifest version is not semver")
	ErrInvalidHash          = errors.New("update manifest sha256 is invalid")
	ErrRemoteURLBlocked     = errors.New("update manifest URL must be a local artifact path")
	ErrUnknownManifestField = errors.New("update manifest contains unknown fields")
)

var semverRe = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)
var sha256Re = regexp.MustCompile(`^[a-fA-F0-9]{64}$`)

// Manifest is the strict production update contract. Test fuzz seeds in
// update_test.go use the smaller UpdateManifest shape; both are supported by
// parseUpdateManifest in this package.
type Manifest struct {
	Version   string `json:"version"`
	Artifact  string `json:"artifact"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	PublicKey string `json:"public_key,omitempty"`
	Signature string `json:"signature,omitempty"`
}

func ParseStrict(raw []byte) (*Manifest, error) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil, ErrEmptyManifest
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, errors.New("update manifest has trailing JSON values")
	}
	return validateManifest(&m)
}

func validateManifest(m *Manifest) (*Manifest, error) {
	if m == nil {
		return nil, ErrEmptyManifest
	}
	if !semverRe.MatchString(m.Version) {
		return nil, ErrInvalidSemver
	}
	if !sha256Re.MatchString(m.SHA256) {
		return nil, ErrInvalidHash
	}
	if strings.TrimSpace(m.Artifact) == "" || strings.Contains(m.Artifact, "://") {
		return nil, ErrRemoteURLBlocked
	}
	if m.Size <= 0 {
		return nil, errors.New("update manifest size must be positive")
	}
	return m, nil
}

// IsNewer is monotonic: downgrades and equal versions are refused.
func IsNewer(current, candidate string) (bool, error) {
	if !semverRe.MatchString(current) || !semverRe.MatchString(candidate) {
		return false, ErrInvalidSemver
	}
	parse := func(s string) [3]int {
		core := strings.SplitN(s, "-", 2)[0]
		core = strings.SplitN(core, "+", 2)[0]
		parts := strings.Split(core, ".")
		var out [3]int
		for i := range out {
			fmt.Sscanf(parts[i], "%d", &out[i])
		}
		return out
	}
	a, b := parse(current), parse(candidate)
	for i := range a {
		if b[i] > a[i] {
			return true, nil
		}
		if b[i] < a[i] {
			return false, nil
		}
	}
	return false, nil
}
