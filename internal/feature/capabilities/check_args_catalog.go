package capabilities

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/alitto/pond/v2"
	"golang.org/x/sync/singleflight"
)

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

	// Populate known flags from -h full + curated common CLI flags + builtin fallback catalog.
	for flag := range knownNoValueFlags {
		cat.knownFlags[flag] = true
	}
	for flag := range knownValueFlags {
		cat.knownFlags[flag] = true
	}
	for flag := range builtinCommonArgDefs {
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
