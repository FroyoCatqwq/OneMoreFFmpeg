package checkargs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	preflightverify "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/preflight/verify"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
)

const (
	ProbeSubtitleAuto   = "auto"
	ProbeSubtitleNone   = "none"
	ProbeSubtitleText   = "text"
	ProbeSubtitleBitmap = "bitmap"

	ProbeInputModeNone      = "none"
	ProbeInputModeReal      = "real_input"
	ProbeInputModeSynthetic = "synthetic"
	ProbeInputModeMixed     = "mixed"
	ProbeInputModeLavfi     = "lavfi"

	// synthBT709Setparams tags synthetic lavfi video frames with deterministic
	// BT.709 color metadata so zscale/colorspace dry-run probes do not fail on
	// FFmpeg's default unspecified/unknown tags.
	synthBT709Setparams = "setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv"
)

// NormalizeProbeSubtitle validates and canonicalizes a `--probe-subtitle` value.
func NormalizeProbeSubtitle(raw string) (string, error) {
	switch v := strings.ToLower(strings.TrimSpace(raw)); v {
	case "", ProbeSubtitleAuto:
		return ProbeSubtitleAuto, nil
	case ProbeSubtitleNone, ProbeSubtitleText, ProbeSubtitleBitmap:
		return v, nil
	default:
		return "", apperrors.New(apperrors.E7005, "unsupported --probe-subtitle mode").
			WithDetails(map[string]any{
				"probe_subtitle": raw,
				"allowed":        []string{ProbeSubtitleAuto, ProbeSubtitleNone, ProbeSubtitleText, ProbeSubtitleBitmap},
			})
	}
}

// resolveSubtitleProfile decides which synthetic subtitle track (none, text, or
// bitmap) to include in a synthesized multi-track `.mkv` probe input.
func resolveSubtitleProfile(parsed *ParsedCommand, requested string) string {
	switch strings.ToLower(strings.TrimSpace(requested)) {
	case ProbeSubtitleNone, ProbeSubtitleText, ProbeSubtitleBitmap:
		return strings.ToLower(strings.TrimSpace(requested))
	}
	if parsed == nil {
		return ProbeSubtitleNone
	}

	wantsText := false
	for _, opt := range gatherAllParsedOptions(parsed) {
		lowBase := strings.ToLower(opt.baseFlag)
		lowVal := strings.ToLower(opt.value)
		lowSpec := strings.ToLower(opt.streamSpec)

		if (lowBase == "-filter_complex" || lowBase == "-lavfi") && opt.hasValue {
			if referencesSubtitleStreamInFilter(lowVal) {
				return ProbeSubtitleBitmap
			}
		}
		if (lowBase == "-c" || lowBase == "-codec" || lowBase == "-scodec") && opt.hasValue {
			if lowBase == "-scodec" || lowSpec == "s" || strings.HasPrefix(lowSpec, "s:") {
				if isBitmapSubtitleToken(lowVal) {
					return ProbeSubtitleBitmap
				}
				if lowVal != "" {
					wantsText = true
				}
			}
		}
		if lowBase == "-map" && opt.hasValue && !strings.HasPrefix(strings.TrimSpace(lowVal), "-") {
			if hasSubtitleStreamSpecifier(lowVal) {
				wantsText = true
			}
		}
	}
	if wantsText {
		return ProbeSubtitleText
	}
	return ProbeSubtitleNone
}

func referencesSubtitleStreamInFilter(lowGraph string) bool {
	var nodes []filterChainPads
	outputCounts := make(map[string]int)
	for _, ch := range splitFilterComplexChains(lowGraph) {
		for _, rawNode := range splitFilterChainNodes(ch) {
			trimmed := strings.TrimSpace(rawNode)
			if trimmed == "" {
				continue
			}
			pads := extractFilterNodePads(trimmed)
			nodes = append(nodes, pads)
			for _, outPad := range pads.outputs {
				if outPad != "" {
					outputCounts[outPad]++
				}
			}
		}
	}
	for _, pads := range nodes {
		selfOut := make(map[string]int, len(pads.outputs))
		for _, outPad := range pads.outputs {
			if outPad != "" {
				selfOut[outPad]++
			}
		}
		for _, pad := range pads.inputs {
			// Skip custom filtergraph link labels (e.g. [s] for "scaled")
			// satisfied by another filter node's output pad.
			if outputCounts[pad] > selfOut[pad] {
				continue
			}
			if hasSubtitleStreamSpecifier(pad) {
				return true
			}
		}
	}
	return false
}

// hasSubtitleStreamSpecifier reports whether an FFmpeg stream specifier or
// filtergraph input pad (such as "0:s", "0:s:0", "s:0", "0:s?") addresses a
// subtitle stream without matching metadata values (e.g. "0:m:language:spa")
// or arbitrary pad labels (e.g. "v:small").
func hasSubtitleStreamSpecifier(raw string) bool {
	clean := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), "?")
	if clean == "" {
		return false
	}
	parts := strings.Split(clean, ":")
	idx := 0
	if _, err := strconv.Atoi(parts[0]); err == nil {
		idx = 1
	}
	for i := idx; i < len(parts); i++ {
		seg := parts[i]
		if seg == "m" {
			return false
		}
		if seg == "s" {
			return true
		}
		if seg == "p" && i+1 < len(parts) {
			i++
			continue
		}
		return false
	}
	return false
}

func isBitmapSubtitleToken(val string) bool {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "hdmv_pgs_subtitle", "pgssub", "pgs", "dvdsub", "dvd_subtitle", "dvbsub", "dvb_subtitle", "xsub":
		return true
	default:
		return false
	}
}

// synthPool builds and caches single-file multi-track synthetic `.mkv` probe
// inputs per subtitle profile for the lifetime of a single check-args batch.
type synthPool struct {
	ctx     context.Context
	ffmpeg  string
	runner  ffexec.Runner
	timeout time.Duration

	sf     singleflight.Group
	mu     sync.Mutex
	dir    string
	cache  map[string]string
	failed map[string]string
}

func newSynthPool(ctx context.Context, runner ffexec.Runner, ffmpeg string, probeTimeout, cmdTimeout time.Duration) *synthPool {
	if ctx == nil {
		ctx = context.Background()
	}
	buildTimeout := probeTimeout
	if buildTimeout <= 0 {
		buildTimeout = cmdTimeout
	}
	if buildTimeout <= 0 {
		buildTimeout = defaultProbeTimeout
	}
	if buildTimeout > 15*time.Second {
		buildTimeout = 15 * time.Second
	}
	return &synthPool{
		ctx:     ctx,
		ffmpeg:  ffmpeg,
		runner:  runner,
		timeout: buildTimeout,
		cache:   make(map[string]string, 3),
		failed:  make(map[string]string, 3),
	}
}

func (p *synthPool) ensureDir() (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.dir != "" {
		return p.dir, nil
	}
	dir, err := os.MkdirTemp("", "omf-check-args-synth-*")
	if err != nil {
		return "", err
	}
	p.dir = dir
	return dir, nil
}

// Get returns a cached single-file multi-track `.mkv` path for profile
// (`none`, `text`, or `bitmap`), or a fallback reason if synthesis failed.
func (p *synthPool) Get(profile string) (string, string) {
	if p == nil || strings.TrimSpace(p.ffmpeg) == "" {
		return "", "synthetic pool unavailable"
	}
	if err := p.ctx.Err(); err != nil {
		return "", err.Error()
	}
	p.mu.Lock()
	if path, ok := p.cache[profile]; ok {
		p.mu.Unlock()
		return path, ""
	}
	if reason, ok := p.failed[profile]; ok {
		p.mu.Unlock()
		return "", reason
	}
	p.mu.Unlock()

	val, err, _ := p.sf.Do(profile, func() (any, error) {
		// Re-check cache/failed inside singleflight so a caller entering right
		// after a previous flight exits never re-synthesizes or truncates the
		// active `.mkv` file while another probe worker is reading it.
		p.mu.Lock()
		if path, ok := p.cache[profile]; ok {
			p.mu.Unlock()
			return path, nil
		}
		if reason, ok := p.failed[profile]; ok {
			p.mu.Unlock()
			return "", errors.New(reason)
		}
		p.mu.Unlock()

		path, buildErr := p.buildProfile(profile)
		if buildErr != nil {
			if p.ctx.Err() == nil {
				p.mu.Lock()
				p.failed[profile] = buildErr.Error()
				p.mu.Unlock()
			}
			return "", buildErr
		}
		p.mu.Lock()
		p.cache[profile] = path
		p.mu.Unlock()
		return path, nil
	})
	if err != nil {
		return "", err.Error()
	}
	return val.(string), ""
}

func (p *synthPool) buildProfile(profile string) (string, error) {
	if err := p.ctx.Err(); err != nil {
		return "", err
	}
	dir, err := p.ensureDir()
	if err != nil {
		return "", fmt.Errorf("create synthetic probe temp dir: %w", err)
	}
	outPath := filepath.Join(dir, "synth-"+profile+".mkv")
	tmpOut := filepath.Join(dir, "synth-"+profile+".tmp.mkv")
	args, err := buildSynthProfileArgs(profile, dir, tmpOut)
	if err != nil {
		return "", err
	}

	// Derive from the batch context so cancellation/disconnect aborts synthesis
	// promptly while keeping a bounded build timeout per profile.
	buildCtx, cancel := context.WithTimeout(p.ctx, p.timeout)
	defer cancel()

	runner := p.runner
	if runner.Timeout <= 0 || p.timeout < runner.Timeout {
		runner.Timeout = p.timeout
	}
	res, runErr := runner.Run(ffexec.WithCommandPhase(buildCtx, "check-args-synth"), p.ffmpeg, args...)
	if runErr != nil || res.ExitCode != 0 {
		_ = os.Remove(tmpOut)
		detail := strings.TrimSpace(res.Stderr)
		if detail == "" && runErr != nil {
			detail = runErr.Error()
		}
		return "", fmt.Errorf("synthesize %s probe input failed: %s", profile, summarizeProbeStderr(detail))
	}
	st, statErr := os.Stat(tmpOut)
	if statErr != nil || st.IsDir() || st.Size() <= 0 {
		_ = os.Remove(tmpOut)
		return "", fmt.Errorf("synthesized %s probe input is empty or missing", profile)
	}
	if renameErr := os.Rename(tmpOut, outPath); renameErr != nil {
		_ = os.Remove(tmpOut)
		return "", fmt.Errorf("publish %s probe input: %w", profile, renameErr)
	}
	return outPath, nil
}

func buildSynthProfileArgs(profile, dir, tmpOut string) ([]string, error) {
	args := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=160x120:rate=25:duration=0.4," + synthBT709Setparams,
		"-f", "lavfi", "-i", "sine=frequency=1000:sample_rate=48000:duration=0.4",
	}

	switch profile {
	case ProbeSubtitleText:
		srtPath := filepath.Join(dir, "sub-text.srt")
		if err := preflightverify.WriteSampleTextSubtitle(srtPath, "srt"); err != nil {
			return nil, fmt.Errorf("write sample text subtitle: %w", err)
		}
		args = append(args,
			"-i", srtPath,
			"-map", "0:v:0", "-map", "1:a:0", "-map", "2:s:0",
			"-c:v", "mpeg4", "-c:a", "pcm_s16le", "-c:s", "copy",
		)
	case ProbeSubtitleBitmap:
		supPath := filepath.Join(dir, "sub-bitmap.sup")
		if err := preflightverify.WriteSampleBitmapSubtitle(supPath); err != nil {
			return nil, fmt.Errorf("write sample bitmap subtitle: %w", err)
		}
		args = append(args,
			"-fix_sub_duration", "-i", supPath,
			"-map", "0:v:0", "-map", "1:a:0", "-map", "2:s:0",
			"-c:v", "mpeg4", "-c:a", "pcm_s16le", "-c:s", "copy",
		)
	default:
		args = append(args,
			"-map", "0:v:0", "-map", "1:a:0",
			"-c:v", "mpeg4", "-c:a", "pcm_s16le",
		)
	}
	args = append(args,
		"-color_primaries", "bt709",
		"-color_trc", "bt709",
		"-colorspace", "bt709",
		"-color_range", "tv",
		tmpOut,
	)
	return args, nil
}

// Close removes the batch-scoped synthetic temp directory after all worker
// goroutines have finished.
func (p *synthPool) Close() {
	if p == nil {
		return
	}
	p.mu.Lock()
	dir := p.dir
	p.dir = ""
	p.mu.Unlock()
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
}
