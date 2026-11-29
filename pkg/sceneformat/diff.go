package sceneformat

import (
	"reflect"
)

// ObjectChangeKind identifies how an object changed between two scenes.
type ObjectChangeKind uint8

const (
	// ObjectAdded is an object only the second scene has.
	ObjectAdded ObjectChangeKind = iota
	// ObjectRemoved is an object only the first scene has.
	ObjectRemoved
	// ObjectChanged is an object both scenes have with different contents, its children included.
	ObjectChanged
)

// ObjectChange is a stable object-level scene diff entry.
type ObjectChange struct {
	// ID is the object's stable ID.
	ID string
	// Kind says whether the object was added, removed or changed.
	Kind ObjectChangeKind
	// Before is a copy of the object in the first scene, or nil when it was added.
	Before *ObjectDoc
	// After is a copy of the object in the second scene, or nil when it was removed.
	After *ObjectDoc
}

// DiffObjects compares the objects of two scenes by ID, nested children included, without modifying either. It returns the removed and changed objects in the first scene's document order, followed by the added objects in the second scene's document order, so the same two scenes always give the same list. A parent whose children changed is reported as changed too, because its Children differ. A nil scene has no objects.
func DiffObjects(before, after *SceneDoc) []ObjectChange {
	left, leftOrder := flattenObjects(before)
	right, rightOrder := flattenObjects(after)
	var out []ObjectChange
	for _, id := range leftOrder {
		obj := left[id]
		if next, ok := right[id]; !ok {
			copy := obj
			out = append(out, ObjectChange{ID: id, Kind: ObjectRemoved, Before: &copy})
		} else if !reflect.DeepEqual(obj, next) {
			b, a := obj, next
			out = append(out, ObjectChange{ID: id, Kind: ObjectChanged, Before: &b, After: &a})
		}
	}
	for _, id := range rightOrder {
		obj := right[id]
		if _, ok := left[id]; !ok {
			copy := obj
			out = append(out, ObjectChange{ID: id, Kind: ObjectAdded, After: &copy})
		}
	}
	return out
}

func flattenObjects(doc *SceneDoc) (map[string]ObjectDoc, []string) {
	out := map[string]ObjectDoc{}
	if doc == nil {
		return out, nil
	}
	var order []string
	for _, layer := range doc.Layers {
		WalkObjects(layer.Objects, func(o, _ *ObjectDoc) bool {
			if _, exists := out[o.ID]; !exists {
				order = append(order, o.ID)
			}
			out[o.ID] = *o
			return true
		})
	}
	return out, order
}

// SceneDiff groups scene changes by kind for callers that prefer categorized results.
type SceneDiff struct {
	// Added lists the objects only the new scene has, in its document order.
	Added []ObjectChange
	// Removed lists the objects only the old scene has, in its document order.
	Removed []ObjectChange
	// Changed lists the objects whose contents differ, in the old scene's document order.
	Changed []ObjectChange
}

// DiffScenes compares two scenes as DiffObjects does and groups the changes by kind, for hot-reload integrations that inspect a saved scene before applying it.
func DiffScenes(oldDoc, newDoc *SceneDoc) SceneDiff {
	var diff SceneDiff
	for _, change := range DiffObjects(oldDoc, newDoc) {
		switch change.Kind {
		case ObjectAdded:
			diff.Added = append(diff.Added, change)
		case ObjectRemoved:
			diff.Removed = append(diff.Removed, change)
		case ObjectChanged:
			diff.Changed = append(diff.Changed, change)
		}
	}
	return diff
}
