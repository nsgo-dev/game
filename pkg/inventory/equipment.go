package inventory

import (
	"errors"
	"fmt"
)

var (
	// ErrUnknownEquipSlot reports an equipment slot name the Equipment does not have.
	ErrUnknownEquipSlot = errors.New("inventory: unknown equipment slot")
	// ErrNotEquippable reports an item whose equipment kind does not match the slot's kind.
	ErrNotEquippable = errors.New("inventory: item does not fit equipment slot")
)

// EquipSlot is one named equipment slot.
type EquipSlot struct {
	// Name identifies the slot, such as "head" or "ring-left"; unique within an Equipment.
	Name string
	// Kind is the equipment kind the slot accepts, matched against ItemDef.Equip; several slots may share a kind.
	Kind string
}

// Equipment is a set of typed slots, each holding at most one item (with its optional per-stack data). The zero Equipment is not usable; create one with NewEquipment.
type Equipment struct {
	catalog *Catalog
	slots   []EquipSlot
	index   map[string]int
	items   []string
	data    []StackData
}

// NewEquipment returns empty equipment with the given slots, in order, holding items from catalog. Slot names must be unique and, like kinds, non-empty without whitespace or control characters.
func NewEquipment(catalog *Catalog, slots ...EquipSlot) (*Equipment, error) {
	if catalog == nil {
		return nil, errors.New("inventory: nil catalog")
	}
	e := &Equipment{
		catalog: catalog,
		slots:   append([]EquipSlot(nil), slots...),
		index:   make(map[string]int, len(slots)),
		items:   make([]string, len(slots)),
		data:    make([]StackData, len(slots)),
	}
	for i, s := range slots {
		if !validName(s.Name) {
			return nil, fmt.Errorf("inventory: equipment slot %d has invalid name %q", i, s.Name)
		}
		if !validName(s.Kind) {
			return nil, fmt.Errorf("inventory: equipment slot %q has invalid kind %q", s.Name, s.Kind)
		}
		if _, dup := e.index[s.Name]; dup {
			return nil, fmt.Errorf("inventory: duplicate equipment slot %q", s.Name)
		}
		e.index[s.Name] = i
	}
	return e, nil
}

// Catalog returns the catalog the equipment's items come from.
func (e *Equipment) Catalog() *Catalog { return e.catalog }

// Slots returns a copy of the equipment's slots in order.
func (e *Equipment) Slots() []EquipSlot {
	return append([]EquipSlot(nil), e.slots...)
}

// Equipped returns the item in slot, and false when slot is empty or unknown.
func (e *Equipment) Equipped(slot string) (string, bool) {
	i, ok := e.index[slot]
	if !ok || e.items[i] == "" {
		return "", false
	}
	return e.items[i], true
}

// EquippedStack returns a copy of the equipped item as a Stack (Count 1, including its per-stack Data), and false when slot is empty or unknown.
func (e *Equipment) EquippedStack(slot string) (Stack, bool) {
	i, ok := e.index[slot]
	if !ok || e.items[i] == "" {
		return Stack{}, false
	}
	return Stack{Item: e.items[i], Count: 1, Data: e.data[i].Clone()}, true
}

// SetData replaces the per-stack data of the item in equipment slot after validating it against the item's declared ItemDef.Data fields.
func (e *Equipment) SetData(slot string, data StackData) error {
	i, ok := e.index[slot]
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownEquipSlot, slot)
	}
	if e.items[i] == "" {
		return fmt.Errorf("%w: equipment slot %q", ErrEmptySlot, slot)
	}
	def, ok := e.catalog.def(e.items[i])
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownItem, e.items[i])
	}
	resolved, err := def.resolveData(data)
	if err != nil {
		return err
	}
	e.data[i] = resolved
	return nil
}

// SetDataField updates one declared per-stack data field on the item in equipment slot.
func (e *Equipment) SetDataField(slot, field string, value DataValue) error {
	i, ok := e.index[slot]
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownEquipSlot, slot)
	}
	if e.items[i] == "" {
		return fmt.Errorf("%w: equipment slot %q", ErrEmptySlot, slot)
	}
	def, ok := e.catalog.def(e.items[i])
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownItem, e.items[i])
	}
	next := e.data[i].Clone()
	if next == nil {
		next = make(StackData, 1)
	}
	next[field] = value
	resolved, err := def.resolveData(next)
	if err != nil {
		return err
	}
	e.data[i] = resolved
	return nil
}

// CanEquip reports whether item is in the catalog and fits slot's kind.
func (e *Equipment) CanEquip(slot, item string) bool {
	i, ok := e.index[slot]
	if !ok {
		return false
	}
	def, ok := e.catalog.def(item)
	return ok && def.Equip == e.slots[i].Kind
}

// Equip takes one item (with its per-stack data) from slot from of src and puts it in the equipment slot. An item already in the slot goes back to src with its data: into slot from when taking the item emptied it, otherwise wherever src.AddAllWithData would put it. It returns ErrNotEquippable when the item's kind does not match the slot, ErrFull when src has no room for the replaced item, and ErrCatalogMismatch when src uses a different catalog; on any error nothing changes. Equipping the same item with equal data that is already in the slot does nothing.
func (e *Equipment) Equip(slot string, src *Container, from int) error {
	i, ok := e.index[slot]
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownEquipSlot, slot)
	}
	if src == nil {
		return errors.New("inventory: nil source container")
	}
	if src.catalog != e.catalog {
		return ErrCatalogMismatch
	}
	if err := src.checkSlot(from); err != nil {
		return err
	}
	stack := src.slots[from]
	if stack.Empty() {
		return fmt.Errorf("%w: slot %d", ErrEmptySlot, from)
	}
	if !e.CanEquip(slot, stack.Item) {
		return fmt.Errorf("%w: %q in %q (kind %q)", ErrNotEquippable, stack.Item, slot, e.slots[i].Kind)
	}
	old := e.items[i]
	oldData := e.data[i]
	if old == stack.Item && oldData.Equal(stack.Data) {
		return nil
	}
	if old != "" && stack.Count > 1 && src.RoomWithData(old, oldData) < 1 {
		return fmt.Errorf("%w: no room to unequip %q", ErrFull, old)
	}
	taken, err := src.RemoveAt(from, 1)
	if err != nil {
		return err
	}
	e.items[i] = taken.Item
	e.data[i] = taken.Data
	if old == "" {
		return nil
	}
	if src.slots[from].Empty() {
		src.slots[from] = Stack{Item: old, Count: 1, Data: oldData}
		return nil
	}
	// The RoomWithData check above guarantees old fits; anything else would lose the unequipped item, so treat it as a broken invariant.
	if rem, err := src.AddWithData(old, 1, oldData); err != nil || rem != 0 {
		panic(fmt.Sprintf("inventory: Equip lost unequipped %q (remaining %d, err %v)", old, rem, err))
	}
	return nil
}

// Unequip moves the item in slot (with its per-stack data) into dst the way dst.AddAllWithData does. It returns ErrEmptySlot when slot holds nothing and ErrFull, leaving the item equipped, when dst has no room.
func (e *Equipment) Unequip(slot string, dst *Container) error {
	i, ok := e.index[slot]
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownEquipSlot, slot)
	}
	if dst == nil {
		return errors.New("inventory: nil destination container")
	}
	if dst.catalog != e.catalog {
		return ErrCatalogMismatch
	}
	if e.items[i] == "" {
		return fmt.Errorf("%w: equipment slot %q", ErrEmptySlot, slot)
	}
	if err := dst.AddAllWithData(e.items[i], 1, e.data[i]); err != nil {
		return err
	}
	e.items[i] = ""
	e.data[i] = nil
	return nil
}

// Clear empties every equipment slot.
func (e *Equipment) Clear() {
	clear(e.items)
	clear(e.data)
}

// EquipmentState is the equipped items in a form encoding/json writes deterministically, for storing in a save slot.
type EquipmentState struct {
	// Slots lists the occupied equipment slots in the Equipment's slot order.
	Slots []EquippedState `json:"slots"`
}

// EquippedState is one occupied equipment slot in an EquipmentState.
type EquippedState struct {
	// Slot is the equipment slot's name.
	Slot string `json:"slot"`
	// Item is the equipped item's ID.
	Item string `json:"item"`
	// Data holds optional per-stack instance fields declared on the item's ItemDef.
	Data StackData `json:"data,omitempty"`
}

// Snapshot returns the occupied slots in slot order.
func (e *Equipment) Snapshot() EquipmentState {
	st := EquipmentState{Slots: []EquippedState{}}
	for i, item := range e.items {
		if item != "" {
			st.Slots = append(st.Slots, EquippedState{Slot: e.slots[i].Name, Item: item, Data: e.data[i].Clone()})
		}
	}
	return st
}

// Restore replaces the equipped items with st after checking every entry: the slot must exist and be listed once, the item must be in the catalog and fit the slot's kind, and any per-stack data must be valid for the item's declared fields. On error the equipment is left unchanged. Use RestoreContent to apply the catalog's declared renames and retirements instead.
func (e *Equipment) Restore(st EquipmentState) error {
	items, data, err := e.prepareRestore(st)
	if err != nil {
		return err
	}
	e.items = items
	e.data = data
	return nil
}

func (e *Equipment) prepareRestore(st EquipmentState) ([]string, []StackData, error) {
	items := make([]string, len(e.slots))
	data := make([]StackData, len(e.slots))
	for _, s := range st.Slots {
		i, ok := e.index[s.Slot]
		if !ok {
			return nil, nil, fmt.Errorf("%w: %q", ErrUnknownEquipSlot, s.Slot)
		}
		if items[i] != "" {
			return nil, nil, fmt.Errorf("inventory: restore lists equipment slot %q twice", s.Slot)
		}
		def, ok := e.catalog.def(s.Item)
		if !ok {
			return nil, nil, fmt.Errorf("%w: %q in equipment slot %q", ErrUnknownItem, s.Item, s.Slot)
		}
		if !e.CanEquip(s.Slot, s.Item) {
			return nil, nil, fmt.Errorf("%w: %q in %q (kind %q)", ErrNotEquippable, s.Item, s.Slot, e.slots[i].Kind)
		}
		resolved, err := def.resolveData(s.Data)
		if err != nil {
			return nil, nil, fmt.Errorf("%w in equipment slot %q", err, s.Slot)
		}
		items[i] = s.Item
		data[i] = resolved
	}
	return items, data, nil
}

// RestoreMigrated restores an equipment snapshot while applying declared ID changes. A rename maps an old ID to a current ID. A retired ID is dropped. It returns the changes it applied.
func (e *Equipment) RestoreMigrated(st EquipmentState, renamed map[string]string, retired map[string]struct{}) (RestoreReport, error) {
	items, data, report, err := e.prepareMigrated(st, renamed, retired)
	if err != nil {
		return RestoreReport{}, err
	}
	e.items = items
	e.data = data
	return report, nil
}

// RestoreContent restores an equipment snapshot through the content updates its catalog declares, as RestoreMigrated does with the maps passed in, and returns the changes it applied so the game can grant the declared refunds or show a notice. Restore stays strict for games without a migration policy.
func (e *Equipment) RestoreContent(st EquipmentState) (RestoreReport, error) {
	return e.RestoreMigrated(st, e.catalog.rename, e.catalog.drops)
}

func (e *Equipment) prepareMigrated(st EquipmentState, renamed map[string]string, retired map[string]struct{}) ([]string, []StackData, RestoreReport, error) {
	var report RestoreReport
	migrated := EquipmentState{Slots: make([]EquippedState, 0, len(st.Slots))}
	for _, s := range st.Slots {
		item := s.Item
		seen := map[string]struct{}{}
		for renamed[item] != "" {
			if _, cycle := seen[item]; cycle {
				return nil, nil, RestoreReport{}, fmt.Errorf("inventory: rename cycle at %q", item)
			}
			seen[item] = struct{}{}
			item = renamed[item]
		}
		if _, drop := retired[item]; drop {
			report.Changes = append(report.Changes, RestoreChange{Slot: s.Slot, From: s.Item})
			continue
		}
		slotData := s.Data.Clone()
		if item != s.Item {
			report.Changes = append(report.Changes, RestoreChange{Slot: s.Slot, From: s.Item, To: item})
			if def, ok := e.catalog.def(item); ok {
				slotData = filterMigratedData(item, def.Data, slotData)
			}
		}
		migrated.Slots = append(migrated.Slots, EquippedState{Slot: s.Slot, Item: item, Data: slotData})
	}
	items, data, err := e.prepareRestore(migrated)
	if err != nil {
		return nil, nil, RestoreReport{}, err
	}
	return items, data, report, nil
}
