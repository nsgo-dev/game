package netplay

import (
	"reflect"
	"testing"
)

func TestLayoutYAMLRoundTrip(t *testing.T) {
	data := []byte("version: 1\nlayouts:\n  - kind: 1\n    name: soldier\n    fields:\n      - name: health\n        type: u8\n        sync: on_change\n        every: 2\n")
	doc, err := ParseLayoutYAML(data)
	if err != nil {
		t.Fatal(err)
	}
	got, err := EncodeLayoutYAML(doc)
	decoded, decodeErr := ParseLayoutYAML(got)
	if err != nil || decodeErr != nil || !reflect.DeepEqual(decoded, doc) {
		t.Fatalf("round trip = %q, encode err %v, decode err %v", got, err, decodeErr)
	}
}

func TestLayoutYAMLRejectsUnknownAndInvalidFields(t *testing.T) {
	if _, err := ParseLayoutYAML([]byte("version: 1\nlayouts: []\nextra: true\n")); err == nil {
		t.Fatal("unknown field accepted")
	}
	if _, err := ParseLayoutYAML([]byte("version: 1\nlayouts:\n- kind: 1\n  name: x\n  fields:\n  - name: p\n    type: vec3\n    quant: {bits: 33}\n")); err == nil {
		t.Fatal("invalid quantization accepted")
	}
	if _, err := ParseLayoutYAML([]byte("version: 1\nlayouts:\n- kind: 1\n  name: x\n  fields:\n  - name: pos\n    type: vec2\n    owner: peer\n")); err == nil {
		t.Fatal("invalid field owner accepted")
	}
}

func TestLayoutFieldOwnerRoundTrip(t *testing.T) {
	data := []byte("version: 1\nlayouts:\n  - kind: 1\n    name: car\n    fields:\n      - name: pos\n        type: vec2\n        sync: always\n        interpolate: linear\n        owner: client\n      - name: health\n        type: u8\n        sync: on_change\n        owner: server\n")
	doc, err := ParseLayoutYAML(data)
	if err != nil {
		t.Fatal(err)
	}
	got, err := EncodeLayoutYAML(doc)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) {
		t.Fatalf("canonical YAML mismatch:\ngot:\n%s\nwant:\n%s", got, data)
	}
	layout, ok := doc.Layout(1)
	if !ok {
		t.Fatal("layout 1 missing")
	}
	if owned := layout.ClientOwnedFields(); len(owned) != 1 || owned[0] != "pos" {
		t.Fatalf("ClientOwnedFields = %v, want [pos]", owned)
	}
}
