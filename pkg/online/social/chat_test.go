package social

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestChatLifecycle(t *testing.T) {
	c := NewChat()
	m, e := c.Send(ChannelID(DMChannel, "b", "a"), "a", json.RawMessage(`{"x":1}`))
	if e != nil || len(c.History(m.Channel, 1)) != 1 || !c.Edit(m.Channel, m.ID, "a", nil) || !c.Delete(m.Channel, m.ID, "a") {
		t.Fatal("chat lifecycle failed")
	}
}

func TestChatMembershipHistoryAndRetention(t *testing.T) {
	c := NewChat()
	now := time.Unix(100, 0)
	c.Now = func() time.Time { return now }
	c.Retention = time.Second
	c.Join("room:x", "b")
	c.Join("room:x", "a")
	if got := c.Members("room:x"); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("members = %v", got)
	}
	m1, _ := c.Send("room:x", "a", json.RawMessage(`1`))
	now = now.Add(500 * time.Millisecond)
	_, _ = c.Send("room:x", "b", json.RawMessage(`2`))
	if got := c.HistoryBefore("room:x", m1.ID, 10); len(got) != 0 {
		t.Fatalf("before first = %v", got)
	}
	now = now.Add(time.Second)
	if c.Sweep(now) != 2 || len(c.History("room:x", 10)) != 0 {
		t.Fatal("retention sweep failed")
	}
}

func TestChatGroupMembershipAndDMBlock(t *testing.T) {
	c := NewChat()
	c.Join("group:g", "member")
	if _, err := c.Send("group:g", "outsider", json.RawMessage(`1`)); err == nil {
		t.Fatal("outsider sent to group")
	}
	if _, err := c.Send("group:g", "member", json.RawMessage(`1`)); err != nil {
		t.Fatal(err)
	}
	c.Leave("group:g", "member")
	if _, err := c.Send("group:g", "member", json.RawMessage(`1`)); err == nil {
		t.Fatal("member sent to group after leaving")
	}
	dm := ChannelID(DMChannel, "a", "b")
	if _, err := c.Send(dm, "c", json.RawMessage(`1`)); err == nil {
		t.Fatal("third account sent to a direct channel")
	}
	g := NewGraph()
	c.Blocks = g.Blocked
	if _, err := c.Send(dm, "b", json.RawMessage(`1`)); err != nil {
		t.Fatal(err)
	}
	g.Block("a", "b")
	for _, sender := range []string{"a", "b"} {
		if _, err := c.Send(dm, sender, json.RawMessage(`1`)); err == nil {
			t.Fatalf("blocked DM from %s accepted", sender)
		}
	}
}

func TestChatRefusesOversizedAndInvalidContent(t *testing.T) {
	c := NewChat()
	c.MaxBytes = 8
	m, err := c.Send("room:x", "a", json.RawMessage(`1`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Send("room:x", "a", json.RawMessage(`{`)); err == nil {
		t.Fatal("invalid JSON accepted")
	}
	if c.Edit("room:x", m.ID, "a", json.RawMessage(`"0123456789"`)) {
		t.Fatal("edit over MaxBytes accepted")
	}
	if c.Edit("room:x", m.ID, "a", json.RawMessage(`{`)) {
		t.Fatal("edit with invalid JSON accepted")
	}
}
