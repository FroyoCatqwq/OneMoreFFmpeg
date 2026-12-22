package checkargs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
)

type containerHint struct {
	muxer string
	ext   string
}

var codecNativeContainers = map[string]containerHint{
	"rv10":         {muxer: "rm", ext: ".rm"},
	"rv20":         {muxer: "rm", ext: ".rm"},
	"flv":          {muxer: "flv", ext: ".flv"},
	"flv1":         {muxer: "flv", ext: ".flv"},
	"wmv1":         {muxer: "asf", ext: ".asf"},
	"wmv2":         {muxer: "asf", ext: ".asf"},
	"wmav1":        {muxer: "asf", ext: ".asf"},
	"wmav2":        {muxer: "asf", ext: ".asf"},
	"libvpx":       {muxer: "webm", ext: ".webm"},
	"libvpx-vp9":   {muxer: "webm", ext: ".webm"},
	"vp8":          {muxer: "webm", ext: ".webm"},
	"vp9":          {muxer: "webm", ext: ".webm"},
	"libtheora":    {muxer: "ogg", ext: ".ogg"},
	"libvorbis":    {muxer: "ogg", ext: ".ogg"},
	"libopus":      {muxer: "ogg", ext: ".ogg"},
	"opus":         {muxer: "ogg", ext: ".ogg"},
	"libmp3lame":   {muxer: "mp3", ext: ".mp3"},
	"mp3":          {muxer: "mp3", ext: ".mp3"},
	"flac":         {muxer: "flac", ext: ".flac"},
	"gif":          {muxer: "gif", ext: ".gif"},
	"libwebp":      {muxer: "webp", ext: ".webp"},
	"libwebp_anim": {muxer: "webp", ext: ".webp"},
	"apng":         {muxer: "apng", ext: ".apng"},
	"dvdsub":       {muxer: "vob", ext: ".vob"},
	"mov_text":     {muxer: "mp4", ext: ".mp4"},
}

var muxerPreferredExt = map[string]string{
	"matroska":       ".mkv",
	"matroska_audio": ".mka",
	"mpegts":         ".ts",
	"mp4":            ".mp4",
	"mov":            ".mov",
	"avi":            ".avi",
	"webm":           ".webm",
	"flv":            ".flv",
	"rm":             ".rm",
	"asf":            ".asf",
	"ogg":            ".ogg",
	"ogv":            ".ogv",
	"oga":            ".oga",
	"wav":            ".wav",
	"mp3":            ".mp3",
	"flac":           ".flac",
	"gif":            ".gif",
	"webp":           ".webp",
	"apng":           ".apng",
	"3gp":            ".3gp",
	"3g2":            ".3g2",
	"mxf":            ".mxf",
	"nut":            ".nut",
}

func extractExplicitMuxer(parsed *ParsedCommand) (string, int) {
	muxer := ""
	valIdx := -1
	for _, opt := range parsed.outputOpts {
		if strings.EqualFold(opt.flag, "-f") && opt.hasValue {
			muxer = strings.ToLower(strings.TrimSpace(opt.value))
			valIdx = opt.valTokIdx
		}
	}
	return muxer, valIdx
}

func probeFileExtForMuxer(explicitMuxer, outExt string) string {
	if outExt != "" {
		return outExt
	}
	if ext, ok := muxerPreferredExt[explicitMuxer]; ok {
		return ext
	}
	return ".bin"
}

func currentContainerToken(explicitMuxer, outExt string) string {
	if outExt != "" {
		return outExt
	}
	if explicitMuxer != "" {
		return "-f " + explicitMuxer
	}
	return ""
}

func currentContainerLabel(explicitMuxer, outExt string) string {
	if explicitMuxer != "" && outExt != "" {
		return fmt.Sprintf("%s (-f %s)", outExt, explicitMuxer)
	}
	if explicitMuxer != "" {
		return "-f " + explicitMuxer
	}
	if outExt != "" {
		return outExt
	}
	return "the target container"
}

func isMatroskaContainer(explicitMuxer, outExt string) bool {
	if explicitMuxer == "matroska" || explicitMuxer == "matroska_audio" {
		return true
	}
	switch outExt {
	case ".mkv", ".mka", ".mks", ".mk3d":
		return true
	}
	return false
}

func matchesContainer(explicitMuxer, outExt string, hint containerHint) bool {
	if explicitMuxer != "" && strings.EqualFold(explicitMuxer, hint.muxer) {
		return true
	}
	if outExt != "" && strings.EqualFold(outExt, hint.ext) {
		return true
	}
	return false
}

func outputEncoders(parsed *ParsedCommand) []string {
	var encs []string
	for _, opt := range parsed.outputOpts {
		base := strings.ToLower(opt.baseFlag)
		if base == "-c" || base == "-codec" || base == "-vcodec" || base == "-acodec" || base == "-scodec" {
			v := strings.ToLower(strings.TrimSpace(opt.value))
			if v != "" && v != "copy" && !slices.Contains(encs, v) {
				encs = append(encs, v)
			}
		}
	}
	return encs
}

func nativeContainerHint(parsed *ParsedCommand, explicitMuxer, outExt string) (containerHint, string, bool) {
	for _, enc := range outputEncoders(parsed) {
		if hint, ok := codecNativeContainers[enc]; ok && !matchesContainer(explicitMuxer, outExt, hint) {
			return hint, enc, true
		}
	}
	return containerHint{}, "", false
}

func buildContainerReplaces(parsed *ParsedCommand, muxValTokIdx int, hint containerHint) map[int]string {
	replaces := map[int]string{}
	if parsed.lastOutputTokIdx >= 0 && len(parsed.outputs) > 0 {
		base := strings.TrimSuffix(parsed.outputs[0], filepath.Ext(parsed.outputs[0]))
		replaces[parsed.lastOutputTokIdx] = base + hint.ext
	}
	if muxValTokIdx >= 0 {
		replaces[muxValTokIdx] = hint.muxer
	}
	return replaces
}

func suggestFormatCodecMismatch(
	parsed *ParsedCommand,
	explicitMuxer, outExt string,
	muxValTokIdx int,
) (string, map[int]string) {
	// Keep the explicit legacy FLV-in-MP4 hint concise and familiar.
	if (outExt == ".mp4" || explicitMuxer == "mp4") && parsed.hasOutputEncoder("flv") {
		sugg := "FLV1 (-c:v flv) is not supported in MP4 containers; change output extension to .flv (-f flv) or switch video encoder to -c:v libx264."
		return sugg, buildContainerReplaces(parsed, muxValTokIdx, containerHint{muxer: "flv", ext: ".flv"})
	}

	targetLabel := currentContainerLabel(explicitMuxer, outExt)
	if hint, enc, ok := nativeContainerHint(parsed, explicitMuxer, outExt); ok {
		sugg := fmt.Sprintf(
			"Encoder %s is not compatible with %s; try its native container (%s / -f %s), or switch to a codec supported by %s.",
			enc, targetLabel, hint.ext, hint.muxer, targetLabel,
		)
		return sugg, buildContainerReplaces(parsed, muxValTokIdx, hint)
	}

	if isMatroskaContainer(explicitMuxer, outExt) {
		return "The Matroska container does not support the selected codec(s); try the codec's native container (inspect available muxers via `one-more-ffmpeg capabilities list muxers`) or switch to a Matroska-compatible codec (e.g. -c:v libx264 -c:a aac).", map[int]string{}
	}

	codecExample := ""
	switch {
	case outExt == ".mp4" || explicitMuxer == "mp4" || outExt == ".mov" || explicitMuxer == "mov":
		codecExample = " (e.g. -c:v libx264 -c:a aac for .mp4)"
	case outExt == ".webm" || explicitMuxer == "webm":
		codecExample = " (e.g. -c:v libvpx-vp9 -c:a libopus for .webm)"
	}
	sugg := fmt.Sprintf(
		"Choose a container format compatible with the selected codec(s) (e.g. .mkv / -f matroska), or switch to a codec supported by %s%s.",
		targetLabel, codecExample,
	)
	return sugg, map[int]string{}
}

func isNonDecodableMuxer(muxer string) bool {
	if muxer == "" {
		return false
	}
	if strings.HasPrefix(muxer, "pcm_") {
		return true
	}
	switch muxer {
	case "null", "md5", "framemd5", "crc", "framecrc", "hash", "streamhash",
		"uncodedframecrc", "tee", "fifo", "segment", "stream_segment", "ssegment",
		"hls", "dash", "image2pipe", "rawvideo", "data":
		return true
	}
	return false
}

type decodeVerifyInput struct {
	runner           ffexec.Runner
	ffmpeg           string
	timeout          time.Duration
	parsed           *ParsedCommand
	outFile          string
	explicitMuxer    string
	outExt           string
	muxValTokIdx     int
	encodeCmd        string
	encodeDurationMs int64
}

func runDecodeVerifyProbe(ctx context.Context, in decodeVerifyInput) probeOutcome {
	if in.outFile == "" || isNonDecodableMuxer(in.explicitMuxer) {
		return probeOutcome{
			Status:       "passed",
			ProbeCommand: in.encodeCmd,
			DurationMs:   in.encodeDurationMs,
			DecodeStatus: "skipped",
		}
	}

	st, statErr := os.Stat(in.outFile)
	if statErr != nil || st.IsDir() || st.Size() <= 0 {
		sugg, replaces := suggestDecodeFailure(in.parsed, in.explicitMuxer, in.outExt, in.muxValTokIdx)
		return probeOutcome{
			Status:        "failed",
			ProbeCommand:  in.encodeCmd,
			DurationMs:    in.encodeDurationMs,
			DecodeStatus:  "failed",
			StderrSummary: "muxed probe output is empty or missing",
			Diagnostics: []model.CheckArgsDiagnostic{{
				Severity:   "error",
				Code:       "decode_roundtrip_failed",
				Token:      currentContainerToken(in.explicitMuxer, in.outExt),
				Message:    "Encode probe exited 0, but produced an empty or missing output file that cannot be decoded.",
				Suggestion: sugg,
				DocsURL:    ffmpegFormatsDocsURL,
			}},
			SuggestedReplace: replaces,
		}
	}

	runner := in.runner
	decArgs := []string{"-hide_banner", "-loglevel", "error", "-xerror", "-i", in.outFile, "-f", "null", "-"}
	if in.timeout > 0 && (runner.Timeout <= 0 || in.timeout < runner.Timeout) {
		runner.Timeout = in.timeout
	}
	decRes, decErr := runner.Run(ffexec.WithCommandPhase(ctx, "check-args-decode"), in.ffmpeg, decArgs...)
	decCmdStr := ffexec.FormatCommand(in.ffmpeg, decArgs)
	totalMs := in.encodeDurationMs + decRes.DurationMs

	if decErr == nil && decRes.ExitCode == 0 {
		return probeOutcome{
			Status:           "passed",
			ProbeCommand:     in.encodeCmd,
			DurationMs:       totalMs,
			DecodeStatus:     "passed",
			DecodeCommand:    decCmdStr,
			DecodeDurationMs: decRes.DurationMs,
		}
	}

	rawDecErr := strings.TrimSpace(decRes.Stderr)
	if rawDecErr == "" && decErr != nil {
		rawDecErr = decErr.Error()
	}
	decSummary := summarizeProbeStderr(rawDecErr)
	sugg, replaces := suggestDecodeFailure(in.parsed, in.explicitMuxer, in.outExt, in.muxValTokIdx)
	return probeOutcome{
		Status:           "failed",
		ProbeCommand:     in.encodeCmd,
		DurationMs:       totalMs,
		StderrSummary:    decSummary,
		DecodeStatus:     "failed",
		DecodeCommand:    decCmdStr,
		DecodeDurationMs: decRes.DurationMs,
		DecodeStderr:     decSummary,
		RawDecodeStderr:  rawDecErr,
		Diagnostics: []model.CheckArgsDiagnostic{{
			Severity:   "error",
			Code:       "decode_roundtrip_failed",
			Token:      currentContainerToken(in.explicitMuxer, in.outExt),
			Message:    "Output muxed with exit 0, but round-trip decode verification failed (possible missing FourCC/extradata or incompatible container): " + decSummary,
			Suggestion: sugg,
			DocsURL:    ffmpegFormatsDocsURL,
		}},
		SuggestedReplace: replaces,
	}
}

func suggestDecodeFailure(
	parsed *ParsedCommand,
	explicitMuxer, outExt string,
	muxValTokIdx int,
) (string, map[int]string) {
	targetLabel := currentContainerLabel(explicitMuxer, outExt)
	if hint, enc, ok := nativeContainerHint(parsed, explicitMuxer, outExt); ok {
		sugg := fmt.Sprintf(
			"Muxing %s into %s succeeded at write time but failed decode verification; switch to its native container (%s / -f %s) or choose a codec well-supported by %s.",
			enc, targetLabel, hint.ext, hint.muxer, targetLabel,
		)
		return sugg, buildContainerReplaces(parsed, muxValTokIdx, hint)
	}
	if isMatroskaContainer(explicitMuxer, outExt) {
		return "Muxed Matroska output failed decode verification; try the codec's native container or switch to a codec with full Matroska FourCC/extradata support (e.g. -c:v libx264 -c:a aac).", map[int]string{}
	}
	return fmt.Sprintf(
		"Muxed output in %s failed decode verification (container may lack FourCC/extradata for this codec); switch to the codec's native container or a broader container such as .mkv (-f matroska).",
		targetLabel,
	), map[int]string{}
}
