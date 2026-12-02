package assets

import (
	"io/fs"
	"strings"

	"github.com/nsgo-dev/nsgo/audio"
	"github.com/nsgo-dev/nsgo/core"
)

// LocaleCatalog resolves logical asset names to concrete paths for the active
// locale and notifies listeners when a locale switch affects one or more asset
// groups. *l10n.AssetCatalog implements LocaleCatalog directly.
type LocaleCatalog interface {
	ResolvePath(name string) (string, bool)
	OnReload(fn func(groups []string, locale string)) (stop func())
}

// WithLocaleCatalog connects Manager to a localized asset catalog (such as
// *l10n.AssetCatalog). Every group or one-off load resolves logical asset names
// through catalog.ResolvePath for the active locale (preserving an "asset:"
// prefix when the logical URI carries one), and whenever catalog notifies
// OnReload for a locale switch, Manager reloads ONLY the affected groups that
// are currently loaded or loading. The subscription is removed automatically
// when the manager's scope is disposed.
func WithLocaleCatalog(catalog LocaleCatalog) Option {
	return func(m *Manager) {
		if catalog == nil {
			m.localeCatalog = nil
			m.localeResolve = nil
			return
		}
		m.localeCatalog = catalog
		m.localeResolve = catalog.ResolvePath
	}
}

// WithLocaleResolver configures Manager to resolve logical asset names through
// fn before loading. Unlike WithLocaleCatalog, it does not subscribe to
// automatic group reloads on locale changes.
func WithLocaleResolver(fn func(name string) (string, bool)) Option {
	return func(m *Manager) {
		m.localeCatalog = nil
		m.localeResolve = fn
	}
}

func (m *Manager) resolveURI(uri string) string {
	if m == nil || m.localeResolve == nil || uri == "" {
		return uri
	}
	rel, hasAsset := strings.CutPrefix(uri, "asset:")
	if resolved, ok := m.localeResolve(uri); ok && resolved != "" {
		if safe, ok := sanitizeResolvedURI(resolved, hasAsset); ok {
			return safe
		}
		return uri
	}
	if hasAsset {
		cleanRel := strings.TrimPrefix(rel, "/")
		if resolved, ok := m.localeResolve(cleanRel); ok && resolved != "" {
			if safe, ok := sanitizeResolvedURI(resolved, true); ok {
				return safe
			}
			return uri
		}
	}
	return uri
}

func sanitizeResolvedURI(resolved string, wantAssetPrefix bool) (string, bool) {
	if resolved == "" || strings.ContainsRune(resolved, '\\') || strings.ContainsRune(resolved, '\x00') {
		return "", false
	}
	if inner, hasAsset := strings.CutPrefix(resolved, "asset:"); hasAsset {
		if strings.HasPrefix(inner, "//") {
			return "", false
		}
		cleanInner := strings.TrimPrefix(inner, "/")
		if !isConfinedRelPath(cleanInner) {
			return "", false
		}
		return "asset:" + cleanInner, true
	}
	if !isConfinedRelPath(resolved) {
		return "", false
	}
	if wantAssetPrefix {
		return "asset:" + resolved, true
	}
	return resolved, true
}

func isConfinedRelPath(p string) bool {
	if p == "" || p == "." || strings.HasPrefix(p, "/") || strings.ContainsRune(p, '\\') || strings.ContainsRune(p, '\x00') {
		return false
	}
	if len(p) >= 2 && p[1] == ':' {
		return false
	}
	if hasURIScheme(p) {
		return false
	}
	return fs.ValidPath(p)
}

func (m *Manager) resolveImageSource(src core.ImageSource) core.ImageSource {
	if m == nil || m.localeResolve == nil || src.URI == "" {
		return src
	}
	src.URI = m.resolveURI(src.URI)
	return src
}

func (m *Manager) resolveSoundSource(src audio.Source) audio.Source {
	if m == nil || m.localeResolve == nil || src.URI == "" {
		return src
	}
	src.URI = m.resolveURI(src.URI)
	return src
}

func (m *Manager) resolveSpec(spec assetSpec) assetSpec {
	if m == nil || m.localeResolve == nil {
		return spec
	}
	if spec.uri != "" {
		spec.uri = m.resolveURI(spec.uri)
	}
	if spec.img.URI != "" {
		spec.img = m.resolveImageSource(spec.img)
	}
	if spec.sound.URI != "" {
		spec.sound = m.resolveSoundSource(spec.sound)
	}
	return spec
}

func (m *Manager) reloadLocaleGroups(groups []string) {
	if m == nil || m.isDisposed() || len(groups) == 0 {
		return
	}
	var seen map[string]struct{}
	if len(groups) > 1 {
		seen = make(map[string]struct{}, len(groups))
	}
	for _, name := range groups {
		if seen != nil {
			if _, dup := seen[name]; dup {
				continue
			}
			seen[name] = struct{}{}
		}
		g, ok := m.groups[name]
		if !ok || g == nil || g.state == stateIdle {
			continue
		}
		waiters := g.waiters
		g.waiters = nil
		g.Release()
		g.localeReloadPending = true
		var onDone func(error)
		switch len(waiters) {
		case 1:
			onDone = waiters[0]
		default:
			if len(waiters) > 1 {
				onDone = func(err error) {
					for _, fn := range waiters {
						if m.isDisposed() {
							break
						}
						fn(err)
					}
				}
			}
		}
		g.Load(onDone)
	}
}

func hasURIScheme(ref string) bool {
	i := strings.IndexByte(ref, ':')
	if i < 2 {
		return false
	}
	for j := range i {
		b := ref[j]
		letter := 'a' <= b|0x20 && b|0x20 <= 'z'
		if !letter && (j == 0 || !('0' <= b && b <= '9' || b == '+' || b == '-' || b == '.')) {
			return false
		}
	}
	return true
}
