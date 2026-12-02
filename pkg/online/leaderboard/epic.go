package leaderboard

import (
	"errors"
	"fmt"

	"github.com/nsgo-dev/game/pkg/online/eos"
)

func (s *Service) eosPlatform() *eos.Platform {
	if s.eosPlatformOpt != nil {
		return s.eosPlatformOpt
	}
	return eos.Current()
}

func mapEOSError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, eos.ErrUnauthenticated):
		return fmt.Errorf("%w: %w", ErrUnauthenticated, err)
	case errors.Is(err, eos.ErrUnavailable), errors.Is(err, eos.ErrClosed):
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	default:
		return err
	}
}

func (s *Service) signInEpic(done func(Player, error)) {
	p := s.eosPlatform()
	if p == nil || p.Closed() {
		s.post(func() {
			if done != nil {
				done(Player{}, ErrUnsupported)
			}
		})
		return
	}
	if p.SignedIn() {
		ep := p.Player()
		s.post(func() {
			player := Player{
				ID:            ep.ProductUserID,
				DisplayName:   ep.DisplayName,
				Authenticated: true,
			}
			s.player.Set(player)
			if done != nil {
				done(player, nil)
			}
		})
		return
	}
	p.Login(func(ep eos.Player, err error) {
		if err != nil {
			mapped := mapEOSError(err)
			s.noteSignedOut(mapped)
			if done != nil {
				done(Player{}, mapped)
			}
			return
		}
		player := Player{
			ID:            ep.ProductUserID,
			DisplayName:   ep.DisplayName,
			Authenticated: true,
		}
		s.player.Set(player)
		if done != nil {
			done(player, nil)
		}
	})
}

func (s *Service) submitEpic(b Board, score int64, done func(error)) {
	p := s.eosPlatform()
	if p == nil || p.Closed() {
		s.fail(ErrUnsupported, done)
		return
	}
	statName := b.Epic.EffectiveStat()
	p.SubmitScore(statName, score, func(err error) {
		mapped := mapEOSError(err)
		s.noteSignedOut(mapped)
		if done != nil {
			done(mapped)
		}
	})
}

func (s *Service) scoresEpic(b Board, q Query, done func([]Entry, error)) {
	p := s.eosPlatform()
	if p == nil || p.Closed() {
		s.post(func() { done(nil, ErrUnsupported) })
		return
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	boardID := b.Epic.ID
	friends := q.Players == Friends
	p.QueryLeaderboard(boardID, friends, limit, func(raw []eos.LeaderboardEntry, err error) {
		if err != nil {
			mapped := mapEOSError(err)
			s.noteSignedOut(mapped)
			done(nil, mapped)
			return
		}
		if len(raw) > limit {
			raw = raw[:limit]
		}
		entries := make([]Entry, len(raw))
		for i, e := range raw {
			entries[i] = Entry{
				LeaderboardID: boardID,
				PlayerID:      e.UserID,
				DisplayName:   e.Display,
				Score:         e.Score,
				Rank:          e.Rank,
			}
		}
		done(entries, nil)
	})
}
