package martinriedl

import (
	"cmp"
	"runtime"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/provider/martinriedl/parser"
)

// Request selects one build from ffmpeg.martin-riedl.de.
type Request struct {
	Target       string // "" => host platform (macos-arm64|linux64|linuxarm64)
	Channel      string // "" | daily | stable
	Variant      string // "" | gpl | nonfree (linux builds are always nonfree)
	Linkage      string // "" | static
	Line         string // "" | master | stable | explicit version (e.g. 9.1 / n9.1)
	AllowNonfree bool
}

func defaultTarget() (string, error) {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64":
		return "macos-arm64", nil
	case "linux/amd64":
		return "linux64", nil
	case "linux/arm64":
		return "linuxarm64", nil
	default:
		return "", apperrors.New(apperrors.E3003,
			"martin-riedl provider supports macos-arm64, linux64, and linuxarm64 only").
			WithDetails(map[string]any{"os": runtime.GOOS, "arch": runtime.GOARCH})
	}
}

func targetToUpstream(target string) (canonical, upOS, upArch string, err error) {
	switch strings.ToLower(strings.TrimSpace(target)) {
	case "macos-arm64", "darwin-arm64", "darwinarm64", "macosarm64":
		return "macos-arm64", "macos", "arm64", nil
	case "linux64", "linux-amd64":
		return "linux64", "linux", "amd64", nil
	case "linuxarm64", "linux-arm64":
		return "linuxarm64", "linux", "arm64", nil
	default:
		return "", "", "", apperrors.New(apperrors.E3003,
			"martin-riedl provider supports macos-arm64, linux64, and linuxarm64 only").
			WithDetails(map[string]any{"target": target})
	}
}

// Normalize validates and normalizes a martin-riedl resolution request.
func (r Request) Normalize() (Request, string, string, error) {
	target := strings.TrimSpace(r.Target)
	if target == "" {
		def, err := defaultTarget()
		if err != nil {
			return Request{}, "", "", err
		}
		target = def
	}
	canonical, upOS, upArch, err := targetToUpstream(target)
	if err != nil {
		return Request{}, "", "", err
	}
	r.Target = canonical

	r.Line = strings.TrimSpace(r.Line)
	ch := strings.ToLower(strings.TrimSpace(r.Channel))
	switch ch {
	case "snapshot":
		ch = "daily"
	case "release":
		ch = "stable"
	case "":
		if strings.EqualFold(r.Line, "stable") || parser.IsStableVersionLine(r.Line) {
			ch = "stable"
		} else {
			ch = "daily"
		}
	case "daily", "stable":
	default:
		return Request{}, "", "", apperrors.New(apperrors.E3004, "unsupported release track; use daily or stable").
			WithDetails(map[string]any{"channel": r.Channel})
	}
	r.Channel = ch

	if r.Channel == "daily" && (strings.EqualFold(r.Line, "stable") || parser.IsStableVersionLine(r.Line)) {
		return Request{}, "", "", apperrors.New(apperrors.E7001,
			"stable release line cannot be combined with --track daily").
			WithDetails(map[string]any{"channel": r.Channel, "release_line": r.Line})
	}
	if r.Channel == "stable" && strings.EqualFold(r.Line, "master") {
		return Request{}, "", "", apperrors.New(apperrors.E7001,
			"master release line cannot be combined with --track stable").
			WithDetails(map[string]any{"channel": r.Channel, "release_line": r.Line})
	}

	r.Linkage = cmp.Or(strings.ToLower(strings.TrimSpace(r.Linkage)), "static")
	if r.Linkage != "static" {
		return Request{}, "", "", apperrors.New(apperrors.E3003,
			"martin-riedl provider publishes static binaries only").
			WithDetails(map[string]any{"linkage": r.Linkage})
	}

	r.Variant = strings.ToLower(strings.TrimSpace(r.Variant))
	switch r.Variant {
	case "", "gpl", "nonfree":
	case "lgpl":
		return Request{}, "", "", apperrors.New(apperrors.E3003,
			"martin-riedl provider does not publish LGPL builds").
			WithDetails(map[string]any{"variant": r.Variant})
	default:
		return Request{}, "", "", apperrors.New(apperrors.E7001, "unsupported variant").
			WithDetails(map[string]any{"variant": r.Variant})
	}
	return r, upOS, upArch, nil
}
