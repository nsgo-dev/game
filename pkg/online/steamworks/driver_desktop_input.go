//go:build (darwin && !ios) || (linux && !android) || windows

package steamworks

import (
	"runtime"
)

// steamInputMaxCount is STEAM_INPUT_MAX_COUNT, the size of the array ISteamInput::GetConnectedControllers fills.
const steamInputMaxCount = 16

// steamInputMaxOrigins is STEAM_INPUT_MAX_ORIGINS, the size of the array ISteamInput::Get*ActionOrigins fills.
const steamInputMaxOrigins = 8

var steamInputAccessors = []string{
	"SteamAPI_SteamInput_v006",
	"SteamAPI_SteamInput_v005",
	"SteamAPI_SteamInput_v002",
	"SteamAPI_SteamInput_v001",
}

// inputDigitalActionData mirrors InputDigitalActionData_t, which ISteamInput::GetDigitalActionData returns by value.
type inputDigitalActionData struct {
	State  bool
	Active bool
}

// inputAnalogActionData mirrors InputAnalogActionData_t (EInputSourceMode eMode; float x, y; bool bActive), which ISteamInput::GetAnalogActionData returns by value. Its fields fall on their natural offsets whether the header packs it to 1 byte or not, and the Go struct's trailing padding only makes the buffer purego returns it through larger.
type inputAnalogActionData struct {
	Mode   int32
	X      float32
	Y      float32
	Active bool
}

// desktopInput holds the ISteamInput flat API bound from the Steamworks library.
type desktopInput struct {
	inited bool

	get                      func() uintptr
	init                     func(self uintptr, explicitlyCallRunFrame bool) bool
	shutdown                 func(self uintptr) bool
	runFrame                 func(self uintptr, reserved bool)
	getConnectedControllers  func(self uintptr, out *uint64) int32
	getInputTypeForHandle    func(self uintptr, controller uint64) int32
	getActionSetHandle       func(self uintptr, name *byte) uint64
	activateActionSet        func(self uintptr, controller, set uint64)
	getDigitalActionHandle   func(self uintptr, name *byte) uint64
	getDigitalActionData     func(self uintptr, controller, action uint64) inputDigitalActionData
	getDigitalActionOrigins  func(self uintptr, controller, set, action uint64, out *int32) int32
	getAnalogActionHandle    func(self uintptr, name *byte) uint64
	getAnalogActionData      func(self uintptr, controller, action uint64) inputAnalogActionData
	getAnalogActionOrigins   func(self uintptr, controller, set, action uint64, out *int32) int32
	getStringForActionOrigin func(self uintptr, origin int32) *byte
	getGlyphPNGForOrigin     func(self uintptr, origin int32, size int32, flags uint32) *byte
	showBindingPanel         func(self uintptr, controller uint64) bool
}

func (d *desktopDriver) bindInputSymbols() {
	in := &d.steamInput
	d.bindOptional(&in.get, steamInputAccessors...)
	d.bindOptional(&in.init, "SteamAPI_ISteamInput_Init")
	d.bindOptional(&in.shutdown, "SteamAPI_ISteamInput_Shutdown")
	d.bindOptional(&in.runFrame, "SteamAPI_ISteamInput_RunFrame")
	d.bindOptional(&in.getConnectedControllers, "SteamAPI_ISteamInput_GetConnectedControllers")
	d.bindOptional(&in.getInputTypeForHandle, "SteamAPI_ISteamInput_GetInputTypeForHandle")
	d.bindOptional(&in.getActionSetHandle, "SteamAPI_ISteamInput_GetActionSetHandle")
	d.bindOptional(&in.activateActionSet, "SteamAPI_ISteamInput_ActivateActionSet")
	d.bindOptional(&in.getDigitalActionHandle, "SteamAPI_ISteamInput_GetDigitalActionHandle")
	d.bindOptional(&in.getDigitalActionData, "SteamAPI_ISteamInput_GetDigitalActionData")
	d.bindOptional(&in.getDigitalActionOrigins, "SteamAPI_ISteamInput_GetDigitalActionOrigins")
	d.bindOptional(&in.getAnalogActionHandle, "SteamAPI_ISteamInput_GetAnalogActionHandle")
	d.bindOptional(&in.getAnalogActionData, "SteamAPI_ISteamInput_GetAnalogActionData")
	d.bindOptional(&in.getAnalogActionOrigins, "SteamAPI_ISteamInput_GetAnalogActionOrigins")
	d.bindOptional(&in.getStringForActionOrigin, "SteamAPI_ISteamInput_GetStringForActionOrigin")
	d.bindOptional(&in.getGlyphPNGForOrigin, "SteamAPI_ISteamInput_GetGlyphPNGForActionOrigin")
	d.bindOptional(&in.showBindingPanel, "SteamAPI_ISteamInput_ShowBindingPanel")
}

var _ InputDriver = (*desktopDriver)(nil)

// inputPtr returns the ISteamInput interface pointer, or 0 when the library has none or Steam is not initialized.
func (d *desktopDriver) inputPtr() uintptr {
	if !d.initialized || d.steamInput.get == nil {
		return 0
	}
	return d.steamInput.get()
}

func (d *desktopDriver) InputInit() bool {
	in := &d.steamInput
	if in.init == nil || in.runFrame == nil || in.getConnectedControllers == nil {
		return false
	}
	self := d.inputPtr()
	if self == 0 {
		return false
	}
	if in.inited {
		return true
	}
	in.inited = in.init(self, true)
	return in.inited
}

func (d *desktopDriver) InputShutdown() {
	in := &d.steamInput
	if !in.inited {
		return
	}
	in.inited = false
	if self := d.inputPtr(); self != 0 && in.shutdown != nil {
		in.shutdown(self)
	}
}

func (d *desktopDriver) InputRunFrame() {
	if !d.steamInput.inited {
		return
	}
	if self := d.inputPtr(); self != 0 {
		d.steamInput.runFrame(self, true)
	}
}

func (d *desktopDriver) InputControllers() []uint64 {
	if !d.steamInput.inited {
		return nil
	}
	self := d.inputPtr()
	if self == 0 {
		return nil
	}
	var handles [steamInputMaxCount]uint64
	n := d.steamInput.getConnectedControllers(self, &handles[0])
	runtime.KeepAlive(&handles)
	if n <= 0 {
		return nil
	}
	return append([]uint64(nil), handles[:min(int(n), steamInputMaxCount)]...)
}

func (d *desktopDriver) InputType(controller uint64) SteamInputType {
	self := d.inputPtr()
	if self == 0 || !d.steamInput.inited || d.steamInput.getInputTypeForHandle == nil {
		return SteamInputUnknown
	}
	return SteamInputType(d.steamInput.getInputTypeForHandle(self, controller))
}

func (d *desktopDriver) inputHandle(fn func(self uintptr, name *byte) uint64, name string) uint64 {
	self := d.inputPtr()
	if self == 0 || !d.steamInput.inited || fn == nil || name == "" {
		return 0
	}
	c := cBytes(name)
	h := fn(self, &c[0])
	runtime.KeepAlive(c)
	return h
}

func (d *desktopDriver) InputActionSetHandle(name string) uint64 {
	return d.inputHandle(d.steamInput.getActionSetHandle, name)
}

func (d *desktopDriver) InputActivateActionSet(controller, set uint64) {
	self := d.inputPtr()
	if self == 0 || !d.steamInput.inited || d.steamInput.activateActionSet == nil {
		return
	}
	d.steamInput.activateActionSet(self, controller, set)
}

func (d *desktopDriver) InputDigitalActionHandle(name string) uint64 {
	return d.inputHandle(d.steamInput.getDigitalActionHandle, name)
}

func (d *desktopDriver) InputDigitalAction(controller, action uint64) (state, active bool) {
	self := d.inputPtr()
	if self == 0 || !d.steamInput.inited || d.steamInput.getDigitalActionData == nil {
		return false, false
	}
	data := d.steamInput.getDigitalActionData(self, controller, action)
	return data.State, data.Active
}

func (d *desktopDriver) InputAnalogActionHandle(name string) uint64 {
	return d.inputHandle(d.steamInput.getAnalogActionHandle, name)
}

func (d *desktopDriver) InputAnalogAction(controller, action uint64) (x, y float32, active bool) {
	self := d.inputPtr()
	if self == 0 || !d.steamInput.inited || d.steamInput.getAnalogActionData == nil {
		return 0, 0, false
	}
	data := d.steamInput.getAnalogActionData(self, controller, action)
	return data.X, data.Y, data.Active
}

func (d *desktopDriver) inputOrigins(fn func(self uintptr, controller, set, action uint64, out *int32) int32, controller, set, action uint64) []int32 {
	self := d.inputPtr()
	if self == 0 || !d.steamInput.inited || fn == nil {
		return nil
	}
	var origins [steamInputMaxOrigins]int32
	n := fn(self, controller, set, action, &origins[0])
	runtime.KeepAlive(&origins)
	if n <= 0 {
		return nil
	}
	return append([]int32(nil), origins[:min(int(n), steamInputMaxOrigins)]...)
}

func (d *desktopDriver) InputDigitalActionOrigins(controller, set, action uint64) []int32 {
	return d.inputOrigins(d.steamInput.getDigitalActionOrigins, controller, set, action)
}

func (d *desktopDriver) InputAnalogActionOrigins(controller, set, action uint64) []int32 {
	return d.inputOrigins(d.steamInput.getAnalogActionOrigins, controller, set, action)
}

func (d *desktopDriver) InputOriginName(origin int32) string {
	self := d.inputPtr()
	if self == 0 || !d.steamInput.inited || d.steamInput.getStringForActionOrigin == nil {
		return ""
	}
	return readCStringPtr(d.steamInput.getStringForActionOrigin(self, origin), 4096)
}

func (d *desktopDriver) InputOriginGlyph(origin int32, size GlyphSize) string {
	self := d.inputPtr()
	if self == 0 || !d.steamInput.inited || d.steamInput.getGlyphPNGForOrigin == nil {
		return ""
	}
	return readCStringPtr(d.steamInput.getGlyphPNGForOrigin(self, origin, int32(size), 0), 4096)
}

func (d *desktopDriver) InputShowBindingPanel(controller uint64) bool {
	self := d.inputPtr()
	if self == 0 || !d.steamInput.inited || d.steamInput.showBindingPanel == nil {
		return false
	}
	return d.steamInput.showBindingPanel(self, controller)
}
