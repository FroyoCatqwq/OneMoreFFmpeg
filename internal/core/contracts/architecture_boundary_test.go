package contracts_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const modulePrefix = "github.com/FroyoCatqwq/OneMoreFFmpeg/"

// TestArchitectureLayerBoundaries statically enforces package dependency boundaries
// across production and test code so core engine, contracts, RPC, CLI, public pkg/,
// and test helpers cannot re-entangle.
func TestArchitectureLayerBoundaries(t *testing.T) {
	root := repoRootFromContracts(t)
	roots := []string{"cmd", "pkg", "internal"}

	var violations []string
	var checkedFiles int

	for _, sub := range roots {
		base := filepath.Join(root, sub)
		err := filepath.WalkDir(base, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".go") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			isTest := strings.HasSuffix(d.Name(), "_test.go")

			fset := token.NewFileSet()
			fileAST, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			checkedFiles++

			for _, imp := range fileAST.Imports {
				target := strings.Trim(imp.Path.Value, `"`)
				checkBoundaryViolation(rel, isTest, target, &violations)
			}
			return nil
		})
		require.NoError(t, err)
	}

	require.Greater(t, checkedFiles, 100)
	t.Logf("audited import boundaries across %d Go files", checkedFiles)
	if len(violations) > 0 {
		t.Fatalf("architecture boundary violations (%d):\n- %s", len(violations), strings.Join(violations, "\n- "))
	}
}

func checkBoundaryViolation(rel string, isTest bool, imp string, violations *[]string) {
	inTestSupport := strings.HasPrefix(rel, "internal/testutil/") || strings.HasPrefix(rel, "internal/engine/enginetest/")

	// 1. Production files (outside dedicated test-support packages) must never import testing or test helpers.
	if !isTest && !inTestSupport {
		if imp == "testing" || strings.HasPrefix(imp, "testing/") {
			*violations = append(*violations, rel+": production file must not import "+imp)
		}
		if imp == modulePrefix+"internal/testutil" || imp == modulePrefix+"internal/engine/enginetest" {
			*violations = append(*violations, rel+": production file must not import test helper "+imp)
		}
	}

	// 1b. internal/testutil must remain a leaf test-utility package with zero internal domain imports.
	if strings.HasPrefix(rel, "internal/testutil/") && strings.HasPrefix(imp, modulePrefix+"internal/") {
		*violations = append(*violations, rel+": leaf internal/testutil must not import "+imp)
	}

	// 2. Public pkg/ packages must never import internal/.
	if strings.HasPrefix(rel, "pkg/") && strings.HasPrefix(imp, modulePrefix+"internal/") {
		*violations = append(*violations, rel+": public pkg/ must not import internal package "+imp)
	}

	// 3. internal/core/ must not depend on upper layers (app, engine, feature, cli, rpc, urfave/cli).
	if strings.HasPrefix(rel, "internal/core/") && !isTest {
		for _, forbidden := range []string{
			modulePrefix + "internal/app",
			modulePrefix + "internal/engine",
			modulePrefix + "internal/feature/",
			modulePrefix + "internal/cli",
			modulePrefix + "internal/rpc",
			modulePrefix + "internal/mcp",
			"github.com/urfave/cli",
		} {
			if strings.HasPrefix(imp, forbidden) {
				*violations = append(*violations, rel+": internal/core must not import "+imp)
			}
		}
	}

	// 4. internal/engine/ must remain completely decoupled from CLI, RPC, MCP, and urfave/cli.
	if strings.HasPrefix(rel, "internal/engine/") {
		for _, forbidden := range []string{
			modulePrefix + "internal/cli",
			modulePrefix + "internal/rpc",
			modulePrefix + "internal/mcp",
			"github.com/urfave/cli",
		} {
			if strings.HasPrefix(imp, forbidden) {
				*violations = append(*violations, rel+": internal/engine must not import "+imp)
			}
		}
	}

	// 5. internal/app/ and internal/feature/ must never import CLI, RPC, or MCP adapters.
	if strings.HasPrefix(rel, "internal/app/") || strings.HasPrefix(rel, "internal/feature/") {
		for _, forbidden := range []string{
			modulePrefix + "internal/cli",
			modulePrefix + "internal/rpc",
			modulePrefix + "internal/mcp",
			"github.com/urfave/cli",
		} {
			if strings.HasPrefix(imp, forbidden) {
				*violations = append(*violations, rel+": domain layer must not import "+imp)
			}
		}
	}

	// 6. internal/rpc/ (both production AND tests) must never import internal/cli, internal/mcp, or urfave/cli.
	if strings.HasPrefix(rel, "internal/rpc/") {
		for _, forbidden := range []string{
			modulePrefix + "internal/cli",
			modulePrefix + "internal/mcp",
			"github.com/urfave/cli",
		} {
			if strings.HasPrefix(imp, forbidden) {
				*violations = append(*violations, rel+": internal/rpc must remain decoupled from "+imp)
			}
		}
	}

	// 6b. internal/mcp/ (both production AND tests) must never import internal/cli, internal/rpc, or urfave/cli.
	if strings.HasPrefix(rel, "internal/mcp/") {
		for _, forbidden := range []string{
			modulePrefix + "internal/cli",
			modulePrefix + "internal/rpc",
			"github.com/urfave/cli",
		} {
			if strings.HasPrefix(imp, forbidden) {
				*violations = append(*violations, rel+": internal/mcp must remain decoupled from "+imp)
			}
		}
	}

	// 7. Extracted subpackages must stay decoupled from parent packages and CLI frameworks.
	if strings.HasPrefix(rel, "internal/cli/render/") || strings.HasPrefix(rel, "internal/cli/compcatalog/") {
		for _, forbidden := range []string{
			modulePrefix + "internal/rpc",
			modulePrefix + "internal/mcp",
			"github.com/urfave/cli",
		} {
			if strings.HasPrefix(imp, forbidden) {
				*violations = append(*violations, rel+": CLI subpackage must stay decoupled from "+imp)
			}
		}
		if imp == modulePrefix+"internal/cli" {
			*violations = append(*violations, rel+": CLI subpackage must not import parent internal/cli")
		}
	}
	if strings.HasPrefix(rel, "internal/feature/capabilities/checkargs/") && imp == modulePrefix+"internal/feature/capabilities" {
		*violations = append(*violations, rel+": capabilities/checkargs must not import parent internal/feature/capabilities")
	}
	if (strings.HasPrefix(rel, "internal/feature/preflight/input/") || strings.HasPrefix(rel, "internal/feature/preflight/verify/")) &&
		imp == modulePrefix+"internal/feature/preflight" {
		*violations = append(*violations, rel+": preflight subpackage must not import parent internal/feature/preflight")
	}
}
