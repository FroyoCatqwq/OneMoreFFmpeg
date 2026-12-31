package checkargs

import (
	"fmt"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

// blockedCheckArgsFlags lists FFmpeg options that write files outside the probe
// temp directory, trigger outbound network requests, or read arbitrary scripts
// from disk during a live dry-run probe.
var blockedCheckArgsFlags = map[string]string{ //nolint:gosec // FFmpeg CLI flag names (e.g. -passlogfile), not credentials
	"-report":                 "writes ffmpeg-*.log into the current working directory",
	"-vstats_file":            "writes video statistics to an arbitrary file path",
	"-progress":               "writes progress to an arbitrary file path or URL",
	"-passlogfile":            "writes 2-pass log files to an arbitrary file path",
	"-sdp_file":               "writes SDP metadata to an arbitrary file path",
	"-dump_attachment":        "extracts attachments to an arbitrary file path",
	"-segment_list":           "writes segment playlist to an arbitrary file path",
	"-hls_segment_filename":   "writes HLS segments to an arbitrary path template",
	"-hls_fmp4_init_filename": "writes HLS init segment to an arbitrary file path",
	"-master_pl_name":         "writes HLS master playlist to an arbitrary file path",
	"-init_seg_name":          "writes DASH init segment to an arbitrary file path",
	"-media_seg_name":         "writes DASH media segments to an arbitrary file path",
	"-filter_script":          "reads arbitrary filter scripts from disk",
	"-filter_complex_script":  "reads arbitrary filtergraph scripts from disk",
	"-protocol_whitelist":     "overrides FFmpeg protocol sandbox whitelist",
}

var blockedCheckArgsMuxers = map[string]bool{
	"tee":  true,
	"fifo": true,
}

var blockedCheckArgsSchemes = []string{
	"http://", "https://", "ftp://", "ftps://",
	"rtmp://", "rtmps://", "rtsp://", "rtsps://",
	"tcp://", "udp://", "rtp://", "srt://",
	"smb://", "cifs://", "pipe:",
	"concat:", "subfile:", "crypto:", "data:", "file://",
}

var blockedCheckArgsFilterPatterns = []string{
	"movie=",
	"amovie=",
	"sendcmd",
	"asendcmd",
	"zmq",
	"azmq",
	"textfile=",
	"subtitles=",
	"ass=",
	"lut3d=",
}

// isUNCPath reports whether raw starts with a Windows/SMB UNC prefix
// (\\, //, /\, or \/).
func isUNCPath(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	return len(trimmed) >= 2 &&
		(trimmed[0] == '\\' || trimmed[0] == '/') &&
		(trimmed[1] == '\\' || trimmed[1] == '/')
}

// CheckDangerousProbeOptions inspects a parsed FFmpeg command for options,
// muxers, protocols, or filters that could write outside tmpDir, read arbitrary
// local files via filtergraphs, or trigger outbound network requests during
// live dry-run probing.
func CheckDangerousProbeOptions(parsed *ParsedCommand) []model.CheckArgsDiagnostic {
	if parsed == nil {
		return nil
	}
	var diags []model.CheckArgsDiagnostic
	addUnsafe := func(token, reason string) {
		diags = append(diags, model.CheckArgsDiagnostic{
			Severity:   "error",
			Code:       "unsafe_probe_option",
			Token:      token,
			Message:    fmt.Sprintf("Blocked unsafe option %q during live dry-run probe (%s).", token, reason),
			Suggestion: "Use --static-only to inspect commands containing side-effecting file/network options, or remove the unsafe option.",
		})
	}

	for _, tok := range parsed.tokens {
		if strings.ContainsRune(tok, 0) {
			addUnsafe(tok, "contains NUL byte")
		}
	}

	checkOpts := func(opts []parsedCmdOption) {
		for _, opt := range opts {
			baseLow := strings.ToLower(opt.baseFlag)
			flagLow := strings.ToLower(opt.flag)
			if strings.HasPrefix(baseLow, "-/") || strings.HasPrefix(flagLow, "-/") {
				addUnsafe(opt.flag, "file-backed FFmpeg option (-/<opt>) can read arbitrary local files during live probe")
				continue
			}
			if reason, blocked := blockedCheckArgsFlags[baseLow]; blocked {
				addUnsafe(opt.flag, reason)
				continue
			}
			if reason, blocked := blockedCheckArgsFlags[flagLow]; blocked {
				addUnsafe(opt.flag, reason)
				continue
			}
			if baseLow == "-f" && opt.hasValue && blockedCheckArgsMuxers[strings.ToLower(strings.TrimSpace(opt.value))] {
				addUnsafe("-f "+opt.value, "muxer can embed arbitrary file/network destinations outside probe sandbox")
				continue
			}
			if (baseLow == "-vf" || baseLow == "-af" || baseLow == "-filter" || baseLow == "-filter_complex" || baseLow == "-lavfi") && opt.hasValue {
				valLow := strings.ToLower(opt.value)
				for _, pat := range blockedCheckArgsFilterPatterns {
					if strings.Contains(valLow, pat) {
						addUnsafe(opt.flag, fmt.Sprintf("filter expression contains file/IPC operator %q", pat))
						break
					}
				}
			}
		}
	}

	checkOpts(parsed.globalOpts)
	for _, inp := range parsed.inputs {
		checkOpts(inp.opts)
		trimmedPath := strings.TrimSpace(inp.path)
		if isUNCPath(trimmedPath) {
			addUnsafe(inp.path, "UNC/SMB network paths are blocked during live probe")
		}
		pathLow := strings.ToLower(trimmedPath)
		for _, scheme := range blockedCheckArgsSchemes {
			if strings.HasPrefix(pathLow, scheme) {
				addUnsafe(inp.path, fmt.Sprintf("network/nested input protocol %q is blocked during live probe", scheme))
				break
			}
		}
		for _, opt := range inp.opts {
			if strings.EqualFold(opt.flag, "-f") && strings.EqualFold(opt.value, "lavfi") {
				for _, pat := range blockedCheckArgsFilterPatterns {
					if strings.Contains(pathLow, pat) {
						addUnsafe(inp.path, fmt.Sprintf("lavfi input contains file/IPC operator %q", pat))
						break
					}
				}
			}
		}
	}
	checkOpts(parsed.outputOpts)
	return diags
}
