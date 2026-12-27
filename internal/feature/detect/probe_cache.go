package detect

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/cache"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

const (
	probeCacheSchema     = "omf.detect_probe_cache/v1"
	probeCacheSubdir     = "detect-probes"
	defaultProbeMemTTL   = 5 * time.Minute
	defaultProbeDiskTTL  = 24 * time.Hour
	probeCacheMaxEntries = 256
)

type cachedProbe struct {
	Schema       string             `json:"schema"`
	Installation model.Installation `json:"installation"`
	Report       model.ValidateData `json:"report"`
}

type probeCache struct {
	memOnly  *cache.Store[string, cachedProbe]
	diskPool *cache.Pool[string, cachedProbe]
	sf       singleflight.Group
}

func newProbeCache(now func() time.Time, memTTL, diskTTL time.Duration) *probeCache {
	if memTTL <= 0 {
		memTTL = defaultProbeMemTTL
	}
	if diskTTL <= 0 {
		diskTTL = defaultProbeDiskTTL
	}
	mem, _ := cache.New[string, cachedProbe](cache.Options{
		MaxSize: probeCacheMaxEntries,
		TTL:     memTTL,
		Now:     now,
	})
	pool := cache.NewPool[string, cachedProbe](cache.Options{
		MaxSize: probeCacheMaxEntries,
		TTL:     diskTTL,
		Now:     now,
	}, 16)
	return &probeCache{
		memOnly:  mem,
		diskPool: pool,
	}
}

func (d *Detector) getProbeCache() *probeCache {
	d.probeCacheOnce.Do(func() {
		if d.probeCache == nil {
			d.probeCache = newProbeCache(d.Now, d.ProbeMemTTL, d.ProbeDiskTTL)
		}
	})
	return d.probeCache
}

// buildProbeCacheKey hashes the canonical root, NoValidate mode, and live
// os.Stat metadata (resolved symlink target, size, mtime_ns, mode) of all
// present trio binaries. Any binary replacement, edit, chmod, or removal
// produces a different key and invalidates the cache immediately.
func buildProbeCacheKey(root, ffmpegPath, ffprobePath, ffplayPath string, noValidate bool) (string, bool) {
	var b strings.Builder
	b.WriteString(probeCacheSchema)
	b.WriteByte('\n')
	b.WriteString(rootKey(root))
	b.WriteByte('\n')
	if noValidate {
		b.WriteString("novalidate=1\n")
	} else {
		b.WriteString("novalidate=0\n")
	}
	for _, pair := range [3]struct{ name, path string }{
		{"ffmpeg", ffmpegPath},
		{"ffprobe", ffprobePath},
		{"ffplay", ffplayPath},
	} {
		b.WriteString(pair.name)
		b.WriteByte('=')
		if pair.path == "" {
			b.WriteString("missing\n")
			continue
		}
		info, err := os.Stat(pair.path)
		if err != nil {
			return "", false
		}
		resolved := pair.path
		if eval, evalErr := filepath.EvalSymlinks(pair.path); evalErr == nil && eval != "" {
			resolved = eval
		}
		fmt.Fprintf(&b, "%s|%d|%d|%o\n", resolved, info.Size(), info.ModTime().UnixNano(), info.Mode().Perm())
	}
	return checksum.SumHex([]byte(b.String())), true
}

func resolveProbeCacheDir(explicit string) (string, error) {
	if explicit = strings.TrimSpace(explicit); explicit != "" {
		if !filepath.IsAbs(explicit) {
			return "", fmt.Errorf("cache dir must be absolute: %s", explicit)
		}
		return filepath.Join(explicit, probeCacheSubdir), nil
	}
	base, err := paths.CacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, probeCacheSubdir), nil
}

func dirExists(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func cloneProbeResult(src cachedProbe, sources map[string]bool) (model.Installation, model.ValidateData) {
	inst := src.Installation
	inst.Usable = model.IsUsableStatus(inst.Status)
	inst.Sources = sourceList(sources)
	if len(src.Installation.Warnings) > 0 {
		inst.Warnings = slices.Clone(src.Installation.Warnings)
	} else {
		inst.Warnings = []model.Warning{}
	}
	if len(src.Installation.BinarySHA) > 0 {
		inst.BinarySHA = maps.Clone(src.Installation.BinarySHA)
	} else {
		inst.BinarySHA = map[string]string{}
	}

	report := src.Report
	report.Usable = model.IsUsableStatus(report.Status)
	if len(src.Report.Checks) > 0 {
		report.Checks = slices.Clone(src.Report.Checks)
	} else {
		report.Checks = []model.Check{}
	}
	if len(src.Report.Warnings) > 0 {
		report.Warnings = slices.Clone(src.Report.Warnings)
	} else {
		report.Warnings = []model.Warning{}
	}
	return inst, report
}

func (p *probeCache) get(key, diskDir string, allowDiskCreate bool) (cachedProbe, bool) {
	if p == nil || key == "" {
		return cachedProbe{}, false
	}
	if p.memOnly != nil {
		if val, ok := p.memOnly.Get(key); ok && val.Schema == probeCacheSchema {
			return val, true
		}
	}
	if diskDir == "" {
		return cachedProbe{}, false
	}
	// Preserve read-only no-disk-write invariant: never create cache directories
	// when allowDiskCreate is false.
	if !allowDiskCreate && !dirExists(diskDir) {
		return cachedProbe{}, false
	}
	store, err := p.diskPool.Get(diskDir)
	if err != nil {
		return cachedProbe{}, false
	}
	val, ok := store.Get(key)
	if !ok || val.Schema != probeCacheSchema {
		return cachedProbe{}, false
	}
	if p.memOnly != nil {
		_ = p.memOnly.Set(key, val)
	}
	return val, true
}

func (p *probeCache) set(key, diskDir string, writeDisk bool, val cachedProbe) {
	if p == nil || key == "" {
		return
	}
	val.Schema = probeCacheSchema
	// Strip per-call Sources before storing; merged fresh from candidate.Sources on read.
	val.Installation.Sources = nil
	if p.memOnly != nil {
		_ = p.memOnly.Set(key, val)
	}
	if !writeDisk || diskDir == "" {
		return
	}
	store, err := p.diskPool.Get(diskDir)
	if err != nil {
		return
	}
	_ = store.Set(key, val)
}

func (p *probeCache) doSingleflight(key string, fn func() (cachedProbe, bool)) (cachedProbe, bool) {
	type sfResult struct {
		val       cachedProbe
		cacheable bool
	}
	raw, _, _ := p.sf.Do(key, func() (any, error) {
		v, ok := fn()
		return sfResult{val: v, cacheable: ok}, nil
	})
	res, _ := raw.(sfResult)
	return res.val, res.cacheable
}

// ProbeCacheStats returns cumulative L1/L2 hit and miss counters for tests and
// diagnostics.
func (d *Detector) ProbeCacheStats() (memStats, diskStats cache.Stats) {
	pc := d.getProbeCache()
	if pc.memOnly != nil {
		memStats = pc.memOnly.Stats()
	}
	if pc.diskPool != nil {
		diskStats = pc.diskPool.Stats()
	}
	return memStats, diskStats
}
