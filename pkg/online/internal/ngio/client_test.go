package ngio

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewBufferString(body)),
	}
}

func TestParseID(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want int
	}{
		{"1", 1},
		{"12345", 12345},
		{"2147483647", 2147483647},
	} {
		got, err := ParseID(tc.raw)
		if err != nil || got != tc.want {
			t.Errorf("ParseID(%q) = %d, %v; want %d, nil", tc.raw, got, err, tc.want)
		}
	}
	for _, bad := range []string{"", "0", "01", "-1", "+1", "abc", "12 3", "999999999999"} {
		if got, err := ParseID(bad); err == nil {
			t.Errorf("ParseID(%q) = %d, nil; want error", bad, got)
		}
	}
}

func TestClientUnlockMedalPostAndGetScoresAndEncryption(t *testing.T) {
	key := []byte("0123456789abcdef")
	keyB64 := base64.StdEncoding.EncodeToString(key)

	var seenComponents []string
	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.Method != http.MethodPost {
				t.Fatalf("method = %s, want POST", r.Method)
			}
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatal(err)
			}
			vals, err := url.ParseQuery(string(body))
			if err != nil {
				t.Fatal(err)
			}
			var req struct {
				AppID     string `json:"app_id"`
				SessionID string `json:"session_id"`
				Call      struct {
					Component  string         `json:"component"`
					Parameters map[string]any `json:"parameters"`
					Secure     string         `json:"secure"`
				} `json:"call"`
			}
			if err := json.Unmarshal([]byte(vals.Get("input")), &req); err != nil {
				t.Fatal(err)
			}
			if req.AppID != "54321:TestApp" {
				t.Fatalf("app_id = %q", req.AppID)
			}
			comp := req.Call.Component
			params := req.Call.Parameters
			if req.Call.Secure != "" {
				plain, err := decryptAES128CBC(key, req.Call.Secure)
				if err != nil {
					t.Fatalf("decrypt secure call: %v", err)
				}
				var inner callObject
				if err := json.Unmarshal(plain, &inner); err != nil {
					t.Fatalf("unmarshal inner call: %v", err)
				}
				comp = inner.Component
				params = inner.Parameters
			}
			seenComponents = append(seenComponents, comp)
			switch comp {
			case "App.checkSession":
				return jsonResponse(http.StatusOK, `{"success":true,"result":{"component":"App.checkSession","data":{"success":true,"session":{"id":"sess-1","expired":false,"user":{"id":42,"name":"Pico"}}}}}`), nil
			case "Medal.unlock":
				if params["id"] != float64(777) {
					t.Fatalf("medal id = %v", params["id"])
				}
				return jsonResponse(http.StatusOK, `{"success":true,"result":{"component":"Medal.unlock","data":{"success":true}}}`), nil
			case "ScoreBoard.postScore":
				if params["id"] != float64(999) || params["value"] != float64(4200) {
					t.Fatalf("postScore params = %v", params)
				}
				return jsonResponse(http.StatusOK, `{"success":true,"result":{"component":"ScoreBoard.postScore","data":{"success":true}}}`), nil
			case "ScoreBoard.getScores":
				if params["id"] != float64(999) || params["period"] != "W" || params["social"] != true {
					t.Fatalf("getScores params = %v", params)
				}
				return jsonResponse(http.StatusOK, `{"success":true,"result":{"component":"ScoreBoard.getScores","data":{"success":true,"scores":[{"value":4200,"formatted_value":"4,200","user":{"id":42,"name":"Pico"}}]}}}`), nil
			default:
				t.Fatalf("unexpected component %q", comp)
				return nil, nil
			}
		}),
	}

	c, err := NewClient(Config{
		AppID:         "54321:TestApp",
		SessionID:     "sess-1",
		EncryptionKey: keyB64,
		HTTPClient:    httpClient,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	user, err := c.CheckSession(context.Background())
	if err != nil || user.ID != 42 || user.Name != "Pico" {
		t.Fatalf("CheckSession = %+v, %v", user, err)
	}
	if err := c.UnlockMedal(context.Background(), 777); err != nil {
		t.Fatalf("UnlockMedal: %v", err)
	}
	if err := c.PostScore(context.Background(), 999, 4200); err != nil {
		t.Fatalf("PostScore: %v", err)
	}
	scores, err := c.GetScores(context.Background(), 999, "W", 10, true)
	if err != nil || len(scores) != 1 || scores[0].Value != 4200 || scores[0].User.Name != "Pico" {
		t.Fatalf("GetScores = %+v, %v", scores, err)
	}
	if len(seenComponents) != 4 {
		t.Fatalf("seenComponents = %v", seenComponents)
	}
}

func TestClientErrorMapping(t *testing.T) {
	c, err := NewClient(Config{
		AppID:     "54321:TestApp",
		SessionID: "expired",
		HTTPClient: &http.Client{
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return jsonResponse(http.StatusOK, `{"success":true,"result":{"component":"Medal.unlock","data":{"success":false,"error":{"code":111,"message":"Session expired"}}}}`), nil
			}),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.UnlockMedal(context.Background(), 10); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("err = %v, want ErrUnauthenticated", err)
	}

	c2, err := NewClient(Config{
		AppID: "54321:TestApp",
		HTTPClient: &http.Client{
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return jsonResponse(http.StatusBadGateway, "bad gateway"), nil
			}),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := c2.PostScore(context.Background(), 10, 50); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}

	if _, err := NewClient(Config{}); err == nil {
		t.Fatal("expected error for missing AppID")
	}
	if _, err := NewClient(Config{AppID: "1:a", EncryptionKey: "not-base64!!!"}); err == nil {
		t.Fatal("expected error for invalid base64 key")
	}
	if _, err := NewClient(Config{AppID: "1:a", EncryptionKey: base64.StdEncoding.EncodeToString([]byte("short"))}); err == nil {
		t.Fatal("expected error for wrong-length AES key")
	}
	for _, badEndpoint := range []string{
		"javascript:alert(1)",
		"file:///etc/passwd",
		"https:///gateway.php",
		"https://www.newgrounds.io/gateway\n.php",
	} {
		if _, err := NewClient(Config{AppID: "1:a", Endpoint: badEndpoint}); err == nil {
			t.Errorf("expected error for invalid endpoint %q", badEndpoint)
		}
	}
}

func TestEncryptAES128CBCRandomIVAndResponseCap(t *testing.T) {
	key := []byte("0123456789abcdef")
	plain := []byte(`{"component":"Medal.unlock","parameters":{"id":1}}`)
	c1, err := encryptAES128CBC(key, plain)
	if err != nil {
		t.Fatalf("encrypt 1: %v", err)
	}
	c2, err := encryptAES128CBC(key, plain)
	if err != nil {
		t.Fatalf("encrypt 2: %v", err)
	}
	if c1 == c2 {
		t.Fatal("encryptAES128CBC produced identical ciphertext for two encryptions (fixed IV?)")
	}
	dec1, err := decryptAES128CBC(key, c1)
	if err != nil || !bytes.Equal(dec1, plain) {
		t.Fatalf("decrypt 1 = %q, %v", dec1, err)
	}
	dec2, err := decryptAES128CBC(key, c2)
	if err != nil || !bytes.Equal(dec2, plain) {
		t.Fatalf("decrypt 2 = %q, %v", dec2, err)
	}

	oversized := bytes.Repeat([]byte("a"), maxResponseBytes+64)
	client, err := NewClient(Config{
		AppID:     "54321:TestApp",
		SessionID: "sess-1",
		HTTPClient: &http.Client{
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewReader(oversized)),
				}, nil
			}),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.UnlockMedal(context.Background(), 1); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("oversized response err = %v, want ErrUnavailable", err)
	}
}
