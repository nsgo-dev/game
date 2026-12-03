package wechatpay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The safe-mode fixtures are the worked example in WeChat's mini program message push guide (developers.weixin.qq.com, 服务端能力, 消息推送, 安全模式), checked independently with `shasum -a 1` over the sorted parts and `openssl enc -d -aes-256-cbc -nopad`.
const (
	docToken          = "AAAAA"
	docEncodingAESKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	docAppID          = "wxba5fad812f8e6fb9"
	docTimestamp      = "1714112445"
	docNonce          = "415670741"
	docEncrypt        = "+qdx1OKCy+5JPCBFWw70tm0fJGb2Jmeia4FCB7kao+/Q5c/ohsOzQHi8khUOb05JCpj0JB4RvQMkUyus8TPxLKJGQqcvZqzDpVzazhZv6JsXUnnR8XGT740XgXZUXQ7vJVnAG+tE8NUd4yFyjPy7GgiaviNrlCTj+l5kdfMuFUPpRSrfMZuMcp3Fn2Pede2IuQrKEYwKSqFIZoNqJ4M8EajAsjLY2km32IIjdf8YL/P50F7mStwntrA2cPDrM1kb6mOcfBgRtWygb3VIYnSeOBrebufAlr7F9mFUPAJGj04="
	docMsgSignature   = "046e02f8204d34f8ba5fa3b1db94908f3df2e9b3"
	docMessage        = `{"ToUserName":"gh_97417a04a28d","FromUserName":"o9AgO5Kd5ggOC-bXrbNODIiE3bGY","CreateTime":1714112445,"MsgType":"event","Event":"debug_demo","debug_str":"hello world"}`
	// docURLSignature is sha1 over the sorted token, timestamp and nonce, the URL verification's and plaintext mode's signature.
	docURLSignature = "6c5c811b55cc85e0e1b54100749188c20beb3f5d"

	// The guide's encrypted answer, with the random prefix its plaintext starts with.
	docAnswerRandom    = "707722b803182950"
	docAnswerMessage   = `{"demo_resp":"good luck"}`
	docAnswerTimestamp = 1713424427
	docAnswerEncrypt   = "ELGduP2YcVatjqIS+eZbp80MNLoAUWvzzyJxgGzxZO/5sAvd070Bs6qrLARC9nVHm48Y4hyRbtzve1L32tmxSQ=="
	docAnswerSignature = "1b9339964ed2e271e7c7b6ff2b0ef902fc94dea1"

	pushAppKey = "app-key-sandbox"
	// pushPayload and pushPayloadSig are the delivery fixture of wechatpay_test.go.
	pushPayload    = `{"OpenId":"o-player","Env":1,"OutTradeNo":"order-20261128-0001","GoodsInfo":{"ProductId":"gem_60","Quantity":2,"ZoneId":"1","OrigPrice":1200,"ActualPrice":1200,"Attach":"slot=1","OrderSource":1},"WeChatPayInfo":{"MchOrderNo":"m1","TransactionId":"t1"}}`
	pushPayloadSig = "b3933263c20cbfc19e7a0ccc9ad9a290a7e1a6a21dedf5f2dadec3c516becd20"
)

func TestTokenSignatureMatchesGuide(t *testing.T) {
	if got := tokenSignature(docToken, docTimestamp, docNonce, docEncrypt); got != docMsgSignature {
		t.Errorf("msg_signature = %s, want %s", got, docMsgSignature)
	}
	if got := tokenSignature(docToken, docTimestamp, docNonce); got != docURLSignature {
		t.Errorf("signature = %s, want %s", got, docURLSignature)
	}
}

func TestDecryptMessageMatchesGuide(t *testing.T) {
	key, err := decodeAESKey(docEncodingAESKey)
	if err != nil {
		t.Fatal(err)
	}
	msg, appID, err := decryptMessage(key, docEncrypt)
	if err != nil {
		t.Fatal(err)
	}
	if string(msg) != docMessage || appID != docAppID {
		t.Fatalf("decrypted %q for %q, want %q for %q", msg, appID, docMessage, docAppID)
	}
}

func TestEncryptMessageMatchesGuide(t *testing.T) {
	key, _ := decodeAESKey(docEncodingAESKey)
	got, err := encryptMessage(key, docAppID, []byte(docAnswerRandom), []byte(docAnswerMessage))
	if err != nil {
		t.Fatal(err)
	}
	if got != docAnswerEncrypt {
		t.Fatalf("Encrypt = %s, want %s", got, docAnswerEncrypt)
	}
	if sig := tokenSignature(docToken, "1713424427", docNonce, got); sig != docAnswerSignature {
		t.Fatalf("MsgSignature = %s, want %s", sig, docAnswerSignature)
	}
}

func TestDecryptMessageRefusesDamagedCiphertext(t *testing.T) {
	key, _ := decodeAESKey(docEncodingAESKey)
	raw, _ := encryptMessage(key, docAppID, []byte(docAnswerRandom), []byte(docAnswerMessage))
	cases := map[string]string{
		"not base64":    "%%%",
		"empty":         "",
		"partial block": raw[:len(raw)-8],
		"other key":     mustEncrypt(t, bytes.Repeat([]byte{1}, 32), "x"),
	}
	for name, encrypt := range cases {
		if _, _, err := decryptMessage(key, encrypt); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}

func mustEncrypt(t *testing.T, key []byte, msg string) string {
	t.Helper()
	s, err := encryptMessage(key, docAppID, []byte(docAnswerRandom), []byte(msg))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDecodeAESKeyRefusesBadKeys(t *testing.T) {
	for _, k := range []string{"", "short", strings.Repeat("A", 44), strings.Repeat("*", 43)} {
		if _, err := decodeAESKey(k); err == nil {
			t.Errorf("decodeAESKey(%q) succeeded", k)
		}
	}
}

// deliveryPush is the JSON of a goods delivery push carrying the fixture payload.
func deliveryPush(t *testing.T, payload, sig string) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"ToUserName":   "gh_97417a04a28d",
		"FromUserName": "o-wechat",
		"CreateTime":   1714112445,
		"MsgType":      "event",
		"Event":        EventGoodsDeliver,
		"MiniGame":     map[string]string{"Payload": payload, "PayEventSig": sig},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type recorder struct {
	mu        sync.Mutex
	delivered []Delivery
	errs      []error
}

func (r *recorder) deliver(_ context.Context, d Delivery) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.delivered = append(r.delivered, d)
	return nil
}

func (r *recorder) onError(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.errs = append(r.errs, err)
}

func newEndpoint(rec *recorder, safe bool) *Endpoint {
	e := &Endpoint{
		Token:   docToken,
		Handler: &Handler{AppKey: pushAppKey, Env: EnvSandbox, Store: NewMemoryStore(), Deliver: rec.deliver},
		OnError: rec.onError,
		Now:     func() time.Time { return time.Unix(docAnswerTimestamp, 0) },
	}
	if safe {
		e.EncodingAESKey = docEncodingAESKey
		e.AppID = docAppID
	}
	return e
}

func serve(e *Endpoint, method string, query url.Values, body []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/wechat/push?"+query.Encode(), bytes.NewReader(body))
	w := httptest.NewRecorder()
	e.ServeHTTP(w, r)
	return w
}

func plainQuery() url.Values {
	return url.Values{"signature": {docURLSignature}, "timestamp": {docTimestamp}, "nonce": {docNonce}, "openid": {"o-wechat"}}
}

// safePush encrypts message as the platform does and returns its query and body.
func safePush(t *testing.T, message []byte) (url.Values, []byte) {
	t.Helper()
	key, _ := decodeAESKey(docEncodingAESKey)
	encrypt, err := encryptMessage(key, docAppID, []byte("0123456789abcdef"), message)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"ToUserName": "gh_97417a04a28d", "Encrypt": encrypt})
	q := plainQuery()
	q.Set("encrypt_type", "aes")
	q.Set("msg_signature", tokenSignature(docToken, docTimestamp, docNonce, encrypt))
	return q, body
}

func TestEndpointAnswersURLVerification(t *testing.T) {
	for _, safe := range []bool{false, true} {
		e := newEndpoint(&recorder{}, safe)
		q := plainQuery()
		q.Set("echostr", "7044938364178327617")
		if w := serve(e, http.MethodGet, q, nil); w.Code != http.StatusOK || w.Body.String() != "7044938364178327617" {
			t.Errorf("safe=%v: GET = %d %q", safe, w.Code, w.Body)
		}
		q.Set("signature", strings.Repeat("0", 40))
		if w := serve(e, http.MethodGet, q, nil); w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "7044938364178327617") {
			t.Errorf("safe=%v: forged GET = %d %q", safe, w.Code, w.Body)
		}
	}
}

func TestEndpointDecryptsGuidePushForOther(t *testing.T) {
	var got []byte
	rec := &recorder{}
	e := newEndpoint(rec, true)
	e.Other = func(_ context.Context, m []byte) error { got = m; return nil }
	q := plainQuery()
	q.Set("encrypt_type", "aes")
	q.Set("msg_signature", docMsgSignature)
	body := []byte(`{"ToUserName":"gh_97417a04a28d","Encrypt":"` + docEncrypt + `"}`)
	w := serve(e, http.MethodPost, q, body)
	if w.Code != http.StatusOK || w.Body.String() != "success" {
		t.Fatalf("POST = %d %q, errors %v", w.Code, w.Body, rec.errs)
	}
	if string(got) != docMessage {
		t.Fatalf("Other got %q, want %q", got, docMessage)
	}
}

func TestEndpointPlaintextDeliversOncePerOrder(t *testing.T) {
	rec := &recorder{}
	e := newEndpoint(rec, false)
	body := deliveryPush(t, pushPayload, pushPayloadSig)
	for i := 0; i < 10; i++ {
		w := serve(e, http.MethodPost, plainQuery(), body)
		if w.Code != http.StatusOK || w.Body.String() != `{"ErrCode":0,"ErrMsg":"Success"}` {
			t.Fatalf("retry %d: %d %q", i, w.Code, w.Body)
		}
	}
	if len(rec.delivered) != 1 || rec.delivered[0].OutTradeNo != "order-20261128-0001" {
		t.Fatalf("delivered %+v, want the order once", rec.delivered)
	}
}

func TestEndpointSafeModeDeliversAndEncryptsAnswer(t *testing.T) {
	rec := &recorder{}
	e := newEndpoint(rec, true)
	e.Rand = bytes.NewReader(append([]byte(docAnswerRandom), 0x18, 0xc6, 0xa1, 0xd5))
	q, body := safePush(t, deliveryPush(t, pushPayload, pushPayloadSig))
	w := serve(e, http.MethodPost, q, body)
	if w.Code != http.StatusOK {
		t.Fatalf("POST = %d %q, errors %v", w.Code, w.Body, rec.errs)
	}
	if len(rec.delivered) != 1 {
		t.Fatalf("delivered %d, want 1", len(rec.delivered))
	}
	var answer encryptedAnswer
	if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil {
		t.Fatal(err)
	}
	if answer.Nonce != docNonce || answer.TimeStamp != docAnswerTimestamp {
		t.Fatalf("answer nonce %q at %d", answer.Nonce, answer.TimeStamp)
	}
	if answer.MsgSignature != tokenSignature(docToken, "1713424427", docNonce, answer.Encrypt) {
		t.Fatalf("answer MsgSignature %s does not sign its Encrypt", answer.MsgSignature)
	}
	key, _ := decodeAESKey(docEncodingAESKey)
	msg, appID, err := decryptMessage(key, answer.Encrypt)
	if err != nil || appID != docAppID || string(msg) != `{"ErrCode":0,"ErrMsg":"Success"}` {
		t.Fatalf("answer decrypts to %q for %q, %v", msg, appID, err)
	}
}

func TestEndpointSafeModeConcurrentRetriesDeliverOnce(t *testing.T) {
	var n atomic.Int32
	e := newEndpoint(&recorder{}, true)
	e.Handler.Deliver = func(context.Context, Delivery) error { n.Add(1); return nil }
	q, body := safePush(t, deliveryPush(t, pushPayload, pushPayloadSig))
	var wg sync.WaitGroup
	codes := make(chan int, 16)
	for range 16 {
		wg.Go(func() { codes <- serve(e, http.MethodPost, q, body).Code })
	}
	wg.Wait()
	close(codes)
	for c := range codes {
		if c != http.StatusOK {
			t.Fatalf("status %d", c)
		}
	}
	if n.Load() != 1 {
		t.Fatalf("deliveries = %d, want 1", n.Load())
	}
}

func TestEndpointRefusesForgedPushes(t *testing.T) {
	good := deliveryPush(t, pushPayload, pushPayloadSig)
	key, _ := decodeAESKey(docEncodingAESKey)
	otherApp, _ := encryptMessage(key, "wx0000000000000000", []byte("0123456789abcdef"), good)
	otherAppBody, _ := json.Marshal(map[string]string{"Encrypt": otherApp})
	otherAppQuery := plainQuery()
	otherAppQuery.Set("encrypt_type", "aes")
	otherAppQuery.Set("msg_signature", tokenSignature(docToken, docTimestamp, docNonce, otherApp))

	cases := []struct {
		name   string
		safe   bool
		query  func() (url.Values, []byte)
		status int
	}{
		{"plaintext wrong signature", false, func() (url.Values, []byte) {
			q := plainQuery()
			q.Set("signature", strings.Repeat("0", 40))
			return q, good
		}, http.StatusForbidden},
		{"plaintext changed timestamp", false, func() (url.Values, []byte) {
			q := plainQuery()
			q.Set("timestamp", "1714112446")
			return q, good
		}, http.StatusForbidden},
		{"safe tampered Encrypt", true, func() (url.Values, []byte) {
			q, body := safePush(t, good)
			return q, bytes.Replace(body, []byte(`"Encrypt":"`), []byte(`"Encrypt":"A`), 1)
		}, http.StatusForbidden},
		{"safe wrong msg_signature", true, func() (url.Values, []byte) {
			q, body := safePush(t, good)
			q.Set("msg_signature", strings.Repeat("0", 40))
			return q, body
		}, http.StatusForbidden},
		{"safe other AppID", true, func() (url.Values, []byte) { return otherAppQuery, otherAppBody }, http.StatusForbidden},
		{"plaintext push to safe endpoint", true, func() (url.Values, []byte) { return plainQuery(), good }, http.StatusForbidden},
		{"encrypted push to plaintext endpoint", false, func() (url.Values, []byte) { return safePush(t, good) }, http.StatusInternalServerError},
	}
	for _, c := range cases {
		rec := &recorder{}
		q, body := c.query()
		w := serve(newEndpoint(rec, c.safe), http.MethodPost, q, body)
		if w.Code != c.status {
			t.Errorf("%s: status %d, want %d", c.name, w.Code, c.status)
		}
		if len(rec.delivered) != 0 {
			t.Errorf("%s: delivered", c.name)
		}
		if len(rec.errs) != 1 {
			t.Errorf("%s: OnError got %v, want one error", c.name, rec.errs)
		}
	}
}

func TestEndpointAnswersRefusedDeliveryWithErrCode(t *testing.T) {
	tampered := strings.Replace(pushPayload, `"Quantity":2`, `"Quantity":200`, 1)
	rec := &recorder{}
	w := serve(newEndpoint(rec, false), http.MethodPost, plainQuery(), deliveryPush(t, tampered, pushPayloadSig))
	if w.Code != http.StatusOK || w.Body.String() != `{"ErrCode":99999,"ErrMsg":"invalid request"}` {
		t.Fatalf("tampered payload: %d %q", w.Code, w.Body)
	}
	if len(rec.delivered) != 0 || len(rec.errs) != 1 || !errors.Is(rec.errs[0], ErrInvalid) {
		t.Fatalf("delivered %v, errors %v", rec.delivered, rec.errs)
	}

	fail := errors.New("database down")
	e := newEndpoint(&recorder{}, false)
	e.Handler.Deliver = func(context.Context, Delivery) error { return fail }
	if w := serve(e, http.MethodPost, plainQuery(), deliveryPush(t, pushPayload, pushPayloadSig)); w.Body.String() != `{"ErrCode":99999,"ErrMsg":"internal error"}` {
		t.Fatalf("failed delivery: %d %q", w.Code, w.Body)
	}
}

func TestEndpointOtherEvents(t *testing.T) {
	msg := []byte(`{"MsgType":"event","Event":"minigame_coin_deliver_completed"}`)
	if w := serve(newEndpoint(&recorder{}, false), http.MethodPost, plainQuery(), msg); w.Code != http.StatusOK || w.Body.String() != "success" {
		t.Fatalf("no Other: %d %q", w.Code, w.Body)
	}
	e := newEndpoint(&recorder{}, false)
	e.Other = func(context.Context, []byte) error { return errors.New("busy") }
	if w := serve(e, http.MethodPost, plainQuery(), msg); w.Code != http.StatusInternalServerError {
		t.Fatalf("failing Other: %d", w.Code)
	}
}

func TestEndpointRefusesMisconfigurationAndMethods(t *testing.T) {
	rec := &recorder{}
	cases := map[string]*Endpoint{
		"no token":       {Handler: newEndpoint(rec, false).Handler},
		"no handler":     {Token: docToken},
		"bad AES key":    {Token: docToken, Handler: newEndpoint(rec, false).Handler, EncodingAESKey: "short", AppID: docAppID},
		"safe, no AppID": {Token: docToken, Handler: newEndpoint(rec, false).Handler, EncodingAESKey: docEncodingAESKey},
	}
	for name, e := range cases {
		if w := serve(e, http.MethodPost, plainQuery(), deliveryPush(t, pushPayload, pushPayloadSig)); w.Code != http.StatusInternalServerError {
			t.Errorf("%s: status %d, want 500", name, w.Code)
		}
	}
	if w := serve(newEndpoint(rec, false), http.MethodPut, plainQuery(), nil); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("PUT: status %d", w.Code)
	}
	if len(rec.delivered) != 0 {
		t.Errorf("delivered %v", rec.delivered)
	}
}

func TestEncryptMessageRefusesOversizedMessage(t *testing.T) {
	key, _ := decodeAESKey(docEncodingAESKey)
	if _, err := encryptMessage(key, docAppID, []byte(docAnswerRandom), make([]byte, maxPushBytes+1)); err == nil {
		t.Fatal("encrypted a message longer than maxPushBytes")
	}
}
