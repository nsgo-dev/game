package entities

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

type anyResource interface {
	key() typeKey
}

type resourceSlot[T any] struct {
	value T
}

func (r *resourceSlot[T]) key() typeKey { return typeKeyOf[T]() }

type resourceCodec struct {
	name   string
	key    typeKey
	encode func(w *World) (json.RawMessage, bool, error)
	decode func(w *World, raw json.RawMessage) error
}

// SetResource stores or replaces the world-level resource of type T on w.
//
// Each Go type T has at most one value per World. Resources survive World.Clear
// and are cleared by World.Reset and World.Dispose. Calling SetResource on a nil
// or disposed World is a no-op.
func SetResource[T any](w *World, v T) {
	if w == nil || w.forbidParallelMutation("SetResource") || w.disposed {
		return
	}
	k := typeKeyOf[T]()
	if w.resources != nil {
		if slot, ok := w.resources[k]; ok {
			slot.(*resourceSlot[T]).value = v
			return
		}
	} else {
		w.resources = make(map[typeKey]anyResource)
	}
	w.resources[k] = &resourceSlot[T]{value: v}
}

// Resource returns a pointer to the world-level resource of type T on w and true,
// or (nil, false) if no resource of type T is set or w is nil or disposed.
//
// Mutations through the returned pointer update the stored resource in place.
// The pointer remains valid until the resource is removed or the world is reset,
// restored or disposed.
func Resource[T any](w *World) (*T, bool) {
	if w == nil || w.disposed || w.resources == nil {
		return nil, false
	}
	slot, ok := w.resources[typeKeyOf[T]()]
	if !ok {
		return nil, false
	}
	return &slot.(*resourceSlot[T]).value, true
}

// RemoveResource deletes the world-level resource of type T from w if present.
// It is a no-op if w is nil, disposed, or does not hold a resource of type T.
func RemoveResource[T any](w *World) {
	if w == nil || w.forbidParallelMutation("RemoveResource") || w.disposed || w.resources == nil {
		return
	}
	delete(w.resources, typeKeyOf[T]())
}

// RegisterResourceCodec registers a JSON codec for world resource type T under name on w.
//
// Only resource types with a registered codec are written to WorldSnapshot.Resources.
// Registering an empty or whitespace-only name returns ErrEmptyCodecName; registering
// the same name or the same Go type T twice returns ErrDuplicateCodec.
func RegisterResourceCodec[T any](w *World, name string) error {
	if w == nil {
		return errors.New("entities: nil world")
	}
	if w.forbidParallelMutation("RegisterResourceCodec") {
		return ErrParallelMutation
	}
	if w.disposed {
		return ErrWorldDisposed
	}
	if strings.TrimSpace(name) == "" {
		return ErrEmptyCodecName
	}
	k := typeKeyOf[T]()
	if _, exists := w.resourceCodecs[name]; exists {
		return fmt.Errorf("entities: resource codec %q: %w", name, ErrDuplicateCodec)
	}
	if prev, exists := w.resourceCodecByKey[k]; exists {
		return fmt.Errorf("entities: resource already registered as %q: %w", prev, ErrDuplicateCodec)
	}
	if w.resourceCodecs == nil {
		w.resourceCodecs = make(map[string]resourceCodec)
		w.resourceCodecByKey = make(map[typeKey]string)
	}
	w.resourceCodecs[name] = resourceCodec{
		name: name,
		key:  k,
		encode: func(w *World) (json.RawMessage, bool, error) {
			v, ok := Resource[T](w)
			if !ok {
				return nil, false, nil
			}
			data, err := json.Marshal(*v)
			if err != nil {
				return nil, false, err
			}
			return json.RawMessage(data), true, nil
		},
		decode: func(w *World, raw json.RawMessage) error {
			trimmed := bytes.TrimSpace(raw)
			if len(trimmed) == 0 {
				return errors.New("empty JSON value")
			}
			var v T
			if bytes.Equal(trimmed, []byte("null")) {
				zeroJSON, err := json.Marshal(v)
				if err != nil || !bytes.Equal(bytes.TrimSpace(zeroJSON), []byte("null")) {
					return errors.New("cannot decode null into non-nullable resource")
				}
			}
			if err := json.Unmarshal(trimmed, &v); err != nil {
				return err
			}
			if _, err := json.Marshal(v); err != nil {
				return fmt.Errorf("decoded value cannot be encoded: %w", err)
			}
			SetResource[T](w, v)
			return nil
		},
	}
	w.resourceCodecByKey[k] = name
	w.resourceCodecOrder = append(w.resourceCodecOrder, name)
	slices.Sort(w.resourceCodecOrder)
	return nil
}
