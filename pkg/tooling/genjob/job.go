// Package genjob is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package genjob defines the durable, versioned record for an asset generation request.
package genjob

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"go.yaml.in/yaml/v3"
)

// Version is the job record schema version Parse reads and Encode writes.
const Version = 1

// State is the lifecycle state of a generation job.
type State string

// The lifecycle states a job record holds.
const (
	// StateQueued is a request accepted but not started.
	StateQueued State = "queued"
	// StateRunning is a request the generator is working on.
	StateRunning State = "running"
	// StateCompleted is a request whose candidates are stored beside job.yaml.
	StateCompleted State = "completed"
	// StateCancelled is a request the editor or the person cancelled.
	StateCancelled State = "cancelled"
	// StateFailed is a request that failed; Error says why.
	StateFailed State = "failed"
)

// Candidate records one validated output stored beside job.yaml.
type Candidate struct {
	FileName  string `yaml:"file"`
	MediaType string `yaml:"mediaType"`
	Bytes     int64  `yaml:"bytes"`
	SHA256    string `yaml:"sha256"`
}

// Job is the canonical record stored at .game/generated/<request-id>/job.yaml.
type Job struct {
	Version     int               `yaml:"version"`
	RequestID   string            `yaml:"requestId"`
	Generator   string            `yaml:"generator"`
	Tool        string            `yaml:"tool"`
	Kind        string            `yaml:"kind"`
	Target      string            `yaml:"target"`
	Parameters  map[string]string `yaml:"parameters,omitempty"`
	Fingerprint string            `yaml:"fingerprint"`
	State       State             `yaml:"state"`
	Phase       string            `yaml:"phase"`
	RemoteTask  string            `yaml:"remoteTask,omitempty"`
	Error       string            `yaml:"error,omitempty"`
	Candidates  []Candidate       `yaml:"candidates,omitempty"`
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// fixJob is the fix a job load error gets when no more specific one applies.
const fixJob = "write job.yaml as one version: 1 YAML mapping with the request, its state and its candidates, as genjob.Encode writes it"

// Parse decodes and validates one strict generation job YAML document, refusing unknown and duplicate fields and a second document. Its errors are *loaderr.Error values with the line and field at fault.
func Parse(data []byte) (*Job, error) {
	job, err := parse(data)
	if err != nil {
		return nil, loaderr.Locate(err, "", data, fixJob)
	}
	return job, nil
}

func parse(data []byte) (*Job, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, loaderr.Errorf("", fixJob, "genjob: empty document")
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	if root.Kind != yaml.DocumentNode || len(root.Content) != 1 || root.Content[0].Kind != yaml.MappingNode {
		return nil, loaderr.Errorf("", fixJob, "genjob: document must be a YAML mapping")
	}
	if err := duplicateKeys(root.Content[0]); err != nil {
		return nil, err
	}
	var job Job
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&job); err != nil {
		return nil, err
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return nil, err
		}
		return nil, &loaderr.Error{Line: extra.Line, Column: extra.Column, Problem: "genjob: trailing YAML document", Fix: "keep one YAML document in job.yaml"}
	}
	if err := Validate(&job); err != nil {
		return nil, err
	}
	return &job, nil
}

// Encode validates and writes deterministic two-space YAML.
func Encode(job *Job) ([]byte, error) {
	if err := Validate(job); err != nil {
		return nil, err
	}
	cp := *job
	if job.Parameters != nil {
		cp.Parameters = make(map[string]string, len(job.Parameters))
		keys := make([]string, 0, len(job.Parameters))
		for key := range job.Parameters {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			cp.Parameters[key] = job.Parameters[key]
		}
	}
	cp.Candidates = append([]Candidate(nil), job.Candidates...)
	sort.Slice(cp.Candidates, func(i, j int) bool { return cp.Candidates[i].FileName < cp.Candidates[j].FileName })
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&cp); err != nil {
		_ = enc.Close()
		return nil, fmt.Errorf("genjob: encode: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("genjob: encode: %w", err)
	}
	return out.Bytes(), nil
}

// Validate checks the version, lifecycle fields, identifiers and candidate metadata. Its errors are *loaderr.Error values naming the field at fault.
func Validate(job *Job) error {
	if job == nil {
		return loaderr.Errorf("", fixJob, "genjob: nil job")
	}
	if job.Version != Version {
		return loaderr.Errorf("version", fmt.Sprintf("set version: %d", Version), "genjob: unsupported version %d (want %d)", job.Version, Version)
	}
	if !idPattern.MatchString(job.RequestID) {
		return loaderr.Errorf("requestId", "use 1 to 128 ASCII letters, digits, '-' or '_'", "genjob: requestId %q must be 1..128 ASCII letters, digits, '-' or '_'", job.RequestID)
	}
	for _, f := range []struct{ name, value string }{{"generator", job.Generator}, {"tool", job.Tool}, {"kind", job.Kind}, {"target", job.Target}, {"fingerprint", job.Fingerprint}, {"phase", job.Phase}} {
		if strings.TrimSpace(f.value) == "" {
			return loaderr.Errorf(f.name, "set "+f.name, "genjob: %s is required", f.name)
		}
	}
	if !isSHA256(job.Fingerprint) {
		return loaderr.Errorf("fingerprint", "set fingerprint to 64 lowercase hexadecimal characters", "genjob: fingerprint must be 64 lowercase hexadecimal characters")
	}
	switch job.State {
	case StateQueued, StateRunning, StateCompleted, StateCancelled, StateFailed:
	default:
		return loaderr.Errorf("state", "set state to queued, running, completed, cancelled or failed", "genjob: invalid state %q", job.State)
	}
	for key := range job.Parameters {
		if strings.TrimSpace(key) == "" {
			return loaderr.Errorf("parameters", "give every parameter a name", "genjob: parameter keys must not be empty")
		}
	}
	seenFiles := make(map[string]struct{}, len(job.Candidates))
	for i, c := range job.Candidates {
		at := loaderr.Path("candidates", i)
		if strings.TrimSpace(c.FileName) == "" || strings.Contains(c.FileName, "/") || strings.Contains(c.FileName, "\\") || c.FileName == "." || c.FileName == ".." {
			return loaderr.Errorf(loaderr.Join(at, "file"), "name a file beside job.yaml, without a directory", "genjob: candidates[%d].file must be a file name", i)
		}
		key := strings.ToLower(c.FileName)
		if _, exists := seenFiles[key]; exists {
			return loaderr.Errorf(loaderr.Join(at, "file"), "give each candidate file a unique case-insensitive name", "genjob: duplicate candidate file %q", c.FileName)
		}
		seenFiles[key] = struct{}{}
		if strings.TrimSpace(c.MediaType) == "" {
			return loaderr.Errorf(loaderr.Join(at, "mediaType"), "set the candidate's media type, such as image/png", "genjob: candidates[%d].mediaType is required", i)
		}
		if c.Bytes < 0 {
			return loaderr.Errorf(loaderr.Join(at, "bytes"), "set bytes to the file's size", "genjob: candidates[%d].bytes must be non-negative", i)
		}
		if !isSHA256(c.SHA256) {
			return loaderr.Errorf(loaderr.Join(at, "sha256"), "set sha256 to the file's SHA-256 in lowercase hexadecimal", "genjob: candidates[%d].sha256 must be 64 lowercase hexadecimal characters", i)
		}
	}
	return nil
}

func isSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9') && !(r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}

func duplicateKeys(node *yaml.Node) error {
	if node == nil {
		return nil
	}
	if node.Kind == yaml.MappingNode {
		seen := map[string]bool{}
		for i := 0; i+1 < len(node.Content); i += 2 {
			key := node.Content[i].Value
			if seen[key] {
				return &loaderr.Error{Line: node.Content[i].Line, Column: node.Content[i].Column, Problem: fmt.Sprintf("genjob: duplicate field %q", key), Fix: "keep one of the duplicate fields"}
			}
			seen[key] = true
			if err := duplicateKeys(node.Content[i+1]); err != nil {
				return err
			}
		}
	} else {
		for _, child := range node.Content {
			if err := duplicateKeys(child); err != nil {
				return err
			}
		}
	}
	return nil
}
