package admin

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/binary"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"
)

// TOTP parameters: the defaults of RFC 6238 that every authenticator app supports.
const (
	// TOTPPeriod is the time step a code is valid for.
	TOTPPeriod = 30 * time.Second
	// TOTPDigits is the length of a code.
	TOTPDigits = 6
	// totpSkew is how many steps before and after the current one a code may come from, for clock drift and typing time.
	totpSkew = 1
	// totpSecretBytes is the length of a new secret: 160 bits, the size of an HMAC-SHA1 key RFC 4226 recommends.
	totpSecretBytes = 20
)

// hotp returns the RFC 4226 HOTP value of key at counter with digits digits (HMAC-SHA1, dynamic truncation).
func hotp(key []byte, counter uint64, digits int) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	bin := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	mod := uint32(1)
	for range digits {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", digits, bin%mod)
}

// totpStep returns the RFC 6238 time step of t: the number of whole TOTPPeriods since the Unix epoch.
func totpStep(t time.Time) uint64 {
	return uint64(t.Unix()) / uint64(TOTPPeriod/time.Second)
}

// TOTPCode returns the RFC 6238 code of secret at time t: TOTPDigits digits, HMAC-SHA1 and a TOTPPeriod time step, as authenticator apps compute it.
func TOTPCode(secret []byte, t time.Time) string {
	return hotp(secret, totpStep(t), TOTPDigits)
}

// matchTOTP returns the time step code is valid for at now, trying the current step and totpSkew steps on either side, and false when it matches none. The comparison takes the same time whichever step matches.
func matchTOTP(secret []byte, code string, now time.Time) (uint64, bool) {
	if len(code) != TOTPDigits {
		return 0, false
	}
	step := totpStep(now)
	var found uint64
	ok := 0
	for d := -totpSkew; d <= totpSkew; d++ {
		s := step + uint64(d)
		if d < 0 && step < uint64(-d) {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(hotp(secret, s, TOTPDigits)), []byte(code)) == 1 && ok == 0 {
			found, ok = s, 1
		}
	}
	return found, ok == 1
}

// NewTOTPSecret returns a new random TOTP secret read from r, in the unpadded base32 that TOTPSecret.Secret and authenticator apps take.
func NewTOTPSecret(r io.Reader) (string, error) {
	key := make([]byte, totpSecretBytes)
	if _, err := io.ReadFull(r, key); err != nil {
		return "", fmt.Errorf("admin: TOTP secret: %w", err)
	}
	return base32NoPad.EncodeToString(key), nil
}

// TOTPURI returns the otpauth:// URI of an operator's secret that an authenticator app enrolls from, usually shown as a QR code: the account is "<issuer>:<operator>", with the issuer also as a parameter, SHA1, TOTPDigits digits and a TOTPPeriod period.
func TOTPURI(issuer, operator, secret string) string {
	label := url.PathEscape(issuer) + ":" + url.PathEscape(operator)
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", fmt.Sprint(TOTPDigits))
	q.Set("period", fmt.Sprint(int(TOTPPeriod/time.Second)))
	return "otpauth://totp/" + label + "?" + strings.ReplaceAll(q.Encode(), "+", "%20")
}
