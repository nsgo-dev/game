package main

import (
	_ "embed"
	"fmt"

	"github.com/nsgo-dev/game/pkg/l10n"
)

// The idle template starts with English and Simplified Chinese so a copied
// project has a complete example of device-locale selection and string-table
// interpolation.
var (
	//go:embed strings/en.yaml
	enStrings []byte
	//go:embed strings/zh-Hans.yaml
	zhStrings []byte
)

var idleCatalog = func() *l10n.Catalog {
	c := l10n.NewCatalog("en")
	if err := c.LoadYAML(enStrings); err != nil {
		panic(fmt.Sprintf("idle: English strings: %v", err))
	}
	if err := c.LoadYAML(zhStrings); err != nil {
		panic(fmt.Sprintf("idle: Chinese strings: %v", err))
	}
	return c
}()

func idleLocale(device string) string {
	locale := l10n.NormalizeLocale(device)
	if locale == "zh" || locale == "zh-Hans" || locale == "zh-CN" || locale == "zh-SG" {
		return "zh-Hans"
	}
	return "en"
}
