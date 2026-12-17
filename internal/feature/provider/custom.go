package provider

import (
	"net/url"
	"path"
	"regexp"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/archive"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
)

// CustomSchema is the on-disk schema of <data-root>/providers.toml.
const CustomSchema = "onemoreffmpeg.providers/v1"

var (
	customIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	licenseHints    = map[string]bool{"gpl": true, "lgpl": true, "nonfree": true, "custom": true}
)

// Custom is one user-registered provider. Mode "direct" (default) pins a
// single archive URL + SHA-256. Mode "directory" stores a base URL whose
// artifacts follow the custom-URL naming convention (plain static hosting).
type Custom struct {
	ID           string `toml:"id" json:"id"`
	URL          string `toml:"url" json:"url"`
	SHA256       string `toml:"sha256,omitempty" json:"sha256,omitempty"`
	ChecksumsURL string `toml:"checksums_url,omitempty" json:"checksums_url,omitempty"`
	LicenseHint  string `toml:"license_hint,omitempty" json:"license_hint,omitempty"`
	Mode         string `toml:"mode,omitempty" json:"mode,omitempty"` // direct | directory
	Name         string `toml:"name,omitempty" json:"name,omitempty"` // software name in file names (e.g. ffmpeg)
}

// AddCustom appends one entry; duplicate ids are rejected so `provider add`
// never silently overwrites an existing pin.
func AddCustom(entries []Custom, entry Custom) ([]Custom, error) {
	entry = normalizeCustom(entry)
	if err := validateCustom(entry, entries); err != nil {
		return nil, err
	}
	updated := make([]Custom, 0, len(entries)+1)
	updated = append(updated, entries...)
	updated = append(updated, entry)
	return updated, nil
}

// FindCustom returns the registered custom provider with the given id.
func FindCustom(entries []Custom, id string) (Custom, bool) {
	wanted := strings.ToLower(strings.TrimSpace(id))
	for _, entry := range entries {
		if strings.EqualFold(entry.ID, wanted) {
			return entry, true
		}
	}
	return Custom{}, false
}

// CustomSummary exposes a conservative summary for `provider list`.
func CustomSummary(entry Custom) model.ProviderSummary {
	return model.ProviderSummary{
		ID:              entry.ID,
		Repository:      "custom",
		Channels:        []string{"daily"},
		Variants:        []string{"gpl", "lgpl", "nonfree"},
		Linkages:        []string{"static", "shared"},
		Redistributable: false,
	}
}

func normalizeCustom(entry Custom) Custom {
	entry.ID = strings.ToLower(strings.TrimSpace(entry.ID))
	entry.URL = strings.TrimSpace(entry.URL)
	entry.SHA256 = strings.ToLower(strings.TrimSpace(entry.SHA256))
	entry.ChecksumsURL = strings.TrimSpace(entry.ChecksumsURL)
	entry.LicenseHint = strings.ToLower(strings.TrimSpace(entry.LicenseHint))
	entry.Mode = strings.ToLower(strings.TrimSpace(entry.Mode))
	entry.Name = strings.ToLower(strings.TrimSpace(entry.Name))
	return entry
}

func validateCustom(entry Custom, existing []Custom) error {
	id := entry.ID
	if !customIDPattern.MatchString(id) {
		return apperrors.New(apperrors.E7005, "provider id is invalid").WithDetails(map[string]any{"id": entry.ID})
	}
	if id == IDCustom || id == "official" || id == "martin-riedl" {
		return apperrors.New(apperrors.E7005, "provider id is reserved").WithDetails(map[string]any{"id": id})
	}
	for _, current := range existing {
		if current.ID == id {
			return apperrors.New(apperrors.E7005, "provider id already exists").WithDetails(map[string]any{"id": id})
		}
	}
	if !netpolicy.IsCustomURL(entry.URL) {
		return apperrors.New(apperrors.E3008, "custom provider url must be http(s)").WithDetails(map[string]any{"url": entry.URL})
	}
	mode := entry.Mode
	if mode == "" {
		mode = "direct"
	}
	switch mode {
	case "directory":
		if entry.Name == "" {
			return apperrors.New(apperrors.E7005, "directory provider requires --name").WithDetails(map[string]any{"id": id})
		}
		if !customIDPattern.MatchString(entry.Name) {
			return apperrors.New(apperrors.E7005, "directory provider name is invalid").WithDetails(map[string]any{"id": id, "name": entry.Name})
		}
		if hasArchiveExtension(assetNameFromURL(entry.URL)) {
			return apperrors.New(apperrors.E3008, "directory provider url must not point to an archive").WithDetails(map[string]any{"url": entry.URL})
		}
	case "direct":
		if !checksum.IsLowerHex64(entry.SHA256) {
			return apperrors.New(apperrors.E3009, "custom provider requires a sha256 pin").WithDetails(map[string]any{"id": id})
		}
		if name := assetNameFromURL(entry.URL); name == "" {
			return apperrors.New(apperrors.E3008, "custom provider url has no usable file name").WithDetails(map[string]any{"url": entry.URL})
		} else if !hasArchiveExtension(name) {
			return apperrors.New(apperrors.E3008, "custom provider url must point to a zip/tar.xz/tar.gz/tar.zst archive").WithDetails(map[string]any{"url": entry.URL})
		}
	default:
		return apperrors.New(apperrors.E7005, "provider mode must be direct or directory")
	}
	if entry.ChecksumsURL != "" && !netpolicy.IsCustomURL(entry.ChecksumsURL) {
		return apperrors.New(apperrors.E3008, "custom checksums url must be http(s)").WithDetails(map[string]any{"url": entry.ChecksumsURL})
	}
	if entry.LicenseHint != "" && !licenseHints[entry.LicenseHint] {
		return apperrors.New(apperrors.E7005, "custom license_hint is invalid").WithDetails(map[string]any{"license_hint": entry.LicenseHint})
	}
	return nil
}

// assetNameFromURL returns the safe file name of a direct asset URL, or "".
func assetNameFromURL(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" {
		return ""
	}
	name := path.Base(parsed.Path)
	switch name {
	case "", ".", "/", "..", "\\":
		return ""
	}
	if strings.ContainsAny(name, "/\\") {
		return ""
	}
	return name
}

func hasArchiveExtension(name string) bool {
	return archive.FormatFor(name) != ""
}
