// Package env inspects the managed environment without writing to it.
package env

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/install"
)

// Options controls environment inspection.
type Options struct {
	DataRoot string
	Env      []string
}

// Status reports the current pointer, PATH and key variables.
func Status(opts Options) model.EnvStatusData {
	environment := opts.Env
	if environment == nil {
		environment = os.Environ()
	}
	kind, target := install.InspectCurrent(opts.DataRoot)
	data := model.EnvStatusData{
		Schema:              model.EnvStatusSchema,
		CurrentType:         kind,
		CurrentTarget:       target,
		PathContainsCurrent: pathContainsCurrent(environment, opts.DataRoot),
		Variables:           variables(environment),
		Warnings:            []model.Warning{},
	}
	if kind == model.CurrentPointerFile {
		data.Warnings = append(data.Warnings, model.Warning{
			Code:    string(apperrors.W1005),
			Message: "current is a pointer file; PATH cannot follow it",
			Details: map[string]any{"pointer": filepath.Join(opts.DataRoot, "current.pointer")},
		})
	}
	if kind != model.CurrentMissing {
		data.ResolvedFFmpeg = resolvedBinary(opts.DataRoot, "ffmpeg")
	}
	return data
}

func variables(environment []string) map[string]*string {
	names := []string{"ONE_MORE_FFMPEG_DIR", "FFMPEG_DIR"}
	values := map[string]*string{}
	canonical := map[string]string{}
	for _, name := range names {
		values[name] = nil
		canonical[envNameKey(name)] = name
	}
	for _, pair := range environment {
		key, value, ok := strings.Cut(pair, "=")
		if !ok {
			continue
		}
		if name, tracked := canonical[envNameKey(key)]; tracked {
			copied := value
			values[name] = &copied
		}
	}
	for _, name := range names {
		// Keep null for unset variables; detect empty as unset.
		if pointer := values[name]; pointer != nil && *pointer == "" {
			values[name] = nil
		}
	}
	return values
}

func envNameKey(name string) string {
	if runtime.GOOS == "windows" {
		return strings.ToUpper(name)
	}
	return name
}

func pathContains(environment []string, dir string) bool {
	target := filepath.Clean(dir)
	for _, pair := range environment {
		key, value, ok := strings.Cut(pair, "=")
		if !ok || envNameKey(key) != envNameKey("PATH") {
			continue
		}
		for _, entry := range filepath.SplitList(value) {
			if samePath(entry, target) {
				return true
			}
		}
	}
	return false
}

func samePath(left, right string) bool {
	left = filepath.Clean(strings.TrimSpace(left))
	right = filepath.Clean(strings.TrimSpace(right))
	if runtime.GOOS == "windows" {
		return strings.EqualFold(left, right)
	}
	return left == right
}

func pathContainsCurrent(environment []string, dataRoot string) bool {
	if pathContains(environment, filepath.Join(dataRoot, "current", "bin")) {
		return true
	}
	if runtime.GOOS == "windows" {
		return false
	}
	wantShim := "#!/bin/sh\n" + shimMarker + "\nexec " + shellQuote(filepath.Join(dataRoot, "current", "bin", "ffmpeg")) + " \"$@\"\n"
	for _, system := range []bool{false, true} {
		shimDir, err := shimDirectory(system)
		if err != nil || !pathContains(environment, shimDir) {
			continue
		}
		shimPath := filepath.Join(shimDir, "ffmpeg")
		info, err := os.Lstat(shimPath)
		if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Size() > 4096 {
			continue
		}
		// #nosec G304 -- reads managed POSIX shim to inspect active target path
		raw, err := os.ReadFile(shimPath)
		if err == nil && string(raw) == wantShim {
			return true
		}
	}
	return false
}

func resolvedBinary(dataRoot, name string) string {
	candidates := []string{name}
	if runtime.GOOS == "windows" {
		candidates = []string{name + ".exe", name + ".com", name}
	}
	for _, candidate := range candidates {
		path := filepath.Join(dataRoot, "current", "bin", candidate)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}
