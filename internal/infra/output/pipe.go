package output

import (
	"errors"
	"io"
	"os"
	"strings"
	"syscall"

	"github.com/mattn/go-isatty"
)

// IsBrokenPipe reports whether err represents a downstream pipe consumer
// closing stdout early (e.g. `one-more-ffmpeg ... | rg -m 1 ...` or `| head`).
func IsBrokenPipe(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.EPIPE) {
		return true
	}
	if isPlatformBrokenPipe(err) {
		return true
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "broken pipe") || strings.Contains(lower, "pipe is being closed")
}

// IsPipedOutput reports whether w is an *os.File connected to a non-TTY
// destination (such as a pipe to jq/ripgrep or file redirection).
func IsPipedOutput(w io.Writer) bool {
	file, ok := w.(*os.File)
	if !ok || file == nil {
		return false
	}
	return !isatty.IsTerminal(file.Fd()) && !isatty.IsCygwinTerminal(file.Fd())
}

// CompactHumanOutput normalizes multi-line human output into dense, single-space
// trimmed lines with blank lines removed so external line-oriented tools such
// as ripgrep (rg), grep, and awk can filter output cleanly.
func CompactHumanOutput(text string) string {
	if text == "" {
		return ""
	}
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	var b strings.Builder
	b.Grow(len(normalized))
	for line := range strings.SplitSeq(normalized, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		b.WriteString(trimmed)
		b.WriteByte('\n')
	}
	return b.String()
}
