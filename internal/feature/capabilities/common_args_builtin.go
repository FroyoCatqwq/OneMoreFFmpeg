package capabilities

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

// builtinCommonArgDefs provides fallback definitions for valid FFmpeg CLI
// options that recent FFmpeg builds (e.g. FFmpeg 7/8/9) omit from `ffmpeg -h`,
// `ffmpeg -h long`, and `ffmpeg -h full` output (such as `-s`, `-i`, `-aq`,
// `-vq`, deprecated `-vsync`, and `-no*` negated boolean flags).
//
// Real options parsed from the active FFmpeg binary ALWAYS take precedence;
// these entries are consulted only when FFmpeg's own help text yields no exact
// match.
var builtinCommonArgDefs = map[string]model.HelpOption{
	"-s": {
		Section:     "Video options",
		Name:        "-s[:<stream_spec>]",
		Type:        "<size>",
		Description: "set frame size (WxH or abbreviation such as hd720, hd1080, vga, cif, qcif); for output streams equivalent to inserting -vf scale=W:H, for raw input equivalent to -video_size",
	},
	"-i": {
		Section:     "Per-file options",
		Name:        "-i",
		Type:        "<url>",
		Description: "input file path or URL (input options placed before -i apply to this input)",
	},
	"-aq": {
		Section:     "Audio options",
		Name:        "-aq",
		Type:        "<q>",
		Description: "set audio quality (codec-specific); alias for -q:a",
	},
	"-vq": {
		Section:     "Video options",
		Name:        "-vq",
		Type:        "<q>",
		Description: "set video quality (codec-specific); alias for -q:v",
	},
	"-vsync": {
		Section:     "Advanced Video options",
		Name:        "-vsync",
		Type:        "<parameter>",
		Description: "video sync method (deprecated in FFmpeg 5.1+ / removed in FFmpeg 8+; use -fps_mode instead)",
	},
	"-vol": {
		Section:     "Audio options",
		Name:        "-vol",
		Type:        "<volume>",
		Description: "change audio volume (256=normal; deprecated, use -af volume=<gain> instead)",
	},
	"-nostats": {
		Section:     "Global options",
		Name:        "-nostats",
		Description: "do not print encoding progress/statistics (negation of -stats)",
	},
	"-nostdin": {
		Section:     "Global options",
		Name:        "-nostdin",
		Description: "disable interaction on standard input (negation of -stdin)",
	},
	"-noaccurate_seek": {
		Section:     "Per-file options",
		Name:        "-noaccurate_seek",
		Description: "disable accurate seeking with -ss (negation of -accurate_seek)",
	},
	"-noautorotate": {
		Section:     "Advanced Video options",
		Name:        "-noautorotate",
		Description: "disable automatic video rotation based on display matrix metadata (negation of -autorotate)",
	},
	"-noautoscale": {
		Section:     "Advanced Video options",
		Name:        "-noautoscale",
		Description: "disable automatic insertion of a scale filter at the end of the filter graph (negation of -autoscale)",
	},
	"-noloop": {
		Section:     "Per-file options",
		Name:        "-noloop",
		Description: "disable input stream looping (negation of -loop)",
	},
}

// ffmpegVideoSizeAbbrevs mirrors FFmpeg's libavutil/parseutils.c named video
// size abbreviations accepted by `-s`, `-video_size`, and `-canvas_size`.
var ffmpegVideoSizeAbbrevs = map[string]string{
	"ntsc":      "720x480",
	"pal":       "720x576",
	"qntsc":     "352x240",
	"qpal":      "352x288",
	"sntsc":     "640x480",
	"spal":      "768x576",
	"film":      "352x240",
	"ntsc-film": "352x240",
	"sqcif":     "128x96",
	"qcif":      "176x144",
	"cif":       "352x288",
	"4cif":      "704x576",
	"16cif":     "1408x1152",
	"qqvga":     "160x120",
	"qvga":      "320x240",
	"vga":       "640x480",
	"svga":      "800x600",
	"xga":       "1024x768",
	"uxga":      "1600x1200",
	"qxga":      "2048x1536",
	"sxga":      "1280x1024",
	"qsxga":     "2560x2048",
	"hsxga":     "5120x4096",
	"wvga":      "852x480",
	"wxga":      "1366x768",
	"wsxga":     "1600x1024",
	"wuxga":     "1920x1200",
	"woxga":     "2560x1600",
	"wqsxga":    "3200x2048",
	"wquxga":    "3840x2400",
	"whsxga":    "6400x4096",
	"whuxga":    "7680x4800",
	"cga":       "320x200",
	"ega":       "640x350",
	"hd480":     "852x480",
	"hd720":     "1280x720",
	"hd1080":    "1920x1080",
	"2k":        "2048x1080",
	"2kflat":    "1998x1080",
	"2kscope":   "2048x858",
	"4k":        "4096x2160",
	"4kflat":    "3996x2160",
	"4kscope":   "4096x1716",
	"nhd":       "640x360",
	"hqvga":     "240x160",
	"wqvga":     "400x240",
	"fwqvga":    "432x240",
	"hvga":      "480x320",
	"qhd":       "960x540",
	"2kdci":     "2048x1080",
	"4kdci":     "4096x2160",
	"uhd2160":   "3840x2160",
	"uhd4320":   "7680x4320",
}

// lookupBuiltinCommonArg returns a fallback HelpOption when FFmpeg's own
// `-h long` / `-h full` output omits a valid CLI option (e.g. `-s`, `-i`, or
// a `-no<bool_flag>` negation of a parsed boolean CLI option).
func lookupBuiltinCommonArg(q CommonArgQuery, parsedCLIOptions []model.HelpOption) (model.HelpOption, bool) {
	baseLower := strings.ToLower(strings.TrimSpace(q.BaseFlag))
	if def, ok := builtinCommonArgDefs[baseLower]; ok {
		return def, true
	}
	// Dynamically recognize `-no<flag>` negations of boolean CLI options present
	// in the active FFmpeg build's `-h long` output (e.g. -nobenchmark, -nocopyts).
	if strings.HasPrefix(baseLower, "-no") && len(baseLower) > 3 {
		positive := "-" + strings.TrimPrefix(baseLower, "-no")
		for _, opt := range parsedCLIOptions {
			if !strings.HasPrefix(strings.TrimSpace(opt.Name), "-") {
				continue
			}
			if strings.TrimSpace(opt.Type) != "" {
				continue
			}
			if strings.EqualFold(optionLookupName(opt.Name), positive) {
				desc := fmt.Sprintf("negation of %s", positive)
				if strings.TrimSpace(opt.Description) != "" {
					desc = fmt.Sprintf("disable: %s (negation of %s)", strings.TrimSpace(opt.Description), positive)
				}
				return model.HelpOption{
					Section:     opt.Section,
					Name:        baseLower,
					Description: desc,
				}, true
			}
		}
	}
	return model.HelpOption{}, false
}

// describeVideoSizeValue validates and describes an FFmpeg video size argument
// such as `640x360`, `1920x1080`, `hd720`, or `uhd2160`.
func describeVideoSizeValue(raw string) (string, bool) {
	val := strings.TrimSpace(raw)
	if val == "" {
		return "", false
	}
	lower := strings.ToLower(val)
	if dims, ok := ffmpegVideoSizeAbbrevs[lower]; ok {
		return fmt.Sprintf("named FFmpeg video size %s (%s)", lower, dims), true
	}
	if wStr, hStr, ok := strings.Cut(lower, "x"); ok {
		w, errW := strconv.Atoi(wStr)
		h, errH := strconv.Atoi(hStr)
		if errW == nil && errH == nil && w > 0 && h > 0 && w <= 65535 && h <= 65535 {
			return fmt.Sprintf("frame size %dx%d pixels", w, h), true
		}
	}
	return "", false
}
