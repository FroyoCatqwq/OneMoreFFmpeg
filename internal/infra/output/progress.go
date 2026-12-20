package output

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/dustin/go-humanize"
	"github.com/mattn/go-isatty"
	"github.com/vbauerster/mpb/v8"
	"github.com/vbauerster/mpb/v8/decor"
)

func humanBytes(n int64) string { return humanize.Bytes(uint64(max(n, 0))) }

// Progress reports byte-transfer progress. The terminal states are distinct:
// a failed or aborted transfer must never render as 100%/complete. All methods
// are safe to call concurrently and terminal transitions are idempotent.
type Progress interface {
	Update(n int64)
	Complete()
	Fail(err error)
	Abort()
	// Close releases renderer resources only. It never marks success and is
	// intended for deferred cleanup on paths that did not reach a terminal state.
	Close()
}

type noopProgress struct{}

func (noopProgress) Update(int64) {}
func (noopProgress) Complete()    {}
func (noopProgress) Fail(error)   {}
func (noopProgress) Abort()       {}
func (noopProgress) Close()       {}

// terminalState guards idempotent terminal transitions.
type terminalState struct {
	once  sync.Once
	mu    sync.RWMutex
	state string // "", "completed", "failed", "aborted"
}

func (t *terminalState) set(state string, fn func()) bool {
	applied := false
	t.once.Do(func() {
		t.mu.Lock()
		t.state = state
		t.mu.Unlock()
		fn()
		applied = true
	})
	return applied
}

func (t *terminalState) current() string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.state
}

// stepProgress renders plain stage lines for non-interactive output.
type stepProgress struct {
	w       io.Writer
	label   string
	total   int64
	current int64
	mu      sync.Mutex
	lastPct int
	term    terminalState
}

func (s *stepProgress) Update(n int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.term.current() != "" {
		return
	}
	s.current = max(s.current, n)
	if s.total <= 0 {
		return // unknown total: never invent a percentage
	}
	pct := int(n * 100 / s.total)
	// Only 25/50/75 are progress milestones. 100% is a SUCCESS terminal state
	// printed exclusively by Complete(): receiving all bytes does not mean the
	// checksum/commit succeeded, so Update must never render 100%.
	if pct >= 100 {
		return
	}
	milestone := (pct / 25) * 25
	if milestone > s.lastPct {
		s.lastPct = milestone
		_, _ = fmt.Fprintf(s.w, "%s: %d%%\n", s.label, milestone)
	}
}

func (s *stepProgress) terminalLine(status string, withErr error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	received := humanBytes(s.current)
	if s.total > 0 {
		if status == "completed" {
			_, _ = fmt.Fprintf(s.w, "%s: completed 100%% (%s)\n", s.label, humanBytes(s.total))
		} else if withErr != nil {
			_, _ = fmt.Fprintf(s.w, "%s: %s after %s/%s (%v)\n", s.label, status, received, humanBytes(s.total), withErr)
		} else {
			_, _ = fmt.Fprintf(s.w, "%s: %s at %s/%s\n", s.label, status, received, humanBytes(s.total))
		}
		return
	}
	// Unknown total: report bytes received without a fabricated percentage.
	if withErr != nil {
		_, _ = fmt.Fprintf(s.w, "%s: %s after %s (%v)\n", s.label, status, received, withErr)
	} else {
		_, _ = fmt.Fprintf(s.w, "%s: %s (%s received)\n", s.label, status, received)
	}
}

func (s *stepProgress) Complete() {
	s.term.set("completed", func() { s.terminalLine("completed", nil) })
}

func (s *stepProgress) Fail(err error) {
	if err == nil {
		err = errors.New("unknown error")
	}
	s.term.set("failed", func() { s.terminalLine("failed", err) })
}

func (s *stepProgress) Abort() {
	s.term.set("aborted", func() { s.terminalLine("cancelled", nil) })
}

func (s *stepProgress) Close() { /* no renderer resources */ }

// mpbProgress renders an animated bar on a TTY via github.com/vbauerster/mpb/v8.
type mpbProgress struct {
	w         io.Writer
	label     string
	total     int64
	container *mpb.Progress
	bar       *mpb.Bar
	mu        sync.Mutex
	current   int64
	closed    bool
	term      terminalState
	waitOnce  sync.Once
}

func newMPBProgress(w io.Writer, label string, total int64) *mpbProgress {
	container := mpb.New(
		mpb.WithOutput(w),
		mpb.WithRefreshRate(100*time.Millisecond),
		mpb.WithAutoRefresh(),
	)
	var bar *mpb.Bar
	if total > 0 {
		bar = container.New(total,
			mpb.BarStyle().Lbound("[").Filler("=").Tip(">").Padding("-").Rbound("]"),
			mpb.PrependDecorators(
				decor.Name(label+" "),
			),
			mpb.AppendDecorators(
				decor.Counters(decor.SizeB1024(0), "% .2f / % .2f"),
				decor.Percentage(decor.WCSyncSpace),
				decor.AverageSpeed(decor.SizeB1024(0), "% .2f", decor.WCSyncSpace),
				decor.OnComplete(decor.AverageETA(decor.ET_STYLE_GO, decor.WCSyncSpace), "done"),
			),
		)
	} else {
		bar = container.New(0,
			mpb.SpinnerStyle(),
			mpb.PrependDecorators(
				decor.Name(label+" "),
			),
			mpb.AppendDecorators(
				decor.Current(decor.SizeB1024(0), "% .2f"),
				decor.AverageSpeed(decor.SizeB1024(0), "% .2f", decor.WCSyncSpace),
			),
		)
	}
	return &mpbProgress{
		w:         w,
		label:     label,
		total:     total,
		container: container,
		bar:       bar,
	}
}

func (b *mpbProgress) waitRenderer() {
	b.waitOnce.Do(func() {
		b.container.Wait()
	})
}

func (b *mpbProgress) Update(n int64) {
	// Never mark 100% before Complete(): receiving all bytes does not mean the
	// SHA-256 verification or commit succeeded.
	clamped := n
	if b.total > 0 && clamped >= b.total {
		clamped = b.total - 1
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || b.term.current() != "" {
		return
	}
	if clamped > b.current {
		b.current = clamped
	}
	b.bar.SetCurrent(b.current)
}

func (b *mpbProgress) Complete() {
	b.term.set("completed", func() {
		b.mu.Lock()
		b.closed = true
		if b.total > 0 {
			b.bar.SetCurrent(b.total)
		} else {
			b.bar.SetTotal(-1, true)
		}
		b.mu.Unlock()
		b.waitRenderer()
	})
}

func (b *mpbProgress) Fail(err error) {
	if err == nil {
		err = errors.New("unknown error")
	}
	b.term.set("failed", func() {
		b.mu.Lock()
		b.closed = true
		b.bar.Abort(false)
		b.mu.Unlock()
		b.waitRenderer()
		_, _ = fmt.Fprintf(b.w, "%s: failed (%v)\n", b.label, err)
	})
}

func (b *mpbProgress) Abort() {
	b.term.set("aborted", func() {
		b.mu.Lock()
		b.closed = true
		b.bar.Abort(false)
		b.mu.Unlock()
		b.waitRenderer()
		_, _ = fmt.Fprintf(b.w, "%s: cancelled\n", b.label)
	})
}

func (b *mpbProgress) Close() {
	// Only release renderer resources; never mark success or inject failure output
	// if a terminal transition already occurred.
	b.term.set("closed", func() {
		b.mu.Lock()
		b.closed = true
		b.bar.Abort(false)
		b.mu.Unlock()
		b.waitRenderer()
	})
	b.waitRenderer()
}

// interactive reports whether animated progress is appropriate for w.
func interactive(w io.Writer) bool {
	if w == nil {
		return false
	}
	for _, key := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		if v := os.Getenv(key); v != "" && v != "false" && v != "0" {
			return false
		}
	}
	if strings.EqualFold(os.Getenv("TERM"), "dumb") || os.Getenv("NO_COLOR") != "" {
		return false
	}
	file, ok := w.(*os.File)
	return ok && (isatty.IsTerminal(file.Fd()) || isatty.IsCygwinTerminal(file.Fd()))
}

// NewProgress returns a Progress appropriate for the destination.
func NewProgress(w io.Writer, label string, total int64) Progress {
	if w == nil {
		return noopProgress{}
	}
	if !interactive(w) {
		return &stepProgress{w: w, label: label, total: total}
	}
	return newMPBProgress(w, label, total)
}
