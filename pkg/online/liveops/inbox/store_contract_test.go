package inbox_test

import (
	"testing"

	"github.com/nsgo-dev/game/pkg/online/economy"
	"github.com/nsgo-dev/game/pkg/online/liveops/inbox/storetest"
)

func TestMemoryStoreContract(t *testing.T) {
	storetest.Run(t, func(t *testing.T) economy.RecordStore {
		return economy.NewMemoryStore()
	})
}
