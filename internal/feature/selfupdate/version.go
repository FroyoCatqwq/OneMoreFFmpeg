package selfupdate

import (
	"fmt"
	"strconv"
	"strings"
)

type parsedSemVer struct {
	core [3]int
	pre  []string
}

func (v parsedSemVer) isPrerelease() bool {
	return len(v.pre) > 0
}

// parseStrictVersion accepts ONLY the project's stable X.Y.Z release format.
// It rejects missing/extra fields, empty fields, non-digits, leading zeros,
// negative values and integer overflow. Release tags with a leading "v" are
// normalized by Check before this call. Prerelease builds are rejected here;
// use parseSemVer when prereleases are permitted.
func parseStrictVersion(v string) ([3]int, error) {
	var out [3]int
	if v == "" {
		return out, fmt.Errorf("empty version")
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, fmt.Errorf("version %q must be X.Y.Z", v)
	}
	for i, part := range parts {
		if part == "" {
			return out, fmt.Errorf("version %q has empty field", v)
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return out, fmt.Errorf("version %q has non-digit field", v)
			}
		}
		if len(part) > 1 && part[0] == '0' {
			return out, fmt.Errorf("version %q has leading zero", v)
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return out, fmt.Errorf("version %q overflow: %w", v, err)
		}
		out[i] = n
	}
	return out, nil
}

// parseSemVer parses a strict SemVer 2.0.0 version: either stable X.Y.Z or
// prerelease X.Y.Z-<dot-separated-identifiers>. Build metadata (+...) is
// intentionally rejected to match release tag policy.
func parseSemVer(v string) (parsedSemVer, error) {
	if v == "" {
		return parsedSemVer{}, fmt.Errorf("empty version")
	}
	if strings.ContainsRune(v, '+') {
		return parsedSemVer{}, fmt.Errorf("version %q must not contain build metadata", v)
	}
	corePart, prePart, hasPre := strings.Cut(v, "-")
	core, err := parseStrictVersion(corePart)
	if err != nil {
		return parsedSemVer{}, err
	}
	if !hasPre {
		return parsedSemVer{core: core}, nil
	}
	if prePart == "" {
		return parsedSemVer{}, fmt.Errorf("version %q has empty prerelease", v)
	}
	idents := strings.Split(prePart, ".")
	for _, id := range idents {
		if id == "" {
			return parsedSemVer{}, fmt.Errorf("version %q has empty prerelease identifier", v)
		}
		allDigits := true
		for _, r := range id {
			isDigit := r >= '0' && r <= '9'
			isAlpha := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
			if !isDigit && !isAlpha && r != '-' {
				return parsedSemVer{}, fmt.Errorf("version %q has invalid prerelease character %q", v, r)
			}
			if !isDigit {
				allDigits = false
			}
		}
		if allDigits {
			if len(id) > 1 && id[0] == '0' {
				return parsedSemVer{}, fmt.Errorf("version %q has leading zero in numeric prerelease identifier", v)
			}
			if _, err := strconv.Atoi(id); err != nil {
				return parsedSemVer{}, fmt.Errorf("version %q prerelease numeric overflow: %w", v, err)
			}
		}
	}
	return parsedSemVer{core: core, pre: idents}, nil
}

// IsPrereleaseVersion reports whether v (with optional leading "v") is a valid
// SemVer prerelease version such as "1.2.14-pre1" or "v1.2.14-rc.1".
func IsPrereleaseVersion(v string) bool {
	trimmed := strings.TrimPrefix(strings.TrimSpace(v), "v")
	parsed, err := parseSemVer(trimmed)
	return err == nil && parsed.isPrerelease()
}

func validVersion(v string) bool {
	_, err := parseStrictVersion(v)
	return err == nil
}

func validSemVer(v string) bool {
	_, err := parseSemVer(v)
	return err == nil
}

func compareSemVer(a, b parsedSemVer) int {
	for i := range 3 {
		if a.core[i] != b.core[i] {
			if a.core[i] > b.core[i] {
				return 1
			}
			return -1
		}
	}
	aPre := a.isPrerelease()
	bPre := b.isPrerelease()
	if !aPre && !bPre {
		return 0
	}
	if !aPre && bPre {
		return 1 // stable > prerelease of same X.Y.Z
	}
	if aPre && !bPre {
		return -1
	}
	n := min(len(a.pre), len(b.pre))
	for i := range n {
		if a.pre[i] == b.pre[i] {
			continue
		}
		aNum, aIsNum := parseUint(a.pre[i])
		bNum, bIsNum := parseUint(b.pre[i])
		switch {
		case aIsNum && bIsNum:
			if aNum > bNum {
				return 1
			}
			return -1
		case aIsNum && !bIsNum:
			return -1 // SemVer 2.0.0: numeric identifiers have lower precedence than non-numeric
		case !aIsNum && bIsNum:
			return 1
		default:
			if a.pre[i] > b.pre[i] {
				return 1
			}
			return -1
		}
	}
	if len(a.pre) > len(b.pre) {
		return 1
	}
	if len(a.pre) < len(b.pre) {
		return -1
	}
	return 0
}

func parseUint(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}

func isNewer(candidate, current string) bool {
	c, err := parseSemVer(candidate)
	if err != nil {
		return false
	}
	cur, err := parseSemVer(current)
	if err != nil {
		return true
	}
	return compareSemVer(c, cur) > 0
}
