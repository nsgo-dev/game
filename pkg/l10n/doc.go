// Package l10n is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package l10n provides localization for NSGo games: versioned YAML and JSON string tables with BCP-47 locale fallback, plain and locale-aware styled interpolation, and CLDR pluralization; locale-aware number, integer, percent, compact, list, and duration formatting and BCP-47 language display names; per-language asset resolution, fs.FS discovery, versioned YAML asset manifests, runtime locale switching, and missing-variant auditing; Unicode script detection and per-script/per-locale font selection; and right-to-left text reordering and HUD layout mirroring.
//
// It builds on NSGo's public core package, the Go standard library, golang.org/x/text for CLDR number formatting and language display names, and go.yaml.in/yaml/v3 for YAML string tables and asset manifests.
package l10n
