package gamecli

import (
	"slices"
	"strings"
)

// ciWorkflowPath is the slash-separated path of the GitHub Actions workflow written for new game projects.
const ciWorkflowPath = ".github/workflows/ci.yml"

// ciModes are the values accepted by game new -ci.
var ciModes = []string{"github", "none"}

// defaultCIWorkflowContent returns the canonical GitHub Actions workflow shipped by every template and written by game new (unless -ci=none).
func defaultCIWorkflowContent() string {
	return `name: CI

# Runner labels default to GitHub-hosted runners. To swap in self-hosted or
# third-party runners (such as Depot), set the repository Actions variables
# RUNNER_LINUX, RUNNER_MACOS and RUNNER_WINDOWS, or edit the defaults below.
on:
  push:
    branches:
      - main
    tags:
      - "v*"
  pull_request:
  workflow_dispatch:

concurrency:
  group: ci-${{ github.workflow }}-${{ github.ref }}
  cancel-in-progress: ${{ github.event_name == 'pull_request' }}

permissions:
  contents: read

jobs:
  check:
    name: Check project and assets
    runs-on: ${{ vars.RUNNER_LINUX || 'ubuntu-latest' }}
    timeout-minutes: 20
    steps:
      - name: Check out
        uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          persist-credentials: false
      - name: Set up Go
        uses: actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0
        with:
          go-version-file: go.mod
          cache: true
      - name: Check project file
        run: go tool game project check
      - name: Check scenes, maps and atlases
        run: go tool game check
      - name: Check project index
        run: go tool game index -check
      - name: Check asset pipeline
        run: |
          if grep -q '^assets:' game.yaml; then
            go tool game assets -check
          else
            echo "game.yaml has no assets section; skipping game assets -check"
          fi
      - name: Run replay tests
        run: |
          replays=$(find . -path './.*' -prune -o -path './_*' -prune -o -type f -name '*.replay.yaml' -print)
          if [ -n "$replays" ]; then
            go tool game replay ./...
          else
            echo "No *.replay.yaml recordings found; skipping game replay ./..."
          fi

  test:
    name: Test (${{ matrix.name }})
    strategy:
      fail-fast: false
      matrix:
        include:
          - name: Linux
            os: ${{ vars.RUNNER_LINUX || 'ubuntu-latest' }}
          - name: macOS
            os: ${{ vars.RUNNER_MACOS || 'macos-latest' }}
          - name: Windows
            os: ${{ vars.RUNNER_WINDOWS || 'windows-latest' }}
    runs-on: ${{ matrix.os }}
    timeout-minutes: 20
    steps:
      - name: Check out
        uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          persist-credentials: false
      - name: Set up Go
        uses: actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0
        with:
          go-version-file: go.mod
          cache: true
      - name: Run tests
        run: go tool nsgo test ./...

  release:
    name: Release
    if: github.event_name == 'push' && startsWith(github.ref, 'refs/tags/v')
    needs: [check, test]
    runs-on: ${{ vars.RUNNER_MACOS || 'macos-latest' }}
    timeout-minutes: 45
    permissions:
      contents: write
    steps:
      - name: Check out
        uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          persist-credentials: false
      - name: Set up Go
        uses: actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0
        with:
          go-version-file: go.mod
          cache: true
      - name: Build release packages
        run: go tool game release
      - name: Publish GitHub Release
        shell: bash
        env:
          GH_TOKEN: ${{ github.token }}
          TAG: ${{ github.ref_name }}
        run: |
          set -euo pipefail
          shopt -s nullglob
          assets=()
          if [ -d dist/releases ]; then
            for f in dist/releases/*; do
              if [ -f "$f" ]; then
                assets+=("$f")
              fi
            done
          fi
          if [ "${#assets[@]}" -gt 0 ]; then
            if [ -f dist/CREDITS.md ]; then
              assets+=(dist/CREDITS.md)
            fi
          else
            for f in dist/*; do
              if [ -f "$f" ]; then
                assets+=("$f")
              fi
            done
          fi
          if [ "${#assets[@]}" -eq 0 ]; then
            echo "No release artifacts found in dist/" >&2
            exit 1
          fi
          if gh release view "$TAG" >/dev/null 2>&1; then
            gh release upload "$TAG" --clobber "${assets[@]}"
          else
            args=(release create "$TAG" --verify-tag --generate-notes)
            if [[ "$TAG" == *-* ]]; then
              args+=(--prerelease)
            fi
            gh "${args[@]}" "${assets[@]}"
          fi
`
}

// stripCIWorkflow returns files without ciWorkflowPath and without empty .github/workflows or .github directory entries.
func stripCIWorkflow(files []projectFile) []projectFile {
	out := make([]projectFile, 0, len(files))
	for _, f := range files {
		if !f.dir && f.name == ciWorkflowPath {
			continue
		}
		out = append(out, f)
	}
	for _, dir := range []string{".github/workflows", ".github"} {
		prefix := dir + "/"
		if slices.ContainsFunc(out, func(f projectFile) bool { return strings.HasPrefix(f.name, prefix) }) {
			continue
		}
		out = slices.DeleteFunc(out, func(f projectFile) bool { return f.dir && f.name == dir })
	}
	return out
}

// ciCheckoutStep is the checkout step every job of defaultCIWorkflowContent starts with, which enableCIWorkflowLFS extends to fetch Git LFS content.
const ciCheckoutStep = "        uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n        with:\n          persist-credentials: false\n"

// enableCIWorkflowLFS makes every checkout step of the project's ci.yml fetch Git LFS content, as a project created with game new -lfs needs: actions/checkout leaves LFS files as pointers by default, so the workflow's checks, tests and release would read pointers instead of media. It reports whether the workflow has a checkout step it does not recognize and left unchanged.
func enableCIWorkflowLFS(files []projectFile) (unchanged bool) {
	i := slices.IndexFunc(files, func(f projectFile) bool { return !f.dir && f.name == ciWorkflowPath })
	if i < 0 {
		return false
	}
	s := string(files[i].content)
	known := strings.Count(s, ciCheckoutStep)
	s = strings.ReplaceAll(s, ciCheckoutStep, ciCheckoutStep+"          lfs: true\n")
	files[i].content = []byte(s)
	return strings.Count(s, "actions/checkout@") > known
}

// ensureCIWorkflow appends ciWorkflowPath (and any missing .github / .github/workflows directory entries) to files when ciWorkflowPath is not already present.
func ensureCIWorkflow(files []projectFile) []projectFile {
	if slices.ContainsFunc(files, func(f projectFile) bool { return !f.dir && f.name == ciWorkflowPath }) {
		return files
	}
	for _, dir := range []string{".github", ".github/workflows"} {
		if !slices.ContainsFunc(files, func(f projectFile) bool { return f.dir && f.name == dir }) {
			files = append(files, projectFile{name: dir, dir: true})
		}
	}
	return append(files, projectFile{
		name:    ciWorkflowPath,
		content: []byte(defaultCIWorkflowContent()),
	})
}
