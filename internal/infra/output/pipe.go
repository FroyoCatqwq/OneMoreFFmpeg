package output

import (
	"errors"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"syscall"

	"github.com/mattn/go-isatty"
)

// IsBrokenPipe reports whether err represents a downstream pipe consumer
// closing stdout early (e.g. `one-more-ffmpeg ... | jq '.bad['`, `| head`,
// `| less`, `| more`, `| rg -m 1`).
func IsBrokenPipe(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.EPIPE) || errors.Is(err, io.ErrClosedPipe) {
		return true
	}
	if isPlatformBrokenPipe(err) {
		return true
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "broken pipe") ||
		strings.Contains(lower, "pipe is being closed") ||
		strings.Contains(lower, "pipe has been ended") ||
		strings.Contains(lower, "closed pipe")
}

// unwrapWriter follows optional Unwrap() io.Writer wrappers (such as
// PipeSafeWriter) to reach the underlying *os.File for TTY/pipe inspection.
func unwrapWriter(w io.Writer) io.Writer {
	for w != nil {
		unwrapper, ok := w.(interface{ Unwrap() io.Writer })
		if !ok {
			break
		}
		next := unwrapper.Unwrap()
		if next == nil || next == w {
			break
		}
		w = next
	}
	return w
}

// PipeSafeWriter wraps stdout so downstream broken-pipe errors (EPIPE,
// ERROR_BROKEN_PIPE, ERROR_NO_DATA) are recorded and swallowed cleanly across
// all write paths (including urfave/cli help templates and completion scripts),
// while genuine non-pipe write errors (e.g. ENOSPC) are still returned intact.
type PipeSafeWriter struct {
	w      io.Writer
	broken atomic.Bool
}

// NewPipeSafeWriter wraps w in a PipeSafeWriter (returning w directly if it is
// already wrapped).
func NewPipeSafeWriter(w io.Writer) *PipeSafeWriter {
	if existing, ok := w.(*PipeSafeWriter); ok {
		return existing
	}
	return &PipeSafeWriter{w: w}
}

// Unwrap exposes the underlying writer for TTY and pipe-handle inspection.
func (p *PipeSafeWriter) Unwrap() io.Writer {
	if p == nil {
		return nil
	}
	return p.w
}

// Broken reports whether a downstream broken-pipe write error was observed.
func (p *PipeSafeWriter) Broken() bool {
	return p != nil && p.broken.Load()
}

// Write forwards p to the underlying writer; if the downstream pipe has closed,
// Write records Broken()=true and reports len(p), nil so callers never leak
// spurious template/write errors to stderr.
func (p *PipeSafeWriter) Write(b []byte) (int, error) {
	if p == nil || p.w == nil {
		return len(b), nil
	}
	if p.broken.Load() {
		return len(b), nil
	}
	n, err := p.w.Write(b)
	if err != nil && IsBrokenPipe(err) {
		p.broken.Store(true)
		return len(b), nil
	}
	return n, err
}

// IsTerminalOutput reports whether w is an *os.File connected to an interactive
// terminal (TTY / Windows Console / Cygwin / Mintty). It unwraps PipeSafeWriter
// and other Unwrap() io.Writer wrappers before inspecting the file descriptor.
func IsTerminalOutput(w io.Writer) bool {
	file, ok := unwrapWriter(w).(*os.File)
	if !ok || file == nil {
		return false
	}
	return isatty.IsTerminal(file.Fd()) || isatty.IsCygwinTerminal(file.Fd())
}

// IsPipedOutput reports whether w is an *os.File connected to a non-TTY
// destination (such as a pipe to jq/head/less/more/rg/grep/awk/cut or file redirection).
func IsPipedOutput(w io.Writer) bool {
	file, ok := unwrapWriter(w).(*os.File)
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
