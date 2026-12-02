package storetest_test

import (
	"testing"

	"github.com/nsgo-dev/game/pkg/online/realtime"
	"github.com/nsgo-dev/game/pkg/online/realtime/storetest"
)

// Run checks any realtime.Store implementation against the shared contract suite.
func ExampleRun() {
	var t *testing.T
	if t != nil {
		storetest.Run(t, func(*testing.T) realtime.Store {
			return realtime.NewMemoryStore()
		})
	}
}
