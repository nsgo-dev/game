package social_test

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/nsgo-dev/game/pkg/online/social"
)

// A Graph turns two matching invitations into a friendship and refuses requests across a block.
func ExampleGraph() {
	g := social.NewGraph()
	fmt.Println(g.AddFriend("ana", "ben"))
	fmt.Println(g.AddFriend("ben", "ana"))
	fmt.Println(g.AddFriend("ana", "cid"))
	g.Block("dan", "ana")
	fmt.Println(g.AddFriend("ana", "dan"))
	for _, e := range g.Friends("ana", "") {
		fmt.Println(e.Other, e.State)
	}
	fmt.Println(g.Blocked("ana", "dan"))
	// Output:
	// <nil>
	// <nil>
	// <nil>
	// social: account blocked
	// ben friend
	// cid invite_sent
	// true
}

// Groups keeps open groups capped at MaxMembers and puts accounts joining a closed group on Requested.
func ExampleGroups() {
	groups := social.NewGroups()
	raiders, _ := groups.Create("ana", "Raiders", 2, true)
	rangers, _ := groups.Create("ana", "Rangers", 0, false)
	fmt.Println(groups.Join(raiders.ID, "ben"))
	fmt.Println(groups.Join(raiders.ID, "cid"))
	fmt.Println(groups.Join(rangers.ID, "cid"))
	fmt.Println(groups.Promote(raiders.ID, "ana", "ben"))
	for _, g := range groups.Search("ra") {
		fmt.Println(g.ID, g.Name, len(g.Members), g.Members["ben"] == social.Admin, g.Members["cid"] == social.Requested)
	}
	// Output:
	// <nil>
	// social: group full
	// <nil>
	// <nil>
	// 1 Raiders 2 true false
	// 2 Rangers 2 false true
}

// Parties passes the lead to the earliest remaining member and disbands a party when its last member leaves.
func ExampleParties() {
	parties := social.NewParties()
	p := parties.Create("ana", 2, true)
	p, _ = parties.Join(p.ID, "ben")
	fmt.Println(p.Leader, len(p.Members))
	_, err := parties.Join(p.ID, "cid")
	fmt.Println(err)
	p = parties.Leave(p.ID, "ana")
	fmt.Println(p.Leader, len(p.Members))
	fmt.Println(parties.Leave(p.ID, "ben") == nil)
	// Output:
	// ana 2
	// social: party full
	// ben 1
	// true
}

// Chat stores messages per channel, lets their senders edit and delete them and sweeps them after Retention.
func ExampleChat() {
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	chat := social.NewChat()
	chat.Now = func() time.Time { return start }
	chat.Retention = time.Hour

	group := social.ChannelID(social.GroupChannel, "raiders", "")
	dm := social.ChannelID(social.DMChannel, "ben", "ana")
	fmt.Println(group, dm)
	chat.Join(group, "ana")
	m, _ := chat.Send(group, "ana", json.RawMessage(`"hi"`))
	_, err := chat.Send(group, "ben", json.RawMessage(`"me too"`))
	fmt.Println(err)
	_, _ = chat.Send(dm, "ben", json.RawMessage(`"gg"`))
	fmt.Println(chat.Edit(group, m.ID, "ana", json.RawMessage(`"hello"`)))
	fmt.Println(chat.Delete(dm, "2", "ana"))
	for _, msg := range chat.History(group, 0) {
		fmt.Println(msg.ID, msg.Sender, string(msg.Content), msg.Deleted)
	}
	fmt.Println(chat.Sweep(start.Add(2 * time.Hour)))
	// Output:
	// group:raiders dm:ana:ben
	// social: sender is not a group member
	// true
	// false
	// 1 ana "hello" false
	// 2
}
