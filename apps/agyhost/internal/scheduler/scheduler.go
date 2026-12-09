package scheduler

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
)

type Job func(ctx context.Context) error

type Scheduler struct {
	cron       *cron.Cron
	jobsMu     sync.RWMutex
	jobs       map[cron.EntryID]*jobInfo
	namedJobs  map[string]cron.EntryID
	randSource *rand.Rand
}

type jobInfo struct {
	name    string
	spec    string
	job     Job
	jitter  time.Duration
	entryID cron.EntryID
}

func New() *Scheduler {
	s := &Scheduler{
		cron:       cron.New(cron.WithSeconds()),
		jobs:       make(map[cron.EntryID]*jobInfo),
		namedJobs:  make(map[string]cron.EntryID),
		randSource: rand.New(rand.NewSource(time.Now().UnixNano())),
	}
	s.cron.Start()
	return s
}

// AddAt adds a job that runs at a specific local time (HH:MM) with deterministic jitter.
// Deprecated: use AddNamedCronJob for named jobs with cron expressions.
func (s *Scheduler) AddAt(ctx context.Context, localTime string, job Job) (cron.EntryID, error) {
	hour, minute, err := parseHHMM(localTime)
	if err != nil {
		return 0, err
	}

	// Jitter: +0..119 seconds, deterministic from hour/minute
	second := (hour*60 + minute) % 120
	spec := fmt.Sprintf("%d %d %d * * *", second, minute, hour)
	return s.cron.AddFunc(spec, func() {
		_ = job(ctx)
	})
}

// AddNamedCronJob adds a named job with a cron expression and configurable jitter (0 to maxJitter).
// Returns the entry ID and error if the name already exists.
func (s *Scheduler) AddNamedCronJob(ctx context.Context, name, cronSpec string, job Job, maxJitter time.Duration) (cron.EntryID, error) {
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()

	if _, exists := s.namedJobs[name]; exists {
		return 0, fmt.Errorf("job %q already exists", name)
	}

	// Parse the cron spec to validate it. Both 5-field (standard) and
	// 6-field (with seconds) expressions are accepted.
	schedule, err := parseCronSpec(cronSpec)
	if err != nil {
		return 0, fmt.Errorf("invalid cron spec %q: %w", cronSpec, err)
	}

	// Compute jitter: random duration between 0 and maxJitter
	var jitter time.Duration
	if maxJitter > 0 {
		jitter = time.Duration(s.randSource.Int63n(int64(maxJitter) + 1))
	}

	// Wrap the job to apply jitter
	wrappedJob := func() {
		if jitter > 0 {
			time.Sleep(jitter)
		}
		_ = job(ctx)
	}

	entryID := s.cron.Schedule(schedule, cron.FuncJob(wrappedJob))

	info := &jobInfo{
		name:    name,
		spec:    cronSpec,
		job:     job,
		jitter:  jitter,
		entryID: entryID,
	}
	s.jobs[entryID] = info
	s.namedJobs[name] = entryID

	return entryID, nil
}

// RemoveNamedJob removes a job by name.
func (s *Scheduler) RemoveNamedJob(name string) bool {
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()

	entryID, exists := s.namedJobs[name]
	if !exists {
		return false
	}

	s.cron.Remove(entryID)
	delete(s.jobs, entryID)
	delete(s.namedJobs, name)
	return true
}

// GetNamedJob returns the entry ID for a named job, or 0 if not found.
func (s *Scheduler) GetNamedJob(name string) cron.EntryID {
	s.jobsMu.RLock()
	defer s.jobsMu.RUnlock()
	return s.namedJobs[name]
}

// ListNamedJobs returns all named job names.
func (s *Scheduler) ListNamedJobs() []string {
	s.jobsMu.RLock()
	defer s.jobsMu.RUnlock()

	names := make([]string, 0, len(s.namedJobs))
	for name := range s.namedJobs {
		names = append(names, name)
	}
	return names
}

// JobInfo returns information about a named job.
func (s *Scheduler) JobInfo(name string) (cron.EntryID, string, time.Duration, bool) {
	s.jobsMu.RLock()
	defer s.jobsMu.RUnlock()

	entryID, exists := s.namedJobs[name]
	if !exists {
		return 0, "", 0, false
	}

	info := s.jobs[entryID]
	return entryID, info.spec, info.jitter, true
}

// parseCronSpec parses a cron expression accepting either the 5-field standard
// format or the 6-field format that includes a leading seconds field.
func parseCronSpec(spec string) (cron.Schedule, error) {
	if strings.TrimSpace(spec) == "" {
		return nil, errors.New("empty cron spec")
	}
	if len(strings.Fields(spec)) == 6 {
		parser := cron.NewParser(cron.Second | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)
		return parser.Parse(spec)
	}
	return cron.ParseStandard(spec)
}

func parseHHMM(s string) (int, int, error) {
	var h, m int
	if _, err := fmt.Sscanf(s, "%d:%d", &h, &m); err != nil {
		return 0, 0, err
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, fmt.Errorf("invalid time %q", s)
	}
	return h, m, nil
}

func (s *Scheduler) Start() {}

func (s *Scheduler) Stop() context.Context { return s.cron.Stop() }

func (s *Scheduler) Next(id cron.EntryID) time.Time {
	s.jobsMu.RLock()
	defer s.jobsMu.RUnlock()
	return s.cron.Entry(id).Next
}
