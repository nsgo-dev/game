package steamworks

import "slices"

var _ InputDriver = (*FakeDriver)(nil)

// fakeInputState is the Steam Input a [FakeDriver] simulates.
type fakeInputState struct {
	inited       bool
	initCalls    int
	shutdowns    int
	runFrames    int
	controllers  []uint64
	types        map[uint64]SteamInputType
	activeSet    map[uint64]string
	bindingPanel []uint64

	// Handles are 1-based indexes into these name lists, assigned on first lookup.
	setNames     []string
	digitalNames []string
	analogNames  []string

	digital map[uint64]map[string]bool
	analog  map[uint64]map[string][2]float32
	origins map[string][]int32
}

func fakeHandle(names *[]string, name string) uint64 {
	if name == "" {
		return 0
	}
	if i := slices.Index(*names, name); i >= 0 {
		return uint64(i + 1)
	}
	*names = append(*names, name)
	return uint64(len(*names))
}

func fakeName(names []string, h uint64) string {
	if h == 0 || h > uint64(len(names)) {
		return ""
	}
	return names[h-1]
}

// ConnectController adds a controller of kind t under handle to the simulated Steam Input.
func (f *FakeDriver) ConnectController(handle uint64, t SteamInputType) {
	f.mu.Lock()
	defer f.mu.Unlock()
	in := &f.input
	if !slices.Contains(in.controllers, handle) {
		in.controllers = append(in.controllers, handle)
	}
	if in.types == nil {
		in.types = make(map[uint64]SteamInputType)
	}
	in.types[handle] = t
}

// DisconnectController removes the controller under handle.
func (f *FakeDriver) DisconnectController(handle uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	in := &f.input
	in.controllers = slices.DeleteFunc(in.controllers, func(h uint64) bool { return h == handle })
	delete(in.types, handle)
	delete(in.activeSet, handle)
	delete(in.digital, handle)
	delete(in.analog, handle)
}

// SetDigitalAction holds or lets go of the digital action name on the controller under handle. Every action on a connected controller reads as active, whatever set is active.
func (f *FakeDriver) SetDigitalAction(handle uint64, name string, held bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	in := &f.input
	if in.digital == nil {
		in.digital = make(map[uint64]map[string]bool)
	}
	if in.digital[handle] == nil {
		in.digital[handle] = make(map[string]bool)
	}
	in.digital[handle][name] = held
}

// SetAnalogAction sets the analog action name on the controller under handle to (x, y), y positive up as Steam reports it.
func (f *FakeDriver) SetAnalogAction(handle uint64, name string, x, y float32) {
	f.mu.Lock()
	defer f.mu.Unlock()
	in := &f.input
	if in.analog == nil {
		in.analog = make(map[uint64]map[string][2]float32)
	}
	if in.analog[handle] == nil {
		in.analog[handle] = make(map[string][2]float32)
	}
	in.analog[handle][name] = [2]float32{x, y}
}

// SetActionOrigins sets the EInputActionOrigin values the action name is bound to.
func (f *FakeDriver) SetActionOrigins(name string, origins ...int32) {
	f.mu.Lock()
	defer f.mu.Unlock()
	in := &f.input
	if in.origins == nil {
		in.origins = make(map[string][]int32)
	}
	in.origins[name] = slices.Clone(origins)
}

// ActiveActionSet returns the name of the action set last activated on the controller under handle, or "" if none was.
func (f *FakeDriver) ActiveActionSet(handle uint64) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.input.activeSet[handle]
}

// SteamInputInitialized reports whether Steam Input is initialized and not yet shut down.
func (f *FakeDriver) SteamInputInitialized() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.input.inited
}

// BindingPanels returns the controller handles the binding panel was opened for, in order.
func (f *FakeDriver) BindingPanels() []uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.input.bindingPanel)
}

// InputInit implements [InputDriver]; it fails when SteamInputUnavailable is set.
func (f *FakeDriver) InputInit() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.input.initCalls++
	if f.SteamInputUnavailable {
		return false
	}
	f.input.inited = true
	return true
}

// InputShutdown implements [InputDriver].
func (f *FakeDriver) InputShutdown() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.input.shutdowns++
	f.input.inited = false
}

// InputRunFrame implements [InputDriver].
func (f *FakeDriver) InputRunFrame() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.input.runFrames++
}

// InputControllers implements [InputDriver].
func (f *FakeDriver) InputControllers() []uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.input.inited {
		return nil
	}
	return slices.Clone(f.input.controllers)
}

// InputType implements [InputDriver].
func (f *FakeDriver) InputType(controller uint64) SteamInputType {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.input.types[controller]
}

// InputActionSetHandle implements [InputDriver].
func (f *FakeDriver) InputActionSetHandle(name string) uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return fakeHandle(&f.input.setNames, name)
}

// InputActivateActionSet implements [InputDriver].
func (f *FakeDriver) InputActivateActionSet(controller, set uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	in := &f.input
	name := fakeName(in.setNames, set)
	if name == "" {
		return
	}
	if in.activeSet == nil {
		in.activeSet = make(map[uint64]string)
	}
	if controller == AllControllers {
		for _, h := range in.controllers {
			in.activeSet[h] = name
		}
		return
	}
	in.activeSet[controller] = name
}

// InputDigitalActionHandle implements [InputDriver].
func (f *FakeDriver) InputDigitalActionHandle(name string) uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return fakeHandle(&f.input.digitalNames, name)
}

// InputDigitalAction implements [InputDriver]; every known action on a connected controller is active.
func (f *FakeDriver) InputDigitalAction(controller, action uint64) (state, active bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	in := &f.input
	name := fakeName(in.digitalNames, action)
	if name == "" || !slices.Contains(in.controllers, controller) {
		return false, false
	}
	return in.digital[controller][name], true
}

// InputAnalogActionHandle implements [InputDriver].
func (f *FakeDriver) InputAnalogActionHandle(name string) uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return fakeHandle(&f.input.analogNames, name)
}

// InputAnalogAction implements [InputDriver].
func (f *FakeDriver) InputAnalogAction(controller, action uint64) (x, y float32, active bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	in := &f.input
	name := fakeName(in.analogNames, action)
	if name == "" || !slices.Contains(in.controllers, controller) {
		return 0, 0, false
	}
	v := in.analog[controller][name]
	return v[0], v[1], true
}

// InputDigitalActionOrigins implements [InputDriver].
func (f *FakeDriver) InputDigitalActionOrigins(controller, set, action uint64) []int32 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.input.origins[fakeName(f.input.digitalNames, action)])
}

// InputAnalogActionOrigins implements [InputDriver].
func (f *FakeDriver) InputAnalogActionOrigins(controller, set, action uint64) []int32 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.input.origins[fakeName(f.input.analogNames, action)])
}

// InputOriginName implements [InputDriver] from OriginNames.
func (f *FakeDriver) InputOriginName(origin int32) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.OriginNames[origin]
}

// InputOriginGlyph implements [InputDriver] from OriginGlyphs, keyed by origin; size is ignored.
func (f *FakeDriver) InputOriginGlyph(origin int32, size GlyphSize) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.OriginGlyphs[origin]
}

// InputShowBindingPanel implements [InputDriver]; it records the controller and succeeds for a connected one.
func (f *FakeDriver) InputShowBindingPanel(controller uint64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Contains(f.input.controllers, controller) {
		return false
	}
	f.input.bindingPanel = append(f.input.bindingPanel, controller)
	return true
}
