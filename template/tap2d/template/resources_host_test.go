//go:build !js

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func configureTapResources(t *testing.T) {
	t.Helper()
	resDir, err := filepath.Abs("resources")
	if err != nil {
		t.Fatalf("resolve resources dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(resDir, "data", "difficulty.yaml")); err != nil {
		t.Fatalf("missing template resource in %s: %v", resDir, err)
	}
	t.Setenv("NSGO_TEST_RESOURCES", resDir)
}
