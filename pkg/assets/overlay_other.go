//go:build !(js && wasm)

package assets

import "io/fs"

func webOverlay(string) fs.FS { return nil }

func reportWebOverlay(string, []string, error) {}
