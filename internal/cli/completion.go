package cli

import (
	"context"
	"fmt"
	"os"
	"strings"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	appcomp "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/completion"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/provider/official"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

type completionStateKey struct{}

type completionState struct {
	active        bool
	prevFlag      string
	prefix        string
	inlinePrefix  string
	strippedEmpty bool
	usedFlags     map[string]bool
}

func withCompletionState(ctx context.Context, state completionState) context.Context {
	return context.WithValue(ctx, completionStateKey{}, state)
}

func completionStateFrom(ctx context.Context) (completionState, bool) {
	if ctx == nil {
		return completionState{}, false
	}
	state, ok := ctx.Value(completionStateKey{}).(completionState)
	return state, ok && state.active
}

// prepareCompletionArgs inspects raw CLI args ending with
// `--generate-shell-completion`, extracts the flag/value prefix being
// completed, and strips trailing incomplete flags/tokens so urfave/cli/v3
// always routes cleanly to the target command's ShellComplete handler instead
// of treating `--generate-shell-completion` as a flag value or unknown flag.
func prepareCompletionArgs(args []string) ([]string, completionState) {
	state := completionState{active: true, usedFlags: map[string]bool{}}
	if len(args) < 2 || args[len(args)-1] != "--generate-shell-completion" {
		return args, state
	}
	prog := args[0]
	body := append([]string(nil), args[1:len(args)-1]...)

	// Record already-used flags (excluding the trailing token being completed).
	for i := 0; i < len(body); i++ {
		tok := body[i]
		if !strings.HasPrefix(tok, "-") || tok == "-" || tok == "--" {
			continue
		}
		name, _, hasEq := strings.Cut(tok, "=")
		if i < len(body)-1 || hasEq {
			state.usedFlags[name] = true
		}
		if takesValue[name] && !hasEq && i < len(body)-1 {
			i++
		}
	}

	if len(body) > 0 {
		last := body[len(body)-1]
		switch {
		// Case 1: trailing empty word after a value-taking flag (e.g. `update --channel ""`).
		case last == "" && len(body) >= 2 && takesValue[body[len(body)-2]]:
			state.prevFlag = body[len(body)-2]
			body = body[:len(body)-2]

		// Case 2: trailing value-taking flag directly before sentinel (e.g. `update --channel`).
		case takesValue[last]:
			state.prevFlag = last
			body = body[:len(body)-1]

		// Case 3: inline `--flag=prefix` for a value-taking flag (e.g. `update --channel=pr`).
		case strings.HasPrefix(last, "-") && strings.Contains(last, "="):
			flagName, val, _ := strings.Cut(last, "=")
			if takesValue[flagName] {
				state.prevFlag = flagName
				state.prefix = val
				state.inlinePrefix = flagName + "="
				body = body[:len(body)-1]
			}

		// Case 4: value prefix following a value-taking flag (e.g. `update --channel pr`).
		case len(body) >= 2 && takesValue[body[len(body)-2]] && !strings.HasPrefix(last, "-"):
			state.prevFlag = body[len(body)-2]
			state.prefix = last
			body = body[:len(body)-2]

		// Case 5: trailing empty word after a space (e.g. `update ""` or `capabilities ""`).
		case last == "":
			state.strippedEmpty = true
			body = body[:len(body)-1]

		// Case 6: partial flag or `-arg` token (e.g. `update --ch`, `root --`, or `common-args -b`).
		case strings.HasPrefix(last, "-"):
			state.prefix = last
			body = body[:len(body)-1]
		}
	}

	sanitized := make([]string, 0, len(body)+2)
	sanitized = append(sanitized, prog)
	sanitized = append(sanitized, body...)
	sanitized = append(sanitized, "--generate-shell-completion")
	return sanitized, state
}

func hasGenerateShellCompletion(args []string) bool {
	for _, arg := range args {
		if arg == "--generate-shell-completion" {
			return true
		}
	}
	return false
}

func completionLastArgsCtx(ctx context.Context, cmd *urfave.Command) (prev, last string) {
	if state, ok := completionStateFrom(ctx); ok {
		if state.prevFlag != "" || state.prefix != "" || state.strippedEmpty {
			return state.prevFlag, state.prefix
		}
		if cmd != nil && cmd.Root() != cmd {
			args := cmd.Args().Slice()
			if len(args) > 0 && args[len(args)-1] == "--generate-shell-completion" {
				args = args[:len(args)-1]
			}
			if len(args) > 0 {
				return "", args[len(args)-1]
			}
		}
		return "", ""
	}
	return completionLastArgs(cmd)
}

func completionLastArgs(cmd *urfave.Command) (prev, last string) {
	// Fallback when invoked without Run's completionState context.
	if n := len(os.Args); n >= 3 && os.Args[n-1] == "--generate-shell-completion" {
		if takesValue[os.Args[n-2]] {
			return os.Args[n-2], ""
		}
		if n >= 4 && takesValue[os.Args[n-3]] {
			return os.Args[n-3], os.Args[n-2]
		}
	}
	var args []string
	if cmd != nil && cmd.Root() != cmd {
		args = cmd.Args().Slice()
	} else {
		args = os.Args
	}
	if len(args) > 0 && args[len(args)-1] == "--generate-shell-completion" {
		args = args[:len(args)-1]
	}
	if len(args) == 0 {
		return "", ""
	}
	last = args[len(args)-1]
	if len(args) >= 2 {
		prev = args[len(args)-2]
	}
	return prev, last
}

func printCompletionItems(cmd *urfave.Command, prefix string, items [][2]string) {
	printCompletionItemsWithInline(cmd, "", prefix, items)
}

func printCompletionItemsWithInline(cmd *urfave.Command, inlinePrefix, prefix string, items [][2]string) {
	out := writerFor(cmd)
	for _, item := range items {
		if prefix != "" && !strings.HasPrefix(item[0], prefix) {
			continue
		}
		token := inlinePrefix + item[0]
		escaped := strings.ReplaceAll(token, ":", `\:`)
		if item[1] != "" {
			_, _ = fmt.Fprintf(out, "%s:%s\n", escaped, item[1])
		} else {
			_, _ = fmt.Fprintln(out, escaped)
		}
	}
}

// smartShellComplete wraps every CLI command with unified dynamic flag-value,
// subcommand, and flag completion across bash, zsh, fish, pwsh, and powershell.
func smartShellComplete(base urfave.ShellCompleteFunc) urfave.ShellCompleteFunc {
	return func(ctx context.Context, cmd *urfave.Command) {
		state, hasState := completionStateFrom(ctx)
		if hasState && state.prevFlag != "" {
			if completeKnownFlagValues(ctx, cmd, state.prevFlag, state.inlinePrefix, state.prefix) {
				return
			}
		}
		if base != nil {
			base(ctx, cmd)
			return
		}
		_, last := completionLastArgsCtx(ctx, cmd)
		if strings.HasPrefix(last, "-") {
			printCommandFlagsCompletion(cmd, last, state.usedFlags)
			return
		}
		if printed := printSubcommandsCompletion(cmd, last); printed > 0 {
			return
		}
		// Leaf commands with no positional subcommands immediately surface
		// their own flags on Tab so users can discover options effortlessly.
		printCommandFlagsCompletion(cmd, "", state.usedFlags)
	}
}

func printSubcommandsCompletion(cmd *urfave.Command, prefix string) int {
	if cmd == nil {
		return 0
	}
	var items [][2]string
	for _, sub := range cmd.Commands {
		if sub == nil || sub.Hidden || sub.Name == "help" {
			continue
		}
		items = append(items, [2]string{sub.Name, sub.Usage})
	}
	if len(items) == 0 {
		return 0
	}
	printCompletionItems(cmd, prefix, items)
	return len(items)
}

func printCommandFlagsCompletion(cmd *urfave.Command, prefix string, used map[string]bool) {
	if cmd == nil {
		return
	}
	seen := map[string]bool{}
	var items [][2]string
	appendFlags := func(flags []urfave.Flag) {
		for _, f := range flags {
			names := f.Names()
			if len(names) == 0 {
				continue
			}
			primary := names[0]
			flagTok := "--" + primary
			if len(primary) == 1 {
				flagTok = "-" + primary
			}
			if seen[flagTok] || (used != nil && used[flagTok]) {
				continue
			}
			seen[flagTok] = true
			usage := ""
			if df, ok := f.(urfave.DocGenerationFlag); ok {
				usage = strings.TrimSpace(df.GetUsage())
			}
			items = append(items, [2]string{flagTok, usage})
		}
	}
	appendFlags(cmd.Flags)
	if root := cmd.Root(); root != nil && root != cmd {
		appendFlags(root.Flags)
	}
	if !seen["--help"] {
		items = append(items, [2]string{"--help", "show help"})
	}
	printCompletionItems(cmd, prefix, items)
}

func completeKnownFlagValues(ctx context.Context, cmd *urfave.Command, flagName, inlinePrefix, prefix string) bool {
	cmdName := ""
	if cmd != nil {
		cmdName = cmd.Name
	}
	switch flagName {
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
		items := [][2]string{{official.ProviderID, "official FFmpeg-Builds latest provider"}}
		if custom, err := loadCustomProviders(); err == nil {
			for _, entry := range custom {
				items = append(items, [2]string{entry.ID, "custom provider (" + entry.URL + ")"})
			}
		}
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, items)
		return true
	case "--target":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"win64", "Windows x86_64"},
			{"linux64", "Linux x86_64"},
		})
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
			{"master", "FFmpeg master snapshot line (default)"},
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
	default:
		_ = ctx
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

func configureCompletionCommand(c *urfave.Command) {
	c.Hidden = false
	c.Usage = "generate dynamic shell completion or auto-install for current shell"
	c.ArgsUsage = "<bash|zsh|fish|pwsh|powershell|install|update|uninstall|detect>"
	c.Description = `Generate dynamic completion scripts or auto-detect and install completion
for the current shell.

Supported shells ONLY:
  bash        Bash
  zsh         Zsh
  fish        Fish
  pwsh        PowerShell 7+
  powershell  Windows PowerShell 5.1

Unsupported shells (including cmd) are explicitly rejected.

Examples:
  one-more-ffmpeg completion install             # auto-detect current shell and install
  one-more-ffmpeg completion update              # refresh all already-installed shell completions
  one-more-ffmpeg completion detect              # show detected shell and target profile path
  one-more-ffmpeg completion bash                # print dynamic bash completion script
  one-more-ffmpeg completion pwsh                # print dynamic PowerShell 7 script
  one-more-ffmpeg completion powershell          # print dynamic Windows PowerShell 5 script`

	c.Commands = []*urfave.Command{
		completionScriptCommand("bash", nil, "output dynamic bash completion script"),
		completionScriptCommand("zsh", nil, "output dynamic zsh completion script"),
		completionScriptCommand("fish", nil, "output dynamic fish completion script"),
		completionScriptCommand("pwsh", []string{"pwsh7", "powershell7", "powershell-7", "pwsh-7"}, "output dynamic PowerShell 7 completion script"),
		completionScriptCommand("powershell", []string{"powershell5", "powershell-5", "winps", "windows-powershell"}, "output dynamic Windows PowerShell 5.1 completion script"),
		completionInstallCommand(),
		completionUpdateCommand(),
		completionUninstallCommand(),
		completionDetectCommand(),
	}

	c.ShellComplete = func(ctx context.Context, cmd *urfave.Command) {
		_, last := completionLastArgsCtx(ctx, cmd)
		if strings.HasPrefix(last, "-") {
			state, _ := completionStateFrom(ctx)
			printCommandFlagsCompletion(cmd, last, state.usedFlags)
			return
		}
		printCompletionItems(cmd, last, [][2]string{
			{"bash", "output dynamic bash completion script"},
			{"zsh", "output dynamic zsh completion script"},
			{"fish", "output dynamic fish completion script"},
			{"pwsh", "output dynamic PowerShell 7 completion script"},
			{"powershell", "output dynamic Windows PowerShell 5.1 completion script"},
			{"install", "auto-detect active shell and install dynamic completion"},
			{"update", "refresh all already-installed shell completion hooks"},
			{"uninstall", "remove installed dynamic completion hook"},
			{"detect", "detect the active shell and completion target path"},
		})
	}

	c.Action = func(ctx context.Context, cmd *urfave.Command) error {
		if err := rejectPlainTextUnderJSON(cmd); err != nil {
			return err
		}
		if cmd.NArg() > 1 {
			return apperrors.New(apperrors.E7001, "expected at most one shell argument").
				WithDetails(map[string]any{"args": cmd.Args().Slice(), "supported": appcomp.SupportedShells()})
		}
		if cmd.NArg() == 1 {
			shell := cmd.Args().First()
			script, err := appcomp.RenderScript(shell, resolveSelfExecutable())
			if err != nil {
				return err
			}
			_, err = fmt.Fprint(writerFor(cmd), script)
			return err
		}
		return urfave.DefaultShowSubcommandHelp(cmd)
	}

	// Ensure completion subcommands inherit the same writers and error handlers
	// configured on root (urfave creates the completion command during setup).
	if root := c.Root(); root != nil {
		var applyWriters func(*urfave.Command)
		applyWriters = func(node *urfave.Command) {
			node.Writer = root.Writer
			node.ErrWriter = root.ErrWriter
			node.OnUsageError = root.OnUsageError
			node.ExitErrHandler = root.ExitErrHandler
			node.ShellComplete = smartShellComplete(node.ShellComplete)
			for _, child := range node.Commands {
				applyWriters(child)
			}
		}
		applyWriters(c)
	}
}

func completionScriptCommand(shell string, aliases []string, usage string) *urfave.Command {
	return &urfave.Command{
		Name:    shell,
		Aliases: aliases,
		Usage:   usage,
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectPlainTextUnderJSON(cmd); err != nil {
				return err
			}
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			script, err := appcomp.RenderScript(shell, resolveSelfExecutable())
			if err != nil {
				return err
			}
			_, err = fmt.Fprint(writerFor(cmd), script)
			return err
		},
	}
}

func completionInstallCommand() *urfave.Command {
	return completionManageCommand("install", "auto-detect active shell and install dynamic completion", true)
}

func completionUpdateCommand() *urfave.Command {
	return &urfave.Command{
		Name:      "update",
		Aliases:   []string{"refresh"},
		Usage:     "refresh all already-installed shell completion hooks (or a selected shell)",
		ArgsUsage: "[bash|zsh|fish|pwsh|powershell]",
		Flags: []urfave.Flag{
			&urfave.StringFlag{Name: "shell", Usage: "target shell: bash|zsh|fish|pwsh|powershell (omit to refresh all installed shells)"},
			&urfave.StringFlag{Name: "path", Usage: "override target shell profile/completion file path"},
			&urfave.BoolFlag{Name: "dry-run", Usage: "preview targets without writing files"},
		},
		ShellComplete: completeShellFlagOrArg,
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectPlainTextUnderJSON(cmd); err != nil {
				return err
			}
			if cmd.NArg() > 1 {
				return apperrors.New(apperrors.E7001, "expected at most one shell argument").
					WithDetails(map[string]any{"args": cmd.Args().Slice(), "supported": appcomp.SupportedShells()})
			}
			shellFlag := strings.TrimSpace(cmd.String("shell"))
			if shellFlag != "" && cmd.NArg() == 1 {
				return apperrors.New(apperrors.E7001, "specify shell either as an argument or via --shell, not both")
			}
			shell := shellFlag
			if shell == "" && cmd.NArg() == 1 {
				shell = strings.TrimSpace(cmd.Args().First())
			}

			outcome, err := appcomp.RefreshInstalled(appcomp.RefreshOptions{
				Shell:          shell,
				Path:           cmd.String("path"),
				SelfExecutable: resolveSelfExecutable(),
				DryRun:         cmd.Bool("dry-run"),
			})
			if err != nil {
				return err
			}

			var out strings.Builder
			if len(outcome.Refreshed) == 0 {
				out.WriteString("update: no installed shell completion hooks found (run 'one-more-ffmpeg completion install' first)\n")
			} else {
				for _, res := range outcome.Refreshed {
					fmt.Fprintf(&out, "update: shell=%s path=%s dry_run=%v applied=%v changed=%v\n",
						res.Shell, res.TargetPath, res.DryRun, res.Applied, res.Changed)
				}
				if !cmd.Bool("dry-run") && outcome.ActiveReloadHint != "" {
					fmt.Fprintf(&out, "reload: %s\n", outcome.ActiveReloadHint)
				}
			}
			for _, w := range outcome.Warnings {
				fmt.Fprintf(&out, "warning: %s\n", w)
			}
			_, err = fmt.Fprint(writerFor(cmd), out.String())
			return err
		},
	}
}

func completionUninstallCommand() *urfave.Command {
	return completionManageCommand("uninstall", "remove managed dynamic completion hook for active or selected shell", false)
}

func completionManageCommand(name, usage string, install bool) *urfave.Command {
	return &urfave.Command{
		Name:      name,
		Usage:     usage,
		ArgsUsage: "[bash|zsh|fish|pwsh|powershell]",
		Flags: []urfave.Flag{
			&urfave.StringFlag{Name: "shell", Usage: "target shell: bash|zsh|fish|pwsh|powershell (auto-detected when omitted)"},
			&urfave.StringFlag{Name: "path", Usage: "override target shell profile/completion file path"},
			&urfave.BoolFlag{Name: "dry-run", Usage: "preview target path and action without writing files"},
		},
		ShellComplete: completeShellFlagOrArg,
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectPlainTextUnderJSON(cmd); err != nil {
				return err
			}
			if cmd.NArg() > 1 {
				return apperrors.New(apperrors.E7001, "expected at most one shell argument").
					WithDetails(map[string]any{"args": cmd.Args().Slice(), "supported": appcomp.SupportedShells()})
			}
			shellFlag := strings.TrimSpace(cmd.String("shell"))
			if shellFlag != "" && cmd.NArg() == 1 {
				return apperrors.New(apperrors.E7001, "specify shell either as an argument or via --shell, not both")
			}
			shell := shellFlag
			if shell == "" && cmd.NArg() == 1 {
				shell = strings.TrimSpace(cmd.Args().First())
			}

			opts := appcomp.InstallOptions{
				Shell:          shell,
				Path:           cmd.String("path"),
				SelfExecutable: resolveSelfExecutable(),
				DryRun:         cmd.Bool("dry-run"),
			}
			var res appcomp.InstallResult
			var err error
			if install {
				res, err = appcomp.Install(opts)
			} else {
				res, err = appcomp.Uninstall(opts)
			}
			if err != nil {
				return err
			}

			var out strings.Builder
			fmt.Fprintf(&out, "%s: shell=%s source=%s path=%s dry_run=%v applied=%v changed=%v\n",
				name, res.Shell, res.DetectSource, res.TargetPath, res.DryRun, res.Applied, res.Changed)
			if install && !res.DryRun && res.ReloadHint != "" {
				fmt.Fprintf(&out, "reload: %s\n", res.ReloadHint)
			}
			_, err = fmt.Fprint(writerFor(cmd), out.String())
			return err
		},
	}
}

func completionDetectCommand() *urfave.Command {
	return &urfave.Command{
		Name:  "detect",
		Usage: "detect the active shell and show where completion would be installed",
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectPlainTextUnderJSON(cmd); err != nil {
				return err
			}
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			det, err := appcomp.DetectShell(appcomp.DetectOptions{})
			if err != nil {
				return err
			}
			target, err := appcomp.TargetPath(det.Shell, "", "", "")
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(writerFor(cmd), "shell: %s\nsource: %s\ntarget: %s\n", det.Shell, det.Source, target)
			return err
		},
	}
}

func completeShellFlagOrArg(ctx context.Context, cmd *urfave.Command) {
	prev, last := completionLastArgsCtx(ctx, cmd)
	if prev == "--shell" || !strings.HasPrefix(last, "-") {
		prefix := last
		if prev == "--shell" && strings.HasPrefix(last, "-") {
			prefix = ""
		}
		printCompletionItems(cmd, prefix, [][2]string{
			{"bash", "Bash dynamic completion"},
			{"zsh", "Zsh dynamic completion"},
			{"fish", "Fish dynamic completion"},
			{"pwsh", "PowerShell 7+ dynamic completion"},
			{"powershell", "Windows PowerShell 5.1 dynamic completion"},
		})
		return
	}
	state, _ := completionStateFrom(ctx)
	printCommandFlagsCompletion(cmd, last, state.usedFlags)
}
