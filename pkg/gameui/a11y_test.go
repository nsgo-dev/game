package gameui

import "testing"

func TestAccessibleNodeNames(t *testing.T) {
	if !(AccessibleNode{Role: AccessibleButton, Name: "Save"}).Accessible() {
		t.Fatal()
	}
	if !(AccessibleNode{Role: AccessibleButton}.RequiresName()) {
		t.Fatal()
	}
	if (AccessibleNode{Role: AccessibleButton, Hidden: true}).RequiresName() {
		t.Fatal()
	}
}

func TestAccessibleNodeRequiresNameIsTheInverseOfAccessible(t *testing.T) {
	for role := AccessibleGroup; role <= AccessibleListItem; role++ {
		for _, n := range []AccessibleNode{{Role: role}, {Role: role, Name: "n"}, {Role: role, Hidden: true}} {
			if !n.Hidden && n.RequiresName() == n.Accessible() {
				t.Fatalf("%+v: RequiresName = %v, Accessible = %v", n, n.RequiresName(), n.Accessible())
			}
		}
	}
	if (AccessibleNode{Role: AccessibleGroup}).RequiresName() {
		t.Fatal("an unnamed group should not require a name")
	}
}
