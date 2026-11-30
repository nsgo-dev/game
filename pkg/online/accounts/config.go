package accounts

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/online/accounts/authtoken"
	"github.com/nsgo-dev/game/pkg/online/admin"
	"github.com/nsgo-dev/game/pkg/online/internal/cors"
	"github.com/nsgo-dev/game/pkg/online/servicehealth"
)

// ConfigVersion is the configuration file schema version this package reads and writes.
const ConfigVersion = 1

// Config is the account service's settings, kept in a YAML file:
//
//	version: 1
//	issuer: https://accounts.example.com
//	audience: my-game
//	audiences:
//	  - cloudsave
//	  - leaderboard
//	tokenTTL: 15m
//	password:
//	  minLength: 10
//	  argon2id:
//	    time: 2
//	    memoryKiB: 19456
//	    threads: 1
//	allowedOrigins:
//	  - https://play.example.com
//	metrics: 127.0.0.1:9101
//
// An optional admin: block (admin.Config) at the end gives the daemon an admin listener for operators.
//
// Unknown fields are refused. Marshal writes the canonical form: the fields in this order, durations in their shortest text, disableGuests only when true, audiences and allowedOrigins only when they have entries and metrics only when set. A file in that form, such as one Marshal wrote, reads back and writes again unchanged; a hand-written file in another order or spelling is normalized.
type Config struct {
	// Version is the schema version; it must be ConfigVersion.
	Version int `yaml:"version"`
	// Issuer names the service in its tokens, usually its URL.
	Issuer string `yaml:"issuer"`
	// Audience names the game's servers, the audience of the tokens sign-in and Refresh return and of the key set. A player sends these tokens to every game server it joins, so they reach no other service.
	Audience string `yaml:"audience"`
	// Audiences are the other services a device may get tokens for with RefreshFor, such as "cloudsave" and "leaderboard"; each such service accepts only tokens for its own audience. Tokens for ServiceAudience, which the service's own bearer endpoints accept, are always available and not listed.
	Audiences []string `yaml:"audiences,omitempty"`
	// TokenTTL is how long a token stays valid, in whole seconds from 1s to 24h.
	TokenTTL Duration `yaml:"tokenTTL"`
	// DisableGuests refuses CreateGuest, so every account starts with an email address or an identity.
	DisableGuests bool `yaml:"disableGuests,omitempty"`
	// Password sets the password rules and hash cost.
	Password PasswordConfig `yaml:"password"`
	// AllowedOrigins lists the web origins ("https://play.example.com") whose pages may call the service from a browser. The handler answers their CORS preflight requests; other origins get no CORS headers, so browsers refuse their requests. Native clients send no origin and need no entry.
	AllowedOrigins []string `yaml:"allowedOrigins,omitempty"`
	// Metrics, when set, is the TCP address the service's daemon (accountsd serve) serves GET /healthz, /readyz and /metrics on, such as 127.0.0.1:9101, on a listener of its own apart from the one players reach. The endpoints have no authentication, so keep a non-loopback address such as :9101 on a private network the public proxy does not forward to; the daemon logs a warning for one. Empty serves none of them. Service ignores it: a program that builds its own server mounts a servicehealth.Health itself.
	Metrics string `yaml:"metrics,omitempty"`
	// Admin, when set, gives the daemon an admin listener of its own for operators (package admin); without it the daemon serves no admin route.
	Admin *admin.Config `yaml:"admin,omitempty"`
}

// PasswordConfig is the password rules and the argon2id cost.
type PasswordConfig struct {
	// MinLength is the fewest characters a password may have, at least 8.
	MinLength int `yaml:"minLength"`
	// Argon2id is the hash cost of new and rehashed passwords.
	Argon2id Argon2Params `yaml:"argon2id"`
}

// MaxPasswordBytes is the longest password, in bytes, the service hashes.
const MaxPasswordBytes = 1024

// DefaultConfig returns a configuration for issuer and audience, with tokens also available for the "cloudsave" and "leaderboard" audiences the cloud save and leaderboard services accept by default, a 15-minute token TTL, guests allowed, passwords of at least 10 characters and OWASP's recommended argon2id cost (19 MiB, 2 passes, 1 lane).
func DefaultConfig(issuer, audience string) Config {
	return Config{
		Version:   ConfigVersion,
		Issuer:    issuer,
		Audience:  audience,
		Audiences: []string{"cloudsave", "leaderboard"},
		TokenTTL:  Duration(15 * time.Minute),
		Password:  PasswordConfig{MinLength: 10, Argon2id: DefaultArgon2Params()},
	}
}

// Validate checks that c is a complete version 1 configuration.
func (c Config) Validate() error {
	if c.Version != ConfigVersion {
		return loaderr.Errorf("version", fmt.Sprintf("set version: %d at the top of the accounts config", ConfigVersion), "accounts: unsupported config version %d (want %d)", c.Version, ConfigVersion)
	}
	if c.Issuer == "" {
		return loaderr.Errorf("issuer", "set issuer to the service identifier such as its URL", "accounts: config needs an issuer and an audience")
	}
	if c.Audience == "" {
		return loaderr.Errorf("audience", "set audience to the game name tokens are issued for", "accounts: config needs an issuer and an audience")
	}
	if c.Audience == ServiceAudience {
		return loaderr.Errorf("audience", fmt.Sprintf("set audience to the game name, not %q, which names the account service itself", ServiceAudience), "accounts: audience %q is reserved for the account service", ServiceAudience)
	}
	if c.Audience == authtoken.AdminAudience {
		return loaderr.Errorf("audience", fmt.Sprintf("set audience to the game name, not %q, which names operator tokens", authtoken.AdminAudience), "accounts: audience %q is reserved for operator tokens", authtoken.AdminAudience)
	}
	seen := make(map[string]bool, len(c.Audiences))
	for i, a := range c.Audiences {
		path := fmt.Sprintf("audiences[%d]", i)
		switch {
		case a == "":
			return loaderr.Errorf(path, "set each audiences entry to a service name such as cloudsave", "accounts: empty audience in audiences")
		case a == c.Audience:
			return loaderr.Errorf(path, "remove the game's audience from audiences: tokens for game servers must not reach other services", "accounts: audiences lists the game audience %q", a)
		case a == ServiceAudience:
			return loaderr.Errorf(path, fmt.Sprintf("remove %q from audiences: tokens for the account service are always available", ServiceAudience), "accounts: audiences lists the reserved audience %q", a)
		case a == authtoken.AdminAudience:
			return loaderr.Errorf(path, fmt.Sprintf("remove %q from audiences: operator tokens are never issued to players", authtoken.AdminAudience), "accounts: audiences lists the reserved audience %q", a)
		case seen[a]:
			return loaderr.Errorf(path, "remove the duplicate audiences entry", "accounts: audience %q listed twice", a)
		}
		seen[a] = true
	}
	ttl := time.Duration(c.TokenTTL)
	if ttl < time.Second || ttl > 24*time.Hour || ttl%time.Second != 0 {
		return loaderr.Errorf("tokenTTL", "set tokenTTL to whole seconds between 1s and 24h such as 15m", "accounts: tokenTTL %v must be whole seconds from 1s to 24h", ttl)
	}
	if c.Password.MinLength < 8 || c.Password.MinLength > MaxPasswordBytes {
		return loaderr.Errorf("password.minLength", fmt.Sprintf("set password.minLength to an integer from 8 to %d", MaxPasswordBytes), "accounts: password minLength %d must be from 8 to %d", c.Password.MinLength, MaxPasswordBytes)
	}
	if err := c.Password.Argon2id.validateAt("password.argon2id"); err != nil {
		return err
	}
	if err := cors.ValidateOrigins(c.AllowedOrigins); err != nil {
		return loaderr.Errorf("allowedOrigins", "set each allowedOrigins entry to an origin such as https://play.example.com with no path, query or fragment", "accounts: %w", err)
	}
	if c.Metrics != "" {
		if err := servicehealth.CheckAddr(c.Metrics); err != nil {
			return loaderr.Errorf("metrics", "set metrics to a listen address with a port such as 127.0.0.1:9101, or remove it to serve no metrics", "accounts: metrics: %w", err)
		}
	}
	return c.Admin.Validate("admin")
}

// ParseConfig decodes and validates a YAML configuration. Unknown fields and trailing documents are refused.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	if len(bytes.TrimSpace(data)) == 0 {
		return Config{}, loaderr.Locate(loaderr.Errorf("", fmt.Sprintf("add an accounts config starting with version: %d", ConfigVersion), "accounts: empty config"), "", data, "")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return Config{}, loaderr.Locate(fmt.Errorf("accounts: config: %w", err), "", data, "check the YAML syntax and field names in the accounts config")
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return Config{}, loaderr.Locate(loaderr.Errorf("", "keep a single YAML document in the accounts config and remove any --- separator", "accounts: config: unexpected trailing YAML document"), "", data, "")
		}
		return Config{}, loaderr.Locate(fmt.Errorf("accounts: config: %w", err), "", data, "remove trailing YAML content after the accounts config")
	}
	if len(c.Audiences) == 0 {
		c.Audiences = nil
	}
	if len(c.AllowedOrigins) == 0 {
		c.AllowedOrigins = nil
	}
	c.Admin.Normalize()
	if err := c.Validate(); err != nil {
		return Config{}, loaderr.Locate(err, "", data, "")
	}
	return c, nil
}

// Marshal validates c and encodes it as deterministic 2-space YAML.
func (c Config) Marshal() ([]byte, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(c); err != nil {
		_ = enc.Close()
		return nil, fmt.Errorf("accounts: config: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("accounts: config: %w", err)
	}
	return buf.Bytes(), nil
}

// Duration is a time.Duration written in YAML as Go duration text ("15m", "1h30m").
type Duration time.Duration

// MarshalYAML writes d as its shortest Go duration text: "15m" rather than "15m0s".
func (d Duration) MarshalYAML() (any, error) {
	s := time.Duration(d).String()
	if strings.HasSuffix(s, "m0s") {
		s = s[:len(s)-2]
	}
	if strings.HasSuffix(s, "h0m") {
		s = s[:len(s)-2]
	}
	return s, nil
}

// UnmarshalYAML reads Go duration text.
func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!str" {
		return &loaderr.Error{
			Line:    n.Line,
			Column:  n.Column,
			Problem: fmt.Sprintf("line %d: want a duration such as 15m", n.Line),
			Fix:     "write the duration as a Go duration string such as 15m or 1h",
		}
	}
	v, err := time.ParseDuration(n.Value)
	if err != nil {
		return &loaderr.Error{
			Line:    n.Line,
			Column:  n.Column,
			Problem: fmt.Sprintf("line %d: %v", n.Line, err),
			Fix:     "write a valid Go duration string such as 15m or 1h30m",
			Err:     err,
		}
	}
	*d = Duration(v)
	return nil
}
