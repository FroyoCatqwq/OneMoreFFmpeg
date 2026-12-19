package contracts_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/mod/modfile"
)

type noticeRow struct {
	Module      string
	Version     string
	License     string
	LicenseFile string
}

func parseThirdPartyNotices(raw string) map[string]noticeRow {
	rows := make(map[string]noticeRow)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		parts := strings.Split(line, "|")
		if len(parts) < 5 {
			continue
		}
		clean := func(s string) string {
			return strings.Trim(strings.TrimSpace(s), "`")
		}
		mod := clean(parts[1])
		if mod == "" {
			continue
		}
		rows[mod] = noticeRow{
			Module:      mod,
			Version:     clean(parts[2]),
			License:     clean(parts[3]),
			LicenseFile: clean(parts[4]),
		}
	}
	return rows
}

// TestThirdPartyNoticesMatchesGoMod acts as an automated license-compliance CI
// gate ensuring every direct dependency in go.mod is documented with an exact
// matching version in THIRD_PARTY_NOTICES.md and has a non-empty license text
// archived under third_party/licenses/.
func TestThirdPartyNoticesMatchesGoMod(t *testing.T) {
	root := repoRootFromContracts(t)

	modBytes, err := os.ReadFile(filepath.Join(root, "go.mod"))
	require.NoError(t, err)
	parsedMod, err := modfile.Parse("go.mod", modBytes, nil)
	require.NoError(t, err)

	noticesBytes, err := os.ReadFile(filepath.Join(root, "THIRD_PARTY_NOTICES.md"))
	require.NoError(t, err)
	notices := parseThirdPartyNotices(string(noticesBytes))
	require.NotEmpty(t, notices, "THIRD_PARTY_NOTICES.md must contain dependency rows")

	var issues []string
	directCount := 0
	for _, req := range parsedMod.Require {
		if req.Indirect {
			continue
		}
		directCount++
		row, ok := notices[req.Mod.Path]
		if !ok {
			issues = append(issues, "missing direct module in THIRD_PARTY_NOTICES.md: "+req.Mod.Path+" "+req.Mod.Version)
			continue
		}
		if row.Version != req.Mod.Version {
			issues = append(issues, "version mismatch for "+req.Mod.Path+": go.mod="+req.Mod.Version+" notices="+row.Version)
		}
		if row.License == "" {
			issues = append(issues, "empty license column for "+req.Mod.Path)
		}
		if row.LicenseFile == "" {
			issues = append(issues, "missing license file path for "+req.Mod.Path)
			continue
		}
		licPath := filepath.Join(root, filepath.FromSlash(row.LicenseFile))
		info, statErr := os.Stat(licPath)
		if statErr != nil || info.IsDir() || info.Size() == 0 {
			issues = append(issues, "missing or empty license file for "+req.Mod.Path+": "+row.LicenseFile)
		}
	}

	require.Greater(t, directCount, 20, "expected direct dependencies in go.mod")
	t.Logf("verified %d direct go.mod dependencies against THIRD_PARTY_NOTICES.md and third_party/licenses/", directCount)
	if len(issues) > 0 {
		t.Fatalf("license compliance drift (%d):\n- %s", len(issues), strings.Join(issues, "\n- "))
	}
}
