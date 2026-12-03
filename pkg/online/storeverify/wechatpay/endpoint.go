package wechatpay

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// maxPushBytes bounds the body of one push; the platform's messages are a few kilobytes.
const maxPushBytes = 1 << 20

// errMisconfigured reports an Endpoint whose fields cannot serve a push; the endpoint answers 500 so the platform retries once the server is fixed.
var errMisconfigured = errors.New("wechatpay: endpoint misconfigured")

// Endpoint serves the push URL set in the mini game's message push settings (消息推送) with the JSON data format. It answers the platform's GET URL verification, checks every POST's token signature, decrypts safe-mode pushes, passes goods delivery notifications to Handler and answers them as the platform expects, encrypting the answer in safe mode.
//
// A push whose token signature, msg_signature or AppID does not match is answered 403 without reaching Handler. A goods delivery that Handler refuses or fails to deliver is answered 200 with a non-zero ErrCode, so the platform retries it.
type Endpoint struct {
	// Token is the token from the message push settings.
	Token string
	// EncodingAESKey is the 43-character key from the message push settings in safe mode (安全模式). Empty means plaintext mode, which refuses encrypted pushes.
	EncodingAESKey string
	// AppID is the mini game's AppID, which every safe-mode push carries after its message. Required with EncodingAESKey.
	AppID string
	// Handler verifies and delivers goods delivery notifications.
	Handler *Handler
	// Other receives the decrypted JSON of every other push sent to the same URL. A nil error, or a nil Other, answers "success"; an error answers 500, so the platform retries.
	Other func(ctx context.Context, message []byte) error
	// OnError, if set, receives every error that refuses or fails a push, for logging.
	OnError func(error)
	// Rand supplies the random prefix and nonce of encrypted answers; nil means crypto/rand.
	Rand io.Reader
	// Now supplies the timestamp of encrypted answers; nil means time.Now.
	Now func() time.Time
}

// pushMessage is the part of a push's JSON the endpoint reads.
type pushMessage struct {
	Event    string `json:"Event"`
	MiniGame struct {
		Payload     string `json:"Payload"`
		PayEventSig string `json:"PayEventSig"`
	} `json:"MiniGame"`
}

// deliveryAnswer is the JSON the platform expects for a goods delivery notification.
type deliveryAnswer struct {
	ErrCode int    `json:"ErrCode"`
	ErrMsg  string `json:"ErrMsg"`
}

// encryptedAnswer is a safe-mode answer.
type encryptedAnswer struct {
	Encrypt      string `json:"Encrypt"`
	MsgSignature string `json:"MsgSignature"`
	TimeStamp    int64  `json:"TimeStamp"`
	Nonce        string `json:"Nonce"`
}

// ServeHTTP implements http.Handler.
func (e *Endpoint) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if e.Token == "" || e.Handler == nil {
		e.fail(w, http.StatusInternalServerError, fmt.Errorf("%w: needs a Token and a Handler", errMisconfigured))
		return
	}
	var key []byte
	if e.EncodingAESKey != "" {
		var err error
		if key, err = decodeAESKey(e.EncodingAESKey); err != nil {
			e.fail(w, http.StatusInternalServerError, err)
			return
		}
		if e.AppID == "" {
			e.fail(w, http.StatusInternalServerError, fmt.Errorf("%w: safe mode needs the AppID", errMisconfigured))
			return
		}
	}
	q := r.URL.Query()
	timestamp, nonce := q.Get("timestamp"), q.Get("nonce")
	switch r.Method {
	case http.MethodGet:
		// The URL check answers echostr unchanged in both modes.
		if !sigEqual(tokenSignature(e.Token, timestamp, nonce), q.Get("signature")) {
			e.fail(w, http.StatusForbidden, fmt.Errorf("%w: URL verification signature does not match", ErrInvalid))
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, q.Get("echostr"))
		return
	case http.MethodPost:
	default:
		w.Header().Set("Allow", "GET, POST")
		e.fail(w, http.StatusMethodNotAllowed, fmt.Errorf("%w: method %s", ErrInvalid, r.Method))
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPushBytes))
	if err != nil {
		e.fail(w, http.StatusBadRequest, fmt.Errorf("%w: body: %v", ErrInvalid, err))
		return
	}
	encrypted := q.Get("encrypt_type") == "aes"
	var message []byte
	switch {
	case key != nil:
		if !encrypted {
			e.fail(w, http.StatusForbidden, fmt.Errorf("%w: plaintext push to a safe-mode endpoint", ErrInvalid))
			return
		}
		var envelope struct {
			Encrypt string `json:"Encrypt"`
		}
		if err := json.Unmarshal(body, &envelope); err != nil || envelope.Encrypt == "" {
			e.fail(w, http.StatusBadRequest, fmt.Errorf("%w: safe-mode push has no Encrypt", ErrInvalid))
			return
		}
		// Safe mode signs the ciphertext with msg_signature; the plain signature parameter is not checked, as the platform's documentation requires.
		if !sigEqual(tokenSignature(e.Token, timestamp, nonce, envelope.Encrypt), q.Get("msg_signature")) {
			e.fail(w, http.StatusForbidden, fmt.Errorf("%w: msg_signature does not match", ErrInvalid))
			return
		}
		var appID string
		if message, appID, err = decryptMessage(key, envelope.Encrypt); err != nil {
			e.fail(w, http.StatusForbidden, err)
			return
		}
		if subtle.ConstantTimeCompare([]byte(appID), []byte(e.AppID)) != 1 {
			e.fail(w, http.StatusForbidden, fmt.Errorf("%w: push for AppID %q", ErrInvalid, appID))
			return
		}
	case encrypted:
		e.fail(w, http.StatusInternalServerError, fmt.Errorf("%w: encrypted push to an endpoint without an EncodingAESKey", errMisconfigured))
		return
	default:
		if !sigEqual(tokenSignature(e.Token, timestamp, nonce), q.Get("signature")) {
			e.fail(w, http.StatusForbidden, fmt.Errorf("%w: signature does not match", ErrInvalid))
			return
		}
		message = body
	}

	var m pushMessage
	if err := json.Unmarshal(message, &m); err != nil {
		e.fail(w, http.StatusBadRequest, fmt.Errorf("%w: message: %v", ErrInvalid, err))
		return
	}
	if m.Event != EventGoodsDeliver {
		if e.Other != nil {
			if err := e.Other(r.Context(), message); err != nil {
				e.fail(w, http.StatusInternalServerError, err)
				return
			}
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "success")
		return
	}

	answer := deliveryAnswer{ErrCode: 0, ErrMsg: "Success"}
	if err := e.Handler.Handle(r.Context(), m.Event, m.MiniGame.Payload, m.MiniGame.PayEventSig); err != nil {
		e.report(err)
		answer = deliveryAnswer{ErrCode: 99999, ErrMsg: "internal error"}
		if errors.Is(err, ErrInvalid) {
			answer.ErrMsg = "invalid request"
		}
	}
	out, err := json.Marshal(answer)
	if err != nil {
		e.fail(w, http.StatusInternalServerError, err)
		return
	}
	if key != nil {
		if out, err = e.encryptAnswer(key, out); err != nil {
			e.fail(w, http.StatusInternalServerError, err)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(out)
}

func (e *Endpoint) report(err error) {
	if e.OnError != nil {
		e.OnError(err)
	}
}

func (e *Endpoint) fail(w http.ResponseWriter, status int, err error) {
	e.report(err)
	http.Error(w, http.StatusText(status), status)
}

// encryptAnswer seals a safe-mode answer: the encrypted message with its msg_signature, timestamp and nonce.
func (e *Endpoint) encryptAnswer(key, msg []byte) ([]byte, error) {
	src := e.Rand
	if src == nil {
		src = rand.Reader
	}
	var random [16]byte
	if _, err := io.ReadFull(src, random[:]); err != nil {
		return nil, err
	}
	var n [4]byte
	if _, err := io.ReadFull(src, n[:]); err != nil {
		return nil, err
	}
	nonce := strconv.FormatUint(uint64(binary.BigEndian.Uint32(n[:])), 10)
	now := time.Now
	if e.Now != nil {
		now = e.Now
	}
	ts := now().Unix()
	encrypt, err := encryptMessage(key, e.AppID, random[:], msg)
	if err != nil {
		return nil, err
	}
	return json.Marshal(encryptedAnswer{
		Encrypt:      encrypt,
		MsgSignature: tokenSignature(e.Token, strconv.FormatInt(ts, 10), nonce, encrypt),
		TimeStamp:    ts,
		Nonce:        nonce,
	})
}

// tokenSignature is the platform's push signature: SHA-1 in lowercase hex over the parts sorted bytewise and concatenated.
func tokenSignature(parts ...string) string {
	sorted := append([]string(nil), parts...)
	sort.Strings(sorted)
	sum := sha1.Sum([]byte(strings.Join(sorted, "")))
	return hex.EncodeToString(sum[:])
}

func sigEqual(want, got string) bool {
	return got != "" && subtle.ConstantTimeCompare([]byte(want), []byte(strings.ToLower(got))) == 1
}

// decodeAESKey turns the 43-character EncodingAESKey into the 32-byte AES key: Base64_Decode(EncodingAESKey + "=").
func decodeAESKey(encodingAESKey string) ([]byte, error) {
	if len(encodingAESKey) != 43 {
		return nil, fmt.Errorf("%w: EncodingAESKey must be 43 characters", errMisconfigured)
	}
	key, err := base64.StdEncoding.DecodeString(encodingAESKey + "=")
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("%w: EncodingAESKey is not valid Base64 of 32 bytes", errMisconfigured)
	}
	return key, nil
}

// padBlock is the block size of the platform's PKCS#7 padding, which pads to 32 bytes rather than AES's 16.
const padBlock = 32

// decryptMessage opens a safe-mode Encrypt value: AES-256-CBC with the key and the key's first 16 bytes as IV, over random(16) + msg_len(4, big-endian) + msg + appid, padded with PKCS#7 to 32 bytes.
func decryptMessage(key []byte, encrypt string) (msg []byte, appID string, err error) {
	invalid := func(reason string) ([]byte, string, error) {
		return nil, "", fmt.Errorf("%w: Encrypt %s", ErrInvalid, reason)
	}
	data, err := base64.StdEncoding.DecodeString(encrypt)
	if err != nil {
		return invalid("is not Base64")
	}
	if len(data) == 0 || len(data)%aes.BlockSize != 0 {
		return invalid("is not whole AES blocks")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, "", err
	}
	plain := make([]byte, len(data))
	cipher.NewCBCDecrypter(block, key[:aes.BlockSize]).CryptBlocks(plain, data)
	pad := int(plain[len(plain)-1])
	if pad < 1 || pad > padBlock || pad > len(plain) {
		return invalid("has bad padding")
	}
	for _, b := range plain[len(plain)-pad:] {
		if int(b) != pad {
			return invalid("has bad padding")
		}
	}
	plain = plain[:len(plain)-pad]
	if len(plain) < 20 {
		return invalid("is too short")
	}
	n := binary.BigEndian.Uint32(plain[16:20])
	if uint64(n) > uint64(len(plain)-20) {
		return invalid("has a bad message length")
	}
	return plain[20 : 20+n], string(plain[20+n:]), nil
}

// encryptMessage seals msg for a safe-mode answer, the inverse of decryptMessage with the given 16-byte random prefix.
func encryptMessage(key []byte, appID string, random, msg []byte) (string, error) {
	// The message length is a 4-byte field; bounding both parts also keeps the capacity below from overflowing.
	if len(msg) > maxPushBytes || len(appID) > maxPushBytes {
		return "", fmt.Errorf("%w: message of %d bytes for AppID of %d bytes is too long to encrypt", ErrInvalid, len(msg), len(appID))
	}
	plain := make([]byte, 0, 20+len(msg)+len(appID)+padBlock)
	plain = append(plain, random...)
	plain = binary.BigEndian.AppendUint32(plain, uint32(len(msg)))
	plain = append(plain, msg...)
	plain = append(plain, appID...)
	pad := padBlock - len(plain)%padBlock
	for range pad {
		plain = append(plain, byte(pad))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	cipher.NewCBCEncrypter(block, key[:aes.BlockSize]).CryptBlocks(plain, plain)
	return base64.StdEncoding.EncodeToString(plain), nil
}
