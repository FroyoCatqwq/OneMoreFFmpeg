// Package detect implements read-only FFmpeg discovery and validation.
package detect

import (
	"cmp"
	"context"
	stderrors "errors"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

type Options struct {
	Dir              string
	Recursive        bool
	Scan             bool
	Roots            []string
	MaxDepth         int
	MaxFiles         int
	Timeout          time.Duration
	ProbeTimeout     time.Duration
	IncludeRemovable bool
	IncludeNetwork   bool
	NoPath           bool
	NoEnv            bool
	NoCommon         bool
	NoManaged        bool
	Isolated         bool
	IsolatedExplicit bool
	NoValidate       bool
	NoCache          bool   // bypass L1/L2 stat-keyed probe caches (force live probe)
	WriteCache       bool   // persist verified probes to L2 disk cache (false keeps read-only CLI zero-disk-write)
	CacheDir         string // optional override for L2 probe cache base directory
}

func DefaultOptions() Options {
	return Options{
		MaxDepth:     8,
		MaxFiles:     200000,
		Timeout:      10 * time.Second,
		ProbeTimeout: 5 * time.Second,
	}
}

func isEnvIsolated() bool {
	v := strings.TrimSpace(os.Getenv("OMF_ISOLATED"))
	return v == "1" || strings.EqualFold(v, "true")
}

func normalizeOptions(opts Options) Options {
	if !opts.IsolatedExplicit && !opts.Isolated && isEnvIsolated() {
		opts.Isolated = true
	}
	if opts.MaxDepth < 0 {
		opts.MaxDepth = 8
	}
	if opts.MaxFiles <= 0 {
		opts.MaxFiles = 200000
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 10 * time.Second
	}
	if opts.ProbeTimeout <= 0 {
		opts.ProbeTimeout = 5 * time.Second
	}
	return opts
}

type Candidate struct {
	Root     string
	Sources  map[string]bool
	Priority int
}

type Result struct {
	Installations []model.Installation
	Errors        []model.DetectError
	Reports       map[string]model.ValidateData
}

type Detector struct {
	Runner       ffexec.Runner
	IsElevated   func() bool      // injectable; nil uses platform.IsElevated
	Now          func() time.Time // injectable clock for probe cache TTL tests
	ProbeMemTTL  time.Duration    // optional L1 probe cache TTL override
	ProbeDiskTTL time.Duration    // optional L2 probe cache TTL override

	probeCacheOnce sync.Once
	probeCache     *probeCache
}

func New() *Detector {
	return &Detector{
		Runner: ffexec.Runner{
			Timeout:   5 * time.Second,
			WaitDelay: 500 * time.Millisecond,
		},
	}
}

func (d *Detector) elevated() bool {
	if d != nil && d.IsElevated != nil {
		return d.IsElevated()
	}
	return platform.IsElevated()
}

// isFilesystemRoot reports whether path is a volume root: "/" on Unix or a
// drive root like `C:\` on Windows. Full-tree scans from these roots require
// elevation because most entries are unreadable without it.
func isFilesystemRoot(path string) bool {
	clean := canonicalRoot(path)
	if runtime.GOOS == "windows" {
		volume := filepath.VolumeName(clean)
		return volume != "" && clean == volume+string(filepath.Separator)
	}
	return clean == string(filepath.Separator)
}

// requireElevationForFullScan enforces the elevated-process policy for scans
// that traverse an entire filesystem root (default --scan roots, explicit
// --scan --roots pointing at a root, or an explicit --dir pointing at a volume
// root with --recursive).
func (d *Detector) requireElevationForFullScan(opts Options) error {
	fullScan := (opts.Scan && len(opts.Roots) == 0) ||
		(opts.Dir != "" && opts.Recursive && isFilesystemRoot(opts.Dir))
	if !fullScan && opts.Scan {
		if slices.ContainsFunc(opts.Roots, isFilesystemRoot) {
			fullScan = true
		}
	}
	if !fullScan || d.elevated() {
		return nil
	}
	return apperrors.New(apperrors.E6003,
		"full filesystem scan requires elevation: run as root (Linux) or Administrator/SYSTEM (Windows), or use sudo").
		WithDetails(map[string]any{"elevated": false, "scan": true})
}

type session struct {
	candidates map[string]*Candidate
	errors     []model.DetectError
}

func newSession() *session {
	return &session{candidates: map[string]*Candidate{}}
}

func (s *session) addDir(dir, source string) {
	if targetDir := resolveManagedShimDir(dir); targetDir != "" {
		dir = targetDir
	}
	root := canonicalRoot(dir)
	key := rootKey(root)
	priority := sourcePriority[source]
	if existing, ok := s.candidates[key]; ok {
		existing.Sources[source] = true
		if priority < existing.Priority {
			existing.Priority = priority
		}
		return
	}
	s.candidates[key] = &Candidate{
		Root:     root,
		Sources:  map[string]bool{source: true},
		Priority: priority,
	}
}

func (s *session) addPath(raw, source string, fatal bool, details map[string]any) error {
	dirs, err := resolveDirs(raw)
	if err != nil {
		info := map[string]any{"path": raw, "source": source}
		maps.Copy(info, details)
		code, message := pathError(err)
		if fatal {
			return apperrors.New(code, "explicit directory is not usable").WithCause(err.Error()).WithDetails(info)
		}
		info["message"] = message
		s.errors = append(s.errors, newDetectError(code, message, info))
		return nil
	}
	for _, dir := range dirs {
		s.addDir(dir, source)
	}
	return nil
}

func (d *Detector) Detect(ctx context.Context, opts Options) (Result, error) {
	opts = normalizeOptions(opts)
	if err := d.requireElevationForFullScan(opts); err != nil {
		return Result{}, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	scanCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()

	runner := d.Runner
	runner.Timeout = opts.ProbeTimeout
	if runner.WaitDelay <= 0 {
		runner.WaitDelay = 500 * time.Millisecond
	}

	s := newSession()
	// One scan budget for the whole detect run: --dir --recursive and --scan
	// together must not each get a fresh MaxFiles allowance.
	scanBudget := 0

	if opts.Dir != "" {
		if opts.Recursive {
			if info, statErr := os.Stat(opts.Dir); statErr != nil {
				code, _ := pathError(statErr)
				return Result{}, apperrors.New(code, "explicit directory is not usable").
					WithCause(statErr.Error()).
					WithDetails(map[string]any{"path": opts.Dir, "source": sourceExplicitDir})
			} else if !info.IsDir() {
				return Result{}, apperrors.New(apperrors.E1001, "explicit directory is not a directory").
					WithDetails(map[string]any{"path": opts.Dir, "source": sourceExplicitDir})
			}
			scanOpts := opts
			scanOpts.Roots = []string{opts.Dir}
			scanOpts.Scan = true
			scanRoots(scanCtx, scanOpts, func(dir, _ string) { s.addDir(dir, sourceExplicitDir) }, &s.errors, &scanBudget)
		} else if err := s.addPath(opts.Dir, sourceExplicitDir, true, nil); err != nil {
			return Result{}, err
		}
	}

	if !opts.NoManaged {
		for _, dir := range managedDirs() {
			if findBinary(dir, "ffmpeg") != "" {
				s.addDir(dir, sourceManaged)
			}
		}
	}

	if !opts.NoEnv && !opts.Isolated {
		for _, name := range []string{"ONE_MORE_FFMPEG_DIR", "FFMPEG_DIR"} {
			if value := strings.TrimSpace(os.Getenv(name)); value != "" {
				_ = s.addPath(value, sourceEnv, false, map[string]any{"env_var": name})
			}
		}
	}

	if !opts.NoPath {
		for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
			if strings.TrimSpace(dir) == "" {
				continue
			}
			if findBinary(dir, "ffmpeg") != "" {
				s.addDir(dir, sourcePATH)
			}
		}
	}

	if !opts.NoCommon && !opts.Isolated {
		for _, dir := range commonDirs() {
			if findBinary(dir, "ffmpeg") != "" {
				s.addDir(dir, sourceCommonDir)
			}
		}
	}

	if opts.Scan {
		scanRoots(scanCtx, opts, s.addDir, &s.errors, &scanBudget)
	}

	if stderrors.Is(ctx.Err(), context.Canceled) {
		return Result{}, apperrors.New(apperrors.E9004, "context canceled")
	}
	if stderrors.Is(ctx.Err(), context.DeadlineExceeded) {
		return Result{}, apperrors.New(apperrors.E1006, "detection timed out").WithCause(ctx.Err().Error())
	}
	if stderrors.Is(scanCtx.Err(), context.DeadlineExceeded) {
		s.errors = append(s.errors, newDetectError(apperrors.E1008, "detection timeout", nil))
	}

	type ordered struct {
		installation model.Installation
		report       model.ValidateData
		priority     int
	}
	items := make([]ordered, 0, len(s.candidates))
	for _, key := range slices.Sorted(maps.Keys(s.candidates)) {
		candidate := s.candidates[key]
		// Probing has its own per-process timeout, so it must not inherit the
		// scanning budget: an exhausted scan budget used to mark healthy
		// installations as unusable.
		installation, report := d.buildInstallation(ctx, candidate, opts, runner)
		if installation.FFmpeg == "" && installation.FFprobe == "" && installation.FFplay == "" {
			// Directories from env vars or --dir that contain no FFmpeg binary
			// are not installations; reporting them as "unusable" is noise.
			continue
		}
		items = append(items, ordered{installation: installation, report: report, priority: candidate.Priority})
	}
	if err := ctx.Err(); err != nil {
		if stderrors.Is(err, context.Canceled) {
			return Result{}, apperrors.New(apperrors.E9004, "context canceled")
		}
		return Result{}, apperrors.New(apperrors.E1006, "detection timed out").WithCause(err.Error())
	}
	slices.SortFunc(items, func(a, b ordered) int {
		aHasFFmpeg := a.installation.FFmpeg != ""
		bHasFFmpeg := b.installation.FFmpeg != ""
		if aHasFFmpeg != bHasFFmpeg {
			if aHasFFmpeg {
				return -1
			}
			return 1
		}
		return cmp.Or(
			cmp.Compare(a.priority, b.priority),
			cmp.Compare(a.installation.RootDir, b.installation.RootDir),
		)
	})
	result := Result{
		Installations: make([]model.Installation, 0, len(items)),
		Errors:        []model.DetectError{},
		Reports:       make(map[string]model.ValidateData, len(items)),
	}
	for _, item := range items {
		result.Installations = append(result.Installations, item.installation)
		result.Reports[item.installation.ID] = item.report
	}
	result.Errors = dedupeErrors(s.errors)
	return result, nil
}

func (d *Detector) ValidateDir(ctx context.Context, dir string, base Options) (model.ValidateData, error) {
	opts := normalizeOptions(base)
	opts.Dir = dir
	opts.Recursive = false
	opts.Scan = false
	opts.NoPath = true
	opts.NoEnv = true
	opts.NoCommon = true
	opts.NoManaged = true
	opts.NoValidate = false
	opts.NoCache = true
	opts.WriteCache = false
	result, err := d.Detect(ctx, opts)
	if err != nil {
		return model.ValidateData{}, err
	}
	for _, installation := range result.Installations {
		if installation.FFmpeg == "" {
			continue
		}
		report, ok := result.Reports[installation.ID]
		if !ok {
			return model.ValidateData{}, apperrors.New(apperrors.E9001, "validation report missing")
		}
		return report, nil
	}
	return model.ValidateData{}, apperrors.New(apperrors.E1002, "no FFmpeg binaries found").WithDetails(map[string]any{"dir": dir})
}

func (d *Detector) ValidateID(ctx context.Context, id string, base Options) (model.ValidateData, error) {
	opts := normalizeOptions(base)
	opts.Dir = ""
	opts.Scan = false
	opts.NoValidate = false
	opts.NoCache = true
	opts.WriteCache = false
	result, err := d.Detect(ctx, opts)
	if err != nil {
		return model.ValidateData{}, err
	}
	report, ok := result.Reports[id]
	if !ok {
		return model.ValidateData{}, apperrors.New(apperrors.E1002, "installation not found").WithDetails(map[string]any{"installation_id": id})
	}
	return report, nil
}

func dedupeErrors(errs []model.DetectError) []model.DetectError {
	seen := map[string]bool{}
	out := make([]model.DetectError, 0, len(errs))
	for _, item := range errs {
		key := item.Code + "|" + item.Message + "|" + joinDetails(item.Details)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, item)
	}
	return out
}
