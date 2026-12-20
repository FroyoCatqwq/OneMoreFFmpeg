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

// legacyFileLineRatchet caps any legacy oversized non-test Go files.
// All legacy entries were refactored below defaultMaxGoFileLines.
var legacyFileLineRatchet = map[string]int{}

// legacyFuncLineRatchet caps any legacy long functions.
// All legacy entries were refactored below defaultMaxGoFuncLines.
var legacyFuncLineRatchet = map[string]int{}

// legacyFuncParamRatchet caps any legacy high-parameter functions.
// All legacy entries were refactored below defaultMaxGoFuncParams.
var legacyFuncParamRatchet = map[string]int{}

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
	roots := []string{"cmd", "internal", "pkg"}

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

// TestCodeHealthGoTestFilesMaintainability enforces the same <=450-line file-size
// guardrail across all Go *_test.go files under cmd/, internal/, and pkg/ so
// test suites stay modular and easy to navigate.
func TestCodeHealthGoTestFilesMaintainability(t *testing.T) {
	root := repoRootFromContracts(t)
	roots := []string{"cmd", "internal", "pkg"}

	var violations []string
	var checked int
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
			if !strings.HasSuffix(d.Name(), "_test.go") {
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
			checked++
			lines := bytes.Count(raw, []byte("\n"))
			if len(raw) > 0 && raw[len(raw)-1] != '\n' {
				lines++
			}
			if lines > defaultMaxGoFileLines {
				violations = append(violations, rel+": test file has "+itoa(lines)+" lines (limit "+itoa(defaultMaxGoFileLines)+")")
			}
			return nil
		})
		require.NoError(t, err)
	}
	require.Greater(t, checked, 50, "expected to audit Go *_test.go files")
	t.Logf("audited %d Go test files (limit=%d lines)", checked, defaultMaxGoFileLines)
	if len(violations) > 0 {
		t.Fatalf("test file size violations (%d):\n- %s", len(violations), strings.Join(violations, "\n- "))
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
