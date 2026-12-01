// Package mergegame is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package mergegame defines the small, deterministic data contract used by
// merge-game templates. A chain lists ordered tiers and their sell values.
package mergegame

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"go.yaml.in/yaml/v3"
)

// FormatVersion is the current merge-chain YAML schema version.
const FormatVersion = 1

// Document is a versioned collection of merge chains.
type Document struct {
	// Version is the format version and must be FormatVersion.
	Version int `yaml:"version"`
	// Chains lists at least one chain, each with a unique ID.
	Chains []Chain `yaml:"chains"`
}

// Chain describes the ordered tiers in one progression path.
type Chain struct {
	// ID is the chain's non-empty identifier without surrounding spaces, unique within the document.
	ID string `yaml:"id"`
	// Tiers lists at least two tiers from lowest to highest, each with an ID unique within the chain.
	Tiers []Tier `yaml:"tiers"`
}

// Tier is one merge progression level and its value.
type Tier struct {
	// ID is the tier's non-empty identifier without surrounding spaces.
	ID string `yaml:"id"`
	// Value is the tier's non-negative sell value.
	Value int `yaml:"value"`
}

// Parse decodes and validates one canonical merge-chain YAML document.
func Parse(data []byte) (Document, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return Document{}, loaderr.Errorf("", "write a versioned merge chains document", "mergegame: empty document")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var d Document
	if err := dec.Decode(&d); err != nil {
		return Document{}, loaderr.Locate(fmt.Errorf("mergegame: decode: %w", err), "", data, "fix the merge chains YAML")
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return Document{}, errors.New("mergegame: expected one YAML document")
	}
	if err := d.Validate(); err != nil {
		return Document{}, err
	}
	return d, nil
}

// Validate reports whether d has a supported version and unique valid chains and tiers.
func (d Document) Validate() error {
	if d.Version != FormatVersion {
		return fmt.Errorf("mergegame: unsupported version %d, want %d", d.Version, FormatVersion)
	}
	if len(d.Chains) == 0 {
		return errors.New("mergegame: at least one chain is required")
	}
	seen := map[string]bool{}
	for ci, c := range d.Chains {
		if c.ID == "" || strings.TrimSpace(c.ID) != c.ID {
			return fmt.Errorf("mergegame: chains[%d].id must be non-empty and trimmed", ci)
		}
		if seen[c.ID] {
			return fmt.Errorf("mergegame: duplicate chain %q", c.ID)
		}
		seen[c.ID] = true
		if len(c.Tiers) < 2 {
			return fmt.Errorf("mergegame: chain %q needs at least two tiers", c.ID)
		}
		tierSeen := map[string]bool{}
		for ti, t := range c.Tiers {
			if t.ID == "" || strings.TrimSpace(t.ID) != t.ID {
				return fmt.Errorf("mergegame: chain %q tier %d has an invalid id", c.ID, ti)
			}
			if tierSeen[t.ID] {
				return fmt.Errorf("mergegame: chain %q repeats tier %q", c.ID, t.ID)
			}
			tierSeen[t.ID] = true
			if t.Value < 0 {
				return fmt.Errorf("mergegame: chain %q tier %q has negative value", c.ID, t.ID)
			}
		}
	}
	return nil
}

// Encode validates d and writes its deterministic YAML representation.
func Encode(d Document) ([]byte, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(d); err != nil {
		_ = enc.Close()
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Next returns the tier immediately after tierID in chainID. It reports false
// when the tier is the chain's final tier or either ID is unknown.
func (d Document) Next(chainID, tierID string) (Tier, bool) {
	for _, c := range d.Chains {
		if c.ID == chainID {
			for i, t := range c.Tiers {
				if t.ID == tierID && i+1 < len(c.Tiers) {
					return c.Tiers[i+1], true
				}
			}
		}
	}
	return Tier{}, false
}

// ChainIDs returns chain IDs in document order.
func (d Document) ChainIDs() []string {
	out := make([]string, len(d.Chains))
	for i, c := range d.Chains {
		out[i] = c.ID
	}
	return out
}

// SortedChainIDs returns a stable alphabetical copy of chain IDs.
func (d Document) SortedChainIDs() []string { out := d.ChainIDs(); slices.Sort(out); return out }
