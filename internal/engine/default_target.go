package engine

import (
	"os"
	"runtime"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	appenv "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/env"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

// DefaultTarget configures a server-level fallback FFmpeg installation target
// used by `serve` and `mcp serve` when an individual request does not specify
// installation_id, dir, or ffmpeg.
//
// At most one selector may be set: InstallationID, Dir, FFmpegPath, or FromEnv.
type DefaultTarget struct {
	InstallationID string
	Dir            string
	FFmpegPath     string
	FromEnv        bool
}

// Normalize returns a copy with leading/trailing whitespace trimmed.
func (d DefaultTarget) Normalize() DefaultTarget {
	return DefaultTarget{
		InstallationID: strings.TrimSpace(d.InstallationID),
		Dir:            strings.TrimSpace(d.Dir),
		FFmpegPath:     strings.TrimSpace(d.FFmpegPath),
		FromEnv:        d.FromEnv,
	}
}

// IsZero reports whether no default target option is configured.
func (d DefaultTarget) IsZero() bool {
	n := d.Normalize()
	return n.InstallationID == "" && n.Dir == "" && n.FFmpegPath == "" && !n.FromEnv
}

// Kind returns a path-free classification of the configured default target:
// "installation_id", "dir", "ffmpeg", "from_env", or "".
func (d DefaultTarget) Kind() string {
	n := d.Normalize()
	switch {
	case n.InstallationID != "":
		return "installation_id"
	case n.Dir != "":
		return "dir"
	case n.FFmpegPath != "":
		return "ffmpeg"
	case n.FromEnv:
		return "from_env"
	default:
		return ""
	}
}

// Validate checks mutual exclusion and rejects control characters.
func (d DefaultTarget) Validate() error {
	n := d.Normalize()
	for _, pair := range [][2]string{
		{"default_installation_id", n.InstallationID},
		{"default_dir", n.Dir},
		{"default_ffmpeg", n.FFmpegPath},
	} {
		if hasControlChar(pair[1]) {
			return apperrors.New(apperrors.E1001, pair[0]+" contains disallowed control characters")
		}
	}
	count := 0
	if n.InstallationID != "" {
		count++
	}
	if n.Dir != "" {
		count++
	}
	if n.FFmpegPath != "" {
		count++
	}
	if n.FromEnv {
		count++
	}
	if count > 1 {
		return apperrors.New(apperrors.E7001,
			"use at most one of --default-installation-id, --default-dir, --default-ffmpeg, or --default-from-env")
	}
	return nil
}

// ApplyTo populates TargetSpec from this DefaultTarget when spec has no explicit
// per-request selector (InstallationID, Dir, or FFmpegPath). Explicit per-request
// selectors always take precedence.
func (d DefaultTarget) ApplyTo(spec TargetSpec, dataRoot string, environ []string) TargetSpec {
	if strings.TrimSpace(spec.InstallationID) != "" ||
		strings.TrimSpace(spec.Dir) != "" ||
		strings.TrimSpace(spec.FFmpegPath) != "" {
		return spec
	}
	n := d.Normalize()
	switch {
	case n.InstallationID != "":
		spec.InstallationID = n.InstallationID
	case n.Dir != "":
		spec.Dir = n.Dir
	case n.FFmpegPath != "":
		spec.FFmpegPath = n.FFmpegPath
	case n.FromEnv:
		envSpec := resolveDefaultTargetFromEnv(dataRoot, environ)
		spec.InstallationID = envSpec.InstallationID
		spec.Dir = envSpec.Dir
		spec.FFmpegPath = envSpec.FFmpegPath
	}
	return spec
}

// ResolveCLIArgs returns CLI target selector flags for the resolved default
// target (or nil when no default target applies).
func (d DefaultTarget) ResolveCLIArgs(dataRoot string, environ []string) []string {
	spec := d.ApplyTo(TargetSpec{}, dataRoot, environ)
	switch {
	case spec.InstallationID != "":
		return []string{"--installation-id", spec.InstallationID}
	case spec.Dir != "":
		return []string{"--dir", spec.Dir}
	case spec.FFmpegPath != "":
		return []string{"--ffmpeg", spec.FFmpegPath}
	default:
		return nil
	}
}

func resolveDefaultTargetFromEnv(dataRoot string, environ []string) TargetSpec {
	if environ == nil {
		environ = os.Environ()
	}
	isolatedRaw := lookupEnvFromSlice(environ, "OMF_ISOLATED")
	isolated := isolatedRaw == "1" || strings.EqualFold(isolatedRaw, "true")
	if !isolated {
		if dir := lookupEnvFromSlice(environ, "ONE_MORE_FFMPEG_DIR"); dir != "" {
			return TargetSpec{Dir: dir}
		}
		if dir := lookupEnvFromSlice(environ, "FFMPEG_DIR"); dir != "" {
			return TargetSpec{Dir: dir}
		}
	}
	root := strings.TrimSpace(dataRoot)
	if root == "" {
		root, _ = paths.DataRoot()
	}
	if root != "" {
		status := appenv.Status(appenv.Options{DataRoot: root, Env: environ})
		if ffmpeg := strings.TrimSpace(status.ResolvedFFmpeg); ffmpeg != "" {
			return TargetSpec{FFmpegPath: ffmpeg}
		}
		if target := strings.TrimSpace(status.CurrentTarget); target != "" {
			return TargetSpec{Dir: target}
		}
	}
	return TargetSpec{}
}

func lookupEnvFromSlice(environ []string, key string) string {
	for _, pair := range environ {
		k, v, ok := strings.Cut(pair, "=")
		if !ok {
			continue
		}
		matched := k == key
		if runtime.GOOS == "windows" {
			matched = strings.EqualFold(k, key)
		}
		if matched {
			if trimmed := strings.TrimSpace(v); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}

func hasControlChar(s string) bool {
	for i := range len(s) {
		b := s[i]
		if b == 0 || b == '\r' || b == '\n' {
			return true
		}
	}
	return false
}
