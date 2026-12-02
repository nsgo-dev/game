package accounts

import (
	"cmp"
	"context"
	"crypto/subtle"
	"math"
	"slices"
	"strings"
	"sync"
	"time"
)

// MemoryStore is a Store and PublicProfileStore held in memory, for tests and single-process prototypes. Its records are lost when the process ends.
type MemoryStore struct {
	mu         sync.Mutex
	accounts   map[string]memoryAccount
	emails     map[string]string   // email -> account ID
	identities map[Identity]string // identity -> account ID
	sessions   map[string]Session
	codes      map[string]Code
	profiles   map[string]memoryPublicProfile // account ID -> profile and last username change
	usernames  map[string]string              // lowercased username -> account ID
	spend      map[string]map[string]int64    // account ID -> month -> total fen
}

var (
	_ Store              = (*MemoryStore)(nil)
	_ PublicProfileStore = (*MemoryStore)(nil)
	_ RealNameStore      = (*MemoryStore)(nil)
)

type memoryAccount struct {
	a            Account
	passwordHash string
}

type memoryPublicProfile struct {
	profile         PublicProfile
	usernameChanged time.Time
}

// account returns a copy of the account that shares nothing with the store.
func (r memoryAccount) account() Account {
	a := r.a
	a.Suspension = cloneSuspension(a.Suspension)
	a.RealName = cloneRealName(a.RealName)
	return a
}

func cloneSuspension(s *Suspension) *Suspension {
	if s == nil {
		return nil
	}
	c := *s
	return &c
}

// NewMemoryStore returns an empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		accounts:   map[string]memoryAccount{},
		emails:     map[string]string{},
		identities: map[Identity]string{},
		sessions:   map[string]Session{},
		codes:      map[string]Code{},
		profiles:   map[string]memoryPublicProfile{},
		usernames:  map[string]string{},
		spend:      map[string]map[string]int64{},
	}
}

// CreateAccount implements Store.
func (m *MemoryStore) CreateAccount(_ context.Context, a Account, passwordHash string, identities ...Identity) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.accounts[a.ID]; ok {
		return ErrTaken
	}
	if a.Email != "" {
		if _, ok := m.emails[a.Email]; ok {
			return ErrTaken
		}
	}
	providers := map[string]bool{}
	for _, id := range identities {
		if _, ok := m.identities[id]; ok {
			return ErrTaken
		}
		if providers[id.Provider] {
			return ErrTaken
		}
		providers[id.Provider] = true
	}
	a.Suspension = cloneSuspension(a.Suspension)
	a.RealName = cloneRealName(a.RealName)
	m.accounts[a.ID] = memoryAccount{a: a, passwordHash: passwordHash}
	if a.Email != "" {
		m.emails[a.Email] = a.ID
	}
	for _, id := range identities {
		m.identities[id] = a.ID
	}
	return nil
}

// Account implements Store.
func (m *MemoryStore) Account(_ context.Context, id string) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.accounts[id]
	if !ok {
		return Account{}, ErrNotFound
	}
	return rec.account(), nil
}

// AccountByEmail implements Store.
func (m *MemoryStore) AccountByEmail(_ context.Context, email string) (Account, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.emails[email]
	if !ok {
		return Account{}, "", ErrNotFound
	}
	rec := m.accounts[id]
	return rec.account(), rec.passwordHash, nil
}

// SetEmail implements Store.
func (m *MemoryStore) SetEmail(_ context.Context, id, email, passwordHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.accounts[id]
	if !ok {
		return ErrNotFound
	}
	if email == "" {
		return ErrInvalidEmail
	}
	if rec.a.Email != "" {
		return ErrAlreadyLinked
	}
	if _, ok := m.emails[email]; ok {
		return ErrTaken
	}
	rec.a.Email = email
	rec.passwordHash = passwordHash
	m.accounts[id] = rec
	m.emails[email] = id
	return nil
}

// SetPasswordHash implements Store.
func (m *MemoryStore) SetPasswordHash(_ context.Context, id, oldHash, newHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.accounts[id]
	if !ok || rec.a.Email == "" || rec.passwordHash != oldHash {
		return ErrNotFound
	}
	rec.passwordHash = newHash
	m.accounts[id] = rec
	return nil
}

// ChangePasswordHash implements Store.
func (m *MemoryStore) ChangePasswordHash(_ context.Context, id, passwordHash, keepSession string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.accounts[id]
	if !ok || rec.a.Email == "" {
		return ErrNotFound
	}
	rec.passwordHash = passwordHash
	m.accounts[id] = rec
	for sid, sess := range m.sessions {
		if sess.AccountID == id && sid != keepSession {
			delete(m.sessions, sid)
		}
	}
	return nil
}

// LinkIdentity implements Store.
func (m *MemoryStore) LinkIdentity(_ context.Context, id string, identity Identity, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.accounts[id]; !ok {
		return ErrNotFound
	}
	if owner, ok := m.identities[identity]; ok {
		if owner == id {
			return nil
		}
		return ErrTaken
	}
	for other, owner := range m.identities {
		if owner == id && other.Provider == identity.Provider {
			return ErrAlreadyLinked
		}
	}
	m.identities[identity] = id
	return nil
}

// UnlinkIdentity implements Store.
func (m *MemoryStore) UnlinkIdentity(_ context.Context, id, provider string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.accounts[id]; !ok {
		return ErrNotFound
	}
	var target *Identity
	others := 0
	for identity, owner := range m.identities {
		if owner != id {
			continue
		}
		if identity.Provider == provider {
			target = &identity
		} else {
			others++
		}
	}
	if target == nil {
		return ErrNotFound
	}
	if m.accounts[id].a.Email == "" && others == 0 {
		return ErrLastCredential
	}
	delete(m.identities, *target)
	return nil
}

// AccountByIdentity implements Store.
func (m *MemoryStore) AccountByIdentity(_ context.Context, identity Identity) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.identities[identity]
	if !ok {
		return Account{}, ErrNotFound
	}
	return m.accounts[id].account(), nil
}

// Identities implements Store.
func (m *MemoryStore) Identities(_ context.Context, id string) ([]Identity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Identity
	for identity, owner := range m.identities {
		if owner == id {
			out = append(out, identity)
		}
	}
	slices.SortFunc(out, func(a, b Identity) int { return strings.Compare(a.Provider, b.Provider) })
	return out, nil
}

// CreateSession implements Store.
func (m *MemoryStore) CreateSession(_ context.Context, s Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.accounts[s.AccountID]
	if !ok {
		return ErrNotFound
	}
	if s.PasswordHash != "" && s.PasswordHash != rec.passwordHash {
		return ErrInvalidCredentials
	}
	if rec.a.Suspension.ActiveAt(s.Created) {
		return ErrSuspended
	}
	if _, ok := m.sessions[s.ID]; ok {
		return ErrTaken
	}
	s.PasswordHash = ""
	m.sessions[s.ID] = s
	return nil
}

// Session implements Store.
func (m *MemoryStore) Session(_ context.Context, id string) (Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return Session{}, ErrNotFound
	}
	return s, nil
}

// DeleteSession implements Store.
func (m *MemoryStore) DeleteSession(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sessions[id]; !ok {
		return ErrNotFound
	}
	delete(m.sessions, id)
	return nil
}

// DeleteAccount implements Store.
func (m *MemoryStore) DeleteAccount(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.accounts[id]
	if !ok {
		return ErrNotFound
	}
	delete(m.accounts, id)
	if rec.a.Email != "" {
		delete(m.emails, rec.a.Email)
	}
	for identity, owner := range m.identities {
		if owner == id {
			delete(m.identities, identity)
		}
	}
	for session, value := range m.sessions {
		if value.AccountID == id {
			delete(m.sessions, session)
		}
	}
	for cid, value := range m.codes {
		if value.AccountID == id {
			delete(m.codes, cid)
		}
	}
	if prof, ok := m.profiles[id]; ok {
		delete(m.usernames, strings.ToLower(prof.profile.Username))
		delete(m.profiles, id)
	}
	delete(m.spend, id)
	return nil
}

// SearchAccounts implements Store.
func (m *MemoryStore) SearchAccounts(_ context.Context, q AccountQuery, cursor string, limit int) (AccountPage, error) {
	if limit < 1 || limit > MaxSearchLimit {
		return AccountPage{}, ErrInvalidSearchLimit
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var owners map[string]bool
	if q.Provider != "" || q.Subject != "" {
		// One pass over the identities, so the search costs accounts plus identities rather than their product.
		owners = map[string]bool{}
		for identity, owner := range m.identities {
			if (q.Provider == "" || identity.Provider == q.Provider) && (q.Subject == "" || identity.Subject == q.Subject) {
				owners[owner] = true
			}
		}
	}
	var page AccountPage
	for _, rec := range m.accounts {
		a := rec.a
		if a.ID <= cursor || !matches(a, q, owners) {
			continue
		}
		page.Accounts = append(page.Accounts, rec.account())
	}
	slices.SortFunc(page.Accounts, func(a, b Account) int { return strings.Compare(a.ID, b.ID) })
	if len(page.Accounts) > limit {
		page.Accounts = page.Accounts[:limit]
		page.Next = page.Accounts[limit-1].ID
	}
	return page, nil
}

// matches reports whether a matches q; owners, nil when q names no provider or subject, holds the accounts with a matching identity.
func matches(a Account, q AccountQuery, owners map[string]bool) bool {
	if !strings.HasPrefix(a.ID, q.IDPrefix) || (q.EmailPrefix != "" && (a.Email == "" || !strings.HasPrefix(a.Email, q.EmailPrefix))) {
		return false
	}
	if (!q.CreatedFrom.IsZero() && a.Created.Before(q.CreatedFrom)) || (!q.CreatedBefore.IsZero() && !a.Created.Before(q.CreatedBefore)) {
		return false
	}
	return owners == nil || owners[a.ID]
}

// SetSuspension implements Store.
func (m *MemoryStore) SetSuspension(_ context.Context, id string, s *Suspension) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.accounts[id]
	if !ok {
		return ErrNotFound
	}
	rec.a.Suspension = cloneSuspension(s)
	m.accounts[id] = rec
	return nil
}

// RemoveIdentity implements Store.
func (m *MemoryStore) RemoveIdentity(_ context.Context, id, provider string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.accounts[id]; !ok {
		return ErrNotFound
	}
	for identity, owner := range m.identities {
		if owner == id && identity.Provider == provider {
			delete(m.identities, identity)
			return nil
		}
	}
	return ErrNotFound
}

// Sessions implements Store.
func (m *MemoryStore) Sessions(_ context.Context, id string) ([]Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Session
	for _, s := range m.sessions {
		if s.AccountID == id {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b Session) int {
		return cmp.Or(a.Created.Compare(b.Created), strings.Compare(a.ID, b.ID))
	})
	return out, nil
}

// DeleteSessions implements Store.
func (m *MemoryStore) DeleteSessions(_ context.Context, id string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.accounts[id]; !ok {
		return 0, ErrNotFound
	}
	n := 0
	for sid, s := range m.sessions {
		if s.AccountID == id {
			delete(m.sessions, sid)
			n++
		}
	}
	return n, nil
}

// CreateCode implements Store.
func (m *MemoryStore) CreateCode(_ context.Context, c Code) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.accounts[c.AccountID]
	if !ok || rec.a.Email == "" || rec.a.Email != c.Email {
		return ErrNotFound
	}
	if _, ok := m.codes[c.ID]; ok {
		return ErrTaken
	}
	for cid, existing := range m.codes {
		if existing.AccountID == c.AccountID && !c.Created.Before(existing.Expires) {
			delete(m.codes, cid)
		}
	}
	m.codes[c.ID] = c
	return nil
}

// Code implements Store.
func (m *MemoryStore) Code(_ context.Context, id string) (Code, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.codes[id]
	if !ok {
		return Code{}, ErrNotFound
	}
	return c, nil
}

// DeleteCode implements Store.
func (m *MemoryStore) DeleteCode(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.codes[id]; !ok {
		return ErrNotFound
	}
	delete(m.codes, id)
	return nil
}

// VerifyEmailCode implements Store.
func (m *MemoryStore) VerifyEmailCode(_ context.Context, id, secretHash string, at time.Time) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.codes[id]
	if !ok || c.Kind != CodeVerifyEmail {
		return "", ErrInvalidCode
	}
	if subtle.ConstantTimeCompare([]byte(secretHash), []byte(c.SecretHash)) != 1 {
		return "", ErrInvalidCode
	}
	if !at.Before(c.Expires) {
		return "", ErrInvalidCode
	}
	rec, ok := m.accounts[c.AccountID]
	if !ok || rec.a.Email == "" || rec.a.Email != c.Email {
		return "", ErrInvalidCode
	}
	if rec.a.Suspension.ActiveAt(at) {
		return rec.a.ID, ErrSuspended
	}
	rec.a.EmailVerified = true
	m.accounts[rec.a.ID] = rec
	for cid, existing := range m.codes {
		if existing.AccountID == rec.a.ID && existing.Kind == CodeVerifyEmail {
			delete(m.codes, cid)
		}
	}
	return rec.a.ID, nil
}

// ResetPasswordCode implements Store.
func (m *MemoryStore) ResetPasswordCode(_ context.Context, id, secretHash, passwordHash string, at time.Time) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.codes[id]
	if !ok || c.Kind != CodePasswordReset {
		return "", ErrInvalidCode
	}
	if subtle.ConstantTimeCompare([]byte(secretHash), []byte(c.SecretHash)) != 1 {
		return "", ErrInvalidCode
	}
	if !at.Before(c.Expires) {
		return "", ErrInvalidCode
	}
	rec, ok := m.accounts[c.AccountID]
	if !ok || rec.a.Email == "" || rec.a.Email != c.Email {
		return "", ErrInvalidCode
	}
	if rec.a.Suspension.ActiveAt(at) {
		return rec.a.ID, ErrSuspended
	}
	rec.passwordHash = passwordHash
	m.accounts[rec.a.ID] = rec
	for sid, sess := range m.sessions {
		if sess.AccountID == rec.a.ID {
			delete(m.sessions, sid)
		}
	}
	for cid, existing := range m.codes {
		if existing.AccountID == rec.a.ID && existing.Kind == CodePasswordReset {
			delete(m.codes, cid)
		}
	}
	return rec.a.ID, nil
}

// SetPublicProfile implements PublicProfileStore.
func (m *MemoryStore) SetPublicProfile(ctx context.Context, p PublicProfile, cooldown time.Duration) (PublicProfile, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return PublicProfile{}, err
		}
	}
	if p.AccountID == "" {
		return PublicProfile{}, ErrNotFound
	}
	if strings.TrimSpace(p.Username) == "" {
		return PublicProfile{}, ErrInvalidUsername
	}
	updated := p.Updated.UTC().Truncate(time.Millisecond)
	nameKey := strings.ToLower(p.Username)

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.profiles == nil {
		m.profiles = map[string]memoryPublicProfile{}
	}
	if m.usernames == nil {
		m.usernames = map[string]string{}
	}
	old, existed := m.profiles[p.AccountID]
	oldKey := strings.ToLower(old.profile.Username)
	if existed && oldKey != nameKey && cooldown > 0 && updated.Sub(old.usernameChanged) < cooldown {
		return PublicProfile{}, ErrUsernameCooldown
	}
	if owner := m.usernames[nameKey]; owner != "" && owner != p.AccountID {
		return PublicProfile{}, ErrTaken
	}
	if existed && oldKey != nameKey {
		delete(m.usernames, oldKey)
	}
	m.usernames[nameKey] = p.AccountID
	changedAt := updated
	if existed && oldKey == nameKey {
		changedAt = old.usernameChanged
	}
	cp := copyPublic(p)
	cp.Updated = updated
	m.profiles[p.AccountID] = memoryPublicProfile{profile: cp, usernameChanged: changedAt}
	return copyPublic(cp), nil
}

// PublicProfiles implements PublicProfileStore.
func (m *MemoryStore) PublicProfiles(ctx context.Context, ids []string, usernames []string) ([]PublicProfile, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	want := map[string]bool{}
	for _, id := range ids {
		if id != "" {
			want[id] = true
		}
	}
	for _, name := range usernames {
		if name == "" {
			continue
		}
		if id := m.usernames[strings.ToLower(name)]; id != "" {
			want[id] = true
		}
	}
	out := make([]PublicProfile, 0, len(want))
	for id := range want {
		if rec, ok := m.profiles[id]; ok {
			out = append(out, copyPublic(rec.profile))
		}
	}
	slices.SortFunc(out, func(a, b PublicProfile) int { return strings.Compare(a.AccountID, b.AccountID) })
	return out, nil
}

// DeletePublicProfile implements PublicProfileStore.
func (m *MemoryStore) DeletePublicProfile(ctx context.Context, accountID string) error {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if accountID == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if rec, ok := m.profiles[accountID]; ok {
		delete(m.usernames, strings.ToLower(rec.profile.Username))
		delete(m.profiles, accountID)
	}
	return nil
}

// SetRealName implements RealNameStore.
func (m *MemoryStore) SetRealName(_ context.Context, id string, rn *RealName) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.accounts[id]
	if !ok {
		return ErrNotFound
	}
	rec.a.RealName = cloneRealName(rn)
	m.accounts[id] = rec
	return nil
}

// CheckAndRecordSpend implements RealNameStore.
func (m *MemoryStore) CheckAndRecordSpend(_ context.Context, id, month string, amountFen, perPaymentCapFen, perMonthCapFen int64) (int64, error) {
	if amountFen <= 0 {
		return 0, ErrInvalidSpendAmount
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.accounts[id]; !ok {
		return 0, ErrNotFound
	}
	var current int64
	if byMonth := m.spend[id]; byMonth != nil {
		current = byMonth[month]
	}
	if perPaymentCapFen > 0 && amountFen > perPaymentCapFen {
		return current, ErrSpendCapExceeded
	}
	if perMonthCapFen > 0 && current > perMonthCapFen-amountFen {
		return current, ErrSpendCapExceeded
	}
	if amountFen > math.MaxInt64-current {
		return current, ErrSpendCapExceeded
	}
	byMonth := m.spend[id]
	if byMonth == nil {
		byMonth = make(map[string]int64)
		m.spend[id] = byMonth
	}
	next := current + amountFen
	byMonth[month] = next
	return next, nil
}

// MonthlySpend implements RealNameStore.
func (m *MemoryStore) MonthlySpend(_ context.Context, id, month string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.accounts[id]; !ok {
		return 0, ErrNotFound
	}
	if byMonth := m.spend[id]; byMonth != nil {
		return byMonth[month], nil
	}
	return 0, nil
}
