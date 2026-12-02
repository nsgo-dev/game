package render3d

import (
	"fmt"
	"testing"
)

func TestTrackedResourceSetOverflowAndRelease(t *testing.T) {
	baseTex, baseBuf := ResourceTotals()

	var set trackedResourceSet
	const count = 20 // exceeds inline 12-slot capacity
	const bytesEach = 1024
	for i := range count {
		set.add(nil, GPUResource{
			Label: fmt.Sprintf("overflow_buf_%d", i),
			Kind:  GPUResourceBuffer,
			Bytes: bytesEach,
			Owner: "test",
		})
	}

	gotTex, gotBuf := ResourceTotals()
	if gotTex != baseTex || gotBuf-baseBuf != count*bytesEach {
		t.Fatalf("after adding %d resources: tex=%d bufDelta=%d, want tex=%d bufDelta=%d",
			count, gotTex, gotBuf-baseBuf, baseTex, count*bytesEach)
	}

	set.release()
	set.release() // idempotent double-release

	afterTex, afterBuf := ResourceTotals()
	if afterTex != baseTex || afterBuf != baseBuf {
		t.Fatalf("after release: tex=%d buf=%d, want baseline tex=%d buf=%d (leaked overflow IDs)",
			afterTex, afterBuf, baseTex, baseBuf)
	}
}
