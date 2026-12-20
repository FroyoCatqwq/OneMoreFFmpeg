package cache

import (
	"path/filepath"
	"sync"
)

const defaultPoolMaxDirs = 32

// Pool manages a bounded set of long-lived Store instances keyed by cache
// directory so daemon processes (serve / mcp) reuse the in-memory L1 otter
// cache across requests instead of allocating a cold Store on every call.
//
// A zero-value Pool is ready to use with default Options.
type Pool[K comparable, V any] struct {
	mu      sync.RWMutex
	stores  map[string]*Store[K, V]
	order   []string
	opts    Options
	maxDirs int
}

// NewPool creates a Pool using template as the base Options for every opened
// directory (template.Dir is replaced per Get call).
func NewPool[K comparable, V any](template Options, maxDirs int) *Pool[K, V] {
	if maxDirs <= 0 {
		maxDirs = defaultPoolMaxDirs
	}
	return &Pool[K, V]{
		opts:    template,
		maxDirs: maxDirs,
	}
}

// Get returns the shared Store for dir, opening and caching a new Store on
// first access. It is safe for concurrent use.
func (p *Pool[K, V]) Get(dir string) (*Store[K, V], error) {
	key := normalizePoolDir(dir)

	p.mu.RLock()
	if s, ok := p.stores[key]; ok {
		p.mu.RUnlock()
		return s, nil
	}
	p.mu.RUnlock()

	p.mu.Lock()
	defer p.mu.Unlock()
	if s, ok := p.stores[key]; ok {
		return s, nil
	}
	opts := p.opts
	opts.Dir = key
	store, err := New[K, V](opts)
	if err != nil {
		return nil, err
	}
	if p.stores == nil {
		p.stores = make(map[string]*Store[K, V])
	}
	maxDirs := p.maxDirs
	if maxDirs <= 0 {
		maxDirs = defaultPoolMaxDirs
	}
	if len(p.order) >= maxDirs {
		evict := p.order[0]
		p.order = p.order[1:]
		delete(p.stores, evict)
	}
	p.stores[key] = store
	p.order = append(p.order, key)
	return store, nil
}

// Stats returns the aggregated L1/disk hit and miss counters across all active
// stores currently held by the pool.
func (p *Pool[K, V]) Stats() Stats {
	p.mu.RLock()
	defer p.mu.RUnlock()
	var total Stats
	for _, s := range p.stores {
		st := s.Stats()
		total.MemHits += st.MemHits
		total.DiskHits += st.DiskHits
		total.Misses += st.Misses
	}
	return total
}

func normalizePoolDir(dir string) string {
	if dir == "" {
		return ""
	}
	return filepath.Clean(dir)
}
