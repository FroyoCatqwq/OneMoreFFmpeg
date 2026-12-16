package contracts_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contracts"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/stretchr/testify/require"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	dir := filepath.Dir(file)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate go.mod above %s", file)
		}
		dir = parent
	}
}

func TestValidateExamples(t *testing.T) {
	root := repoRoot(t)
	dir := filepath.Join(root, "docs", "reference", "schemas", "examples")
	_, err := contracts.ValidateExamplesDir(dir)
	require.NoError(t, err)

	// A schema without a golden example has no field-level guard at all, which
	// is how uninstall / journal-* / capability-list / release-catalog went
	// unchecked until now. Require one example per frozen data schema instead of
	// pinning a count that silently drifts.
	knownSchemas := model.KnownDataSchemas()
	covered := make(map[string]bool, len(knownSchemas))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		payload, readErr := os.ReadFile(filepath.Join(dir, entry.Name()))
		require.NoError(t, readErr)
		var envelope struct {
			Data struct {
				Schema string `json:"schema"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(payload, &envelope), entry.Name())
		if envelope.Data.Schema != "" {
			covered[envelope.Data.Schema] = true
		}
	}
	var missing []string
	for schema := range knownSchemas {
		if !covered[schema] {
			missing = append(missing, schema)
		}
	}
	require.Empty(t, missing, "data schemas without an example: %v", missing)
}

func TestGoldenExamplesCoverEveryFrozenCommand(t *testing.T) {
	dir := filepath.Join(repoRoot(t), "docs", "reference", "schemas", "examples")
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	commandSchemas := contracts.CommandDataSchemas()
	seen := make(map[string]bool, len(commandSchemas))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		payload, readErr := os.ReadFile(filepath.Join(dir, entry.Name()))
		require.NoError(t, readErr)
		var envelope struct {
			Schema  string `json:"schema"`
			Command string `json:"command"`
			Data    struct {
				Schema string `json:"schema"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(payload, &envelope), entry.Name())
		if envelope.Schema != model.ResultSchema {
			continue
		}
		allowed, known := commandSchemas[envelope.Command]
		require.True(t, known, "unknown command in %s: %s", entry.Name(), envelope.Command)
		require.True(t, slices.Contains(allowed, envelope.Data.Schema), "command/schema mismatch in %s: %s", entry.Name(), envelope.Data.Schema)
		seen[envelope.Command] = true
	}
	for command := range commandSchemas {
		require.True(t, seen[command], "frozen command has no golden example: %s", command)
	}
}

func TestValidateErrorRegistryDocsBidirectional(t *testing.T) {
	root := repoRoot(t)
	docsPath := filepath.Join(root, "docs", "reference", "ERROR_CODES.md")
	require.NoError(t, contracts.ValidateErrorRegistryDocs(docsPath, apperrors.IsKnown))

	codes := make([]string, 0, len(apperrors.KnownCodes()))
	for code := range apperrors.KnownCodes() {
		codes = append(codes, string(code))
	}
	require.NoError(t, contracts.ValidateRegistryCoveredByDocs(docsPath, codes))
}

func TestValidateDataRequiresKnownSchema(t *testing.T) {
	err := contracts.ValidateData(map[string]any{"name": "missing"})
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7003, typed.Code)

	err = contracts.ValidateData(map[string]any{"schema": "onemoreffmpeg.typo/v1"})
	typed, ok = apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7003, typed.Code)
}

func TestValidateCommand(t *testing.T) {
	for _, name := range []string{"journal.list", "journal.rollback", "uninstall"} {
		require.NoError(t, contracts.ValidateCommand(name), name)
	}
	err := contracts.ValidateCommand("not-a-command")
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7003, typed.Code)
}

func TestValidateExampleRejectsInvalidResult(t *testing.T) {
	cases := []string{
		`{"schema":"onemoreffmpeg.result/v1","ok":false,"command":"version","data":{"schema":"onemoreffmpeg.version/v1"}}`,
		`{"schema":"onemoreffmpeg.result/v1","ok":true,"command":"bogus","data":{"schema":"onemoreffmpeg.version/v1"}}`,
		`{"schema":"onemoreffmpeg.result/v1","ok":true,"command":"version","data":{"schema":"onemoreffmpeg.typo/v1"}}`,
	}
	for _, body := range cases {
		path := filepath.Join(t.TempDir(), "case.json")
		require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
		err := contracts.ValidateExample(path)
		typed, ok := apperrors.As(err)
		require.True(t, ok)
		require.Equal(t, apperrors.E7003, typed.Code)
	}
}

func TestValidateExampleRejectsIncompleteCapabilities(t *testing.T) {
	body := `{"schema":"onemoreffmpeg.result/v1","ok":true,"command":"capabilities","data":{"schema":"onemoreffmpeg.capabilities/v1"}}`
	path := filepath.Join(t.TempDir(), "case.json")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
	err := contracts.ValidateExample(path)
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7003, typed.Code)
}

func writeResultExample(t *testing.T, command string, data map[string]any) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"schema":  model.ResultSchema,
		"ok":      true,
		"command": command,
		"data":    data,
	})
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "case.json")
	require.NoError(t, os.WriteFile(path, body, 0o644))
	return path
}

func validRelease() map[string]any {
	return map[string]any{
		"schema":          model.ReleaseSchema,
		"provider":        "btbn",
		"repository":      "FFmpeg-Builds/FFmpeg-Builds",
		"channel":         "daily",
		"release_tag":     "autobuild-2026-11-11-12-39",
		"published_at":    "2026-11-11T12:39:00Z",
		"asset_name":      "ffmpeg-N-128790-g9bee1e603c-win64-gpl.zip",
		"asset_url":       "https://example.com/asset.zip",
		"asset_sha256":    strings.Repeat("a", 64),
		"variant":         "gpl",
		"linkage":         "static",
		"target":          "win64",
		"license_hint":    "gpl",
		"redistributable": true,
	}
}

func validArtifact() map[string]any {
	return map[string]any{
		"schema":        model.ArtifactSchema,
		"artifact_id":   "art-0123456789abcdef",
		"provider":      "btbn",
		"release_tag":   "autobuild-2026-11-11-12-39",
		"asset_name":    "ffmpeg.zip",
		"asset_sha256":  strings.Repeat("b", 64),
		"local_path":    "C:/data/downloads/ffmpeg.zip",
		"verified":      true,
		"downloaded_at": "2026-11-11T00:00:00Z",
	}
}

func TestValidateErrorExampleCountsRunes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "error.json")
	body, err := json.Marshal(map[string]any{
		"schema":  model.ErrorSchema,
		"ok":      false,
		"code":    "OMF-E7001",
		"message": strings.Repeat("中", 200),
		"details": map[string]any{},
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, body, 0o644))
	require.NoError(t, contracts.ValidateExample(path))

	tooLong, err := json.Marshal(map[string]any{
		"schema":  model.ErrorSchema,
		"ok":      false,
		"code":    "OMF-E7001",
		"message": strings.Repeat("中", 201),
		"details": map[string]any{},
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, tooLong, 0o644))
	err = contracts.ValidateExample(path)
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7003, typed.Code)
}

func TestValidateExampleRejectsInvalidError(t *testing.T) {
	cases := []string{
		`{"schema":"onemoreffmpeg.error/v1","ok":true,"code":"OMF-E7001","message":"bad","details":{}}`,
		`{"schema":"onemoreffmpeg.error/v1","ok":false,"code":"OMF-E9999","message":"bad","details":{}}`,
		`{"schema":"onemoreffmpeg.error/v1","ok":false,"code":"OMF-E7001","message":"bad"}`,
	}
	for _, body := range cases {
		path := filepath.Join(t.TempDir(), "case.json")
		require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
		err := contracts.ValidateExample(path)
		typed, ok := apperrors.As(err)
		require.True(t, ok)
		require.Equal(t, apperrors.E7003, typed.Code)
	}
}
