package selfupdate

import (
	"fmt"
	"strconv"
	"strings"
)

// parseStrictVersion accepts ONLY the project's stable X.Y.Z release format.
// It rejects missing/extra fields, empty fields, non-digits, leading zeros,
// negative values and integer overflow. Release tags with a leading "v" are
// normalized by Check before this call. Prerelease builds are never accepted.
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

func validVersion(v string) bool {
	_, err := parseStrictVersion(v)
	return err == nil
}

func isNewer(candidate, current string) bool {
	c, err := parseStrictVersion(candidate)
	if err != nil {
		return false
	}
	cur, err := parseStrictVersion(current)
	if err != nil {
		return true
	}
	for i := 0; i < 3; i++ {
		if c[i] != cur[i] {
			return c[i] > cur[i]
		}
	}
	return false
}
