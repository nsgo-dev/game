// Package tags is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package tags holds gameplay tags: dotted hierarchical names such as status.debuff.stun that abilities, AI, items and UI share as one vocabulary. A Registry declares the tags a game uses in a versioned YAML file read with Parse and written with Encode, a Container holds the tags an entity has with a reference count for each, and a Query matches a container against all, any and none lists.
package tags

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"go.yaml.in/yaml/v3"
)

// Version is the version of the tag registry file schema this package reads and writes.
const Version = 1

const (
	fixRegistry = "write the tag registry as version: 1 YAML with a tags list of names"
	fixVersion  = "set version: 1"
	fixName     = "write each tag once as dot-separated segments that start with a letter, such as status.debuff.stun"
)

var tagRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*(\.[A-Za-z][A-Za-z0-9_-]*)*$`)

// Definition declares one tag of a registry.
type Definition struct {
	// Name is the tag: dot-separated segments, each a letter followed by letters, digits, '_' or '-'. Each segment names a child of the tag before it.
	Name string `yaml:"name"`
	// Description, optional, says what the tag means.
	Description string `yaml:"description,omitempty"`
}

// Registry is the root of a versioned YAML tag registry file: the tags a game declares.
type Registry struct {
	// Version is the schema version; it must equal Version.
	Version int `yaml:"version"`
	// Tags are the declared tags, each name once. Encode writes them sorted by name.
	Tags []Definition `yaml:"tags"`
}

// Parse decodes a YAML tag registry and validates it. Unknown fields, trailing YAML documents, a missing or unsupported version and invalid or duplicate tag names are refused with a *loaderr.Error that names the line and a fix.
func Parse(data []byte) (*Registry, error) {
	r, err := parse(data)
	if err != nil {
		return nil, loaderr.Locate(err, "", data, fixRegistry)
	}
	return r, nil
}

func parse(data []byte) (*Registry, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, loaderr.Errorf("", fixRegistry, "tags: empty tag registry")
	}
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	var r Registry
	if err := d.Decode(&r); err != nil {
		return nil, fmt.Errorf("tags: decode: %w", err)
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, loaderr.Errorf("", "keep one YAML document in the tag registry; remove the trailing --- document", "tags: unexpected trailing YAML document")
		}
		return nil, fmt.Errorf("tags: decode: %w", err)
	}
	if err := validate(&r); err != nil {
		return nil, err
	}
	return &r, nil
}

// validate checks r's version and that each tag name is valid and given once.
func validate(r *Registry) error {
	if r == nil {
		return loaderr.Errorf("", fixRegistry, "tags: nil registry")
	}
	if r.Version != Version {
		return loaderr.Errorf("version", fixVersion, "tags: unsupported version %d (want %d)", r.Version, Version)
	}
	seen := make(map[string]bool, len(r.Tags))
	for i, t := range r.Tags {
		if !tagRE.MatchString(t.Name) || seen[t.Name] {
			return loaderr.Errorf(loaderr.Path("tags", i, "name"), fixName, "tags: invalid or duplicate %q", t.Name)
		}
		seen[t.Name] = true
	}
	return nil
}

// Encode validates r as Parse does and writes it as canonical YAML, two-space indented with the tags sorted by name, which Parse reads back unchanged.
func Encode(r *Registry) ([]byte, error) {
	if err := validate(r); err != nil {
		return nil, err
	}
	cp := *r
	cp.Tags = append([]Definition(nil), r.Tags...)
	sort.Slice(cp.Tags, func(i, j int) bool { return cp.Tags[i].Name < cp.Tags[j].Name })
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(cp); err != nil {
		_ = enc.Close()
		return nil, fmt.Errorf("tags: encode: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("tags: encode: %w", err)
	}
	return buf.Bytes(), nil
}

// Has reports whether r declares the tag name exactly. A nil registry declares none.
func (r *Registry) Has(name string) bool {
	if r == nil {
		return false
	}
	for _, t := range r.Tags {
		if t.Name == name {
			return true
		}
	}
	return false
}

// Container holds the tags one entity has, each with a reference count: the number of sources, such as effects or items, that added it.
type Container map[string]int

// Add adds one reference to the tag name. An invalid name is ignored.
func (c Container) Add(name string) {
	if tagRE.MatchString(name) {
		c[name]++
	}
}

// Remove removes one reference to the tag name, and the tag itself with its last reference.
func (c Container) Remove(name string) {
	if c[name] > 1 {
		c[name]--
	} else {
		delete(c, name)
	}
}

// HasExact reports whether c holds the tag name itself.
func (c Container) HasExact(name string) bool { return c[name] > 0 }

// Has reports whether c holds the tag name or a child of it: holding status.debuff.stun matches status.debuff and status, because a child tag implies its parents, while holding only status.debuff does not match status.debuff.stun.
func (c Container) Has(name string) bool {
	for t, n := range c {
		if n > 0 && (t == name || strings.HasPrefix(t, name+".")) {
			return true
		}
	}
	return false
}

// Query matches a Container against three lists of tags, each compared as Container.Has compares one.
type Query struct {
	// All are the tags the container must all have.
	All []string `yaml:"all,omitempty"`
	// Any are the tags the container must have at least one of; an empty list puts no condition.
	Any []string `yaml:"any,omitempty"`
	// None are the tags the container must have none of.
	None []string `yaml:"none,omitempty"`
}

// Match reports whether c has every tag of q.All, at least one of q.Any when it is not empty, and none of q.None.
func (q Query) Match(c Container) bool {
	for _, t := range q.All {
		if !c.Has(t) {
			return false
		}
	}
	if len(q.Any) > 0 {
		ok := false
		for _, t := range q.Any {
			if c.Has(t) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	for _, t := range q.None {
		if c.Has(t) {
			return false
		}
	}
	return true
}
