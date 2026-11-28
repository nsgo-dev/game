package netplay

import (
	"bytes"
	"testing"
)

func TestCompressionRoundTrip(t *testing.T) {
	raw := bytes.Repeat([]byte("state"), 100)
	c, ok, err := CompressPayload(CompressionConfig{MinSize: 8}, raw)
	if err != nil || !ok {
		t.Fatal(err, ok)
	}
	got, err := DecompressPayload(c, 10000)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatal(err)
	}
}
