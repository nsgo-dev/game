package analytics

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// ProfilesVersion is the schema version of FileSink's profiles.json file.
const ProfilesVersion = 1

const profilesFileName = "profiles.json"

// FileSinkOptions configures FileSink.
type FileSinkOptions struct {
	// Dir is the directory holding daily <yyyy-mm-dd>.jsonl event files and profiles.json. Required.
	Dir string
	// Retain is how many UTC days of daily .jsonl files to keep; 0 keeps every file.
	Retain int
	// Sync fsyncs daily files after each batch write when true.
	Sync bool
}

// FileSink writes deduplicated analytics records into daily UTC JSON Lines
// files (<yyyy-mm-dd>.jsonl) for downstream warehouse ingestion, and keeps
// per-account properties and first/last-seen timestamps in profiles.json.
type FileSink struct {
	dir    string
	retain int
	sync   bool

	mu       sync.Mutex
	closed   bool
	seen     map[dedupKey]struct{}
	profiles map[string]AccountProfile
}

var _ Sink = (*FileSink)(nil)

type profilesEnvelope struct {
	Version  int                        `json:"version"`
	Profiles map[string]profileFileItem `json:"profiles"`
}

type profileFileItem struct {
	FirstSeen  string         `json:"first_seen"`
	LastSeen   string         `json:"last_seen"`
	Properties map[string]any `json:"properties,omitempty"`
}

// OpenFileSink opens or creates a FileSink in opts.Dir, loading existing daily
// deduplication keys and profiles.json so restarts remain idempotent.
func OpenFileSink(opts FileSinkOptions) (*FileSink, error) {
	if opts.Dir == "" {
		return nil, errors.New("analytics: FileSinkOptions.Dir is empty")
	}
	if opts.Retain < 0 {
		return nil, fmt.Errorf("analytics: FileSinkOptions.Retain %d is negative", opts.Retain)
	}
	if err := os.MkdirAll(opts.Dir, 0o755); err != nil {
		return nil, fmt.Errorf("analytics: mkdir %s: %w", opts.Dir, err)
	}
	fs := &FileSink{
		dir:      opts.Dir,
		retain:   opts.Retain,
		sync:     opts.Sync,
		seen:     make(map[dedupKey]struct{}),
		profiles: make(map[string]AccountProfile),
	}
	if err := fs.loadExisting(); err != nil {
		return nil, err
	}
	return fs, nil
}

func (f *FileSink) loadExisting() error {
	entries, err := os.ReadDir(f.dir)
	if err != nil {
		return fmt.Errorf("analytics: read %s: %w", f.dir, err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		day, ok := strings.CutSuffix(e.Name(), ".jsonl")
		if !ok {
			continue
		}
		if _, err := time.Parse(dayLayout, day); err != nil {
			continue
		}
		records, err := ReadDay(f.dir, day)
		if err != nil {
			return fmt.Errorf("analytics: load %s: %w", e.Name(), err)
		}
		for _, r := range records {
			if r.Install != "" && r.Seq > 0 {
				f.seen[dedupKey{install: r.Install, seq: r.Seq}] = struct{}{}
			}
		}
	}
	pPath := filepath.Join(f.dir, profilesFileName)
	data, err := os.ReadFile(pPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("analytics: read %s: %w", profilesFileName, err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	profiles, err := decodeProfiles(data)
	if err != nil {
		return err
	}
	f.profiles = profiles
	return nil
}

func decodeProfiles(data []byte) (map[string]AccountProfile, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	var env profilesEnvelope
	if err := dec.Decode(&env); err != nil {
		return nil, fmt.Errorf("analytics: decode profiles: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, errors.New("analytics: trailing data in profiles.json")
	}
	if env.Version != ProfilesVersion {
		return nil, fmt.Errorf("analytics: unsupported profiles version %d", env.Version)
	}
	out := make(map[string]AccountProfile, len(env.Profiles))
	for acct, item := range env.Profiles {
		first, err := time.Parse(time.RFC3339Nano, item.FirstSeen)
		if err != nil {
			return nil, fmt.Errorf("analytics: profile %q invalid first_seen: %w", acct, err)
		}
		last, err := time.Parse(time.RFC3339Nano, item.LastSeen)
		if err != nil {
			return nil, fmt.Errorf("analytics: profile %q invalid last_seen: %w", acct, err)
		}
		out[acct] = AccountProfile{
			Account:    acct,
			FirstSeen:  first.UTC(),
			LastSeen:   last.UTC(),
			Properties: normalizeNumbers(item.Properties),
		}
	}
	return out, nil
}

func encodeProfiles(profiles map[string]AccountProfile) ([]byte, error) {
	env := profilesEnvelope{
		Version:  ProfilesVersion,
		Profiles: make(map[string]profileFileItem, len(profiles)),
	}
	for acct, p := range profiles {
		env.Profiles[acct] = profileFileItem{
			FirstSeen:  p.FirstSeen.UTC().Format(timeLayout),
			LastSeen:   p.LastSeen.UTC().Format(timeLayout),
			Properties: p.Properties,
		}
	}
	b, err := json.Marshal(env)
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// WriteEvents appends deduplicated records to the UTC day file matching each record's Time.
func (f *FileSink) WriteEvents(ctx context.Context, records []Record) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if len(records) == 0 {
		return 0, nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return 0, errors.New("analytics: file sink closed")
	}

	// Group encoded lines by UTC day in deterministic order, deduplicating before writing.
	type dayBatch struct {
		day   string
		buf   bytes.Buffer
		keys  []dedupKey
		count int
	}
	byDay := make(map[string]*dayBatch)
	var dayOrder []string
	batchSeen := make(map[dedupKey]struct{})
	var newestReceivedDay string

	for _, r := range records {
		var dk dedupKey
		hasKey := r.Install != "" && r.Seq > 0
		if hasKey {
			dk = dedupKey{install: r.Install, seq: r.Seq}
			if _, dup := f.seen[dk]; dup {
				continue
			}
			if _, dup := batchSeen[dk]; dup {
				continue
			}
		}
		line, err := EncodeRecord(r)
		if err != nil {
			return 0, err
		}
		day := r.Time.UTC().Format(dayLayout)
		refTime := r.ReceivedAt
		if refTime.IsZero() {
			refTime = r.Time
		}
		if refDay := refTime.UTC().Format(dayLayout); refDay > newestReceivedDay {
			newestReceivedDay = refDay
		}
		db, ok := byDay[day]
		if !ok {
			db = &dayBatch{day: day}
			byDay[day] = db
			dayOrder = append(dayOrder, day)
		}
		db.buf.Write(line)
		db.buf.WriteByte('\n')
		db.count++
		if hasKey {
			batchSeen[dk] = struct{}{}
			db.keys = append(db.keys, dk)
		}
	}

	accepted := 0
	for _, day := range dayOrder {
		db := byDay[day]
		p := filepath.Join(f.dir, day+".jsonl")
		file, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
		if err != nil {
			return accepted, fmt.Errorf("analytics: open %s: %w", day, err)
		}
		if _, err := file.Write(db.buf.Bytes()); err != nil {
			_ = file.Close()
			return accepted, fmt.Errorf("analytics: append %s: %w", day, err)
		}
		if f.sync {
			if err := file.Sync(); err != nil {
				_ = file.Close()
				return accepted, fmt.Errorf("analytics: sync %s: %w", day, err)
			}
		}
		if err := file.Close(); err != nil {
			return accepted, fmt.Errorf("analytics: close %s: %w", day, err)
		}
		for _, k := range db.keys {
			f.seen[k] = struct{}{}
		}
		accepted += db.count
	}
	if newestReceivedDay != "" && f.retain > 0 {
		f.expireLocked(newestReceivedDay)
	}
	return accepted, nil
}

func (f *FileSink) expireLocked(day string) {
	date, err := time.Parse(dayLayout, day)
	if err != nil {
		return
	}
	cutoff := date.AddDate(0, 0, -f.retain).Format(dayLayout)
	entries, err := os.ReadDir(f.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		d, ok := strings.CutSuffix(e.Name(), ".jsonl")
		if !ok {
			continue
		}
		if _, err := time.Parse(dayLayout, d); err != nil {
			continue
		}
		if d >= cutoff {
			continue
		}
		_ = os.Remove(filepath.Join(f.dir, e.Name()))
	}
}

// UpdateProfile upserts account's first-seen, last-seen and merged scalar properties and writes profiles.json atomically.
func (f *FileSink) UpdateProfile(ctx context.Context, account string, seenAt time.Time, props map[string]any) (AccountProfile, error) {
	if err := ctx.Err(); err != nil {
		return AccountProfile{}, err
	}
	if account == "" {
		return AccountProfile{}, ErrInvalidAccount
	}
	seenAt = seenAt.UTC()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return AccountProfile{}, errors.New("analytics: file sink closed")
	}
	prev, hadPrev := f.profiles[account]
	next := prev
	if !hadPrev {
		next = AccountProfile{
			Account:    account,
			FirstSeen:  seenAt,
			LastSeen:   seenAt,
			Properties: cloneScalarMap(props),
		}
	} else {
		if seenAt.Before(next.FirstSeen) {
			next.FirstSeen = seenAt
		}
		if seenAt.After(next.LastSeen) {
			next.LastSeen = seenAt
		}
		if len(props) > 0 {
			merged := cloneScalarMap(next.Properties)
			if merged == nil {
				merged = make(map[string]any, len(props))
			}
			maps.Copy(merged, props)
			next.Properties = merged
		}
	}
	f.profiles[account] = next
	if err := f.saveProfilesLocked(); err != nil {
		if hadPrev {
			f.profiles[account] = prev
		} else {
			delete(f.profiles, account)
		}
		return AccountProfile{}, err
	}
	return AccountProfile{
		Account:    next.Account,
		FirstSeen:  next.FirstSeen,
		LastSeen:   next.LastSeen,
		Properties: cloneScalarMap(next.Properties),
	}, nil
}

func (f *FileSink) saveProfilesLocked() error {
	data, err := encodeProfiles(f.profiles)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(f.dir, "profiles-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if f.sync {
		if err := tmp.Sync(); err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
			return err
		}
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, filepath.Join(f.dir, profilesFileName)); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// Profile returns account's stored AccountProfile, or ErrProfileNotFound.
func (f *FileSink) Profile(ctx context.Context, account string) (AccountProfile, error) {
	if err := ctx.Err(); err != nil {
		return AccountProfile{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.profiles[account]
	if !ok {
		return AccountProfile{}, ErrProfileNotFound
	}
	return AccountProfile{
		Account:    p.Account,
		FirstSeen:  p.FirstSeen,
		LastSeen:   p.LastSeen,
		Properties: cloneScalarMap(p.Properties),
	}, nil
}

// Close marks the FileSink closed. It is safe to call more than once.
func (f *FileSink) Close() error {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	return nil
}

// Days returns the sorted list of UTC calendar day names ("yyyy-mm-dd") present in dir.
func Days(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var days []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		d, ok := strings.CutSuffix(e.Name(), ".jsonl")
		if !ok {
			continue
		}
		if _, err := time.Parse(dayLayout, d); err != nil {
			continue
		}
		days = append(days, d)
	}
	slices.Sort(days)
	return days, nil
}

// ReadDay reads and strictly decodes every JSON Lines record from <dir>/<day>.jsonl.
func ReadDay(dir, day string) ([]Record, error) {
	if _, err := time.Parse(dayLayout, day); err != nil {
		return nil, fmt.Errorf("analytics: invalid day %q: %w", day, err)
	}
	file, err := os.Open(filepath.Join(dir, day+".jsonl"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	var records []Record
	sc := bufio.NewScanner(file)
	sc.Buffer(make([]byte, 0, 64<<10), 4<<20)
	lineNum := 0
	for sc.Scan() {
		lineNum++
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		rec, err := DecodeRecord(line)
		if err != nil {
			return nil, fmt.Errorf("analytics: %s.jsonl:%d: %w", day, lineNum, err)
		}
		records = append(records, rec)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return records, nil
}
