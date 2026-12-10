package update

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestVerifyManifestRejectsNil(t *testing.T) {
	if err := VerifyManifest(nil, "x", nil); err == nil {
		t.Fatal("expected nil manifest to be rejected")
	}
}

func TestVerifyManifestRejectsMissingKey(t *testing.T) {
	m := &Manifest{Version: "1.2.3", Artifact: "a.exe", SHA256: hex.EncodeToString(make([]byte, 32)), Size: 1, Signature: "abc"}
	if err := VerifyManifest(m, "a.exe", nil); err == nil {
		t.Fatal("expected missing pinned key to be rejected")
	}
}

func TestVerifyManifestRejectsInvalidPinnedKey(t *testing.T) {
	m := &Manifest{Version: "1.2.3", Artifact: "a.exe", SHA256: hex.EncodeToString(make([]byte, 32)), Size: 1, Signature: "abc"}
	if err := VerifyManifest(m, "a.exe", ed25519.PublicKey("short")); err == nil {
		t.Fatal("expected invalid pinned key to be rejected")
	}
}

// tempArtifactDir returns a temp directory whose absolute path is already
// canonical. On Windows the runner temp dir may be addressed through an
// 8.3 short name (for example C:\Users\RUNNER~1\...) while
// filepath.EvalSymlinks returns the long name. The verifier rejects any
// artifact whose resolved path differs from the path it was given, so the
// test fixture must hand it one canonical spelling. Resolving the directory
// first keeps the production symlink and reparse-point guard untouched.
func tempArtifactDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("resolve temp dir %q: %v", dir, err)
	}
	return resolved
}

func TestVerifyManifestHappyPath(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	dir := tempArtifactDir(t)
	artifact := filepath.Join(dir, "app.exe")
	if err := os.WriteFile(artifact, []byte("hello-update"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(artifact)
	digest := sha256Str("hello-update")
	m := &Manifest{
		Version:   "1.2.3",
		Artifact:  artifact,
		SHA256:    digest,
		Size:      info.Size(),
		PublicKey: base64.RawURLEncoding.EncodeToString(pub),
	}
	msg, _ := json.Marshal(signableManifest{
		Version:   m.Version,
		Artifact:  m.Artifact,
		SHA256:    m.SHA256,
		Size:      m.Size,
		PublicKey: m.PublicKey,
	})
	sig := ed25519.Sign(priv, msg)
	m.Signature = base64.RawURLEncoding.EncodeToString(sig)
	if err := VerifyManifest(m, artifact, pub); err != nil {
		t.Fatalf("unexpected verify error: %v", err)
	}
}

func TestVerifyManifestRejectsMismatchedSize(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	m := &Manifest{Version: "1.2.3", Artifact: "a.exe", SHA256: hex.EncodeToString(make([]byte, 32)), Size: 999, PublicKey: base64.RawURLEncoding.EncodeToString(pub), Signature: "abc"}
	if err := VerifyManifest(m, "a.exe", pub); err == nil {
		t.Fatal("expected size mismatch to be rejected")
	}
}

func TestVerifyManifestRejectsMismatchedDigest(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	m := &Manifest{Version: "1.2.3", Artifact: "a.exe", SHA256: hex.EncodeToString(make([]byte, 32)), Size: 0, PublicKey: base64.RawURLEncoding.EncodeToString(pub), Signature: "abc"}
	// size 0 already caught earlier; set a valid size then bad digest
	m.Size = 5
	if err := VerifyManifest(m, "a.exe", pub); err == nil {
		t.Fatal("expected digest mismatch path to be rejected")
	}
}

func TestVerifyManifestRejectsBadSemver(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	m := &Manifest{Version: "not-semver", Artifact: "a.exe", SHA256: hex.EncodeToString(make([]byte, 32)), Size: 1, PublicKey: base64.RawURLEncoding.EncodeToString(pub), Signature: "abc"}
	if err := VerifyManifest(m, "a.exe", pub); err == nil {
		t.Fatal("expected bad semver to be rejected")
	}
}

func TestVerifyManifestRejectsBadKey(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	m := &Manifest{Version: "1.2.3", Artifact: "a.exe", SHA256: hex.EncodeToString(make([]byte, 32)), Size: 1, PublicKey: base64.RawURLEncoding.EncodeToString(other), Signature: "abc"}
	if err := VerifyManifest(m, "a.exe", pub); err == nil {
		t.Fatal("expected key mismatch to be rejected")
	}
}

func TestVerifyManifestRejectsBadSignature(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	m := &Manifest{Version: "1.2.3", Artifact: "a.exe", SHA256: hex.EncodeToString(make([]byte, 32)), Size: 1, PublicKey: base64.RawURLEncoding.EncodeToString(pub), Signature: "not-a-real-signature"}
	if err := VerifyManifest(m, "a.exe", pub); err == nil {
		t.Fatal("expected bad signature to be rejected")
	}
}

func TestVerifyManifestRejectsRemoteArtifact(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	m := &Manifest{Version: "1.2.3", Artifact: "https://evil.install/x.exe", SHA256: hex.EncodeToString(make([]byte, 32)), Size: 1, PublicKey: base64.RawURLEncoding.EncodeToString(pub), Signature: "abc"}
	if err := VerifyManifest(m, "https://evil.install/x.exe", pub); err == nil {
		t.Fatal("expected remote artifact URL to be rejected")
	}
}

func TestVerifyManifestRejectsUNC(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	m := &Manifest{Version: "1.2.3", Artifact: `\\server\share\x.exe`, SHA256: hex.EncodeToString(make([]byte, 32)), Size: 1, PublicKey: base64.RawURLEncoding.EncodeToString(pub), Signature: "abc"}
	if err := VerifyManifest(m, `\\server\share\x.exe`, pub); err == nil {
		t.Fatal("expected UNC share to be rejected")
	}
}

func TestVerifyManifestRejectsSymlink(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	dir := t.TempDir()
	real := filepath.Join(dir, "real.exe")
	if err := os.WriteFile(real, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.exe")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("symlink creation not supported: ", err)
	}
	m := &Manifest{Version: "1.2.3", Artifact: link, SHA256: hex.EncodeToString(sha256Bytes([]byte("data"))), Size: 4, PublicKey: base64.RawURLEncoding.EncodeToString(pub), Signature: "abc"}
	if err := VerifyManifest(m, link, pub); err == nil {
		t.Fatal("expected symlink artifact to be rejected")
	}
}

// TestVerifyManifestRejectsSymlinkArtifact proves the symlink guard is
// still armed. The fixture uses a canonical directory so the check cannot
// pass merely because the path spelling matched.
func TestVerifyManifestRejectsSymlinkArtifact(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	dir := tempArtifactDir(t)
	real := filepath.Join(dir, "real.exe")
	content := []byte("data")
	if err := os.WriteFile(real, content, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.exe")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("symlink creation not supported: ", err)
	}
	m := &Manifest{
		Version:   "1.2.3",
		Artifact:  link,
		SHA256:    hex.EncodeToString(sha256Bytes(content)),
		Size:      int64(len(content)),
		PublicKey: base64.RawURLEncoding.EncodeToString(pub),
	}
	msg, _ := json.Marshal(signableManifest{
		Version:   m.Version,
		Artifact:  m.Artifact,
		SHA256:    m.SHA256,
		Size:      m.Size,
		PublicKey: m.PublicKey,
	})
	m.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(priv, msg))
	if err := VerifyManifest(m, link, pub); err != ErrVerifySymlinkBlocked {
		t.Fatalf("got %v, want ErrVerifySymlinkBlocked", err)
	}
}

func TestParseStrictRejectsUnknownField(t *testing.T) {
	raw := []byte(`{"version":"1.2.3","artifact":"a.exe","sha256":"` + hex.EncodeToString(make([]byte, 32)) + `","size":1,"bogus":true}`)
	if _, err := ParseStrict(raw); err == nil {
		t.Fatal("expected unknown field to be rejected")
	}
}

func TestParseStrictRejectsTrailingJSON(t *testing.T) {
	digest := hex.EncodeToString(make([]byte, 32))
	base := `{"version":"1.2.3","artifact":"a.exe","sha256":"` + digest + `","size":1}`
	for _, trailing := range []string{`{}`, `[]`, `true`} {
		if _, err := ParseStrictRaw([]byte(base + trailing)); err == nil {
			t.Fatalf("expected strict parser to reject trailing %q", trailing)
		}
	}
}

func TestStrictTrailersBothEntries(t *testing.T) {
	digest := hex.EncodeToString(make([]byte, 32))
	base := `{"version":"1.2.3","artifact":"a.exe","sha256":"` + digest + `","size":1}`
	for _, trailing := range []string{` {}`, ` []`, ` }`, ` x`, ` true`} {
		if _, err := ParseStrictRaw([]byte(base + trailing)); err == nil {
			t.Fatalf("ParseStrictRaw accepted trailing %q", trailing)
		}
	}
}

func TestVerifyUpdateCompatibility(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	dir := tempArtifactDir(t)
	artifact := filepath.Join(dir, "app.exe")
	content := []byte("compat-update")
	if err := os.WriteFile(artifact, content, 0o600); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(artifact)
	digest := sha256Str(string(content))
	m := Manifest{Version: "2.0.0", Artifact: artifact, SHA256: digest, Size: info.Size(), PublicKey: base64.RawURLEncoding.EncodeToString(pub)}
	msg, _ := json.Marshal(signableManifest{
		Version:   m.Version,
		Artifact:  m.Artifact,
		SHA256:    m.SHA256,
		Size:      m.Size,
		PublicKey: m.PublicKey,
	})
	sig := ed25519.Sign(priv, msg)
	m.Signature = base64.RawURLEncoding.EncodeToString(sig)
	raw, _ := json.Marshal(m)
	if err := VerifyUpdate(raw, artifact, pub); err != nil {
		t.Fatalf("unexpected verify update error: %v", err)
	}
}

func TestVerifyUpdateRejectsUnknownField(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	raw := `{"version":"1.2.3","artifact":"a.exe","sha256":"` + hex.EncodeToString(make([]byte, 32)) + `","size":1,"public_key":"` + base64.RawURLEncoding.EncodeToString(pub) + `","signature":"abc","nope":1}`
	if err := VerifyUpdate([]byte(raw), "a.exe", pub); err == nil {
		t.Fatal("expected unknown field in raw manifest to be rejected")
	}
}

func TestVerifyUpdateRejectsRemoteArtifact(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	raw := `{"version":"1.2.3","artifact":"http://evil/x.exe","sha256":"` + hex.EncodeToString(make([]byte, 32)) + `","size":1,"public_key":"` + base64.RawURLEncoding.EncodeToString(pub) + `","signature":"abc"}`
	if err := VerifyUpdate([]byte(raw), "http://evil/x.exe", pub); err == nil {
		t.Fatal("expected remote artifact to be rejected")
	}
}

func TestParseStrictRawRejectsTrailingValues(t *testing.T) {
	digest := hex.EncodeToString(make([]byte, 32))
	base := `{"version":"1.2.3","artifact":"a.exe","sha256":"` + digest + `","size":1}`
	for _, trailing := range []string{`{}`, `[]`, `true`, `}`, `x`, `{ "bad": true }`} {
		if _, err := ParseStrictRaw([]byte(base + trailing)); err == nil {
			t.Fatalf("expected trailing value %q to be rejected", trailing)
		}
	}
}

func TestStrictSemverRejectsInvalidPrereleases(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	for _, version := range []string{"1.2.3-01", "1.2.3-a..b", "1.2.3-.a", "01.2.3", "1.2.3+bad..tag"} {
		m := &Manifest{Version: version, Artifact: "a.exe", SHA256: hex.EncodeToString(make([]byte, 32)), Size: 1, PublicKey: base64.RawURLEncoding.EncodeToString(pub), Signature: "abc"}
		if err := VerifyManifest(m, "a.exe", pub); err != ErrInvalidSemver {
			t.Fatalf("version %q: got %v, want ErrInvalidSemver", version, err)
		}
	}
}

func TestVerifyManifestRejectsSchemeAndForwardSlashUNC(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	for _, artifact := range []string{"file:/tmp/app.exe", "http:/tmp/app.exe", "//server/share/app.exe", `\\server\share\app.exe`} {
		m := &Manifest{Version: "1.2.3", Artifact: artifact, SHA256: hex.EncodeToString(make([]byte, 32)), Size: 1, PublicKey: base64.RawURLEncoding.EncodeToString(pub), Signature: "abc"}
		if err := VerifyManifest(m, artifact, pub); err == nil {
			t.Fatalf("expected local-only rejection for %q", artifact)
		}
	}
}

func TestVerifyManifestRequiresArtifactPathExactMatch(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	m := &Manifest{Version: "1.2.3", Artifact: "manifest.exe", SHA256: hex.EncodeToString(make([]byte, 32)), Size: 1, PublicKey: base64.RawURLEncoding.EncodeToString(pub), Signature: "abc"}
	if err := VerifyManifest(m, "different.exe", pub); err != ErrVerifyArtifactMismatch {
		t.Fatalf("got %v, want ErrVerifyArtifactMismatch", err)
	}
}

func TestVerifyManifestRejectsDirectory(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	dir := t.TempDir()
	m := &Manifest{Version: "1.2.3", Artifact: dir, SHA256: hex.EncodeToString(make([]byte, 32)), Size: 1, PublicKey: base64.RawURLEncoding.EncodeToString(pub), Signature: "abc"}
	if err := VerifyManifest(m, dir, pub); err != ErrVerifyNotRegular {
		t.Fatalf("got %v, want ErrVerifyNotRegular", err)
	}
}

func sha256Str(s string) string {
	return hex.EncodeToString(sha256Bytes([]byte(s)))
}

func sha256Bytes(b []byte) []byte {
	h := sha256.Sum256(b)
	return h[:]
}

func TestVerifyAlias(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	dir := tempArtifactDir(t)
	artifact := filepath.Join(dir, "app.exe")
	if err := os.WriteFile(artifact, []byte("hello-update"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(artifact)
	digest := sha256Str("hello-update")
	m := Manifest{
		Version:   "1.2.3",
		Artifact:  artifact,
		SHA256:    digest,
		Size:      info.Size(),
		PublicKey: base64.RawURLEncoding.EncodeToString(pub),
	}
	msg, _ := json.Marshal(signableManifest{
		Version:   m.Version,
		Artifact:  m.Artifact,
		SHA256:    m.SHA256,
		Size:      m.Size,
		PublicKey: m.PublicKey,
	})
	sig := ed25519.Sign(priv, msg)
	m.Signature = base64.RawURLEncoding.EncodeToString(sig)
	// Verify (0% coverage) alias for VerifyManifest
	if err := Verify(&m, artifact, pub); err != nil {
		t.Fatalf("Verify alias failed: %v", err)
	}
	// Wrong artifact path
	if err := Verify(&m, "wrong.exe", pub); err != ErrVerifyArtifactMismatch {
		t.Fatalf("got %v, want ErrVerifyArtifactMismatch", err)
	}
}

func TestDecodeVerifierPublicKey(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	valid := base64.RawURLEncoding.EncodeToString(pub)
	got, err := decodeVerifierPublicKey(valid)
	if err != nil {
		t.Fatalf("decodeVerifierPublicKey(valid) failed: %v", err)
	}
	if len(got) != ed25519.PublicKeySize {
		t.Fatalf("expected %d bytes, got %d", ed25519.PublicKeySize, len(got))
	}
	if _, err := decodeVerifierPublicKey("not-a-key"); err == nil {
		t.Fatal("expected error for invalid key")
	}
	if _, err := decodeVerifierPublicKey(""); err == nil {
		t.Fatal("expected error for empty key")
	}
}

func TestDecodeVerifierSignature(t *testing.T) {
	valid := base64.RawURLEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))
	got, err := decodeVerifierSignature(valid)
	if err != nil {
		t.Fatalf("decodeVerifierSignature(valid) failed: %v", err)
	}
	if len(got) != ed25519.SignatureSize {
		t.Fatalf("expected %d bytes, got %d", ed25519.SignatureSize, len(got))
	}
	if _, err := decodeVerifierSignature("not-a-sig"); err == nil {
		t.Fatal("expected error for invalid signature")
	}
	// An empty string is a valid base64 encoding of zero bytes; the length
	// check happens in verifyManifestSignature, not in the decoder.
	empty, err := decodeVerifierSignature("")
	if err != nil {
		t.Fatalf("decodeVerifierSignature(empty) unexpected error: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("expected 0 bytes for empty signature, got %d", len(empty))
	}
}
