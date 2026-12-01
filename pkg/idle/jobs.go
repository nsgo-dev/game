package idle

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// JobsStateVersion is the JobsState schema version written by Jobs.State and
// accepted by Jobs.Restore and strict JSON/YAML decoding.
const JobsStateVersion = 1

// Job describes one real-time job (such as a building under construction, a
// growing crop, a crafting order or a recharging generator) that advances on
// the wall clock while the app is closed.
type Job struct {
	// ID is the job's unique key within a Jobs set.
	ID string `json:"id" yaml:"id"`
	// Start is the UTC wall-clock timestamp when the job began.
	Start time.Time `json:"start" yaml:"start"`
	// Duration is the total wall-clock duration from Start until completion,
	// after any SpeedUp reductions.
	Duration time.Duration `json:"duration" yaml:"duration"`
}

// FinishedAt returns the UTC wall-clock instant when j completes, or the zero
// time when j.Start is zero.
func (j Job) FinishedAt() time.Time {
	if j.Start.IsZero() {
		return time.Time{}
	}
	return normalizeTime(j.Start).Add(j.Duration)
}

// Remaining reports how much time remains on j at now, clamped to [0, Duration].
func (j Job) Remaining(now time.Time) time.Duration {
	if j.Duration <= 0 {
		return 0
	}
	now = now.Round(0)
	if j.Start.IsZero() || now.IsZero() {
		return j.Duration
	}
	rem := j.FinishedAt().Sub(now)
	if rem <= 0 {
		return 0
	}
	if rem > j.Duration {
		return j.Duration
	}
	return rem
}

// Validate reports whether j has a non-empty ID, a non-zero Start and a
// non-negative Duration.
func (j Job) Validate() error {
	switch {
	case j.ID == "":
		return fmt.Errorf("%w: empty job id", ErrInvalidState)
	case j.Start.IsZero():
		return fmt.Errorf("%w: job %q has zero start time", ErrInvalidState, j.ID)
	case j.Duration < 0:
		return fmt.Errorf("%w: job %q has negative duration %v", ErrInvalidState, j.ID, j.Duration)
	}
	return nil
}

type jobJSON struct {
	ID       string    `json:"id"`
	Start    time.Time `json:"start"`
	Duration string    `json:"duration"`
}

type jobYAML struct {
	ID       string    `yaml:"id"`
	Start    time.Time `yaml:"start"`
	Duration string    `yaml:"duration"`
}

// MarshalJSON encodes j as JSON with a UTC Start timestamp and a human-readable
// Go duration string (such as "30m0s").
func (j Job) MarshalJSON() ([]byte, error) {
	if err := j.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(jobJSON{
		ID:       j.ID,
		Start:    normalizeTime(j.Start),
		Duration: j.Duration.String(),
	})
}

// UnmarshalJSON decodes j strictly from JSON, refusing unknown fields, null
// values, trailing data, invalid durations and invalid fields.
func (j *Job) UnmarshalJSON(data []byte) error {
	var raw jobJSON
	if err := decodeStrictJSON(data, &raw); err != nil {
		return err
	}
	d, err := time.ParseDuration(raw.Duration)
	if err != nil {
		return fmt.Errorf("%w: job %q duration %q: %v", ErrInvalidState, raw.ID, raw.Duration, err)
	}
	next := Job{
		ID:       raw.ID,
		Start:    normalizeTime(raw.Start),
		Duration: d,
	}
	if err := next.Validate(); err != nil {
		return err
	}
	*j = next
	return nil
}

// MarshalYAML encodes j deterministically with fixed field order, a UTC
// Start timestamp and a human-readable Go duration string.
func (j Job) MarshalYAML() (any, error) {
	if err := j.Validate(); err != nil {
		return nil, err
	}
	return jobYAML{
		ID:       j.ID,
		Start:    normalizeTime(j.Start),
		Duration: j.Duration.String(),
	}, nil
}

// UnmarshalYAML decodes j strictly from YAML, refusing unknown fields, null
// values, missing or invalid durations and invalid fields.
func (j *Job) UnmarshalYAML(n *yaml.Node) error {
	var raw jobYAML
	if err := decodeStrictYAMLNode(n, &raw); err != nil {
		return err
	}
	d, err := time.ParseDuration(raw.Duration)
	if err != nil {
		return fmt.Errorf("%w: job %q duration %q: %v", ErrInvalidState, raw.ID, raw.Duration, err)
	}
	next := Job{
		ID:       raw.ID,
		Start:    normalizeTime(raw.Start),
		Duration: d,
	}
	if err := next.Validate(); err != nil {
		return err
	}
	*j = next
	return nil
}

// Jobs tracks keyed real-time jobs on the wall clock across app kills and
// background absences.
//
// Like Offline and Meter, Jobs drops monotonic readings, never credits or
// revokes progress when the clock moves backwards, and keeps a Seen high-water
// mark so setting the device clock back and forward again cannot complete jobs
// early. Pass now explicitly for deterministic tests, or set Clock to an
// optional trusted wall-clock source such as a backend server time. Persist
// through Jobs.State and Jobs.Restore.
type Jobs struct {
	// Seen is the latest UTC wall-clock time observed by Jobs, acting as a
	// high-water mark against clock rewinds.
	Seen time.Time
	// Clock is an optional trusted wall-clock source (such as a server time
	// from the game's backend). Methods use now when non-zero and call Clock
	// when now is zero.
	Clock TimeSource

	jobs map[string]Job
}

// JobsState is the persisted state of a Jobs set in a versioned form that
// encodes deterministically to JSON or YAML. Active jobs are listed sorted by
// ID. Decoding refuses unknown fields, null values, trailing data and invalid
// states.
type JobsState struct {
	// Version is JobsStateVersion.
	Version int `json:"version" yaml:"version"`
	// Seen is the UTC high-water wall-clock timestamp observed by Jobs.
	Seen time.Time `json:"seen,omitzero" yaml:"seen,omitempty"`
	// Jobs holds every active (uncollected) job, sorted by ID.
	Jobs []Job `json:"jobs,omitempty" yaml:"jobs,omitempty"`
}

// Validate reports whether s is a well-formed version 1 JobsState.
func (s JobsState) Validate() error {
	if s.Version != JobsStateVersion {
		return fmt.Errorf("%w: unsupported jobs state version %d (want %d)", ErrInvalidState, s.Version, JobsStateVersion)
	}
	seen := normalizeTime(s.Seen)
	ids := make(map[string]struct{}, len(s.Jobs))
	for _, job := range s.Jobs {
		if err := job.Validate(); err != nil {
			return err
		}
		if _, dup := ids[job.ID]; dup {
			return fmt.Errorf("%w: duplicate job id %q", ErrInvalidState, job.ID)
		}
		ids[job.ID] = struct{}{}
		start := normalizeTime(job.Start)
		if !seen.IsZero() && start.After(seen) {
			return fmt.Errorf("%w: job %q start %s is after seen %s", ErrInvalidState, job.ID, start.Format(time.RFC3339Nano), seen.Format(time.RFC3339Nano))
		}
	}
	return nil
}

// MarshalJSON encodes s deterministically with UTC timestamps and human-readable
// job durations. It returns an error if s fails Validate.
func (s JobsState) MarshalJSON() ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	type plain JobsState
	return json.Marshal(plain(s.normalized()))
}

// UnmarshalJSON decodes a JobsState strictly from JSON, refusing unknown
// fields, null values, trailing data and invalid states.
func (s *JobsState) UnmarshalJSON(data []byte) error {
	type plain JobsState
	var v plain
	if err := decodeStrictJSON(data, &v); err != nil {
		return err
	}
	next := JobsState(v).normalized()
	if err := next.Validate(); err != nil {
		return err
	}
	*s = next
	return nil
}

// MarshalYAML encodes s deterministically with fixed field order and UTC
// timestamps. It returns an error if s fails Validate.
func (s JobsState) MarshalYAML() (any, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	type plain JobsState
	return plain(s.normalized()), nil
}

// UnmarshalYAML decodes a JobsState strictly from YAML, refusing unknown
// fields, null values and invalid states.
func (s *JobsState) UnmarshalYAML(n *yaml.Node) error {
	type plain JobsState
	var v plain
	if err := decodeStrictYAMLNode(n, &v); err != nil {
		return err
	}
	next := JobsState(v).normalized()
	if err := next.Validate(); err != nil {
		return err
	}
	*s = next
	return nil
}

func (s JobsState) normalized() JobsState {
	s.Seen = normalizeTime(s.Seen)
	if len(s.Jobs) == 0 {
		s.Jobs = nil
		return s
	}
	out := make([]Job, len(s.Jobs))
	for i, job := range s.Jobs {
		job.Start = normalizeTime(job.Start)
		out[i] = job
	}
	slices.SortFunc(out, func(a, b Job) int {
		return strings.Compare(a.ID, b.ID)
	})
	s.Jobs = out
	return s
}

// observe advances j.Seen to max(j.Seen, resolved now) and returns the
// effective wall-clock time without moving backwards on a clock rewind.
func (j *Jobs) observe(now time.Time) time.Time {
	j.Seen = normalizeTime(j.Seen)
	t := normalizeTime(resolveNow(now, j.Clock))
	if t.IsZero() {
		return j.Seen
	}
	if !j.Seen.IsZero() && t.Before(j.Seen) {
		return j.Seen
	}
	j.Seen = t
	return t
}

// Start begins a new keyed job with the given duration at now (or at j.Seen
// when now is earlier than the high-water mark, preventing set-back-and-forward
// abuse). It refuses a nil receiver, an empty id, a negative duration, a zero
// timestamp or an id already tracked by j.
func (j *Jobs) Start(id string, duration time.Duration, now time.Time) error {
	if j == nil {
		return fmt.Errorf("%w: nil jobs", ErrInvalidJob)
	}
	if id == "" {
		return fmt.Errorf("%w: empty id", ErrInvalidJob)
	}
	if duration < 0 {
		return fmt.Errorf("%w: negative duration %v", ErrInvalidJob, duration)
	}
	if _, exists := j.jobs[id]; exists {
		return fmt.Errorf("%w: %q", ErrJobExists, id)
	}
	eff := j.observe(now)
	if eff.IsZero() {
		return fmt.Errorf("%w: zero start time", ErrInvalidJob)
	}
	if j.jobs == nil {
		j.jobs = make(map[string]Job)
	}
	j.jobs[id] = Job{ID: id, Start: eff, Duration: duration}
	return nil
}

// Get returns the active job for id and whether it exists.
func (j *Jobs) Get(id string) (Job, bool) {
	if j == nil || j.jobs == nil {
		return Job{}, false
	}
	job, ok := j.jobs[id]
	return job, ok
}

// Len returns the number of active (uncollected) jobs.
func (j *Jobs) Len() int {
	if j == nil {
		return 0
	}
	return len(j.jobs)
}

// List returns all active jobs in finish order (FinishedAt ascending, breaking
// ties by Start then ID).
func (j *Jobs) List() []Job {
	if j == nil || len(j.jobs) == 0 {
		return nil
	}
	out := make([]Job, 0, len(j.jobs))
	for _, job := range j.jobs {
		out = append(out, job)
	}
	sortJobsByFinish(out)
	return out
}

// Remaining reports how much time remains on job id at now, advancing the Seen
// high-water mark. It returns 0 when id does not exist or has already finished.
// A rewound clock never increases the remaining duration.
func (j *Jobs) Remaining(id string, now time.Time) time.Duration {
	if j == nil {
		return 0
	}
	eff := j.observe(now)
	job, ok := j.jobs[id]
	if !ok {
		return 0
	}
	if eff.IsZero() {
		return max(job.Duration, 0)
	}
	return job.Remaining(eff)
}

// SpeedUp reduces job id's duration by d and reports whether the job was
// shortened. It returns false when id does not exist, d is non-positive, or
// the job has already finished at j.Seen (advancing j.Seen from j.Clock when
// Clock is configured). A speedup that finishes the job clamps its completion
// time to at least j.Seen so jobs that finished earlier keep their finish order.
func (j *Jobs) SpeedUp(id string, d time.Duration) bool {
	if j == nil || d <= 0 || j.jobs == nil {
		return false
	}
	if j.Clock != nil {
		j.observe(time.Time{})
	}
	job, ok := j.jobs[id]
	if !ok {
		return false
	}
	j.Seen = normalizeTime(j.Seen)
	if !j.Seen.IsZero() && !job.FinishedAt().After(j.Seen) {
		return false
	}
	newDur := max(job.Duration-d, 0)
	if !j.Seen.IsZero() && job.Start.Add(newDur).Before(j.Seen) {
		newDur = max(j.Seen.Sub(job.Start), 0)
	}
	job.Duration = newDur
	j.jobs[id] = job
	return true
}

// Cancel removes job id without collecting it and reports whether it existed.
func (j *Jobs) Cancel(id string) bool {
	if j == nil || j.jobs == nil {
		return false
	}
	if _, ok := j.jobs[id]; !ok {
		return false
	}
	delete(j.jobs, id)
	return true
}

// Collect removes and returns every job finished at or before now, sorted by
// completion time (FinishedAt ascending, breaking ties by Start then ID).
// Each finished job is returned once. A rewound clock never completes jobs
// early and never revokes jobs already finished at j.Seen.
func (j *Jobs) Collect(now time.Time) []Job {
	if j == nil {
		return nil
	}
	eff := j.observe(now)
	if eff.IsZero() || len(j.jobs) == 0 {
		return nil
	}
	var done []Job
	for id, job := range j.jobs {
		if !job.FinishedAt().After(eff) {
			done = append(done, job)
			delete(j.jobs, id)
		}
	}
	if len(done) == 0 {
		return nil
	}
	sortJobsByFinish(done)
	return done
}

// State returns j's persisted form (Version, Seen and all active jobs sorted
// by ID) normalized to UTC without monotonic readings.
func (j *Jobs) State() JobsState {
	if j == nil {
		return JobsState{Version: JobsStateVersion}
	}
	s := JobsState{
		Version: JobsStateVersion,
		Seen:    normalizeTime(j.Seen),
	}
	if len(j.jobs) == 0 {
		return s
	}
	s.Jobs = make([]Job, 0, len(j.jobs))
	for _, job := range j.jobs {
		job.Start = normalizeTime(job.Start)
		if s.Seen.IsZero() || job.Start.After(s.Seen) {
			s.Seen = job.Start
		}
		s.Jobs = append(s.Jobs, job)
	}
	slices.SortFunc(s.Jobs, func(a, b Job) int {
		return strings.Compare(a.ID, b.ID)
	})
	return s
}

// Restore replaces j's active jobs and Seen high-water mark from s, keeping
// j.Clock. If s is invalid, Restore returns an error wrapping ErrInvalidState
// and leaves j unchanged.
func (j *Jobs) Restore(s JobsState) error {
	if j == nil {
		return fmt.Errorf("%w: nil jobs", ErrInvalidState)
	}
	if err := s.Validate(); err != nil {
		return err
	}
	nextJobs := make(map[string]Job, len(s.Jobs))
	seen := normalizeTime(s.Seen)
	for _, job := range s.Jobs {
		job.Start = normalizeTime(job.Start)
		nextJobs[job.ID] = job
		if seen.IsZero() || job.Start.After(seen) {
			seen = job.Start
		}
	}
	j.jobs = nextJobs
	j.Seen = seen
	return nil
}

func sortJobsByFinish(jobs []Job) {
	slices.SortFunc(jobs, func(a, b Job) int {
		if c := a.FinishedAt().Compare(b.FinishedAt()); c != 0 {
			return c
		}
		if c := a.Start.Compare(b.Start); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
}
