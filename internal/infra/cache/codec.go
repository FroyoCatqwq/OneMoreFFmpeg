package cache

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/klauspost/compress/zstd"
)

const (
	// DefaultMaxDecompressedBytes caps the maximum size a single cached disk
	// payload may expand to (64 MiB), guarding against zstd decompression bombs.
	DefaultMaxDecompressedBytes int64 = 64 << 20

	zstdExt   = ".json.zst"
	legacyExt = ".json"
)

// zstdMagic is the standard 4-byte Zstandard frame magic number (RFC 8878).
var zstdMagic = [4]byte{0x28, 0xB5, 0x2F, 0xFD}

// ErrDecompressedLimitExceeded is returned when a disk cache entry exceeds the
// configured maximum decompressed payload size.
var ErrDecompressedLimitExceeded = errors.New("cache entry exceeds maximum decompressed size")

var (
	sharedEncoder = sync.OnceValues(func() (*zstd.Encoder, error) {
		return zstd.NewWriter(
			nil,
			zstd.WithEncoderLevel(zstd.SpeedDefault),
			zstd.WithEncoderConcurrency(1),
		)
	})
	sharedDecoder = sync.OnceValues(func() (*zstd.Decoder, error) {
		return zstd.NewReader(
			nil,
			zstd.WithDecoderConcurrency(1),
			zstd.WithDecoderMaxMemory(uint64(DefaultMaxDecompressedBytes)),
		)
	})
)

// IsZstdPayload reports whether raw begins with the Zstandard frame magic.
func IsZstdPayload(raw []byte) bool {
	return len(raw) >= len(zstdMagic) && bytes.Equal(raw[:len(zstdMagic)], zstdMagic[:])
}

// DecodeRaw transparently decodes a raw cache file payload (either Zstd-compressed
// or legacy plain JSON) enforcing DefaultMaxDecompressedBytes.
func DecodeRaw(raw []byte) ([]byte, error) {
	return decodePayload(raw, DefaultMaxDecompressedBytes)
}

func encodePayload(raw []byte, disableCompression bool) ([]byte, error) {
	if disableCompression {
		return raw, nil
	}
	enc, err := sharedEncoder()
	if err != nil {
		return nil, fmt.Errorf("init zstd encoder: %w", err)
	}
	dst := make([]byte, 0, max(len(raw)/4, 64))
	return enc.EncodeAll(raw, dst), nil
}

func decodePayload(raw []byte, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxDecompressedBytes
	}
	if !IsZstdPayload(raw) {
		if int64(len(raw)) > maxBytes {
			return nil, fmt.Errorf("%w (%d > %d)", ErrDecompressedLimitExceeded, len(raw), maxBytes)
		}
		return raw, nil
	}
	if maxBytes == DefaultMaxDecompressedBytes {
		dec, err := sharedDecoder()
		if err != nil {
			return nil, fmt.Errorf("init zstd decoder: %w", err)
		}
		out, err := dec.DecodeAll(raw, nil)
		if err != nil {
			if errors.Is(err, zstd.ErrDecoderSizeExceeded) {
				return nil, fmt.Errorf("%w: %w", ErrDecompressedLimitExceeded, err)
			}
			return nil, fmt.Errorf("decompress cache (corrupt): %w", err)
		}
		if int64(len(out)) > maxBytes {
			return nil, fmt.Errorf("%w (%d > %d)", ErrDecompressedLimitExceeded, len(out), maxBytes)
		}
		return out, nil
	}

	// Custom (typically smaller) decompression cap: stream with io.LimitReader
	// so even sub-window bombs are rejected deterministically.
	memCap := uint64(maxBytes)
	if memCap < 1<<20 {
		memCap = 1 << 20
	}
	dec, err := zstd.NewReader(
		bytes.NewReader(raw),
		zstd.WithDecoderConcurrency(1),
		zstd.WithDecoderMaxMemory(memCap),
	)
	if err != nil {
		return nil, fmt.Errorf("init zstd stream decoder: %w", err)
	}
	defer dec.Close()

	out, err := io.ReadAll(io.LimitReader(dec, maxBytes+1))
	if err != nil {
		if errors.Is(err, zstd.ErrDecoderSizeExceeded) {
			return nil, fmt.Errorf("%w: %w", ErrDecompressedLimitExceeded, err)
		}
		return nil, fmt.Errorf("decompress cache (corrupt): %w", err)
	}
	if int64(len(out)) > maxBytes {
		return nil, fmt.Errorf("%w (> %d)", ErrDecompressedLimitExceeded, maxBytes)
	}
	return out, nil
}
