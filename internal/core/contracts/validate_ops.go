package contracts

import (
	"encoding/json/v2"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func validateVersionData(raw []byte) error {
	var data model.VersionData
	if err := json.Unmarshal(raw, &data); err != nil || data.Schema != model.VersionSchema || data.Name == "" || data.OS == "" || data.Arch == "" {
		return apperrors.New(apperrors.E7003, "version data is malformed")
	}
	return nil
}

func validateDetectData(raw []byte) error {
	var data model.DetectData
	if err := json.Unmarshal(raw, &data); err != nil || data.Schema != model.DetectSchema {
		return apperrors.New(apperrors.E7003, "detect data is malformed")
	}
	for _, key := range []string{"installations", "errors"} {
		if _, ok := rawField(raw, key); !ok {
			return apperrors.New(apperrors.E7003, "detect field is required").WithDetails(map[string]any{"field": key})
		}
	}
	return nil
}

func validateValidateData(raw []byte) error {
	var data model.ValidateData
	if err := json.Unmarshal(raw, &data); err != nil || data.Schema != model.ValidateSchema || data.Status == "" {
		return apperrors.New(apperrors.E7003, "validate data is malformed")
	}
	return validateWarnings(data.Warnings)
}

func validateEnvStatus(raw []byte) error {
	var data model.EnvStatusData
	if err := json.Unmarshal(raw, &data); err != nil || data.Schema != model.EnvStatusSchema || data.CurrentType == "" || data.Variables == nil {
		return apperrors.New(apperrors.E7003, "env status data is malformed")
	}
	return validateWarnings(data.Warnings)
}

func validateEnvSet(raw []byte) error {
	var data model.EnvSetData
	if err := json.Unmarshal(raw, &data); err != nil || data.Schema != model.EnvSetSchema {
		return apperrors.New(apperrors.E7003, "env set data is malformed")
	}
	if _, ok := rawField(raw, "dry_run"); !ok {
		return apperrors.New(apperrors.E7003, "env set dry_run is required")
	}
	if _, ok := rawField(raw, "operations"); !ok {
		return apperrors.New(apperrors.E7003, "env set operations are required")
	}
	return nil
}

func validateDoctorData(raw []byte) error {
	var data model.DoctorData
	if err := json.Unmarshal(raw, &data); err != nil || data.Schema != model.DoctorSchema {
		return apperrors.New(apperrors.E7003, "doctor data is malformed")
	}
	for _, key := range []string{"healthy", "checks", "journal_pending"} {
		if _, ok := rawField(raw, key); !ok {
			return apperrors.New(apperrors.E7003, "doctor field is required").WithDetails(map[string]any{"field": key})
		}
	}
	return validateWarnings(data.Warnings)
}

func validateUninstallData(raw []byte) error {
	var data model.UninstallData
	if err := json.Unmarshal(raw, &data); err != nil || data.Schema != model.UninstallSchema || data.RootDir == "" {
		return apperrors.New(apperrors.E7003, "uninstall data is malformed")
	}
	if _, ok := rawField(raw, "dry_run"); !ok {
		return apperrors.New(apperrors.E7003, "uninstall dry_run is required")
	}
	return nil
}

func validateJournalList(raw []byte) error {
	var data model.JournalListData
	if err := json.Unmarshal(raw, &data); err != nil || data.Schema != model.JournalListSchema {
		return apperrors.New(apperrors.E7003, "journal list is malformed")
	}
	for _, key := range []string{"records", "pending"} {
		if _, ok := rawField(raw, key); !ok {
			return apperrors.New(apperrors.E7003, "journal list field is required").WithDetails(map[string]any{"field": key})
		}
	}
	return nil
}

func validateJournalAction(raw []byte) error {
	var data model.JournalActionData
	if err := json.Unmarshal(raw, &data); err != nil || data.Schema != model.JournalActionSchema || data.JournalID == "" || data.Action == "" {
		return apperrors.New(apperrors.E7003, "journal action is malformed")
	}
	return nil
}

func validateInstall(raw []byte) error {
	var data model.InstallData
	if err := json.Unmarshal(raw, &data); err != nil {
		return apperrors.New(apperrors.E7003, "install data is malformed").WithCause(err.Error())
	}
	for field, value := range map[string]string{
		"installation_id": data.InstallationID,
		"root_dir":        data.RootDir,
		"provider":        data.Provider,
		"repository":      data.Repository,
		"release_tag":     data.ReleaseTag,
		"asset_sha256":    data.AssetSHA256,
		"license_hint":    data.LicenseHint,
	} {
		if value == "" {
			return apperrors.New(apperrors.E7003, "install field is required").WithDetails(map[string]any{"field": field})
		}
	}
	if !isAbsoluteLike(data.RootDir) {
		return apperrors.New(apperrors.E7003, "install root_dir must be absolute")
	}
	switch data.CurrentPointer {
	case model.CurrentJunction, model.CurrentSymlink, model.CurrentPointerFile, model.CurrentMissing:
	default:
		return apperrors.New(apperrors.E7003, "install current_pointer is invalid")
	}
	if !sha256Pattern.MatchString(data.AssetSHA256) {
		return apperrors.New(apperrors.E7003, "install asset_sha256 must be lowercase hex")
	}
	dryRun, found := rawField(raw, "dry_run")
	if !found {
		return apperrors.New(apperrors.E7003, "install dry_run is required")
	}
	isDryRun, isBool := dryRun.(bool)
	if !isBool {
		return apperrors.New(apperrors.E7003, "install dry_run must be a boolean")
	}
	// An applied install MUST name its transaction: a caller needs the id to
	// roll it back. A dry-run creates no journal, so the field is omitted.
	if !isDryRun && data.JournalID == "" {
		return apperrors.New(apperrors.E7003, "install journal_id is required when applied")
	}
	if !isDryRun {
		if !sha256Pattern.MatchString(data.Binaries.FFmpegSHA256) || !sha256Pattern.MatchString(data.Binaries.FFprobeSHA256) {
			return apperrors.New(apperrors.E7003, "install binary hashes must be lowercase hex")
		}
		if data.Binaries.FFplaySHA256 != "" && !sha256Pattern.MatchString(data.Binaries.FFplaySHA256) {
			return apperrors.New(apperrors.E7003, "install ffplay hash must be lowercase hex")
		}
	}
	switch data.LicenseHint {
	case "gpl", "lgpl", "nonfree", "custom":
	default:
		return apperrors.New(apperrors.E7003, "install license_hint is invalid")
	}
	if data.LicenseHint == "nonfree" && data.Redistributable {
		return apperrors.New(apperrors.E7003, "nonfree install must not be redistributable")
	}
	if _, ok := rawField(raw, "dry_run"); !ok {
		return apperrors.New(apperrors.E7003, "install dry_run is required")
	}
	return nil
}

func validateUpdateData(raw []byte) error {
	var data model.UpdateData
	if err := json.Unmarshal(raw, &data); err != nil || data.Schema != model.UpdateSchema {
		return apperrors.New(apperrors.E7003, "update data is malformed")
	}
	if data.CurrentVersion == "" {
		return apperrors.New(apperrors.E7003, "update current_version is required")
	}
	if data.Channel != "" && data.Channel != "stable" && data.Channel != "prerelease" {
		return apperrors.New(apperrors.E7003, "update channel must be stable or prerelease")
	}
	if _, ok := rawField(raw, "update_available"); !ok {
		return apperrors.New(apperrors.E7003, "update update_available is required")
	}
	if _, ok := rawField(raw, "applied"); !ok {
		return apperrors.New(apperrors.E7003, "update applied is required")
	}
	if data.UpdateAvailable && data.LatestVersion == "" {
		return apperrors.New(apperrors.E7003, "update latest_version is required when update_available is true")
	}
	if data.ReleaseURL != "" && !isHTTPS(data.ReleaseURL) {
		return apperrors.New(apperrors.E7003, "update release_url must be a valid URL without credentials")
	}
	if data.AssetName != "" && !safeAssetName(data.AssetName) {
		return apperrors.New(apperrors.E7003, "update asset_name must be a bare filename")
	}
	return nil
}

func validateUpgradeData(raw []byte) error {
	var data model.UpgradeData
	if err := json.Unmarshal(raw, &data); err != nil || data.Schema != model.UpgradeSchema {
		return apperrors.New(apperrors.E7003, "upgrade data is malformed")
	}
	for field, value := range map[string]string{
		"provider":          data.Provider,
		"previous_root_dir": data.PreviousRootDir,
		"new_root_dir":      data.NewRootDir,
		"new_release_tag":   data.NewReleaseTag,
		"new_asset_sha256":  data.NewAssetSHA256,
	} {
		if value == "" {
			return apperrors.New(apperrors.E7003, "upgrade field is required").WithDetails(map[string]any{"field": field})
		}
	}
	if !isAbsoluteLike(data.PreviousRootDir) || !isAbsoluteLike(data.NewRootDir) {
		return apperrors.New(apperrors.E7003, "upgrade root paths must be absolute")
	}
	switch data.CurrentPointer {
	case model.CurrentJunction, model.CurrentSymlink, model.CurrentPointerFile, model.CurrentMissing:
	default:
		return apperrors.New(apperrors.E7003, "upgrade current_pointer is invalid")
	}
	if !sha256Pattern.MatchString(data.NewAssetSHA256) {
		return apperrors.New(apperrors.E7003, "upgrade new_asset_sha256 must be lowercase hex")
	}
	if data.PreviousAssetSHA256 != "" && !sha256Pattern.MatchString(data.PreviousAssetSHA256) {
		return apperrors.New(apperrors.E7003, "upgrade previous_asset_sha256 must be lowercase hex")
	}
	if data.NewAssetName != "" && !safeAssetName(data.NewAssetName) {
		return apperrors.New(apperrors.E7003, "upgrade new_asset_name must be a bare filename")
	}
	for _, key := range []string{"update_available", "up_to_date", "save_old", "old_removed", "dry_run", "applied"} {
		if _, ok := rawField(raw, key); !ok {
			return apperrors.New(apperrors.E7003, "upgrade boolean field is required").WithDetails(map[string]any{"field": key})
		}
	}
	if data.Applied && data.JournalID == "" {
		return apperrors.New(apperrors.E7003, "upgrade journal_id is required when applied")
	}
	return nil
}
