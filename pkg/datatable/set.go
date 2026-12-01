package datatable

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
)

// Snapshot holds the rows of a Set from one successful reload.
type Snapshot struct {
	version uint64
	tables  map[string]snapshotTable
}

type snapshotTable struct {
	rows any
	keys keyIndex
}

// Version returns the generation of the snapshot, or zero before a set has loaded.
func (s *Snapshot) Version() uint64 {
	if s == nil {
		return 0
	}
	return s.version
}

// Rows returns the shared slice for name, or nil if the table has a different
// row type or is absent. Treat the slice, its rows and any nested values as
// read-only. A later reload leaves the slice reachable through this snapshot.
func Rows[T any](s *Snapshot, name string) []T {
	if s == nil {
		return nil
	}
	rows, _ := s.tables[name].rows.([]T)
	return rows
}

// Lookup returns the indexed row from name in this generation. K must be
// the primary key column's Go type. Treat any nested row data as read-only.
func Lookup[T any, K comparable](s *Snapshot, name string, key K) (T, bool) {
	var zero T
	if s == nil {
		return zero, false
	}
	table := s.tables[name]
	rows, typed := table.rows.([]T)
	i, found := table.keys.lookup(key)
	if !typed || !found {
		return zero, false
	}
	return rows[i], true
}

// Set publishes named, typed tables together. Its zero value is an empty set.
// A Set must not be copied after first use.
type Set struct {
	mu       sync.Mutex
	sources  []tableSource
	validate func(*Snapshot) error
	current  atomic.Pointer[Snapshot]
}

type tableSource struct {
	name string
	path string
	refs []refFieldSpec
	load func() (snapshotTable, error)
}

// NewSet creates an empty set. If validate is given, it checks a candidate
// snapshot before publication. It can read both the candidate and Current,
// but must not register tables or call Reload on the same set.
func NewSet(validate func(*Snapshot) error) *Set {
	return &Set{validate: validate}
}

// RegisterTable adds a file and its row type under name for the next Reload.
func RegisterTable[T any](s *Set, name, path string) error {
	if name == "" {
		return errors.New("datatable: a table requires a name")
	}
	plan, err := buildStructPlan(reflect.TypeFor[T]())
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.ContainsFunc(s.sources, func(source tableSource) bool { return source.name == name }) {
		return fmt.Errorf("datatable: table %q is already registered", name)
	}
	s.sources = append(s.sources, tableSource{
		name: name,
		path: path,
		refs: collectTypeRefs(reflect.TypeFor[T]()),
		load: func() (snapshotTable, error) {
			rows, err := LoadFile[T](path)
			if err != nil {
				return snapshotTable{}, err
			}
			return snapshotTable{rows: rows[:len(rows):len(rows)], keys: indexRows(plan.key, rows)}, nil
		},
	})
	return nil
}

// Current reads the last successful publication, or nil before the first.
func (s *Set) Current() *Snapshot { return s.current.Load() }

// Reload reads all registered tables, checks their references and optional
// validation function, and publishes them at the next version. Any error leaves
// Current unchanged.
func (s *Set) Reload() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := &Snapshot{
		version: s.Current().Version() + 1,
		tables:  make(map[string]snapshotTable, len(s.sources)),
	}
	for _, source := range s.sources {
		rows, err := source.load()
		if err != nil {
			return fmt.Errorf("datatable: load %q: %w", source.name, err)
		}
		next.tables[source.name] = rows
	}
	for _, source := range s.sources {
		if err := source.checkReferences(next); err != nil {
			return err
		}
	}
	if s.validate != nil {
		if err := s.validate(next); err != nil {
			return fmt.Errorf("datatable: validate set: %w", err)
		}
	}
	s.current.Store(next)
	return nil
}
