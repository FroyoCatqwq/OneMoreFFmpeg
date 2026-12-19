package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/provider/martinriedl"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/provider/official"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
	urfave "github.com/urfave/cli/v3"
)

func completeKnownFlagValues(ctx context.Context, cmd *urfave.Command, flagName, inlinePrefix, prefix string) bool {
	cmdName := ""
	if cmd != nil {
		cmdName = cmd.Name
	}
	switch flagName {
	case "--output-format":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"text", "human-readable text output (default; use --match/--flags/--status, supports --detail/--limit/--cursor/--output)"},
			{"json", "v2 single JSON envelope (omf.*/v2; supports experimental --where across compact|standard|full)"},
			{"ndjson", "v2 streaming newline-delimited JSON frames (supports experimental --where across compact|standard|full)"},
			{"cbor", "v2 RFC 8949 deterministic binary CBOR envelope (pipe or --output; --where not supported)"},
			{"cbor-seq", "v2 RFC 8742 streaming CBOR sequence frames (pipe or --output; --where not supported)"},
		})
		return true
	case "--detail":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"compact", "minimal high-signal fields (default; supports experimental --where on json|ndjson)"},
			{"standard", "balanced everyday fields (supports experimental --where on json|ndjson)"},
			{"full", "all fields including extended diagnostics & subfields (supports experimental --where on json|ndjson)"},
		})
		return true
	case "--limit":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"5", "return up to 5 items"},
			{"10", "return up to 10 items"},
			{"20", "return up to 20 items"},
			{"50", "return up to 50 items"},
			{"100", "return up to 100 items"},
		})
		return true
	case "--where":
		cmdKey := completionCommandKey(cmd)
		if guide, ok := contractv2.WhereFieldGuide(cmdKey); ok {
			items := make([][2]string, 0, len(guide.Examples)+len(guide.Fields)+len(guide.DocFields))
			for _, ex := range guide.Examples {
				items = append(items, [2]string{ex, "example expr filter for " + cmdKey})
			}
			for _, f := range guide.Fields {
				items = append(items, [2]string{f, "item field for " + cmdKey})
			}
			for _, df := range guide.DocFields {
				items = append(items, [2]string{df, "full JSON document field for " + cmdKey})
			}
			printCompletionItemsWithInline(cmd, inlinePrefix, prefix, items)
			return true
		}
		return false
	case "--log-level":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"error", "only log errors"},
			{"warn", "log warnings and errors"},
			{"info", "log operational milestones and FFmpeg commands"},
			{"debug", "log detailed diagnostics"},
			{"trace", "log verbose trace output"},
		})
		return true
	case "--github-mirror":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"auto", "try direct GitHub first, then gh-proxy fallback (default)"},
			{"gh-proxy", "route GitHub downloads via gh-proxy"},
			{"off", "disable GitHub mirror fallback"},
		})
		return true
	case "--channel":
		if cmdName == "update" {
			printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
				{"stable", "follow stable releases only"},
				{"prerelease", "include preview/prerelease builds alongside stable releases"},
			})
		} else {
			printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
				{"daily", "daily/latest build channel"},
				{"stable", "stable release channel"},
			})
		}
		return true
	case "--provider":
		hostScoped := isHostScopedInstallCmd(cmdName)
		var items [][2]string
		if !hostScoped || app.ValidateHostProvider(official.ProviderID) == nil {
			items = append(items, [2]string{official.ProviderID, "official FFmpeg-Builds provider (Windows/Linux default)"})
		}
		if !hostScoped || app.ValidateHostProvider(martinriedl.ProviderID) == nil {
			items = append(items, [2]string{martinriedl.ProviderID, "Martin Riedl static builds (macOS default, optional on Linux with --allow-nonfree)"})
		}
		if custom, err := loadCustomProviders(); err == nil {
			for _, entry := range custom {
				items = append(items, [2]string{entry.ID, "custom provider (" + entry.URL + ")"})
			}
		}
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, items)
		return true
	case "--track":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"daily", "daily/snapshot build track (default; mutually exclusive with stable)"},
			{"stable", "upstream stable release track (experimental; mutually exclusive with daily)"},
		})
		return true
	case "--target":
		allTargets := [][2]string{
			{"win64", "Windows x86_64"},
			{"linux64", "Linux x86_64"},
			{"linuxarm64", "Linux ARM64 (aarch64)"},
			{"macos-arm64", "macOS 14+ Apple Silicon (arm64, martin-riedl)"},
		}
		if isHostScopedInstallCmd(cmdName) {
			if hostTarget, err := app.HostInstallTarget(); err == nil {
				filtered := make([][2]string, 0, 1)
				for _, item := range allTargets {
					if item[0] == hostTarget {
						filtered = append(filtered, item)
					}
				}
				if len(filtered) > 0 {
					allTargets = filtered
				}
			}
		}
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, allTargets)
		return true
	case "--variant":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"gpl", "GPL build (default, redistributable)"},
			{"lgpl", "LGPL build (redistributable)"},
			{"nonfree", "nonfree build (requires --allow-nonfree; local use only)"},
		})
		return true
	case "--linkage":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"static", "statically linked binaries (default)"},
			{"shared", "dynamically linked binaries"},
		})
		return true
	case "--release-line":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"master", "FFmpeg master daily snapshot line (default)"},
			{"stable", "latest upstream stable release line (experimental)"},
			{"n9.1", "FFmpeg 9.1 stable line (official / martin-riedl)"},
			{"n8.1", "FFmpeg 8.1 stable line (official)"},
		})
		return true
	case "--mode":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"direct", "direct archive URL with explicit SHA-256 pin (default)"},
			{"directory", "static directory hosting with latest.txt and checksum.sha256"},
		})
		return true
	case "--license-hint":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"gpl", "GPL license"},
			{"lgpl", "LGPL license"},
			{"nonfree", "nonfree license (local use only)"},
			{"custom", "custom license"},
		})
		return true
	case "--scope":
		switch cmdName {
		case "options", "common":
			printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
				{"basic", "basic FFmpeg CLI options (-h)"},
				{"long", "common and advanced FFmpeg CLI options (-h long)"},
				{"full", "all CLI options and component AVOptions (-h full)"},
			})
		case "preflight":
			printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
				{"hardware", "all FFmpeg-declared hardware hwaccels and hardware encoders"},
				{"all", "all declared non-experimental encoders (video/audio/image/subtitle) + hwaccels"},
			})
		default:
			printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
				{"user", "current user environment/PATH (default)"},
				{"system", "system-wide environment/PATH (requires elevation)"},
			})
		}
		return true
	case "--subtitle-mode":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"soft", "verify soft/embedded container subtitles (default)"},
			{"burn", "verify hardsub burn-in subtitles (libass / bitmap overlay)"},
			{"both", "verify both soft/embedded and burned-in subtitles"},
			{"none", "skip companion subtitle verification"},
		})
		return true
	case "--subtitle-format":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"auto", "auto-select container-compatible subtitle format (default)"},
			{"srt", "SubRip (.srt) text subtitle fixture"},
			{"ass", "ASS/SSA (.ass) styled text subtitle fixture"},
			{"vtt", "WebVTT (.vtt) text subtitle fixture"},
			{"pgs", "Blu-ray HDMV PGS (.sup) bitmap subtitle fixture"},
			{"dvdsub", "DVD VobSub (dvdsub) bitmap subtitle fixture"},
			{"dvbsub", "DVB (dvbsub) bitmap subtitle fixture"},
		})
		return true
	case "--chunk-size-mib":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"1", "1 MiB chunked read size"},
			{"4", "4 MiB chunked read size (default)"},
			{"8", "8 MiB chunked read size"},
			{"16", "16 MiB chunked read size"},
		})
		return true
	case "--status":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"supported", "all supported probes"},
			{"verified", "truly verified probes (passed round-trip / --verify-play)"},
			{"declared_but_failed", "declared by FFmpeg but failed live probe"},
			{"not_declared", "not declared / unavailable in this FFmpeg build"},
			{"skipped", "skipped probes (e.g. native-format-only encoders)"},
		})
		return true
	case "--tag":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"hwaccel", "hardware acceleration backend checks"},
			{"video", "video encoder checks/probes"},
			{"audio", "audio encoder checks/probes"},
			{"image", "image encoder checks/probes"},
			{"subtitle", "subtitle encoder checks/probes"},
			{"decoder", "decoder checks"},
			{"filter", "filter checks"},
			{"encoder", "all encoder checks"},
			{"format", "output format compatibility probes"},
		})
		return true
	case "--concurrency":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"2", "2 concurrent checks"},
			{"4", "4 concurrent checks"},
			{"8", "8 concurrent checks"},
		})
		return true
	case "--cmd":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"ffmpeg -i in.mp4 -c:v libx264 -c:a aac out.mp4", "full FFmpeg command example"},
			{"-vf yadif,crop=640:480,fps=15:round=down", "partial filtergraph snippet example"},
		})
		return true
	case "--media-type":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"video", "video encoders only"},
			{"audio", "audio encoders only"},
			{"image", "still/animated image encoders only"},
			{"subtitle", "subtitle encoders only"},
			{"video,audio", "video and audio encoders"},
			{"video,audio,subtitle", "video, audio, and subtitle encoders"},
		})
		return true
	case "--format":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"mp4", "MPEG-4 Part 14 container"},
			{"matroska", "Matroska (.mkv) container"},
			{"mkv", "Matroska container alias"},
			{"webm", "WebM container"},
			{"mov", "QuickTime (.mov) container"},
			{"flv", "Flash Video (.flv) container"},
			{"mpegts", "MPEG-TS transport stream"},
			{"avi", "AVI container"},
			{"ogg", "Ogg container"},
			{"mp3", "MP3 audio format (supports cover art)"},
			{"flac", "FLAC audio format (supports cover art)"},
			{"m4a", "M4A audio format (supports cover art)"},
			{"wav", "WAV audio format"},
			{"srt", "SubRip subtitle format"},
			{"ass", "ASS/SSA subtitle format"},
			{"webvtt", "WebVTT subtitle format"},
			{"image2", "Generic image sequence / still image muxer"},
			{"jpg", "JPEG image format (via image2)"},
			{"png", "PNG image format (via image2)"},
			{"bmp", "BMP image format (via image2)"},
			{"webp", "WebP image format"},
			{"gif", "GIF animation format"},
			{"apng", "Animated PNG format"},
		})
		return true
	case "--codec", "--codecs", "--encoder":
		items := [][2]string{
			{"h264_nvenc", "NVIDIA NVENC H.264 video encoder"},
			{"hevc_nvenc", "NVIDIA NVENC HEVC video encoder"},
			{"av1_nvenc", "NVIDIA NVENC AV1 video encoder"},
			{"h264_amf", "AMD AMF H.264 video encoder"},
			{"hevc_amf", "AMD AMF HEVC video encoder"},
			{"av1_amf", "AMD AMF AV1 video encoder"},
			{"h264_qsv", "Intel QSV H.264 video encoder"},
			{"hevc_qsv", "Intel QSV HEVC video encoder"},
			{"av1_qsv", "Intel QSV AV1 video encoder"},
			{"h264_vaapi", "VAAPI H.264 video encoder"},
			{"hevc_vaapi", "VAAPI HEVC video encoder"},
			{"h264_videotoolbox", "Apple VideoToolbox H.264 video encoder (macOS)"},
			{"hevc_videotoolbox", "Apple VideoToolbox HEVC video encoder (macOS)"},
			{"prores_videotoolbox", "Apple VideoToolbox ProRes video encoder (macOS)"},
			{"libx264", "x264 software H.264 video encoder"},
			{"libopenh264", "Cisco OpenH264 video encoder"},
			{"libx265", "x265 software HEVC video encoder"},
			{"libsvtav1", "SVT-AV1 software AV1 video encoder"},
			{"flv", "FLV1 video encoder"},
			{"aac", "AAC audio encoder"},
			{"libopus", "Opus audio encoder"},
			{"libmp3lame", "LAME MP3 audio encoder"},
			{"flac", "FLAC lossless audio encoder"},
			{"png", "PNG image encoder"},
			{"mjpeg", "MJPEG image/video encoder"},
			{"libwebp", "WebP image encoder"},
			{"mov_text", "3GPP Timed Text subtitle encoder"},
		}
		if flagName != "--codec" {
			items = append([][2]string{{"all", "probe all declared non-experimental encoders"}}, items...)
		}
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, items)
		return true
	case "--decoder":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"h264_cuvid", "NVIDIA CUVID H.264 decoder"},
			{"hevc_cuvid", "NVIDIA CUVID HEVC decoder"},
			{"av1_cuvid", "NVIDIA CUVID AV1 decoder"},
			{"h264_qsv", "Intel QSV H.264 decoder"},
			{"hevc_qsv", "Intel QSV HEVC decoder"},
			{"h264", "H.264 software decoder"},
			{"hevc", "HEVC software decoder"},
		})
		return true
	case "--hwaccel":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"cuda", "NVIDIA CUDA / NVDEC"},
			{"d3d11va", "Windows Direct3D 11 Video Acceleration"},
			{"dxva2", "Windows DXVA2"},
			{"d3d12va", "Windows Direct3D 12 Video Acceleration"},
			{"vaapi", "Linux Video Acceleration API"},
			{"qsv", "Intel Quick Sync Video"},
			{"vulkan", "Vulkan Video"},
			{"videotoolbox", "Apple VideoToolbox (macOS Apple Silicon)"},
			{"amf", "AMD AMF"},
			{"opencl", "OpenCL"},
		})
		return true
	case "--filter":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"yadif", "CPU deinterlace filter"},
			{"bwdif", "CPU motion-adaptive deinterlace filter"},
			{"scale", "CPU scaler filter"},
			{"scale_cuda", "CUDA GPU scaler"},
			{"yadif_cuda", "CUDA GPU deinterlace"},
			{"bwdif_cuda", "CUDA GPU bwdif deinterlace"},
			{"scale_vaapi", "VAAPI GPU scaler"},
			{"scale_qsv", "QSV GPU scaler"},
			{"scale_vulkan", "Vulkan GPU scaler"},
		})
		return true
	case "--shell":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"bash", "Bash"},
			{"zsh", "Zsh"},
			{"fish", "Fish"},
			{"pwsh", "PowerShell 7+"},
			{"powershell", "Windows PowerShell 5.1"},
		})
		return true
	case "--only", "--list":
		kinds := appcaps.CapabilityKinds()
		items := make([][2]string, 0, len(kinds)+2)
		for _, k := range kinds {
			items = append(items, [2]string{k, "capability list: " + k})
		}
		if flagName == "--list" {
			items = append(items,
				[2]string{"encoders,decoders", "batch query encoders and decoders"},
				[2]string{"formats,muxers,demuxers", "batch query container formats"},
			)
		}
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, items)
		return true
	case "--help-topic", "--topic":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"basic", "basic FFmpeg CLI options (-h)"},
			{"long", "common and advanced FFmpeg CLI options (-h long)"},
			{"full", "all CLI options and component AVOptions (-h full)"},
			{"formats", "common muxer/demuxer format options (AVFormatContext)"},
			{"format=", "combined muxer + demuxer help (e.g. format=mp4)"},
			{"encoder=", "encoder help & AVOptions (e.g. encoder=libx264)"},
			{"decoder=", "decoder help & AVOptions (e.g. decoder=h264)"},
			{"filter=", "filter help & AVOptions (e.g. filter=scale)"},
			{"muxer=", "muxer help (e.g. muxer=mp4)"},
			{"demuxer=", "demuxer help (e.g. demuxer=mov)"},
			{"bsf=", "bitstream filter help"},
			{"protocol=", "protocol help"},
			{"common-args=-", "single/multi FFmpeg argument query"},
		})
		return true
	case "--options":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"basic", "basic FFmpeg CLI options"},
			{"long", "common and advanced FFmpeg CLI options"},
			{"full", "all CLI options and AVOptions"},
			{"basic,long", "batch query basic and long option scopes"},
		})
		return true
	case "--common-args":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"[-bufsize|-crf]", "multi-argument bracket query"},
			{"-bufsize", "ratecontrol buffer size"},
			{"-crf", "constant rate factor"},
			{"-c:v", "video codec selector"},
			{"-b:v", "video bitrate"},
			{"-s", "video frame size (WxH or abbreviation)"},
			{"-pix_fmt", "pixel format"},
			{"-hwaccel", "hardware acceleration"},
		})
		return true
	case "--inspect":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"-vf yadif,crop=640:480", "inspect video filtergraph"},
			{"-vf yadif,crop=640:480,fps=15:round=down", "inspect multi-filter chain with fps round=down"},
			{"-c:v libx264 -b:v 512k -f mp4", "inspect compound encoder/container arguments"},
		})
		return true
	case "--installation-id":
		printManagedInstallationIDCompletions(cmd, inlinePrefix, prefix)
		return true
	case "--flags":
		printFlagsCompletions(cmd, cmdName, inlinePrefix, prefix)
		return true
	default:
		_ = ctx
		return false
	}
}

func isHostScopedInstallCmd(cmdName string) bool {
	switch cmdName {
	case "install", "one-key-install-ffmpeg", "one-install", "one-key-install", "upgrade":
		return true
	default:
		return false
	}
}

func printManagedInstallationIDCompletions(cmd *urfave.Command, inlinePrefix, prefix string) {
	dataRoot, err := paths.DataRoot()
	if err != nil {
		return
	}
	managed, err := app.ListManagedInstallations(dataRoot)
	if err != nil {
		return
	}
	if strings.HasPrefix(prefix, "-") {
		prefix = ""
	}
	seen := map[string]bool{}
	var items [][2]string
	for _, m := range managed {
		desc := fmt.Sprintf("%s/%s", emptyAs(m.Provider, "managed"), emptyAs(m.ReleaseTag, "-"))
		if m.IsCurrent {
			desc += " (current)"
		}
		for _, id := range []string{m.DetectID, m.InstallationID} {
			if id != "" && !seen[id] {
				seen[id] = true
				items = append(items, [2]string{id, desc})
			}
		}
	}
	printCompletionItemsWithInline(cmd, inlinePrefix, prefix, items)
}

func printFlagsCompletions(cmd *urfave.Command, cmdName, inlinePrefix, prefix string) {
	var items [][2]string
	switch cmdName {
	case "filters":
		items = [][2]string{
			{"Video", "video filters (I/O includes Video)"},
			{"Audio", "audio filters (I/O includes Audio)"},
			{"Source", "source filters (|->V, |->A)"},
			{"Sink", "sink filters (V->|, A->|)"},
			{"Dynamic", "dynamic I/O filters (N)"},
			{"V->V", "video-to-video filters"},
			{"A->A", "audio-to-audio filters"},
			{"Timeline", "filters with timeline editing support (T)"},
			{"Slice", "filters with slice threading (S)"},
			{"Command", "filters supporting runtime commands (C)"},
			{"Video,Timeline", "video filters with timeline support"},
		}
	case "pix-fmts", "pixel-formats", "pixel_formats":
		items = [][2]string{
			{"I", "supported input pixel formats"},
			{"O", "supported output pixel formats"},
			{"IO", "supported input and output pixel formats"},
			{"H", "hardware accelerated pixel formats"},
			{"hardware", "hardware accelerated pixel formats"},
			{"8-8-8", "3-component 8-bit pixel formats (e.g. yuv420p, rgb24)"},
			{"10-10-10", "3-component 10-bit pixel formats (e.g. yuv420p10le, p010le)"},
			{"8-8-8-8", "4-component 8-bit pixel formats (e.g. rgba, yuva420p)"},
			{"10bit", "pixel formats with 10-bit components"},
			{"I,O,8-8-8", "input+output 8-8-8 pixel formats"},
		}
	case "encoders", "decoders":
		items = [][2]string{
			{"Video", "video encoders/decoders"},
			{"Audio", "audio encoders/decoders"},
			{"Subtitle", "subtitle encoders/decoders"},
			{"Frame", "frame-level multithreading (F)"},
			{"Slice", "slice-level multithreading (S)"},
			{"Experimental", "experimental codecs (X)"},
			{"Video,Frame", "video codecs with frame-level multithreading"},
		}
	case "codecs":
		items = [][2]string{
			{"Encoding", "codecs with encoding support (E)"},
			{"Decoding", "codecs with decoding support (D)"},
			{"Video", "video codecs (V)"},
			{"Audio", "audio codecs (A)"},
			{"Subtitle", "subtitle codecs (S)"},
			{"Lossy", "lossy compression (L)"},
			{"Lossless", "lossless compression (S)"},
			{"Encoding,Video,Lossless", "lossless video encoders"},
		}
	case "formats", "muxers", "demuxers", "devices":
		items = [][2]string{
			{"Muxing", "muxing supported (E)"},
			{"Demuxing", "demuxing supported (D)"},
			{"DE", "both demuxing and muxing supported"},
			{"Device", "capture/playback device (d)"},
		}
	case "protocols":
		items = [][2]string{
			{"Input", "input protocols (I)"},
			{"Output", "output protocols (O)"},
			{"IO", "input and output protocols"},
		}
	case "sample-fmts", "sample-formats", "sample_formats":
		items = [][2]string{
			{"planar", "planar sample formats (s16p, fltp, ...)"},
			{"interleaved", "interleaved sample formats (s16, flt, ...)"},
			{"float", "32-bit IEEE float sample formats"},
			{"signed", "signed integer sample formats"},
			{"unsigned", "unsigned integer sample formats"},
			{"16bit", "16-bit sample formats"},
			{"32bit", "32-bit sample formats"},
		}
	case "layouts", "channel-layouts", "channel_layouts":
		items = [][2]string{
			{"LFE", "layouts containing LFE subwoofer channel"},
			{"2ch", "2-channel layouts"},
			{"6ch", "6-channel (5.1) layouts"},
			{"8ch", "8-channel (7.1) layouts"},
		}
	default:
		items = [][2]string{
			{"Video", "video capability entries"},
			{"Audio", "audio capability entries"},
			{"hardware", "hardware accelerated entries"},
			{"Timeline", "timeline-capable filters"},
			{"8-8-8", "8-8-8 bit-depth pixel formats"},
		}
	}
	printCompletionItemsWithInline(cmd, inlinePrefix, prefix, items)
}

func completionCommandKey(cmd *urfave.Command) string {
	if cmd == nil {
		return ""
	}
	lineage := cmd.Lineage()
	parts := make([]string, 0, len(lineage))
	for i := len(lineage) - 1; i >= 0; i-- {
		node := lineage[i]
		if node == nil || node == cmd.Root() {
			continue
		}
		if node.Name != "" {
			parts = append(parts, node.Name)
		}
	}
	if len(parts) == 0 {
		return cmd.Name
	}
	return strings.Join(parts, " ")
}
