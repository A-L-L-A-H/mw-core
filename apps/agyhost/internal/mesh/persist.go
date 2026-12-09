package mesh

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// TTLEntry is the persisted representation of one registry record.
type TTLEntry struct {
	Endpoint string    `json:"endpoint"`
	Created  time.Time `json:"created"`
	Expires  time.Time `json:"expires,omitempty"`
}

func (e TTLEntry) expired(now time.Time) bool {
	return !e.Expires.IsZero() && !now.Before(e.Expires)
}

// Tier0 is the only policy tier allowed to persist registry state.
const Tier0 = 0

var (
	// ErrPersistence indicates a persistence operation failed.
	ErrPersistence = errors.New("mesh registry persistence failed")
	// ErrMutationsDisabled indicates persistence was requested while mutations
	// were disabled.
	ErrMutationsDisabled = errors.New("mesh registry mutations are disabled")
	// ErrPolicyDenied indicates the fail-closed persistence policy rejected
	// the operation.
	ErrPolicyDenied = errors.New("mesh registry persistence policy denied")
	// ErrHashChain indicates the registry file or its hash chain is invalid.
	ErrHashChain = errors.New("mesh registry hash chain invalid")
)

// PersistencePolicy describes the safety gates for registry persistence.
//
// Every write requires MutationsEnabled, Tier0, DryRun (a signed dry-run plan
// has been produced and confirmed), and a non-empty AuditID. Zero values are
// denied: persistence fails closed.
type PersistencePolicy struct {
	MutationsEnabled bool
	Tier             int
	DryRun           bool
	AuditID          string
}

// Validate checks the policy gates for a state-changing operation.
func (p PersistencePolicy) Validate() error {
	if !p.MutationsEnabled {
		return fmt.Errorf("%w: %v", ErrPolicyDenied, ErrMutationsDisabled)
	}
	if p.Tier != Tier0 {
		return fmt.Errorf("%w: tier %d is not Tier0", ErrPolicyDenied, p.Tier)
	}
	if !p.DryRun {
		return fmt.Errorf("%w: dry-run confirmation required", ErrPolicyDenied)
	}
	if strings.TrimSpace(p.AuditID) == "" {
		return fmt.Errorf("%w: audit id required", ErrPolicyDenied)
	}
	return nil
}

// PersistHooks are optional callbacks invoked around persistence operations.
// A failing BeforeSave or BeforeLoad aborts the operation.
type PersistHooks struct {
	BeforeSave func(*RegistryFile) error
	AfterSave  func(*RegistryFile) error
	BeforeLoad func(*RegistryFile) error
	AfterLoad  func(*RegistryFile) error
}

// RegistryFile is the on-disk registry format.
type RegistryFile struct {
	Version   int                 `json:"version"`
	Timestamp time.Time           `json:"timestamp"`
	Entries   map[string]TTLEntry `json:"entries"`
	PrevHash  string              `json:"prev_hash,omitempty"`
	Hash      string              `json:"hash"`
}

// FilePersister saves and loads registry state with hash chaining.
type FilePersister struct {
	mu     sync.Mutex
	path   string
	policy PersistencePolicy
	hooks  PersistHooks
}

// NewFilePersister creates a persister for path. The arguments may be a
// PersistencePolicy, a PersistHooks value, or both (in either order). Omitted
// arguments use the fail-closed default policy and no hooks.
func NewFilePersister(path string, args ...any) *FilePersister {
	p := &FilePersister{path: path}
	for _, arg := range args {
		switch v := arg.(type) {
		case PersistencePolicy:
			p.policy = v
		case *PersistencePolicy:
			if v != nil {
				p.policy = *v
			}
		case PersistHooks:
			p.hooks = v
		case *PersistHooks:
			if v != nil {
				p.hooks = *v
			}
		}
	}
	return p
}

// Path returns the registry file path.
func (p *FilePersister) Path() string {
	if p == nil {
		return ""
	}
	return p.path
}

// Policy returns the active persistence policy.
func (p *FilePersister) Policy() PersistencePolicy {
	if p == nil {
		return PersistencePolicy{}
	}
	return p.policy
}

// Save writes entries to the registry file. The entries must be valid
// loopback endpoints; otherwise the operation is rejected.
func (p *FilePersister) Save(entries map[string]string) error {
	return p.SaveEntries(p.entriesFromStrings(entries))
}

// entriesFromStrings converts simple endpoints to TTL entries with no expiry.
func (p *FilePersister) entriesFromStrings(entries map[string]string) map[string]TTLEntry {
	now := time.Now()
	result := make(map[string]TTLEntry, len(entries))
	for name, endpoint := range entries {
		result[name] = TTLEntry{Endpoint: endpoint, Created: now}
	}
	return result
}

// SaveEntries writes TTL entries to the registry file, preserving expiry
// metadata and extending the hash chain.
func (p *FilePersister) SaveEntries(entries map[string]TTLEntry) error {
	if p == nil {
		return fmt.Errorf("%w: nil persister", ErrPersistence)
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	if err := p.policy.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrPersistence, err)
	}
	if err := validatePersistedEntries(entries); err != nil {
		return fmt.Errorf("%w: %v", ErrPersistence, err)
	}

	prevHash, err := p.lastChainHash()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrPersistence, err)
	}

	file := &RegistryFile{
		Version:   1,
		Timestamp: time.Now().UTC(),
		Entries:   cloneEntries(entries),
		PrevHash:  prevHash,
	}
	file.Hash = hashFile(file)

	if p.hooks.BeforeSave != nil {
		if err := p.hooks.BeforeSave(file); err != nil {
			return fmt.Errorf("%w: before save hook: %v", ErrPersistence, err)
		}
		// Hooks may not mutate the file: re-compute the hash after the hook.
		file.Hash = hashFile(file)
	}

	if err := p.writeFile(file); err != nil {
		return fmt.Errorf("%w: %v", ErrPersistence, err)
	}
	if err := p.appendChain(file.Hash, file.PrevHash); err != nil {
		return fmt.Errorf("%w: %v", ErrPersistence, err)
	}

	if p.hooks.AfterSave != nil {
		if err := p.hooks.AfterSave(file); err != nil {
			return fmt.Errorf("%w: after save hook: %v", ErrPersistence, err)
		}
	}
	return nil
}

// Load reads the registry file, verifies its hash and the hash chain, and
// returns the non-expired entries.
func (p *FilePersister) Load() (map[string]TTLEntry, error) {
	if p == nil {
		return nil, fmt.Errorf("%w: nil persister", ErrPersistence)
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	file, err := p.readFile()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPersistence, err)
	}
	if file == nil {
		return map[string]TTLEntry{}, nil
	}
	if p.hooks.BeforeLoad != nil {
		if err := p.hooks.BeforeLoad(file); err != nil {
			return nil, fmt.Errorf("%w: before load hook: %v", ErrPersistence, err)
		}
	}
	if err := validatePersistedEntries(file.Entries); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPersistence, err)
	}
	if err := p.verifyChain(file); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPersistence, err)
	}

	now := time.Now()
	result := make(map[string]TTLEntry, len(file.Entries))
	for name, rec := range file.Entries {
		if rec.expired(now) {
			continue
		}
		result[name] = rec
	}
	if p.hooks.AfterLoad != nil {
		if err := p.hooks.AfterLoad(file); err != nil {
			return nil, fmt.Errorf("%w: after load hook: %v", ErrPersistence, err)
		}
	}
	return result, nil
}

// VerifyChain verifies the registry file hash and its chain without loading.
func (p *FilePersister) VerifyChain() error {
	if p == nil {
		return fmt.Errorf("%w: nil persister", ErrPersistence)
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	file, err := p.readFile()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrPersistence, err)
	}
	if file == nil {
		return nil
	}
	if err := p.verifyChain(file); err != nil {
		return fmt.Errorf("%w: %v", ErrPersistence, err)
	}
	return nil
}

// LoadInto loads the registry file and replaces the contents of r with the
// persisted, non-expired entries.
func (p *FilePersister) LoadInto(r *Registry) error {
	if r == nil {
		return fmt.Errorf("%w: nil registry", ErrPersistence)
	}
	entries, err := p.Load()
	if err != nil {
		return err
	}
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries = make(map[string]entry, len(entries))
	for name, rec := range entries {
		if rec.expired(now) {
			continue
		}
		r.entries[name] = entry{endpoint: rec.Endpoint, created: rec.Created, expires: rec.Expires}
	}
	return nil
}

// SaveRegistry persists the current non-expired contents of r.
func (p *FilePersister) SaveRegistry(r *Registry) error {
	if r == nil {
		return fmt.Errorf("%w: nil registry", ErrPersistence)
	}
	return p.SaveEntries(r.Entries())
}

func validatePersistedEntries(entries map[string]TTLEntry) error {
	if len(entries) > DefaultMaxEntries {
		return fmt.Errorf("too many entries: %d", len(entries))
	}
	for name, rec := range entries {
		if !validName(name, DefaultMaxNameBytes) {
			return fmt.Errorf("invalid name %q", name)
		}
		if !IsLoopbackEndpointWithLimit(rec.Endpoint, DefaultMaxEndpointBytes) {
			return fmt.Errorf("invalid loopback endpoint %q", rec.Endpoint)
		}
	}
	return nil
}

func cloneEntries(entries map[string]TTLEntry) map[string]TTLEntry {
	result := make(map[string]TTLEntry, len(entries))
	for name, rec := range entries {
		result[name] = rec
	}
	return result
}

// hashFile computes the content hash of a registry file. The Hash field
// itself is excluded.
func hashFile(file *RegistryFile) string {
	type hashable struct {
		Version   int                 `json:"version"`
		Timestamp time.Time           `json:"timestamp"`
		Entries   map[string]TTLEntry `json:"entries"`
		PrevHash  string              `json:"prev_hash,omitempty"`
	}
	payload := hashable{
		Version:   file.Version,
		Timestamp: file.Timestamp,
		Entries:   file.Entries,
		PrevHash:  file.PrevHash,
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (p *FilePersister) readFile() (*RegistryFile, error) {
	data, err := os.ReadFile(p.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var file RegistryFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("decode registry file: %w", err)
	}
	if file.Version != 1 {
		return nil, fmt.Errorf("unsupported registry version %d", file.Version)
	}
	expected := hashFile(&file)
	if file.Hash == "" || file.Hash != expected {
		return nil, fmt.Errorf("%w: registry file hash mismatch", ErrHashChain)
	}
	return &file, nil
}

func (p *FilePersister) writeFile(file *RegistryFile) error {
	dir := filepath.Dir(p.path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".mesh-registry-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, p.path)
}

// chainPath is the append-only ledger of registry file hashes.
func (p *FilePersister) chainPath() string {
	return p.path + ".chain"
}

// chainRecord is one line of the chain ledger: hash and previous hash.
type chainRecord struct {
	Hash     string `json:"hash"`
	PrevHash string `json:"prev_hash,omitempty"`
}

func (p *FilePersister) readChain() ([]chainRecord, error) {
	data, err := os.ReadFile(p.chainPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var records []chainRecord
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var rec chainRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			return nil, fmt.Errorf("decode chain record: %w", err)
		}
		records = append(records, rec)
	}
	return records, nil
}

func (p *FilePersister) appendChain(hash, prevHash string) error {
	records, err := p.readChain()
	if err != nil {
		return err
	}
	if len(records) > 0 {
		last := records[len(records)-1]
		if last.Hash != prevHash {
			return fmt.Errorf("%w: chain head mismatch", ErrHashChain)
		}
	}
	rec := chainRecord{Hash: hash, PrevHash: prevHash}
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	dir := filepath.Dir(p.chainPath())
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	f, err := os.OpenFile(p.chainPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(append(data, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

func (p *FilePersister) lastChainHash() (string, error) {
	records, err := p.readChain()
	if err != nil {
		return "", err
	}
	if len(records) == 0 {
		return "", nil
	}
	for i := 1; i < len(records); i++ {
		if records[i].PrevHash != records[i-1].Hash {
			return "", fmt.Errorf("%w: chain record %d does not link", ErrHashChain, i)
		}
	}
	return records[len(records)-1].Hash, nil
}

// verifyChain checks the registry file against the append-only chain ledger.
func (p *FilePersister) verifyChain(file *RegistryFile) error {
	records, err := p.readChain()
	if err != nil {
		return err
	}
	if len(records) == 0 {
		if file.PrevHash != "" {
			return fmt.Errorf("%w: file references missing chain", ErrHashChain)
		}
		return nil
	}
	for i := 1; i < len(records); i++ {
		if records[i].PrevHash != records[i-1].Hash {
			return fmt.Errorf("%w: chain record %d does not link", ErrHashChain, i)
		}
	}
	last := records[len(records)-1]
	if last.Hash != file.Hash {
		return fmt.Errorf("%w: file is not the chain head", ErrHashChain)
	}
	if file.PrevHash != last.PrevHash {
		return fmt.Errorf("%w: file previous hash mismatch", ErrHashChain)
	}
	return nil
}
