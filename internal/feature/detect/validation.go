package detect

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
)

const (
	statusHealthy  = "healthy"
	statusDegraded = "degraded"
	statusUnusable = "unusable"
	statusUnknown  = "unknown"
)

func (d *Detector) buildInstallation(ctx context.Context, candidate *Candidate, opts Options, runner ffexec.Runner) (model.Installation, model.ValidateData) {
	root := candidate.Root
	ffmpegPath := findBinary(root, "ffmpeg")
	ffprobePath := findBinary(root, "ffprobe")
	ffplayPath := findBinary(root, "ffplay")

	hashes := map[string]string{}
	hashFail := false
	for name, path := range map[string]string{"ffmpeg": ffmpegPath, "ffprobe": ffprobePath, "ffplay": ffplayPath} {
		if path == "" {
			continue
		}
		sum, err := hashFile(ctx, path)
		if err != nil {
			hashFail = true
			// Keep a stable placeholder so a transient read failure does not
			// silently produce a different installation ID.
			hashes[name] = "unavailable"
			continue
		}
		hashes[name] = sum
	}

	warnings := []model.Warning{}
	if ffplayPath == "" {
		warnings = append(warnings, newWarning(apperrors.W1001, "ffplay is missing; ffmpeg/ffprobe still usable"))
	}
	checks := []model.Check{}
	status := statusUnknown
	version := ""
	versionStdoutSHA := ""
	licenseStdoutSHA := ""

	if opts.NoValidate {
		checks = append(checks, model.Check{Name: "validation_skipped", OK: true, Detail: "validation disabled by --no-validate"})
	} else {
		ffmpegResult, ffmpegVersion, ffmpegOK, ffmpegDetail := runVersionCheck(ctx, runner, ffmpegPath)
		_, ffprobeVersion, ffprobeOK, ffprobeDetail := runVersionCheck(ctx, runner, ffprobePath)
		_, ffplayVersion, ffplayOK, ffplayDetail := runVersionCheck(ctx, runner, ffplayPath)

		checks = append(checks,
			model.Check{Name: "ffmpeg_exists", OK: ffmpegPath != "", Detail: detailPath(ffmpegPath)},
			model.Check{Name: "ffprobe_exists", OK: ffprobePath != "", Detail: detailPath(ffprobePath)},
			model.Check{Name: "ffplay_exists", OK: ffplayPath != "", Detail: detailPath(ffplayPath)},
		)
		checks = append(checks, model.Check{Name: "ffmpeg_version", OK: ffmpegOK, Detail: ffmpegDetail})
		checks = append(checks, model.Check{Name: "ffprobe_version", OK: ffprobeOK, Detail: ffprobeDetail})
		if ffplayPath == "" {
			checks = append(checks, model.Check{Name: "ffplay_version", OK: true, Detail: "skipped: ffplay missing (warning)"})
		} else {
			checks = append(checks, model.Check{Name: "ffplay_version", OK: ffplayOK, Detail: ffplayDetail})
		}

		licenseResult, licenseOK, licenseDetail := runLicenseCheck(ctx, runner, ffmpegPath)
		checks = append(checks, model.Check{Name: "ffmpeg_license", OK: licenseOK, Detail: licenseDetail})
		if ffmpegOK {
			versionStdoutSHA = ffmpegResult.StdoutSHA256
		}
		if licenseOK {
			licenseStdoutSHA = licenseResult.StdoutSHA256
		}

		consistencyOK, consistencyDetail := versionsConsistent(ffmpegVersion, ffprobeVersion, ffplayVersion, ffplayPath != "")
		checks = append(checks, model.Check{Name: "version_consistency", OK: consistencyOK, Detail: consistencyDetail})
		checks = append(checks, model.Check{Name: "binary_sha256", OK: !hashFail && len(hashes) >= 2, Detail: fmt.Sprintf("%d binary hashes computed", len(hashes))})

		version = ffmpegVersion
		hardFail := ffmpegPath == "" || ffprobePath == "" || !ffmpegOK || !ffprobeOK || !licenseOK || !consistencyOK || hashFail
		if ffplayPath != "" && !ffplayOK {
			hardFail = true
		}
		switch {
		case hardFail:
			status = statusUnusable
		case version == "":
			status = statusUnknown
		case len(warnings) > 0:
			status = statusDegraded
		default:
			status = statusHealthy
		}
	}

	fingerprint := buildFingerprint(root, hashes, version)
	id := "inst-" + fingerprint[:16]
	installation := model.Installation{
		ID:                  id,
		RootDir:             root,
		FFmpeg:              ffmpegPath,
		FFprobe:             ffprobePath,
		FFplay:              ffplayPath,
		Sources:             sourceList(candidate.Sources),
		Status:              status,
		Version:             version,
		Fingerprint:         fingerprint,
		VersionStdoutSHA256: versionStdoutSHA,
		LicenseStdoutSHA256: licenseStdoutSHA,
		Warnings:            warnings,
		BinarySHA:           hashes,
	}
	report := model.ValidateData{
		Schema:         model.ValidateSchema,
		InstallationID: id,
		Status:         status,
		Checks:         checks,
		Warnings:       warnings,
	}
	return installation, report
}

func runVersionCheck(ctx context.Context, runner ffexec.Runner, path string) (ffexec.Result, string, bool, string) {
	if path == "" {
		return ffexec.Result{}, "", false, "path missing"
	}
	result, err := runner.Run(ctx, path, "-hide_banner", "-version")
	if err != nil {
		return result, "", false, err.Error()
	}
	if result.ExitCode != 0 {
		return result, "", false, fmt.Sprintf("exit=%d", result.ExitCode)
	}
	version := versionFromOutput(result.Stdout)
	if version == "" {
		return result, "", false, "version banner not found"
	}
	return result, version, true, "version=" + version
}

func runLicenseCheck(ctx context.Context, runner ffexec.Runner, path string) (ffexec.Result, bool, string) {
	if path == "" {
		return ffexec.Result{}, false, "ffmpeg missing"
	}
	result, err := runner.Run(ctx, path, "-hide_banner", "-L")
	if err != nil {
		return result, false, err.Error()
	}
	if result.ExitCode != 0 {
		return result, false, fmt.Sprintf("exit=%d", result.ExitCode)
	}
	return result, true, fmt.Sprintf("stdout=%d bytes", len(result.Stdout))
}

func versionsConsistent(ffmpegVersion, ffprobeVersion, ffplayVersion string, ffplayRequired bool) (bool, string) {
	if ffmpegVersion == "" || ffprobeVersion == "" {
		return false, "ffmpeg or ffprobe version is missing"
	}
	if ffmpegVersion != ffprobeVersion {
		return false, fmt.Sprintf("ffmpeg=%s ffprobe=%s", ffmpegVersion, ffprobeVersion)
	}
	if ffplayRequired {
		if ffplayVersion == "" {
			return false, "ffplay version is missing"
		}
		if ffmpegVersion != ffplayVersion {
			return false, fmt.Sprintf("ffmpeg=%s ffplay=%s", ffmpegVersion, ffplayVersion)
		}
	}
	return true, "version=" + ffmpegVersion
}

func detailPath(path string) string {
	return cmp.Or(path, "missing")
}

func buildFingerprint(root string, hashes map[string]string, _ string) string {
	parts := make([]string, 0, len(hashes)+1)
	parts = append(parts, rootKey(root))
	for _, key := range slices.Sorted(maps.Keys(hashes)) {
		parts = append(parts, key+"="+hashes[key])
	}
	// Omit probed version so Installation.ID remains identical between
	// `detect --no-validate` and validated `validate --installation-id` runs.
	return checksum.SumHex([]byte(strings.Join(parts, "\n")))
}

// InstallationIDFor computes the deterministic detect installation ID for dir
// and binary SHA-256 hashes (matching `detect` / `validate` / `capabilities`).
func InstallationIDFor(dir string, hashes map[string]string) string {
	filtered := make(map[string]string, len(hashes))
	for k, v := range hashes {
		if strings.TrimSpace(v) != "" {
			filtered[k] = strings.ToLower(strings.TrimSpace(v))
		}
	}
	return "inst-" + buildFingerprint(dir, filtered, "")[:16]
}
