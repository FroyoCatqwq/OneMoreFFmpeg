package model

// InstallBinaries lists the hashes recorded for an installed trio.
type InstallBinaries struct {
	FFmpegSHA256  string `json:"ffmpeg_sha256"`
	FFprobeSHA256 string `json:"ffprobe_sha256"`
	FFplaySHA256  string `json:"ffplay_sha256,omitempty"`
}

// InstallData is the data object of `install`.
type InstallData struct {
	Schema                string               `json:"schema"`
	InstallationID        string               `json:"installation_id"`
	RootDir               string               `json:"root_dir"`
	CurrentPointer        string               `json:"current_pointer"`
	Provider              string               `json:"provider"`
	Repository            string               `json:"repository"`
	Channel               string               `json:"channel,omitempty"`
	ReleaseTag            string               `json:"release_tag"`
	AssetSHA256           string               `json:"asset_sha256"`
	Binaries              InstallBinaries      `json:"binaries"`
	LicenseHint           string               `json:"license_hint"`
	Redistributable       bool                 `json:"redistributable"`
	LockPath              string               `json:"lock_path,omitempty"`
	JournalID             string               `json:"journal_id,omitempty"`
	DryRun                bool                 `json:"dry_run"`
	AlreadyInstalled      bool                 `json:"already_installed,omitempty"`
	RemovedOpposingTracks []string             `json:"removed_opposing_tracks,omitempty"`
	SystemOverwrite       *SystemOverwriteInfo `json:"system_overwrite,omitempty"`
}

// SystemOverwriteInfo describes the result (or dry-run preview) of replacing
// system-level ffmpeg/ffprobe/ffplay binaries under --overwrite-system-ffmpeg.
type SystemOverwriteInfo struct {
	TargetDir string   `json:"target_dir"`
	Replaced  []string `json:"replaced,omitempty"`
	BackedUp  []string `json:"backed_up,omitempty"`
	BackupDir string   `json:"backup_dir,omitempty"`
	JournalID string   `json:"journal_id,omitempty"`
	DryRun    bool     `json:"dry_run,omitempty"`
}

// UpgradeData is the data object of `upgrade`.
type UpgradeData struct {
	Schema                 string   `json:"schema"`
	Provider               string   `json:"provider"`
	Repository             string   `json:"repository,omitempty"`
	PreviousChannel        string   `json:"previous_channel,omitempty"`
	NewChannel             string   `json:"new_channel,omitempty"`
	TrackSwitched          bool     `json:"track_switched,omitempty"`
	PreviousInstallationID string   `json:"previous_installation_id,omitempty"`
	PreviousRootDir        string   `json:"previous_root_dir"`
	PreviousReleaseTag     string   `json:"previous_release_tag,omitempty"`
	PreviousAssetSHA256    string   `json:"previous_asset_sha256,omitempty"`
	NewInstallationID      string   `json:"new_installation_id,omitempty"`
	NewRootDir             string   `json:"new_root_dir"`
	NewReleaseTag          string   `json:"new_release_tag"`
	NewAssetName           string   `json:"new_asset_name,omitempty"`
	NewAssetSHA256         string   `json:"new_asset_sha256"`
	CurrentPointer         string   `json:"current_pointer"`
	UpdateAvailable        bool     `json:"update_available"`
	UpToDate               bool     `json:"up_to_date"`
	SaveOld                bool     `json:"save_old"`
	OldRemoved             bool     `json:"old_removed"`
	RemovedOpposingTracks  []string `json:"removed_opposing_tracks,omitempty"`
	DryRun                 bool     `json:"dry_run"`
	Applied                bool     `json:"applied"`
	JournalID              string   `json:"journal_id,omitempty"`
	InstallJournalID       string   `json:"install_journal_id,omitempty"`
	LockPath               string   `json:"lock_path,omitempty"`
}

// Current pointer kinds.
const (
	CurrentJunction    = "directory_junction"
	CurrentSymlink     = "symlink"
	CurrentPointerFile = "pointer_file"
	CurrentMissing     = "missing"
)
