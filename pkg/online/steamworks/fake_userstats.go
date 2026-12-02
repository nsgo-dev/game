package steamworks

import (
	"encoding/binary"
	"maps"
	"slices"
)

// FakeProgressToast records one IndicateAchievementProgress call observed by
// [FakeDriver].
type FakeProgressToast struct {
	Achievement string
	Current     uint32
	Max         uint32
}

// FakeAvgRateUpdate records one UpdateAvgRateStat call observed by [FakeDriver].
type FakeAvgRateUpdate struct {
	Stat             string
	CountThisSession float32
	SessionLength    float64
}

// FakeLeaderboardUpload records one UploadLeaderboardScore call observed by
// [FakeDriver].
type FakeLeaderboardUpload struct {
	Board   string
	Handle  LeaderboardHandle
	Method  LeaderboardUploadMethod
	Score   int32
	Details []int32
}

// FakeLeaderboardDownload records one DownloadLeaderboardEntries call observed
// by [FakeDriver].
type FakeLeaderboardDownload struct {
	Board      string
	Handle     LeaderboardHandle
	Request    LeaderboardDataRequest
	RangeStart int32
	RangeEnd   int32
}

// FakeLeaderboardInfo describes a leaderboard created or seeded in [FakeDriver].
type FakeLeaderboardInfo struct {
	Name    string
	Handle  LeaderboardHandle
	Sort    LeaderboardSort
	Display LeaderboardDisplay
}

type fakeBoardEntry struct {
	steamID uint64
	score   int32
	details []int32
}

type fakeBoard struct {
	name    string
	handle  LeaderboardHandle
	sort    LeaderboardSort
	display LeaderboardDisplay
	entries []fakeBoardEntry
}

type fakeDownloadSnapshot struct {
	entries []LeaderboardEntry
}

type fakeUserStatsState struct {
	stagedAch    map[string]bool
	committedAch map[string]bool
	stagedInt    map[string]int32
	committedInt map[string]int32
	stagedFlt    map[string]float32
	committedFlt map[string]float32
	avgRates     []FakeAvgRateUpdate
	toasts       []FakeProgressToast
	storeCalls   int

	nextCallID    uint64
	nextBoardID   uint64
	nextEntriesID uint64
	boardsByName  map[string]*fakeBoard
	boardsByID    map[LeaderboardHandle]*fakeBoard
	downloads     map[uint64]fakeDownloadSnapshot
	uploads       []FakeLeaderboardUpload
	downloadReqs  []FakeLeaderboardDownload
}

var _ UserStatsDriver = (*FakeDriver)(nil)

func (f *FakeDriver) ensureUserStatsLocked() {
	s := &f.userStats
	if s.stagedAch == nil {
		s.stagedAch = make(map[string]bool)
		s.committedAch = make(map[string]bool)
		s.stagedInt = make(map[string]int32)
		s.committedInt = make(map[string]int32)
		s.stagedFlt = make(map[string]float32)
		s.committedFlt = make(map[string]float32)
		s.boardsByName = make(map[string]*fakeBoard)
		s.boardsByID = make(map[LeaderboardHandle]*fakeBoard)
		s.downloads = make(map[uint64]fakeDownloadSnapshot)
	}
}

func (f *FakeDriver) nextAPICallLocked() uint64 {
	f.userStats.nextCallID++
	return f.userStats.nextCallID
}

func (f *FakeDriver) queueAPICallResultLocked(call uint64, callbackID int32, data []byte, failed bool) {
	cp := make([]byte, len(data))
	copy(cp, data)
	f.apiResults[call] = fakeCallResult{
		expected: callbackID,
		data:     cp,
		failed:   failed,
	}
	var msg [16]byte
	binary.LittleEndian.PutUint64(msg[0:8], call)
	binary.LittleEndian.PutUint32(msg[8:12], uint32(callbackID))
	binary.LittleEndian.PutUint32(msg[12:16], uint32(len(cp)))
	f.queue = append(f.queue, RawCallback{
		CallbackID: CallbackAPICallCompleted,
		Data:       msg[:],
	})
}

func (f *FakeDriver) packLocked() int {
	if f.Pack > 0 {
		return f.Pack
	}
	return 4
}

// FriendPersonaName implements [UserStatsDriver].
func (f *FakeDriver) FriendPersonaName(steamID uint64) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if name, ok := f.Friends[steamID]; ok {
		return name
	}
	if steamID == f.SteamIDValue {
		return f.Persona
	}
	return ""
}

// GetStatInt implements [UserStatsDriver].
func (f *FakeDriver) GetStatInt(name string) (int32, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Offline {
		return 0, false
	}
	f.ensureUserStatsLocked()
	if v, ok := f.userStats.stagedInt[name]; ok {
		return v, true
	}
	if v, ok := f.userStats.committedInt[name]; ok {
		return v, true
	}
	return 0, true
}

// SetStatInt implements [UserStatsDriver].
func (f *FakeDriver) SetStatInt(name string, value int32) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Offline {
		return false
	}
	f.ensureUserStatsLocked()
	f.userStats.stagedInt[name] = value
	return true
}

// GetStatFloat implements [UserStatsDriver].
func (f *FakeDriver) GetStatFloat(name string) (float32, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Offline {
		return 0, false
	}
	f.ensureUserStatsLocked()
	if v, ok := f.userStats.stagedFlt[name]; ok {
		return v, true
	}
	if v, ok := f.userStats.committedFlt[name]; ok {
		return v, true
	}
	return 0, true
}

// SetStatFloat implements [UserStatsDriver].
func (f *FakeDriver) SetStatFloat(name string, value float32) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Offline {
		return false
	}
	f.ensureUserStatsLocked()
	f.userStats.stagedFlt[name] = value
	return true
}

// UpdateAvgRateStat implements [UserStatsDriver].
func (f *FakeDriver) UpdateAvgRateStat(name string, countThisSession float32, sessionLength float64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Offline {
		return false
	}
	f.ensureUserStatsLocked()
	f.userStats.avgRates = append(f.userStats.avgRates, FakeAvgRateUpdate{
		Stat:             name,
		CountThisSession: countThisSession,
		SessionLength:    sessionLength,
	})
	f.userStats.stagedFlt[name] = float32(float64(countThisSession) / sessionLength)
	return true
}

// GetAchievement implements [UserStatsDriver].
func (f *FakeDriver) GetAchievement(name string) (bool, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Offline {
		return false, false
	}
	f.ensureUserStatsLocked()
	if v, ok := f.userStats.stagedAch[name]; ok {
		return v, true
	}
	if v, ok := f.userStats.committedAch[name]; ok {
		return v, true
	}
	return false, true
}

// SetAchievement implements [UserStatsDriver].
func (f *FakeDriver) SetAchievement(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Offline {
		return false
	}
	f.ensureUserStatsLocked()
	f.userStats.stagedAch[name] = true
	return true
}

// ClearAchievement implements [UserStatsDriver].
func (f *FakeDriver) ClearAchievement(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Offline {
		return false
	}
	f.ensureUserStatsLocked()
	f.userStats.stagedAch[name] = false
	return true
}

// IndicateAchievementProgress implements [UserStatsDriver].
func (f *FakeDriver) IndicateAchievementProgress(name string, current, max uint32) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Offline {
		return false
	}
	f.ensureUserStatsLocked()
	f.userStats.toasts = append(f.userStats.toasts, FakeProgressToast{
		Achievement: name,
		Current:     current,
		Max:         max,
	})
	return true
}

// StoreStats implements [UserStatsDriver].
func (f *FakeDriver) StoreStats() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Offline || f.StoreStatsReject {
		return false
	}
	f.ensureUserStatsLocked()
	f.userStats.storeCalls++
	eResult := f.StoreStatsResult
	if eResult == 0 {
		eResult = steamResultOK
	}
	if eResult == steamResultOK {
		for k, v := range f.userStats.stagedAch {
			if v {
				f.userStats.committedAch[k] = true
			} else {
				delete(f.userStats.committedAch, k)
			}
		}
		maps.Copy(f.userStats.committedInt, f.userStats.stagedInt)
		maps.Copy(f.userStats.committedFlt, f.userStats.stagedFlt)
	}
	if !f.DeferStoreCallback {
		f.emitUserStatsStoredLocked(eResult)
	}
	return true
}

func (f *FakeDriver) emitUserStatsStoredLocked(eResult int32) {
	var buf [16]byte
	binary.LittleEndian.PutUint64(buf[0:8], uint64(f.AppIDValue))
	binary.LittleEndian.PutUint32(buf[8:12], uint32(eResult))
	f.queue = append(f.queue, RawCallback{
		CallbackID: CallbackUserStatsStored,
		Data:       buf[:],
	})
}

// EmitUserStatsStored queues a UserStatsStored_t callback manually (useful when
// DeferStoreCallback is true). Pass eResult = 1 for k_EResultOK.
func (f *FakeDriver) EmitUserStatsStored(eResult int32) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.emitUserStatsStoredLocked(eResult)
}

func (f *FakeDriver) getOrCreateBoardLocked(name string, sort LeaderboardSort, display LeaderboardDisplay, create bool) *fakeBoard {
	f.ensureUserStatsLocked()
	if b, ok := f.userStats.boardsByName[name]; ok {
		return b
	}
	if !create {
		return nil
	}
	if sort == LeaderboardSortNone {
		sort = LeaderboardSortDescending
	}
	if display == LeaderboardDisplayNone {
		display = LeaderboardDisplayNumeric
	}
	f.userStats.nextBoardID++
	h := LeaderboardHandle(f.userStats.nextBoardID)
	b := &fakeBoard{
		name:    name,
		handle:  h,
		sort:    sort,
		display: display,
	}
	f.userStats.boardsByName[name] = b
	f.userStats.boardsByID[h] = b
	return b
}

// FindOrCreateLeaderboard implements [UserStatsDriver].
func (f *FakeDriver) FindOrCreateLeaderboard(name string, sort LeaderboardSort, display LeaderboardDisplay) uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Offline {
		return 0
	}
	f.ensureUserStatsLocked()
	call := f.nextAPICallLocked()
	if f.DeferLeaderboardCalls {
		return call
	}
	var buf [16]byte
	if !f.LeaderboardFindFail {
		b := f.getOrCreateBoardLocked(name, sort, display, true)
		binary.LittleEndian.PutUint64(buf[0:8], uint64(b.handle))
		buf[8] = 1
	}
	f.queueAPICallResultLocked(call, CallbackLeaderboardFindResult, buf[:], false)
	return call
}

// FindLeaderboard implements [UserStatsDriver].
func (f *FakeDriver) FindLeaderboard(name string) uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Offline {
		return 0
	}
	f.ensureUserStatsLocked()
	call := f.nextAPICallLocked()
	if f.DeferLeaderboardCalls {
		return call
	}
	var buf [16]byte
	if !f.LeaderboardFindFail {
		if b := f.getOrCreateBoardLocked(name, 0, 0, false); b != nil {
			binary.LittleEndian.PutUint64(buf[0:8], uint64(b.handle))
			buf[8] = 1
		}
	}
	f.queueAPICallResultLocked(call, CallbackLeaderboardFindResult, buf[:], false)
	return call
}

func sortBoardEntries(b *fakeBoard) {
	slices.SortStableFunc(b.entries, func(a, c fakeBoardEntry) int {
		if a.score != c.score {
			if b.sort == LeaderboardSortAscending {
				if a.score < c.score {
					return -1
				}
				return 1
			}
			if a.score > c.score {
				return -1
			}
			return 1
		}
		if a.steamID < c.steamID {
			return -1
		}
		if a.steamID > c.steamID {
			return 1
		}
		return 0
	})
}

func findRank(b *fakeBoard, steamID uint64) (idx int, rank int32) {
	for i, e := range b.entries {
		if e.steamID == steamID {
			return i, int32(i + 1)
		}
	}
	return -1, 0
}

func isBetterSteamScore(candidate, current int32, sort LeaderboardSort) bool {
	if sort == LeaderboardSortAscending {
		return candidate < current
	}
	return candidate > current
}

// EncodeLeaderboardScoreUploaded encodes LeaderboardScoreUploaded_t using pack
// alignment (4 on macOS/Linux, 8 on Windows). Exported for tests that simulate
// raw Steamworks call results.
func EncodeLeaderboardScoreUploaded(res LeaderboardUploadResult, pack int) []byte {
	off := 4
	if pack >= 8 {
		off = 8
	}
	buf := make([]byte, off+24)
	if res.Success {
		buf[0] = 1
	}
	binary.LittleEndian.PutUint64(buf[off:off+8], uint64(res.Board))
	binary.LittleEndian.PutUint32(buf[off+8:off+12], uint32(res.Score))
	if res.ScoreChanged {
		buf[off+12] = 1
	}
	binary.LittleEndian.PutUint32(buf[off+16:off+20], uint32(res.GlobalRank))
	binary.LittleEndian.PutUint32(buf[off+20:off+24], uint32(res.PreviousRank))
	return buf
}

// UploadLeaderboardScore implements [UserStatsDriver].
func (f *FakeDriver) UploadLeaderboardScore(board LeaderboardHandle, method LeaderboardUploadMethod, score int32, details []int32) uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Offline {
		return 0
	}
	f.ensureUserStatsLocked()
	call := f.nextAPICallLocked()
	b := f.userStats.boardsByID[board]
	boardName := ""
	if b != nil {
		boardName = b.name
	}
	f.userStats.uploads = append(f.userStats.uploads, FakeLeaderboardUpload{
		Board:   boardName,
		Handle:  board,
		Method:  method,
		Score:   score,
		Details: slices.Clone(details),
	})
	if f.DeferLeaderboardCalls {
		return call
	}

	res := LeaderboardUploadResult{Board: board, Score: score}
	if b != nil && !f.LeaderboardUploadFail {
		res.Success = true
		sortBoardEntries(b)
		idx, prevRank := findRank(b, f.SteamIDValue)
		res.PreviousRank = prevRank
		if idx < 0 {
			b.entries = append(b.entries, fakeBoardEntry{
				steamID: f.SteamIDValue,
				score:   score,
				details: slices.Clone(details),
			})
			res.ScoreChanged = true
		} else if method == LeaderboardUploadForceUpdate || isBetterSteamScore(score, b.entries[idx].score, b.sort) {
			b.entries[idx].score = score
			b.entries[idx].details = slices.Clone(details)
			res.ScoreChanged = true
		}
		sortBoardEntries(b)
		_, newRank := findRank(b, f.SteamIDValue)
		res.GlobalRank = newRank
	}
	buf := EncodeLeaderboardScoreUploaded(res, f.packLocked())
	f.queueAPICallResultLocked(call, CallbackLeaderboardScoreUploaded, buf, false)
	return call
}

func (f *FakeDriver) isFriendLocked(steamID uint64) bool {
	if steamID == f.SteamIDValue {
		return true
	}
	if len(f.FriendIDs) > 0 {
		return slices.Contains(f.FriendIDs, steamID)
	}
	_, ok := f.Friends[steamID]
	return ok
}

// DownloadLeaderboardEntries implements [UserStatsDriver].
func (f *FakeDriver) DownloadLeaderboardEntries(board LeaderboardHandle, request LeaderboardDataRequest, rangeStart, rangeEnd int32) uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Offline {
		return 0
	}
	f.ensureUserStatsLocked()
	call := f.nextAPICallLocked()
	b := f.userStats.boardsByID[board]
	boardName := ""
	if b != nil {
		boardName = b.name
	}
	f.userStats.downloadReqs = append(f.userStats.downloadReqs, FakeLeaderboardDownload{
		Board:      boardName,
		Handle:     board,
		Request:    request,
		RangeStart: rangeStart,
		RangeEnd:   rangeEnd,
	})
	if f.DeferLeaderboardCalls {
		return call
	}
	if f.LeaderboardDownFail || b == nil {
		f.queueAPICallResultLocked(call, CallbackLeaderboardScoresDownloaded, nil, true)
		return call
	}

	sortBoardEntries(b)
	var selected []LeaderboardEntry
	addEntry := func(i int) {
		e := b.entries[i]
		selected = append(selected, LeaderboardEntry{
			SteamID:    e.steamID,
			GlobalRank: int32(i + 1),
			Score:      e.score,
			Details:    slices.Clone(e.details),
		})
	}

	switch request {
	case LeaderboardDataRequestGlobal:
		start := max(int(rangeStart)-1, 0)
		end := min(int(rangeEnd), len(b.entries))
		for i := start; i < end; i++ {
			addEntry(i)
		}
	case LeaderboardDataRequestGlobalAroundUser:
		idx, _ := findRank(b, f.SteamIDValue)
		if idx >= 0 {
			start := max(idx+int(rangeStart), 0)
			end := min(idx+int(rangeEnd)+1, len(b.entries))
			for i := start; i < end; i++ {
				addEntry(i)
			}
		}
	case LeaderboardDataRequestFriends:
		var friendIndices []int
		for i, e := range b.entries {
			if f.isFriendLocked(e.steamID) {
				friendIndices = append(friendIndices, i)
			}
		}
		start := max(int(rangeStart)-1, 0)
		end := min(int(rangeEnd), len(friendIndices))
		for j := start; j < end; j++ {
			addEntry(friendIndices[j])
		}
	}

	f.userStats.nextEntriesID++
	entriesHandle := f.userStats.nextEntriesID
	f.userStats.downloads[entriesHandle] = fakeDownloadSnapshot{entries: selected}

	var buf [24]byte
	binary.LittleEndian.PutUint64(buf[0:8], uint64(board))
	binary.LittleEndian.PutUint64(buf[8:16], entriesHandle)
	binary.LittleEndian.PutUint32(buf[16:20], uint32(len(selected)))
	f.queueAPICallResultLocked(call, CallbackLeaderboardScoresDownloaded, buf[:], false)
	return call
}

// GetDownloadedLeaderboardEntry implements [UserStatsDriver].
func (f *FakeDriver) GetDownloadedLeaderboardEntry(entriesHandle uint64, index int32, maxDetails int32) (uint64, int32, int32, []int32, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ensureUserStatsLocked()
	snap, ok := f.userStats.downloads[entriesHandle]
	if !ok || index < 0 || int(index) >= len(snap.entries) {
		return 0, 0, 0, nil, false
	}
	e := snap.entries[index]
	details := slices.Clone(e.Details)
	if maxDetails >= 0 && len(details) > int(maxDetails) {
		details = details[:maxDetails]
	}
	return e.SteamID, e.GlobalRank, e.Score, details, true
}

// --- Test seeding & inspection helpers ---

// SeedLeaderboard pre-registers a leaderboard with the given sort and display
// settings and returns its handle.
func (f *FakeDriver) SeedLeaderboard(name string, sort LeaderboardSort, display LeaderboardDisplay) LeaderboardHandle {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.getOrCreateBoardLocked(name, sort, display, true).handle
}

// SeedLeaderboardScore adds or replaces a player's score on board name and
// records personaName in Friends so DownloadLeaderboardEntries resolves it.
func (f *FakeDriver) SeedLeaderboardScore(boardName string, steamID uint64, personaName string, score int32, details ...int32) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b := f.getOrCreateBoardLocked(boardName, LeaderboardSortDescending, LeaderboardDisplayNumeric, true)
	if personaName != "" {
		if f.Friends == nil {
			f.Friends = make(map[uint64]string)
		}
		f.Friends[steamID] = personaName
	}
	for i := range b.entries {
		if b.entries[i].steamID == steamID {
			b.entries[i].score = score
			b.entries[i].details = slices.Clone(details)
			return
		}
	}
	b.entries = append(b.entries, fakeBoardEntry{
		steamID: steamID,
		score:   score,
		details: slices.Clone(details),
	})
}

// Achievements returns a copy of committed unlocked achievements (those
// persisted by StoreStats).
func (f *FakeDriver) Achievements() map[string]bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.userStats.committedAch)
}

// StagedAchievements returns a copy of staged (possibly uncommitted)
// achievement states.
func (f *FakeDriver) StagedAchievements() map[string]bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.userStats.stagedAch)
}

// IntStats returns a copy of committed INT stats.
func (f *FakeDriver) IntStats() map[string]int32 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.userStats.committedInt)
}

// FloatStats returns a copy of committed FLOAT stats.
func (f *FakeDriver) FloatStats() map[string]float32 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.userStats.committedFlt)
}

// AvgRateUpdates returns all UpdateAvgRateStat calls observed, in order.
func (f *FakeDriver) AvgRateUpdates() []FakeAvgRateUpdate {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.userStats.avgRates)
}

// ProgressToasts returns all IndicateAchievementProgress calls observed, in order.
func (f *FakeDriver) ProgressToasts() []FakeProgressToast {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.userStats.toasts)
}

// StoreStatsCount returns how many accepted StoreStats calls ran.
func (f *FakeDriver) StoreStatsCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.userStats.storeCalls
}

// LeaderboardInfo returns the metadata of leaderboard name if created or seeded.
func (f *FakeDriver) LeaderboardInfo(name string) (FakeLeaderboardInfo, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.userStats.boardsByName[name]
	if !ok {
		return FakeLeaderboardInfo{}, false
	}
	return FakeLeaderboardInfo{
		Name:    b.name,
		Handle:  b.handle,
		Sort:    b.sort,
		Display: b.display,
	}, true
}

// UploadedScores returns all UploadLeaderboardScore calls observed, in order.
func (f *FakeDriver) UploadedScores() []FakeLeaderboardUpload {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]FakeLeaderboardUpload, len(f.userStats.uploads))
	for i, u := range f.userStats.uploads {
		u.Details = slices.Clone(u.Details)
		out[i] = u
	}
	return out
}

// DownloadRequests returns all DownloadLeaderboardEntries calls observed, in order.
func (f *FakeDriver) DownloadRequests() []FakeLeaderboardDownload {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.userStats.downloadReqs)
}
