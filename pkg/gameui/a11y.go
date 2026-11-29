package gameui

// AccessibleRole is the kind of control an AccessibleNode exposes to a screen reader.
type AccessibleRole uint8

const (
	AccessibleGroup AccessibleRole = iota
	AccessibleLabel
	AccessibleButton
	AccessibleCheckbox
	AccessibleSlider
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

// RequiresName reports whether the node is a visible control without the name a screen reader needs to announce it.
func (n AccessibleNode) RequiresName() bool {
	return !n.Hidden && n.Role != AccessibleLabel && n.Name == ""
}
