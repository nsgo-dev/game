package gameui

// AccessibleRole is the kind of control an AccessibleNode exposes to a screen reader.
type AccessibleRole uint8

const (
	// AccessibleGroup groups related nodes; a name is optional.
	AccessibleGroup AccessibleRole = iota
	// AccessibleLabel is static text announced by its content; a name is optional.
	AccessibleLabel
	// AccessibleButton is a control that runs an action when activated.
	AccessibleButton
	// AccessibleCheckbox is a control with a checked state.
	AccessibleCheckbox
	// AccessibleSlider is a control with an adjustable value.
	AccessibleSlider
	// AccessibleListItem is one entry of a list, with a selected state.
	AccessibleListItem
)

// AccessibleNode is the screen-reader description of one widget: its role, its name, description and value, and its checked, selected and hidden states.
type AccessibleNode struct {
	Role                      AccessibleRole
	Name, Description, Value  string
	Checked, Selected, Hidden bool
}

// Accessible reports whether a screen reader can present the node: it is not hidden, and it is a label or a group or has a name.
func (n AccessibleNode) Accessible() bool {
	return !n.Hidden && (n.Role == AccessibleLabel || n.Role == AccessibleGroup || n.Name != "")
}

// RequiresName reports whether the node is a visible control, not a label or a group, without the name a screen reader needs to announce it. It is true exactly when a visible node is not Accessible.
func (n AccessibleNode) RequiresName() bool {
	return !n.Hidden && n.Role != AccessibleLabel && n.Role != AccessibleGroup && n.Name == ""
}
