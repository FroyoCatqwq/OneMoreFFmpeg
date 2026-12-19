package contracts_test

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	defaultMaxGoFileLines  = 450
	defaultMaxGoFuncLines  = 180
	defaultMaxGoFuncParams = 8
)

// legacyFileLineRatchet caps known oversized non-test Go files at their current
// line count so they can only shrink over time and never grow further.
// Remove an entry once the file is refactored below defaultMaxGoFileLines.
var legacyFileLineRatchet = map[string]int{
	"internal/rpc/server.go":                               712,
	"internal/cli/completion_values.go":                    587,
	"internal/cli/usage.go":                                495,
	"internal/feature/capabilities/check_args_analyze.go":  494,
	"internal/feature/install/install.go":                  480,
	"internal/feature/provider/martinriedl/martinriedl.go": 453,
}

// legacyFuncLineRatchet caps known long functions at their current line count
// so they can only shrink over time. Any new function exceeding defaultMaxGoFuncLines fails CI.
var legacyFuncLineRatchet = map[string]int{
	"internal/app/upgrade.go:Upgrade":                                          326,
	"internal/cli/completion_values.go:completeKnownFlagValues":                419,
	"internal/cli/v2_project_single.go:projectSingleDataV2":                    379,
	"internal/cli/v2_project_stream.go:projectStreamItemsV2":                   272,
	"internal/feature/capabilities/check_args_analyze.go:analyzeParsedCommand": 359,
	"internal/feature/capabilities/help_formats.go:collectFormatHelp":          193,
	"internal/feature/install/install.go:Run":                                  439,
	"internal/feature/preflight/adaptive_profiles.go:knownEncoderProfile":      217,
	"internal/feature/preflight/classify.go:ClassifyFailure":                   216,
	"internal/feature/preflight/format_probe.go:probeOneFormat":                348,
	"internal/feature/preflight/preflight.go:Run":                              188,
	"internal/feature/preflight/probe_args.go:buildProbeArgs":                  181,
	"internal/feature/preflight/verify.go:verifyFormatOutput":                  256,
}

// legacyFuncParamRatchet caps known high-parameter functions at their current count.
var legacyFuncParamRatchet = map[string]int{
	"internal/cli/v2_output.go:writeSingleResultV2":                           10,
	"internal/cli/v2_output.go:writeStreamResultV2":                           10,
	"internal/feature/hardware/windows_adapter.go:classifyWindowsDXGIAdapter": 12,
	"internal/feature/preflight/format_exec.go:execFormatProbe":               16,
	"internal/feature/preflight/format_probe.go:probeOneFormat":               12,
	"internal/feature/preflight/verify.go:verifyFormatOutput":                 13,
	"internal/feature/preflight/verify_subtitle.go:verifySubtitleBurnIn":      10,
	"internal/feature/selfupdate/apply.go:downloadAndStageOnce":               9,
}

func repoRootFromContracts(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	require.NoError(t, err)
	return filepath.Clean(filepath.Join(wd, "..", "..", ".."))
}

// TestCodeHealthGoMaintainability enforces file-size, function-size, and
// parameter-count guardrails across all non-test Go source files under cmd/
// and internal/ so codebase maintainability cannot silently regress.
func TestCodeHealthGoMaintainability(t *testing.T) {
	root := repoRootFromContracts(t)
	roots := []string{"cmd", "internal"}

	var violations []string
	var checkedFiles int
	var checkedFuncs int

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
			if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
				return nil
			}

			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)

			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			checkedFiles++

			lines := bytes.Count(raw, []byte("\n"))
			if len(raw) > 0 && raw[len(raw)-1] != '\n' {
				lines++
			}
			maxLines := defaultMaxGoFileLines
			if capVal, ok := legacyFileLineRatchet[rel]; ok {
				maxLines = capVal
				if lines <= defaultMaxGoFileLines {
					t.Logf("NOTE: %s is now %d lines (<= %d); remove it from legacyFileLineRatchet", rel, lines, defaultMaxGoFileLines)
				}
			}
			if lines > maxLines {
				violations = append(violations, rel+": file has "+itoa(lines)+" lines (limit "+itoa(maxLines)+")")
			}

			fset := token.NewFileSet()
			fileAST, err := parser.ParseFile(fset, path, raw, 0)
			if err != nil {
				return err
			}
			for _, decl := range fileAST.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				checkedFuncs++
				startLine := fset.Position(fn.Pos()).Line
				endLine := fset.Position(fn.End()).Line
				fnLines := endLine - startLine + 1
				fnKey := rel + ":" + fn.Name.Name
				maxFnLines := defaultMaxGoFuncLines
				if capVal, ok := legacyFuncLineRatchet[fnKey]; ok {
					maxFnLines = capVal
					if fnLines <= defaultMaxGoFuncLines {
						t.Logf("NOTE: %s is now %d lines (<= %d); remove it from legacyFuncLineRatchet", fnKey, fnLines, defaultMaxGoFuncLines)
					}
				}
				if fnLines > maxFnLines {
					violations = append(violations, fnKey+" has "+itoa(fnLines)+" lines (limit "+itoa(maxFnLines)+")")
				}
				if fn.Type.Params != nil {
					paramCount := 0
					for _, field := range fn.Type.Params.List {
						if len(field.Names) == 0 {
							paramCount++
						} else {
							paramCount += len(field.Names)
						}
					}
					maxParams := defaultMaxGoFuncParams
					if capVal, ok := legacyFuncParamRatchet[fnKey]; ok {
						maxParams = capVal
						if paramCount <= defaultMaxGoFuncParams {
							t.Logf("NOTE: %s now has %d params (<= %d); remove it from legacyFuncParamRatchet", fnKey, paramCount, defaultMaxGoFuncParams)
						}
					}
					if paramCount > maxParams {
						violations = append(violations, fnKey+" has "+itoa(paramCount)+" params (limit "+itoa(maxParams)+")")
					}
				}
			}
			return nil
		})
		require.NoError(t, err)
	}

	require.Greater(t, checkedFiles, 20, "expected to audit non-test Go source files")
	t.Logf("audited %d non-test Go files and %d functions", checkedFiles, checkedFuncs)
	if len(violations) > 0 {
		t.Fatalf("code health violations (%d):\n- %s", len(violations), strings.Join(violations, "\n- "))
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
