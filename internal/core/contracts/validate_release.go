package contracts

import (
	"encoding/json/v2"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func validateRelease(raw []byte) error {
	var release model.Release
	if err := json.Unmarshal(raw, &release); err != nil {
		return apperrors.New(apperrors.E7003, "release is malformed").WithCause(err.Error())
	}
	for field, value := range map[string]string{
		"provider":     release.Provider,
		"repository":   release.Repository,
		"release_tag":  release.ReleaseTag,
		"published_at": release.PublishedAt,
		"asset_name":   release.AssetName,
		"asset_url":    release.AssetURL,
		"asset_sha256": release.AssetSHA256,
		"variant":      release.Variant,
		"linkage":      release.Linkage,
		"target":       release.Target,
		"license_hint": release.LicenseHint,
	} {
		if value == "" {
			return apperrors.New(apperrors.E7003, "release field is required").WithDetails(map[string]any{"field": field})
		}
	}
	switch release.Channel {
	case "daily", "stable":
	default:
		return apperrors.New(apperrors.E7003, "release channel must be daily or stable")
	}
	// D1: a floating `latest` tag is only acceptable when the record also
	// carries an immutable release id plus the published time and asset hash.
	if release.ReleaseTag == "latest" {
		if release.ReleaseID == "" || release.PublishedAt == "" || release.AssetSHA256 == "" {
			return apperrors.New(apperrors.E3010, "release_tag=latest requires release_id, published_at and asset_sha256")
		}
	}
	if release.PinnedAt != "" {
		if _, err := time.Parse(time.RFC3339, release.PinnedAt); err != nil {
			return apperrors.New(apperrors.E7003, "release pinned_at must be RFC 3339").WithCause(err.Error())
		}
	}
	if _, err := time.Parse(time.RFC3339, release.PublishedAt); err != nil {
		return apperrors.New(apperrors.E7003, "release published_at must be RFC 3339").WithCause(err.Error())
	}
	if !isHTTPS(release.AssetURL) {
		return apperrors.New(apperrors.E7003, "release asset_url must be http(s)")
	}
	if !sha256Pattern.MatchString(release.AssetSHA256) {
		return apperrors.New(apperrors.E7003, "release asset_sha256 must be lowercase hex")
	}
	if !safeAssetName(release.AssetName) {
		return apperrors.New(apperrors.E7003, "release asset_name must be a bare file name").WithDetails(map[string]any{"asset": release.AssetName})
	}
	if err := validateWarnings(release.Warnings); err != nil {
		return err
	}
	switch release.Linkage {
	case "static", "shared", "unknown":
	default:
		return apperrors.New(apperrors.E7003, "release linkage must be static, shared or unknown")
	}
	switch release.Target {
	case "win64", "linux64", "linuxarm64", "macos-arm64":
	default:
		return apperrors.New(apperrors.E7003, "release target must be win64, linux64, linuxarm64 or macos-arm64")
	}
	switch release.LicenseHint {
	case "gpl", "lgpl", "nonfree", "custom":
	default:
		return apperrors.New(apperrors.E7003, "release license_hint is invalid")
	}
	if release.LicenseHint == "nonfree" && release.Redistributable {
		return apperrors.New(apperrors.E7003, "nonfree release must not be redistributable")
	}
	if release.ChecksumsURL != "" && !isHTTPS(release.ChecksumsURL) {
		return apperrors.New(apperrors.E7003, "release checksums_url must be http(s)")
	}
	if release.ChecksumsSHA256 != "" && !sha256Pattern.MatchString(release.ChecksumsSHA256) {
		return apperrors.New(apperrors.E7003, "release checksums_sha256 must be lowercase hex")
	}
	// checksums_sha256 is an optional self-check of the checksums file; the
	// custom-URL convention explicitly does NOT self-check checksum.sha256, so
	// checksums_url may appear alone. The reverse (sha256 without URL) is invalid.
	if release.ChecksumsSHA256 != "" && release.ChecksumsURL == "" {
		return apperrors.New(apperrors.E7003, "release checksums_sha256 requires checksums_url")
	}
	for _, comp := range release.CompanionAssets {
		if comp.Name == "" || comp.AssetName == "" || comp.AssetURL == "" || comp.AssetSHA256 == "" {
			return apperrors.New(apperrors.E7003, "release companion_assets entry is incomplete")
		}
		if !safeAssetName(comp.AssetName) {
			return apperrors.New(apperrors.E7003, "release companion asset_name must be a bare file name").WithDetails(map[string]any{"asset": comp.AssetName})
		}
		if !isHTTPS(comp.AssetURL) {
			return apperrors.New(apperrors.E7003, "release companion asset_url must be http(s)")
		}
		if !sha256Pattern.MatchString(comp.AssetSHA256) {
			return apperrors.New(apperrors.E7003, "release companion asset_sha256 must be lowercase hex")
		}
		if comp.ChecksumsURL != "" && !isHTTPS(comp.ChecksumsURL) {
			return apperrors.New(apperrors.E7003, "release companion checksums_url must be http(s)")
		}
	}
	return nil
}

func validateArtifact(raw []byte, data map[string]any) error {
	var artifact model.Artifact
	if err := json.Unmarshal(raw, &artifact); err != nil {
		return apperrors.New(apperrors.E7003, "artifact is malformed").WithCause(err.Error())
	}
	for field, value := range map[string]string{
		"artifact_id":   artifact.ArtifactID,
		"provider":      artifact.Provider,
		"release_tag":   artifact.ReleaseTag,
		"asset_name":    artifact.AssetName,
		"asset_sha256":  artifact.AssetSHA256,
		"local_path":    artifact.LocalPath,
		"downloaded_at": artifact.DownloadedAt,
	} {
		if value == "" {
			return apperrors.New(apperrors.E7003, "artifact field is required").WithDetails(map[string]any{"field": field})
		}
	}
	if !sha256Pattern.MatchString(artifact.AssetSHA256) {
		return apperrors.New(apperrors.E7003, "artifact asset_sha256 must be lowercase hex")
	}
	if !artifactIDPattern.MatchString(artifact.ArtifactID) {
		return apperrors.New(apperrors.E7003, "artifact_id must be art- plus 16 lowercase hex")
	}
	if !safeAssetName(artifact.AssetName) {
		return apperrors.New(apperrors.E7003, "artifact asset_name must be a bare file name")
	}
	if !isAbsoluteLike(artifact.LocalPath) {
		return apperrors.New(apperrors.E7003, "artifact local_path must be absolute")
	}
	for name, compPath := range artifact.CompanionPaths {
		if name == "" || !isAbsoluteLike(compPath) {
			return apperrors.New(apperrors.E7003, "artifact companion_paths entries must have non-empty names and absolute paths")
		}
	}
	if err := validateWarnings(artifact.Warnings); err != nil {
		return err
	}
	if _, err := time.Parse(time.RFC3339, artifact.DownloadedAt); err != nil {
		return apperrors.New(apperrors.E7003, "artifact downloaded_at must be RFC 3339").WithCause(err.Error())
	}
	if _, ok := data["verified"].(bool); !ok {
		return apperrors.New(apperrors.E7003, "artifact verified must be a boolean")
	}
	if !artifact.Verified {
		return apperrors.New(apperrors.E7003, "artifact verified must be true")
	}
	return nil
}
