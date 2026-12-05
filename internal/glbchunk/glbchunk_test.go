package glbchunk

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestEncodePadsChunksAndWritesLengths(t *testing.T) {
	out, err := Encode([]byte(`{"a":1}`), []byte{1, 2, 3, 4, 5})
	if err != nil {
		t.Fatal(err)
	}
	want := []byte("glTF")
	want = binary.LittleEndian.AppendUint32(want, 2)
	want = binary.LittleEndian.AppendUint32(want, 12+8+8+8+8)
	want = binary.LittleEndian.AppendUint32(want, 8)
	want = append(want, "JSON"...)
	want = append(want, `{"a":1} `...)
	want = binary.LittleEndian.AppendUint32(want, 8)
	want = append(want, 'B', 'I', 'N', 0)
	want = append(want, 1, 2, 3, 4, 5, 0, 0, 0)
	if !bytes.Equal(out, want) {
		t.Fatalf("Encode =\n%v\nwant\n%v", out, want)
	}
}

func TestEncodeOmitsAnEmptyBINChunk(t *testing.T) {
	out, err := Encode([]byte(`{}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 12+8+4 || binary.LittleEndian.Uint32(out[8:]) != uint32(len(out)) || string(out[20:]) != "{}  " {
		t.Fatalf("Encode = %q, want a header and a padded JSON chunk only", out)
	}
}
