package update

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var (
	ErrVerifyManifestNil      = errors.New("update manifest is nil")
	ErrVerifyKeyMissing       = errors.New("update pinned public key is required")
	ErrVerifyKeyInvalid       = errors.New("update pinned public key is invalid")
	ErrVerifyKeyMismatch      = errors.New("update manifest public key does not match pinned key")
	ErrVerifySignatureMissing = errors.New("update manifest signature is missing")
	ErrVerifySignatureInvalid = errors.New("update manifest signature is invalid")
	ErrVerifySizeMismatch     = errors.New("update artifact size does not match manifest")
	ErrVerifyDigestMismatch   = errors.New("update artifact sha256 does not match manifest")
	ErrVerifyRemoteArtifact   = errors.New("update artifact must be a local path")
	ErrVerifySymlinkBlocked   = errors.New("update artifact must not be a symlink, junction, or reparse point")
	ErrVerifyPlatform         = errors.New("update artifact targets a different OS/architecture")
	ErrVerifyStatFailed       = errors.New("update artifact cannot be stat'ed")
	ErrVerifyReadFailed       = errors.New("update artifact cannot be read")
	ErrVerifyArtifactMismatch = errors.New("manifest artifact does not match artifactPath")
	ErrVerifyNotRegular       = errors.New("update artifact is not a regular file")
)

// ExpectedOS and ExpectedArch define the required target platform.
var ExpectedOS = runtime.GOOS
var ExpectedArch = runtime.GOARCH

// StrictSemverRegexp is stronger than the legacy inherited semver pattern:
// it rejects leading-zero numeric prerelease identifiers and empty dot parts.
var StrictSemverRegexp = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-(?:0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)(?:\.(?:0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*))*)?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)

func init() {
	// ParseStrict calls package semverRe from manifest.go.  Replacing it with
	// the strict expression also tightens that existing entry point without
	// modifying manifest.go.
	semverRe = StrictSemverRegexp
}

// signableManifest is the canonical signed portion of a Manifest.
type signableManifest struct {
	Version   string `json:"version"`
	Artifact  string `json:"artifact"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	PublicKey string `json:"public_key,omitempty"`
}

// VerifyManifest verifies the manifest and local artifact.  It performs no
// download and no execution.
func VerifyManifest(manifest *Manifest, artifactPath string, pinnedPubKey ed25519.PublicKey) error {
	if manifest == nil {
		return ErrVerifyManifestNil
	}
	if err := validateVerifiedManifest(manifest); err != nil {
		return err
	}
	if manifest.Artifact != artifactPath {
		return ErrVerifyArtifactMismatch
	}
	if err := verifyLocalArtifactPath(artifactPath); err != nil {
		return err
	}
	if runtime.GOOS != ExpectedOS || runtime.GOARCH != ExpectedArch {
		return ErrVerifyPlatform
	}
	if err := verifyArtifactIdentity(manifest, artifactPath); err != nil {
		return err
	}
	return verifyManifestSignature(manifest, pinnedPubKey)
}

// VerifyUpdate is the compatibility entry point for strict raw-manifest parsing.
func VerifyUpdate(rawManifest []byte, artifactPath string, pinnedPubKey ed25519.PublicKey) error {
	manifest, err := ParseStrictRaw(rawManifest)
	if err != nil {
		return err
	}
	return VerifyManifest(manifest, artifactPath, pinnedPubKey)
}

// ParseManifestStrict is a discoverable strict-parser alias.
func ParseManifestStrict(raw []byte) (*Manifest, error) {
	return ParseStrictRaw(raw)
}

// ParseStrictRaw rejects unknown fields, trailing JSON values, malformed
// trailing values, and trailing commas by requiring Decode-to-EOF after the
// first JSON object.
func ParseStrictRaw(raw []byte) (*Manifest, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var manifest Manifest
	if err := dec.Decode(&manifest); err != nil {
		return nil, err
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, errors.New("update manifest has trailing JSON values")
		}
		return nil, errors.New("update manifest has trailing JSON values")
	}
	return validateManifest(&manifest)
}

func validateVerifiedManifest(m *Manifest) error {
	if m == nil {
		return ErrVerifyManifestNil
	}
	if !StrictSemverRegexp.MatchString(m.Version) {
		return ErrInvalidSemver
	}
	if !sha256Re.MatchString(m.SHA256) {
		return ErrInvalidHash
	}
	if strings.TrimSpace(m.Artifact) == "" {
		return ErrRemoteURLBlocked
	}
	if isRemoteArtifact(m.Artifact) {
		return ErrVerifyRemoteArtifact
	}
	if m.Size <= 0 {
		return errors.New("update manifest size must be positive")
	}
	return nil
}

func isRemoteArtifact(path string) bool {
	p := strings.TrimSpace(path)
	if p == "" {
		return true
	}
	if strings.Contains(p, "://") || strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//") {
		return true
	}
	if strings.HasPrefix(p, `\\?\`) || strings.HasPrefix(p, `\??\`) {
		return true
	}
	// Permit only a drive-letter prefix on Windows (C:\ or C:/).  Any other
	// scheme, including file:/, http: and custom: forms, is remote/nonlocal.
	if i := strings.IndexByte(p, ':'); i >= 0 {
		if i == 1 && len(p) > 2 && ((p[0] >= 'A' && p[0] <= 'Z') || (p[0] >= 'a' && p[0] <= 'z')) {
			return false
		}
		return true
	}
	return false
}

func verifyLocalArtifactPath(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("update artifact path is empty")
	}
	if isRemoteArtifact(path) {
		return ErrVerifyRemoteArtifact
	}

	abs, err := filepath.Abs(path)
	if err != nil {
		return ErrVerifyStatFailed
	}
	abs = filepath.Clean(abs)

	info, err := os.Lstat(abs)
	if err != nil {
		return ErrVerifyStatFailed
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return ErrVerifySymlinkBlocked
	}
	if !info.Mode().IsRegular() {
		return ErrVerifyNotRegular
	}

	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return ErrVerifySymlinkBlocked
	}
	resolvedAbs, err := filepath.Abs(resolved)
	if err != nil || filepath.Clean(resolvedAbs) != abs {
		return ErrVerifySymlinkBlocked
	}
	return nil
}

func verifyArtifactIdentity(m *Manifest, path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return ErrVerifyStatFailed
	}
	abs = filepath.Clean(abs)

	before, err := os.Lstat(abs)
	if err != nil {
		return ErrVerifyStatFailed
	}
	if before.Mode()&os.ModeSymlink != 0 {
		return ErrVerifySymlinkBlocked
	}
	if !before.Mode().IsRegular() {
		return ErrVerifyNotRegular
	}

	f, err := os.Open(abs)
	if err != nil {
		return ErrVerifyReadFailed
	}
	defer f.Close()

	opened, err := f.Stat()
	if err != nil {
		return ErrVerifyStatFailed
	}
	if !opened.Mode().IsRegular() {
		return ErrVerifyNotRegular
	}
	if !os.SameFile(before, opened) {
		return ErrVerifySymlinkBlocked
	}
	if opened.Size() != m.Size {
		return ErrVerifySizeMismatch
	}

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ErrVerifyReadFailed
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), m.SHA256) {
		return ErrVerifyDigestMismatch
	}

	// Re-check identity after reading.  This narrows the swap window and
	// rejects a path changed to a symlink or a different regular file.
	after, err := os.Lstat(abs)
	if err != nil {
		return ErrVerifyStatFailed
	}
	if after.Mode()&os.ModeSymlink != 0 {
		return ErrVerifySymlinkBlocked
	}
	if !after.Mode().IsRegular() {
		return ErrVerifyNotRegular
	}
	if !os.SameFile(before, after) {
		return ErrVerifySymlinkBlocked
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return ErrVerifySymlinkBlocked
	}
	resolvedAbs, err := filepath.Abs(resolved)
	if err != nil || filepath.Clean(resolvedAbs) != abs {
		return ErrVerifySymlinkBlocked
	}
	return nil
}

func verifyManifestSignature(m *Manifest, pinnedPubKey ed25519.PublicKey) error {
	if len(pinnedPubKey) != ed25519.PublicKeySize {
		return ErrVerifyKeyInvalid
	}
	if m.PublicKey == "" {
		return ErrVerifyKeyMissing
	}
	manifestKey, err := decodeVerifierPublicKey(m.PublicKey)
	if err != nil {
		return ErrVerifyKeyInvalid
	}
	if !bytes.Equal(manifestKey, pinnedPubKey) {
		return ErrVerifyKeyMismatch
	}
	if m.Signature == "" {
		return ErrVerifySignatureMissing
	}
	sig, err := decodeVerifierSignature(m.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return ErrVerifySignatureInvalid
	}
	unsigned, err := json.Marshal(signableManifest{
		Version:   m.Version,
		Artifact:  m.Artifact,
		SHA256:    m.SHA256,
		Size:      m.Size,
		PublicKey: m.PublicKey,
	})
	if err != nil {
		return ErrVerifySignatureInvalid
	}
	if !ed25519.Verify(pinnedPubKey, unsigned, sig) {
		return ErrVerifySignatureInvalid
	}
	return nil
}

func decodeVerifierPublicKey(value string) (ed25519.PublicKey, error) {
	var b []byte
	var err error
	if b, err = base64.RawURLEncoding.DecodeString(value); err != nil {
		if b, err = base64.URLEncoding.DecodeString(value); err != nil {
			if b, err = base64.StdEncoding.DecodeString(value); err != nil {
				b, err = hex.DecodeString(strings.TrimSpace(value))
			}
		}
	}
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, errors.New("invalid public key")
	}
	return ed25519.PublicKey(b), nil
}

func decodeVerifierSignature(value string) ([]byte, error) {
	var b []byte
	var err error
	if b, err = base64.RawURLEncoding.DecodeString(value); err != nil {
		if b, err = base64.URLEncoding.DecodeString(value); err != nil {
			if b, err = base64.StdEncoding.DecodeString(value); err != nil {
				b, err = hex.DecodeString(strings.TrimSpace(value))
			}
		}
	}
	if err != nil {
		return nil, errors.New("invalid signature encoding")
	}
	return b, nil
}

// Verify is a concise compatibility alias for VerifyManifest.
func Verify(manifest *Manifest, artifactPath string, pinnedPubKey ed25519.PublicKey) error {
	return VerifyManifest(manifest, artifactPath, pinnedPubKey)
}
