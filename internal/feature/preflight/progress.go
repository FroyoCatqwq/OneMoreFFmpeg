package preflight

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	defaultProgressInitialDelay = 2 * time.Second
	defaultProgressInterval     = 3 * time.Second
)

// probeProgressTracker emits periodic stderr wait reminders whenever a
// preflight run exceeds 2 seconds, keeping both interactive users and
// downstream callers informed without ever touching stdout (--json stays pure).
type probeProgressTracker struct {
	w         io.Writer
	label     string
	total     int
	startedAt time.Time
	nowFn     func() time.Time

	mu       sync.Mutex
	done     int
	inFlight map[string]time.Time
	emitted  bool
	stopped  bool
	stopCh   chan struct{}
	doneCh   chan struct{}
}

func newProbeProgressTracker(w io.Writer, label string, total int, nowFn func() time.Time) *probeProgressTracker {
	if w == nil || total <= 0 {
		return nil
	}
	if nowFn == nil {
		nowFn = time.Now
	}
	t := &probeProgressTracker{
		w:         w,
		label:     label,
		total:     total,
		startedAt: nowFn(),
		nowFn:     nowFn,
		inFlight:  make(map[string]time.Time, 8),
		stopCh:    make(chan struct{}),
		doneCh:    make(chan struct{}),
	}
	go t.loop(defaultProgressInitialDelay, defaultProgressInterval)
	return t
}

func (t *probeProgressTracker) Start(name string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.inFlight[name] = t.nowFn()
	t.mu.Unlock()
}

func (t *probeProgressTracker) Done(name string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	delete(t.inFlight, name)
	t.done++
	t.mu.Unlock()
}

func (t *probeProgressTracker) Close() {
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.stopped {
		t.mu.Unlock()
		return
	}
	t.stopped = true
	close(t.stopCh)
	t.mu.Unlock()
	<-t.doneCh

	t.mu.Lock()
	emitted := t.emitted
	done := t.done
	total := t.total
	elapsed := t.nowFn().Sub(t.startedAt).Seconds()
	t.mu.Unlock()
	if emitted {
		_, _ = fmt.Fprintf(t.w, "preflight: finished %s (%d/%d in %.1fs)\n", t.label, done, total, elapsed)
	}
}

func (t *probeProgressTracker) loop(initialDelay, interval time.Duration) {
	defer close(t.doneCh)
	timer := time.NewTimer(initialDelay)
	defer timer.Stop()
	select {
	case <-t.stopCh:
		return
	case <-timer.C:
		t.emitNotice()
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-t.stopCh:
			return
		case <-ticker.C:
			t.emitNotice()
		}
	}
}

func (t *probeProgressTracker) emitNotice() {
	t.mu.Lock()
	done := t.done
	total := t.total
	elapsed := t.nowFn().Sub(t.startedAt).Seconds()
	active := make([]string, 0, len(t.inFlight))
	for k := range t.inFlight {
		active = append(active, k)
	}
	slices.Sort(active)
	if len(active) > 3 {
		active = append(active[:3], fmt.Sprintf("+%d more", len(active)-3))
	}
	t.emitted = true
	t.mu.Unlock()

	if len(active) > 0 {
		_, _ = fmt.Fprintf(t.w, "preflight: %s %d/%d (elapsed %.1fs, running: %s) — still probing, please wait...\n",
			t.label, done, total, elapsed, strings.Join(active, ", "))
		return
	}
	_, _ = fmt.Fprintf(t.w, "preflight: %s %d/%d (elapsed %.1fs) — still probing, please wait...\n",
		t.label, done, total, elapsed)
}
