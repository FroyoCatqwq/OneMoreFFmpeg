package download

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// DefaultMinSpeedBytesPerSec is the default sustained download throughput
	// floor (512 KiB/s) below which Downloader switches to the next mirror.
	DefaultMinSpeedBytesPerSec = int64(512 * 1024)

	defaultSpeedGracePeriod   = 8 * time.Second
	defaultSpeedWindow        = 8 * time.Second
	defaultIdleTimeout        = 20 * time.Second
	defaultDirectProbeTimeout = 10 * time.Second
)

type slowDownloadError struct {
	Host         string
	RateBps      int64
	ThresholdBps int64
}

func (e *slowDownloadError) Error() string {
	return fmt.Sprintf("download speed from %s dropped below %s/s (%s/s)",
		e.Host, formatBytesRate(e.ThresholdBps), formatBytesRate(e.RateBps))
}

type incompleteStreamError struct {
	Received int64
	Expected int64
	Cause    string
}

func (e *incompleteStreamError) Error() string {
	if e.Expected > 0 {
		return fmt.Sprintf("download stream incomplete (%d/%d bytes)", e.Received, e.Expected)
	}
	return fmt.Sprintf("download stream interrupted after %d bytes", e.Received)
}

type speedSample struct {
	at    time.Time
	bytes int64
}

// speedMonitor tracks rolling transfer speed over a sliding window after an
// initial warmup grace period so transient TCP slow-start bursts do not cause
// false mirror switches.
type speedMonitor struct {
	threshold int64
	grace     time.Duration
	window    time.Duration
	startedAt time.Time
	lastCheck time.Time
	samples   []speedSample
}

func newSpeedMonitor(now time.Time, threshold int64, grace, window time.Duration) *speedMonitor {
	if threshold <= 0 {
		return nil
	}
	if grace <= 0 {
		grace = defaultSpeedGracePeriod
	}
	if window <= 0 {
		window = defaultSpeedWindow
	}
	return &speedMonitor{
		threshold: threshold,
		grace:     grace,
		window:    window,
		startedAt: now,
		samples:   []speedSample{{at: now, bytes: 0}},
	}
}

func (m *speedMonitor) Record(now time.Time, sessionBytes int64) (slow bool, rateBps int64) {
	if m == nil {
		return false, 0
	}
	// Sample at most once per 200ms (or immediately when window is small in tests).
	sampleStep := min(200*time.Millisecond, m.window/4)
	if sampleStep < time.Millisecond {
		sampleStep = time.Millisecond
	}
	if len(m.samples) == 0 || now.Sub(m.samples[len(m.samples)-1].at) >= sampleStep {
		m.samples = append(m.samples, speedSample{at: now, bytes: sessionBytes})
	}
	// Prune samples older than window.
	cutoff := now.Add(-m.window)
	prune := 0
	for prune+1 < len(m.samples) && m.samples[prune+1].at.Before(cutoff) {
		prune++
	}
	if prune > 0 {
		m.samples = append(m.samples[:0], m.samples[prune:]...)
	}
	if now.Sub(m.startedAt) < m.grace {
		return false, 0
	}
	checkStep := min(time.Second, m.window/2)
	if checkStep < time.Millisecond {
		checkStep = time.Millisecond
	}
	if !m.lastCheck.IsZero() && now.Sub(m.lastCheck) < checkStep {
		return false, 0
	}
	m.lastCheck = now
	if len(m.samples) < 2 {
		return false, 0
	}
	oldest := m.samples[0]
	elapsed := now.Sub(oldest.at)
	if elapsed < m.window/2 {
		return false, 0
	}
	delta := sessionBytes - oldest.bytes
	if delta < 0 {
		delta = 0
	}
	rate := int64(float64(delta) / elapsed.Seconds())
	return rate < m.threshold, rate
}

// idleWatchdog cancels an attempt context if no bytes arrive for idleTimeout,
// preventing hung sockets from blocking indefinitely.
type idleWatchdog struct {
	ctx      context.Context
	cancel   context.CancelFunc
	timedOut atomic.Bool
	lastNano atomic.Int64
	stopOnce sync.Once
	stopCh   chan struct{}
}

func startIdleWatchdog(parent context.Context, timeout time.Duration) *idleWatchdog {
	ctx, cancel := context.WithCancel(parent)
	w := &idleWatchdog{
		ctx:    ctx,
		cancel: cancel,
		stopCh: make(chan struct{}),
	}
	if timeout <= 0 {
		return w
	}
	w.Touch()
	tick := min(timeout/4, time.Second)
	if tick < 10*time.Millisecond {
		tick = 10 * time.Millisecond
	}
	go func() {
		ticker := time.NewTicker(tick)
		defer ticker.Stop()
		for {
			select {
			case <-w.stopCh:
				return
			case <-parent.Done():
				return
			case now := <-ticker.C:
				last := time.Unix(0, w.lastNano.Load())
				if now.Sub(last) >= timeout {
					w.timedOut.Store(true)
					cancel()
					return
				}
			}
		}
	}()
	return w
}

func (w *idleWatchdog) Touch() {
	w.lastNano.Store(time.Now().UnixNano())
}

func (w *idleWatchdog) TimedOut() bool {
	return w.timedOut.Load()
}

func (w *idleWatchdog) Stop() {
	w.stopOnce.Do(func() {
		close(w.stopCh)
		w.cancel()
	})
}

func formatBytesRate(bps int64) string {
	switch {
	case bps >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(bps)/(1<<20))
	case bps >= 1<<10:
		return fmt.Sprintf("%.0f KiB", float64(bps)/(1<<10))
	default:
		return fmt.Sprintf("%d B", bps)
	}
}
