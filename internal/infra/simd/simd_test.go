//go:build goexperiment.simd

package simd_test

import (
	"bytes"
	"encoding/json/v2"
	"hash/crc32"
	"math/bits"
	"runtime"
	"strings"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/simd"
	"github.com/stretchr/testify/require"
)

func TestRequireSupportedAndProfile(t *testing.T) {
	require.NoError(t, simd.RequireSupported())
	prof := simd.ActiveProfile()
	require.True(t, prof.GoExperimentSIMD)
	require.NotEmpty(t, prof.ActiveKernels)
	if runtime.GOARCH == "amd64" {
		require.Equal(t, "x86-64-v2+avx", prof.Baseline)
		require.True(t, prof.HasX64V2)
		require.True(t, prof.HasAVX)
		require.True(t, prof.HasSSE42)
		require.True(t, prof.HasPOPCNT)
	}
}

func TestEvaluateAMD64Guard(t *testing.T) {
	t.Parallel()

	full := simd.AMD64Flags{
		X64Level:   2,
		SSE3:       true,
		SSSE3:      true,
		SSE41:      true,
		SSE42:      true,
		POPCNT:     true,
		CMPXCHG16B: true,
		AVX:        true,
		OSXSAVE:    true,
	}
	require.NoError(t, simd.EvaluateAMD64(full))

	noAVX := full
	noAVX.AVX = false
	err := simd.EvaluateAMD64(noAVX)
	require.Error(t, err)
	require.Contains(t, err.Error(), "AVX")

	v1 := full
	v1.X64Level = 1
	v1.SSE42 = false
	v1.POPCNT = false
	err = simd.EvaluateAMD64(v1)
	require.Error(t, err)
	require.Contains(t, err.Error(), "x86-64-v2")
	require.Contains(t, err.Error(), "SSE4.2")
	require.Contains(t, err.Error(), "POPCNT")
}

func TestSIMDKernelsParity(t *testing.T) {
	t.Parallel()
	table := crc32.MakeTable(crc32.Castagnoli)

	for size := range 160 {
		buf := make([]byte, size)
		for i := range buf {
			buf[i] = byte('A' + (i % 58))
		}
		// CRC32C parity
		require.Equal(t, crc32.Checksum(buf, table), simd.CRC32C(buf), "size=%d", size)

		// Control bytes negative case
		require.False(t, simd.HasControlOrNewline(buf), "size=%d", size)
		require.False(t, simd.HasControlOrNewlineString(string(buf)), "size=%d", size)

		// Control bytes positive case at each position for representative sizes
		if size > 0 && (size <= 40 || size == 63 || size == 64 || size == 65 || size == 127 || size == 128) {
			for _, bad := range []byte{0, '\r', '\n'} {
				for _, pos := range []int{0, size / 2, size - 1} {
					cp := bytes.Clone(buf)
					cp[pos] = bad
					require.True(t, simd.HasControlOrNewline(cp), "size=%d pos=%d bad=%d", size, pos, bad)
					require.True(t, simd.HasControlOrNewlineString(string(cp)))
				}
			}
		}

		// IndexByte & CountByte parity
		for _, target := range []byte{'A', 'Z', 'a', '\n', 0xFF} {
			require.Equal(t, bytes.IndexByte(buf, target), simd.IndexByte(buf, target), "size=%d target=%d", size, target)
			require.Equal(t, bytes.Count(buf, []byte{target}), simd.CountByte(buf, target), "size=%d target=%d", size, target)
			require.Equal(t, bytes.Count(buf, []byte{target}), simd.CountByteString(string(buf), target))
		}

		// ToLowerASCII parity
		gotLower := simd.ToLowerASCII(nil, buf)
		require.Equal(t, strings.ToLower(string(buf)), string(gotLower), "size=%d", size)
	}
}

func TestPopcountWordsParity(t *testing.T) {
	t.Parallel()
	words := []uint64{0, 1, 0xFFFFFFFFFFFFFFFF, 0x0123456789ABCDEF, 0xF0F0F0F0F0F0F0F0}
	want := 0
	for _, w := range words {
		want += bits.OnesCount64(w)
	}
	require.Equal(t, want, simd.PopcountWords(words))
	require.Equal(t, 0, simd.PopcountWords(nil))
}

func TestSonicJSONParity(t *testing.T) {
	t.Parallel()
	type sample struct {
		Name   string   `json:"name"`
		Count  int      `json:"count"`
		Values []string `json:"values"`
	}
	in := sample{Name: "libx264", Count: 42, Values: []string{"h264", "av1", "vp9"}}
	rawSonic, err := simd.MarshalJSON(in)
	require.NoError(t, err)
	require.True(t, simd.ValidJSON(rawSonic))
	require.False(t, simd.ValidJSON([]byte(`{"broken":`)))

	var fromV2 sample
	require.NoError(t, json.Unmarshal(rawSonic, &fromV2))
	require.Equal(t, in, fromV2)

	var fromSonic sample
	require.NoError(t, simd.UnmarshalJSON(rawSonic, &fromSonic))
	require.Equal(t, in, fromSonic)
}

func BenchmarkSIMDKernels(b *testing.B) {
	payload := bytes.Repeat([]byte(" V..... libx264  H.264 / AVC / MPEG-4 AVC / MPEG-4 part 10\n"), 2000)

	b.Run("CountByte_SIMD", func(b *testing.B) {
		b.SetBytes(int64(len(payload)))
		for b.Loop() {
			_ = simd.CountByte(payload, '\n')
		}
	})
	b.Run("IndexNewline_SIMD", func(b *testing.B) {
		b.SetBytes(int64(len(payload)))
		for b.Loop() {
			_ = simd.IndexNewline(payload)
		}
	})
	b.Run("HasControlOrNewline_SIMD", func(b *testing.B) {
		clean := bytes.ReplaceAll(payload, []byte("\n"), []byte(" "))
		b.SetBytes(int64(len(clean)))
		for b.Loop() {
			_ = simd.HasControlOrNewline(clean)
		}
	})
	b.Run("ToLowerASCII_SIMD", func(b *testing.B) {
		dst := make([]byte, len(payload))
		b.SetBytes(int64(len(payload)))
		for b.Loop() {
			_ = simd.ToLowerASCII(dst, payload)
		}
	})
	b.Run("CRC32C_SSE42", func(b *testing.B) {
		b.SetBytes(int64(len(payload)))
		for b.Loop() {
			_ = simd.CRC32C(payload)
		}
	})
}
