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

func primaryKeyOption(f reflect.StructField) (bool, error) {
	_, options, hasOptions := strings.Cut(f.Tag.Get("table"), ",")
	if !hasOptions {
		return false, nil
	}
	if strings.TrimSpace(options) != "key" {
		return false, fmt.Errorf("unknown table tag options %q", options)
	}
	switch f.Type.Kind() {
	case reflect.String, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true, nil
	default:
		return false, fmt.Errorf("primary key must be a string or integer, got %s", f.Type)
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
