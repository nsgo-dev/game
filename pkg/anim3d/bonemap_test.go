package anim3d

import "testing"

func TestBoneMapRoundTripAndGuess(t *testing.T) {
	m, missing := GuessBoneMap([]string{"mixamorig:Hips", "mixamorig:Spine", "mixamorig:Head"})
	if m.Bones["Hips"] == "" {
		t.Fatal("hips not mapped")
	}
	if len(missing) == 0 {
		t.Fatal("expected missing bones")
	}
	b, e := EncodeBoneMap(m)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = DecodeBoneMap(b); e != nil {
		t.Fatal(e)
	}
}

func TestGuessBoneMapKeepsSidesAndPrefersExactNames(t *testing.T) {
	names := []string{"mixamorig:RightHand", "mixamorig:LeftHandIndex1", "mixamorig:LeftHand", "mixamorig:Spine2", "mixamorig:Spine1", "mixamorig:Spine", "upperarm_r", "upperarm_l", "Foot.R", "Foot.L"}
	m, missing := GuessBoneMap(names)
	want := map[string]string{
		"LeftHand":      "mixamorig:LeftHand",
		"RightHand":     "mixamorig:RightHand",
		"Spine":         "mixamorig:Spine",
		"LeftUpperArm":  "upperarm_l",
		"RightUpperArm": "upperarm_r",
		"LeftFoot":      "Foot.L",
		"RightFoot":     "Foot.R",
	}
	for role, bone := range want {
		if m.Bones[role] != bone {
			t.Errorf("Bones[%s] = %q, want %q", role, m.Bones[role], bone)
		}
	}
	for _, r := range missing {
		if _, ok := want[r]; ok {
			t.Errorf("%s reported missing", r)
		}
	}
	// A right-side bone never fills a left role, even when it is the only hand.
	if m, _ := GuessBoneMap([]string{"RightHand"}); m.Bones["LeftHand"] != "" {
		t.Fatalf("LeftHand mapped to %q", m.Bones["LeftHand"])
	}
}
