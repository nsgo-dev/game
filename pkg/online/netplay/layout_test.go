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
}
