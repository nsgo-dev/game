package liveops

import (
	"encoding/json"
	"errors"
	"time"
)

// Purpose is what a player's data is collected for, each consented to separately.
type Purpose string

const (
	AnalyticsPurpose       Purpose = "analytics"
	CrashPurpose           Purpose = "crash"
	PersonalizationPurpose Purpose = "personalization"
	MarketingPurpose       Purpose = "marketing"
)

// Regime is the default a Consent applies before the player chooses: OptIn allows nothing until the player grants it, OptOut allows everything until the player denies it.
type Regime int

const (
	OptIn Regime = iota
	OptOut
)

// ConsentChoice is a player's answer for one purpose.
type ConsentChoice int

const (
	UnknownChoice ConsentChoice = iota
	GrantedChoice
	DeniedChoice
)

// ConsentRecord is one stored answer: the choice, when it was made, the version of the privacy policy it was made under and where it was made, such as the settings screen.
type ConsentRecord struct {
	Choice ConsentChoice `json:"choice"`
	At     time.Time     `json:"at"`
	Policy string        `json:"policy"`
	Source string        `json:"source"`
}

// ConsentStorage is the key-value storage a Consent keeps its records in, such as core.Storage.
type ConsentStorage interface {
	Get(string) (string, bool)
	Set(string, string) error
}

// Consent keeps a player's consent per purpose under one privacy-policy version, in a versioned JSON record in its storage. An answer given under another policy version counts as no answer, so a policy change asks again.
type Consent struct {
	store   ConsentStorage
	key     string
	regime  Regime
	policy  string
	records map[Purpose]ConsentRecord
}

// NewConsent returns the consent stored in store under key ("liveops.consent" when empty) for the privacy policy version policy, defaulting to regime where the player has not answered.
func NewConsent(store ConsentStorage, key, policy string, regime Regime) *Consent {
	if key == "" {
		key = "liveops.consent"
	}
	c := &Consent{store: store, key: key, policy: policy, regime: regime, records: map[Purpose]ConsentRecord{}}
	c.load()
	return c
}
func (c *Consent) load() {
	if c.store == nil {
		return
	}
	raw, ok := c.store.Get(c.key)
	if !ok {
		return
	}
	var v struct {
		Version int                       `json:"version"`
		Records map[Purpose]ConsentRecord `json:"records"`
	}
	if json.Unmarshal([]byte(raw), &v) != nil || v.Version != 1 {
		return
	}
	for p, r := range v.Records {
		if validPurpose(p) && validChoice(r.Choice) {
			c.records[p] = r
		}
	}
}
func validPurpose(p Purpose) bool {
	switch p {
	case AnalyticsPurpose, CrashPurpose, PersonalizationPurpose, MarketingPurpose:
		return true
	}
	return false
}
func validChoice(v ConsentChoice) bool { return v >= UnknownChoice && v <= DeniedChoice }

// Allowed reports whether data may be collected for p: the player's answer under the current policy, or the regime's default without one.
func (c *Consent) Allowed(p Purpose) bool {
	r, ok := c.records[p]
	if !ok || r.Policy != c.policy || r.Choice == UnknownChoice {
		return c.regime == OptOut
	}
	return r.Choice == GrantedChoice
}

// RequiresPrompt reports whether the player must be asked about p: there is no answer, or only one under another policy version.
func (c *Consent) RequiresPrompt(p Purpose) bool {
	r, ok := c.records[p]
	return !ok || r.Policy != c.policy || r.Choice == UnknownChoice
}

// Set records choice v for p under the current policy, made at source, and saves it. An unknown purpose or choice or an empty source is refused.
func (c *Consent) Set(p Purpose, v ConsentChoice, source string) error {
	if !validPurpose(p) || !validChoice(v) || source == "" {
		return errors.New("liveops: invalid consent record")
	}
	c.records[p] = ConsentRecord{Choice: v, At: time.Now().UTC(), Policy: c.policy, Source: source}
	return c.save()
}
func (c *Consent) save() error {
	if c.store == nil {
		return nil
	}
	raw, e := json.Marshal(struct {
		Version int                       `json:"version"`
		Records map[Purpose]ConsentRecord `json:"records"`
	}{1, c.records})
	if e != nil {
		return e
	}
	return c.store.Set(c.key, string(raw))
}
