//go:build js && wasm

package netplay

import (
	"errors"
	"slices"
	"sync"
	"syscall/js"
	"time"
)

const (
	jsWSOpen       = 1
	jsWSClientPing = 2 * time.Second
)

// WebSocketTransport wraps the browser WebAssembly WebSocket API, multiplexing the same 5-byte channel+seq wire header as native builds.
//
// The browser connects asynchronously: DialWebSocket returns at once, sends the connection handshake when the socket opens, and the transport becomes ConnOpen when the server's welcome arrives. Until then LocalID is 0, and Send queues packets to flush after the welcome. A refusal moves it to ConnDisconnected with a *RejectError in Err.
type WebSocketTransport struct {
	rawURL        string
	token         []byte
	clientVersion string

	mu           sync.Mutex
	ws           js.Value
	metrics      *wsLinkMetrics
	pingStop     chan struct{}
	pingInterval time.Duration
	pingSeq      uint32
	localID      PeerID
	serverID     PeerID
	channels     ChannelConfig
	state        ConnState
	err          error
	resume       resumeState
	resumed      bool
	nonce        [hsNonceSize]byte
	seq          map[Channel]uint32
	inbox        packetQueue
	pending      [][]byte
	funcs        []js.Func

	// admissions counts handshakes that admitted the client as a new peer rather than resuming, so a RelayTransport can tell its relay session was lost even when the new ID equals the old one.
	admissions uint64
	// resumes counts handshakes that resumed an existing session, so a Router can resend pending RPC requests even when Reconnect finishes between Poll ticks.
	resumes uint64
}

// DialWebSocket opens a browser WebSocket connection to rawURL (ws:// or wss://) that presents token in the connection handshake, and returns a Transport ready for non-blocking Send/Recv. The server assigns the client's ID, which LocalID reports once State is ConnOpen.
func DialWebSocket(rawURL string, token []byte) (*WebSocketTransport, error) {
	return dialWebSocket(rawURL, DialOptions{Token: token}, resumeState{})
}

// DialWebSocketWith is DialWebSocket taking the client's options: its token, the build string it reports to the server and an optional resume token.
func DialWebSocketWith(rawURL string, o DialOptions) (*WebSocketTransport, error) {
	var res resumeState
	if o.Resume != "" {
		r, err := decodeResumeToken(o.Resume)
		if err != nil {
			return nil, err
		}
		res = r
	}
	return dialWebSocket(rawURL, o, res)
}

func dialWebSocket(rawURL string, o DialOptions, resume resumeState) (*WebSocketTransport, error) {
	if len(o.Token) > MaxTokenSize {
		return nil, ErrTokenTooLarge
	}
	if err := o.Compression.Validate(); err != nil {
		return nil, err
	}
	if !js.Global().Get("WebSocket").Truthy() {
		return nil, errors.New("net: browser WebSocket API unavailable")
	}
	wt := &WebSocketTransport{rawURL: rawURL, token: slices.Clone(o.Token), clientVersion: o.ClientVersion, channels: o.Channels, resume: resume, ws: js.Null()}
	wt.mu.Lock()
	err := wt.openLocked()
	wt.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return wt, nil
}

// SetChannelConfig updates the extra reliable lanes accepted by this transport.
func (wt *WebSocketTransport) SetChannelConfig(cfg ChannelConfig) {
	wt.mu.Lock()
	defer wt.mu.Unlock()
	wt.channels = cfg
}

// SetCompression validates cfg. In browsers the WebSocket stack negotiates and applies RFC 7692 permessage-deflate transparently when enabled on the server.
func (wt *WebSocketTransport) SetCompression(cfg CompressionConfig) error {
	return cfg.Validate()
}

// DialWebSocketResume is DialWebSocket for a page that stored a ResumeToken, for example in core.Storage across a reload: within the server's grace period it resumes the session, keeping the peer ID, and Resumed reports true once State is ConnOpen. Past it, or when the server replaced the token's secret, the handshake is a fresh join that Auth.Verify checks as usual. A malformed token returns ErrInvalidResumeToken without dialing.
func DialWebSocketResume(rawURL string, token []byte, resume string) (*WebSocketTransport, error) {
	return DialWebSocketWith(rawURL, DialOptions{Token: token, Resume: resume})
}

// ResumeToken returns an opaque credential for the current session, empty before the first welcome on a fresh join. A client created with DialWebSocketResume reports the stored token until the first welcome replaces it. Store it after every handshake, because each one replaces the secret it carries, treat it like a password, and clear it after Close. DialWebSocketResume presents it.
func (wt *WebSocketTransport) ResumeToken() string {
	if wt == nil {
		return ""
	}
	wt.mu.Lock()
	defer wt.mu.Unlock()
	if wt.resume.peer == 0 {
		return ""
	}
	return encodeResumeToken(wt.resume)
}

// Reconnect closes the current browser socket, if any, and opens a new one that resumes the session: within the server's grace period the client keeps its ID, and Resumed reports true once State is ConnOpen again. Past it, the server admits the client as a new peer when its token is still valid, and LocalID changes. The old socket closes with a code that tells the server to keep the session, so Reconnect works while the connection is still open too.
func (wt *WebSocketTransport) Reconnect() error {
	wt.mu.Lock()
	defer wt.mu.Unlock()
	if wt.state == ConnClosed {
		return ErrClosed
	}
	wt.releaseLocked(true)
	return wt.openLocked()
}

// openLocked creates a browser socket and wires its callbacks to this attempt only.
func (wt *WebSocketTransport) openLocked() error {
	h, err := newHello(wt.token, wt.resume, wt.clientVersion)
	if err != nil {
		return err
	}
	ws := js.Global().Get("WebSocket").New(wt.rawURL)
	ws.Set("binaryType", "arraybuffer")
	wt.ws = ws
	wt.nonce = h.nonce
	wt.state = ConnConnecting
	wt.err = nil
	hello := encodeHello(h, 0)

	onOpen := js.FuncOf(func(this js.Value, args []js.Value) any {
		wt.mu.Lock()
		current := wt.ws.Equal(ws)
		wt.mu.Unlock()
		if current {
			sendJS(ws, hello)
		}
		return nil
	})
	onMessage := js.FuncOf(func(this js.Value, args []js.Value) any {
		if len(args) == 0 {
			return nil
		}
		data := args[0].Get("data")
		if !data.Truthy() {
			return nil
		}
		u8 := js.Global().Get("Uint8Array").New(data)
		buf := make([]byte, u8.Get("byteLength").Int())
		js.CopyBytesToGo(buf, u8)
		wt.onMessage(ws, buf)
		return nil
	})
	onClose := js.FuncOf(func(this js.Value, args []js.Value) any {
		wt.mu.Lock()
		if wt.ws.Equal(ws) && wt.state != ConnClosed {
			// A kick's close frame carries the wsCloseKicked code and the reason as the close event's text.
			code, reason := 0, ""
			if len(args) > 0 {
				code = args[0].Get("code").Int()
				reason = args[0].Get("reason").String()
			}
			if wt.state == ConnOpen || wt.err == nil {
				if code == wsCloseKicked {
					wt.err = &KickError{Reason: reason}
				} else {
					wt.err = ErrDisconnected
				}
			}
			wt.state = ConnDisconnected
		}
		wt.mu.Unlock()
		return nil
	})
	onError := js.FuncOf(func(this js.Value, args []js.Value) any { return nil })
	ws.Set("onopen", onOpen)
	ws.Set("onmessage", onMessage)
	ws.Set("onclose", onClose)
	ws.Set("onerror", onError)
	wt.funcs = []js.Func{onOpen, onMessage, onClose, onError}
	return nil
}

// onMessage handles the handshake reply first and game frames after it.
func (wt *WebSocketTransport) onMessage(ws js.Value, buf []byte) {
	wt.mu.Lock()
	if !wt.ws.Equal(ws) {
		wt.mu.Unlock()
		return
	}
	switch wt.state {
	case ConnConnecting:
		w, err := acceptServerHandshake(buf, wt.nonce)
		if err != nil {
			wt.state, wt.err = ConnDisconnected, err
			wt.mu.Unlock()
			// A garbled welcome may still have admitted the client, so leave the session for Reconnect to resume.
			ws.Call("close", wsCloseReconnect)
			return
		}
		wt.localID, wt.serverID = w.peer, w.server
		wt.resume = resumeState{peer: w.peer, secret: w.secret}
		wt.resumed = w.resumed
		if w.resumed {
			wt.resumes++
		} else {
			wt.admissions++
		}
		metrics := &wsLinkMetrics{}
		wt.metrics = metrics
		if wt.pingStop != nil {
			close(wt.pingStop)
		}
		pingStop := make(chan struct{})
		wt.pingStop = pingStop
		pingEvery := wt.pingInterval
		if pingEvery <= 0 {
			pingEvery = jsWSClientPing
		}
		wt.state = ConnOpen
		queued := wt.pending
		wt.pending = nil
		wt.mu.Unlock()
		go wt.pingLoop(ws, metrics, pingEvery, pingStop)
		for _, frame := range queued {
			sendJS(ws, frame)
			metrics.recordSent(len(frame))
		}
	case ConnOpen:
		if ch, seq, tok, ok := decodeAppPingFrame(buf); ok {
			metrics := wt.metrics
			wt.mu.Unlock()
			if ch == wsAppPongChannel && metrics != nil {
				metrics.handlePong(buf[wireHeaderSize:], time.Now())
			} else if ch == wsAppPingChannel {
				sendJS(ws, encodeAppPingFrame(wsAppPongChannel, seq, tok))
			}
			return
		}
		ch, seq, payload, err := decodeWireFrame(buf)
		if err == nil && wt.channels.allowsChannel(ch) {
			if wt.metrics != nil {
				wt.metrics.recordRecv(len(buf))
			}
			wt.inbox.push(Packet{
				From:    wt.serverID,
				Channel: ch,
				Payload: slices.Clone(payload),
				Seq:     seq,
			})
		}
		wt.mu.Unlock()
	default:
		wt.mu.Unlock()
	}
}

func (wt *WebSocketTransport) pingLoop(ws js.Value, metrics *wsLinkMetrics, every time.Duration, stop <-chan struct{}) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			wt.mu.Lock()
			ok := wt.ws.Equal(ws) && wt.state == ConnOpen
			var seq uint32
			if ok {
				wt.pingSeq++
				seq = wt.pingSeq
			}
			wt.mu.Unlock()
			if !ok {
				return
			}
			if ws.Get("readyState").Int() != jsWSOpen {
				return
			}
			tok := metrics.issuePing(time.Now())
			sendJS(ws, encodeAppPingFrame(wsAppPingChannel, seq, tok))
		}
	}
}

func sendJS(ws js.Value, frame []byte) {
	u8 := js.Global().Get("Uint8Array").New(len(frame))
	js.CopyBytesToJS(u8, frame)
	ws.Call("send", u8)
}

// releaseLocked detaches and closes the current browser socket and releases its callbacks. With reconnect it closes with wsCloseReconnect, which the server counts as a drop that keeps the session, rather than as a goodbye.
func (wt *WebSocketTransport) releaseLocked(reconnect bool) {
	if wt.pingStop != nil {
		close(wt.pingStop)
		wt.pingStop = nil
	}
	wt.metrics = nil
	if wt.ws.IsNull() || wt.ws.IsUndefined() {
		return
	}
	ws := wt.ws
	ws.Set("onopen", js.Null())
	ws.Set("onmessage", js.Null())
	ws.Set("onclose", js.Null())
	ws.Set("onerror", js.Null())
	if reconnect {
		ws.Call("close", wsCloseReconnect)
	} else {
		ws.Call("close")
	}
	for _, f := range wt.funcs {
		f.Release()
	}
	wt.funcs = nil
	wt.ws = js.Null()
}

// Send transmits payload framed with the 5-byte channel+seq header over the browser WebSocket. Frames sent before the server's welcome are queued and flushed when it arrives; Send returns ErrDisconnected while the connection is down.
func (wt *WebSocketTransport) Send(to PeerID, ch Channel, payload []byte) error {
	wt.mu.Lock()
	if !wt.channels.allowsChannel(ch) {
		wt.mu.Unlock()
		return ErrInvalidPacket
	}
	switch wt.state {
	case ConnClosed:
		wt.mu.Unlock()
		return ErrClosed
	case ConnDisconnected:
		wt.mu.Unlock()
		return ErrDisconnected
	}
	if wt.state == ConnOpen && to != PeerBroadcast && to != wt.serverID {
		wt.mu.Unlock()
		return ErrUnknownPeer
	}
	if wt.seq == nil {
		wt.seq = make(map[Channel]uint32)
	}
	wt.seq[ch]++
	frame := encodeWireFrame(ch, wt.seq[ch], payload)
	if wt.state == ConnConnecting {
		wt.pending = append(wt.pending, frame)
		wt.mu.Unlock()
		return nil
	}
	ws := wt.ws
	metrics := wt.metrics
	wt.mu.Unlock()
	if ws.Get("readyState").Int() != jsWSOpen {
		return ErrDisconnected
	}
	sendJS(ws, frame)
	if metrics != nil {
		metrics.recordSent(len(frame))
	}
	return nil
}

// SetInboxLimits bounds the packets the transport keeps until Recv takes them (see InboxLimits).
func (wt *WebSocketTransport) SetInboxLimits(l InboxLimits) {
	wt.mu.Lock()
	defer wt.mu.Unlock()
	wt.inbox.setLimits(l)
}

// InboxStats reports what the transport's inbox holds and what its limits dropped or warned about.
func (wt *WebSocketTransport) InboxStats() InboxStats {
	wt.mu.Lock()
	defer wt.mu.Unlock()
	return wt.inbox.stats()
}

// LinkStats reports RTT, RTT variance, and byte/packet counters for the connected server.
func (wt *WebSocketTransport) LinkStats(peer PeerID) (LinkStats, bool) {
	wt.mu.Lock()
	open := wt.state == ConnOpen && peer == wt.serverID
	metrics := wt.metrics
	wt.mu.Unlock()
	if !open || metrics == nil {
		return LinkStats{}, false
	}
	return metrics.snapshot(), true
}

// Recv pops the next received packet without blocking.
func (wt *WebSocketTransport) Recv() (Packet, bool) {
	wt.mu.Lock()
	defer wt.mu.Unlock()
	return wt.inbox.pop()
}

// LocalID returns the PeerID the server assigned this client, or 0 before its first welcome.
func (wt *WebSocketTransport) LocalID() PeerID {
	wt.mu.Lock()
	defer wt.mu.Unlock()
	return wt.localID
}

// Peers returns the connected server's PeerID, or nil unless the connection is open.
func (wt *WebSocketTransport) Peers() []PeerID {
	wt.mu.Lock()
	defer wt.mu.Unlock()
	if wt.state != ConnOpen {
		return nil
	}
	return []PeerID{wt.serverID}
}

// State returns the connection state.
func (wt *WebSocketTransport) State() ConnState {
	wt.mu.Lock()
	defer wt.mu.Unlock()
	return wt.state
}

// Err returns why the client is disconnected: a *RejectError, or ErrDisconnected. It is nil while connecting or open.
func (wt *WebSocketTransport) Err() error {
	wt.mu.Lock()
	defer wt.mu.Unlock()
	return wt.err
}

// Resumed reports whether the last handshake resumed an existing session, keeping the client's ID.
func (wt *WebSocketTransport) Resumed() bool {
	wt.mu.Lock()
	defer wt.mu.Unlock()
	return wt.resumed
}

// relayAdmissions counts the handshakes that admitted the client as a new peer.
func (wt *WebSocketTransport) relayAdmissions() uint64 {
	wt.mu.Lock()
	defer wt.mu.Unlock()
	return wt.admissions
}

// rpcResumes counts the handshakes that resumed an existing session.
func (wt *WebSocketTransport) rpcResumes() uint64 {
	wt.mu.Lock()
	defer wt.mu.Unlock()
	return wt.resumes
}

// Close closes the browser WebSocket and releases all JavaScript callback handles. The browser sends a close frame, so the server reports PeerLeft at once.
func (wt *WebSocketTransport) Close() error {
	wt.mu.Lock()
	defer wt.mu.Unlock()
	if wt.state == ConnClosed {
		return nil
	}
	wt.state = ConnClosed
	wt.pending = nil
	wt.releaseLocked(false)
	return nil
}

var (
	_ InboxReporter = (*WebSocketTransport)(nil)
	_ LinkReporter  = (*WebSocketTransport)(nil)
)
