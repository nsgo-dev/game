package identity

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOIDCVerify(t *testing.T) {
	k, _ := rsa.GenerateKey(rand.Reader, 2048)
	n := base64.RawURLEncoding.EncodeToString(k.N.Bytes())
	e := base64.RawURLEncoding.EncodeToString(bigIntBytes(k.E))
	issuer := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/jwks.json" {
			json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]string{"kid": "k", "kty": "RSA", "alg": "RS256", "n": n, "e": e}}})
			return
		}
		w.WriteHeader(404)
	}))
	defer srv.Close()
	issuer = srv.URL
	head := b64(map[string]string{"alg": "RS256", "kid": "k"})
	pay := b64(map[string]any{"iss": issuer, "sub": "acct", "aud": "app", "exp": time.Now().Add(time.Hour).Unix()})
	sig, _ := rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, func() []byte { h := sha256.Sum256([]byte(head + "." + pay)); return h[:] }())
	tok := fmt.Sprintf("%s.%s.%s", head, pay, base64.RawURLEncoding.EncodeToString(sig))
	v := OIDC{Issuer: issuer, ClientIDs: []string{"app"}}
	if got, err := v.VerifyIdentity(context.Background(), tok); err != nil || got != "acct" {
		t.Fatalf("got=%q err=%v", got, err)
	}
}
func TestOIDCRefusesBadTokensAndFollowsKeyRotation(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	key1, _ := rsa.GenerateKey(rand.Reader, 2048)
	key2, _ := rsa.GenerateKey(rand.Reader, 2048)
	jwk := func(kid string, k *rsa.PrivateKey) map[string]any {
		// x5c and key_ops are arrays, as in Microsoft's and Auth0's key sets.
		return map[string]any{"kid": kid, "kty": "RSA", "alg": "RS256", "n": base64.RawURLEncoding.EncodeToString(k.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(bigIntBytes(k.E)), "x5c": []string{"MIIC"}, "key_ops": []string{"verify"}}
	}
	published := []any{jwk("k1", key1)}
	fetches := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fetches++
		json.NewEncoder(w).Encode(map[string]any{"keys": published})
	}))
	defer srv.Close()
	sign := func(kid string, k *rsa.PrivateKey, claims map[string]any) string {
		head := b64(map[string]string{"alg": "RS256", "kid": kid})
		pay := b64(claims)
		digest := sha256.Sum256([]byte(head + "." + pay))
		sig, err := rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, digest[:])
		if err != nil {
			t.Fatal(err)
		}
		return head + "." + pay + "." + base64.RawURLEncoding.EncodeToString(sig)
	}
	claims := func(edit func(map[string]any)) map[string]any {
		c := map[string]any{"iss": "https://issuer.example", "sub": "player", "aud": []string{"other", "app"}, "exp": now.Add(time.Hour).Unix()}
		if edit != nil {
			edit(c)
		}
		return c
	}
	v := &OIDC{Issuer: "https://issuer.example", JWKSURL: srv.URL, ClientIDs: []string{"app"}, Now: func() time.Time { return now }}
	if got, err := v.VerifyIdentity(context.Background(), sign("k1", key1, claims(nil))); err != nil || got != "player" {
		t.Fatalf("valid token = %q, %v", got, err)
	}
	good := sign("k1", key1, claims(nil))
	for name, token := range map[string]string{
		"wrong audience":   sign("k1", key1, claims(func(c map[string]any) { c["aud"] = "other" })),
		"wrong issuer":     sign("k1", key1, claims(func(c map[string]any) { c["iss"] = "https://evil.example" })),
		"expired":          sign("k1", key1, claims(func(c map[string]any) { c["exp"] = now.Add(-time.Minute).Unix() })),
		"not yet valid":    sign("k1", key1, claims(func(c map[string]any) { c["nbf"] = now.Add(time.Minute).Unix() })),
		"no subject":       sign("k1", key1, claims(func(c map[string]any) { delete(c, "sub") })),
		"wrong key":        sign("k1", key2, claims(nil)),
		"tampered payload": good[:strings.IndexByte(good, '.')+1] + b64(claims(func(c map[string]any) { c["sub"] = "admin" })) + good[strings.LastIndexByte(good, '.'):],
		"malformed":        "not-a-jwt",
	} {
		if _, err := v.VerifyIdentity(context.Background(), token); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: err = %v, want ErrInvalidToken", name, err)
		}
	}
	// A key the issuer rotated in is fetched once the cache is old enough to refresh for an unknown key ID.
	published = []any{jwk("k1", key1), jwk("k2", key2)}
	rotated := sign("k2", key2, claims(nil))
	if _, err := v.VerifyIdentity(context.Background(), rotated); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("unknown key within five minutes = %v, want ErrInvalidToken", err)
	}
	now = now.Add(6 * time.Minute)
	before := fetches
	if got, err := v.VerifyIdentity(context.Background(), rotated); err != nil || got != "player" {
		t.Fatalf("rotated key = %q, %v", got, err)
	}
	if fetches != before+1 {
		t.Fatalf("JWKS fetched %d times for the rotated key, want 1", fetches-before)
	}
}

func TestOIDCVerifyES256(t *testing.T) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := k.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	x := base64.RawURLEncoding.EncodeToString(raw[1:33])
	y := base64.RawURLEncoding.EncodeToString(raw[33:65])
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]string{
			"kid": "ec1", "kty": "EC", "crv": "P-256", "alg": "ES256", "x": x, "y": y,
		}}})
	}))
	defer srv.Close()
	head := b64(map[string]string{"alg": "ES256", "kid": "ec1"})
	pay := b64(map[string]any{"iss": "https://issuer.example", "sub": "ec-acct", "aud": "app", "exp": time.Now().Add(time.Hour).Unix()})
	digest := sha256.Sum256([]byte(head + "." + pay))
	r, s, err := ecdsa.Sign(rand.Reader, k, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	var sig [64]byte
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	tok := fmt.Sprintf("%s.%s.%s", head, pay, base64.RawURLEncoding.EncodeToString(sig[:]))
	v := OIDC{Issuer: "https://issuer.example", JWKSURL: srv.URL, ClientIDs: []string{"app"}}
	if got, err := v.VerifyIdentity(context.Background(), tok); err != nil || got != "ec-acct" {
		t.Fatalf("got=%q err=%v", got, err)
	}
	// Off-curve P-256 coordinates must be rejected during JWK parsing.
	bad := make([]byte, 32)
	if _, _, err := parseJWK(json.RawMessage(fmt.Sprintf(`{"kid":"bad","kty":"EC","crv":"P-256","x":%q,"y":%q}`,
		base64.RawURLEncoding.EncodeToString(bad), base64.RawURLEncoding.EncodeToString(bad)))); err == nil {
		t.Fatal("parseJWK accepted off-curve EC coordinates")
	}
}

func b64(v any) string { b, _ := json.Marshal(v); return base64.RawURLEncoding.EncodeToString(b) }
func bigIntBytes(v int) []byte {
	if v < 256 {
		return []byte{byte(v)}
	}
	return []byte{1, 0, 1}
}
