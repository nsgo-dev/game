package admin

import (
	"strings"
	"testing"
	"time"
)

// TestHOTPMatchesRFC6238 checks the code computation against the SHA-1 test vectors of RFC 6238 Appendix B: the 20-byte ASCII secret "12345678901234567890", 8 digits and a 30-second step.
func TestHOTPMatchesRFC6238(t *testing.T) {
	secret := []byte("12345678901234567890")
	for _, v := range []struct {
		unix int64
		want string
	}{
		{59, "94287082"},
		{1111111109, "07081804"},
		{1111111111, "14050471"},
		{1234567890, "89005924"},
		{2000000000, "69279037"},
		{20000000000, "65353130"},
	} {
		if got := hotp(secret, totpStep(time.Unix(v.unix, 0)), 8); got != v.want {
			t.Errorf("T=%d: got %s, want %s", v.unix, got, v.want)
		}
	}
}

// TestHOTPMatchesRFC4226 checks the 6-digit truncation against the HOTP test values of RFC 4226 Appendix D.
func TestHOTPMatchesRFC4226(t *testing.T) {
	secret := []byte("12345678901234567890")
	want := []string{"755224", "287082", "359152", "969429", "338314", "254676", "287922", "162583", "399871", "520489"}
	for c, w := range want {
		if got := hotp(secret, uint64(c), 6); got != w {
			t.Errorf("counter %d: got %s, want %s", c, got, w)
		}
	}
}

func TestMatchTOTPWindow(t *testing.T) {
	secret := []byte("12345678901234567890")
	now := time.Unix(1111111111, 0)
	step := totpStep(now)
	for _, d := range []int64{-1, 0, 1} {
		code := hotp(secret, uint64(int64(step)+d), TOTPDigits)
		got, ok := matchTOTP(secret, code, now)
		if !ok || got != uint64(int64(step)+d) {
			t.Errorf("step %+d: got %d, %v", d, got, ok)
		}
	}
	for _, d := range []int64{-3, -2, 2, 3} {
		code := hotp(secret, uint64(int64(step)+d), TOTPDigits)
		if _, ok := matchTOTP(secret, code, now); ok {
			// Two neighboring steps can share a code by chance; only a match of a step outside the window is a failure.
			if s, _ := matchTOTP(secret, code, now); s == uint64(int64(step)+d) {
				t.Errorf("step %+d accepted", d)
			}
		}
	}
	if _, ok := matchTOTP(secret, "12345", now); ok {
		t.Error("a 5-digit code matched")
	}
	if _, ok := matchTOTP(secret, "", now); ok {
		t.Error("an empty code matched")
	}
}

func TestTOTPURI(t *testing.T) {
	got := TOTPURI("My Game", "ada", "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ")
	want := "otpauth://totp/My%20Game:ada?algorithm=SHA1&digits=6&issuer=My%20Game&period=30&secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	if got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
}

func TestNewTOTPSecretIsCanonical(t *testing.T) {
	s, err := NewTOTPSecret(strings.NewReader(strings.Repeat("k", 20)))
	if err != nil {
		t.Fatal(err)
	}
	key, err := decodeSecret(s)
	if err != nil || len(key) != totpSecretBytes || string(key) != strings.Repeat("k", 20) {
		t.Fatalf("%q decodes to %q, %v", s, key, err)
	}
	if _, err := decodeSecret(strings.ToLower(s)); err == nil {
		t.Error("a lower-case secret decoded")
	}
	if _, err := decodeSecret("GEZDGNBV"); err == nil {
		t.Error("a 5-byte secret decoded")
	}
}

func TestAllows(t *testing.T) {
	for _, c := range []struct {
		pattern, perm string
		want          bool
	}{
		{"*", "accounts.read", true},
		{"accounts.*", "accounts.suspend", true},
		{"accounts.*", "cloudsave.read", false},
		{"*.read", "accounts.read", true},
		{"*.read", "cloudsave.read.payload", false},
		{"cloudsave.read.payload", "cloudsave.read.payload", true},
		{"cloudsave.*", "cloudsave.read.payload", true},
		{"accounts.read", "accounts.suspend", false},
		{"accounts", "accounts.read", false},
	} {
		if got := Allows(c.pattern, c.perm); got != c.want {
			t.Errorf("Allows(%q, %q) = %v, want %v", c.pattern, c.perm, got, c.want)
		}
	}
	for _, p := range []string{"*", "a.b", "*.read", "svc.*", "cloudsave.read.payload", "a-b.c_d"} {
		if !validPattern(p) {
			t.Errorf("validPattern(%q) = false", p)
		}
	}
	for _, p := range []string{"", "a", ".b", "a.", "A.b", "a..b", "a.b.", "**", "*.*.*", "a.b c"} {
		if validPattern(p) {
			t.Errorf("validPattern(%q) = true", p)
		}
	}
	for _, p := range []string{"*", "*.read", "svc.*"} {
		if validPermission(p) {
			t.Errorf("validPermission(%q) = true", p)
		}
	}
}

func TestBuiltinRolesAreValid(t *testing.T) {
	for _, name := range BuiltinRoles() {
		perms, ok := BuiltinRole(name)
		if !ok || len(perms) == 0 {
			t.Fatalf("role %s has no permissions", name)
		}
		for _, p := range perms {
			if !validPattern(p) {
				t.Errorf("role %s: invalid pattern %q", name, p)
			}
		}
	}
	viewer := &Principal{Permissions: builtinRoles[RoleViewer]}
	if !viewer.Can(PermAuditRead) || viewer.Can("accounts.suspend") || viewer.Can("cloudsave.read.payload") {
		t.Errorf("viewer permissions: %v", viewer.Permissions)
	}
}
