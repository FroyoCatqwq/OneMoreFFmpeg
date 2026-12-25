// Package cache provides the single caching abstraction used by
// OneMoreFFmpeg. Callers (capabilities, preflight, download, self-update) never
// import a caching library directly: the in-memory LRU is backed by otter and
// disk persistence uses atomic Zstd-compressed writes (.json.zst, with
// transparent fallback reads for legacy plain .json entries) through
// go-internal/lockedfile.
package cache

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/maypok86/otter/v2"
	"github.com/rogpeppe/go-internal/lockedfile"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/simd"
)

type memEntry[V any] struct {
	value       V
	savedAt     int64
	diskPath    string
	diskSize    int64
	diskModTime int64
}

// Stats reports cumulative cache lookup counters for a Store or Pool.
type Stats struct {
	MemHits  uint64
	DiskHits uint64
	Misses   uint64
}

// Store is a bounded, in-memory cache with optional on-disk persistence.
// It is safe for concurrent use.
type Store[K comparable, V any] struct {
	mem                  *otter.Cache[K, memEntry[V]]
	dir                  string
	now                  func() time.Time
	ttl                  time.Duration
	disableCompression   bool
	maxDecompressedBytes int64

	memHits  atomic.Uint64
	diskHits atomic.Uint64
	misses   atomic.Uint64
}

type Options struct {
	MaxSize              int           // max in-memory entries (0 => 512)
	Dir                  string        // optional persistence directory ("" => memory only)
	TTL                  time.Duration // disk entry freshness (0 => no expiry)
	Now                  func() time.Time
	DisableCompression   bool  // write plain .json instead of .json.zst (reads still handle both)
	MaxDecompressedBytes int64 // max decompressed disk payload size (0 => DefaultMaxDecompressedBytes)
}

func New[K comparable, V any](opts Options) (*Store[K, V], error) {
	if opts.MaxSize <= 0 {
		opts.MaxSize = 512
	}
	mem, err := otter.New[K, memEntry[V]](&otter.Options[K, memEntry[V]]{MaximumSize: opts.MaxSize})
	if err != nil {
		return nil, err
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	maxDecompressed := opts.MaxDecompressedBytes
	if maxDecompressed <= 0 {
		maxDecompressed = DefaultMaxDecompressedBytes
	}
	if opts.Dir != "" {
		if err := os.MkdirAll(opts.Dir, 0o750); err != nil {
			return nil, fmt.Errorf("cache directory: %w", err)
		}
	}
	return &Store[K, V]{
		mem:                  mem,
		dir:                  opts.Dir,
		now:                  now,
		ttl:                  opts.TTL,
		disableCompression:   opts.DisableCompression,
		maxDecompressedBytes: maxDecompressed,
	}, nil
}

// Stats returns a snapshot of the store's hit/miss counters.
func (s *Store[K, V]) Stats() Stats {
	return Stats{
		MemHits:  s.memHits.Load(),
		DiskHits: s.diskHits.Load(),
		Misses:   s.misses.Load(),
	}
}

// Get is the convenience form; errors (corruption/I-O) are treated as a miss.
func (s *Store[K, V]) Get(key K) (V, bool) {
	v, ok, _ := s.GetErr(key)
	return v, ok
}

// GetErr returns the value and whether it was found, plus any real I/O or
// decode error. Corrupt entries are reported as errors, never panics.
func (s *Store[K, V]) GetErr(key K) (V, bool, error) {
	var zero V
	if entry, ok := s.mem.GetIfPresent(key); ok {
		if s.ttl > 0 && s.now().After(time.Unix(0, entry.savedAt).Add(s.ttl)) {
			s.mem.Invalidate(key)
		} else if s.memDiskFresh(entry) {
			s.memHits.Add(1)
			return entry.value, true, nil
		} else {
			s.mem.Invalidate(key)
		}
	}
	if s.dir == "" {
		s.misses.Add(1)
		return zero, false, nil
	}
	primaryPath, fallbackPath, wantDigest, err := s.paths(key)
	if err != nil {
		return zero, false, err
	}
	readPath, raw, err := readDiskCandidate(primaryPath, fallbackPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.misses.Add(1)
			return zero, false, nil
		}
		return zero, false, fmt.Errorf("read cache: %w", err)
	}
	decoded, err := decodePayload(raw, s.maxDecompressedBytes)
	if err != nil {
		return zero, false, err
	}
	var entry diskEntry[V]
	if err := simd.UnmarshalJSON(decoded, &entry); err != nil {
		return zero, false, fmt.Errorf("decode cache (corrupt): %w", err)
	}
	if entry.Schema != diskSchema {
		return zero, false, fmt.Errorf("unknown cache schema %q", entry.Schema)
	}
	if entry.KeyDigest != wantDigest {
		return zero, false, fmt.Errorf("cache key digest mismatch (filename collision or tampering)")
	}
	if s.ttl > 0 && s.now().After(time.Unix(0, entry.SavedAt).Add(s.ttl)) {
		s.misses.Add(1)
		return zero, false, nil // expired: a miss; Prune removes the file
	}
	memItem := memEntry[V]{value: entry.Value, savedAt: entry.SavedAt}
	if st, statErr := os.Stat(readPath); statErr == nil {
		memItem.diskPath = readPath
		memItem.diskSize = st.Size()
		memItem.diskModTime = st.ModTime().UnixNano()
	}
	s.mem.Set(key, memItem)
	s.diskHits.Add(1)
	return entry.Value, true, nil
}

// Set writes to disk atomically under a sidecar lock (when configured) and
// updates the in-memory L1 cache.
func (s *Store[K, V]) Set(key K, value V) error {
	savedAt := s.now().UnixNano()
	if s.dir == "" {
		s.mem.Set(key, memEntry[V]{value: value, savedAt: savedAt})
		return nil
	}
	primaryPath, fallbackPath, digest, err := s.paths(key)
	if err != nil {
		return err
	}
	entry := diskEntry[V]{
		Schema: diskSchema, KeyDigest: digest,
		SavedAt: savedAt, Value: value,
	}
	raw, err := simd.MarshalJSON(entry)
	if err != nil {
		return err
	}
	payload, err := encodePayload(raw, s.disableCompression)
	if err != nil {
		return err
	}
	if err := lockedfile.Write(primaryPath, bytes.NewReader(payload), 0o600); err != nil {
		return err
	}
	// Best-effort cleanup of the alternate format so upgrading from legacy
	// .json to .json.zst does not leave duplicate files behind.
	if fallbackPath != primaryPath {
		_ = os.Remove(fallbackPath)
	}
	memItem := memEntry[V]{value: value, savedAt: savedAt}
	if st, statErr := os.Stat(primaryPath); statErr == nil {
		memItem.diskPath = primaryPath
		memItem.diskSize = st.Size()
		memItem.diskModTime = st.ModTime().UnixNano()
	}
	s.mem.Set(key, memItem)
	return nil
}

// Invalidate is the best-effort convenience form (used where errors cannot be
// surfaced); prefer InvalidateErr when the caller can act on failures.
func (s *Store[K, V]) Invalidate(key K) { _ = s.InvalidateErr(key) }

// InvalidateErr removes a value from both layers. A missing file is success;
// every other error (permissions, I/O) is returned, never swallowed.
func (s *Store[K, V]) InvalidateErr(key K) error {
	s.mem.Invalidate(key)
	if s.dir == "" {
		return nil
	}
	primaryPath, fallbackPath, _, err := s.paths(key)
	if err != nil {
		return err
	}
	var errs []error
	for _, p := range []string{primaryPath, fallbackPath} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("invalidate cache: %w", err))
		}
	}
	return errors.Join(errs...)
}

// Prune removes expired, corrupt, or schema-invalid cache files (.json.zst and
// legacy .json) inside the cache root. It never follows symlinks and never
// escapes the root. Returns removed count.
func (s *Store[K, V]) Prune() (int, error) {
	if s.dir == "" {
		return 0, nil
	}
	root, err := filepath.Abs(s.dir)
	if err != nil {
		return 0, err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0, fmt.Errorf("list cache: %w", err)
	}
	removed := 0
	var errs []error
	for _, e := range entries {
		if e.IsDir() || !isCacheFileName(e.Name()) {
			continue
		}
		full := filepath.Join(root, e.Name())
		if info, err := os.Lstat(full); err != nil || info.Mode()&os.ModeSymlink != 0 {
			continue // never follow symlinks
		}
		rel, err := filepath.Rel(root, full)
		if err != nil || rel == ".." || filepath.Dir(rel) != "." {
			continue
		}
		raw, err := lockedfile.Read(full)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			errs = append(errs, fmt.Errorf("read %s: %w", e.Name(), err))
			continue
		}
		decoded, decErr := decodePayload(raw, s.maxDecompressedBytes)
		var probe struct {
			Schema  string `json:"schema"`
			SavedAt int64  `json:"saved_at"`
		}
		if decErr != nil || simd.UnmarshalJSON(decoded, &probe) != nil {
			if err := os.Remove(full); err == nil {
				removed++
			} else if !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, err)
			}
			continue
		}
		expired := probe.Schema != diskSchema ||
			(s.ttl > 0 && s.now().After(time.Unix(0, probe.SavedAt).Add(s.ttl)))
		if !expired {
			continue
		}
		if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("prune %s: %w", e.Name(), err))
			continue
		}
		removed++
	}
	if removed > 0 {
		s.mem.InvalidateAll()
	}
	return removed, errors.Join(errs...)
}

const diskSchema = "onemoreffmpeg.cache-entry/v1"

type diskEntry[V any] struct {
	Schema    string `json:"schema"`
	KeyDigest string `json:"key_digest"`
	SavedAt   int64  `json:"saved_at"`
	Value     V      `json:"value"`
}

func (s *Store[K, V]) memDiskFresh(entry memEntry[V]) bool {
	if s.dir == "" {
		return true
	}
	if entry.diskPath == "" {
		return false
	}
	st, err := os.Stat(entry.diskPath)
	if err != nil {
		return false
	}
	return st.Size() == entry.diskSize && st.ModTime().UnixNano() == entry.diskModTime
}

func readDiskCandidate(primaryPath, fallbackPath string) (string, []byte, error) {
	raw, err := lockedfile.Read(primaryPath)
	if err == nil {
		return primaryPath, raw, nil
	}
	if !errors.Is(err, os.ErrNotExist) || fallbackPath == primaryPath {
		return "", nil, err
	}
	raw, err = lockedfile.Read(fallbackPath)
	if err != nil {
		return "", nil, err
	}
	return fallbackPath, raw, nil
}

func isCacheFileName(name string) bool {
	return strings.HasSuffix(name, zstdExt) || strings.HasSuffix(name, legacyExt)
}

// paths maps a key to its primary and fallback disk paths derived from the
// SHA-256 of its JSON encoding. Two distinct keys can never collide through
// sanitization, and the original digest is stored in the entry so readers can
// detect tampering.
func (s *Store[K, V]) paths(key K) (primary, fallback, digest string, err error) {
	raw, err := json.Marshal(key)
	if err != nil {
		return "", "", "", fmt.Errorf("encode cache key: %w", err)
	}
	digest = checksum.SumHex(raw)
	zstPath := filepath.Join(s.dir, digest+zstdExt)
	jsonPath := filepath.Join(s.dir, digest+legacyExt)
	if s.disableCompression {
		return jsonPath, zstPath, digest, nil
	}
	return zstPath, jsonPath, digest, nil
}
