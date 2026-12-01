package netplay

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// Code identifies the outcome of a request/response RPC call.
// Built-in status codes occupy 0..999; games define application-specific codes
// starting at CodeCustomMin (1000).
type Code uint16

const (
	// CodeOK indicates the RPC completed successfully.
	CodeOK Code = 0
	// CodeInvalidArgument indicates the caller passed invalid parameters or a malformed request payload.
	CodeInvalidArgument Code = 1
	// CodeNotFound indicates the requested method or resource was not found.
	CodeNotFound Code = 2
	// CodePermissionDenied indicates the caller does not have permission for the operation.
	CodePermissionDenied Code = 3
	// CodeRateLimited indicates the caller exceeded a rate limit and should back off.
	CodeRateLimited Code = 4
	// CodeUnavailable indicates the target peer, service, or session is currently unavailable.
	CodeUnavailable Code = 5
	// CodeDeadlineExceeded indicates the RPC deadline expired before a response arrived.
	CodeDeadlineExceeded Code = 6
	// CodeInternal indicates an unexpected server-side failure; internal details are never sent to the client.
	CodeInternal Code = 7

	// CodeCustomMin is the smallest status code reserved for game-specific RPC error codes.
	CodeCustomMin Code = 1000
)

// String returns the status code's human-readable name.
func (c Code) String() string {
	switch c {
	case CodeOK:
		return "ok"
	case CodeInvalidArgument:
		return "invalid argument"
	case CodeNotFound:
		return "not found"
	case CodePermissionDenied:
		return "permission denied"
	case CodeRateLimited:
		return "rate limited"
	case CodeUnavailable:
		return "unavailable"
	case CodeDeadlineExceeded:
		return "deadline exceeded"
	case CodeInternal:
		return "internal"
	default:
		return "code(" + strconv.FormatUint(uint64(c), 10) + ")"
	}
}

// Status is a structured RPC error carrying a stable status Code and an optional
// human-readable Message. Returning a *Status from a Serve handler transmits its
// code and message to the caller; any other non-nil error maps to CodeInternal
// with an empty message so server internals never leak.
type Status struct {
	Code    Code
	Message string
}

// StatusError constructs a *Status error carrying code and message.
func StatusError(code Code, message string) *Status {
	return &Status{Code: code, Message: message}
}

// StatusCode returns the RPC status code for err: CodeOK when err is nil,
// st.Code when err matches *Status via errors.As, and CodeInternal otherwise.
func StatusCode(err error) Code {
	if err == nil {
		return CodeOK
	}
	var st *Status
	if errors.As(err, &st) && st != nil {
		return st.Code
	}
	return CodeInternal
}

// Error implements error.
func (s *Status) Error() string {
	if s == nil {
		return "net: rpc: ok"
	}
	if s.Message == "" {
		return "net: rpc: " + s.Code.String()
	}
	return "net: rpc: " + s.Code.String() + ": " + s.Message
}

// Is matches context.DeadlineExceeded when s.Code == CodeDeadlineExceeded, and
// matches a target *Status with the same Code (and matching Message when target.Message is non-empty).
func (s *Status) Is(target error) bool {
	if s == nil {
		return false
	}
	if s.Code == CodeDeadlineExceeded && target == context.DeadlineExceeded {
		return true
	}
	if t, ok := target.(*Status); ok && t != nil {
		return s.Code == t.Code && (t.Message == "" || s.Message == t.Message)
	}
	return false
}

const (
	// DefaultRPCTimeout is the deadline applied by Call when CallOptions.Timeout is zero.
	DefaultRPCTimeout = 5 * time.Second
	// DefaultRPCCacheSize is the default number of recent RPC responses retained per peer for deduplication.
	DefaultRPCCacheSize = 64
	// MaxStatusMessageBytes caps the UTF-8 byte length of Status.Message on the wire.
	MaxStatusMessageBytes = 1024
)

// CallOptions configures one outgoing RPC call.
type CallOptions struct {
	// Timeout bounds how long Call waits for a response on the Router's clock.
	// Zero uses DefaultRPCTimeout (5s); a negative value disables the deadline.
	Timeout time.Duration
}

// RPCStats reports RPC counters and cache occupancy for a Router.
type RPCStats struct {
	// RequestsHandled counts fresh server-side RPC handler executions.
	RequestsHandled uint64
	// CacheHits counts duplicate requests answered from the per-peer deduplication cache without re-running the handler.
	CacheHits uint64
	// CacheEvictions counts cached per-peer results evicted to stay within the configured cache capacity.
	CacheEvictions uint64
	// CallsSent counts initial outgoing RPC requests transmitted.
	CallsSent uint64
	// CallsResent counts pending outgoing RPC requests retransmitted with their original IDs after a resume.
	CallsResent uint64
	// CallsTimedOut counts outgoing RPC calls expired by their deadline.
	CallsTimedOut uint64
	// PendingCalls is the number of outgoing RPC calls currently awaiting a response.
	PendingCalls int
	// CachedPeers is the number of remote peers with at least one entry in the server deduplication cache.
	CachedPeers int
	// CachedEntries is the total number of entries held across all per-peer deduplication caches.
	CachedEntries int
}

// AppendRPCRequest appends the binary RPC request payload (methodID, requestID, body)
// to dst without the leading KindRPCRequest router envelope.
func AppendRPCRequest(dst []byte, method MessageID, requestID uint64, body []byte) []byte {
	dst = binary.AppendUvarint(dst, uint64(method))
	dst = binary.AppendUvarint(dst, requestID)
	dst = append(dst, body...)
	return dst
}

// DecodeRPCRequest parses an RPC request payload (after stripping KindRPCRequest)
// and returns the method ID, monotonic request ID, and a zero-copy view of body.
// It returns ErrInvalidPacket if any varint is invalid, method is in the reserved
// range (<= ReservedMessageIDMax), or requestID is 0.
func DecodeRPCRequest(src []byte) (method MessageID, requestID uint64, body []byte, err error) {
	rawMethod, n1 := binary.Uvarint(src)
	if n1 <= 0 || rawMethod <= uint64(ReservedMessageIDMax) {
		return 0, 0, nil, ErrInvalidPacket
	}
	reqID, n2 := binary.Uvarint(src[n1:])
	if n2 <= 0 || reqID == 0 {
		return 0, 0, nil, ErrInvalidPacket
	}
	return MessageID(rawMethod), reqID, src[n1+n2:], nil
}

// AppendRPCResponse appends the binary RPC response payload (requestID, code,
// length-prefixed UTF-8 message truncated to MaxStatusMessageBytes, and body)
// to dst without the leading KindRPCResponse router envelope.
func AppendRPCResponse(dst []byte, requestID uint64, code Code, message string, body []byte) []byte {
	msg := truncateReason(message, MaxStatusMessageBytes)
	dst = binary.AppendUvarint(dst, requestID)
	dst = binary.AppendUvarint(dst, uint64(code))
	dst = binary.AppendUvarint(dst, uint64(len(msg)))
	dst = append(dst, msg...)
	dst = append(dst, body...)
	return dst
}

// DecodeRPCResponse parses an RPC response payload (after stripping KindRPCResponse)
// and returns the request ID, status code, message, and a zero-copy view of body.
// It returns ErrInvalidPacket if any varint is invalid, requestID is 0, code exceeds
// uint16, or message length exceeds MaxStatusMessageBytes or the remaining payload.
func DecodeRPCResponse(src []byte) (requestID uint64, code Code, message string, body []byte, err error) {
	reqID, n1 := binary.Uvarint(src)
	if n1 <= 0 || reqID == 0 {
		return 0, 0, "", nil, ErrInvalidPacket
	}
	rawCode, n2 := binary.Uvarint(src[n1:])
	if n2 <= 0 || rawCode > math.MaxUint16 {
		return 0, 0, "", nil, ErrInvalidPacket
	}
	msgLen, n3 := binary.Uvarint(src[n1+n2:])
	if n3 <= 0 || msgLen > MaxStatusMessageBytes {
		return 0, 0, "", nil, ErrInvalidPacket
	}
	off := n1 + n2 + n3
	if uint64(len(src)-off) < msgLen {
		return 0, 0, "", nil, ErrInvalidPacket
	}
	var msg string
	if msgLen > 0 {
		msg = string(src[off : off+int(msgLen)])
	}
	return reqID, Code(rawCode), msg, src[off+int(msgLen):], nil
}

type rpcConnObserver interface {
	State() ConnState
	Resumed() bool
	rpcResumes() uint64
	relayAdmissions() uint64
}

type rpcStateObserver interface {
	State() ConnState
	Resumed() bool
}

type rpcCallKey struct {
	peer PeerID
	id   uint64
}

type rpcMethodHandler func(from PeerID, body []byte) (respBody []byte, err error)

type rpcPendingCall struct {
	key      rpcCallKey
	payload  []byte
	deadline time.Time
	deliver  func(code Code, message string, body []byte)
}

type rpcReadyCompletion struct {
	deliver func(code Code, message string, body []byte)
	code    Code
	message string
}

type rpcPeerCache struct {
	entries map[uint64][]byte
	order   fifo[uint64]
}

type rpcState struct {
	mu       sync.Mutex
	methods  map[MessageID]rpcMethodHandler
	cacheCap int // 0 means DefaultRPCCacheSize; < 0 disables caching
	caches   map[PeerID]*rpcPeerCache

	nextReqID map[PeerID]uint64
	pending   map[rpcCallKey]*rpcPendingCall
	ready     []rpcReadyCompletion

	obsInited      bool
	lastResumes    uint64
	lastAdmissions uint64
	lastConnState  ConnState
	seenOpen       bool

	pendingCount    atomic.Int64
	readyCount      atomic.Int64
	requestsHandled atomic.Uint64
	cacheHits       atomic.Uint64
	cacheEvictions  atomic.Uint64
	callsSent       atomic.Uint64
	callsResent     atomic.Uint64
	callsTimedOut   atomic.Uint64
}

func newRPCState(tx Transport) *rpcState {
	s := &rpcState{
		methods:   make(map[MessageID]rpcMethodHandler),
		caches:    make(map[PeerID]*rpcPeerCache),
		nextReqID: make(map[PeerID]uint64),
		pending:   make(map[rpcCallKey]*rpcPendingCall),
	}
	s.initObserverLocked(tx)
	return s
}

func (s *rpcState) initObserverLocked(tx Transport) {
	if s.obsInited || tx == nil {
		return
	}
	s.obsInited = true
	if obs, ok := tx.(rpcConnObserver); ok {
		s.lastConnState = obs.State()
		s.lastResumes = obs.rpcResumes()
		s.lastAdmissions = obs.relayAdmissions()
		s.seenOpen = s.lastConnState == ConnOpen
		return
	}
	if so, ok := tx.(rpcStateObserver); ok {
		s.lastConnState = so.State()
		s.seenOpen = s.lastConnState == ConnOpen
	}
}

func (s *rpcState) resolvedCacheCapLocked() int {
	return resolveLimit(s.cacheCap, DefaultRPCCacheSize)
}

func (s *rpcState) close() {
	s.mu.Lock()
	clear(s.pending)
	s.ready = nil
	clear(s.caches)
	clear(s.nextReqID)
	s.pendingCount.Store(0)
	s.readyCount.Store(0)
	s.mu.Unlock()
}

func (r *Router) ensureRPC() *rpcState {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ensureRPCLocked()
}

func (r *Router) ensureRPCLocked() *rpcState {
	if r.rpc == nil {
		r.rpc = newRPCState(r.tx)
		r.rpcActive.Store(true)
	}
	return r.rpc
}

func (r *Router) ensureRPCRouteLocked(id MessageID, base Handler) {
	if existing := r.lookupLocked(id); existing != nil {
		if existing.sub != nil {
			panic(fmt.Sprintf("netplay: duplicate route for message ID %d", id))
		}
		return
	}
	entry := &routeEntry{
		id:     id,
		base:   base,
		closed: r.closed.Load(),
	}
	entry.wrapped = r.wrapLocked(entry.base)
	r.storeLocked(id, entry)
}

// SetRPCCacheSize sets the maximum number of recent RPC results cached per peer
// for request deduplication on r.
// Zero uses DefaultRPCCacheSize (64); a negative value disables caching.
// Lowering the limit evicts each peer's oldest cached entries immediately.
func (r *Router) SetRPCCacheSize(n int) {
	if r == nil {
		return
	}
	s := r.ensureRPC()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cacheCap = n
	limit := s.resolvedCacheCapLocked()
	if limit == 0 {
		for _, pc := range s.caches {
			s.cacheEvictions.Add(uint64(len(pc.entries)))
		}
		clear(s.caches)
		return
	}
	for peer, pc := range s.caches {
		s.trimPeerCacheLocked(pc, limit)
		if len(pc.entries) == 0 {
			delete(s.caches, peer)
		}
	}
}

func (s *rpcState) trimPeerCacheLocked(pc *rpcPeerCache, limit int) {
	for len(pc.entries) > limit {
		oldID, ok := pc.order.pop()
		if !ok {
			break
		}
		if _, exists := pc.entries[oldID]; exists {
			delete(pc.entries, oldID)
			s.cacheEvictions.Add(1)
		}
	}
}

// HandlePeerEvent updates r's RPC state for a peer lifecycle event.
// On PeerLeft, it clears the peer's server deduplication cache and queues
// CodeUnavailable for any pending outgoing calls to that peer (delivered on the
// next Poll). On PeerResumed, it resends pending outgoing calls to that peer
// (or all peers when ev.Peer is PeerBroadcast) with their original request IDs.
//
// Callers that drain PeerEvents via Router.NextEvent get this automatically;
// callers that drain NextEvent on the underlying transport directly (or tests
// using LoopbackHub) call HandlePeerEvent for each lifecycle event.
func (r *Router) HandlePeerEvent(ev PeerEvent) {
	if r == nil || !r.rpcActive.Load() {
		return
	}
	r.mu.RLock()
	s := r.rpc
	r.mu.RUnlock()
	if s == nil {
		return
	}
	switch ev.Kind {
	case PeerLeft:
		s.mu.Lock()
		delete(s.caches, ev.Peer)
		delete(s.nextReqID, ev.Peer)
		var failed []*rpcPendingCall
		for key, call := range s.pending {
			if key.peer == ev.Peer {
				failed = append(failed, call)
				delete(s.pending, key)
			}
		}
		if len(failed) > 0 {
			slices.SortFunc(failed, comparePendingCalls)
			for _, call := range failed {
				s.ready = append(s.ready, rpcReadyCompletion{
					deliver: call.deliver,
					code:    CodeUnavailable,
					message: "peer left",
				})
			}
			s.pendingCount.Store(int64(len(s.pending)))
			s.readyCount.Store(int64(len(s.ready)))
		}
		s.mu.Unlock()
	case PeerResumed:
		r.rpcResendPending(ev.Peer)
	}
}

// RPCStats returns a snapshot of RPC counters and cache occupancy for r.
func (r *Router) RPCStats() RPCStats {
	if r == nil || !r.rpcActive.Load() {
		return RPCStats{}
	}
	r.mu.RLock()
	s := r.rpc
	r.mu.RUnlock()
	if s == nil {
		return RPCStats{}
	}
	s.mu.Lock()
	pending := len(s.pending)
	cachedPeers := len(s.caches)
	cachedEntries := 0
	for _, pc := range s.caches {
		cachedEntries += len(pc.entries)
	}
	s.mu.Unlock()
	return RPCStats{
		RequestsHandled: s.requestsHandled.Load(),
		CacheHits:       s.cacheHits.Load(),
		CacheEvictions:  s.cacheEvictions.Load(),
		CallsSent:       s.callsSent.Load(),
		CallsResent:     s.callsResent.Load(),
		CallsTimedOut:   s.callsTimedOut.Load(),
		PendingCalls:    pending,
		CachedPeers:     cachedPeers,
		CachedEntries:   cachedEntries,
	}
}

// ServeRaw registers a raw byte-slice RPC handler for method (>= 16) on r.
// The handler runs from Router.Poll on the match tick.
//
// Returning a *Status sends its Code and Message back to the caller; returning
// any other non-nil error sends CodeInternal with an empty message so server
// internals never leak (while reporting the error to Router.SetOnError).
// Results are cached per peer (up to SetRPCCacheSize, default 64) keyed by
// request ID so retries after resume return the cached response without
// running fn again.
//
// ServeRaw panics if r or fn is nil, if method is 0 or <= ReservedMessageIDMax,
// or if method is already registered for RPC on r.
func (r *Router) ServeRaw(method MessageID, fn func(from PeerID, body []byte) ([]byte, error)) {
	if r == nil {
		panic("netplay: Router.ServeRaw called on nil Router")
	}
	if method == 0 {
		panic("netplay: RPC method ID must be non-zero")
	}
	if method <= ReservedMessageIDMax {
		panic(fmt.Sprintf("netplay: RPC method ID %d is in reserved range 1..%d", method, ReservedMessageIDMax))
	}
	if fn == nil {
		panic("netplay: RPC handler must not be nil")
	}
	r.mu.Lock()
	s := r.ensureRPCLocked()
	r.ensureRPCRouteLocked(KindRPCRequest, r.handleRPCRequest)
	r.mu.Unlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.methods[method]; exists {
		panic(fmt.Sprintf("netplay: duplicate RPC handler for method ID %d", method))
	}
	s.methods[method] = fn
}

// Serve registers a typed request/response RPC handler for method (>= 16) on r.
// PReq must be a pointer to Req implementing WireDecoder, and PRes must be a
// pointer to Res implementing WireEncoder (such as types generated by game wire).
//
// The handler runs from Router.Poll on the match tick. Access to the reusable
// decoded request value is serialized per method ID so concurrent Dispatch calls
// remain race-free; fn must copy any request slice it retains past its return.
//
// Returning a *Status sends its Code and Message to the caller; any other
// non-nil error maps to CodeInternal with an empty message so server internals
// never leak. Results are cached per peer by request ID so retries after resume
// return the cached response without executing fn again.
//
// Serve panics if r or fn is nil, if method is 0 or <= ReservedMessageIDMax,
// or if method is already registered for RPC on r.
func Serve[Req any, Res any, PReq interface {
	*Req
	WireDecoder
}, PRes interface {
	*Res
	WireEncoder
}](r *Router, method MessageID, fn func(from PeerID, req PReq) (PRes, error)) {
	if fn == nil {
		panic("netplay: RPC handler must not be nil")
	}
	var mu sync.Mutex
	var reqVal Req
	reqPtr := PReq(&reqVal)
	r.ServeRaw(method, func(from PeerID, body []byte) ([]byte, error) {
		mu.Lock()
		defer mu.Unlock()
		n, err := reqPtr.DecodeWire(body)
		if err != nil || n != len(body) {
			return nil, StatusError(CodeInvalidArgument, "invalid request payload")
		}
		res, err := fn(from, reqPtr)
		if err != nil {
			return nil, err
		}
		if res == nil {
			var zero Res
			res = PRes(&zero)
		}
		return res.AppendWire(nil), nil
	})
}

func (r *Router) handleRPCRequest(_ MessageID, pkt Packet) error {
	method, reqID, body, err := DecodeRPCRequest(pkt.Payload)
	if err != nil {
		return err
	}
	r.mu.RLock()
	s := r.rpc
	r.mu.RUnlock()
	if s == nil {
		return ErrClosed
	}

	// Fast path: check per-peer dedup cache before running any handler.
	s.mu.Lock()
	if pc := s.caches[pkt.From]; pc != nil {
		if cached, ok := pc.entries[reqID]; ok {
			s.cacheHits.Add(1)
			s.mu.Unlock()
			_ = r.SendRaw(pkt.From, ChannelReliableOrdered, KindRPCResponse, cached)
			return nil
		}
	}
	handler := s.methods[method]
	s.mu.Unlock()

	if handler == nil {
		resp := AppendRPCResponse(nil, reqID, CodeNotFound, "unknown method", nil)
		_ = r.SendRaw(pkt.From, ChannelReliableOrdered, KindRPCResponse, resp)
		return nil
	}

	s.requestsHandled.Add(1)
	respBody, herr := handler(pkt.From, body)

	var (
		code       Code
		msg        string
		encodedRes []byte
		reportErr  error
	)
	if herr == nil {
		code = CodeOK
		encodedRes = respBody
	} else {
		var st *Status
		if errors.As(herr, &st) && st != nil && st.Code != CodeOK {
			code = st.Code
			msg = st.Message
		} else {
			// Plain error (or invalid CodeOK error): never leak server internals.
			code = CodeInternal
			msg = ""
			reportErr = herr
		}
	}

	respPayload := AppendRPCResponse(nil, reqID, code, msg, encodedRes)

	// Store in per-peer dedup cache before sending so a response lost to
	// ErrDisconnected or a dropped link is still served on retry after resume.
	s.mu.Lock()
	if !r.closed.Load() {
		if limit := s.resolvedCacheCapLocked(); limit > 0 {
			pc := s.caches[pkt.From]
			if pc == nil {
				pc = &rpcPeerCache{entries: make(map[uint64][]byte)}
				s.caches[pkt.From] = pc
			}
			if _, exists := pc.entries[reqID]; !exists {
				s.trimPeerCacheLocked(pc, limit-1)
				pc.entries[reqID] = respPayload
				pc.order.push(reqID)
			}
		}
	}
	s.mu.Unlock()

	_ = r.SendRaw(pkt.From, ChannelReliableOrdered, KindRPCResponse, respPayload)
	return reportErr
}

// rpcReplyMiddlewareStatus sends an immediate RPC error response when Router.Use
// middleware short-circuits a KindRPCRequest with a *Status error. Middleware
// rejections are not cached so the caller can retry once allowed (e.g. after a
// rate-limit window clears).
func (r *Router) rpcReplyMiddlewareStatus(pkt Packet, err error) {
	var st *Status
	if !errors.As(err, &st) || st == nil || st.Code == CodeOK {
		return
	}
	_, reqID, _, derr := DecodeRPCRequest(pkt.Payload)
	if derr != nil {
		return
	}
	resp := AppendRPCResponse(nil, reqID, st.Code, st.Message, nil)
	_ = r.SendRaw(pkt.From, ChannelReliableOrdered, KindRPCResponse, resp)
}

// CallRaw sends a raw RPC request for method (>= 16) to peer on ChannelReliableOrdered.
// It never blocks; done runs from Router.Poll on a later tick with either the
// response payload and nil error, or nil payload and a *Status error.
func (r *Router) CallRaw(to PeerID, method MessageID, body []byte, opts CallOptions, done func(body []byte, err error)) {
	if r == nil {
		panic("netplay: Router.CallRaw called on nil Router")
	}
	deliver := func(code Code, message string, respBody []byte) {
		if done == nil {
			return
		}
		if code != CodeOK {
			done(nil, &Status{Code: code, Message: message})
			return
		}
		out := make([]byte, len(respBody))
		copy(out, respBody)
		done(out, nil)
	}
	r.startCall(to, method, body, opts, deliver)
}

// Call sends a typed RPC request for method (>= 16) to peer on ChannelReliableOrdered.
// PReq must be a pointer to Req implementing WireEncoder, and PRes must be a
// pointer to Res implementing WireDecoder (such as types generated by game wire).
//
// Call never blocks; done always runs from Router.Poll on a later tick.
// On success, done receives a freshly decoded *Res and a nil error. On server
// error, timeout, or transport failure, done receives nil and a *Status error.
// If the client's session resumes within the server's grace period while the
// call is pending, Router.Poll automatically resends the request with its
// original request ID.
func Call[Req any, Res any, PReq interface {
	*Req
	WireEncoder
}, PRes interface {
	*Res
	WireDecoder
}](r *Router, to PeerID, method MessageID, req PReq, opts CallOptions, done func(res PRes, err error)) {
	if r == nil {
		panic("netplay: Call called on nil Router")
	}
	deliver := func(code Code, message string, respBody []byte) {
		if done == nil {
			return
		}
		if code != CodeOK {
			done(nil, &Status{Code: code, Message: message})
			return
		}
		var resVal Res
		resPtr := PRes(&resVal)
		n, err := resPtr.DecodeWire(respBody)
		if err != nil || n != len(respBody) {
			done(nil, &Status{Code: CodeInternal, Message: "invalid response payload"})
			return
		}
		done(resPtr, nil)
	}
	if req == nil {
		r.queueCallError(CodeInvalidArgument, "nil request", deliver)
		return
	}
	body := req.AppendWire(nil)
	r.startCall(to, method, body, opts, deliver)
}

func (r *Router) queueCallError(code Code, message string, deliver func(code Code, message string, body []byte)) {
	if r.closed.Load() {
		return
	}
	r.mu.Lock()
	s := r.ensureRPCLocked()
	r.ensureRPCRouteLocked(KindRPCResponse, r.handleRPCResponse)
	r.mu.Unlock()

	s.mu.Lock()
	if !r.closed.Load() {
		s.ready = append(s.ready, rpcReadyCompletion{
			deliver: deliver,
			code:    code,
			message: message,
		})
		s.readyCount.Store(int64(len(s.ready)))
	}
	s.mu.Unlock()
}

func (r *Router) startCall(to PeerID, method MessageID, body []byte, opts CallOptions, deliver func(code Code, message string, body []byte)) {
	if r.closed.Load() {
		return
	}
	if to == PeerBroadcast {
		r.queueCallError(CodeInvalidArgument, "invalid target peer", deliver)
		return
	}
	if method == 0 || method <= ReservedMessageIDMax {
		r.queueCallError(CodeInvalidArgument, "invalid method ID", deliver)
		return
	}

	r.mu.Lock()
	if r.closed.Load() {
		r.mu.Unlock()
		return
	}
	s := r.ensureRPCLocked()
	r.ensureRPCRouteLocked(KindRPCResponse, r.handleRPCResponse)
	r.mu.Unlock()

	timeout := opts.Timeout
	if timeout == 0 {
		timeout = DefaultRPCTimeout
	}
	var deadline time.Time
	if timeout > 0 {
		deadline = r.Now().Add(timeout)
	}

	s.mu.Lock()
	if r.closed.Load() {
		s.mu.Unlock()
		return
	}
	s.nextReqID[to]++
	reqID := s.nextReqID[to]
	key := rpcCallKey{peer: to, id: reqID}
	payload := AppendRPCRequest(nil, method, reqID, body)
	call := &rpcPendingCall{
		key:      key,
		payload:  payload,
		deadline: deadline,
		deliver:  deliver,
	}
	s.pending[key] = call
	s.pendingCount.Store(int64(len(s.pending)))
	s.mu.Unlock()

	err := r.SendRaw(to, ChannelReliableOrdered, KindRPCRequest, payload)
	if err == nil {
		s.callsSent.Add(1)
		return
	}
	// ErrDisconnected is expected while a peer or client is inside its grace
	// period: keep the call pending so it is sent with the same request ID on
	// resume, or expires at its deadline.
	if errors.Is(err, ErrDisconnected) {
		return
	}

	code := CodeUnavailable
	if errors.Is(err, ErrPayloadTooLarge) {
		code = CodeInvalidArgument
	}
	s.mu.Lock()
	if _, stillPending := s.pending[key]; stillPending {
		delete(s.pending, key)
		s.pendingCount.Store(int64(len(s.pending)))
		if !r.closed.Load() {
			s.ready = append(s.ready, rpcReadyCompletion{
				deliver: deliver,
				code:    code,
				message: err.Error(),
			})
			s.readyCount.Store(int64(len(s.ready)))
		}
	}
	s.mu.Unlock()
}

func (r *Router) handleRPCResponse(_ MessageID, pkt Packet) error {
	reqID, code, msg, body, err := DecodeRPCResponse(pkt.Payload)
	if err != nil {
		return err
	}
	r.mu.RLock()
	s := r.rpc
	r.mu.RUnlock()
	if s == nil {
		return nil
	}

	key := rpcCallKey{peer: pkt.From, id: reqID}
	s.mu.Lock()
	call, ok := s.pending[key]
	if ok {
		delete(s.pending, key)
		s.pendingCount.Store(int64(len(s.pending)))
	}
	s.mu.Unlock()

	if !ok {
		return nil
	}
	call.deliver(code, msg, body)
	return nil
}

func (r *Router) rpcCheckResume() {
	r.mu.RLock()
	s := r.rpc
	tx := r.tx
	r.mu.RUnlock()
	if s == nil || tx == nil {
		return
	}

	if obs, ok := tx.(rpcConnObserver); ok {
		curResumes := obs.rpcResumes()
		curAdmissions := obs.relayAdmissions()
		curState := obs.State()

		var shouldResend, shouldReset bool
		s.mu.Lock()
		if curState == ConnOpen {
			hadSession := s.seenOpen || s.lastAdmissions > 0 || s.lastResumes > 0
			switch {
			case hadSession && curAdmissions != s.lastAdmissions:
				s.lastAdmissions = curAdmissions
				s.lastResumes = curResumes
				shouldReset = len(s.pending) > 0
			case curResumes != s.lastResumes:
				s.lastResumes = curResumes
				s.lastAdmissions = curAdmissions
				shouldResend = len(s.pending) > 0
			default:
				s.lastAdmissions = curAdmissions
			}
			s.seenOpen = true
		}
		s.lastConnState = curState
		if shouldReset {
			s.failAllPendingLocked(CodeUnavailable, "session reset")
		}
		s.mu.Unlock()

		if shouldResend {
			r.rpcResendPending(PeerBroadcast)
		}
		return
	}

	if so, ok := tx.(rpcStateObserver); ok {
		curState := so.State()
		var shouldResend, shouldReset bool
		s.mu.Lock()
		if s.lastConnState != ConnOpen && curState == ConnOpen {
			if so.Resumed() {
				shouldResend = len(s.pending) > 0
			} else if s.seenOpen {
				shouldReset = len(s.pending) > 0
			}
			s.seenOpen = true
		}
		s.lastConnState = curState
		if shouldReset {
			s.failAllPendingLocked(CodeUnavailable, "session reset")
		}
		s.mu.Unlock()

		if shouldResend {
			r.rpcResendPending(PeerBroadcast)
		}
	}
}

func (s *rpcState) failAllPendingLocked(code Code, message string) {
	if len(s.pending) == 0 {
		return
	}
	failed := make([]*rpcPendingCall, 0, len(s.pending))
	for _, call := range s.pending {
		failed = append(failed, call)
	}
	clear(s.pending)
	slices.SortFunc(failed, comparePendingCalls)
	for _, call := range failed {
		s.ready = append(s.ready, rpcReadyCompletion{
			deliver: call.deliver,
			code:    code,
			message: message,
		})
	}
	s.pendingCount.Store(0)
	s.readyCount.Store(int64(len(s.ready)))
}

func (r *Router) rpcResendPending(target PeerID) {
	r.mu.RLock()
	s := r.rpc
	r.mu.RUnlock()
	if s == nil || s.pendingCount.Load() == 0 {
		return
	}
	now := r.Now()
	s.mu.Lock()
	var toResend []*rpcPendingCall
	for _, call := range s.pending {
		if target != PeerBroadcast && call.key.peer != target {
			continue
		}
		if !call.deadline.IsZero() && !now.Before(call.deadline) {
			continue
		}
		toResend = append(toResend, call)
	}
	s.mu.Unlock()

	if len(toResend) == 0 {
		return
	}
	slices.SortFunc(toResend, comparePendingCalls)
	for _, call := range toResend {
		if r.closed.Load() {
			return
		}
		if err := r.SendRaw(call.key.peer, ChannelReliableOrdered, KindRPCRequest, call.payload); err == nil {
			s.callsResent.Add(1)
		}
	}
}

func (r *Router) rpcFlushPoll() {
	r.mu.RLock()
	s := r.rpc
	r.mu.RUnlock()
	if s == nil {
		return
	}
	hasReady := s.readyCount.Load() > 0
	hasPending := s.pendingCount.Load() > 0
	if !hasReady && !hasPending {
		return
	}
	var now time.Time
	if hasPending {
		now = r.Now()
	}

	s.mu.Lock()
	var ready []rpcReadyCompletion
	if len(s.ready) > 0 {
		ready = s.ready
		s.ready = nil
		s.readyCount.Store(0)
	}
	var expired []*rpcPendingCall
	if len(s.pending) > 0 {
		for key, call := range s.pending {
			if !call.deadline.IsZero() && !now.Before(call.deadline) {
				expired = append(expired, call)
				delete(s.pending, key)
			}
		}
		if len(expired) > 0 {
			s.pendingCount.Store(int64(len(s.pending)))
			s.callsTimedOut.Add(uint64(len(expired)))
		}
	}
	s.mu.Unlock()

	for _, item := range ready {
		if r.closed.Load() {
			return
		}
		item.deliver(item.code, item.message, nil)
	}
	if len(expired) > 0 {
		slices.SortFunc(expired, comparePendingCalls)
		for _, call := range expired {
			if r.closed.Load() {
				return
			}
			call.deliver(CodeDeadlineExceeded, "deadline exceeded", nil)
		}
	}
}

func comparePendingCalls(a, b *rpcPendingCall) int {
	if c := cmp.Compare(a.key.peer, b.key.peer); c != 0 {
		return c
	}
	return cmp.Compare(a.key.id, b.key.id)
}
