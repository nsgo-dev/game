package analytics

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

// RecordVersion is the schema version written as "v" on each collector JSON Lines record.
const RecordVersion = 1

// Source values identify whether an event arrived from a game client or server code.
const (
	SourceClient = "client"
	SourceServer = "server"
)

// Derived session lifecycle event names produced from session IDs.
const (
	EventSessionStart = "session_start"
	EventSessionEnd   = "session_end"
)

// timeLayout formats timestamps deterministically in UTC RFC 3339 with milliseconds.
const timeLayout = "2006-01-02T15:04:05.000Z"

// dayLayout formats UTC calendar days for daily JSON Lines filenames.
const dayLayout = "2006-01-02"

// Event is one analytics event emitted by a game client or server.
type Event struct {
	// Name identifies the event kind (for example "level_complete").
	Name string `json:"name"`
	// Properties holds optional JSON-scalar attributes for the event.
	Properties map[string]any `json:"properties,omitempty"`
	// Time is when the event occurred.
	Time time.Time `json:"time"`
	// Install is a random per-install identifier rotated when consent is revoked.
	Install string `json:"install,omitempty"`
	// Session identifies the active play session, rotated after SessionTimeout in the background.
	Session string `json:"session,omitempty"`
	// Seq is a monotonically increasing sequence number per Install used with Install for idempotent deduplication.
	Seq uint64 `json:"seq,omitempty"`
	// AppVersion is the semantic or build version of the game client.
	AppVersion string `json:"app_version,omitempty"`
	// Platform identifies the client operating system or runtime (for example "ios", "android", "web").
	Platform string `json:"platform,omitempty"`
	// Locale is the player's BCP-47 locale tag (for example "en-US", "zh-CN").
	Locale string `json:"locale,omitempty"`
}

// Record is one validated analytics event persisted by a Sink.
type Record struct {
	// V is the record schema version (RecordVersion).
	V int `json:"v"`
	// ReceivedAt is when the collector accepted the event.
	ReceivedAt time.Time `json:"received_at"`
	// Account is the verified account ID when authenticated, or empty for anonymous events.
	Account string `json:"account,omitempty"`
	// Source is SourceClient or SourceServer.
	Source string `json:"source,omitempty"`
	Event
}

// AccountProfile stores per-account first-seen and last-seen timestamps alongside custom scalar properties for audience targeting.
type AccountProfile struct {
	// Account is the player's account ID.
	Account string `json:"account"`
	// FirstSeen is the earliest UTC timestamp observed for this account.
	FirstSeen time.Time `json:"first_seen"`
	// LastSeen is the most recent UTC timestamp observed for this account.
	LastSeen time.Time `json:"last_seen"`
	// Properties holds merged per-account custom scalar attributes.
	Properties map[string]any `json:"properties,omitempty"`
}

// recordLine is the deterministic on-disk JSON Lines layout for Record.
type recordLine struct {
	V          int            `json:"v"`
	ReceivedAt string         `json:"received_at"`
	Time       string         `json:"time"`
	Name       string         `json:"name"`
	Account    string         `json:"account,omitempty"`
	Source     string         `json:"source,omitempty"`
	Install    string         `json:"install,omitempty"`
	Session    string         `json:"session,omitempty"`
	Seq        uint64         `json:"seq,omitempty"`
	AppVersion string         `json:"app_version,omitempty"`
	Platform   string         `json:"platform,omitempty"`
	Locale     string         `json:"locale,omitempty"`
	Properties map[string]any `json:"properties,omitempty"`
}

// EncodeRecord encodes r as one deterministic JSON line (without trailing newline).
func EncodeRecord(r Record) ([]byte, error) {
	if r.V == 0 {
		r.V = RecordVersion
	}
	line := recordLine{
		V:          r.V,
		ReceivedAt: r.ReceivedAt.UTC().Format(timeLayout),
		Time:       r.Time.UTC().Format(timeLayout),
		Name:       r.Name,
		Account:    r.Account,
		Source:     r.Source,
		Install:    r.Install,
		Session:    r.Session,
		Seq:        r.Seq,
		AppVersion: r.AppVersion,
		Platform:   r.Platform,
		Locale:     r.Locale,
		Properties: r.Properties,
	}
	return json.Marshal(line)
}

// DecodeRecord strictly decodes one JSON line written by EncodeRecord.
func DecodeRecord(data []byte) (Record, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	var line recordLine
	if err := dec.Decode(&line); err != nil {
		return Record{}, fmt.Errorf("analytics: decode record: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return Record{}, errors.New("analytics: trailing data in record line")
	}
	if line.V != RecordVersion {
		return Record{}, fmt.Errorf("analytics: unsupported record version %d", line.V)
	}
	receivedAt, err := time.Parse(time.RFC3339Nano, line.ReceivedAt)
	if err != nil {
		return Record{}, fmt.Errorf("analytics: invalid received_at %q: %w", line.ReceivedAt, err)
	}
	evTime, err := time.Parse(time.RFC3339Nano, line.Time)
	if err != nil {
		return Record{}, fmt.Errorf("analytics: invalid time %q: %w", line.Time, err)
	}
	return Record{
		V:          line.V,
		ReceivedAt: receivedAt.UTC(),
		Account:    line.Account,
		Source:     line.Source,
		Event: Event{
			Name:       line.Name,
			Properties: normalizeNumbers(line.Properties),
			Time:       evTime.UTC(),
			Install:    line.Install,
			Session:    line.Session,
			Seq:        line.Seq,
			AppVersion: line.AppVersion,
			Platform:   line.Platform,
			Locale:     line.Locale,
		},
	}, nil
}

// DecodeEvent strictly decodes one client Event JSON line.
func DecodeEvent(data []byte) (Event, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	var ev Event
	if err := dec.Decode(&ev); err != nil {
		return Event{}, fmt.Errorf("analytics: decode event: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return Event{}, errors.New("analytics: trailing data in event line")
	}
	ev.Properties = normalizeNumbers(ev.Properties)
	return ev, nil
}

func normalizeNumbers(props map[string]any) map[string]any {
	if len(props) == 0 {
		return nil
	}
	out := make(map[string]any, len(props))
	for k, v := range props {
		if n, ok := v.(json.Number); ok {
			if i, err := n.Int64(); err == nil {
				out[k] = i
				continue
			}
			if f, err := n.Float64(); err == nil {
				out[k] = f
				continue
			}
		}
		out[k] = v
	}
	return out
}

func cloneScalarMap(src map[string]any) map[string]any {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
