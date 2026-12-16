package capabilities

import (
	"context"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/alitto/pond/v2"
	"golang.org/x/sync/singleflight"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

// CheckArgsOptions configures `capabilities check-args`.
type CheckArgsOptions struct {
	StaticOnly   bool
	Concurrency  int
	ProbeTimeout time.Duration
}

type parsedCmdOption struct {
	tokIdx      int
	valTokIdx   int // -1 if no separate value token
	flag        string
	baseFlag    string
	streamSpec  string
	value       string
	hasValue    bool
	section     string // global | input | output
	inputNumber int
}

type parsedInputSection struct {
	path   string
	tokIdx int
	opts   []parsedCmdOption
}

type parsedFFmpegCmd struct {
	raw              string
	hadBinary        bool
	tokens           []string
	mode             string // full | partial
	globalOpts       []parsedCmdOption
	inputs           []parsedInputSection
	outputOpts       []parsedCmdOption
	outputs          []string
	lastOutputTokIdx int
}

// checkArgsCatalog caches FFmpeg capability lists and component help threadsafely
// across concurrent check-args workers.
type checkArgsCatalog struct {
	collector *Collector
	opts      Options

	encoders   map[string]model.CapabilityEntry
	decoders   map[string]model.CapabilityEntry
	filters    map[string]model.CapabilityEntry
	muxers     map[string]model.CapabilityEntry
	demuxers   map[string]model.CapabilityEntry
	hwaccels   map[string]model.CapabilityEntry
	pixFmts    map[string]model.CapabilityEntry
	bsfs       map[string]model.CapabilityEntry
	sampleFmts map[string]model.CapabilityEntry
	layouts    map[string]model.CapabilityEntry

	encoderNames []string
	decoderNames []string
	filterNames  []string
	muxerNames   []string
	demuxerNames []string
	hwaccelNames []string
	pixFmtNames  []string
	bsfNames     []string

	knownFlags   map[string]bool
	allFlagNames []string

	helpMu   sync.RWMutex
	helpMemo map[string]model.CapabilityHelpData
	helpSF   singleflight.Group

	fingerprint string
	cacheHit    bool
}

var (
	// Common FFmpeg flags that always take a value (in addition to non-boolean options in -h full).
	knownValueFlags = map[string]bool{
		"-i": true, "-f": true, "-c": true, "-codec": true, "-vcodec": true, "-acodec": true, "-scodec": true,
		"-b": true, "-vb": true, "-ab": true, "-r": true, "-s": true, "-t": true, "-to": true, "-ss": true,
		"-vf": true, "-af": true, "-filter": true, "-filter_complex": true, "-lavfi": true, "-filter_script": true,
		"-map": true, "-pix_fmt": true, "-hwaccel": true, "-hwaccel_device": true, "-hwaccel_output_format": true,
		"-init_hw_device": true, "-filter_hw_device": true, "-preset": true, "-crf": true, "-cq": true, "-qp": true,
		"-profile": true, "-level": true, "-tune": true, "-g": true, "-bf": true, "-maxrate": true, "-minrate": true,
		"-bufsize": true, "-ac": true, "-ar": true, "-channel_layout": true, "-ch_layout": true, "-sample_fmt": true,
		"-threads": true, "-loglevel": true, "-v": true, "-bsf": true, "-movflags": true, "-metadata": true,
		"-disposition": true, "-frames": true, "-vframes": true, "-aframes": true, "-dframes": true,
		"-aspect": true, "-q": true, "-qscale": true, "-qmin": true, "-qmax": true, "-rc_mode": true,
		"-color_primaries": true, "-color_trc": true, "-colorspace": true, "-color_range": true,
		"-sws_flags": true, "-probesize": true, "-analyzeduration": true, "-fflags": true, "-flags": true,
		"-x264-params": true, "-x265-params": true, "-svtav1-params": true, "-aom-params": true,
		"-progress": true, "-strict": true, "-fps_mode": true, "-vsync": true, "-async": true,
		"-max_muxing_queue_size": true, "-muxdelay": true, "-muxpreload": true, "-stream_loop": true,
		"-itsoffset": true, "-map_metadata": true, "-map_chapters": true, "-tag": true, "-vtag": true, "-atag": true,
		"-pass": true, "-passlogfile": true, "-rc": true, "-rc-lookahead": true, "-spatial-aq": true,
		"-temporal-aq": true, "-aq-strength": true, "-look_ahead": true, "-global_quality": true,
		"-compression_level": true, "-cpu-used": true, "-deadline": true, "-speed": true, "-quality": true,
		"-usage": true, "-coder": true, "-loopfilter": true, "-allow_skip_frames": true, "-max_nal_size": true,
		"-f_strict": true, "-sub_charenc": true, "-fix_sub_duration": false,
	}

	inputOnlyHWFlags = map[string]bool{
		"-hwaccel":               true,
		"-hwaccel_device":        true,
		"-hwaccel_output_format": true,
	}

	globalSafeFlags = map[string]bool{
		"-y": true, "-n": true, "-hide_banner": true, "-loglevel": true, "-v": true,
		"-nostats": true, "-stats": true, "-nostdin": true, "-report": true,
		"-progress": true, "-benchmark": true, "-init_hw_device": true, "-filter_hw_device": true,
		"-filter_complex": true, "-lavfi": true, "-threads": true, "-max_error_rate": true,
		"-xerror": true, "-abort_on": true, "-ignore_unknown": true, "-copy_unknown": true,
	}

	// Well-known encoder-specific option mismatches so we can give crisp, actionable advice.
	encoderSpecificHints = map[string]map[string]string{
		"libopenh264": {
			"-preset": "libopenh264 does not support -preset; remove -preset and control rate via -b:v / -maxrate / -rc_mode (e.g. -rc_mode bitrate).",
			"-crf":    "libopenh264 does not support -crf; use -b:v <bitrate> or -rc_mode quality / bitrate instead.",
		},
		"h264_nvenc": {
			"-crf": "h264_nvenc uses -cq (constant quality) with -rc vbr instead of -crf (e.g. -rc vbr -cq 23 -b:v 0).",
		},
		"hevc_nvenc": {
			"-crf": "hevc_nvenc uses -cq (constant quality) with -rc vbr instead of -crf (e.g. -rc vbr -cq 24 -b:v 0).",
		},
		"av1_nvenc": {
			"-crf": "av1_nvenc uses -cq (constant quality) with -rc vbr instead of -crf (e.g. -rc vbr -cq 28 -b:v 0).",
		},
		"h264_qsv": {
			"-crf": "h264_qsv uses -global_quality instead of -crf (e.g. -global_quality 23).",
		},
		"hevc_qsv": {
			"-crf": "hevc_qsv uses -global_quality instead of -crf (e.g. -global_quality 24).",
		},
		"h264_amf": {
			"-crf": "h264_amf does not support -crf; use -rc cqp -qp_i 22 -qp_p 22 or -b:v <bitrate>.",
		},
		"hevc_amf": {
			"-crf": "hevc_amf does not support -crf; use -rc cqp -qp_i 24 -qp_p 24 or -b:v <bitrate>.",
		},
	}
)

// CheckArgs validates one or more full or partial FFmpeg command lines
// concurrently using real FFmpeg capabilities and (by default) a fast live
// dry-run probe.
func (c *Collector) CheckArgs(
	ctx context.Context,
	opts Options,
	commands []string,
	checkOpts CheckArgsOptions,
) (model.CapabilityCheckArgsData, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := validateCollectorInstallation(opts.Installation); err != nil {
		return model.CapabilityCheckArgsData{}, err
	}

	cleaned := make([]string, 0, len(commands))
	for _, cmd := range commands {
		if trimmed := strings.TrimSpace(cmd); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) == 0 {
		return model.CapabilityCheckArgsData{}, apperrors.New(apperrors.E7001,
			"at least one FFmpeg command or argument snippet is required").
			WithDetails(map[string]any{"examples": []string{
				`one-more-ffmpeg capabilities check-args "ffmpeg -i in.mp4 -c:v libx264 -c:a aac out.mp4"`,
				`one-more-ffmpeg capabilities check-args -vf yadif,crop=640:480,round=down`,
				`one-more-ffmpeg capabilities check-args --cmd "ffmpeg -i in.mp4 -c:v flv out.mp4" --cmd "ffmpeg -i in.mp4 -c:v libx264 out.mp4"`,
			}})
	}

	concurrency := checkOpts.Concurrency
	if concurrency <= 0 {
		concurrency = min(max(runtime.NumCPU(), 2), 8)
	}
	if concurrency > len(cleaned) {
		concurrency = len(cleaned)
	}

	cat, warnings, err := c.buildCheckArgsCatalog(ctx, opts, concurrency)
	if err != nil {
		return model.CapabilityCheckArgsData{}, err
	}
	if opts.Installation.FFplay == "" {
		warnings = append(warnings, newWarning(apperrors.W1001, "ffplay is missing", nil))
	}

	results := make([]model.CheckArgsCommandResult, len(cleaned))
	pool := pond.NewPool(concurrency)
	defer pool.StopAndWait()
	group := pool.NewGroupContext(ctx)

	for i, rawCmd := range cleaned {
		idx := i
		cmdText := rawCmd
		group.Submit(func() {
			results[idx] = c.checkSingleCommand(ctx, opts, cat, idx, cmdText, checkOpts)
		})
	}
	_ = group.Wait()

	validCount := 0
	for _, r := range results {
		if r.Valid {
			validCount++
		}
	}

	return model.CapabilityCheckArgsData{
		Schema:         model.CapabilityCheckArgsSchema,
		InstallationID: opts.Installation.ID,
		Fingerprint:    cat.fingerprint,
		StaticOnly:     checkOpts.StaticOnly,
		Concurrency:    concurrency,
		Total:          len(results),
		Valid:          validCount,
		Invalid:        len(results) - validCount,
		Results:        results,
		Warnings:       warnings,
	}.Normalize(), nil
}

func (c *Collector) buildCheckArgsCatalog(ctx context.Context, opts Options, concurrency int) (*checkArgsCatalog, []model.Warning, error) {
	cat := &checkArgsCatalog{
		collector:  c,
		opts:       opts,
		encoders:   map[string]model.CapabilityEntry{},
		decoders:   map[string]model.CapabilityEntry{},
		filters:    map[string]model.CapabilityEntry{},
		muxers:     map[string]model.CapabilityEntry{},
		demuxers:   map[string]model.CapabilityEntry{},
		hwaccels:   map[string]model.CapabilityEntry{},
		pixFmts:    map[string]model.CapabilityEntry{},
		bsfs:       map[string]model.CapabilityEntry{},
		sampleFmts: map[string]model.CapabilityEntry{},
		layouts:    map[string]model.CapabilityEntry{},
		knownFlags: map[string]bool{},
		helpMemo:   map[string]model.CapabilityHelpData{},
		cacheHit:   true,
	}

	kinds := []string{"encoders", "decoders", "filters", "muxers", "demuxers", "hwaccels", "pixel_formats", "bsfs", "sample_formats", "channel_layouts"}
	lists := make(map[string]model.CapabilityListData, len(kinds))
	var fullHelp model.CapabilityHelpData
	var mu sync.Mutex
	var firstErr error

	pool := pond.NewPool(max(concurrency, 4))
	defer pool.StopAndWait()
	group := pool.NewGroupContext(ctx)

	for _, kind := range kinds {
		k := kind
		group.Submit(func() {
			list, err := c.CollectList(ctx, opts, k)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				return
			}
			lists[k] = list
		})
	}
	group.Submit(func() {
		helpData, err := c.CollectHelp(ctx, opts, "full")
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			// Fallback to long if full is unavailable (e.g. minimal fake FFmpeg).
			if fallback, fErr := c.CollectHelp(ctx, opts, "long"); fErr == nil {
				fullHelp = fallback
				return
			}
			return
		}
		fullHelp = helpData
	})
	_ = group.Wait()

	if firstErr != nil {
		return nil, nil, firstErr
	}

	var warnings []model.Warning
	loadMap := func(kind string, dst map[string]model.CapabilityEntry) []string {
		list, ok := lists[kind]
		if !ok {
			return nil
		}
		if cat.fingerprint == "" && list.Fingerprint != "" {
			cat.fingerprint = list.Fingerprint
		}
		if !list.CacheHit {
			cat.cacheHit = false
		}
		names := make([]string, 0, len(list.Entries))
		for _, e := range list.Entries {
			low := strings.ToLower(strings.TrimSpace(e.Name))
			if low == "" {
				continue
			}
			dst[low] = e
			names = append(names, e.Name)
		}
		return names
	}

	cat.encoderNames = loadMap("encoders", cat.encoders)
	cat.decoderNames = loadMap("decoders", cat.decoders)
	cat.filterNames = loadMap("filters", cat.filters)
	cat.muxerNames = loadMap("muxers", cat.muxers)
	cat.demuxerNames = loadMap("demuxers", cat.demuxers)
	cat.hwaccelNames = loadMap("hwaccels", cat.hwaccels)
	cat.pixFmtNames = loadMap("pixel_formats", cat.pixFmts)
	cat.bsfNames = loadMap("bsfs", cat.bsfs)
	_ = loadMap("sample_formats", cat.sampleFmts)
	_ = loadMap("channel_layouts", cat.layouts)

	// Populate known flags from -h full + curated common CLI flags.
	for flag := range knownNoValueFlags {
		cat.knownFlags[flag] = true
	}
	for flag := range knownValueFlags {
		cat.knownFlags[flag] = true
	}
	for _, opt := range fullHelp.Options {
		name := strings.TrimSpace(opt.Name)
		if name == "" {
			continue
		}
		// Option names may be "-flag" or "option_name" (AVOption).
		base := strings.ToLower(name)
		if !strings.HasPrefix(base, "-") {
			base = "-" + base
		}
		// Strip stream specifier suffix if any (e.g. "-c[:stream_specifier]" -> "-c").
		if idx := strings.IndexAny(base, "[: "); idx > 1 {
			base = base[:idx]
		}
		cat.knownFlags[base] = true
	}
	cat.allFlagNames = make([]string, 0, len(cat.knownFlags))
	for flag := range cat.knownFlags {
		cat.allFlagNames = append(cat.allFlagNames, flag)
	}
	slices.Sort(cat.allFlagNames)
	if cat.fingerprint == "" {
		cat.fingerprint = fullHelp.Fingerprint
	}
	return cat, warnings, nil
}

func (cat *checkArgsCatalog) helpTopic(ctx context.Context, topic string) (model.CapabilityHelpData, bool) {
	key := NormalizeHelpTopic(topic)
	cat.helpMu.RLock()
	if cached, ok := cat.helpMemo[key]; ok {
		cat.helpMu.RUnlock()
		return cached, cached.Found
	}
	cat.helpMu.RUnlock()

	v, err, _ := cat.helpSF.Do(key, func() (any, error) {
		return cat.collector.CollectHelp(ctx, cat.opts, key)
	})
	if err != nil {
		return model.CapabilityHelpData{}, false
	}
	data := v.(model.CapabilityHelpData)
	cat.helpMu.Lock()
	cat.helpMemo[key] = data
	cat.helpMu.Unlock()
	return data, data.Found
}

func (c *Collector) checkSingleCommand(
	ctx context.Context,
	opts Options,
	cat *checkArgsCatalog,
	idx int,
	rawCmd string,
	checkOpts CheckArgsOptions,
) model.CheckArgsCommandResult {
	res := model.CheckArgsCommandResult{
		Index:       idx,
		Command:     rawCmd,
		Mode:        "partial",
		ProbeStatus: "skipped",
		CacheHit:    cat.cacheHit,
		Diagnostics: []model.CheckArgsDiagnostic{},
	}

	rawTokens, err := tokenizeFFmpegCommand(rawCmd)
	if err != nil {
		res.Diagnostics = append(res.Diagnostics, model.CheckArgsDiagnostic{
			Severity:   "error",
			Code:       "syntax_error",
			Message:    "Failed to parse command line syntax: " + err.Error(),
			Suggestion: "Check for unmatched single/double quotes or trailing escape characters.",
		})
		return res
	}
	tokens, hadBinary := stripLeadingFFmpegBinary(rawTokens)
	if len(tokens) == 0 {
		res.Diagnostics = append(res.Diagnostics, model.CheckArgsDiagnostic{
			Severity:   "error",
			Code:       "syntax_error",
			Message:    "Command contains no FFmpeg arguments.",
			Suggestion: "Provide FFmpeg flags or a full command, e.g. `ffmpeg -i in.mp4 -c:v libx264 out.mp4`.",
		})
		return res
	}

	parsed := parseFFmpegCommand(rawCmd, hadBinary, tokens)
	res.Mode = parsed.mode

	diags, suggTokens, hasSuggestion, fatalStatic := c.analyzeParsedCommand(ctx, opts, cat, parsed)
	res.Diagnostics = append(res.Diagnostics, diags...)
	res.StaticValid = !hasErrorDiagnostics(res.Diagnostics)

	// Decide whether to run live FFmpeg short-chain dry-run probe.
	if !checkOpts.StaticOnly && !fatalStatic {
		probeTimeout := checkOpts.ProbeTimeout
		if probeTimeout <= 0 {
			probeTimeout = opts.CommandTimeout
		}
		outcome := c.runCheckArgsLiveProbe(ctx, opts.Installation.FFmpeg, probeTimeout, parsed, cat)
		res.ProbeStatus = outcome.Status
		res.ProbeCommand = outcome.ProbeCommand
		res.ProbeDurationMs = outcome.DurationMs
		res.ProbeStderr = outcome.StderrSummary
		res.RawProbeStderr = outcome.RawStderr
		if len(outcome.Diagnostics) > 0 {
			res.Diagnostics = append(res.Diagnostics, outcome.Diagnostics...)
		}
		if len(outcome.SuggestedReplace) > 0 {
			for tokIdx, repl := range outcome.SuggestedReplace {
				if tokIdx >= 0 && tokIdx < len(suggTokens) {
					suggTokens[tokIdx] = repl
					hasSuggestion = true
				}
			}
		}
	}

	if hasSuggestion {
		suggested := formatSuggestedFFmpegCommand(hadBinary, suggTokens)
		if suggested != "" && suggested != strings.TrimSpace(rawCmd) {
			res.SuggestedCommand = suggested
		}
	}
	res.Valid = !hasErrorDiagnostics(res.Diagnostics) && res.ProbeStatus != "failed"
	return res.Normalize()
}

func parseFFmpegCommand(raw string, hadBinary bool, tokens []string) *parsedFFmpegCmd {
	p := &parsedFFmpegCmd{
		raw:              raw,
		hadBinary:        hadBinary,
		tokens:           tokens,
		mode:             "partial",
		lastOutputTokIdx: -1,
	}

	// Find all `-i` indices first so we know whether this is a full command.
	hasInput := false
	for i := 0; i < len(tokens); i++ {
		if tokens[i] == "-i" {
			hasInput = true
			break
		}
	}
	if hadBinary || hasInput {
		p.mode = "full"
	}

	var pendingInputOpts []parsedCmdOption
	seenAnyInput := false
	inputNum := 0

	for i := 0; i < len(tokens); {
		tok := tokens[i]
		if !strings.HasPrefix(tok, "-") || tok == "-" {
			// Positional token -> output target (when after inputs or at end).
			p.outputs = append(p.outputs, tok)
			p.lastOutputTokIdx = i
			i++
			continue
		}

		// Handle `-i <input>`
		if tok == "-i" {
			opt := parsedCmdOption{tokIdx: i, valTokIdx: -1, flag: "-i", baseFlag: "-i", section: "input", inputNumber: inputNum}
			path := ""
			if i+1 < len(tokens) && !isFFmpegFlagToken(tokens[i+1]) {
				path = tokens[i+1]
				opt.valTokIdx = i + 1
				opt.value = path
				opt.hasValue = true
				i += 2
			} else {
				i++
			}
			// Split pending options into truly global vs input-specific.
			var thisInputOpts []parsedCmdOption
			for _, po := range pendingInputOpts {
				if !seenAnyInput && globalSafeFlags[strings.ToLower(po.baseFlag)] {
					po.section = "global"
					p.globalOpts = append(p.globalOpts, po)
				} else {
					po.section = "input"
					po.inputNumber = inputNum
					thisInputOpts = append(thisInputOpts, po)
				}
			}
			pendingInputOpts = nil
			p.inputs = append(p.inputs, parsedInputSection{
				path:   path,
				tokIdx: opt.tokIdx,
				opts:   thisInputOpts,
			})
			seenAnyInput = true
			inputNum++
			continue
		}

		flagTok, val, hasVal, valIdx := tok, "", false, -1
		if fPart, vPart, ok := strings.Cut(tok, "="); ok && fPart != "-" && fPart != "--" {
			flagTok, val, hasVal = fPart, vPart, true
			i++
		} else {
			base := splitFlagBase(flagTok)
			i++
			if !knownNoValueFlags[strings.ToLower(base)] && i < len(tokens) && !isFFmpegFlagToken(tokens[i]) {
				val, hasVal, valIdx = tokens[i], true, i
				i++
			}
		}

		base, spec := splitFlagBaseAndSpec(flagTok)
		opt := parsedCmdOption{
			tokIdx:     i - 1,
			valTokIdx:  valIdx,
			flag:       flagTok,
			baseFlag:   base,
			streamSpec: spec,
			value:      val,
			hasValue:   hasVal,
		}
		if hasVal && valIdx >= 0 {
			opt.tokIdx = valIdx - 1
		}

		if !hasInput {
			if globalSafeFlags[strings.ToLower(base)] {
				opt.section = "global"
				p.globalOpts = append(p.globalOpts, opt)
			} else {
				opt.section = "output"
				p.outputOpts = append(p.outputOpts, opt)
			}
		} else if !seenAnyInput {
			pendingInputOpts = append(pendingInputOpts, opt)
		} else {
			// Look ahead: if there's another `-i` later, these belong to the next input!
			if hasAnotherInput(tokens[i:]) {
				pendingInputOpts = append(pendingInputOpts, opt)
			} else {
				opt.section = "output"
				p.outputOpts = append(p.outputOpts, opt)
			}
		}
	}

	// Any trailing pending options belong to output.
	for _, po := range pendingInputOpts {
		po.section = "output"
		p.outputOpts = append(p.outputOpts, po)
	}
	return p
}

func hasAnotherInput(rest []string) bool {
	return slices.Contains(rest, "-i")
}

func splitFlagBase(flag string) string {
	b, _ := splitFlagBaseAndSpec(flag)
	return b
}

func splitFlagBaseAndSpec(flag string) (string, string) {
	if idx := strings.IndexByte(flag, ':'); idx > 1 {
		return flag[:idx], flag[idx+1:]
	}
	return flag, ""
}

func (c *Collector) analyzeParsedCommand(
	ctx context.Context,
	opts Options,
	cat *checkArgsCatalog,
	parsed *parsedFFmpegCmd,
) ([]model.CheckArgsDiagnostic, []string, bool, bool) {
	var diags []model.CheckArgsDiagnostic
	suggTokens := slices.Clone(parsed.tokens)
	hasSuggestion := false
	fatalStatic := false

	// Check empty `-i` path in full commands.
	for _, inp := range parsed.inputs {
		if strings.TrimSpace(inp.path) == "" {
			diags = append(diags, model.CheckArgsDiagnostic{
				Severity:   "error",
				Code:       "missing_value",
				Token:      "-i",
				Message:    "Input flag `-i` is missing a file path or source.",
				Suggestion: "Specify an input path after `-i`, e.g. `-i input.mp4`.",
				DocsURL:    FFmpegDocsIndexURL,
			})
			fatalStatic = true
		}
	}

	// Collect selected output encoders so we can validate encoder-specific options.
	outputEncoders := make([]string, 0, 2)
	for _, opt := range parsed.outputOpts {
		base := strings.ToLower(opt.baseFlag)
		if (base == "-c" || base == "-codec" || base == "-vcodec" || base == "-acodec" || base == "-scodec") &&
			opt.hasValue && !strings.EqualFold(opt.value, "copy") {
			outputEncoders = append(outputEncoders, opt.value)
		}
	}
	encoderAVOpts := map[string]bool{}
	for _, enc := range outputEncoders {
		if helpData, ok := cat.helpTopic(ctx, "encoder="+enc); ok {
			for _, o := range helpData.Options {
				name := strings.ToLower(strings.TrimSpace(o.Name))
				if name != "" {
					if !strings.HasPrefix(name, "-") {
						name = "-" + name
					}
					encoderAVOpts[name] = true
				}
			}
		}
	}

	// Gather all options in order to validate.
	allOpts := make([]parsedCmdOption, 0, len(parsed.globalOpts)+len(parsed.outputOpts)+4)
	allOpts = append(allOpts, parsed.globalOpts...)
	for _, inp := range parsed.inputs {
		allOpts = append(allOpts, inp.opts...)
	}
	allOpts = append(allOpts, parsed.outputOpts...)

	// Track whether we should move misplaced `-hwaccel` before `-i`.
	var moveBeforeInput []parsedCmdOption

	for _, opt := range allOpts {
		baseLow := strings.ToLower(opt.baseFlag)

		// 1. Flag existence check.
		if !cat.knownFlags[baseLow] && !encoderAVOpts[baseLow] {
			cands := closestMatches(baseLow, cat.allFlagNames, 3)
			sugg := "Check FFmpeg option spelling via `one-more-ffmpeg capabilities common-args " + opt.flag + "`."
			if len(cands) > 0 {
				sugg = fmt.Sprintf("Did you mean %s?", strings.Join(cands, ", "))
				if opt.tokIdx >= 0 && opt.tokIdx < len(suggTokens) {
					repl := cands[0]
					if opt.streamSpec != "" {
						repl += ":" + opt.streamSpec
					}
					suggTokens[opt.tokIdx] = repl
					hasSuggestion = true
				}
			}
			diags = append(diags, model.CheckArgsDiagnostic{
				Severity:   "error",
				Code:       "unknown_flag",
				Token:      opt.flag,
				Message:    fmt.Sprintf("Unrecognized FFmpeg option %q.", opt.flag),
				Suggestion: sugg,
				Candidates: cands,
				DocsURL:    FFmpegDocsIndexURL,
			})
			fatalStatic = true
			continue
		}

		// 2. Missing value on known value-taking flags.
		if knownValueFlags[baseLow] && !opt.hasValue {
			diags = append(diags, model.CheckArgsDiagnostic{
				Severity:   "error",
				Code:       "missing_value",
				Token:      opt.flag,
				Message:    fmt.Sprintf("Option %q requires a value.", opt.flag),
				Suggestion: fmt.Sprintf("Provide a value immediately after %s.", opt.flag),
				DocsURL:    FFmpegDocsIndexURL,
			})
			fatalStatic = true
			continue
		}

		// 3. Flag placement check: `-hwaccel*` placed after `-i`.
		if opt.section == "output" && len(parsed.inputs) > 0 && inputOnlyHWFlags[baseLow] {
			diags = append(diags, model.CheckArgsDiagnostic{
				Severity:   "error",
				Code:       "flag_placement",
				Token:      strings.TrimSpace(opt.flag + " " + opt.value),
				Message:    fmt.Sprintf("%q is an input (decoding) option but was placed after `-i`.", opt.flag),
				Suggestion: fmt.Sprintf("Move `%s %s` before `-i %s`.", opt.flag, opt.value, parsed.inputs[0].path),
				DocsURL:    FFmpegDocsIndexURL,
			})
			moveBeforeInput = append(moveBeforeInput, opt)
			fatalStatic = true
		}

		// 4. Component validation.
		switch baseLow {
		case "-c", "-codec", "-vcodec", "-acodec", "-scodec":
			if !opt.hasValue || strings.EqualFold(opt.value, "copy") {
				break
			}
			valLow := strings.ToLower(opt.value)
			if opt.section == "input" {
				// Before `-i`, `-c:v` selects a decoder!
				if _, ok := cat.decoders[valLow]; !ok {
					if _, isEnc := cat.encoders[valLow]; isEnc {
						diags = append(diags, model.CheckArgsDiagnostic{
							Severity:   "error",
							Code:       "flag_placement",
							Token:      opt.flag + " " + opt.value,
							Message:    fmt.Sprintf("%q is an encoder, but `%s %s` was placed before `-i` (which selects a decoder).", opt.value, opt.flag, opt.value),
							Suggestion: fmt.Sprintf("Move `%s %s` after `-i` to select it as an output encoder.", opt.flag, opt.value),
							DocsURL:    FFmpegCodecsDocsURL,
						})
						fatalStatic = true
					} else {
						cands := closestMatches(opt.value, cat.decoderNames, 3)
						diags = append(diags, model.CheckArgsDiagnostic{
							Severity:   "error",
							Code:       "unknown_decoder",
							Token:      opt.value,
							Message:    fmt.Sprintf("Decoder %q is not declared by this FFmpeg build.", opt.value),
							Suggestion: buildCandidateSuggestion("decoder", opt.value, cands),
							Candidates: cands,
							DocsURL:    FFmpegCodecsDocsURL,
						})
						if len(cands) > 0 && opt.valTokIdx >= 0 && opt.valTokIdx < len(suggTokens) {
							suggTokens[opt.valTokIdx] = cands[0]
							hasSuggestion = true
						}
						fatalStatic = true
					}
				}
			} else {
				// Output encoder check.
				if _, ok := cat.encoders[valLow]; !ok {
					cands := closestMatches(opt.value, cat.encoderNames, 3)
					diags = append(diags, model.CheckArgsDiagnostic{
						Severity:   "error",
						Code:       "unknown_encoder",
						Token:      opt.value,
						Message:    fmt.Sprintf("Encoder %q is not declared by this FFmpeg build.", opt.value),
						Suggestion: buildCandidateSuggestion("encoder", opt.value, cands),
						Candidates: cands,
						DocsURL:    FFmpegCodecsDocsURL,
					})
					if len(cands) > 0 && opt.valTokIdx >= 0 && opt.valTokIdx < len(suggTokens) {
						suggTokens[opt.valTokIdx] = cands[0]
						hasSuggestion = true
					}
					fatalStatic = true
				}
			}

		case "-f":
			if !opt.hasValue {
				break
			}
			valLow := strings.ToLower(opt.value)
			if opt.section == "input" {
				if _, ok := cat.demuxers[valLow]; !ok && valLow != "lavfi" {
					cands := closestMatches(opt.value, cat.demuxerNames, 3)
					diags = append(diags, model.CheckArgsDiagnostic{
						Severity:   "error",
						Code:       "unknown_format",
						Token:      opt.value,
						Message:    fmt.Sprintf("Input format (demuxer) %q is not declared by this FFmpeg build.", opt.value),
						Suggestion: buildCandidateSuggestion("demuxer", opt.value, cands),
						Candidates: cands,
						DocsURL:    FFmpegFormatsDocsURL,
					})
					if len(cands) > 0 && opt.valTokIdx >= 0 && opt.valTokIdx < len(suggTokens) {
						suggTokens[opt.valTokIdx] = cands[0]
						hasSuggestion = true
					}
					fatalStatic = true
				}
			} else {
				if _, ok := cat.muxers[valLow]; !ok {
					cands := closestMatches(opt.value, cat.muxerNames, 3)
					diags = append(diags, model.CheckArgsDiagnostic{
						Severity:   "error",
						Code:       "unknown_format",
						Token:      opt.value,
						Message:    fmt.Sprintf("Output format (muxer) %q is not declared by this FFmpeg build.", opt.value),
						Suggestion: buildCandidateSuggestion("muxer", opt.value, cands),
						Candidates: cands,
						DocsURL:    FFmpegFormatsDocsURL,
					})
					if len(cands) > 0 && opt.valTokIdx >= 0 && opt.valTokIdx < len(suggTokens) {
						suggTokens[opt.valTokIdx] = cands[0]
						hasSuggestion = true
					}
					fatalStatic = true
				}
			}

		case "-hwaccel":
			if !opt.hasValue || strings.EqualFold(opt.value, "none") || strings.EqualFold(opt.value, "auto") {
				break
			}
			if _, ok := cat.hwaccels[strings.ToLower(opt.value)]; !ok {
				cands := closestMatches(opt.value, cat.hwaccelNames, 3)
				diags = append(diags, model.CheckArgsDiagnostic{
					Severity:   "error",
					Code:       "unknown_hwaccel",
					Token:      opt.value,
					Message:    fmt.Sprintf("Hardware acceleration method %q is not declared by this FFmpeg build.", opt.value),
					Suggestion: buildCandidateSuggestion("hwaccel", opt.value, cands),
					Candidates: cands,
					DocsURL:    FFmpegDocsIndexURL,
				})
				if len(cands) > 0 && opt.valTokIdx >= 0 && opt.valTokIdx < len(suggTokens) {
					suggTokens[opt.valTokIdx] = cands[0]
					hasSuggestion = true
				}
				fatalStatic = true
			}

		case "-pix_fmt":
			if !opt.hasValue {
				break
			}
			valClean := strings.TrimPrefix(strings.ToLower(opt.value), "+")
			if _, ok := cat.pixFmts[valClean]; !ok {
				cands := closestMatches(valClean, cat.pixFmtNames, 3)
				diags = append(diags, model.CheckArgsDiagnostic{
					Severity:   "error",
					Code:       "unknown_pix_fmt",
					Token:      opt.value,
					Message:    fmt.Sprintf("Pixel format %q is not declared by this FFmpeg build.", opt.value),
					Suggestion: buildCandidateSuggestion("pixel format", opt.value, cands),
					Candidates: cands,
					DocsURL:    FFmpegDocsIndexURL,
				})
				if len(cands) > 0 && opt.valTokIdx >= 0 && opt.valTokIdx < len(suggTokens) {
					suggTokens[opt.valTokIdx] = cands[0]
					hasSuggestion = true
				}
				fatalStatic = true
			}

		case "-bsf":
			if !opt.hasValue {
				break
			}
			for bsf := range strings.SplitSeq(opt.value, ",") {
				bsfName := strings.TrimSpace(strings.SplitN(bsf, "=", 2)[0])
				if bsfName == "" {
					continue
				}
				if _, ok := cat.bsfs[strings.ToLower(bsfName)]; !ok {
					cands := closestMatches(bsfName, cat.bsfNames, 3)
					diags = append(diags, model.CheckArgsDiagnostic{
						Severity:   "error",
						Code:       "unknown_bsf",
						Token:      bsfName,
						Message:    fmt.Sprintf("Bitstream filter %q is not declared by this FFmpeg build.", bsfName),
						Suggestion: buildCandidateSuggestion("bitstream filter", bsfName, cands),
						Candidates: cands,
						DocsURL:    FFmpegDocsIndexURL,
					})
					fatalStatic = true
				}
			}

		case "-vf", "-af", "-filter", "-filter_complex", "-lavfi":
			if !opt.hasValue {
				break
			}
			fgDiags, rewritten, changed, fgFatal := c.analyzeFiltergraphArg(ctx, opts, cat, opt.value)
			diags = append(diags, fgDiags...)
			if changed && opt.valTokIdx >= 0 && opt.valTokIdx < len(suggTokens) {
				suggTokens[opt.valTokIdx] = rewritten
				hasSuggestion = true
			}
			if fgFatal {
				fatalStatic = true
			}
		}

		// 5. Encoder-specific option incompatibility hints (e.g. -crf on h264_nvenc, -preset on libopenh264).
		if opt.section == "output" {
			for _, enc := range outputEncoders {
				if hints, ok := encoderSpecificHints[strings.ToLower(enc)]; ok {
					if hint, bad := hints[baseLow]; bad {
						diags = append(diags, model.CheckArgsDiagnostic{
							Severity:   "warning",
							Code:       "invalid_encoder_option",
							Token:      opt.flag,
							Message:    fmt.Sprintf("Option %q is not supported by encoder %q.", opt.flag, enc),
							Suggestion: hint,
							DocsURL:    DocsURLForTopic("encoder=" + enc),
						})
					}
				}
			}
		}
	}

	// Apply `-hwaccel` move-before-`-i` rewrite to suggested tokens if requested.
	if len(moveBeforeInput) > 0 && len(parsed.inputs) > 0 {
		suggTokens = moveOptionsBeforeToken(suggTokens, moveBeforeInput, parsed.inputs[0].tokIdx)
		hasSuggestion = true
	}

	return diags, suggTokens, hasSuggestion, fatalStatic
}

func (c *Collector) analyzeFiltergraphArg(
	ctx context.Context,
	opts Options,
	cat *checkArgsCatalog,
	graph string,
) ([]model.CheckArgsDiagnostic, string, bool, bool) {
	inspectData, err := c.InspectExpression(ctx, opts, []string{"-vf", graph})
	if err != nil {
		return []model.CheckArgsDiagnostic{{
			Severity:   "error",
			Code:       "invalid_filter_option",
			Token:      graph,
			Message:    "Failed to parse filtergraph: " + err.Error(),
			Suggestion: "Verify filterchain syntax (`,` separates filters, `:` separates filter options, `;` separates chains).",
			DocsURL:    FFmpegFiltersDocsURL,
		}}, graph, false, true
	}

	var diags []model.CheckArgsDiagnostic
	rewritten := graph
	changed := false
	fatal := false

	for _, item := range inspectData.Items {
		for _, node := range item.Filters {
			if !node.Found {
				fatal = true
				cands := closestMatches(node.Name, cat.filterNames, 3)
				sugg := node.Hint
				if sugg == "" {
					sugg = buildCandidateSuggestion("filter", node.Name, cands)
				}
				diags = append(diags, model.CheckArgsDiagnostic{
					Severity:   "error",
					Code:       "unknown_filter",
					Token:      node.Raw,
					Message:    fmt.Sprintf("Filter %q is not declared by this FFmpeg build.", node.Name),
					Suggestion: sugg,
					Candidates: cands,
					DocsURL:    FFmpegFiltersDocsURL,
				})
				// Auto-fix known misplaced filter option such as `,round=down` -> `,fps=15:round=down`.
				if ref, ok := knownFilterOptionRefs[strings.ToLower(node.Name)]; ok && ref.example != "" {
					fixed := strings.Replace(rewritten, node.Raw, ref.example, 1)
					if fixed != rewritten {
						rewritten = fixed
						changed = true
					}
				} else if len(cands) > 0 {
					fixed := strings.Replace(rewritten, node.Name, cands[0], 1)
					if fixed != rewritten {
						rewritten = fixed
						changed = true
					}
				}
				continue
			}

			for _, p := range node.Params {
				if p.Matched {
					continue
				}
				fatal = true
				sugg := p.Note
				if sugg == "" {
					sugg = fmt.Sprintf("Check supported options for filter %q with `one-more-ffmpeg capabilities topic filter=%s`.", node.Name, node.Name)
				}
				diags = append(diags, model.CheckArgsDiagnostic{
					Severity:   "error",
					Code:       "invalid_filter_option",
					Token:      node.Name + ":" + p.Raw,
					Message:    fmt.Sprintf("Invalid parameter %q on filter %q: %s", p.Raw, node.Name, emptyOr(p.Note, "option not found")),
					Suggestion: sugg,
					DocsURL:    DocsURLForTopic("filter=" + node.Name),
				})
				// Auto-fix misplaced option like `crop=640:480:round=down` -> `crop=640:480,fps=15:round=down`.
				if p.Key != "" {
					if ref, ok := knownFilterOptionRefs[strings.ToLower(p.Key)]; ok && ref.example != "" {
						needle := ":" + p.Raw
						if strings.Contains(rewritten, needle) {
							rewritten = strings.Replace(rewritten, needle, ","+ref.example, 1)
							changed = true
						}
					}
				}
			}
		}
	}
	return diags, rewritten, changed, fatal
}

func moveOptionsBeforeToken(tokens []string, optsToMove []parsedCmdOption, targetIdx int) []string {
	skip := make(map[int]bool, len(optsToMove)*2)
	var moved []string
	for _, opt := range optsToMove {
		if opt.tokIdx >= 0 && opt.tokIdx < len(tokens) {
			skip[opt.tokIdx] = true
			moved = append(moved, tokens[opt.tokIdx])
		}
		if opt.valTokIdx >= 0 && opt.valTokIdx < len(tokens) {
			skip[opt.valTokIdx] = true
			moved = append(moved, tokens[opt.valTokIdx])
		}
	}
	out := make([]string, 0, len(tokens))
	for i, tok := range tokens {
		if i == targetIdx {
			out = append(out, moved...)
		}
		if skip[i] {
			continue
		}
		out = append(out, tok)
	}
	return out
}

func buildCandidateSuggestion(kind, value string, cands []string) string {
	if len(cands) > 0 {
		return fmt.Sprintf("Did you mean %s? Run `one-more-ffmpeg capabilities %ss` to list all available %ss.", strings.Join(cands, ", "), kind, kind)
	}
	return fmt.Sprintf("%s %q is unavailable in this FFmpeg build; inspect supported components via `one-more-ffmpeg capabilities`.", kind, value)
}

func hasErrorDiagnostics(diags []model.CheckArgsDiagnostic) bool {
	return slices.ContainsFunc(diags, func(d model.CheckArgsDiagnostic) bool {
		return d.Severity == "error"
	})
}
