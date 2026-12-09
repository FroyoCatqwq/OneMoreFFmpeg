package ffexec

import (
	"context"
	"runtime"
	"strings"
)

// CommandReporter receives every FFmpeg-family process OneMoreFFmpeg is about
// to start, so callers can show users the exact command they can rerun by hand.
// Implementations must be safe for concurrent use: capability probes run in
// parallel.
type CommandReporter func(executable string, args []string)

type commandReporterKey struct{}

// WithCommandReporter attaches reporter to ctx. A nil reporter is ignored.
func WithCommandReporter(ctx context.Context, reporter CommandReporter) context.Context {
	if reporter == nil {
		return ctx
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, commandReporterKey{}, reporter)
}

func commandReporterFrom(ctx context.Context) CommandReporter {
	if ctx == nil {
		return nil
	}
	reporter, _ := ctx.Value(commandReporterKey{}).(CommandReporter)
	return reporter
}

// FormatCommand renders executable + args as one copy-pasteable command line
// for the current platform: POSIX shell quoting on Unix, cmd.exe / PowerShell
// compatible double quoting on Windows.
func FormatCommand(executable string, args []string) string {
	return formatCommandFor(runtime.GOOS, executable, args)
}

func formatCommandFor(goos, executable string, args []string) string {
	quote := quotePOSIX
	if goos == "windows" {
		quote = quoteWindows
	}
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, quote(executable))
	for _, arg := range args {
		parts = append(parts, quote(arg))
	}
	return strings.Join(parts, " ")
}

func isSafePOSIXRune(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return true
	}
	return strings.ContainsRune("-_./:=+,@%", r)
}

func quotePOSIX(value string) string {
	if value == "" {
		return "''"
	}
	safe := true
	for _, r := range value {
		if !isSafePOSIXRune(r) {
			safe = false
			break
		}
	}
	if safe {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func isSafeWindowsRune(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return true
	}
	return strings.ContainsRune(`-_./\:=+,@`, r)
}

// quoteWindows follows the CommandLineToArgvW rules used by Go's os/exec:
// backslashes are literal unless they precede a double quote.
func quoteWindows(value string) string {
	if value == "" {
		return `""`
	}
	safe := true
	for _, r := range value {
		if !isSafeWindowsRune(r) {
			safe = false
			break
		}
	}
	if safe {
		return value
	}
	var b strings.Builder
	b.WriteByte('"')
	slashes := 0
	for _, r := range value {
		switch r {
		case '\\':
			slashes++
			continue
		case '"':
			b.WriteString(strings.Repeat(`\`, slashes*2+1))
			b.WriteByte('"')
		default:
			b.WriteString(strings.Repeat(`\`, slashes))
			b.WriteRune(r)
		}
		slashes = 0
	}
	b.WriteString(strings.Repeat(`\`, slashes*2))
	b.WriteByte('"')
	return b.String()
}
