package accounts

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/unicode/norm"
)

// PublicProfile is the safe subset of account data shown to other players.
type PublicProfile struct {
	AccountID   string
	Username    string
	DisplayName string
	AvatarURL   string
	Lang        string
	TimeZone    string
	Metadata    map[string]any
	Updated     time.Time
}

// ProfileUpdate is the public profile an account sets with PublicDirectory.Set: its username, display name, avatar URL, language, time zone and free-form metadata.
type ProfileUpdate struct {
	Username, DisplayName, AvatarURL, Lang, TimeZone string
	Metadata                                         map[string]any
}

// ErrInvalidUsername reports a username that is not 3 to 20 lowercase letters, digits, underscores or hyphens after normalization.
var ErrInvalidUsername = errors.New("accounts: invalid username")

// ErrUsernameCooldown reports a username change sooner than PublicDirectory.UsernameCooldown after the last one.
var ErrUsernameCooldown = errors.New("accounts: username change cooldown")

// PublicProfileStore persists public profiles and enforces username uniqueness and rename cooldowns atomically.
// Implementations must be safe for concurrent use. MemoryStore and sqlstore.Store (used by sqlitestore and pgstore) implement it, and their DeleteAccount removes the account's public profile and frees its username in the same step.
type PublicProfileStore interface {
	// SetPublicProfile stores or replaces p (whose AccountID, Username and Updated are validated and normalized).
	// It returns ErrNotFound for an empty AccountID and ErrInvalidUsername for an empty Username.
	// When the account already has a profile with a different username (case-insensitively) and cooldown > 0, it returns ErrUsernameCooldown if p.Updated is sooner than cooldown after the account's previous username change.
	// It returns ErrTaken when another account holds p.Username (case-insensitively).
	// Claiming the new username and releasing the account's previous username happen atomically.
	SetPublicProfile(ctx context.Context, p PublicProfile, cooldown time.Duration) (PublicProfile, error)
	// PublicProfiles returns the public profiles of the accounts matching any ID in ids or any normalized username in usernames, each at most once and sorted by AccountID.
	PublicProfiles(ctx context.Context, ids []string, usernames []string) ([]PublicProfile, error)
	// DeletePublicProfile removes the public profile of accountID and frees its username. Removing a profile that does not exist is not an error.
	DeletePublicProfile(ctx context.Context, accountID string) error
}

// PublicDirectory stores public profiles and supports atomic username claims.
// By default it keeps profiles in memory; pass a PublicProfileStore (such as *MemoryStore or a *sqlstore.Store from sqlitestore or pgstore) to NewPublicDirectoryWithStore to persist them across restarts.
type PublicDirectory struct {
	mu               sync.Mutex
	store            PublicProfileStore
	Now              func() time.Time
	UsernameCooldown time.Duration
	NameFilter       func(string) error
}

// NewPublicDirectory returns an empty in-memory directory with no username cooldown or name filter.
func NewPublicDirectory() *PublicDirectory {
	return &PublicDirectory{store: NewMemoryStore()}
}

// NewPublicDirectoryWithStore returns a directory backed by store. When store is nil, it uses a private in-memory store.
func NewPublicDirectoryWithStore(store PublicProfileStore) *PublicDirectory {
	if store == nil {
		store = NewMemoryStore()
	}
	return &PublicDirectory{store: store}
}

func (d *PublicDirectory) backend() PublicProfileStore {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.store == nil {
		d.store = NewMemoryStore()
	}
	return d.store
}

func normalizeUsername(v string) string {
	return strings.ToLower(norm.NFKC.String(strings.TrimSpace(v)))
}
func validUsername(v string) bool {
	n := []rune(v)
	if len(n) < 3 || len(n) > 20 {
		return false
	}
	for _, r := range n {
		if !(r == '_' || r == '-' || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
			return false
		}
	}
	return true
}
func (d *PublicDirectory) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// Set replaces the public profile of account id with u and returns it. The username is normalized (NFKC, case folded) and must be 3 to 20 lowercase letters, digits, underscores or hyphens, else ErrInvalidUsername; NameFilter may refuse it; a username another account holds is ErrTaken; and a change of username within UsernameCooldown of the last one is ErrUsernameCooldown. Claiming a name and releasing the old one is atomic.
func (d *PublicDirectory) Set(ctx context.Context, id string, u ProfileUpdate) (PublicProfile, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return PublicProfile{}, err
	}
	if d == nil || id == "" {
		return PublicProfile{}, ErrNotFound
	}
	name := normalizeUsername(u.Username)
	if !validUsername(name) {
		return PublicProfile{}, ErrInvalidUsername
	}
	if d.NameFilter != nil {
		if err := d.NameFilter(name); err != nil {
			return PublicProfile{}, err
		}
	}
	now := d.now().UTC().Truncate(time.Millisecond)
	cp := PublicProfile{
		AccountID:   id,
		Username:    name,
		DisplayName: u.DisplayName,
		AvatarURL:   u.AvatarURL,
		Lang:        u.Lang,
		TimeZone:    u.TimeZone,
		Metadata:    cloneMetadata(u.Metadata),
		Updated:     now,
	}
	return d.backend().SetPublicProfile(ctx, cp, d.UsernameCooldown)
}

// Users returns the public profiles of the accounts with the given IDs and usernames, each once and sorted by account ID. It never returns an email address or a linked identity.
func (d *PublicDirectory) Users(ctx context.Context, ids []string, usernames []string) ([]PublicProfile, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if d == nil {
		return nil, nil
	}
	var normNames []string
	if len(usernames) > 0 {
		normNames = make([]string, 0, len(usernames))
		for _, n := range usernames {
			if norm := normalizeUsername(n); norm != "" {
				normNames = append(normNames, norm)
			}
		}
	}
	return d.backend().PublicProfiles(ctx, ids, normNames)
}

// Delete removes the public profile of account id and frees its username. Removing a profile that does not exist is not an error; an empty id or nil directory returns ErrNotFound.
func (d *PublicDirectory) Delete(ctx context.Context, id string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if d == nil || id == "" {
		return ErrNotFound
	}
	return d.backend().DeletePublicProfile(ctx, id)
}

func cloneMetadata(m map[string]any) map[string]any {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = cloneMetadataValue(v)
	}
	return out
}

func cloneMetadataValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		if x == nil {
			return map[string]any(nil)
		}
		out := make(map[string]any, len(x))
		for k, item := range x {
			out[k] = cloneMetadataValue(item)
		}
		return out
	case map[string]string:
		return maps.Clone(x)
	case []any:
		if x == nil {
			return []any(nil)
		}
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = cloneMetadataValue(item)
		}
		return out
	case []string:
		return slices.Clone(x)
	case []byte:
		return slices.Clone(x)
	default:
		return v
	}
}

func copyPublic(p PublicProfile) PublicProfile { p.Metadata = cloneMetadata(p.Metadata); return p }
