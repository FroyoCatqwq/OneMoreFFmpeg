// Package doctor checks the managed installation without changing anything.
package doctor

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/moby/sys/mountinfo"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	appenv "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/env"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/journal"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/simd"
)

const defaultProbeTimeout = 5 * time.Second

type Options struct {
	DataRoot string
	Env      []string
	Runner   ffexec.Runner
}

// Run returns a doctor report. A failed check never becomes a command error.
func Run(ctx context.Context, opts Options) (model.DoctorData, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return model.DoctorData{}, apperrors.ContextError(err, apperrors.E1006, apperrors.E9004, "doctor timed out", "context canceled")
	}
	status := appenv.Status(appenv.Options{DataRoot: opts.DataRoot, Env: opts.Env})
	checks := make([]model.Check, 0, 6)

	baseline := platform.RuntimeBaseline()
	baselineDetail := fmt.Sprintf("%s/%s", baseline.OS, baseline.Arch)
	if baseline.X64Level > 0 {
		baselineDetail += fmt.Sprintf(" x86-64-v%d", baseline.X64Level)
		if baseline.HasAVX {
			baselineDetail += "+avx"
		}
	}
	if baseline.Detected != "" {
		baselineDetail += " (" + baseline.Detected + ")"
	}
	if !baseline.Supported && baseline.Reason != "" {
		baselineDetail = baseline.Reason
	}
	checks = append(checks, model.Check{
		Name:   "platform_baseline",
		OK:     baseline.Supported,
		Detail: baselineDetail,
	})
	simdProf := simd.ActiveProfile()
	checks = append(checks, model.Check{
		Name:   "simd_acceleration",
		OK:     simd.RequireSupported() == nil,
		Detail: fmt.Sprintf("baseline=%s json=%s kernels=%s", simdProf.Baseline, simdProf.JSONEngine, strings.Join(simdProf.ActiveKernels, ",")),
	})

	dataRootOK := dirExists(opts.DataRoot)
	dataRootDetail := opts.DataRoot
	if dataRootOK {
		if noexec, mountPoint, fsType := mountHasNoExec(opts.DataRoot); noexec {
			dataRootOK = false
			dataRootDetail = fmt.Sprintf("%s (mount %s [%s] is noexec; move ONE_MORE_FFMPEG_HOME to an executable filesystem)", opts.DataRoot, mountPoint, fsType)
		}
	}
	checks = append(checks, model.Check{
		Name:   "data_root",
		OK:     dataRootOK,
		Detail: dataRootDetail,
	})
	checks = append(checks, model.Check{
		Name:   "current_exists",
		OK:     status.CurrentType != model.CurrentMissing && status.CurrentTarget != "" && dirExists(status.CurrentTarget),
		Detail: status.CurrentType,
	})

	trioOK, trioDetail, trioWarnings := checkTrio(ctx, opts, status)
	if err := ctx.Err(); err != nil {
		return model.DoctorData{}, apperrors.ContextError(err, apperrors.E1006, apperrors.E9004, "doctor timed out", "context canceled")
	}
	checks = append(checks, model.Check{Name: "trio_valid", OK: trioOK, Detail: trioDetail})
	checks = append(checks, model.Check{
		Name:   "path_contains_current",
		OK:     status.PathContainsCurrent,
		Detail: pathDetail(status),
	})

	pending, journalErr := journal.Pending(filepath.Join(opts.DataRoot, "journal"))
	if journalErr != nil {
		// A corrupt journal must not make doctor itself fail: --json has to stay
		// parseable, so surface the damage as a failed health check instead.
		checks = append(checks, model.Check{
			Name: "journals_readable", OK: false, Detail: journalErr.Error(),
		})
	}
	pendingIDs := make([]string, 0, len(pending))
	for _, record := range pending {
		pendingIDs = append(pendingIDs, record.ID)
	}
	checks = append(checks, model.Check{
		Name:   "no_pending_journal",
		OK:     journalErr == nil && len(pending) == 0,
		Detail: fmt.Sprintf("%d pending journals", len(pending)),
	})

	healthy := true
	for _, check := range checks {
		if !check.OK {
			healthy = false
		}
	}
	warnings := append([]model.Warning{}, status.Warnings...)
	warnings = append(warnings, trioWarnings...)
	return model.DoctorData{
		Schema:         model.DoctorSchema,
		Healthy:        healthy,
		Checks:         checks,
		Warnings:       warnings,
		JournalPending: pendingIDs,
	}, nil
}

func checkTrio(ctx context.Context, opts Options, status model.EnvStatusData) (bool, string, []model.Warning) {
	if status.CurrentType == model.CurrentMissing {
		return false, "current is missing", nil
	}
	if status.CurrentType == model.CurrentPointerFile {
		return false, "current is a pointer file; run env set or use current_target/bin", nil
	}
	currentDir := filepath.Join(opts.DataRoot, "current")
	if info, err := os.Stat(currentDir); err != nil || !info.IsDir() {
		if err != nil {
			return false, "current link is not traversable: " + err.Error(), nil
		}
		return false, "current link does not resolve to a directory", nil
	}
	binDir := filepath.Join(currentDir, "bin")
	runner := opts.Runner
	if runner.Timeout <= 0 {
		runner.Timeout = defaultProbeTimeout
	}
	missing := make([]string, 0)
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		path := ffexec.FindBinary(binDir, name)
		if path == "" {
			missing = append(missing, name)
			continue
		}
		result, err := runner.Run(ctx, path, "-hide_banner", "-version")
		if err != nil || result.ExitCode != 0 || !hasVersionBanner(result.Stdout, name) {
			// A truly healthy FFmpeg prints "<name> version ..." on -version.
			// Checking the banner prevents an exit-0 stub (e.g. /bin/true or a
			// symlink to it) from making the trio appear healthy.
			missing = append(missing, name+"(unrunnable)")
		}
	}
	if len(missing) > 0 {
		return false, "unhealthy: " + strings.Join(missing, ", "), nil
	}
	healthy := []string{"ffmpeg", "ffprobe"}
	warnings := []model.Warning{}
	ffplayPath := ffexec.FindBinary(binDir, "ffplay")
	if ffplayPath == "" {
		warnings = append(warnings, model.Warning{Code: string(apperrors.W1001), Message: "ffplay is missing"})
	} else if result, err := runner.Run(ctx, ffplayPath, "-hide_banner", "-version"); err != nil || result.ExitCode != 0 || !hasVersionBanner(result.Stdout, "ffplay") {
		warnings = append(warnings, model.Warning{Code: string(apperrors.W1001), Message: "ffplay is present but not runnable"})
	} else {
		healthy = append(healthy, "ffplay")
	}
	return true, strings.Join(healthy, ", ") + " healthy", warnings
}

// hasVersionBanner checks the first few lines of -version output for the
// "<name> version" banner that real FFmpeg tools always print.
func hasVersionBanner(stdout, name string) bool {
	for line := range strings.SplitSeq(stdout, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// Only inspect the leading lines; FFmpeg prints the banner first.
		return strings.HasPrefix(strings.ToLower(line), name+" version")
	}
	return false
}

func pathDetail(status model.EnvStatusData) string {
	if status.PathContainsCurrent {
		return "current/bin found in PATH"
	}
	return "current/bin is not in PATH"
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// mountHasNoExec inspects mountinfo to detect Linux partitions mounted with
// `noexec` (a common reason installed FFmpeg binaries fail with permission
// denied). On platforms without mountinfo entries it returns false cleanly.
func mountHasNoExec(path string) (bool, string, string) {
	mounts, err := mountinfo.GetMounts(nil)
	if err != nil || len(mounts) == 0 {
		return false, "", ""
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return false, "", ""
	}
	clean := filepath.Clean(absPath)
	var best *mountinfo.Info
	for _, m := range mounts {
		mp := filepath.Clean(m.Mountpoint)
		if clean == mp || strings.HasPrefix(clean, mp+string(filepath.Separator)) || mp == string(filepath.Separator) {
			if best == nil || len(mp) > len(best.Mountpoint) {
				best = m
			}
		}
	}
	if best == nil {
		return false, "", ""
	}
	opts := strings.Split(best.Options, ",")
	if slices.Contains(opts, "noexec") {
		return true, best.Mountpoint, best.FSType
	}
	return false, best.Mountpoint, best.FSType
}
