package datatable

import (
	"errors"
	"fmt"
	"reflect"
)

// ErrDanglingReference is the error a CellError wraps when a referenced key is
// missing from the candidate snapshot.
var ErrDanglingReference = errors.New("unknown referenced key")

func referenceType(typ reflect.Type) reflect.Type {
	if typ.Kind() == reflect.Slice {
		return typ.Elem()
	}
	return typ
}

func (source tableSource) checkReferences(snapshot *Snapshot) error {
	for _, field := range source.refs {
		target := snapshot.tables[field.ref].keys
		if target.field == nil {
			return fmt.Errorf("datatable: %q column %q references %q, which needs a registered primary key", source.name, field.name, field.ref)
		}
		if typ := referenceType(field.typ); typ != target.field.typ {
			return fmt.Errorf("datatable: %q column %q references %q with Go type %v, want %v", source.name, field.name, field.ref, typ, target.field.typ)
		}
		rows := reflect.ValueOf(snapshot.tables[source.name].rows)
		for row := range rows.Len() {
			value := rows.Index(row).FieldByIndex(field.index)
			if err := source.checkReference(row, field, value, target); err != nil {
				return err
			}
		}
	}
	return nil
}

func (source tableSource) checkReference(row int, field fieldBinding, value reflect.Value, target keyIndex) error {
	check := func(value reflect.Value) error {
		key := value.Interface()
		if _, ok := target.lookup(key); ok {
			return nil
		}
		return &CellError{
			File: source.path, Row: row + 1, Field: field.name, Value: fmt.Sprint(key),
			Err: fmt.Errorf("%w in table %q", ErrDanglingReference, field.ref),
		}
	}
	if value.Kind() != reflect.Slice {
		return check(value)
	}
	for i := range value.Len() {
		if err := check(value.Index(i)); err != nil {
			return err
		}
	}
	return nil
}
