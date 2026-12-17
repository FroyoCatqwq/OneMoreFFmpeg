package app

import (
	"fmt"
	"runtime"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/provider/martinriedl"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/provider/official"
)

// HostInstallTarget returns the canonical FFmpeg target token executable on
// the current host platform.
func HostInstallTarget() (string, error) {
	return HostInstallTargetFor(runtime.GOOS, runtime.GOARCH)
}

// HostInstallTargetFor returns the canonical FFmpeg target token executable on
// the given GOOS/GOARCH pair.
func HostInstallTargetFor(goos, goarch string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(goos)) + "/" + strings.ToLower(strings.TrimSpace(goarch)) {
	case "windows/amd64":
		return "win64", nil
	case "linux/amd64":
		return "linux64", nil
	case "linux/arm64":
		return "linuxarm64", nil
	case "darwin/arm64":
		return "macos-arm64", nil
	default:
		return "", apperrors.New(apperrors.E3003,
			fmt.Sprintf("host platform %s/%s is not a supported install target", goos, goarch)).
			WithDetails(map[string]any{"host_os": goos, "host_arch": goarch})
	}
}

// NormalizeTargetToken canonicalizes accepted platform target aliases.
func NormalizeTargetToken(target string) string {
	switch strings.ToLower(strings.TrimSpace(target)) {
	case "win64", "windows-amd64", "windows64", "win-amd64":
		return "win64"
	case "linux64", "linux-amd64":
		return "linux64"
	case "linuxarm64", "linux-arm64":
		return "linuxarm64"
	case "macos-arm64", "darwin-arm64", "darwinarm64", "macosarm64":
		return "macos-arm64"
	default:
		return strings.ToLower(strings.TrimSpace(target))
	}
}

// ValidateHostInstallTarget verifies that target (when non-empty) matches the
// current host OS/architecture so install/one-install/upgrade cannot download
// or install binaries built for another platform.
func ValidateHostInstallTarget(target string) error {
	return ValidateHostInstallTargetFor(runtime.GOOS, runtime.GOARCH, target)
}

// ValidateHostInstallTargetFor verifies that target (when non-empty) matches
// the specified GOOS/GOARCH host platform.
func ValidateHostInstallTargetFor(goos, goarch, target string) error {
	raw := strings.TrimSpace(target)
	if raw == "" {
		return nil
	}
	expected, err := HostInstallTargetFor(goos, goarch)
	if err != nil {
		return err
	}
	norm := NormalizeTargetToken(raw)
	if norm != expected {
		displayTarget := raw
		if len(displayTarget) > 32 {
			displayTarget = displayTarget[:32] + "..."
		}
		return apperrors.New(apperrors.E3003,
			fmt.Sprintf("target %q cannot be installed on %s/%s (expected %q); use `resolve` or `download` for cross-platform archives",
				displayTarget, goos, goarch, expected)).
			WithDetails(map[string]any{
				"target":            raw,
				"normalized_target": norm,
				"expected_target":   expected,
				"host_os":           goos,
				"host_arch":         goarch,
			})
	}
	return nil
}

// ValidateHostProvider verifies that a built-in provider supports the current
// host platform before online resolution or installation. Custom providers are
// always permitted here and validated during resolution.
func ValidateHostProvider(providerID string) error {
	return ValidateHostProviderFor(runtime.GOOS, runtime.GOARCH, providerID)
}

// ValidateHostProviderFor verifies that a built-in provider supports goos/goarch.
func ValidateHostProviderFor(goos, goarch, providerID string) error {
	id := strings.ToLower(strings.TrimSpace(providerID))
	if id == "" {
		return nil
	}
	expected, err := HostInstallTargetFor(goos, goarch)
	if err != nil {
		return err
	}
	switch id {
	case official.ProviderID:
		if expected == "macos-arm64" {
			return apperrors.New(apperrors.E3003,
				"official provider does not publish macOS binaries; use --provider martin-riedl or register a custom provider").
				WithDetails(map[string]any{
					"provider":        id,
					"expected_target": expected,
					"host_os":         goos,
					"host_arch":       goarch,
				})
		}
	case martinriedl.ProviderID:
		if expected == "win64" {
			return apperrors.New(apperrors.E3003,
				"martin-riedl provider does not publish Windows binaries; use --provider official on Windows").
				WithDetails(map[string]any{
					"provider":        id,
					"expected_target": expected,
					"host_os":         goos,
					"host_arch":       goarch,
				})
		}
	}
	return nil
}
