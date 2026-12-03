package liveops

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"time"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"go.yaml.in/yaml/v3"
)

// AdsVersion is the schema version of an ads.yaml file.
const AdsVersion = 1

// AdsSchemaURL is the JSON Schema URL emitted by EncodeAds.
const AdsSchemaURL = "https://nsgo.games/schemas/ads.v1.json"

const adsSchemaComment = "# yaml-language-server: $schema=" + AdsSchemaURL

const (
	fixAds          = "write ads.yaml as version: 1 with an optional interstitialInterval and interstitialCap and a list of placements"
	fixAdsVersion   = "set version: 1"
	fixAdsPlacement = "give each placement a unique name, a kind of rewarded, interstitial or banner, and its unitId"
)

// AdPlacement declares a host placement and its platform unit ID.
type AdPlacement struct {
	// Name is the placement name the game passes to ShowRewarded, ShowInterstitial or ShowBanner; each name appears once in a file.
	Name string `yaml:"name" schema:"required,minLength=1"`
	// Kind is the ad kind the placement shows: rewarded, interstitial or banner.
	Kind AdKind `yaml:"kind" schema:"required,enum=rewarded|interstitial|banner"`
	// UnitID is the platform's ad unit ID, which Ads passes to AdHost.Show in place of Name.
	UnitID string `yaml:"unitId" schema:"required,minLength=1"`
}

// AdsConfig is the root of a versioned, platform-neutral ads.yaml file.
type AdsConfig struct {
	// Version is the schema version; it must equal AdsVersion (1).
	Version int `yaml:"version" schema:"required"`
	// InterstitialInterval is the minimum time between two interstitials, written as a Go duration such as "30s" or "2m0s"; 0 or omitted means no interval.
	InterstitialInterval time.Duration `yaml:"interstitialInterval,omitempty"`
	// InterstitialCap is the most interstitials shown in one session; 0 or omitted means no cap.
	InterstitialCap int `yaml:"interstitialCap,omitempty" schema:"minimum=0"`
	// Placements lists the game's ad placements in declaration order.
	Placements []AdPlacement `yaml:"placements,omitempty"`
}

// adsConfigWire is AdsConfig as ParseAds decodes it, with the interval kept as text so an invalid duration is reported against its field.
type adsConfigWire struct {
	Version              int           `yaml:"version"`
	InterstitialInterval string        `yaml:"interstitialInterval,omitempty"`
	InterstitialCap      int           `yaml:"interstitialCap,omitempty"`
	Placements           []AdPlacement `yaml:"placements,omitempty"`
}

// ParseAds parses a strict versioned ads.yaml document. Unknown fields, trailing YAML documents, a missing or unsupported version, an invalid interval and invalid placements are refused with a *loaderr.Error that names the line and a fix.
func ParseAds(data []byte) (*AdsConfig, error) {
	cfg, err := parseAds(data)
	if err != nil {
		return nil, loaderr.Locate(err, "", data, fixAds)
	}
	return cfg, nil
}

// LoadAdsConfigFS reads name from fsys and parses it as a versioned ads.yaml file, attaching name to parse and validation errors.
func LoadAdsConfigFS(fsys fs.FS, name string) (*AdsConfig, error) {
	if fsys == nil {
		return nil, loaderr.Locate(errors.New("liveops: nil ads config filesystem"), name, nil, "pass a non-nil fs.FS containing ads.yaml")
	}
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("liveops: read ads config %s: %w", name, err)
	}
	cfg, err := parseAds(data)
	if err != nil {
		return nil, loaderr.Locate(err, name, data, fixAds)
	}
	return cfg, nil
}

func parseAds(data []byte) (*AdsConfig, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, loaderr.Errorf("", fixAds, "liveops: empty ads.yaml")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var wire adsConfigWire
	if err := dec.Decode(&wire); err != nil {
		return nil, fmt.Errorf("liveops: parse ads.yaml: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, loaderr.Errorf("", "keep one YAML document in ads.yaml; remove the trailing --- document", "liveops: ads.yaml has trailing YAML documents")
		}
		return nil, fmt.Errorf("liveops: parse ads.yaml: %w", err)
	}
	interval := time.Duration(0)
	if wire.InterstitialInterval != "" {
		var err error
		interval, err = time.ParseDuration(wire.InterstitialInterval)
		if err != nil || interval < 0 {
			return nil, loaderr.Errorf("interstitialInterval", `write a non-negative Go duration such as "30s" or "2m0s"`, "liveops: invalid interstitialInterval %q", wire.InterstitialInterval)
		}
	}
	cfg := &AdsConfig{Version: wire.Version, InterstitialInterval: interval, InterstitialCap: wire.InterstitialCap, Placements: wire.Placements}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// EncodeAds writes canonical YAML with a stable field and placement order.
func EncodeAds(cfg *AdsConfig) ([]byte, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	wire := adsConfigWire{Version: cfg.Version, InterstitialCap: cfg.InterstitialCap, Placements: cfg.Placements}
	if cfg.InterstitialInterval > 0 {
		wire.InterstitialInterval = cfg.InterstitialInterval.String()
	}
	b, err := yaml.Marshal(wire)
	if err != nil {
		return nil, err
	}
	return append([]byte(adsSchemaComment+"\n"), b...), nil
}

// Validate checks the ads file's version, caps, durations and placement vocabulary.
func (c *AdsConfig) Validate() error {
	if c == nil {
		return loaderr.Errorf("", fixAds, "liveops: nil ads config")
	}
	if c.Version != AdsVersion {
		return loaderr.Errorf("version", fixAdsVersion, "liveops: ads version must be %d", AdsVersion)
	}
	if c.InterstitialInterval < 0 {
		return loaderr.Errorf("interstitialInterval", "write a non-negative interval", "liveops: ad interval cannot be negative")
	}
	if c.InterstitialCap < 0 {
		return loaderr.Errorf("interstitialCap", "write a cap of 0 or more", "liveops: ad cap cannot be negative")
	}
	seen := make(map[string]struct{}, len(c.Placements))
	for i, p := range c.Placements {
		if p.Name == "" {
			return loaderr.Errorf(loaderr.Path("placements", i, "name"), fixAdsPlacement, "liveops: ad placement needs a name and unitId")
		}
		if p.UnitID == "" {
			return loaderr.Errorf(loaderr.Path("placements", i, "unitId"), fixAdsPlacement, "liveops: ad placement needs a name and unitId")
		}
		if p.Kind != Rewarded && p.Kind != Interstitial && p.Kind != Banner {
			return loaderr.Errorf(loaderr.Path("placements", i, "kind"), fixAdsPlacement, "liveops: unknown ad kind %q", p.Kind)
		}
		if _, ok := seen[p.Name]; ok {
			return loaderr.Errorf(loaderr.Path("placements", i, "name"), fixAdsPlacement, "liveops: duplicate ad placement %q", p.Name)
		}
		seen[p.Name] = struct{}{}
	}
	return nil
}
