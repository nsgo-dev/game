//go:build (darwin && !ios) || (linux && !android) || windows

package eos

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// EOS C SDK API version and enum constants (EOS SDK v1.16+).
const (
	eosResultSuccess           int32 = 0
	eosResultInvalidUser       int32 = 3
	eosResultAlreadyConfigured int32 = 16

	eosInitializeAPILatest      int32 = 4
	eosPlatformOptionsAPILatest int32 = 12

	eosPlatformFlagDisableOverlay uint64 = 0x00020

	eosAuthLoginAPILatest       int32 = 2
	eosAuthCredentialsAPILatest int32 = 3
	eosAuthCopyIDTokenAPILatest int32 = 1

	eosAuthScopeBasicProfile uint32 = 0x1
	eosAuthScopeFriendsList  uint32 = 0x2
	eosAuthScopePresence     uint32 = 0x4

	eosLoginCredentialExchangeCode int32 = 1
	eosLoginCredentialDeveloper    int32 = 6

	eosConnectLoginAPILatest                   int32 = 2
	eosConnectCredentialsAPILatest             int32 = 1
	eosConnectCreateUserAPILatest              int32 = 1
	eosConnectQueryExternalMappingsAPILatest   int32 = 1
	eosConnectGetExternalMappingAPILatest      int32 = 1
	eosExternalCredentialEpicIDToken           int32 = 12
	eosExternalAccountEpic                     int32 = 0
	eosProductUserIDMaxLen                           = 32
	eosEpicAccountIDMaxLen                           = 32
	eosAchievementsUnlockAchievementsAPILatest int32 = 1

	eosStatsIngestStatAPILatest int32 = 3
	eosStatsIngestDataAPILatest int32 = 1

	eosLeaderboardsQueryDefinitionsAPILatest     int32 = 2
	eosLeaderboardsCopyDefinitionByIDAPILatest   int32 = 2
	eosLeaderboardsQueryRanksAPILatest           int32 = 2
	eosLeaderboardsGetRecordCountAPILatest       int32 = 1
	eosLeaderboardsCopyRecordByIndexAPILatest    int32 = 2
	eosLeaderboardsQueryUserScoresAPILatest      int32 = 2
	eosLeaderboardsGetUserScoreCountAPILatest    int32 = 1
	eosLeaderboardsCopyUserScoreByIndexAPILatest int32 = 2
	eosLeaderboardsUserScoresStatInfoAPILatest   int32 = 1
	eosLeaderboardAggregationMin                 int32 = 0
	eosLeaderboardAggregationMax                 int32 = 1
	eosLeaderboardAggregationSum                 int32 = 2
	eosLeaderboardAggregationLatest              int32 = 3
	eosLeaderboardsTimeUndefined                 int64 = -1
	eosFriendsQueryFriendsAPILatest              int32 = 1
	eosFriendsGetFriendsCountAPILatest           int32 = 1
	eosFriendsGetFriendAtIndexAPILatest          int32 = 1
	eosUserInfoCopyUserInfoAPILatest             int32 = 3
	eosPresenceCreateModificationAPILatest       int32 = 1
	eosPresenceSetPresenceAPILatest              int32 = 1
	eosPresenceModSetStatusAPILatest             int32 = 1
	eosPresenceModSetRawRichTextAPILatest        int32 = 1
	eosPresenceModSetJoinInfoAPILatest           int32 = 1
	eosPresenceModSetDataAPILatest               int32 = 1
	eosPresenceDataRecordAPILatest               int32 = 1
	eosPresenceStatusOffline                     int32 = 0
	eosPresenceStatusOnline                      int32 = 1
)

// EOS C ABI struct layouts.
// Every EOS callback info struct begins with { ResultCode int32; ClientData uintptr; }.

type eosCallbackHeader struct {
	resultCode int32
	clientData uintptr
}

type eosInitializeOptions struct {
	apiVersion               int32
	allocateMemoryFunction   uintptr
	reallocateMemoryFunction uintptr
	releaseMemoryFunction    uintptr
	productName              *byte
	productVersion           *byte
	reserved                 uintptr
	systemInitializeOptions  uintptr
	overrideThreadAffinity   uintptr
}

type eosPlatformClientCredentials struct {
	clientID     *byte
	clientSecret *byte
}

type eosPlatformOptions struct {
	apiVersion                         int32
	reserved                           uintptr
	productID                          *byte
	sandboxID                          *byte
	clientCredentials                  eosPlatformClientCredentials
	isServer                           int32
	encryptionKey                      *byte
	overrideCountryCode                *byte
	overrideLocaleCode                 *byte
	deploymentID                       *byte
	flags                              uint64
	cacheDirectory                     *byte
	tickBudgetInMilliseconds           uint32
	rtcOptions                         uintptr
	integratedPlatformOptionsContainer uintptr
	systemSpecificOptions              uintptr
	taskNetworkTimeoutSeconds          uintptr
}

type eosAuthCredentials struct {
	apiVersion            int32
	id                    *byte
	token                 *byte
	credType              int32
	systemAuthCredentials uintptr
	externalType          int32
}

type eosAuthLoginOptions struct {
	apiVersion  int32
	credentials *eosAuthCredentials
	scopeFlags  uint32
	loginFlags  uint64
}

type eosAuthLoginCallbackInfo struct {
	resultCode  int32
	clientData  uintptr
	localUserID uintptr
}

type eosAuthCopyIDTokenOptions struct {
	apiVersion int32
	accountID  uintptr
}

type eosAuthIDToken struct {
	apiVersion   int32
	accountID    uintptr
	jsonWebToken *byte
}

type eosConnectCredentials struct {
	apiVersion int32
	token      *byte
	credType   int32
}

type eosConnectLoginOptions struct {
	apiVersion    int32
	credentials   *eosConnectCredentials
	userLoginInfo uintptr
}

type eosConnectLoginCallbackInfo struct {
	resultCode       int32
	clientData       uintptr
	localUserID      uintptr
	continuanceToken uintptr
}

type eosConnectCreateUserOptions struct {
	apiVersion       int32
	continuanceToken uintptr
}

type eosConnectCreateUserCallbackInfo struct {
	resultCode  int32
	clientData  uintptr
	localUserID uintptr
}

type eosConnectQueryExternalAccountMappingsOptions struct {
	apiVersion             int32
	localUserID            uintptr
	accountIDType          int32
	externalAccountIDs     **byte
	externalAccountIDCount uint32
}

type eosConnectGetExternalAccountMappingOptions struct {
	apiVersion       int32
	localUserID      uintptr
	accountIDType    int32
	targetExternalID *byte
}

type eosAchievementsUnlockOptions struct {
	apiVersion        int32
	userID            uintptr
	achievementIDs    **byte
	achievementsCount uint32
}

type eosStatsIngestData struct {
	apiVersion   int32
	statName     *byte
	ingestAmount int32
}

type eosStatsIngestStatOptions struct {
	apiVersion   int32
	localUserID  uintptr
	stats        *eosStatsIngestData
	statsCount   uint32
	targetUserID uintptr
}

type eosLeaderboardsQueryDefinitionsOptions struct {
	apiVersion  int32
	startTime   int64
	endTime     int64
	localUserID uintptr
}

type eosLeaderboardsCopyDefinitionByIDOptions struct {
	apiVersion    int32
	leaderboardID *byte
}

type eosLeaderboardDefinition struct {
	apiVersion    int32
	leaderboardID *byte
	statName      *byte
	aggregation   int32
	startTime     int64
	endTime       int64
}

type eosLeaderboardsQueryRanksOptions struct {
	apiVersion    int32
	leaderboardID *byte
	localUserID   uintptr
}

type eosLeaderboardsGetRecordCountOptions struct {
	apiVersion int32
}

type eosLeaderboardsCopyRecordByIndexOptions struct {
	apiVersion       int32
	leaderboardIndex uint32
}

type eosLeaderboardRecord struct {
	apiVersion      int32
	userID          uintptr
	rank            uint32
	score           int32
	userDisplayName *byte
}

type eosLeaderboardsUserScoresStatInfo struct {
	apiVersion  int32
	statName    *byte
	aggregation int32
}

type eosLeaderboardsQueryUserScoresOptions struct {
	apiVersion    int32
	userIDs       *uintptr
	userIDsCount  uint32
	statInfo      *eosLeaderboardsUserScoresStatInfo
	statInfoCount uint32
	startTime     int64
	endTime       int64
	localUserID   uintptr
}

type eosLeaderboardsGetUserScoreCountOptions struct {
	apiVersion int32
	statName   *byte
}

type eosLeaderboardsCopyUserScoreByIndexOptions struct {
	apiVersion     int32
	userScoreIndex uint32
	statName       *byte
}

type eosLeaderboardUserScore struct {
	apiVersion int32
	userID     uintptr
	score      int32
}

type eosFriendsQueryFriendsOptions struct {
	apiVersion  int32
	localUserID uintptr
}

type eosFriendsGetFriendsCountOptions struct {
	apiVersion  int32
	localUserID uintptr
}

type eosFriendsGetFriendAtIndexOptions struct {
	apiVersion  int32
	localUserID uintptr
	index       int32
}

type eosUserInfoCopyUserInfoOptions struct {
	apiVersion   int32
	localUserID  uintptr
	targetUserID uintptr
}

type eosUserInfo struct {
	apiVersion        int32
	userID            uintptr
	country           *byte
	displayName       *byte
	preferredLanguage *byte
	nickname          *byte
}

type eosPresenceCreateModOptions struct {
	apiVersion  int32
	localUserID uintptr
}

type eosPresenceModSetStatusOptions struct {
	apiVersion int32
	status     int32
}

type eosPresenceModSetRawRichTextOptions struct {
	apiVersion int32
	richText   *byte
}

type eosPresenceModSetJoinInfoOptions struct {
	apiVersion int32
	joinInfo   *byte
}

type eosPresenceDataRecord struct {
	apiVersion int32
	key        *byte
	value      *byte
}

type eosPresenceModSetDataOptions struct {
	apiVersion   int32
	recordsCount int32
	records      *eosPresenceDataRecord
}

type eosPresenceSetPresenceOptions struct {
	apiVersion                 int32
	localUserID                uintptr
	presenceModificationHandle uintptr
}

// callbackRegistry maps integer ClientData tokens to Go completion closures so
// a single process-wide purego.NewCallback trampoline serves every EOS async
// operation without leaking purego callback slots or passing Go pointers to C.
type callbackEntry struct {
	owner uintptr
	fn    func(resultCode int32, data unsafe.Pointer)
}

type callbackRegistry struct {
	mu      sync.Mutex
	nextID  uintptr
	entries map[uintptr]callbackEntry
}

func newCallbackRegistry() *callbackRegistry {
	return &callbackRegistry{
		entries: make(map[uintptr]callbackEntry),
	}
}

func (r *callbackRegistry) register(owner uintptr, fn func(resultCode int32, data unsafe.Pointer)) uintptr {
	r.mu.Lock()
	defer r.mu.Unlock()
	for {
		r.nextID++
		if r.nextID == 0 {
			r.nextID = 1
		}
		if _, exists := r.entries[r.nextID]; !exists {
			id := r.nextID
			r.entries[id] = callbackEntry{owner: owner, fn: fn}
			return id
		}
	}
}

func (r *callbackRegistry) dispatch(data unsafe.Pointer) {
	if data == nil {
		return
	}
	hdr := (*eosCallbackHeader)(data)
	r.mu.Lock()
	entry, ok := r.entries[hdr.clientData]
	if ok {
		delete(r.entries, hdr.clientData)
	}
	r.mu.Unlock()
	if ok && entry.fn != nil {
		entry.fn(hdr.resultCode, data)
	}
}

func (r *callbackRegistry) removeOwner(owner uintptr) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	removed := 0
	for id, entry := range r.entries {
		if entry.owner == owner {
			delete(r.entries, id)
			removed++
		}
	}
	return removed
}

func (r *callbackRegistry) pendingForOwner(owner uintptr) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, entry := range r.entries {
		if entry.owner == owner {
			n++
		}
	}
	return n
}

var (
	globalCallbacks   = newCallbackRegistry()
	trampolineOnce    sync.Once
	eosTrampolinePtr  uintptr
	ownerIDMu         sync.Mutex
	nextDriverOwnerID uintptr
)

func nextOwnerID() uintptr {
	ownerIDMu.Lock()
	defer ownerIDMu.Unlock()
	nextDriverOwnerID++
	if nextDriverOwnerID == 0 {
		nextDriverOwnerID = 1
	}
	return nextDriverOwnerID
}

func completionTrampoline() uintptr {
	trampolineOnce.Do(func() {
		eosTrampolinePtr = purego.NewCallback(func(data unsafe.Pointer) uintptr {
			globalCallbacks.dispatch(data)
			return 0
		})
	})
	return eosTrampolinePtr
}

type desktopDriver struct {
	lib      *nativeLibrary
	ownerID  uintptr
	platform uintptr
	didInit  bool
	closed   bool

	hAuth         uintptr
	hConnect      uintptr
	hAchievements uintptr
	hStats        uintptr
	hLeaderboards uintptr
	hPresence     uintptr
	hFriends      uintptr
	hUserInfo     uintptr

	epicAccountID uintptr
	productUserID uintptr
	displayName   string

	// Core lifecycle symbols.
	eosInitialize      func(opts *eosInitializeOptions) int32
	eosShutdown        func() int32
	eosPlatformCreate  func(opts *eosPlatformOptions) uintptr
	eosPlatformRelease func(handle uintptr)
	eosPlatformTick    func(handle uintptr)
	eosResultToString  func(code int32) *byte

	// Sub-interface accessors.
	getAuth         func(platform uintptr) uintptr
	getConnect      func(platform uintptr) uintptr
	getAchievements func(platform uintptr) uintptr
	getStats        func(platform uintptr) uintptr
	getLeaderboards func(platform uintptr) uintptr
	getPresence     func(platform uintptr) uintptr
	getFriends      func(platform uintptr) uintptr
	getUserInfo     func(platform uintptr) uintptr

	// Auth & Connect.
	authLogin               func(handle uintptr, opts *eosAuthLoginOptions, clientData uintptr, cb uintptr)
	authCopyIDToken         func(handle uintptr, opts *eosAuthCopyIDTokenOptions, outToken **eosAuthIDToken) int32
	authIDTokenRelease      func(token *eosAuthIDToken)
	epicAccountIDToString   func(accountID uintptr, outBuf *byte, inOutLen *int32) int32
	connectLogin            func(handle uintptr, opts *eosConnectLoginOptions, clientData uintptr, cb uintptr)
	connectCreateUser       func(handle uintptr, opts *eosConnectCreateUserOptions, clientData uintptr, cb uintptr)
	connectQueryExtMappings func(handle uintptr, opts *eosConnectQueryExternalAccountMappingsOptions, clientData uintptr, cb uintptr)
	connectGetExtMapping    func(handle uintptr, opts *eosConnectGetExternalAccountMappingOptions) uintptr
	productUserIDToString   func(puid uintptr, outBuf *byte, inOutLen *int32) int32
	userInfoCopyUserInfo    func(handle uintptr, opts *eosUserInfoCopyUserInfoOptions, outInfo **eosUserInfo) int32
	userInfoRelease         func(info *eosUserInfo)

	// Achievements & Stats.
	achievementsUnlock func(handle uintptr, opts *eosAchievementsUnlockOptions, clientData uintptr, cb uintptr)
	statsIngestStat    func(handle uintptr, opts *eosStatsIngestStatOptions, clientData uintptr, cb uintptr)

	// Leaderboards & Friends.
	lbQueryDefinitions      func(handle uintptr, opts *eosLeaderboardsQueryDefinitionsOptions, clientData uintptr, cb uintptr)
	lbCopyDefinitionByID    func(handle uintptr, opts *eosLeaderboardsCopyDefinitionByIDOptions, outDef **eosLeaderboardDefinition) int32
	lbDefinitionRelease     func(def *eosLeaderboardDefinition)
	lbQueryRanks            func(handle uintptr, opts *eosLeaderboardsQueryRanksOptions, clientData uintptr, cb uintptr)
	lbGetRecordCount        func(handle uintptr, opts *eosLeaderboardsGetRecordCountOptions) uint32
	lbCopyRecordByIndex     func(handle uintptr, opts *eosLeaderboardsCopyRecordByIndexOptions, outRec **eosLeaderboardRecord) int32
	lbRecordRelease         func(rec *eosLeaderboardRecord)
	lbQueryUserScores       func(handle uintptr, opts *eosLeaderboardsQueryUserScoresOptions, clientData uintptr, cb uintptr)
	lbGetUserScoreCount     func(handle uintptr, opts *eosLeaderboardsGetUserScoreCountOptions) uint32
	lbCopyUserScoreByIndex  func(handle uintptr, opts *eosLeaderboardsCopyUserScoreByIndexOptions, outScore **eosLeaderboardUserScore) int32
	lbUserScoreRelease      func(score *eosLeaderboardUserScore)
	friendsQueryFriends     func(handle uintptr, opts *eosFriendsQueryFriendsOptions, clientData uintptr, cb uintptr)
	friendsGetFriendsCount  func(handle uintptr, opts *eosFriendsGetFriendsCountOptions) int32
	friendsGetFriendAtIndex func(handle uintptr, opts *eosFriendsGetFriendAtIndexOptions) uintptr

	// Presence.
	presenceCreateMod      func(handle uintptr, opts *eosPresenceCreateModOptions, outMod *uintptr) int32
	presenceModRelease     func(mod uintptr)
	presenceModSetStatus   func(mod uintptr, opts *eosPresenceModSetStatusOptions) int32
	presenceModSetRichText func(mod uintptr, opts *eosPresenceModSetRawRichTextOptions) int32
	presenceModSetJoinInfo func(mod uintptr, opts *eosPresenceModSetJoinInfoOptions) int32
	presenceModSetData     func(mod uintptr, opts *eosPresenceModSetDataOptions) int32
	presenceSetPresence    func(handle uintptr, opts *eosPresenceSetPresenceOptions, clientData uintptr, cb uintptr)
}

func openNativeDriver(cfg Config) (Driver, error) {
	var (
		lib     *nativeLibrary
		lastErr error
	)
	for _, candidate := range libraryCandidates(cfg.LibraryPath) {
		l, err := openNativeLibrary(candidate)
		if err == nil && l != nil {
			lib = l
			break
		}
		lastErr = err
	}
	if lib == nil {
		if lastErr != nil {
			return nil, fmt.Errorf("%w: could not load EOS SDK library: %v", ErrUnavailable, lastErr)
		}
		return nil, ErrUnavailable
	}

	d := &desktopDriver{
		lib:     lib,
		ownerID: nextOwnerID(),
	}
	if err := d.bindSymbols(); err != nil {
		_ = lib.close()
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if err := d.initPlatform(cfg); err != nil {
		_ = d.Close()
		return nil, err
	}
	return d, nil
}

func (d *desktopDriver) bindOptional(fnPtr any, name string) bool {
	sym, err := d.lib.sym(name)
	if err != nil || sym == 0 {
		return false
	}
	purego.RegisterFunc(fnPtr, sym)
	return true
}

func (d *desktopDriver) bindRequired(fnPtr any, name string) error {
	if d.bindOptional(fnPtr, name) {
		return nil
	}
	return fmt.Errorf("missing EOS symbol %s", name)
}

func (d *desktopDriver) bindSymbols() error {
	for _, req := range []struct {
		ptr  any
		name string
	}{
		{&d.eosInitialize, "EOS_Initialize"},
		{&d.eosShutdown, "EOS_Shutdown"},
		{&d.eosPlatformCreate, "EOS_Platform_Create"},
		{&d.eosPlatformRelease, "EOS_Platform_Release"},
		{&d.eosPlatformTick, "EOS_Platform_Tick"},
		{&d.getAuth, "EOS_Platform_GetAuthInterface"},
		{&d.getConnect, "EOS_Platform_GetConnectInterface"},
		{&d.getAchievements, "EOS_Platform_GetAchievementsInterface"},
		{&d.getStats, "EOS_Platform_GetStatsInterface"},
		{&d.getLeaderboards, "EOS_Platform_GetLeaderboardsInterface"},
		{&d.getPresence, "EOS_Platform_GetPresenceInterface"},
	} {
		if err := d.bindRequired(req.ptr, req.name); err != nil {
			return err
		}
	}

	d.bindOptional(&d.eosResultToString, "EOS_EResult_ToString")
	d.bindOptional(&d.getFriends, "EOS_Platform_GetFriendsInterface")
	d.bindOptional(&d.getUserInfo, "EOS_Platform_GetUserInfoInterface")

	d.bindOptional(&d.authLogin, "EOS_Auth_Login")
	d.bindOptional(&d.authCopyIDToken, "EOS_Auth_CopyIdToken")
	d.bindOptional(&d.authIDTokenRelease, "EOS_Auth_IdToken_Release")
	d.bindOptional(&d.epicAccountIDToString, "EOS_EpicAccountId_ToString")
	d.bindOptional(&d.connectLogin, "EOS_Connect_Login")
	d.bindOptional(&d.connectCreateUser, "EOS_Connect_CreateUser")
	d.bindOptional(&d.connectQueryExtMappings, "EOS_Connect_QueryExternalAccountMappings")
	d.bindOptional(&d.connectGetExtMapping, "EOS_Connect_GetExternalAccountMapping")
	d.bindOptional(&d.productUserIDToString, "EOS_ProductUserId_ToString")
	d.bindOptional(&d.userInfoCopyUserInfo, "EOS_UserInfo_CopyUserInfo")
	d.bindOptional(&d.userInfoRelease, "EOS_UserInfo_Release")

	d.bindOptional(&d.achievementsUnlock, "EOS_Achievements_UnlockAchievements")
	d.bindOptional(&d.statsIngestStat, "EOS_Stats_IngestStat")

	d.bindOptional(&d.lbQueryDefinitions, "EOS_Leaderboards_QueryLeaderboardDefinitions")
	d.bindOptional(&d.lbCopyDefinitionByID, "EOS_Leaderboards_CopyLeaderboardDefinitionByLeaderboardId")
	d.bindOptional(&d.lbDefinitionRelease, "EOS_Leaderboards_Definition_Release")
	d.bindOptional(&d.lbQueryRanks, "EOS_Leaderboards_QueryLeaderboardRanks")
	d.bindOptional(&d.lbGetRecordCount, "EOS_Leaderboards_GetLeaderboardRecordCount")
	d.bindOptional(&d.lbCopyRecordByIndex, "EOS_Leaderboards_CopyLeaderboardRecordByIndex")
	d.bindOptional(&d.lbRecordRelease, "EOS_Leaderboards_LeaderboardRecord_Release")
	d.bindOptional(&d.lbQueryUserScores, "EOS_Leaderboards_QueryLeaderboardUserScores")
	d.bindOptional(&d.lbGetUserScoreCount, "EOS_Leaderboards_GetLeaderboardUserScoreCount")
	d.bindOptional(&d.lbCopyUserScoreByIndex, "EOS_Leaderboards_CopyLeaderboardUserScoreByIndex")
	d.bindOptional(&d.lbUserScoreRelease, "EOS_Leaderboards_LeaderboardUserScore_Release")

	d.bindOptional(&d.friendsQueryFriends, "EOS_Friends_QueryFriends")
	d.bindOptional(&d.friendsGetFriendsCount, "EOS_Friends_GetFriendsCount")
	d.bindOptional(&d.friendsGetFriendAtIndex, "EOS_Friends_GetFriendAtIndex")

	d.bindOptional(&d.presenceCreateMod, "EOS_Presence_CreatePresenceModification")
	d.bindOptional(&d.presenceModRelease, "EOS_PresenceModification_Release")
	d.bindOptional(&d.presenceModSetStatus, "EOS_PresenceModification_SetStatus")
	d.bindOptional(&d.presenceModSetRichText, "EOS_PresenceModification_SetRawRichText")
	d.bindOptional(&d.presenceModSetJoinInfo, "EOS_PresenceModification_SetJoinInfo")
	d.bindOptional(&d.presenceModSetData, "EOS_PresenceModification_SetData")
	d.bindOptional(&d.presenceSetPresence, "EOS_Presence_SetPresence")
	return nil
}

func (d *desktopDriver) initPlatform(cfg Config) error {
	productName := strings.TrimSpace(cfg.ProductName)
	if productName == "" {
		productName = cfg.ProductID
	}
	productVersion := strings.TrimSpace(cfg.ProductVersion)
	if productVersion == "" {
		productVersion = "1.0.0"
	}
	pName := cStringBytes(productName)
	pVer := cStringBytes(productVersion)
	initOpts := eosInitializeOptions{
		apiVersion:     eosInitializeAPILatest,
		productName:    &pName[0],
		productVersion: &pVer[0],
	}
	res := d.eosInitialize(&initOpts)
	runtime.KeepAlive(pName)
	runtime.KeepAlive(pVer)
	if res != eosResultSuccess && res != eosResultAlreadyConfigured {
		return fmt.Errorf("%w: EOS_Initialize failed: %s", ErrUnavailable, d.resultString(res))
	}
	if res == eosResultSuccess {
		d.didInit = true
	}

	pID := cStringBytes(cfg.ProductID)
	sID := cStringBytes(cfg.SandboxID)
	dID := cStringBytes(cfg.DeploymentID)
	cID := optCStringBytes(cfg.ClientID)
	cSec := optCStringBytes(cfg.ClientSecret)
	encKey := optCStringBytes(cfg.EncryptionKey)
	cacheDir := optCStringBytes(cfg.CacheDirectory)

	var flags uint64
	if cfg.DisableOverlay {
		flags |= eosPlatformFlagDisableOverlay
	}
	var isServer int32
	if cfg.IsServer {
		isServer = 1
	}

	platOpts := eosPlatformOptions{
		apiVersion: eosPlatformOptionsAPILatest,
		productID:  &pID[0],
		sandboxID:  &sID[0],
		clientCredentials: eosPlatformClientCredentials{
			clientID:     cStringPtr(cID),
			clientSecret: cStringPtr(cSec),
		},
		isServer:       isServer,
		encryptionKey:  cStringPtr(encKey),
		deploymentID:   &dID[0],
		flags:          flags,
		cacheDirectory: cStringPtr(cacheDir),
	}
	d.platform = d.eosPlatformCreate(&platOpts)
	runtime.KeepAlive(pID)
	runtime.KeepAlive(sID)
	runtime.KeepAlive(dID)
	runtime.KeepAlive(cID)
	runtime.KeepAlive(cSec)
	runtime.KeepAlive(encKey)
	runtime.KeepAlive(cacheDir)
	if d.platform == 0 {
		return fmt.Errorf("%w: EOS_Platform_Create returned null", ErrUnavailable)
	}

	d.hAuth = d.getAuth(d.platform)
	d.hConnect = d.getConnect(d.platform)
	d.hAchievements = d.getAchievements(d.platform)
	d.hStats = d.getStats(d.platform)
	d.hLeaderboards = d.getLeaderboards(d.platform)
	d.hPresence = d.getPresence(d.platform)
	if d.getFriends != nil {
		d.hFriends = d.getFriends(d.platform)
	}
	if d.getUserInfo != nil {
		d.hUserInfo = d.getUserInfo(d.platform)
	}
	return nil
}

func (d *desktopDriver) resultString(code int32) string {
	if d.eosResultToString != nil {
		if s := goStringFromPtr(d.eosResultToString(code)); s != "" {
			return s
		}
	}
	return fmt.Sprintf("EOS_EResult(%d)", code)
}

func (d *desktopDriver) resultErr(op string, code int32) error {
	if code == eosResultSuccess {
		return nil
	}
	return fmt.Errorf("eos: %s failed: %s", op, d.resultString(code))
}

func (d *desktopDriver) registerCallback(fn func(resultCode int32, data unsafe.Pointer)) uintptr {
	return globalCallbacks.register(d.ownerID, fn)
}

func (d *desktopDriver) Login(exchangeCode string, done func(Player, error)) {
	d.LoginWithCredentials(AuthCredentials{Type: AuthExchangeCode, Token: exchangeCode}, done)
}

func (d *desktopDriver) LoginWithCredentials(creds AuthCredentials, done func(Player, error)) {
	if d.closed || d.hAuth == 0 || d.authLogin == nil {
		done(Player{}, ErrUnavailable)
		return
	}
	var (
		credType int32
		idBytes  []byte
		tokBytes []byte
	)
	switch creds.Type {
	case AuthDeveloper:
		credType = eosLoginCredentialDeveloper
		idBytes = cStringBytes(creds.ID)
		tokBytes = cStringBytes(creds.Token)
	default:
		credType = eosLoginCredentialExchangeCode
		tokBytes = cStringBytes(creds.Token)
	}
	authCreds := eosAuthCredentials{
		apiVersion: eosAuthCredentialsAPILatest,
		id:         cStringPtr(idBytes),
		token:      cStringPtr(tokBytes),
		credType:   credType,
	}
	opts := eosAuthLoginOptions{
		apiVersion:  eosAuthLoginAPILatest,
		credentials: &authCreds,
		scopeFlags:  eosAuthScopeBasicProfile | eosAuthScopeFriendsList | eosAuthScopePresence,
	}
	token := d.registerCallback(func(code int32, data unsafe.Pointer) {
		if code != eosResultSuccess {
			done(Player{}, d.resultErr("EOS_Auth_Login", code))
			return
		}
		info := (*eosAuthLoginCallbackInfo)(data)
		d.epicAccountID = info.localUserID
		d.connectAfterAuth(info.localUserID, done)
	})
	d.authLogin(d.hAuth, &opts, token, completionTrampoline())
	runtime.KeepAlive(idBytes)
	runtime.KeepAlive(tokBytes)
	runtime.KeepAlive(&authCreds)
	runtime.KeepAlive(&opts)
}

func (d *desktopDriver) connectAfterAuth(epicAccountID uintptr, done func(Player, error)) {
	if d.closed || d.hConnect == 0 || d.connectLogin == nil || d.authCopyIDToken == nil {
		done(Player{}, ErrUnavailable)
		return
	}
	copyOpts := eosAuthCopyIDTokenOptions{
		apiVersion: eosAuthCopyIDTokenAPILatest,
		accountID:  epicAccountID,
	}
	var idTok *eosAuthIDToken
	if res := d.authCopyIDToken(d.hAuth, &copyOpts, &idTok); res != eosResultSuccess || idTok == nil {
		err := d.resultErr("EOS_Auth_CopyIdToken", res)
		if err == nil {
			err = fmt.Errorf("eos: EOS_Auth_CopyIdToken returned null token")
		}
		done(Player{}, err)
		return
	}
	jwt := goStringFromPtr(idTok.jsonWebToken)
	if d.authIDTokenRelease != nil {
		d.authIDTokenRelease(idTok)
	}
	if jwt == "" {
		done(Player{}, ErrUnauthenticated)
		return
	}
	jwtBytes := cStringBytes(jwt)
	creds := eosConnectCredentials{
		apiVersion: eosConnectCredentialsAPILatest,
		token:      &jwtBytes[0],
		credType:   eosExternalCredentialEpicIDToken,
	}
	loginOpts := eosConnectLoginOptions{
		apiVersion:  eosConnectLoginAPILatest,
		credentials: &creds,
	}
	token := d.registerCallback(func(code int32, data unsafe.Pointer) {
		info := (*eosConnectLoginCallbackInfo)(data)
		if code == eosResultInvalidUser && info.continuanceToken != 0 && d.connectCreateUser != nil {
			createOpts := eosConnectCreateUserOptions{
				apiVersion:       eosConnectCreateUserAPILatest,
				continuanceToken: info.continuanceToken,
			}
			createToken := d.registerCallback(func(cCode int32, cData unsafe.Pointer) {
				if cCode != eosResultSuccess {
					done(Player{}, d.resultErr("EOS_Connect_CreateUser", cCode))
					return
				}
				cInfo := (*eosConnectCreateUserCallbackInfo)(cData)
				d.finishLogin(epicAccountID, cInfo.localUserID, done)
			})
			d.connectCreateUser(d.hConnect, &createOpts, createToken, completionTrampoline())
			runtime.KeepAlive(&createOpts)
			return
		}
		if code != eosResultSuccess {
			done(Player{}, d.resultErr("EOS_Connect_Login", code))
			return
		}
		d.finishLogin(epicAccountID, info.localUserID, done)
	})
	d.connectLogin(d.hConnect, &loginOpts, token, completionTrampoline())
	runtime.KeepAlive(jwtBytes)
	runtime.KeepAlive(&creds)
	runtime.KeepAlive(&loginOpts)
}

func (d *desktopDriver) finishLogin(epicAccountID, productUserID uintptr, done func(Player, error)) {
	if d.closed {
		done(Player{}, ErrClosed)
		return
	}
	d.epicAccountID = epicAccountID
	d.productUserID = productUserID
	puidStr := d.puidString(productUserID)
	eaidStr := d.epicAccountString(epicAccountID)
	display := d.queryDisplayName(epicAccountID)
	d.displayName = display
	done(Player{
		ProductUserID: puidStr,
		DisplayName:   display,
		EpicAccountID: eaidStr,
	}, nil)
}

func (d *desktopDriver) puidString(puid uintptr) string {
	if puid == 0 || d.productUserIDToString == nil {
		return ""
	}
	var buf [eosProductUserIDMaxLen + 1]byte
	n := int32(len(buf))
	if d.productUserIDToString(puid, &buf[0], &n) != eosResultSuccess {
		return ""
	}
	runtime.KeepAlive(&buf)
	return cStringFromSlice(buf[:])
}

func (d *desktopDriver) epicAccountString(accountID uintptr) string {
	if accountID == 0 || d.epicAccountIDToString == nil {
		return ""
	}
	var buf [eosEpicAccountIDMaxLen + 1]byte
	n := int32(len(buf))
	if d.epicAccountIDToString(accountID, &buf[0], &n) != eosResultSuccess {
		return ""
	}
	runtime.KeepAlive(&buf)
	return cStringFromSlice(buf[:])
}

func (d *desktopDriver) queryDisplayName(accountID uintptr) string {
	if d.hUserInfo == 0 || d.userInfoCopyUserInfo == nil || accountID == 0 {
		return ""
	}
	opts := eosUserInfoCopyUserInfoOptions{
		apiVersion:   eosUserInfoCopyUserInfoAPILatest,
		localUserID:  accountID,
		targetUserID: accountID,
	}
	var info *eosUserInfo
	if d.userInfoCopyUserInfo(d.hUserInfo, &opts, &info) != eosResultSuccess || info == nil {
		return ""
	}
	name := goStringFromPtr(info.displayName)
	if d.userInfoRelease != nil {
		d.userInfoRelease(info)
	}
	return name
}

func (d *desktopDriver) UnlockAchievement(id string, done func(error)) {
	if d.closed || d.hAchievements == 0 || d.achievementsUnlock == nil || d.productUserID == 0 {
		done(ErrUnavailable)
		return
	}
	idBytes := cStringBytes(id)
	idPtr := &idBytes[0]
	opts := eosAchievementsUnlockOptions{
		apiVersion:        eosAchievementsUnlockAchievementsAPILatest,
		userID:            d.productUserID,
		achievementIDs:    &idPtr,
		achievementsCount: 1,
	}
	token := d.registerCallback(func(code int32, _ unsafe.Pointer) {
		done(d.resultErr("EOS_Achievements_UnlockAchievements", code))
	})
	d.achievementsUnlock(d.hAchievements, &opts, token, completionTrampoline())
	runtime.KeepAlive(idBytes)
	runtime.KeepAlive(&idPtr)
	runtime.KeepAlive(&opts)
}

func (d *desktopDriver) ProgressAchievement(id string, percent float64, done func(error)) {
	if percent >= 100 {
		d.UnlockAchievement(id, done)
		return
	}
	amount := int32(math.Round(percent))
	if amount < 0 {
		amount = 0
	}
	d.IngestStat(id, amount, done)
}

func (d *desktopDriver) IngestStat(stat string, amount int32, done func(error)) {
	if d.closed || d.hStats == 0 || d.statsIngestStat == nil || d.productUserID == 0 {
		done(ErrUnavailable)
		return
	}
	statBytes := cStringBytes(stat)
	ingest := eosStatsIngestData{
		apiVersion:   eosStatsIngestDataAPILatest,
		statName:     &statBytes[0],
		ingestAmount: amount,
	}
	opts := eosStatsIngestStatOptions{
		apiVersion:   eosStatsIngestStatAPILatest,
		localUserID:  d.productUserID,
		stats:        &ingest,
		statsCount:   1,
		targetUserID: d.productUserID,
	}
	token := d.registerCallback(func(code int32, _ unsafe.Pointer) {
		done(d.resultErr("EOS_Stats_IngestStat", code))
	})
	d.statsIngestStat(d.hStats, &opts, token, completionTrampoline())
	runtime.KeepAlive(statBytes)
	runtime.KeepAlive(&ingest)
	runtime.KeepAlive(&opts)
}

func (d *desktopDriver) SubmitScore(board string, score int64, done func(error)) {
	if score < math.MinInt32 || score > math.MaxInt32 {
		done(ErrInvalidArgument)
		return
	}
	d.IngestStat(board, int32(score), done)
}

func (d *desktopDriver) QueryLeaderboard(board string, friends bool, limit int, done func([]LeaderboardEntry, error)) {
	if d.closed || d.hLeaderboards == 0 || d.productUserID == 0 {
		done(nil, ErrUnavailable)
		return
	}
	if friends {
		d.queryFriendsLeaderboard(board, limit, done)
		return
	}
	if d.lbQueryRanks == nil || d.lbGetRecordCount == nil || d.lbCopyRecordByIndex == nil {
		done(nil, ErrUnavailable)
		return
	}
	boardBytes := cStringBytes(board)
	opts := eosLeaderboardsQueryRanksOptions{
		apiVersion:    eosLeaderboardsQueryRanksAPILatest,
		leaderboardID: &boardBytes[0],
		localUserID:   d.productUserID,
	}
	token := d.registerCallback(func(code int32, _ unsafe.Pointer) {
		if code != eosResultSuccess {
			done(nil, d.resultErr("EOS_Leaderboards_QueryLeaderboardRanks", code))
			return
		}
		cntOpts := eosLeaderboardsGetRecordCountOptions{apiVersion: eosLeaderboardsGetRecordCountAPILatest}
		total := int(d.lbGetRecordCount(d.hLeaderboards, &cntOpts))
		n := min(total, limit)
		entries := make([]LeaderboardEntry, 0, n)
		for i := 0; i < n; i++ {
			cpOpts := eosLeaderboardsCopyRecordByIndexOptions{
				apiVersion:       eosLeaderboardsCopyRecordByIndexAPILatest,
				leaderboardIndex: uint32(i),
			}
			var rec *eosLeaderboardRecord
			if d.lbCopyRecordByIndex(d.hLeaderboards, &cpOpts, &rec) == eosResultSuccess && rec != nil {
				entries = append(entries, LeaderboardEntry{
					Rank:    int(rec.rank),
					UserID:  d.puidString(rec.userID),
					Display: goStringFromPtr(rec.userDisplayName),
					Score:   int64(rec.score),
				})
				if d.lbRecordRelease != nil {
					d.lbRecordRelease(rec)
				}
			}
		}
		done(entries, nil)
	})
	d.lbQueryRanks(d.hLeaderboards, &opts, token, completionTrampoline())
	runtime.KeepAlive(boardBytes)
	runtime.KeepAlive(&opts)
}

func (d *desktopDriver) queryFriendsLeaderboard(board string, limit int, done func([]LeaderboardEntry, error)) {
	if d.lbQueryDefinitions == nil || d.lbCopyDefinitionByID == nil || d.lbQueryUserScores == nil ||
		d.lbGetUserScoreCount == nil || d.lbCopyUserScoreByIndex == nil {
		done(nil, ErrUnavailable)
		return
	}
	defOpts := eosLeaderboardsQueryDefinitionsOptions{
		apiVersion:  eosLeaderboardsQueryDefinitionsAPILatest,
		startTime:   eosLeaderboardsTimeUndefined,
		endTime:     eosLeaderboardsTimeUndefined,
		localUserID: d.productUserID,
	}
	defToken := d.registerCallback(func(code int32, _ unsafe.Pointer) {
		if code != eosResultSuccess {
			done(nil, d.resultErr("EOS_Leaderboards_QueryLeaderboardDefinitions", code))
			return
		}
		boardBytes := cStringBytes(board)
		cpOpts := eosLeaderboardsCopyDefinitionByIDOptions{
			apiVersion:    eosLeaderboardsCopyDefinitionByIDAPILatest,
			leaderboardID: &boardBytes[0],
		}
		var def *eosLeaderboardDefinition
		statName := board
		agg := eosLeaderboardAggregationMax
		if d.lbCopyDefinitionByID(d.hLeaderboards, &cpOpts, &def) == eosResultSuccess && def != nil {
			if s := goStringFromPtr(def.statName); s != "" {
				statName = s
			}
			agg = def.aggregation
			if d.lbDefinitionRelease != nil {
				d.lbDefinitionRelease(def)
			}
		}
		runtime.KeepAlive(boardBytes)
		d.collectFriendPUIDs(func(puids []uintptr) {
			d.queryUserScoresForBoard(statName, agg, puids, limit, done)
		})
	})
	d.lbQueryDefinitions(d.hLeaderboards, &defOpts, defToken, completionTrampoline())
	runtime.KeepAlive(&defOpts)
}

func (d *desktopDriver) collectFriendPUIDs(fn func(puids []uintptr)) {
	base := []uintptr{d.productUserID}
	if d.hFriends == 0 || d.epicAccountID == 0 || d.friendsQueryFriends == nil ||
		d.friendsGetFriendsCount == nil || d.friendsGetFriendAtIndex == nil ||
		d.connectQueryExtMappings == nil || d.connectGetExtMapping == nil {
		fn(base)
		return
	}
	qOpts := eosFriendsQueryFriendsOptions{
		apiVersion:  eosFriendsQueryFriendsAPILatest,
		localUserID: d.epicAccountID,
	}
	qToken := d.registerCallback(func(code int32, _ unsafe.Pointer) {
		if code != eosResultSuccess {
			fn(base)
			return
		}
		cntOpts := eosFriendsGetFriendsCountOptions{
			apiVersion:  eosFriendsGetFriendsCountAPILatest,
			localUserID: d.epicAccountID,
		}
		count := int(d.friendsGetFriendsCount(d.hFriends, &cntOpts))
		if count <= 0 {
			fn(base)
			return
		}
		extIDs := make([][]byte, 0, count)
		extPtrs := make([]*byte, 0, count)
		for i := 0; i < count; i++ {
			idxOpts := eosFriendsGetFriendAtIndexOptions{
				apiVersion:  eosFriendsGetFriendAtIndexAPILatest,
				localUserID: d.epicAccountID,
				index:       int32(i),
			}
			fid := d.friendsGetFriendAtIndex(d.hFriends, &idxOpts)
			if s := d.epicAccountString(fid); s != "" {
				b := cStringBytes(s)
				extIDs = append(extIDs, b)
				extPtrs = append(extPtrs, &b[0])
			}
		}
		if len(extPtrs) == 0 {
			fn(base)
			return
		}
		mapOpts := eosConnectQueryExternalAccountMappingsOptions{
			apiVersion:             eosConnectQueryExternalMappingsAPILatest,
			localUserID:            d.productUserID,
			accountIDType:          eosExternalAccountEpic,
			externalAccountIDs:     &extPtrs[0],
			externalAccountIDCount: uint32(len(extPtrs)),
		}
		mapToken := d.registerCallback(func(mCode int32, _ unsafe.Pointer) {
			puids := slices.Clone(base)
			if mCode == eosResultSuccess {
				for _, b := range extIDs {
					getOpts := eosConnectGetExternalAccountMappingOptions{
						apiVersion:       eosConnectGetExternalMappingAPILatest,
						localUserID:      d.productUserID,
						accountIDType:    eosExternalAccountEpic,
						targetExternalID: &b[0],
					}
					if p := d.connectGetExtMapping(d.hConnect, &getOpts); p != 0 && !slices.Contains(puids, p) {
						puids = append(puids, p)
					}
				}
			}
			runtime.KeepAlive(extIDs)
			fn(puids)
		})
		d.connectQueryExtMappings(d.hConnect, &mapOpts, mapToken, completionTrampoline())
		runtime.KeepAlive(extPtrs)
		runtime.KeepAlive(&mapOpts)
	})
	d.friendsQueryFriends(d.hFriends, &qOpts, qToken, completionTrampoline())
	runtime.KeepAlive(&qOpts)
}

func (d *desktopDriver) queryUserScoresForBoard(statName string, agg int32, puids []uintptr, limit int, done func([]LeaderboardEntry, error)) {
	if d.closed {
		done(nil, ErrClosed)
		return
	}
	if len(puids) == 0 {
		done(nil, nil)
		return
	}
	statBytes := cStringBytes(statName)
	statInfo := eosLeaderboardsUserScoresStatInfo{
		apiVersion:  eosLeaderboardsUserScoresStatInfoAPILatest,
		statName:    &statBytes[0],
		aggregation: agg,
	}
	qOpts := eosLeaderboardsQueryUserScoresOptions{
		apiVersion:    eosLeaderboardsQueryUserScoresAPILatest,
		userIDs:       &puids[0],
		userIDsCount:  uint32(len(puids)),
		statInfo:      &statInfo,
		statInfoCount: 1,
		startTime:     eosLeaderboardsTimeUndefined,
		endTime:       eosLeaderboardsTimeUndefined,
		localUserID:   d.productUserID,
	}
	qToken := d.registerCallback(func(code int32, _ unsafe.Pointer) {
		if code != eosResultSuccess {
			done(nil, d.resultErr("EOS_Leaderboards_QueryLeaderboardUserScores", code))
			return
		}
		cntOpts := eosLeaderboardsGetUserScoreCountOptions{
			apiVersion: eosLeaderboardsGetUserScoreCountAPILatest,
			statName:   &statBytes[0],
		}
		total := int(d.lbGetUserScoreCount(d.hLeaderboards, &cntOpts))
		entries := make([]LeaderboardEntry, 0, total)
		for i := 0; i < total; i++ {
			cpOpts := eosLeaderboardsCopyUserScoreByIndexOptions{
				apiVersion:     eosLeaderboardsCopyUserScoreByIndexAPILatest,
				userScoreIndex: uint32(i),
				statName:       &statBytes[0],
			}
			var us *eosLeaderboardUserScore
			if d.lbCopyUserScoreByIndex(d.hLeaderboards, &cpOpts, &us) == eosResultSuccess && us != nil {
				entries = append(entries, LeaderboardEntry{
					UserID: d.puidString(us.userID),
					Score:  int64(us.score),
				})
				if d.lbUserScoreRelease != nil {
					d.lbUserScoreRelease(us)
				}
			}
		}
		runtime.KeepAlive(statBytes)
		slices.SortStableFunc(entries, func(a, b LeaderboardEntry) int {
			if a.Score != b.Score {
				if agg == eosLeaderboardAggregationMin {
					if a.Score < b.Score {
						return -1
					}
					return 1
				}
				if a.Score > b.Score {
					return -1
				}
				return 1
			}
			return strings.Compare(a.UserID, b.UserID)
		})
		for i := range entries {
			entries[i].Rank = i + 1
		}
		if len(entries) > limit {
			entries = entries[:limit]
		}
		done(entries, nil)
	})
	d.lbQueryUserScores(d.hLeaderboards, &qOpts, qToken, completionTrampoline())
	runtime.KeepAlive(statBytes)
	runtime.KeepAlive(puids)
	runtime.KeepAlive(&statInfo)
	runtime.KeepAlive(&qOpts)
}

func (d *desktopDriver) SetPresence(details, status string, done func(error)) {
	richText := status
	if details != "" && status != "" {
		richText = details + " - " + status
	} else if details != "" {
		richText = details
	}
	d.SetRichPresence(PresenceUpdate{RichText: richText}, done)
}

func (d *desktopDriver) SetRichPresence(update PresenceUpdate, done func(error)) {
	d.applyPresence(eosPresenceStatusOnline, update, done)
}

func (d *desktopDriver) ClearPresence(done func(error)) {
	d.applyPresence(eosPresenceStatusOnline, PresenceUpdate{}, done)
}

func (d *desktopDriver) applyPresence(status int32, update PresenceUpdate, done func(error)) {
	if d.closed || d.hPresence == 0 || d.epicAccountID == 0 || d.presenceCreateMod == nil || d.presenceSetPresence == nil {
		done(ErrUnavailable)
		return
	}
	createOpts := eosPresenceCreateModOptions{
		apiVersion:  eosPresenceCreateModificationAPILatest,
		localUserID: d.epicAccountID,
	}
	var mod uintptr
	if res := d.presenceCreateMod(d.hPresence, &createOpts, &mod); res != eosResultSuccess || mod == 0 {
		err := d.resultErr("EOS_Presence_CreatePresenceModification", res)
		if err == nil {
			err = fmt.Errorf("eos: EOS_Presence_CreatePresenceModification returned null handle")
		}
		done(err)
		return
	}
	defer func() {
		if d.presenceModRelease != nil && mod != 0 {
			d.presenceModRelease(mod)
		}
	}()

	if d.presenceModSetStatus != nil {
		stOpts := eosPresenceModSetStatusOptions{
			apiVersion: eosPresenceModSetStatusAPILatest,
			status:     status,
		}
		if res := d.presenceModSetStatus(mod, &stOpts); res != eosResultSuccess {
			done(d.resultErr("EOS_PresenceModification_SetStatus", res))
			return
		}
	}
	if d.presenceModSetRichText != nil {
		rtBytes := cStringBytes(update.RichText)
		rtOpts := eosPresenceModSetRawRichTextOptions{
			apiVersion: eosPresenceModSetRawRichTextAPILatest,
			richText:   &rtBytes[0],
		}
		res := d.presenceModSetRichText(mod, &rtOpts)
		runtime.KeepAlive(rtBytes)
		if res != eosResultSuccess {
			done(d.resultErr("EOS_PresenceModification_SetRawRichText", res))
			return
		}
	}
	if d.presenceModSetJoinInfo != nil {
		jiBytes := cStringBytes(update.JoinInfo)
		jiOpts := eosPresenceModSetJoinInfoOptions{
			apiVersion: eosPresenceModSetJoinInfoAPILatest,
			joinInfo:   &jiBytes[0],
		}
		res := d.presenceModSetJoinInfo(mod, &jiOpts)
		runtime.KeepAlive(jiBytes)
		if res != eosResultSuccess {
			done(d.resultErr("EOS_PresenceModification_SetJoinInfo", res))
			return
		}
	}
	if len(update.Data) > 0 && d.presenceModSetData != nil {
		keys := make([]string, 0, len(update.Data))
		for k := range update.Data {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		keyBufs := make([][]byte, len(keys))
		valBufs := make([][]byte, len(keys))
		recs := make([]eosPresenceDataRecord, len(keys))
		for i, k := range keys {
			keyBufs[i] = cStringBytes(k)
			valBufs[i] = cStringBytes(update.Data[k])
			recs[i] = eosPresenceDataRecord{
				apiVersion: eosPresenceDataRecordAPILatest,
				key:        &keyBufs[i][0],
				value:      &valBufs[i][0],
			}
		}
		dataOpts := eosPresenceModSetDataOptions{
			apiVersion:   eosPresenceModSetDataAPILatest,
			recordsCount: int32(len(recs)),
			records:      &recs[0],
		}
		res := d.presenceModSetData(mod, &dataOpts)
		runtime.KeepAlive(keyBufs)
		runtime.KeepAlive(valBufs)
		runtime.KeepAlive(recs)
		if res != eosResultSuccess {
			done(d.resultErr("EOS_PresenceModification_SetData", res))
			return
		}
	}

	setOpts := eosPresenceSetPresenceOptions{
		apiVersion:                 eosPresenceSetPresenceAPILatest,
		localUserID:                d.epicAccountID,
		presenceModificationHandle: mod,
	}
	token := d.registerCallback(func(code int32, _ unsafe.Pointer) {
		done(d.resultErr("EOS_Presence_SetPresence", code))
	})
	d.presenceSetPresence(d.hPresence, &setOpts, token, completionTrampoline())
	runtime.KeepAlive(&setOpts)
}

func (d *desktopDriver) Tick() {
	if !d.closed && d.platform != 0 && d.eosPlatformTick != nil {
		d.eosPlatformTick(d.platform)
	}
}

func (d *desktopDriver) Close() error {
	if d.closed {
		return nil
	}
	d.closed = true
	globalCallbacks.removeOwner(d.ownerID)
	if d.platform != 0 && d.eosPlatformRelease != nil {
		d.eosPlatformRelease(d.platform)
		d.platform = 0
	}
	if d.didInit && d.eosShutdown != nil {
		d.eosShutdown()
		d.didInit = false
	}
	if d.lib != nil {
		err := d.lib.close()
		d.lib = nil
		return err
	}
	return nil
}

func cStringBytes(s string) []byte {
	if idx := strings.IndexByte(s, 0); idx >= 0 {
		s = s[:idx]
	}
	b := make([]byte, len(s)+1)
	copy(b, s)
	return b
}

func optCStringBytes(s string) []byte {
	if s == "" {
		return nil
	}
	return cStringBytes(s)
}

func cStringPtr(b []byte) *byte {
	if len(b) == 0 {
		return nil
	}
	return &b[0]
}

func cStringFromSlice(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

func goStringFromPtr(p *byte) string {
	if p == nil {
		return ""
	}
	const maxLen = 16384
	var out []byte
	base := unsafe.Pointer(p)
	for i := 0; i < maxLen; i++ {
		b := *(*byte)(unsafe.Add(base, i))
		if b == 0 {
			break
		}
		out = append(out, b)
	}
	return string(out)
}
