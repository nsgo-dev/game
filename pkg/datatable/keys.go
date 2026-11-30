package datatable

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// ErrDuplicateKey is the error a CellError wraps when two rows share a primary key.
var ErrDuplicateKey = errors.New("duplicate primary key")

const fixPrimaryKey = "give each row a distinct primary key"

type tableOptions struct {
	key bool
	ref string
}

func parseTableOptions(f reflect.StructField) (tableOptions, error) {
	var options tableOptions
	_, raw, hasOptions := strings.Cut(f.Tag.Get("table"), ",")
	if !hasOptions {
		return options, nil
	}
	for part := range strings.SplitSeq(raw, ",") {
		option := strings.TrimSpace(part)
		name, reference := strings.CutPrefix(option, "ref=")
		switch {
		case option == "key":
			if options.key {
				return options, errors.New("repeated key option")
			}
			if !keyType(f.Type) {
				return options, fmt.Errorf("primary key must be a string or integer, got %s", f.Type)
			}
			options.key = true
		case reference:
			if options.ref != "" || strings.TrimSpace(name) == "" {
				return options, errors.New("ref requires a single nonempty table name")
			}
			if !keyType(referenceType(f.Type)) {
				return options, fmt.Errorf("reference must be a string, integer, or slice of those, got %s", f.Type)
			}
			options.ref = strings.TrimSpace(name)
		default:
			return options, fmt.Errorf("unknown table tag options %q", option)
		}
	}
	return options, nil
}

func keyType(typ reflect.Type) bool {
	switch typ.Kind() {
	case reflect.String, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true
	default:
		return false
	}
}

type keyIndex struct {
	field *fieldBinding
	rows  map[any]int
}

func newKeyIndex(field *fieldBinding) keyIndex {
	if field == nil {
		return keyIndex{}
	}
	return keyIndex{field: field, rows: make(map[any]int)}
}

func (k keyIndex) add(filename string, row int, value reflect.Value) *CellError {
	if k.field == nil {
		return nil
	}
	return k.addKey(filename, row, value.FieldByIndex(k.field.index).Interface())
}

func (k keyIndex) addKey(filename string, row int, key any) *CellError {
	if first, exists := k.rows[key]; exists {
		return &CellError{
			File: filename, Row: row, Field: k.field.name, Value: fmt.Sprint(key),
			Err: fmt.Errorf("%w: first used on row %d", ErrDuplicateKey, first+1),
		}
	}
	k.rows[key] = row - 1
	return nil
}

func (k keyIndex) lookup(key any) (int, bool) {
	if k.field == nil || reflect.TypeOf(key) != k.field.typ {
		return 0, false
	}
	i, ok := k.rows[key]
	return i, ok
}

func indexRows[T any](field *fieldBinding, rows []T) keyIndex {
	index := newKeyIndex(field)
	if field != nil {
		for i := range rows {
			// The loaders already checked uniqueness.
			index.rows[reflect.ValueOf(&rows[i]).Elem().FieldByIndex(field.index).Interface()] = i
		}
	}
	return index
}
