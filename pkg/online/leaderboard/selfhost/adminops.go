package selfhost

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// AllPeriods names every period of a board to DeleteAccount. On an all-time board it is also the only period's ID, AllTimePeriod, so both mean the same there.
const AllPeriods = "all"

// DeleteAccount removes the account's entry from a period of the board, or from every period when period is AllPeriods, and returns the IDs of the periods it was ranked in, latest first. The period is named as the queries name it ("current", "previous" or a kept period's ID). The ranks below the entry close up at once. With AllPeriods the store also forgets the account in periods the service does not serve, such as those of a board whose reset changed. It returns ErrNotRanked when the account had no entry the service serves; the store has been asked to remove it all the same.
func (s *Service) DeleteAccount(ctx context.Context, board, period, account string) ([]string, error) {
	if !validAccount(account) {
		return nil, ErrInvalidAccount
	}
	b, err := s.board(ctx, board)
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	var ids []string
	if period == AllPeriods {
		for id, idx := range b.periods {
			if _, ok := idx.get(account); ok {
				ids = append(ids, id)
			}
		}
		if err := s.store.DeleteAccount(ctx, board, "", account); err != nil {
			s.log.Error("selfhost: delete an account's entries", "board", board, "err", err)
			return nil, fmt.Errorf("selfhost: delete: %w", err)
		}
	} else {
		p, ok := b.readable(period, b.current)
		if !ok {
			return nil, ErrUnknownPeriod
		}
		idx := b.periods[p.ID]
		if idx == nil {
			return nil, ErrNotRanked
		}
		if _, ok := idx.get(account); !ok {
			return nil, ErrNotRanked
		}
		if err := s.store.DeleteAccount(ctx, board, p.ID, account); err != nil {
			s.log.Error("selfhost: delete an account's entry", "board", board, "period", p.ID, "err", err)
			return nil, fmt.Errorf("selfhost: delete: %w", err)
		}
		ids = []string{p.ID}
	}
	for _, id := range ids {
		b.periods[id].delete(account)
	}
	if len(ids) == 0 {
		return nil, ErrNotRanked
	}
	// Period IDs of one board sort by their start: dates, months and reset times all begin with the year.
	slices.SortFunc(ids, func(a, b string) int { return strings.Compare(b, a) })
	return ids, nil
}

// Hide hides h.Account on h.Board from every other player's pages until h.Until (zero for until Unhide), replacing an earlier hiding of the account there. The account need not have an entry yet. h.Reason and h.By are kept for operators; At is set to the present. Pages show the change at once. It returns ErrInvalidHide when Until is not in the future or Reason is too long or holds a control character.
func (s *Service) Hide(ctx context.Context, h Hidden) (Hidden, error) {
	if !validAccount(h.Account) {
		return Hidden{}, ErrInvalidAccount
	}
	b, err := s.board(ctx, h.Board)
	if err != nil {
		return Hidden{}, err
	}
	now := s.now().UTC()
	h.At = now.Truncate(time.Second)
	if !h.Until.IsZero() {
		h.Until = h.Until.UTC()
	}
	if !h.Until.IsZero() && !h.Until.After(now) || h.validate("hidden") != nil {
		return Hidden{}, ErrInvalidHide
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := s.store.SaveHidden(ctx, h); err != nil {
		s.log.Error("selfhost: hide an account", "board", h.Board, "err", err)
		return Hidden{}, fmt.Errorf("selfhost: hide: %w", err)
	}
	b.hidden[h.Account] = h
	return h, nil
}

// Unhide ends the hiding of the account on the board, so every player sees its entry again. It returns ErrNotHidden when the account is not hidden there.
func (s *Service) Unhide(ctx context.Context, board, account string) error {
	if !validAccount(account) {
		return ErrInvalidAccount
	}
	b, err := s.board(ctx, board)
	if err != nil {
		return err
	}
	now := s.now()
	b.mu.Lock()
	defer b.mu.Unlock()
	h, ok := b.hidden[account]
	if !ok || !h.Active(now) {
		return ErrNotHidden
	}
	if err := s.store.DeleteHidden(ctx, board, account); err != nil {
		s.log.Error("selfhost: unhide an account", "board", board, "err", err)
		return fmt.Errorf("selfhost: unhide: %w", err)
	}
	delete(b.hidden, account)
	return nil
}

// HiddenAccounts returns the accounts hidden on the board now, sorted by account.
func (s *Service) HiddenAccounts(ctx context.Context, board string) ([]Hidden, error) {
	b, err := s.board(ctx, board)
	if err != nil {
		return nil, err
	}
	now := s.now()
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := make([]Hidden, 0, len(b.hidden))
	for _, h := range b.hidden {
		if h.Active(now) {
			out = append(out, h)
		}
	}
	sortHidden(out)
	return out, nil
}

// ResetBoard starts the board over now, as its own reset would, and returns the new current period. A daily, weekly or monthly board ends its current period at the present second and begins one with ID the UTC time in the form 20060102T150405Z, running to the end of the period it cut short; the period it ended becomes the previous one, and the board keeps as many earlier periods as its keep setting says, dropping the rest. The reset is kept in the store, so it survives a restart. An all-time board keeps no earlier period, so its reset removes every entry. It returns ErrResetTooSoon when the current period began less than a second ago.
func (s *Service) ResetBoard(ctx context.Context, board string) (Period, error) {
	b, err := s.board(ctx, board)
	if err != nil {
		return Period{}, err
	}
	now := s.now()
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.def.Reset == AllTime {
		if err := s.store.Drop(ctx, board, AllTimePeriod); err != nil {
			s.log.Error("selfhost: reset a board", "board", board, "err", err)
			return Period{}, fmt.Errorf("selfhost: reset: %w", err)
		}
		delete(b.periods, AllTimePeriod)
		s.log.Info("selfhost: board reset by an operator", "board", board, "period", AllTimePeriod)
		return b.current, nil
	}
	s.rotate(ctx, b, b.periodAt(now))
	at := now.UTC().Truncate(time.Second)
	if !at.After(b.current.Start) {
		return Period{}, ErrResetTooSoon
	}
	if err := s.store.SaveReset(ctx, BoardReset{Board: board, At: at}); err != nil {
		s.log.Error("selfhost: reset a board", "board", board, "err", err)
		return Period{}, fmt.Errorf("selfhost: reset: %w", err)
	}
	b.resets = append(b.resets, at)
	s.log.Info("selfhost: board reset by an operator", "board", board)
	s.rotate(ctx, b, b.periodAt(now))
	return b.current, nil
}

// periodCount is one period of a board and how many entries it holds, for the operator routes.
type periodCount struct {
	period  Period
	entries int
}

// boardCounts is a board's current and kept periods with their entry counts and how many accounts are hidden on it, for the operator routes.
type boardCounts struct {
	def      Board
	current  periodCount
	previous []periodCount
	hidden   int
}

// counts returns every board's periods and entry counts, in the configuration's order.
func (s *Service) counts(ctx context.Context) []boardCounts {
	now := s.now()
	out := make([]boardCounts, 0, len(s.cfg.Boards))
	for _, def := range s.cfg.Boards {
		b, _ := s.board(ctx, def.Name)
		b.mu.RLock()
		count := func(p Period) periodCount {
			c := periodCount{period: p}
			if idx := b.periods[p.ID]; idx != nil {
				c.entries = idx.n
			}
			return c
		}
		bc := boardCounts{def: def, current: count(b.current), previous: []periodCount{}}
		for p, k := b.current, 1; k <= def.keep(); k++ {
			p = b.previous(p, 1)
			bc.previous = append(bc.previous, count(p))
		}
		for _, h := range b.hidden {
			if h.Active(now) {
				bc.hidden++
			}
		}
		b.mu.RUnlock()
		out = append(out, bc)
	}
	return out
}

// entryAll returns the account's entry in a period at its rank among every entry, hidden or not, and whether the account is hidden.
func (s *Service) entryAll(ctx context.Context, board, period, account string) (Page, bool, error) {
	if !validAccount(account) {
		return Page{}, false, ErrInvalidAccount
	}
	var page Page
	err := s.read(ctx, board, period, "", true, func(p Period, v view) error {
		e, ok := v.get(account)
		if !ok {
			return ErrNotRanked
		}
		page = Page{Board: board, Period: p, Total: v.total(), Entries: []Entry{e}}
		return nil
	})
	return page, err == nil && s.hidden(board, account), err
}

// hidden reports whether the account is hidden on the board now.
func (s *Service) hidden(board, account string) bool {
	b := s.boards[board]
	if b == nil {
		return false
	}
	now := s.now()
	b.mu.RLock()
	defer b.mu.RUnlock()
	h, ok := b.hidden[account]
	return ok && h.Active(now)
}
