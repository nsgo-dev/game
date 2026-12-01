### Changed

- `docs`, `pkg`, `cmd`: define stable/experimental package-move and NSGo-signature compatibility rules in `stability.md`, link `releasing.md` from `stability.md` and `CONTRIBUTING.md`, require every experimental package and command doc comment to open with its stability status and policy URL (`TestStabilityTable`), and update `go run ./tools/changelog bump X.Y.Z` to atomically rewrite release version files (#1558).
