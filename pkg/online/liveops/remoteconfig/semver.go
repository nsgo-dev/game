package remoteconfig

import (
	"fmt"
	"strconv"
	"strings"
)

type semver struct {
	major int64
	minor int64
	patch int64
	pre   []string
}

// ValidVersion reports whether s is a valid Semantic Version 2.0.0 string
// (with an optional leading "v", such as "1.2.3" or "v1.2.3-rc.1+build.4").
func ValidVersion(s string) bool {
	_, err := parseSemver(s)
	return err == nil
}

// CompareVersion compares two Semantic Version 2.0.0 strings and returns -1 if
// a < b, 0 if a == b, or +1 if a > b. Build metadata (+...) is ignored per
// SemVer 2.0.0. Returns an error if either string is not a valid semver.
func CompareVersion(a, b string) (int, error) {
	va, err := parseSemver(a)
	if err != nil {
		return 0, err
	}
	vb, err := parseSemver(b)
	if err != nil {
		return 0, err
	}
	return compareSemver(va, vb), nil
}

func parseSemver(raw string) (semver, error) {
	if raw == "" {
		return semver{}, fmt.Errorf("remoteconfig: empty version")
	}
	s := raw
	if s[0] == 'v' {
		s = s[1:]
	}
	if s == "" {
		return semver{}, fmt.Errorf("remoteconfig: invalid version %q", raw)
	}
	// Strip optional build metadata (+...), validating its syntax.
	if core, build, hasBuild := strings.Cut(s, "+"); hasBuild {
		if !validDotIdentifiers(build, false) {
			return semver{}, fmt.Errorf("remoteconfig: invalid version build metadata in %q", raw)
		}
		s = core
	}
	var pre []string
	if core, preStr, hasPre := strings.Cut(s, "-"); hasPre {
		if !validDotIdentifiers(preStr, true) {
			return semver{}, fmt.Errorf("remoteconfig: invalid version prerelease in %q", raw)
		}
		pre = strings.Split(preStr, ".")
		s = core
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return semver{}, fmt.Errorf("remoteconfig: version %q must have MAJOR.MINOR.PATCH", raw)
	}
	major, err := parseSemverNum(parts[0])
	if err != nil {
		return semver{}, fmt.Errorf("remoteconfig: invalid major version in %q", raw)
	}
	minor, err := parseSemverNum(parts[1])
	if err != nil {
		return semver{}, fmt.Errorf("remoteconfig: invalid minor version in %q", raw)
	}
	patch, err := parseSemverNum(parts[2])
	if err != nil {
		return semver{}, fmt.Errorf("remoteconfig: invalid patch version in %q", raw)
	}
	return semver{major: major, minor: minor, patch: patch, pre: pre}, nil
}

func parseSemverNum(s string) (int64, error) {
	if s == "" || (len(s) > 1 && s[0] == '0') {
		return 0, strconv.ErrSyntax
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, strconv.ErrSyntax
		}
	}
	return strconv.ParseInt(s, 10, 64)
}

func validDotIdentifiers(s string, checkLeadingZero bool) bool {
	if s == "" {
		return false
	}
	for part := range strings.SplitSeq(s, ".") {
		if part == "" {
			return false
		}
		allDigits := true
		for i := 0; i < len(part); i++ {
			c := part[i]
			isDigit := c >= '0' && c <= '9'
			isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '-'
			if !isDigit && !isAlpha {
				return false
			}
			if !isDigit {
				allDigits = false
			}
		}
		if checkLeadingZero && allDigits && len(part) > 1 && part[0] == '0' {
			return false
		}
	}
	return true
}

func compareSemver(a, b semver) int {
	if a.major != b.major {
		return cmpInt64(a.major, b.major)
	}
	if a.minor != b.minor {
		return cmpInt64(a.minor, b.minor)
	}
	if a.patch != b.patch {
		return cmpInt64(a.patch, b.patch)
	}
	// Release version has higher precedence than pre-release.
	if len(a.pre) == 0 && len(b.pre) == 0 {
		return 0
	}
	if len(a.pre) == 0 {
		return 1
	}
	if len(b.pre) == 0 {
		return -1
	}
	n := min(len(a.pre), len(b.pre))
	for i := 0; i < n; i++ {
		pa, pb := a.pre[i], b.pre[i]
		if pa == pb {
			continue
		}
		numA := isNumericIdent(pa)
		numB := isNumericIdent(pb)
		switch {
		case numA && numB:
			return cmpNumericIdent(pa, pb)
		case numA:
			// Numeric identifiers always have lower precedence than non-numeric.
			return -1
		case numB:
			return 1
		default:
			if pa < pb {
				return -1
			}
			return 1
		}
	}
	return cmpInt64(int64(len(a.pre)), int64(len(b.pre)))
}

func isNumericIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func cmpNumericIdent(a, b string) int {
	// Leading zeros are forbidden by validDotIdentifiers, so longer means larger.
	if len(a) != len(b) {
		return cmpInt64(int64(len(a)), int64(len(b)))
	}
	return strings.Compare(a, b)
}

func cmpInt64(a, b int64) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}
