// Package agentdir discovers local coding-agent binaries without sending prompts.
package agentdir

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"go.yaml.in/yaml/v3"
)

// SignInState is whether a probed agent's command-line tool is signed in to its provider.
type SignInState string

const (
	SignIn    SignInState = "signed_in"
	SignedOut SignInState = "signed_out"
	Unknown   SignInState = "unknown"
)

// Model is one model an agent offers: its ID, the label to show and the reasoning-effort levels it accepts.
type Model struct {
	ID     string   `yaml:"id"`
	Label  string   `yaml:"label,omitempty"`
	Effort []string `yaml:"effort,omitempty"`
}

// Info describes one agent binary found on this machine: its name, path and version, whether it is signed in, the models it offers and when it was last checked.
type Info struct {
	Name    string      `yaml:"name"`
	Path    string      `yaml:"path"`
	Version string      `yaml:"version,omitempty"`
	SignIn  SignInState `yaml:"signIn"`
	Models  []Model     `yaml:"models,omitempty"`
	Checked time.Time   `yaml:"checked"`
}

var safe = regexp.MustCompile(`^[A-Za-z0-9._:/@+-]{1,128}$`)

// ValidateModelID reports an error unless v is a model ID safe to pass to an agent's command line: 1 to 128 letters, digits and the characters . _ : / @ + -.
func ValidateModelID(v string) error {
	if !safe.MatchString(v) {
		return fmt.Errorf("agentdir: invalid model id %q", v)
	}
	return nil
}

// Probe runs the binary at path with --version, waiting at most three seconds, and describes it under name. It never sends a prompt. A binary that fails returns an Info with an unknown sign-in state and the error.
func Probe(ctx context.Context, name, path string) (Info, error) {
	if path == "" {
		return Info{}, errors.New("agentdir: empty binary path")
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, path, "--version")
	out, err := cmd.Output()
	if err != nil {
		return Info{Name: name, Path: path, SignIn: Unknown}, err
	}
	return Info{Name: name, Path: path, Version: strings.TrimSpace(string(out)), SignIn: SignIn, Checked: time.Now()}, nil
}

// Cache is the editor's saved list of discovered agents, a YAML file whose version is 1.
type Cache struct {
	Version int    `yaml:"version"`
	Agents  []Info `yaml:"agents,omitempty"`
}

// EncodeCache writes c as YAML with two-space indentation, setting a zero Version to 1.
func EncodeCache(c Cache) ([]byte, error) {
	if c.Version == 0 {
		c.Version = 1
	}
	var b bytes.Buffer
	e := yaml.NewEncoder(&b)
	e.SetIndent(2)
	if err := e.Encode(c); err != nil {
		return nil, err
	}
	return b.Bytes(), e.Close()
}

// fixCache is the fix a cache load error gets when no more specific one applies.
const fixCache = "write the agent cache as version: 1 YAML with an agents list, or delete it so the editor probes the agents again"

// DecodeCache reads a cache from YAML, refusing unknown fields, a second document and any version but 1. Its errors are *loaderr.Error values with the line and field at fault.
func DecodeCache(data []byte) (Cache, error) {
	c, err := decodeCache(data)
	if err != nil {
		return Cache{}, loaderr.Locate(err, "", data, fixCache)
	}
	return c, nil
}

func decodeCache(data []byte) (Cache, error) {
	var c Cache
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if err := d.Decode(&c); err != nil {
		if errors.Is(err, io.EOF) {
			return Cache{}, loaderr.Errorf("", fixCache, "agentdir: empty cache")
		}
		return Cache{}, err
	}
	var extra yaml.Node
	if err := d.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return Cache{}, err
		}
		return Cache{}, &loaderr.Error{Line: extra.Line, Column: extra.Column, Problem: "agentdir: unexpected second YAML document", Fix: "keep one YAML document in the agent cache"}
	}
	if c.Version != 1 {
		return Cache{}, loaderr.Errorf("version", "set version: 1", "agentdir: unsupported cache version %d", c.Version)
	}
	return c, nil
}
