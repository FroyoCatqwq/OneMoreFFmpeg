package contracts_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contracts"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/stretchr/testify/require"
)

func TestValidateReleaseAndArtifactExamples(t *testing.T) {
	require.NoError(t, contracts.ValidateExample(writeResultExample(t, "resolve", validRelease())))
	require.NoError(t, contracts.ValidateExample(writeResultExample(t, "download", validArtifact())))
}

func TestValidateReleaseLatestWithExplicitPin(t *testing.T) {
	data := validRelease()
	data["release_tag"] = "latest"
	data["release_id"] = "250311488"
	data["pinned_at"] = "2026-11-11T12:39:00Z"
	require.NoError(t, contracts.ValidateExample(writeResultExample(t, "resolve", data)))

	data = validRelease()
	data["release_tag"] = "latest"
	data["release_id"] = "250311488"
	data["pinned_at"] = "not-a-time"
	err := contracts.ValidateExample(writeResultExample(t, "resolve", data))
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7003, typed.Code)
}

func TestValidateExampleRejectsInvalidRelease(t *testing.T) {
	cases := []struct {
		mutate func(map[string]any)
		code   apperrors.Code
	}{
		{func(data map[string]any) { data["release_tag"] = "latest" }, apperrors.E3010},
		{func(data map[string]any) { data["asset_sha256"] = "short" }, apperrors.E7003},
		{func(data map[string]any) { data["asset_url"] = "https://user@example.com/asset.zip" }, apperrors.E7003},
		{func(data map[string]any) { data["channel"] = "beta" }, apperrors.E7003},
		{func(data map[string]any) { data["published_at"] = "yesterday" }, apperrors.E7003},
		{func(data map[string]any) { delete(data, "license_hint") }, apperrors.E7003},
		{func(data map[string]any) { data["linkage"] = "dynamic" }, apperrors.E7003},
		{func(data map[string]any) { data["target"] = "darwin-arm64" }, apperrors.E7003},
		{func(data map[string]any) {
			data["license_hint"] = "nonfree"
			data["redistributable"] = true
		}, apperrors.E7003},
		{func(data map[string]any) { data["checksums_url"] = "ftp://example.com/checksums.sha256" }, apperrors.E7003},
		{func(data map[string]any) { data["checksums_sha256"] = strings.Repeat("Z", 64) }, apperrors.E7003},
	}
	for index, testCase := range cases {
		data := validRelease()
		testCase.mutate(data)
		err := contracts.ValidateExample(writeResultExample(t, "resolve", data))
		typed, ok := apperrors.As(err)
		require.True(t, ok, index)
		require.Equal(t, testCase.code, typed.Code, index)
	}
}

func TestValidateExampleRejectsContractHoles(t *testing.T) {
	cases := []func(map[string]any){
		func(data map[string]any) { data["asset_name"] = "../evil.zip" },
		func(data map[string]any) {
			data["warnings"] = []any{map[string]any{"code": "OMF-W9999", "message": "x"}}
		},
		func(data map[string]any) { data["checksums_sha256"] = strings.Repeat("a", 64) }, // sha256 without url is invalid
	}
	for index, mutate := range cases {
		data := validRelease()
		mutate(data)
		err := contracts.ValidateExample(writeResultExample(t, "resolve", data))
		typed, ok := apperrors.As(err)
		require.True(t, ok, index)
		require.Equal(t, apperrors.E7003, typed.Code, index)
	}
}

func TestValidateExampleRejectsArtifactContractHoles(t *testing.T) {
	cases := []func(map[string]any){
		func(data map[string]any) { data["artifact_id"] = "whatever" },
		func(data map[string]any) { data["local_path"] = "relative/a.zip" },
		func(data map[string]any) {
			data["warnings"] = []any{map[string]any{"code": "OMF-W9999", "message": "x"}}
		},
	}
	for index, mutate := range cases {
		data := validArtifact()
		mutate(data)
		err := contracts.ValidateExample(writeResultExample(t, "download", data))
		typed, ok := apperrors.As(err)
		require.True(t, ok, index)
		require.Equal(t, apperrors.E7003, typed.Code, index)
	}
}

func TestValidateDataFieldsRejectsMalformedCapabilities(t *testing.T) {
	body, err := os.ReadFile(filepath.Join(repoRoot(t), "docs", "reference", "schemas", "examples", "capabilities.example.json"))
	require.NoError(t, err)
	var wrapper map[string]any
	require.NoError(t, json.Unmarshal(body, &wrapper))
	data := wrapper["data"].(map[string]any)
	require.NoError(t, contracts.ValidateDataFields(data))

	commands := data["commands"].(map[string]any)
	commands["extra"] = map[string]any{"ok": true}
	require.Error(t, contracts.ValidateDataFields(data))
	delete(commands, "extra")

	delete(data, "warnings")
	require.Error(t, contracts.ValidateDataFields(data))
}

func TestValidateExampleAcceptsUNCPath(t *testing.T) {
	data := validArtifact()
	data["local_path"] = `\\server\share\downloads\ffmpeg.zip`
	require.NoError(t, contracts.ValidateExample(writeResultExample(t, "download", data)))
}

func TestValidateExampleRejectsInvalidArtifact(t *testing.T) {
	cases := []func(map[string]any){
		func(data map[string]any) { data["verified"] = false },
		func(data map[string]any) { delete(data, "verified") },
		func(data map[string]any) { data["asset_sha256"] = "not-a-hash" },
		func(data map[string]any) { data["downloaded_at"] = "2026-11-11" },
		func(data map[string]any) { delete(data, "local_path") },
	}
	for index, mutate := range cases {
		data := validArtifact()
		mutate(data)
		err := contracts.ValidateExample(writeResultExample(t, "download", data))
		typed, ok := apperrors.As(err)
		require.True(t, ok, index)
		require.Equal(t, apperrors.E7003, typed.Code, index)
	}
}

func TestValidateExampleRejectsInvalidProviderData(t *testing.T) {
	// Empty providers is valid now (no built-ins); a missing/invalid field is not.
	malformed := map[string]any{"schema": model.ProviderListSchema, "providers": "not-an-array"}
	err := contracts.ValidateExample(writeResultExample(t, "provider.list", malformed))
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7003, typed.Code)

	incomplete := map[string]any{
		"schema": model.ProviderListSchema,
		"providers": []any{map[string]any{
			"id": "my-ffmpeg", "repository": "custom",
		}},
	}
	err = contracts.ValidateExample(writeResultExample(t, "provider.list", incomplete))
	typed, ok = apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7003, typed.Code)

	for _, added := range []map[string]any{
		{"schema": model.ProviderAddSchema, "id": "x", "url": "https://user@example.com/a.zip", "status": "added"},
		{"schema": model.ProviderAddSchema, "id": "x", "url": "https://example.com/a.zip", "status": "pending"},
		{"schema": model.ProviderAddSchema, "id": "x", "url": "https://example.com/a.zip", "status": "added", "sha256": "abc"},
	} {
		err = contracts.ValidateExample(writeResultExample(t, "provider.add", added))
		typed, ok = apperrors.As(err)
		require.True(t, ok, added)
		require.Equal(t, apperrors.E7003, typed.Code, added)
	}
}

func TestValidateCapabilitiesExampleWithCustomHelpTopic(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "docs", "reference", "schemas", "examples", "capabilities.example.json"))
	require.NoError(t, err)
	var obj map[string]any
	require.NoError(t, json.Unmarshal(raw, &obj))
	data, ok := obj["data"].(map[string]any)
	require.True(t, ok)

	commands := data["commands"].(map[string]any)
	commands["-h decoder=h264"] = commands["-h full"]
	delete(commands, "-h full")
	help := data["help"].(map[string]any)
	entry := help["full"].(map[string]any)
	entry["topic"] = "decoder=h264"
	help["decoder=h264"] = entry
	delete(help, "full")

	require.NoError(t, contracts.ValidateExample(writeResultExample(t, "capabilities", data)))
}
