package selfhost

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// AllPeriods names every period of a board to DeleteAccount. On an all-time board it is also the only period's ID, AllTimePeriod, so both mean the same there.
const AllPeriods = "all"

// Deleted is what DeleteAccount removed, for the operator's audit record.
type Deleted struct {
	// Entries are the account's entries removed from the periods the service serves, latest period first.
	Entries []Record
	// Hidden is the hiding of the account an all-periods delete removed with its entries; nil when the account was not hidden on the board or the delete named one period.
	Hidden *Hidden
}

// Periods returns the IDs of the periods d.Entries were removed from, latest first.
func (d Deleted) Periods() []string {
	ids := make([]string, 0, len(d.Entries))
	for _, r := range d.Entries {
		ids = append(ids, r.Period)
	}
	return ids
}

// DeleteAccount removes the account's entry from a period of the board, or from every period when period is AllPeriods, and returns what it removed. The period is named as the queries name it ("current", "previous" or a kept period's ID). The ranks below the entry close up at once. AllPeriods erases the account from the board: the store also forgets the account in periods the service does not serve, such as those of a board whose reset changed, and the account's hiding on the board, with its reason and operator, is removed too; it succeeds even when the account had no entry the service serves. With one period, it returns ErrNotRanked when the account has no entry there.
func (s *Service) DeleteAccount(ctx context.Context, board, period, account string) (Deleted, error) {
	if !validAccount(account) {
		return Deleted{}, ErrInvalidAccount
	}
	b, err := s.board(ctx, board)
	if err != nil {
		return Deleted{}, err
	}
	var d Deleted
	var starts map[string]time.Time
	if s.mem != nil {
		if period == AllPeriods {
			recs, err := s.mem.deleteAccount(ctx, board, "", account)
			if err != nil {
				s.log.Error("selfhost: delete an account's entries", "board", board, "err", err)
				return Deleted{}, fmt.Errorf("selfhost: delete: %w", err)
			}
			d.Entries = recs
			starts = make(map[string]time.Time, len(recs))
			b.mu.RLock()
			for _, rec := range recs {
				p, _ := b.aligned(rec.Period)
				starts[rec.Period] = p.Start
			}
			b.mu.RUnlock()
		} else {
			b.mu.RLock()
			p, ok := b.readable(period, b.current)
			b.mu.RUnlock()
			if !ok {
				return Deleted{}, ErrUnknownPeriod
			}
			recs, err := s.mem.deleteAccount(ctx, board, p.ID, account)
			if err != nil {
				if errors.Is(err, ErrNotRanked) {
					return Deleted{}, ErrNotRanked
				}
				s.log.Error("selfhost: delete an account's entry", "board", board, "period", p.ID, "err", err)
				return Deleted{}, fmt.Errorf("selfhost: delete: %w", err)
			}
			d.Entries = recs
		}
		sortDeletedEntries(d.Entries, starts)
		if period != AllPeriods {
			return d, nil
		}
		h, wasHidden := s.mem.getHidden(board, account)
		if err := s.mem.DeleteHidden(ctx, board, account); err != nil {
			s.log.Error("selfhost: remove an erased account's hiding", "board", board, "err", err)
			return Deleted{}, fmt.Errorf("selfhost: delete: %w", err)
		}
		if wasHidden {
			d.Hidden = &h
		}
		return d, nil
	}

	if s.store == nil || s.adminStore == nil {
		return Deleted{}, errors.New("selfhost: ranker does not support DeleteAccount")
	}
	if period == AllPeriods {
		recs, err := s.adminStore.AccountRecords(ctx, board, "", account)
		if err != nil {
			s.log.Error("selfhost: read an account's entries before delete", "board", board, "err", err)
			return Deleted{}, fmt.Errorf("selfhost: delete: %w", err)
		}
		starts = make(map[string]time.Time, len(recs))
		b.mu.RLock()
		oldest := b.oldestKept(b.current)
		for _, rec := range recs {
			if p, ok := b.aligned(rec.Period); ok && !b.expired(rec.Period, oldest) {
				d.Entries = append(d.Entries, rec)
				starts[rec.Period] = p.Start
			}
		}
		b.mu.RUnlock()
		if err := s.store.DeleteAccount(ctx, board, "", account); err != nil {
			s.log.Error("selfhost: delete an account's entries", "board", board, "err", err)
			return Deleted{}, fmt.Errorf("selfhost: delete: %w", err)
		}
	} else {
		b.mu.RLock()
		p, ok := b.readable(period, b.current)
		b.mu.RUnlock()
		if !ok {
			return Deleted{}, ErrUnknownPeriod
		}
		recs, err := s.adminStore.AccountRecords(ctx, board, p.ID, account)
		if err != nil {
			s.log.Error("selfhost: read an account's entry before delete", "board", board, "period", p.ID, "err", err)
			return Deleted{}, fmt.Errorf("selfhost: delete: %w", err)
		}
		if len(recs) == 0 {
			return Deleted{}, ErrNotRanked
		}
		if err := s.store.DeleteAccount(ctx, board, p.ID, account); err != nil {
			s.log.Error("selfhost: delete an account's entry", "board", board, "period", p.ID, "err", err)
			return Deleted{}, fmt.Errorf("selfhost: delete: %w", err)
		}
		d.Entries = recs
	}
	sortDeletedEntries(d.Entries, starts)
	if period != AllPeriods {
		return d, nil
	}
	h, wasHidden, err := s.adminStore.GetHidden(ctx, board, account)
	if err != nil {
		s.log.Error("selfhost: read an erased account's hiding", "board", board, "err", err)
		return Deleted{}, fmt.Errorf("selfhost: delete: %w", err)
	}
	if err := s.store.DeleteHidden(ctx, board, account); err != nil {
		s.log.Error("selfhost: remove an erased account's hiding", "board", board, "err", err)
		return Deleted{}, fmt.Errorf("selfhost: delete: %w", err)
	}
	if wasHidden {
		d.Hidden = &h
	}
	return d, nil
}

// sortDeletedEntries orders removed entries latest first by period start time.
func sortDeletedEntries(entries []Record, starts map[string]time.Time) {
	// Latest first, by start: period IDs do not sort by time once a manual reset's ID ("20261130T100000Z") sits beside dates ("2026-12-01").
	slices.SortFunc(entries, func(x, y Record) int {
		if c := starts[y.Period].Compare(starts[x.Period]); c != 0 {
			return c
		}
		return strings.Compare(y.Period, x.Period)
	})
}

// Hide hides h.Account on h.Board from every other player's pages until h.Until (zero for until Unhide), replacing an earlier hiding of the account there. The account need not have an entry yet. h.Reason and h.By are kept for operators; At is set to the present. Pages show the change at once. It returns ErrInvalidHide when Until is not in the future or Reason is too long or holds a control character.
func (s *Service) Hide(ctx context.Context, h Hidden) (Hidden, error) {
	if !validAccount(h.Account) {
		return Hidden{}, ErrInvalidAccount
	}
	if _, err := s.board(ctx, h.Board); err != nil {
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
	if s.mem != nil {
		if err := s.mem.SaveHidden(ctx, h); err != nil {
			s.log.Error("selfhost: hide an account", "board", h.Board, "err", err)
			return Hidden{}, fmt.Errorf("selfhost: hide: %w", err)
		}
		return h, nil
	}
	if s.store == nil {
		return Hidden{}, errors.New("selfhost: ranker does not support Hide")
	}
	if err := s.store.SaveHidden(ctx, h); err != nil {
		s.log.Error("selfhost: hide an account", "board", h.Board, "err", err)
		return Hidden{}, fmt.Errorf("selfhost: hide: %w", err)
	}
	return h, nil
}

// Unhide ends the hiding of the account on the board, so every player sees its entry again. It returns ErrNotHidden when the account is not hidden there.
func (s *Service) Unhide(ctx context.Context, board, account string) error {
	if !validAccount(account) {
		return ErrInvalidAccount
	}
	if _, err := s.board(ctx, board); err != nil {
		return err
	}
	now := s.now()
	if s.mem != nil {
		h, ok := s.mem.getHidden(board, account)
		if !ok || !h.Active(now) {
			return ErrNotHidden
		}
		if err := s.mem.DeleteHidden(ctx, board, account); err != nil {
			s.log.Error("selfhost: unhide an account", "board", board, "err", err)
			return fmt.Errorf("selfhost: unhide: %w", err)
		}
		return nil
	}
	if s.store == nil || s.adminStore == nil {
		return errors.New("selfhost: ranker does not support Unhide")
	}
	h, ok, err := s.adminStore.GetHidden(ctx, board, account)
	if err != nil {
		s.log.Error("selfhost: check hidden state before unhide", "board", board, "err", err)
		return fmt.Errorf("selfhost: unhide: %w", err)
	}
	if !ok || !h.Active(now) {
		return ErrNotHidden
	}
	if err := s.store.DeleteHidden(ctx, board, account); err != nil {
		s.log.Error("selfhost: unhide an account", "board", board, "err", err)
		return fmt.Errorf("selfhost: unhide: %w", err)
	}
	return nil
}

// HiddenAccounts returns the accounts hidden on the board now, sorted by account.
func (s *Service) HiddenAccounts(ctx context.Context, board string) ([]Hidden, error) {
	if _, err := s.board(ctx, board); err != nil {
		return nil, err
	}
	now := s.now()
	if s.mem != nil {
		return s.mem.activeHidden(board, now), nil
	}
	if s.adminStore == nil {
		return []Hidden{}, nil
	}
	return s.adminStore.Hidden(ctx, board, now)
}

// ResetResult is what ResetBoard did.
type ResetResult struct {
	// Current is the board's new current period.
	Current Period
	// Previous is the period the reset ended, now the board's previous one; zero on an all-time board, which keeps no earlier period.
	Previous Period
	// Removed is how many entries the reset removed: every entry of an all-time board, or those of the periods a resetting board stopped keeping.
	Removed int
}

// ResetBoard starts the board over now, as its own reset would. A daily, weekly or monthly board ends its current period at the present second and begins one with ID the UTC time in the form 20060102T150405Z, running to the end of the period it cut short; the period it ended becomes the previous one, and the board keeps as many earlier periods as its keep setting says, dropping the rest. The reset is kept in the store, so it survives a restart. An all-time board keeps no earlier period, so its reset removes every entry. It returns ErrResetTooSoon when the current period or the board's last manual reset began less than a second ago, or is later than the present because the clock stepped back.
func (s *Service) ResetBoard(ctx context.Context, board string) (ResetResult, error) {
	b, err := s.board(ctx, board)
	if err != nil {
		return ResetResult{}, err
	}
	now := s.now()
	if b.def.Reset == AllTime {
		removed, err := s.ranker.DropPeriod(ctx, board, AllTimePeriod)
		if err != nil {
			s.log.Error("selfhost: reset a board", "board", board, "err", err)
			return ResetResult{}, fmt.Errorf("selfhost: reset: %w", err)
		}
		res := ResetResult{Current: b.current, Removed: removed}
		s.log.Info("selfhost: board reset by an operator", "board", board, "period", AllTimePeriod, "removed", res.Removed)
		return res, nil
	}
	if err := s.syncResets(ctx, b); err != nil {
		return ResetResult{}, err
	}
	b.mu.Lock()
	preExpired := s.rotateLocked(ctx, b, b.periodAt(now))
	at := now.UTC().Truncate(time.Second)
	// b.resets must stay ascending for periodAt and aligned; a clock that stepped back across a restart can leave the current period before the last reset.
	if !at.After(b.current.Start) || len(b.resets) > 0 && !at.After(b.resets[len(b.resets)-1]) {
		b.mu.Unlock()
		s.dropExpired(ctx, b, preExpired)
		return ResetResult{}, ErrResetTooSoon
	}
	if s.store != nil {
		if err := s.store.SaveReset(ctx, BoardReset{Board: board, At: at}); err != nil {
			b.mu.Unlock()
			s.dropExpired(ctx, b, preExpired)
			s.log.Error("selfhost: reset a board", "board", board, "err", err)
			return ResetResult{}, fmt.Errorf("selfhost: reset: %w", err)
		}
	}
	b.resets = append(b.resets, at)
	postExpired := s.rotateLocked(ctx, b, b.periodAt(now))
	res := ResetResult{Current: b.current, Previous: b.previous(b.current, 1)}
	b.mu.Unlock()
	s.dropExpired(ctx, b, preExpired)
	res.Removed = s.dropExpired(ctx, b, postExpired)
	s.log.Info("selfhost: board reset by an operator", "board", board, "period", res.Current.ID, "removed", res.Removed)
	return res, nil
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
		b, err := s.board(ctx, def.Name)
		if err != nil {
			b = s.boards[def.Name]
		}
		b.mu.RLock()
		cur := b.current
		prev := make([]Period, 0, def.keep())
		for p, k := b.current, 1; k <= def.keep(); k++ {
			p = b.previous(p, 1)
			prev = append(prev, p)
		}
		b.mu.RUnlock()

		filter := RankFilter{IncludeHidden: true, Now: now}
		count := func(p Period) periodCount {
			n, _ := s.ranker.Total(ctx, def, p.ID, filter)
			return periodCount{period: p, entries: n}
		}
		bc := boardCounts{def: def, current: count(cur), previous: make([]periodCount, 0, len(prev))}
		for _, p := range prev {
			bc.previous = append(bc.previous, count(p))
		}
		if hidden, err := s.HiddenAccounts(ctx, def.Name); err == nil {
			bc.hidden = len(hidden)
		}
		out = append(out, bc)
	}
	return out
}

// entryAll returns the account's entry in a period at its rank among every entry, hidden or not, and whether the account is hidden.
func (s *Service) entryAll(ctx context.Context, board, period, account string) (Page, bool, error) {
	if !validAccount(account) {
		return Page{}, false, ErrInvalidAccount
	}
	b, p, now, err := s.resolvePeriod(ctx, board, period)
	if err != nil {
		return Page{}, false, err
	}
	if s.mem != nil {
		e, total, hidden, err := s.mem.entryAll(board, p.ID, account, now)
		if err != nil {
			return Page{}, false, err
		}
		return Page{Board: board, Period: p, Total: total, Entries: []Entry{e}}, hidden, nil
	}
	filter := RankFilter{IncludeHidden: true, Now: now}
	e, err := s.ranker.Rank(ctx, b.def, p.ID, account, filter)
	if err != nil {
		return Page{}, false, err
	}
	total, err := s.ranker.Total(ctx, b.def, p.ID, filter)
	if err != nil {
		return Page{}, false, err
	}
	var isHidden bool
	if s.adminStore != nil {
		h, ok, err := s.adminStore.GetHidden(ctx, board, account)
		if err != nil {
			return Page{}, false, err
		}
		isHidden = ok && h.Active(now)
	}
	return Page{Board: board, Period: p, Total: total, Entries: []Entry{e}}, isHidden, nil
}
