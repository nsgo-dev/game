package accounts

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/language"
)

// Template names passed to Mailer.Send.
const (
	// MailVerifyEmail asks a player to verify their email address.
	// data holds "code" (the single-use verification code), "expires" (RFC 3339), "ttl" (short duration text such as "15m"), "account" (the account ID), "issuer" (Config.Issuer), and optionally "locale".
	MailVerifyEmail = "verify_email"
	// MailPasswordReset asks a player to reset a forgotten password.
	// data holds "code" (the single-use reset code), "expires" (RFC 3339), "ttl" (short duration text such as "15m"), "issuer" (Config.Issuer), and optionally "locale".
	MailPasswordReset = "password_reset"
)

// Mailer delivers email verification and password reset messages.
// template is MailVerifyEmail or MailPasswordReset. data holds the template values, including the single-use code, which is a secret: implementations must not log data or include it in errors.
type Mailer interface {
	Send(ctx context.Context, to, template string, data map[string]string) error
}

// MailerFunc adapts a function to Mailer.
type MailerFunc func(ctx context.Context, to, template string, data map[string]string) error

// Send calls f.
func (f MailerFunc) Send(ctx context.Context, to, template string, data map[string]string) error {
	return f(ctx, to, template, data)
}

type mailLocaleKey struct{}

// WithMailLocale returns a context carrying a preferred template locale (such as "en" or "zh-CN") for RequestEmailVerification and RequestPasswordReset. An invalid locale tag is ignored.
func WithMailLocale(ctx context.Context, locale string) context.Context {
	locale = strings.TrimSpace(locale)
	if !validLocale(locale) {
		return ctx
	}
	tag, err := language.Parse(locale)
	if err != nil || tag.IsRoot() {
		return ctx
	}
	return context.WithValue(ctx, mailLocaleKey{}, tag.String())
}

// MailLocaleFromContext returns the preferred template locale attached by WithMailLocale, or "" for none.
func MailLocaleFromContext(ctx context.Context) string {
	v, _ := ctx.Value(mailLocaleKey{}).(string)
	return v
}

// codeIDLen is the length of a verification or password-reset code ID: 16 random bytes in hex.
const codeIDLen = 32

// maxResetDelay bounds the timing-equalization pad on RequestPasswordReset so a slow SMTP timeout cannot stall unknown-address requests indefinitely.
const maxResetDelay = 2 * time.Second

// maxMailRateKeys bounds the in-memory per-address rate-limit table against unbounded growth from random addresses.
const maxMailRateKeys = 10_000

type mailRateKey struct {
	kind  string
	email string
}

type mailRateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	entries map[mailRateKey][]time.Time
}

func newMailRateLimiter(limit int, window time.Duration) *mailRateLimiter {
	return &mailRateLimiter{
		limit:   limit,
		window:  window,
		entries: map[mailRateKey][]time.Time{},
	}
}

func (l *mailRateLimiter) allow(kind, email string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-l.window)
	key := mailRateKey{kind: kind, email: email}
	if times, ok := l.entries[key]; ok {
		kept := pruneTimes(times, cutoff)
		if len(kept) >= l.limit {
			l.entries[key] = kept
			return false
		}
		l.entries[key] = append(kept, now)
		return true
	}
	if len(l.entries) >= maxMailRateKeys {
		for k, times := range l.entries {
			kept := pruneTimes(times, cutoff)
			if len(kept) == 0 {
				delete(l.entries, k)
			} else {
				l.entries[k] = kept
			}
		}
		// If still at capacity after pruning stale entries, evict only the entry with the oldest activity so random-address floods cannot wipe active rate-limit buckets.
		if len(l.entries) >= maxMailRateKeys {
			var oldestKey mailRateKey
			var oldestTime time.Time
			first := true
			for k, times := range l.entries {
				last := times[len(times)-1]
				if first || last.Before(oldestTime) {
					oldestKey = k
					oldestTime = last
					first = false
				}
			}
			if !first {
				delete(l.entries, oldestKey)
			}
		}
	}
	l.entries[key] = []time.Time{now}
	return true
}

func pruneTimes(times []time.Time, cutoff time.Time) []time.Time {
	i := 0
	for i < len(times) && !times[i].After(cutoff) {
		i++
	}
	if i == 0 {
		return times
	}
	if i == len(times) {
		return nil
	}
	return append([]time.Time(nil), times[i:]...)
}

func (s *Service) codeTTL() time.Duration {
	if s.cfg.Mail != nil && s.cfg.Mail.CodeTTL != 0 {
		return time.Duration(s.cfg.Mail.CodeTTL)
	}
	return DefaultCodeTTL
}

func (s *Service) mailRateConfig() (int, time.Duration) {
	limit := DefaultMailRateLimit
	window := DefaultMailRateWindow
	if s.cfg.Mail != nil {
		if s.cfg.Mail.RateLimit > 0 {
			limit = s.cfg.Mail.RateLimit
		}
		if s.cfg.Mail.RateWindow != 0 {
			window = time.Duration(s.cfg.Mail.RateWindow)
		}
	}
	return limit, window
}

// RequestEmailVerification creates a single-use, expiring verification code for accountID's email address and sends it through Options.Mailer. It returns ErrMailDisabled when no Mailer is configured, ErrNotFound when the account does not exist or has no email address, *SuspendedError when suspended, and ErrRateLimited when too many verification emails were requested for the address within the configured window. When the address is already verified it succeeds without sending mail.
func (s *Service) RequestEmailVerification(ctx context.Context, accountID string) error {
	if s.mailer == nil {
		return ErrMailDisabled
	}
	a, err := s.store.Account(ctx, accountID)
	if err != nil {
		return s.storeError("account", err)
	}
	if a.Email == "" {
		return ErrNotFound
	}
	if err := s.checkSuspension(ctx, a, "verify_email"); err != nil {
		return err
	}
	if a.EmailVerified {
		return nil
	}
	now := s.timestamp()
	if !s.mailLimiter.allow(CodeVerifyEmail, a.Email, now) {
		return ErrRateLimited
	}
	id, secret, secretHash, err := s.newCodeSecret()
	if err != nil {
		return err
	}
	ttl := s.codeTTL()
	expires := now.Add(ttl)
	code := Code{
		ID:         id,
		AccountID:  a.ID,
		Kind:       CodeVerifyEmail,
		Email:      a.Email,
		SecretHash: secretHash,
		Created:    now,
		Expires:    expires,
	}
	if err := s.store.CreateCode(ctx, code); err != nil {
		return s.storeError("create code", err)
	}
	data := map[string]string{
		"code":    id + "." + secret,
		"expires": expires.Format(time.RFC3339),
		"ttl":     shortDurationText(ttl),
		"account": a.ID,
		"issuer":  s.cfg.Issuer,
	}
	if loc := MailLocaleFromContext(ctx); loc != "" {
		data["locale"] = loc
	}
	if err := s.mailer.Send(ctx, a.Email, MailVerifyEmail, data); err != nil {
		_ = s.store.DeleteCode(context.Background(), id)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		s.log.ErrorContext(ctx, "accounts: verification email failed", "account", a.ID, "err", err)
		return fmt.Errorf("accounts: send verification email: %w", err)
	}
	s.log.InfoContext(ctx, "accounts: verification email sent", "account", a.ID)
	return nil
}

// VerifyEmail consumes a single-use email verification code and marks the account's email address as verified. It returns ErrInvalidCode for a malformed, unknown, wrong-kind, already-used or expired code, and *SuspendedError (without consuming the code) when the account is suspended.
func (s *Service) VerifyEmail(ctx context.Context, code string) error {
	id, secret, ok := parseCode(code)
	if !ok {
		return ErrInvalidCode
	}
	accountID, err := s.store.VerifyEmailCode(ctx, id, hashSecret(secret), s.timestamp())
	if err != nil {
		if errors.Is(err, ErrSuspended) && accountID != "" {
			a, aerr := s.store.Account(ctx, accountID)
			if aerr != nil {
				return s.storeError("account", aerr)
			}
			return suspendedError(a.Suspension)
		}
		return s.storeError("verify email", err)
	}
	s.log.InfoContext(ctx, "accounts: email verified", "account", accountID)
	return nil
}

// RequestPasswordReset sends a single-use password-reset code when email belongs to an active account. An unknown (or suspended) address answers nil and takes as long as a known one, so the call does not reveal whether an address has an account. It returns ErrMailDisabled when no Mailer is configured, ErrInvalidEmail for a malformed address, and ErrRateLimited when too many reset requests arrive for the address within the configured window (applied identically to known and unknown addresses).
func (s *Service) RequestPasswordReset(ctx context.Context, email string) error {
	if s.mailer == nil {
		return ErrMailDisabled
	}
	email, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	now := s.timestamp()
	if !s.mailLimiter.allow(CodePasswordReset, email, now) {
		return ErrRateLimited
	}
	start := time.Now()
	id, secret, secretHash, err := s.newCodeSecret()
	if err != nil {
		return err
	}
	a, _, err := s.store.AccountByEmail(ctx, email)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return s.storeError("account by email", err)
	}
	if err == nil && !a.Suspension.ActiveAt(s.now()) {
		ttl := s.codeTTL()
		expires := now.Add(ttl)
		code := Code{
			ID:         id,
			AccountID:  a.ID,
			Kind:       CodePasswordReset,
			Email:      a.Email,
			SecretHash: secretHash,
			Created:    now,
			Expires:    expires,
		}
		if cerr := s.store.CreateCode(ctx, code); cerr != nil {
			return s.storeError("create code", cerr)
		}
		data := map[string]string{
			"code":    id + "." + secret,
			"expires": expires.Format(time.RFC3339),
			"ttl":     shortDurationText(ttl),
			"issuer":  s.cfg.Issuer,
		}
		if loc := MailLocaleFromContext(ctx); loc != "" {
			data["locale"] = loc
		}
		sendErr := s.mailer.Send(ctx, a.Email, MailPasswordReset, data)
		elapsed := time.Since(start)
		if sendErr != nil {
			_ = s.store.DeleteCode(context.Background(), id)
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			// Never surface SMTP delivery failures to an unauthenticated reset caller, which would otherwise act as an account-enumeration oracle.
			s.log.ErrorContext(ctx, "accounts: password reset email failed", "account", a.ID, "err", sendErr)
		} else {
			s.recordResetDelay(elapsed)
			s.log.InfoContext(ctx, "accounts: password reset email sent", "account", a.ID)
		}
	}
	return s.padResetDelay(ctx, start)
}

// ResetPassword consumes a single-use password-reset code, replaces the account's password with newPassword, and revokes every open session of the account atomically. Tokens already issued stay valid until they expire. It returns ErrWeakPassword when newPassword violates policy, ErrInvalidCode for a malformed, unknown, wrong-kind, already-used or expired code, and *SuspendedError (without consuming the code) when the account is suspended.
func (s *Service) ResetPassword(ctx context.Context, code, newPassword string) error {
	if err := ValidatePassword(newPassword, s.cfg.Password.MinLength); err != nil {
		return err
	}
	id, secret, ok := parseCode(code)
	if !ok {
		return ErrInvalidCode
	}
	secretHash := hashSecret(secret)
	// Pre-check the code before spending an argon2id hash slot, so unauthenticated requests with invalid codes cannot exhaust CPU or memory.
	tok, err := s.store.Code(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return ErrInvalidCode
	}
	if err != nil {
		return s.storeError("code", err)
	}
	if tok.Kind != CodePasswordReset || subtle.ConstantTimeCompare([]byte(secretHash), []byte(tok.SecretHash)) != 1 || !s.timestamp().Before(tok.Expires) {
		return ErrInvalidCode
	}
	a, err := s.store.Account(ctx, tok.AccountID)
	if errors.Is(err, ErrNotFound) {
		return ErrInvalidCode
	}
	if err != nil {
		return s.storeError("account", err)
	}
	if a.Email == "" || a.Email != tok.Email {
		return ErrInvalidCode
	}
	if err := s.checkSuspension(ctx, a, "password_reset"); err != nil {
		return err
	}
	fresh, err := s.hashPassword(ctx, newPassword)
	if err != nil {
		return err
	}
	accountID, err := s.store.ResetPasswordCode(ctx, id, secretHash, fresh, s.timestamp())
	if err != nil {
		if errors.Is(err, ErrSuspended) && accountID != "" {
			a, aerr := s.store.Account(ctx, accountID)
			if aerr != nil {
				return s.storeError("account", aerr)
			}
			return suspendedError(a.Suspension)
		}
		return s.storeError("reset password", err)
	}
	s.log.InfoContext(ctx, "accounts: password reset", "account", accountID)
	return nil
}

func (s *Service) newCodeSecret() (id, secret, secretHash string, err error) {
	id, err = s.randomHex(16)
	if err != nil {
		return "", "", "", err
	}
	var raw [32]byte
	if _, err := io.ReadFull(s.rand, raw[:]); err != nil {
		return "", "", "", fmt.Errorf("accounts: code secret: %w", err)
	}
	secret = base64.RawURLEncoding.EncodeToString(raw[:])
	return id, secret, hashSecret(secret), nil
}

func parseCode(code string) (id, secret string, ok bool) {
	id, secret, ok = strings.Cut(code, ".")
	if !ok || len(id) != codeIDLen || len(secret) != base64.RawURLEncoding.EncodedLen(32) {
		return "", "", false
	}
	if _, err := hex.DecodeString(id); err != nil {
		return "", "", false
	}
	return id, secret, true
}

func (s *Service) recordResetDelay(d time.Duration) {
	if d > maxResetDelay {
		d = maxResetDelay
	}
	s.resetDelayMu.Lock()
	defer s.resetDelayMu.Unlock()
	if s.resetDelay == 0 {
		s.resetDelay = d
		return
	}
	s.resetDelay = (s.resetDelay*3 + d) / 4
}

func (s *Service) padResetDelay(ctx context.Context, start time.Time) error {
	s.resetDelayMu.Lock()
	target := s.resetDelay
	s.resetDelayMu.Unlock()
	remaining := target - time.Since(start)
	if remaining <= 0 {
		return nil
	}
	t := time.NewTimer(remaining)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func shortDurationText(d time.Duration) string {
	v, _ := Duration(d).MarshalYAML()
	s, _ := v.(string)
	return s
}
