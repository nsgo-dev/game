package steamworks

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// MaxLeaderboardDetails is the maximum number of int32 detail values
// Steamworks allows per leaderboard score upload or download
// (k_cLeaderboardDetailsMax).
const MaxLeaderboardDetails = 64

var (
	// ErrStoreStats reports that ISteamUserStats::StoreStats rejected the store
	// request or Steam returned an error in UserStatsStored_t.
	ErrStoreStats = errors.New("steamworks: StoreStats failed")
	// ErrLeaderboardNotFound reports that FindLeaderboard or
	// FindOrCreateLeaderboard returned m_bLeaderboardFound == 0.
	ErrLeaderboardNotFound = errors.New("steamworks: leaderboard not found")
	// ErrLeaderboardUpload reports that UploadLeaderboardScore returned
	// m_bSuccess == 0.
	ErrLeaderboardUpload = errors.New("steamworks: leaderboard score upload failed")
)

// LeaderboardHandle identifies a Steamworks leaderboard returned by
// [Client.FindOrCreateLeaderboard] or [Client.FindLeaderboard]
// (SteamLeaderboard_t).
type LeaderboardHandle uint64

// LeaderboardSort matches Steamworks' ELeaderboardSortMethod.
type LeaderboardSort int32

const (
	// LeaderboardSortNone is k_ELeaderboardSortMethodNone.
	LeaderboardSortNone LeaderboardSort = 0
	// LeaderboardSortAscending ranks lower scores first (for example, race times).
	LeaderboardSortAscending LeaderboardSort = 1
	// LeaderboardSortDescending ranks higher scores first (for example, points).
	LeaderboardSortDescending LeaderboardSort = 2
)

// LeaderboardDisplay matches Steamworks' ELeaderboardDisplayType.
type LeaderboardDisplay int32

const (
	// LeaderboardDisplayNone is k_ELeaderboardDisplayTypeNone.
	LeaderboardDisplayNone LeaderboardDisplay = 0
	// LeaderboardDisplayNumeric displays scores as plain numbers.
	LeaderboardDisplayNumeric LeaderboardDisplay = 1
	// LeaderboardDisplayTimeSeconds displays scores as seconds.
	LeaderboardDisplayTimeSeconds LeaderboardDisplay = 2
	// LeaderboardDisplayTimeMilliSeconds displays scores as milliseconds.
	LeaderboardDisplayTimeMilliSeconds LeaderboardDisplay = 3
)

// LeaderboardUploadMethod matches Steamworks' ELeaderboardUploadScoreMethod.
type LeaderboardUploadMethod int32

const (
	// LeaderboardUploadNone is k_ELeaderboardUploadScoreMethodNone.
	LeaderboardUploadNone LeaderboardUploadMethod = 0
	// LeaderboardUploadKeepBest keeps the player's better score on Steam.
	LeaderboardUploadKeepBest LeaderboardUploadMethod = 1
	// LeaderboardUploadForceUpdate always replaces the player's score on Steam.
	LeaderboardUploadForceUpdate LeaderboardUploadMethod = 2
)

// LeaderboardDataRequest matches Steamworks' ELeaderboardDataRequest.
type LeaderboardDataRequest int32

const (
	// LeaderboardDataRequestGlobal queries top global entries (1-based range).
	LeaderboardDataRequestGlobal LeaderboardDataRequest = 0
	// LeaderboardDataRequestGlobalAroundUser queries entries relative to the
	// local player (e.g. -4..+5).
	LeaderboardDataRequestGlobalAroundUser LeaderboardDataRequest = 1
	// LeaderboardDataRequestFriends queries entries among the player's friends.
	LeaderboardDataRequestFriends LeaderboardDataRequest = 2
)

// LeaderboardUploadResult holds the decoded LeaderboardScoreUploaded_t payload.
type LeaderboardUploadResult struct {
	Success      bool
	Board        LeaderboardHandle
	Score        int32
	ScoreChanged bool
	GlobalRank   int32
	PreviousRank int32
}

// LeaderboardEntry is one row returned by [Client.DownloadLeaderboardEntries]
// (LeaderboardEntry_t), enriched with the player's Steam persona name.
type LeaderboardEntry struct {
	SteamID     uint64
	PersonaName string
	GlobalRank  int32
	Score       int32
	Details     []int32
}

// UserStatsDriver is an optional interface implemented by Steamworks drivers
// (including the purego desktop driver and [FakeDriver]) to provide
// ISteamUserStats achievements, stats, leaderboards, and ISteamFriends persona
// lookup without breaking existing [Driver] implementations.
type UserStatsDriver interface {
	FriendPersonaName(steamID uint64) string

	GetStatInt(name string) (int32, bool)
	SetStatInt(name string, value int32) bool
	GetStatFloat(name string) (float32, bool)
	SetStatFloat(name string, value float32) bool
	UpdateAvgRateStat(name string, countThisSession float32, sessionLength float64) bool

	GetAchievement(name string) (achieved bool, ok bool)
	SetAchievement(name string) bool
	ClearAchievement(name string) bool
	IndicateAchievementProgress(name string, current, max uint32) bool
	StoreStats() bool

	FindOrCreateLeaderboard(name string, sort LeaderboardSort, display LeaderboardDisplay) uint64
	FindLeaderboard(name string) uint64
	UploadLeaderboardScore(board LeaderboardHandle, method LeaderboardUploadMethod, score int32, details []int32) uint64
	DownloadLeaderboardEntries(board LeaderboardHandle, request LeaderboardDataRequest, rangeStart, rangeEnd int32) uint64
	GetDownloadedLeaderboardEntry(entriesHandle uint64, index int32, maxDetails int32) (steamID uint64, rank int32, score int32, details []int32, ok bool)
}

func (c *Client) userStatsLocked() (UserStatsDriver, error) {
	if c.Closed() {
		return nil, ErrClosed
	}
	us, ok := c.drv.(UserStatsDriver)
	if !ok || us == nil {
		return nil, ErrUnavailable
	}
	return us, nil
}

// FriendPersonaName returns the Steam persona name for steamID
// (ISteamFriends::GetFriendPersonaName), falling back to the local player's
// persona name when steamID matches [Client.SteamID].
func (c *Client) FriendPersonaName(steamID uint64) string {
	if c == nil || steamID == 0 {
		return ""
	}
	c.drvMu.Lock()
	defer c.drvMu.Unlock()
	if c.Closed() {
		return ""
	}
	if us, ok := c.drv.(UserStatsDriver); ok && us != nil {
		if name := us.FriendPersonaName(steamID); name != "" {
			return name
		}
	}
	if steamID == c.drv.SteamID() {
		return c.drv.PersonaName()
	}
	return ""
}

// Stats provides access to plain Steamworks user stats (INT, FLOAT, and
// AVGRATE) on a shared [Client]. Mutations are staged locally by Steamworks
// until [Stats.Store] or [Stats.StoreAsync] commits them.
type Stats struct {
	client *Client
}

// Stats returns a handle for reading and writing plain Steamworks user stats
// (int, float, and average rate) on c.
func (c *Client) Stats() *Stats {
	return &Stats{client: c}
}

// GetInt reads an INT stat via ISteamUserStats::GetStatInt32.
func (s *Stats) GetInt(name string) (int32, error) {
	if s == nil || s.client == nil {
		return 0, ErrUnavailable
	}
	if name == "" {
		return 0, errors.New("steamworks: empty stat name")
	}
	c := s.client
	c.drvMu.Lock()
	defer c.drvMu.Unlock()
	us, err := c.userStatsLocked()
	if err != nil {
		return 0, err
	}
	v, ok := us.GetStatInt(name)
	if !ok {
		return 0, fmt.Errorf("steamworks: GetStatInt(%q) failed", name)
	}
	return v, nil
}

// SetInt stages an INT stat update via ISteamUserStats::SetStatInt32. Call
// [Stats.Store] or [Stats.StoreAsync] to commit staged updates to Steam.
func (s *Stats) SetInt(name string, value int32) error {
	if s == nil || s.client == nil {
		return ErrUnavailable
	}
	if name == "" {
		return errors.New("steamworks: empty stat name")
	}
	c := s.client
	c.drvMu.Lock()
	defer c.drvMu.Unlock()
	us, err := c.userStatsLocked()
	if err != nil {
		return err
	}
	if !us.SetStatInt(name, value) {
		return fmt.Errorf("steamworks: SetStatInt(%q) failed", name)
	}
	return nil
}

// GetFloat reads a FLOAT stat via ISteamUserStats::GetStatFloat.
func (s *Stats) GetFloat(name string) (float32, error) {
	if s == nil || s.client == nil {
		return 0, ErrUnavailable
	}
	if name == "" {
		return 0, errors.New("steamworks: empty stat name")
	}
	c := s.client
	c.drvMu.Lock()
	defer c.drvMu.Unlock()
	us, err := c.userStatsLocked()
	if err != nil {
		return 0, err
	}
	v, ok := us.GetStatFloat(name)
	if !ok {
		return 0, fmt.Errorf("steamworks: GetStatFloat(%q) failed", name)
	}
	return v, nil
}

// SetFloat stages a FLOAT stat update via ISteamUserStats::SetStatFloat. Call
// [Stats.Store] or [Stats.StoreAsync] to commit staged updates to Steam.
func (s *Stats) SetFloat(name string, value float32) error {
	if s == nil || s.client == nil {
		return ErrUnavailable
	}
	if name == "" {
		return errors.New("steamworks: empty stat name")
	}
	if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
		return fmt.Errorf("steamworks: SetStatFloat(%q): non-finite value %v", name, value)
	}
	c := s.client
	c.drvMu.Lock()
	defer c.drvMu.Unlock()
	us, err := c.userStatsLocked()
	if err != nil {
		return err
	}
	if !us.SetStatFloat(name, value) {
		return fmt.Errorf("steamworks: SetStatFloat(%q) failed", name)
	}
	return nil
}

// UpdateAvgRate stages an AVGRATE stat update via
// ISteamUserStats::UpdateAvgRateStat, where countThisSession is the quantity
// accumulated during a window of sessionLength seconds (must be > 0). Call
// [Stats.Store] or [Stats.StoreAsync] to commit staged updates to Steam.
func (s *Stats) UpdateAvgRate(name string, countThisSession float32, sessionLength float64) error {
	if s == nil || s.client == nil {
		return ErrUnavailable
	}
	if name == "" {
		return errors.New("steamworks: empty stat name")
	}
	if math.IsNaN(float64(countThisSession)) || math.IsInf(float64(countThisSession), 0) {
		return fmt.Errorf("steamworks: UpdateAvgRate(%q): non-finite count %v", name, countThisSession)
	}
	if sessionLength <= 0 || math.IsNaN(sessionLength) || math.IsInf(sessionLength, 0) {
		return fmt.Errorf("steamworks: UpdateAvgRate(%q): sessionLength must be positive finite seconds (got %v)", name, sessionLength)
	}
	c := s.client
	c.drvMu.Lock()
	defer c.drvMu.Unlock()
	us, err := c.userStatsLocked()
	if err != nil {
		return err
	}
	if !us.UpdateAvgRateStat(name, countThisSession, sessionLength) {
		return fmt.Errorf("steamworks: UpdateAvgRate(%q) failed", name)
	}
	return nil
}

// Store commits staged stats and achievements to Steam and waits for
// UserStatsStored_t.
func (s *Stats) Store(ctx context.Context) error {
	if s == nil || s.client == nil {
		return ErrUnavailable
	}
	return s.client.StoreStats(ctx)
}

// StoreAsync starts ISteamUserStats::StoreStats and invokes done on the engine
// goroutine when UserStatsStored_t arrives during [Client.Pump].
func (s *Stats) StoreAsync(done func(error)) (stop func()) {
	if s == nil || s.client == nil {
		if done != nil {
			done(ErrUnavailable)
		}
		return func() {}
	}
	return s.client.StoreStatsAsync(done)
}

// GetAchievement reads whether achievement name is unlocked via
// ISteamUserStats::GetAchievement.
func (c *Client) GetAchievement(name string) (bool, error) {
	if c == nil {
		return false, ErrUnavailable
	}
	if name == "" {
		return false, errors.New("steamworks: empty achievement name")
	}
	c.drvMu.Lock()
	defer c.drvMu.Unlock()
	us, err := c.userStatsLocked()
	if err != nil {
		return false, err
	}
	achieved, ok := us.GetAchievement(name)
	if !ok {
		return false, fmt.Errorf("steamworks: GetAchievement(%q) failed", name)
	}
	return achieved, nil
}

// SetAchievement unlocks achievement name locally via
// ISteamUserStats::SetAchievement. Call [Client.StoreStats] or
// [Client.StoreStatsAsync] to commit it to Steam.
func (c *Client) SetAchievement(name string) error {
	if c == nil {
		return ErrUnavailable
	}
	if name == "" {
		return errors.New("steamworks: empty achievement name")
	}
	c.drvMu.Lock()
	defer c.drvMu.Unlock()
	us, err := c.userStatsLocked()
	if err != nil {
		return err
	}
	if !us.SetAchievement(name) {
		return fmt.Errorf("steamworks: SetAchievement(%q) failed", name)
	}
	return nil
}

// ClearAchievement resets achievement name locally via
// ISteamUserStats::ClearAchievement. Call [Client.StoreStats] or
// [Client.StoreStatsAsync] to commit it to Steam.
func (c *Client) ClearAchievement(name string) error {
	if c == nil {
		return ErrUnavailable
	}
	if name == "" {
		return errors.New("steamworks: empty achievement name")
	}
	c.drvMu.Lock()
	defer c.drvMu.Unlock()
	us, err := c.userStatsLocked()
	if err != nil {
		return err
	}
	if !us.ClearAchievement(name) {
		return fmt.Errorf("steamworks: ClearAchievement(%q) failed", name)
	}
	return nil
}

// IndicateAchievementProgress displays Steam's achievement progress toast
// (ISteamUserStats::IndicateAchievementProgress) for achievement name showing
// current out of max steps.
func (c *Client) IndicateAchievementProgress(name string, current, max uint32) error {
	if c == nil {
		return ErrUnavailable
	}
	if name == "" {
		return errors.New("steamworks: empty achievement name")
	}
	if max == 0 {
		return fmt.Errorf("steamworks: IndicateAchievementProgress(%q): max must be > 0", name)
	}
	c.drvMu.Lock()
	defer c.drvMu.Unlock()
	us, err := c.userStatsLocked()
	if err != nil {
		return err
	}
	if !us.IndicateAchievementProgress(name, current, max) {
		return fmt.Errorf("steamworks: IndicateAchievementProgress(%q) failed", name)
	}
	return nil
}

// StoreStatsAsync starts ISteamUserStats::StoreStats and invokes done on the
// engine goroutine once UserStatsStored_t completes. Calling the returned stop
// function unregisters done before completion.
func (c *Client) StoreStatsAsync(done func(error)) (stop func()) {
	if c == nil {
		if done != nil {
			done(ErrUnavailable)
		}
		return func() {}
	}
	c.drvMu.Lock()
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		c.drvMu.Unlock()
		if done != nil {
			done(ErrClosed)
		}
		return func() {}
	}
	us, ok := c.drv.(UserStatsDriver)
	if !ok || us == nil {
		c.mu.Unlock()
		c.drvMu.Unlock()
		if done != nil {
			done(ErrUnavailable)
		}
		return func() {}
	}
	var waiterID uint64
	if done != nil {
		nextSubID++
		waiterID = nextSubID
		c.storeWaiters = append(c.storeWaiters, storeWaiter{id: waiterID, fn: done})
	}
	c.mu.Unlock()

	accepted := us.StoreStats()
	if !accepted {
		if waiterID != 0 {
			c.mu.Lock()
			c.removeStoreWaiterLocked(waiterID)
			c.mu.Unlock()
		}
		c.drvMu.Unlock()
		if done != nil {
			done(ErrStoreStats)
		}
		return func() {}
	}
	c.drvMu.Unlock()

	if waiterID == 0 {
		return func() {}
	}
	return func() {
		c.mu.Lock()
		c.removeStoreWaiterLocked(waiterID)
		c.mu.Unlock()
	}
}

func (c *Client) removeStoreWaiterLocked(id uint64) {
	for i, w := range c.storeWaiters {
		if w.id == id {
			c.storeWaiters = append(c.storeWaiters[:i], c.storeWaiters[i+1:]...)
			return
		}
	}
}

// StoreStats commits staged stats and achievements via
// ISteamUserStats::StoreStats and waits for UserStatsStored_t.
func (c *Client) StoreStats(ctx context.Context) error {
	if c == nil {
		return ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	ch := make(chan error, 1)
	stop := c.StoreStatsAsync(func(err error) {
		ch <- err
	})
	select {
	case err := <-ch:
		return err
	case <-ctx.Done():
		stop()
		return ctx.Err()
	}
}

// FindOrCreateLeaderboardAsync starts ISteamUserStats::FindOrCreateLeaderboard
// and delivers the resulting handle to done on the engine goroutine once
// LeaderboardFindResult_t arrives.
func (c *Client) FindOrCreateLeaderboardAsync(name string, sort LeaderboardSort, display LeaderboardDisplay, done func(LeaderboardHandle, error)) (stop func()) {
	if done == nil {
		done = func(LeaderboardHandle, error) {}
	}
	if c == nil {
		done(0, ErrUnavailable)
		return func() {}
	}
	if name == "" {
		done(0, errors.New("steamworks: empty leaderboard name"))
		return func() {}
	}
	c.drvMu.Lock()
	us, err := c.userStatsLocked()
	if err != nil {
		c.drvMu.Unlock()
		done(0, err)
		return func() {}
	}
	call := us.FindOrCreateLeaderboard(name, sort, display)
	c.drvMu.Unlock()
	if call == 0 {
		done(0, fmt.Errorf("%w: FindOrCreateLeaderboard(%q) returned invalid handle", ErrLeaderboardNotFound, name))
		return func() {}
	}
	return c.OnAPICall(call, CallbackLeaderboardFindResult, func(data []byte, err error) {
		if err != nil {
			done(0, err)
			return
		}
		handle, found, ok := decodeLeaderboardFindResult(data)
		if !ok || !found || handle == 0 {
			done(0, fmt.Errorf("%w: %q", ErrLeaderboardNotFound, name))
			return
		}
		done(handle, nil)
	})
}

// FindOrCreateLeaderboard finds or creates a Steamworks leaderboard by name and
// waits for LeaderboardFindResult_t.
func (c *Client) FindOrCreateLeaderboard(ctx context.Context, name string, sort LeaderboardSort, display LeaderboardDisplay) (LeaderboardHandle, error) {
	if c == nil {
		return 0, ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	type result struct {
		handle LeaderboardHandle
		err    error
	}
	ch := make(chan result, 1)
	stop := c.FindOrCreateLeaderboardAsync(name, sort, display, func(h LeaderboardHandle, err error) {
		ch <- result{handle: h, err: err}
	})
	select {
	case res := <-ch:
		return res.handle, res.err
	case <-ctx.Done():
		stop()
		return 0, ctx.Err()
	}
}

// FindLeaderboardAsync starts ISteamUserStats::FindLeaderboard and delivers the
// resulting handle to done on the engine goroutine once LeaderboardFindResult_t
// arrives.
func (c *Client) FindLeaderboardAsync(name string, done func(LeaderboardHandle, error)) (stop func()) {
	if done == nil {
		done = func(LeaderboardHandle, error) {}
	}
	if c == nil {
		done(0, ErrUnavailable)
		return func() {}
	}
	if name == "" {
		done(0, errors.New("steamworks: empty leaderboard name"))
		return func() {}
	}
	c.drvMu.Lock()
	us, err := c.userStatsLocked()
	if err != nil {
		c.drvMu.Unlock()
		done(0, err)
		return func() {}
	}
	call := us.FindLeaderboard(name)
	c.drvMu.Unlock()
	if call == 0 {
		done(0, fmt.Errorf("%w: FindLeaderboard(%q) returned invalid handle", ErrLeaderboardNotFound, name))
		return func() {}
	}
	return c.OnAPICall(call, CallbackLeaderboardFindResult, func(data []byte, err error) {
		if err != nil {
			done(0, err)
			return
		}
		handle, found, ok := decodeLeaderboardFindResult(data)
		if !ok || !found || handle == 0 {
			done(0, fmt.Errorf("%w: %q", ErrLeaderboardNotFound, name))
			return
		}
		done(handle, nil)
	})
}

// FindLeaderboard looks up an existing Steamworks leaderboard by name and waits
// for LeaderboardFindResult_t.
func (c *Client) FindLeaderboard(ctx context.Context, name string) (LeaderboardHandle, error) {
	if c == nil {
		return 0, ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	type result struct {
		handle LeaderboardHandle
		err    error
	}
	ch := make(chan result, 1)
	stop := c.FindLeaderboardAsync(name, func(h LeaderboardHandle, err error) {
		ch <- result{handle: h, err: err}
	})
	select {
	case res := <-ch:
		return res.handle, res.err
	case <-ctx.Done():
		stop()
		return 0, ctx.Err()
	}
}

// UploadLeaderboardScoreAsync starts ISteamUserStats::UploadLeaderboardScore
// and delivers the result to done on the engine goroutine once
// LeaderboardScoreUploaded_t arrives.
func (c *Client) UploadLeaderboardScoreAsync(board LeaderboardHandle, method LeaderboardUploadMethod, score int32, details []int32, done func(LeaderboardUploadResult, error)) (stop func()) {
	if done == nil {
		done = func(LeaderboardUploadResult, error) {}
	}
	if c == nil {
		done(LeaderboardUploadResult{}, ErrUnavailable)
		return func() {}
	}
	if board == 0 {
		done(LeaderboardUploadResult{}, errors.New("steamworks: invalid leaderboard handle"))
		return func() {}
	}
	if len(details) > MaxLeaderboardDetails {
		done(LeaderboardUploadResult{}, fmt.Errorf("steamworks: %d leaderboard details exceed limit %d", len(details), MaxLeaderboardDetails))
		return func() {}
	}
	if method == LeaderboardUploadNone {
		method = LeaderboardUploadKeepBest
	}
	c.drvMu.Lock()
	us, err := c.userStatsLocked()
	if err != nil {
		c.drvMu.Unlock()
		done(LeaderboardUploadResult{}, err)
		return func() {}
	}
	pack := c.drv.CallbackPack()
	if pack <= 0 {
		pack = 4
	}
	call := us.UploadLeaderboardScore(board, method, score, details)
	c.drvMu.Unlock()
	if call == 0 {
		done(LeaderboardUploadResult{}, fmt.Errorf("%w: UploadLeaderboardScore returned invalid handle", ErrLeaderboardUpload))
		return func() {}
	}
	return c.OnAPICall(call, CallbackLeaderboardScoreUploaded, func(data []byte, err error) {
		if err != nil {
			done(LeaderboardUploadResult{}, err)
			return
		}
		res, ok := decodeLeaderboardScoreUploaded(data, pack)
		if !ok {
			done(LeaderboardUploadResult{}, fmt.Errorf("%w: malformed LeaderboardScoreUploaded_t (%d bytes)", ErrLeaderboardUpload, len(data)))
			return
		}
		if !res.Success {
			done(res, ErrLeaderboardUpload)
			return
		}
		done(res, nil)
	})
}

// UploadLeaderboardScore submits score (with optional details) to board and
// waits for LeaderboardScoreUploaded_t.
func (c *Client) UploadLeaderboardScore(ctx context.Context, board LeaderboardHandle, method LeaderboardUploadMethod, score int32, details []int32) (LeaderboardUploadResult, error) {
	if c == nil {
		return LeaderboardUploadResult{}, ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return LeaderboardUploadResult{}, err
	}
	type result struct {
		res LeaderboardUploadResult
		err error
	}
	ch := make(chan result, 1)
	stop := c.UploadLeaderboardScoreAsync(board, method, score, details, func(r LeaderboardUploadResult, err error) {
		ch <- result{res: r, err: err}
	})
	select {
	case out := <-ch:
		return out.res, out.err
	case <-ctx.Done():
		stop()
		return LeaderboardUploadResult{}, ctx.Err()
	}
}

// DownloadLeaderboardEntriesAsync starts
// ISteamUserStats::DownloadLeaderboardEntries and delivers the decoded rows
// (with each player's Steam persona name) to done on the engine goroutine once
// LeaderboardScoresDownloaded_t arrives.
func (c *Client) DownloadLeaderboardEntriesAsync(board LeaderboardHandle, request LeaderboardDataRequest, rangeStart, rangeEnd int32, done func([]LeaderboardEntry, error)) (stop func()) {
	if done == nil {
		done = func([]LeaderboardEntry, error) {}
	}
	if c == nil {
		done(nil, ErrUnavailable)
		return func() {}
	}
	if board == 0 {
		done(nil, errors.New("steamworks: invalid leaderboard handle"))
		return func() {}
	}
	c.drvMu.Lock()
	us, err := c.userStatsLocked()
	if err != nil {
		c.drvMu.Unlock()
		done(nil, err)
		return func() {}
	}
	call := us.DownloadLeaderboardEntries(board, request, rangeStart, rangeEnd)
	c.drvMu.Unlock()
	if call == 0 {
		done(nil, errors.New("steamworks: DownloadLeaderboardEntries returned invalid handle"))
		return func() {}
	}
	return c.OnAPICall(call, CallbackLeaderboardScoresDownloaded, func(data []byte, err error) {
		if err != nil {
			done(nil, err)
			return
		}
		_, entriesHandle, count, ok := decodeLeaderboardScoresDownloaded(data)
		if !ok {
			done(nil, fmt.Errorf("steamworks: malformed LeaderboardScoresDownloaded_t (%d bytes)", len(data)))
			return
		}
		if count <= 0 {
			done(nil, nil)
			return
		}
		c.drvMu.Lock()
		us, err := c.userStatsLocked()
		if err != nil {
			c.drvMu.Unlock()
			done(nil, err)
			return
		}
		localID := c.drv.SteamID()
		localName := c.drv.PersonaName()
		entries := make([]LeaderboardEntry, 0, count)
		for i := range count {
			steamID, rank, score, details, got := us.GetDownloadedLeaderboardEntry(entriesHandle, i, MaxLeaderboardDetails)
			if !got {
				continue
			}
			persona := us.FriendPersonaName(steamID)
			if persona == "" && steamID == localID {
				persona = localName
			}
			entries = append(entries, LeaderboardEntry{
				SteamID:     steamID,
				PersonaName: persona,
				GlobalRank:  rank,
				Score:       score,
				Details:     details,
			})
		}
		c.drvMu.Unlock()
		done(entries, nil)
	})
}

// DownloadLeaderboardEntries fetches leaderboard rows for board and waits for
// LeaderboardScoresDownloaded_t.
func (c *Client) DownloadLeaderboardEntries(ctx context.Context, board LeaderboardHandle, request LeaderboardDataRequest, rangeStart, rangeEnd int32) ([]LeaderboardEntry, error) {
	if c == nil {
		return nil, ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	type result struct {
		entries []LeaderboardEntry
		err     error
	}
	ch := make(chan result, 1)
	stop := c.DownloadLeaderboardEntriesAsync(board, request, rangeStart, rangeEnd, func(entries []LeaderboardEntry, err error) {
		ch <- result{entries: entries, err: err}
	})
	select {
	case out := <-ch:
		return out.entries, out.err
	case <-ctx.Done():
		stop()
		return nil, ctx.Err()
	}
}

func decodeUserStatsStored(data []byte) (gameID uint64, eResult int32, ok bool) {
	if len(data) < 12 {
		return 0, 0, false
	}
	gameID = binary.LittleEndian.Uint64(data[0:8])
	eResult = int32(binary.LittleEndian.Uint32(data[8:12]))
	return gameID, eResult, true
}

func decodeLeaderboardFindResult(data []byte) (handle LeaderboardHandle, found bool, ok bool) {
	if len(data) < 9 {
		return 0, false, false
	}
	handle = LeaderboardHandle(binary.LittleEndian.Uint64(data[0:8]))
	found = data[8] != 0
	return handle, found, true
}

func decodeLeaderboardScoresDownloaded(data []byte) (board LeaderboardHandle, entriesHandle uint64, count int32, ok bool) {
	if len(data) < 20 {
		return 0, 0, 0, false
	}
	board = LeaderboardHandle(binary.LittleEndian.Uint64(data[0:8]))
	entriesHandle = binary.LittleEndian.Uint64(data[8:16])
	count = int32(binary.LittleEndian.Uint32(data[16:20]))
	return board, entriesHandle, count, true
}

func decodeLeaderboardScoreUploaded(data []byte, pack int) (LeaderboardUploadResult, bool) {
	// Under VALVE_CALLBACK_PACK_SMALL (pack=4, macOS/Linux):
	//   0: uint8  m_bSuccess
	//   4: uint64 m_hSteamLeaderboard
	//  12: int32  m_nScore
	//  16: uint8  m_bScoreChanged
	//  20: int32  m_nGlobalRankNew
	//  24: int32  m_nGlobalRankPrevious
	// Under VALVE_CALLBACK_PACK_LARGE (pack=8, Windows):
	//   0: uint8  m_bSuccess
	//   8: uint64 m_hSteamLeaderboard
	//  16: int32  m_nScore
	//  20: uint8  m_bScoreChanged
	//  24: int32  m_nGlobalRankNew
	//  28: int32  m_nGlobalRankPrevious
	off := 4
	if pack >= 8 {
		off = 8
	}
	if len(data) < off+24 {
		return LeaderboardUploadResult{}, false
	}
	return LeaderboardUploadResult{
		Success:      data[0] != 0,
		Board:        LeaderboardHandle(binary.LittleEndian.Uint64(data[off : off+8])),
		Score:        int32(binary.LittleEndian.Uint32(data[off+8 : off+12])),
		ScoreChanged: data[off+12] != 0,
		GlobalRank:   int32(binary.LittleEndian.Uint32(data[off+16 : off+20])),
		PreviousRank: int32(binary.LittleEndian.Uint32(data[off+20 : off+24])),
	}, true
}
