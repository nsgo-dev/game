package editor

import "testing"

func TestParseLFSLocks(t *testing.T) {
	const lock = `{"id":"1","path":"art/hero.psd","owner":{"name":"mika"},"locked_at":"2026-01-01T00:00:00Z"}`
	locks := parseLFSLocks([]byte(`{"ours":[` + lock + `],"theirs":[]}`))
	got, ok := locks["art/hero.psd"]
	if !ok || got.Owner != "mika" || got.Ours == nil || !*got.Ours {
		t.Fatalf("verify output parsed to %+v, want an own lock by mika", got)
	}
	locks = parseLFSLocks([]byte(`[` + lock + `]`))
	got, ok = locks["art/hero.psd"]
	if !ok || got.Owner != "mika" || got.Ours != nil {
		t.Fatalf("plain output parsed to %+v, want a lock by mika with ownership unknown", got)
	}
	if locks := parseLFSLocks([]byte("not json")); locks != nil {
		t.Fatalf("parseLFSLocks of non-JSON = %v, want nil", locks)
	}
}
