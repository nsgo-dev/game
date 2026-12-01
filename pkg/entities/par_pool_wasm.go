//go:build js && wasm

package entities

const parWebSerialOnly = true

func resolveParWorkers(int) int { return 1 }

type parRunner interface {
	runChunk(chunkIdx int)
}

type parFreeList[T any] struct{}

func acquireParRunner[T any]() (*parFreeList[T], *T) { return nil, new(T) }

func releaseParRunner[T any](*parFreeList[T], *T) {}

func parDispatch(_, numChunks int, runner parRunner) {
	for c := 0; c < numChunks; c++ {
		runner.runChunk(c)
	}
}
