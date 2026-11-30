package editor

import (
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/internal/releaseplan"
	"github.com/nsgo-dev/game/pkg/project"
)

// MiniProgramPreflight contains the non-secret inputs checked before a
// developer-tool upload starts. The upload key itself is never returned in a
// readiness item or error.
type MiniProgramPreflight struct {
	Provider    string
	AppID       string
	Version     string
	UploadKey   string
	RemoteIP    string
	IPAllowlist []string
}

// maxMiniProgramAppIDLen bounds an AppID; WeChat's (wx…) and Douyin's (tt…) are 18 characters.
const maxMiniProgramAppIDLen = 32

// miniProgramProvider returns the mini program platform name dest publishes to (the name after miniprogram_ in its NSGo target and its key under nsgo.yaml's miniprogram.appid), or false when dest is not a mini program destination.
func miniProgramProvider(dest PublishDestination) (string, bool) {
	switch dest {
	case PublishDestWeChat:
		return "wechat", true
	case PublishDestDouyin:
		return "douyin", true
	default:
		return "", false
	}
}

// ValidateMiniProgramAppID checks that appID looks like an AppID the provider ("wechat" or "douyin") issues: its prefix (wx or tt) followed by ASCII letters and digits only. The error names nsgo.yaml's miniprogram.appid key, where the AppID is kept.
func ValidateMiniProgramAppID(provider, appID string) error {
	var prefix string
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "wechat":
		provider, prefix = "wechat", "wx"
	case "douyin":
		provider, prefix = "douyin", "tt"
	default:
		return fmt.Errorf("editor: unsupported mini-program provider %q", provider)
	}
	if appID == "" {
		return fmt.Errorf("editor: mini-program app id is required: set miniprogram.appid.%s in nsgo.yaml", provider)
	}
	ok := strings.HasPrefix(appID, prefix) && len(appID) > len(prefix) && len(appID) <= maxMiniProgramAppIDLen
	for i := 0; ok && i < len(appID); i++ {
		c := appID[i]
		ok = c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	if !ok {
		return fmt.Errorf("editor: %q is not a %s mini-program app id (%s followed by letters and digits)", appID, provider, prefix)
	}
	return nil
}

// ValidateMiniProgramPreflight validates app identity, a major.minor.patch version, upload key, and optional source-IP restrictions before an upload reaches a provider.
func ValidateMiniProgramPreflight(p MiniProgramPreflight) error {
	provider := strings.ToLower(strings.TrimSpace(p.Provider))
	if provider != "wechat" && provider != "douyin" {
		return fmt.Errorf("editor: unsupported mini-program provider %q", p.Provider)
	}
	if err := ValidateMiniProgramAppID(provider, p.AppID); err != nil {
		return err
	}
	version := strings.TrimSpace(p.Version)
	if version == "" {
		return errors.New("editor: mini-program version is required")
	}
	if !isMajorMinorPatch(version) {
		return fmt.Errorf("editor: mini-program version %q is not major.minor.patch (such as 1.2.3)", version)
	}
	if len([]byte(p.UploadKey)) < 16 {
		return errors.New("editor: mini-program upload key is too short")
	}
	if strings.TrimSpace(p.RemoteIP) == "" || len(p.IPAllowlist) == 0 {
		return nil
	}
	remote, err := netip.ParseAddr(strings.TrimSpace(p.RemoteIP))
	if err != nil {
		return fmt.Errorf("editor: invalid mini-program source IP: %w", err)
	}
	for _, raw := range p.IPAllowlist {
		prefix, parseErr := netip.ParsePrefix(strings.TrimSpace(raw))
		if parseErr == nil && prefix.Contains(remote) {
			return nil
		}
	}
	return errors.New("editor: mini-program source IP is outside the configured allowlist")
}

// isMajorMinorPatch reports whether version is three dot-separated runs of ASCII digits, such as 1.2.3, the form WeChat and Douyin accept for an uploaded version.
func isMajorMinorPatch(version string) bool {
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return false
	}
	for _, part := range parts {
		if part == "" {
			return false
		}
		for i := 0; i < len(part); i++ {
			if part[i] < '0' || part[i] > '9' {
				return false
			}
		}
	}
	return true
}

// miniProgramAppID returns the AppID nsgo.yaml beside the open project sets for dest under miniprogram.appid, or "" when dest is not a mini program destination or none is set.
func (e *Editor) miniProgramAppID(dest PublishDestination) string {
	provider, ok := miniProgramProvider(dest)
	if !ok || e == nil || e.ProjectPath == "" {
		return ""
	}
	cfg, err := releaseplan.ReadNSGoSettings(filepath.Dir(e.ProjectPath))
	if err != nil {
		return ""
	}
	return cfg.MiniProgramAppID[provider]
}

// SetMiniProgramAppID validates appID and saves it as the AppID of dest (PublishDestWeChat or PublishDestDouyin) in nsgo.yaml's miniprogram.appid beside the open project, the AppID NSGo builds the mini program with, keeping every other key and comment. The AppID is not a secret, so it lives in the project; the upload key stays in the system keychain.
func (e *Editor) SetMiniProgramAppID(dest PublishDestination, appID string) error {
	if e == nil || e.ProjectPath == "" {
		return ErrNoProject
	}
	provider, ok := miniProgramProvider(dest)
	if !ok {
		return fmt.Errorf("editor: %s is not a mini-program destination", dest.DisplayName())
	}
	appID = strings.TrimSpace(appID)
	if err := ValidateMiniProgramAppID(provider, appID); err != nil {
		return err
	}
	target, err := resolveBuildReleasePath(filepath.Dir(e.ProjectPath), project.NSGoFileName, true)
	if err != nil {
		return err
	}
	existing, err := os.ReadFile(target)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	updated, err := project.SetNSGoMiniProgramAppID(existing, provider, appID)
	if err != nil {
		return err
	}
	if err := writeFileAtomic(target, updated); err != nil {
		return err
	}
	e.filesRev++
	e.buildRelease.mu.Lock()
	for i := range e.buildRelease.uploadReview.items {
		if e.buildRelease.uploadReview.items[i].Destination == dest {
			e.buildRelease.uploadReview.items[i].AppID = appID
		}
	}
	e.buildRelease.rev++
	e.buildRelease.mu.Unlock()
	return nil
}
