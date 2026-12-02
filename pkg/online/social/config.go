package social

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/online/accounts/authtoken"
	"github.com/nsgo-dev/game/pkg/online/internal/cors"
)

// ConfigVersion is the configuration file schema version this package reads and writes.
const ConfigVersion = 1

// SchemaURL is where the JSON Schema of version 1 social service configuration files is published.
const SchemaURL = "https://nsgo.games/schemas/social.v1.json"

// DefaultAudience is the token audience Handler accepts when Config.Audience is empty.
const DefaultAudience = "social"

// Default limits applied when Config omits maxFriends or maxPendingInvites.
const (
	// DefaultMaxFriends is the default cap on mutual friends per account.
	DefaultMaxFriends = 100
	// DefaultMaxPendingInvites is the default cap on outgoing pending invites per account.
	DefaultMaxPendingInvites = 50
)

// RateLimitConfig caps how many outgoing friend invitations one account may send within Window.
// Both Limit and Window must be positive when configured; the zero value disables rate limiting.
type RateLimitConfig struct {
	// Limit is the maximum outgoing invites allowed per account within Window.
	Limit int `yaml:"limit,omitempty"`
	// Window is the rolling duration over which Limit applies (whole seconds from 1s to 24h).
	Window Duration `yaml:"window,omitempty"`
}

// IsZero reports whether both Limit and Window are unset.
func (r RateLimitConfig) IsZero() bool { return r.Limit == 0 && r.Window == 0 }

// Config is the social service's configuration, kept in a YAML file:
//
//	version: 1
//	audience: social
//	maxFriends: 100
//	maxPendingInvites: 50
//	inviteRateLimit:
//	  limit: 20
//	  window: 1h
//	allowedOrigins:
//	  - https://play.example.com
//
// Unknown fields, duplicate keys and trailing documents are refused. Optional fields keep what the file says,
// so a parsed file marshals back to the same fields in fixed key order with 2-space indentation,
// and a file in that form round-trips byte for byte.
type Config struct {
	// Version is the schema version; it must be ConfigVersion.
	Version int `yaml:"version"`
	// Audience is the token audience Handler accepts; empty means DefaultAudience.
	// It must not be "accounts" or "admin".
	Audience string `yaml:"audience,omitempty"`
	// MaxFriends caps mutual friends per account; 0 uses DefaultMaxFriends.
	MaxFriends int `yaml:"maxFriends,omitempty"`
	// MaxPendingInvites caps outgoing pending invitations per account; 0 uses DefaultMaxPendingInvites.
	MaxPendingInvites int `yaml:"maxPendingInvites,omitempty"`
	// InviteRateLimit optionally caps outgoing friend invitations per account over a rolling window.
	InviteRateLimit RateLimitConfig `yaml:"inviteRateLimit,omitempty"`
	// DisableFriendCodes disables friend code lookup and generation when true.
	DisableFriendCodes bool `yaml:"disableFriendCodes,omitempty"`
	// AllowedOrigins lists browser origins allowed to call Handler via CORS.
	AllowedOrigins []string `yaml:"allowedOrigins,omitempty"`
}

// DefaultConfig returns a valid version 1 configuration with default limits and no rate limit.
func DefaultConfig() Config {
	return Config{
		Version:           ConfigVersion,
		MaxFriends:        DefaultMaxFriends,
		MaxPendingInvites: DefaultMaxPendingInvites,
	}
}

// TokenAudience returns Audience, or DefaultAudience when Audience is empty.
func (c Config) TokenAudience() string {
	if c.Audience == "" {
		return DefaultAudience
	}
	return c.Audience
}

// EffectiveMaxFriends returns MaxFriends, or DefaultMaxFriends when zero.
func (c Config) EffectiveMaxFriends() int {
	if c.MaxFriends == 0 {
		return DefaultMaxFriends
	}
	return c.MaxFriends
}

// EffectiveMaxPendingInvites returns MaxPendingInvites, or DefaultMaxPendingInvites when zero.
func (c Config) EffectiveMaxPendingInvites() int {
	if c.MaxPendingInvites == 0 {
		return DefaultMaxPendingInvites
	}
	return c.MaxPendingInvites
}

// Validate checks that c is a valid version 1 social service configuration.
func (c Config) Validate() error {
	if c.Version != ConfigVersion {
		return loaderr.Errorf("version", fmt.Sprintf("set version: %d at the top of the social config", ConfigVersion), "social: unsupported config version %d (want %d)", c.Version, ConfigVersion)
	}
	if c.Audience == authtoken.AccountServiceAudience {
		return loaderr.Errorf("audience", fmt.Sprintf("set audience to a dedicated service name such as %q, not %q", DefaultAudience, authtoken.AccountServiceAudience), "social: audience %q is reserved for the account service", authtoken.AccountServiceAudience)
	}
	if c.Audience == authtoken.AdminAudience {
		return loaderr.Errorf("audience", fmt.Sprintf("set audience to a dedicated service name such as %q, not %q", DefaultAudience, authtoken.AdminAudience), "social: audience %q is reserved for operator tokens", authtoken.AdminAudience)
	}
	if c.MaxFriends < 0 {
		return loaderr.Errorf("maxFriends", "set maxFriends to a positive integer, or omit it for the default", "social: maxFriends %d must not be negative", c.MaxFriends)
	}
	if c.MaxPendingInvites < 0 {
		return loaderr.Errorf("maxPendingInvites", "set maxPendingInvites to a positive integer, or omit it for the default", "social: maxPendingInvites %d must not be negative", c.MaxPendingInvites)
	}
	if !c.InviteRateLimit.IsZero() {
		if c.InviteRateLimit.Limit <= 0 {
			return loaderr.Errorf("inviteRateLimit.limit", "set inviteRateLimit.limit to a positive integer, or remove inviteRateLimit", "social: inviteRateLimit.limit %d must be positive", c.InviteRateLimit.Limit)
		}
		w := time.Duration(c.InviteRateLimit.Window)
		if w < time.Second || w > 24*time.Hour || w%time.Second != 0 {
			return loaderr.Errorf("inviteRateLimit.window", "set inviteRateLimit.window to whole seconds from 1s to 24h such as 10m or 1h", "social: inviteRateLimit.window %v must be whole seconds from 1s to 24h", w)
		}
	}
	if err := cors.ValidateOrigins(c.AllowedOrigins); err != nil {
		return loaderr.Errorf("allowedOrigins", "set each allowedOrigins entry to an origin such as https://play.example.com with no path, query or fragment", "social: %w", err)
	}
	return nil
}

// ParseConfig decodes and validates a YAML social configuration. Unknown fields, duplicate keys and trailing documents are refused.
func ParseConfig(data []byte) (Config, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return Config{}, loaderr.Locate(loaderr.Errorf("", fmt.Sprintf("add a social config starting with version: %d", ConfigVersion), "social: empty config"), "", data, "")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var c Config
	if err := dec.Decode(&c); err != nil {
		return Config{}, loaderr.Locate(fmt.Errorf("social: config: %w", err), "", data, "check the YAML syntax and field names in the social config")
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return Config{}, loaderr.Locate(loaderr.Errorf("", "keep a single YAML document in the social config and remove any --- separator", "social: config: unexpected trailing YAML document"), "", data, "")
		}
		return Config{}, loaderr.Locate(fmt.Errorf("social: config: %w", err), "", data, "remove trailing YAML content after the social config")
	}
	if len(c.AllowedOrigins) == 0 {
		c.AllowedOrigins = nil
	}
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
		return nil, fmt.Errorf("social: config: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("social: config: %w", err)
	}
	return buf.Bytes(), nil
}

// Duration is a time.Duration written in YAML as Go duration text ("10m", "1h30m").
type Duration time.Duration

// IsZero reports whether d is zero, so an omitted duration stays omitted.
func (d Duration) IsZero() bool { return d == 0 }

// MarshalYAML writes d as its shortest Go duration text: "10m" rather than "10m0s".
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
			Problem: fmt.Sprintf("line %d: want a duration such as 10m", n.Line),
			Fix:     "write the duration as a Go duration string such as 10m or 1h",
		}
	}
	v, err := time.ParseDuration(n.Value)
	if err != nil {
		return &loaderr.Error{
			Line:    n.Line,
			Column:  n.Column,
			Problem: fmt.Sprintf("line %d: %v", n.Line, err),
			Fix:     "write a valid Go duration string such as 10m or 1h30m",
			Err:     err,
		}
	}
	*d = Duration(v)
	return nil
}
