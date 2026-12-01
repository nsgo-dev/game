package idle

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"go.yaml.in/yaml/v3"
)

// ErrInvalidState reports a MeterState or JobsState that fails validation or
// strict JSON/YAML decoding (such as an unsupported version, an unknown field,
// trailing data, a negative count or duration, a duplicate job ID, or a Seen
// high-water timestamp earlier than an anchor or job start).
var ErrInvalidState = errors.New("idle: invalid state")

// ErrInvalidJob reports invalid arguments to Jobs.Start (such as an empty ID,
// a negative duration, a zero timestamp, or a nil Jobs receiver).
var ErrInvalidJob = errors.New("idle: invalid job")

// ErrJobExists reports that Jobs.Start was called with an ID that already has
// an active (uncollected) job.
var ErrJobExists = errors.New("idle: job already exists")

// TimeSource supplies a wall-clock instant, such as a trusted server time from
// the game's backend, cx.WallTime in an NSGo app, or a fake clock in tests.
// Monotonic clock readings are stripped whenever idle reads from a TimeSource.
//
// *SyncedClock implements TimeSource directly; adapt plain functions such as
// cx.WallTime with TimeFunc.
type TimeSource interface {
	Now() time.Time
}

// TimeFunc adapts a func() time.Time (such as cx.WallTime or a test closure)
// to TimeSource.
type TimeFunc func() time.Time

// Now calls f, or returns the zero time when f is nil.
func (f TimeFunc) Now() time.Time {
	if f == nil {
		return time.Time{}
	}
	return f()
}

// SyncedClock turns a server timestamp synced against a local clock into a
// rewind-safe wall-clock TimeSource. It applies the synced offset to local
// readings and clamps to a Seen high-water mark so rewinding the device clock
// never moves time backwards.
//
// SyncedClock is not safe for concurrent use without external synchronization.
type SyncedClock struct {
	// Local supplies local wall-clock readings for Now. When nil, Now reads
	// time.Now.
	Local func() time.Time
	// Offset is the trusted server time minus the local time at the last Sync.
	Offset time.Duration
	// Seen is the latest UTC wall-clock timestamp returned so far.
	Seen time.Time

	synced bool
}

// Sync anchors the clock to serverNow observed at localNow, updating Offset and
// advancing Seen to at least serverNow. Monotonic readings are dropped. Zero
// timestamps are ignored.
func (c *SyncedClock) Sync(serverNow, localNow time.Time) {
	if c == nil || serverNow.IsZero() || localNow.IsZero() {
		return
	}
	server := normalizeTime(serverNow)
	local := localNow.Round(0)
	c.Offset = server.Sub(local)
	c.Seen = normalizeTime(c.Seen)
	if c.Seen.IsZero() || server.After(c.Seen) {
		c.Seen = server
	}
	c.synced = true
}

// Synced reports whether Sync has anchored this clock to a server time.
func (c *SyncedClock) Synced() bool {
	return c != nil && c.synced
}

// At converts localNow into a UTC wall-clock timestamp using Offset and clamps
// it to Seen so a rewound local clock never moves backwards. A zero localNow
// returns Seen (or the zero time when Seen is also zero).
func (c *SyncedClock) At(localNow time.Time) time.Time {
	if c == nil {
		return normalizeTime(localNow)
	}
	c.Seen = normalizeTime(c.Seen)
	if localNow.IsZero() {
		return c.Seen
	}
	t := localNow.Round(0).Add(c.Offset).UTC()
	if !c.Seen.IsZero() && t.Before(c.Seen) {
		return c.Seen
	}
	c.Seen = t
	return t
}

// Now reads Local (or time.Now when Local is nil) and returns At of that
// reading. *SyncedClock implements TimeSource directly and can be assigned to
// Meter.Clock and Jobs.Clock.
func (c *SyncedClock) Now() time.Time {
	var local time.Time
	if c != nil && c.Local != nil {
		local = c.Local()
	} else {
		local = time.Now()
	}
	return c.At(local)
}

// resolveNow returns now when non-zero, otherwise calls clock.Now() if non-nil,
// and drops any monotonic reading so wall-clock arithmetic matches saved times.
func resolveNow(now time.Time, clock TimeSource) time.Time {
	if now.IsZero() && clock != nil {
		now = clock.Now()
	}
	return now.Round(0)
}

// normalizeTime converts non-zero timestamps to UTC without a monotonic
// reading, keeping the zero time as zero.
func normalizeTime(t time.Time) time.Time {
	if t.IsZero() {
		return time.Time{}
	}
	return t.UTC().Round(0)
}

// decodeStrictJSON decodes a single JSON object into dst, refusing null,
// unknown fields and any trailing tokens.
func decodeStrictJSON(data []byte, dst any) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return fmt.Errorf("%w: expected JSON object", ErrInvalidState)
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidState, err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return fmt.Errorf("%w: trailing data", ErrInvalidState)
	}
	return nil
}

// decodeStrictYAMLNode decodes a single YAML mapping node into dst, refusing
// null and unknown fields.
func decodeStrictYAMLNode(n *yaml.Node, dst any) error {
	if n == nil || n.Tag == "!!null" {
		return fmt.Errorf("%w: expected YAML mapping", ErrInvalidState)
	}
	data, err := yaml.Marshal(n)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidState, err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidState, err)
	}
	return nil
}
