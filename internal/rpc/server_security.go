package rpc

import (
	"fmt"
	"strings"

	"connectrpc.com/connect/v2"
)

const (
	maxRPCExecArgs     = 64
	maxRPCArgBytes     = 4096
	maxRPCParamStrLen  = 4096
	maxRPCWhereExprLen = 1024
)

// allowedRPCExecCommands restricts remote /omf.v2.Service/Exec and ExecStream
// to read-only inspection and probing commands so a remote caller cannot invoke
// mutating, installing, uninstalling, PATH-modifying, or recursive commands.
var allowedRPCExecCommands = map[string]bool{
	"version":      true,
	"detect":       true,
	"validate":     true,
	"capabilities": true,
	"hardware":     true,
	"preflight":    true,
	"doctor":       true,
}

// blockedRPCFlags lists CLI flag names (without leading `-` or `--`) that are
// forbidden in remote RPC Exec/ExecStream arguments because they write files on
// the server, override outbound proxies, trigger expensive full-disk scans, or
// emit plain-text help/completion output that breaks the structured wire format.
var blockedRPCFlags = map[string]string{
	"output-file":               "--output-file file writes are not permitted over RPC",
	"output":                    "--output/--output-file file writes are not permitted over RPC",
	"cache-dir":                 "--cache-dir overrides are not permitted over RPC",
	"proxy":                     "--proxy overrides are not permitted over RPC",
	"github-mirror":             "--github-mirror overrides are not permitted over RPC",
	"scan":                      "--scan filesystem scans are not permitted over RPC",
	"roots":                     "--roots filesystem scans are not permitted over RPC",
	"recursive":                 "--recursive filesystem scans are not permitted over RPC",
	"include-network":           "--include-network scans are not permitted over RPC",
	"include-removable":         "--include-removable scans are not permitted over RPC",
	"help":                      "plain-text help flags are not permitted over RPC",
	"h":                         "plain-text help flags are not permitted over RPC",
	"usage":                     "plain-text usage flags are not permitted over RPC",
	"in-detail-usage":           "plain-text usage flags are not permitted over RPC",
	"generate-shell-completion": "shell completion generation is not permitted over RPC",
}

var blockedRemoteInputSchemes = []string{
	"http://", "https://", "ftp://", "ftps://",
	"rtmp://", "rtmps://", "rtsp://", "rtsps://",
	"tcp://", "udp://", "rtp://", "srt://",
	"smb://", "cifs://",
	"file://", "pipe:", "concat:", "subfile:", "crypto:", "data:",
}

// rpcExecValueFlags enumerates value-taking flags across global and allowed
// read-only RPC commands so validateRPCExecArgs advances past consumed values
// and cannot be tricked into treating a flag value of "--" as an end-of-flags
// delimiter while urfave/cli/v3 consumes it as a normal flag value.
var rpcExecValueFlags = map[string]bool{
	"log-level": true, "dir": true, "roots": true, "max-depth": true, "max-files": true,
	"timeout": true, "probe-timeout": true, "only": true, "installation-id": true,
	"help-topic": true, "topic": true, "cache-dir": true, "ffmpeg": true,
	"match": true, "flags": true, "scope": true, "proxy": true, "github-mirror": true,
	"list": true, "options": true, "common-args": true, "inspect": true,
	"cmd": true, "concurrency": true, "probe-subtitle": true,
	"codec": true, "codecs": true, "encoder": true, "decoder": true,
	"hwaccel": true, "filter": true, "format": true, "media-type": true,
	"subtitle-mode": true, "subtitle-format": true, "input": true,
	"chunk-size-mib": true, "status": true, "tag": true,
	"smb-max-rtt-ms": true, "smb-max-jitter-ms": true, "smb-min-mbps": true,
	"output-format": true, "detail": true, "where": true,
	"limit": true, "cursor": true, "output-file": true, "output": true,
}

var rpcDashDashCapabilitiesSubcmds = map[string]bool{
	"check-args": true, "check": true, "inspect": true, "expr": true,
	"common-args": true, "batch": true, "topic": true, "help-topic": true,
}

func validateRPCExecArgs(args []string) error {
	if len(args) == 0 {
		return connect.NewError(connect.CodeInvalidArgument, "args must not be empty")
	}
	if len(args) > maxRPCExecArgs {
		return connect.NewError(connect.CodeInvalidArgument,
			fmt.Sprintf("too many args (%d > max %d)", len(args), maxRPCExecArgs))
	}
	for i, arg := range args {
		if err := validateControlFree(fmt.Sprintf("args[%d]", i), arg, maxRPCArgBytes); err != nil {
			return err
		}
	}

	first := strings.TrimSpace(args[0])
	if first == "" {
		return connect.NewError(connect.CodeInvalidArgument, "args[0] must not be empty")
	}
	if first != args[0] {
		return connect.NewError(connect.CodeInvalidArgument,
			"args[0] must not contain leading or trailing whitespace")
	}
	if strings.HasPrefix(first, "-") {
		return connect.NewError(connect.CodeInvalidArgument,
			"args[0] must be a command name, not a flag; pass structured fields (output_format, detail, where, limit, cursor, no_cache) in the RPC request")
	}
	if first == "serve" || first == "client" || first == "mcp" {
		return connect.NewError(connect.CodeInvalidArgument,
			fmt.Sprintf("command %q cannot be invoked recursively over RPC", first))
	}
	if !allowedRPCExecCommands[first] {
		return connect.NewError(connect.CodePermissionDenied,
			fmt.Sprintf("command %q is not permitted over RPC (allowed read-only commands: version, detect, validate, capabilities, hardware, preflight, doctor)", first))
	}

	inPositional := false
	subcmd := ""
	for i := 1; i < len(args); i++ {
		arg := args[i]
		trimmed := strings.TrimSpace(arg)
		if !inPositional && trimmed != arg &&
			(trimmed == "--" || strings.HasPrefix(trimmed, "-") || trimmed == "help" || trimmed == "h") {
			return connect.NewError(connect.CodeInvalidArgument,
				fmt.Sprintf("args[%d] must not contain leading or trailing whitespace around flags or reserved tokens", i))
		}
		if inPositional {
			continue
		}
		if trimmed == "--" {
			if first != "capabilities" || !rpcDashDashCapabilitiesSubcmds[subcmd] {
				return connect.NewError(connect.CodeInvalidArgument,
					`"--" separator is only permitted for capabilities check-args/inspect/common-args/topic/batch subcommands over RPC`)
			}
			inPositional = true
			continue
		}
		if trimmed == "help" || trimmed == "h" {
			return connect.NewError(connect.CodeInvalidArgument, "plain-text help subcommand is not permitted over RPC")
		}
		if !strings.HasPrefix(trimmed, "-") || trimmed == "-" {
			if subcmd == "" {
				subcmd = strings.ToLower(trimmed)
			}
			continue
		}
		exactDoubleDash := strings.HasPrefix(trimmed, "--") && !strings.HasPrefix(trimmed, "---")
		flagName, flagVal, hasEq := splitFlagToken(trimmed)
		if reason, blocked := blockedRPCFlags[flagName]; blocked {
			return connect.NewError(connect.CodeInvalidArgument, reason)
		}
		if flagName == "input" || flagName == "dir" || flagName == "ffmpeg" {
			val := flagVal
			if !hasEq && i+1 < len(args) {
				next := args[i+1]
				if isRPCHelpOrUsageFlag(next) {
					return connect.NewError(connect.CodeInvalidArgument,
						fmt.Sprintf("%s value must not be a help/usage flag over RPC", flagName))
				}
				val = next
				// Only advance past args[i+1] on exact `--` flags so single-dash
				// tokens like `-dir --output-file ...` cannot skip inspection of
				// `--output-file` before rewriteCapabilitiesCommonArgs promotes it.
				if exactDoubleDash {
					i++
				}
			}
			if strings.TrimSpace(val) == "--" {
				return connect.NewError(connect.CodeInvalidArgument,
					fmt.Sprintf("%s value must not be \"--\" over RPC", flagName))
			}
			if err := validateRPCLocalPath(flagName, val); err != nil {
				return err
			}
			continue
		}
		if exactDoubleDash && !hasEq && rpcExecValueFlags[flagName] && i+1 < len(args) {
			if isRPCHelpOrUsageFlag(args[i+1]) {
				return connect.NewError(connect.CodeInvalidArgument,
					fmt.Sprintf("--%s value must not be a help/usage flag over RPC", flagName))
			}
			i++
		}
	}
	return nil
}

func isRPCHelpOrUsageFlag(arg string) bool {
	trimmed := strings.TrimSpace(arg)
	if !strings.HasPrefix(trimmed, "-") {
		return false
	}
	name, _, _ := splitFlagToken(trimmed)
	switch name {
	case "help", "h", "usage", "in-detail-usage", "generate-shell-completion":
		return true
	default:
		return false
	}
}

func splitFlagToken(arg string) (name, val string, hasEq bool) {
	trimmed := strings.TrimLeft(arg, "-")
	name, val, hasEq = strings.Cut(trimmed, "=")
	return strings.ToLower(strings.TrimSpace(name)), val, hasEq
}

func validateControlFree(field, s string, maxLen int) error {
	if len(s) > maxLen {
		return connect.NewError(connect.CodeInvalidArgument,
			fmt.Sprintf("%s exceeds maximum length (%d bytes)", field, maxLen))
	}
	for i := range len(s) {
		b := s[i]
		if b == 0 || b == '\r' || b == '\n' {
			return connect.NewError(connect.CodeInvalidArgument,
				fmt.Sprintf("%s contains disallowed control characters", field))
		}
	}
	return nil
}

func validateRPCInputPath(raw string) error {
	return validateRPCLocalPath("input", raw)
}

func validateRPCLocalPath(field, raw string) error {
	if err := validateControlFree(field, raw, maxRPCParamStrLen); err != nil {
		return err
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if len(trimmed) >= 2 && (trimmed[0] == '\\' || trimmed[0] == '/') && (trimmed[1] == '\\' || trimmed[1] == '/') {
		return connect.NewError(connect.CodeInvalidArgument,
			fmt.Sprintf("UNC/SMB network paths are not permitted for %s over RPC", field))
	}
	low := strings.ToLower(trimmed)
	for _, scheme := range blockedRemoteInputSchemes {
		if strings.HasPrefix(low, scheme) {
			return connect.NewError(connect.CodeInvalidArgument,
				fmt.Sprintf("%s scheme %q is not permitted over RPC", field, scheme))
		}
	}
	return nil
}

func validateSimpleQueryParams(p SimpleQueryParams) error {
	if err := validateControlFree("detail", p.Detail, 64); err != nil {
		return err
	}
	if err := validateControlFree("cursor", p.Cursor, 256); err != nil {
		return err
	}
	if err := validateControlFree("where", p.Where, maxRPCWhereExprLen); err != nil {
		return err
	}
	return validateControlFree("output_format", p.OutputFormat, 32)
}

func validateCapabilitiesListParams(p CapabilitiesListParams) error {
	for _, pair := range [][2]string{
		{"kind", p.Kind},
		{"match", p.Match},
		{"flags", p.Flags},
		{"installation_id", p.InstallationID},
		{"detail", p.Detail},
		{"cursor", p.Cursor},
		{"output_format", p.OutputFormat},
	} {
		if err := validateControlFree(pair[0], pair[1], maxRPCParamStrLen); err != nil {
			return err
		}
	}
	if err := validateRPCLocalPath("dir", p.Dir); err != nil {
		return err
	}
	if err := validateRPCLocalPath("ffmpeg", p.FFmpeg); err != nil {
		return err
	}
	return validateControlFree("where", p.Where, maxRPCWhereExprLen)
}

func validatePreflightParams(p PreflightParams) error {
	for _, pair := range [][2]string{
		{"scope", p.Scope},
		{"codec", p.Codec},
		{"format", p.Format},
		{"subtitle_mode", p.SubtitleMode},
		{"subtitle_format", p.SubtitleFormat},
		{"installation_id", p.InstallationID},
		{"detail", p.Detail},
		{"cursor", p.Cursor},
		{"output_format", p.OutputFormat},
	} {
		if err := validateControlFree(pair[0], pair[1], maxRPCParamStrLen); err != nil {
			return err
		}
	}
	if err := validateRPCLocalPath("dir", p.Dir); err != nil {
		return err
	}
	if err := validateRPCLocalPath("ffmpeg", p.FFmpeg); err != nil {
		return err
	}
	for _, sl := range []struct {
		name string
		vals []string
	}{
		{"codecs", p.Codecs},
		{"media_types", p.MediaTypes},
		{"decoders", p.Decoders},
		{"hwaccels", p.HWAccels},
		{"filters", p.Filters},
		{"status_filters", p.StatusFilters},
		{"tag_filters", p.TagFilters},
	} {
		if err := validateStringSlice(sl.name, sl.vals, maxRPCBatchItems, maxRPCParamStrLen); err != nil {
			return err
		}
	}
	if err := validateRPCInputPath(p.Input); err != nil {
		return err
	}
	return validateControlFree("where", p.Where, maxRPCWhereExprLen)
}

func resolveTypedRPCOutputFormat(raw string) (string, error) {
	format := strings.ToLower(strings.TrimSpace(raw))
	if format == "" {
		return "json", nil
	}
	if format != "json" && format != "ndjson" {
		return "", connect.NewError(connect.CodeInvalidArgument,
			fmt.Sprintf("unsupported typed RPC output_format %q (use json or experimental ndjson)", raw))
	}
	return format, nil
}
