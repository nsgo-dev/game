package realtime_test

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/nsgo-dev/game/pkg/online/realtime"
)

// A Store delivers a notification to an online account's subscribers and keeps the persistent ones for History.
func ExampleStore() {
	store := realtime.NewStore()
	store.SetOnline("ana", true)
	ch, unsubscribe := store.Subscribe("ana", 4)
	defer unsubscribe()

	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, code := range []string{"friend_request", "gift", "match_found"} {
		n := realtime.Notification{To: "ana", Code: code, Content: json.RawMessage(`{"from":"ben"}`), Persistent: code != "match_found", Created: created}
		if _, err := store.Notify(n); err != nil {
			fmt.Println(err)
			return
		}
	}
	for range 3 {
		n := <-ch
		fmt.Println("live", n.ID, n.Code)
	}

	// History lists the persistent notifications, newest first.
	for _, n := range store.History("ana", 0, 0) {
		fmt.Println("kept", n.ID, n.Code)
	}
	fmt.Println(store.Delete("ana", 2))
	fmt.Println(store.Delete("ana", 2))
	fmt.Println(len(store.History("ana", 0, 0)))

	_, err := store.Notify(realtime.Notification{To: "ana"})
	fmt.Println(err)
	// Output:
	// live 1 friend_request
	// live 2 gift
	// live 3 match_found
	// kept 2 gift
	// kept 1 friend_request
	// <nil>
	// realtime: notification not found
	// 1
	// realtime: invalid notification
}
