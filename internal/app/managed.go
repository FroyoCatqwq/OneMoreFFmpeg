package app

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/detect"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/install"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

// ManagedInstallation describes one installation stored under <data-root>/apps
// together with both its install.json installation_id and its detect fingerprint id.
type ManagedInstallation struct {
	RootDir        string
	InstallationID string
	DetectID       string
	AltDetectIDs   []string
	Provider       string
	Repository     string
	Channel        string
	ReleaseTag     string
	AssetName      string
	AssetSHA256    string
	LicenseHint    string
	Variant        string
	Linkage        string
	Target         string
	InstalledAt    string
	IsCurrent      bool
}

// MatchesID reports whether id matches either the install.json installation_id
// or any detect fingerprint ID associated with this managed installation.
func (m ManagedInstallation) MatchesID(id string) bool {
	id = strings.TrimSpace(id)
	if id == "" {
		return false
	}
	if m.InstallationID == id || m.DetectID == id {
		return true
	}
	return slices.Contains(m.AltDetectIDs, id)
}

// Summary returns a compact map suitable for structured error details.
func (m ManagedInstallation) Summary() map[string]any {
	out := map[string]any{
		"root_dir": m.RootDir,
		"current":  m.IsCurrent,
	}
	if m.InstallationID != "" {
		out["installation_id"] = m.InstallationID
	}
	if m.DetectID != "" {
		out["detect_id"] = m.DetectID
	}
	if m.Provider != "" {
		out["provider"] = m.Provider
	}
	if ch := m.EffectiveChannel(); ch != "" {
		out["channel"] = ch
	}
	if m.ReleaseTag != "" {
		out["release_tag"] = m.ReleaseTag
	}
	return out
}

// EffectiveChannel returns the explicit or inferred release track ("daily" or "stable").
func (m ManagedInstallation) EffectiveChannel() string {
	if ch := strings.ToLower(strings.TrimSpace(m.Channel)); ch != "" {
		return NormalizeTrack(ch)
	}
	if stableTagPattern.MatchString(strings.TrimSpace(m.ReleaseTag)) {
		return "stable"
	}
	if stableAssetPattern.MatchString(strings.ToLower(m.AssetName)) {
		return "stable"
	}
	return "daily"
}

// EffectiveVariant returns the explicit or inferred release variant (gpl/lgpl/nonfree).
func (m ManagedInstallation) EffectiveVariant() string {
	if v := strings.ToLower(strings.TrimSpace(m.Variant)); v != "" {
		return v
	}
	if h := strings.ToLower(strings.TrimSpace(m.LicenseHint)); h == "gpl" || h == "lgpl" || h == "nonfree" {
		return h
	}
	lower := strings.ToLower(m.AssetName)
	switch {
	case strings.Contains(lower, "-nonfree"):
		return "nonfree"
	case strings.Contains(lower, "-lgpl"):
		return "lgpl"
	default:
		return "gpl"
	}
}

// EffectiveLinkage returns the explicit or inferred linkage (static/shared).
func (m ManagedInstallation) EffectiveLinkage() string {
	if l := strings.ToLower(strings.TrimSpace(m.Linkage)); l != "" {
		return l
	}
	if strings.Contains(strings.ToLower(m.AssetName), "-shared") {
		return "shared"
	}
	return "static"
}

// EffectiveTarget returns the explicit or inferred target platform.
func (m ManagedInstallation) EffectiveTarget() string {
	if t := strings.ToLower(strings.TrimSpace(m.Target)); t != "" {
		return t
	}
	lower := strings.ToLower(m.AssetName)
	switch {
	case strings.Contains(lower, "win64"):
		return "win64"
	case strings.Contains(lower, "linuxarm64"):
		return "linuxarm64"
	case strings.Contains(lower, "linux64"):
		return "linux64"
	case strings.Contains(lower, "macos-arm64") || strings.Contains(lower, "darwin-arm64"):
		return "macos-arm64"
	default:
		return ""
	}
}

type installManifestJSON struct {
	Schema         string            `json:"schema"`
	InstalledAt    string            `json:"installed_at"`
	AssetName      string            `json:"asset_name"`
	Channel        string            `json:"channel"`
	Variant        string            `json:"variant"`
	Linkage        string            `json:"linkage"`
	Target         string            `json:"target"`
	InstallationID string            `json:"installation_id"`
	Installation   model.InstallData `json:"installation"`
}

// ListManagedInstallations scans <data-root>/apps for directories containing
// install.json and returns them sorted with the active current install first.
func ListManagedInstallations(dataRoot string) ([]ManagedInstallation, error) {
	appsRoot := filepath.Join(dataRoot, "apps")
	rootFS, err := os.OpenRoot(appsRoot)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, apperrors.New(apperrors.E5009, "managed installations cannot be scanned").WithCause(err.Error())
	}
	defer func() { _ = rootFS.Close() }()

	_, currentTarget := install.InspectCurrent(dataRoot)

	var list []ManagedInstallation
	walkErr := fs.WalkDir(rootFS.FS(), ".", func(relPath string, entry fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if entry.IsDir() || entry.Name() != "install.json" {
			return nil
		}
		raw, readErr := rootFS.ReadFile(filepath.FromSlash(relPath))
		if readErr != nil {
			return nil
		}
		rootDir := filepath.Clean(filepath.Join(appsRoot, filepath.Dir(filepath.FromSlash(relPath))))
		item := buildManagedInstallation(rootDir, raw, currentTarget)
		list = append(list, item)
		return nil
	})
	if walkErr != nil {
		return nil, apperrors.New(apperrors.E5009, "managed installations cannot be scanned").WithCause(walkErr.Error())
	}

	slices.SortFunc(list, func(a, b ManagedInstallation) int {
		if a.IsCurrent != b.IsCurrent {
			if a.IsCurrent {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.RootDir, b.RootDir)
	})
	return list, nil
}

// InspectManagedInstallation reads install.json for a single managed root.
func InspectManagedInstallation(dataRoot, rootDir string) (ManagedInstallation, bool) {
	// #nosec G304 -- reads install.json metadata under managed data-root directory
	raw, err := os.ReadFile(filepath.Join(rootDir, "install.json"))
	if err != nil {
		return ManagedInstallation{}, false
	}
	_, currentTarget := install.InspectCurrent(dataRoot)
	return buildManagedInstallation(filepath.Clean(rootDir), raw, currentTarget), true
}

func buildManagedInstallation(rootDir string, raw []byte, currentTarget string) ManagedInstallation {
	var meta installManifestJSON
	_ = json.Unmarshal(raw, &meta)

	instID := cmp.Or(strings.TrimSpace(meta.Installation.InstallationID), strings.TrimSpace(meta.InstallationID))
	hashes := map[string]string{}
	if h := strings.TrimSpace(meta.Installation.Binaries.FFmpegSHA256); h != "" {
		hashes["ffmpeg"] = h
	}
	if h := strings.TrimSpace(meta.Installation.Binaries.FFprobeSHA256); h != "" {
		hashes["ffprobe"] = h
	}
	if h := strings.TrimSpace(meta.Installation.Binaries.FFplaySHA256); h != "" {
		hashes["ffplay"] = h
	}

	binDir := filepath.Join(rootDir, "bin")
	hasBinDir := false
	if fi, err := os.Stat(binDir); err == nil && fi.IsDir() {
		hasBinDir = true
	}

	// If install.json did not record binary hashes (e.g. legacy or minimal record),
	// hash the actual binaries on disk so detect IDs still resolve accurately.
	if len(hashes) == 0 {
		probeDir := rootDir
		if hasBinDir {
			probeDir = binDir
		}
		for _, name := range []string{"ffmpeg", "ffprobe", "ffplay"} {
			if p := ffexec.FindBinary(probeDir, name); p != "" {
				if sum, err := hashFileForManaged(p); err == nil && sum != "" {
					hashes[name] = sum
				}
			}
		}
	}

	var detectID string
	var altIDs []string
	addID := func(candidate string) {
		if candidate == "" {
			return
		}
		if detectID == "" {
			detectID = candidate
			return
		}
		if candidate != detectID && !slices.Contains(altIDs, candidate) {
			altIDs = append(altIDs, candidate)
		}
	}
	if len(hashes) > 0 {
		if hasBinDir {
			addID(detect.InstallationIDFor(binDir, hashes))
		}
		addID(detect.InstallationIDFor(rootDir, hashes))
		if metaRoot := strings.TrimSpace(meta.Installation.RootDir); metaRoot != "" && !samePath(metaRoot, rootDir) {
			addID(detect.InstallationIDFor(filepath.Join(metaRoot, "bin"), hashes))
			addID(detect.InstallationIDFor(metaRoot, hashes))
		}
	}

	return ManagedInstallation{
		RootDir:        rootDir,
		InstallationID: instID,
		DetectID:       detectID,
		AltDetectIDs:   altIDs,
		Provider:       strings.TrimSpace(meta.Installation.Provider),
		Repository:     strings.TrimSpace(meta.Installation.Repository),
		Channel:        cmp.Or(strings.TrimSpace(meta.Installation.Channel), strings.TrimSpace(meta.Channel)),
		ReleaseTag:     strings.TrimSpace(meta.Installation.ReleaseTag),
		AssetName:      strings.TrimSpace(meta.AssetName),
		AssetSHA256:    strings.ToLower(strings.TrimSpace(meta.Installation.AssetSHA256)),
		LicenseHint:    strings.TrimSpace(meta.Installation.LicenseHint),
		Variant:        strings.TrimSpace(meta.Variant),
		Linkage:        strings.TrimSpace(meta.Linkage),
		Target:         strings.TrimSpace(meta.Target),
		InstalledAt:    strings.TrimSpace(meta.InstalledAt),
		IsCurrent:      currentTarget != "" && samePath(currentTarget, rootDir),
	}
}

func hashFileForManaged(path string) (string, error) {
	// #nosec G304 -- opens managed ffmpeg binary path for SHA-256 verification
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	sum, _, err := checksum.StreamSHA256(context.Background(), f)
	return sum, err
}

func managedSummaries(list []ManagedInstallation) []map[string]any {
	if len(list) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(list))
	for _, item := range list {
		out = append(out, item.Summary())
	}
	return out
}

// pruneEmptyAppsParents removes now-empty <tag> / <provider> directories
// strictly inside <data-root>/apps without ever removing appsRoot itself.
func pruneEmptyAppsParents(appsRoot, removedRoot string) {
	appsClean := filepath.Clean(appsRoot)
	cur := filepath.Dir(filepath.Clean(removedRoot))
	for cur != "" && cur != appsClean && platform.LexicallyInside(appsClean, cur) {
		entries, err := os.ReadDir(cur)
		if err != nil || len(entries) > 0 {
			return
		}
		if err := os.Remove(cur); err != nil {
			return
		}
		next := filepath.Dir(cur)
		if next == cur {
			return
		}
		cur = next
	}
}

// detectInstallationByID performs a fast no-validate detect pass to recognize
// unmanaged (or drifted) installations by their detect installation_id.
func detectInstallationByID(id string) (model.Installation, bool) {
	opts := detect.DefaultOptions()
	opts.NoValidate = true
	res, err := detect.New().Detect(context.Background(), opts)
	if err != nil {
		return model.Installation{}, false
	}
	for _, inst := range res.Installations {
		if inst.ID == id {
			return inst, true
		}
	}
	return model.Installation{}, false
}
