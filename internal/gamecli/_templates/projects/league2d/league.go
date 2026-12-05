package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/online/leaderboard/selfhost/client"
	"github.com/nsgo-dev/game/pkg/online/liveops"
	"github.com/nsgo-dev/nsgo/core"
)

// The boards server/leaderboard.yaml declares, in the order the results screen shows them.
const (
	globalBoard = "global"
	weeklyBoard = "weekly"
)

// boards are the boards the results screen shows.
var boards = []string{globalBoard, weeklyBoard}

// topSize is how many of a board's best entries the results screen lists.
const topSize = 10

// syncTimeout bounds one sync with the server, so a server that stops answering turns the boards to their retry state.
const syncTimeout = 15 * time.Second

// league is the client of the game's server: a guest account the account service creates on the first sync and the platform's keychain keeps, and the leaderboard client that posts its scores with the account's tokens.
type league struct {
	account *liveops.Account
	scores  *client.Client
	// err is why the server's URL cannot be used, such as plain http to a host other than this machine; every sync fails with it.
	err error
}

// newLeague returns the client of the server at base, which serves the account service under /accounts/ and the leaderboard service under /leaderboard/.
func newLeague(cx *core.Scope, base string) *league {
	base = strings.TrimRight(base, "/")
	l := &league{account: liveops.NewAccountForScope(cx, liveops.AccountOptions{
		URL:       base + "/accounts",
		Audience:  client.DefaultAudience,
		AutoGuest: true,
	})}
	l.scores, l.err = client.New(client.Options{URL: base + "/leaderboard", Token: l.account.Token})
	return l
}

// pending is the best score not yet on the server, and when it was made.
type pending struct {
	Score int       `json:"score"`
	At    time.Time `json:"at"`
}

// standing is a board as the results screen shows it: its best entries, and the player's own entry when the player has a score in its current period.
type standing struct {
	Top    []client.Entry
	Own    client.Entry
	Ranked bool
}

// syncResult is what one sync brought back: whether it posted the pending score, the player's account ID and every board's standing, in the order of boards.
type syncResult struct {
	Posted    bool
	Account   string
	Standings []standing
}

// sync posts p, when it holds a score, to every board whose current period it was made in, then reads every board's top entries and the player's own entry. It makes blocking requests, so call it off the engine goroutine.
func (l *league) sync(ctx context.Context, p pending) (syncResult, error) {
	if l.err != nil {
		return syncResult{}, l.err
	}
	// The first token creates the guest account, so the player's account ID is known before the boards are read.
	if _, err := l.account.Token(ctx); err != nil {
		return syncResult{}, err
	}
	res := syncResult{Account: l.account.ProfileID()}
	if p.Score > 0 {
		if err := l.post(ctx, p); err != nil {
			return syncResult{}, err
		}
		res.Posted = true
	}
	for _, name := range boards {
		page, err := l.scores.Top(ctx, name, client.TopOptions{Limit: topSize})
		if err != nil {
			return syncResult{}, err
		}
		s := standing{Top: page.Entries}
		s.Own, err = l.scores.Rank(ctx, name, "")
		switch {
		case err == nil:
			s.Ranked = true
		case !errors.Is(err, client.ErrNotRanked):
			return syncResult{}, err
		}
		res.Standings = append(res.Standings, s)
	}
	return res, nil
}

// post submits p to every board whose current period began before p was made, so a best made offline last week does not land on this week's board.
func (l *league) post(ctx context.Context, p pending) error {
	defs, err := l.scores.Boards(ctx)
	if err != nil {
		return err
	}
	for _, b := range defs {
		if !b.Current.Start.IsZero() && p.At.Before(b.Current.Start) {
			continue
		}
		if _, err := l.scores.Submit(ctx, b.Name, client.Submission{Score: int64(p.Score)}); err != nil {
			return err
		}
	}
	return nil
}
