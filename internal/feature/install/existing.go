package install

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

// CheckExisting reports whether opts.Release is already installed and healthy
// under opts.DataRoot without requiring a downloaded archive on disk.
// When opts.Apply is true it ensures the `current` pointer (unless NoCurrent)
// and optional trio lock file are up to date, without re-downloading or
// re-extracting the release archive.
func CheckExisting(ctx context.Context, opts Options) (model.InstallData, bool, error) {
	if opts.Force || opts.Release.Schema != model.ReleaseSchema || !filepath.IsAbs(opts.DataRoot) {
		return model.InstallData{}, false, nil
	}
	wantSHA := strings.TrimSpace(opts.Release.AssetSHA256)
	if wantSHA == "" {
		return model.InstallData{}, false, nil
	}
	target := targetDir(opts.DataRoot, opts.Release)
	existing, ok := readRecord(target)
	if !ok || !strings.EqualFold(existing.Installation.AssetSHA256, wantSHA) {
		return model.InstallData{}, false, nil
	}
	if err := validateBinaries(ctx, opts.Runner, target); err != nil {
		return model.InstallData{}, false, nil
	}

	data := existing.Installation
	if strings.TrimSpace(data.Channel) == "" {
		if strings.TrimSpace(existing.Channel) != "" {
			data.Channel = normalizeReleaseChannel(existing.Channel)
		} else {
			data.Channel = normalizeReleaseChannel(opts.Release.Channel)
		}
	}
	data.DryRun = !opts.Apply
	data.AlreadyInstalled = true
	data.CurrentPointer = currentType(opts.DataRoot, target)
	if !opts.Apply {
		data.JournalID = ""
		return data, true, nil
	}
	if strings.TrimSpace(data.JournalID) == "" {
		data.JournalID = "already-installed"
	}

	now := time.Now
	if opts.Now != nil {
		now = opts.Now
	}
	changed := false
	if !opts.NoCurrent {
		_, activeTarget := InspectCurrent(opts.DataRoot)
		if !sameInstallPath(activeTarget, target) {
			pointer, err := switchCurrent(opts.DataRoot, target)
			if err != nil {
				return model.InstallData{}, false, err
			}
			data.CurrentPointer = pointer
			changed = true
		}
	}
	if opts.EmitLock && data.LockPath == "" {
		data.LockPath = filepath.Join(target, "ffmpeg-trio.lock")
		if err := writeLock(target, data); err != nil {
			return model.InstallData{}, false, err
		}
		changed = true
	}
	if changed {
		rec := record{
			Schema:       "onemoreffmpeg.install-record/v1",
			InstalledAt:  now().UTC().Format(time.RFC3339),
			AssetName:    opts.Release.AssetName,
			Channel:      data.Channel,
			Variant:      opts.Release.Variant,
			Linkage:      opts.Release.Linkage,
			Target:       opts.Release.Target,
			Installation: data,
		}
		if err := writeRecord(target, rec); err != nil {
			return model.InstallData{}, false, err
		}
	}
	return data, true, nil
}

func sameInstallPath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ca := filepath.Clean(a)
	cb := filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}
