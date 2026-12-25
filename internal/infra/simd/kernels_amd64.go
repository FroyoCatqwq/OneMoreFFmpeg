//go:build amd64 && amd64.v2 && goexperiment.simd

package simd

import (
	"math/bits"
	"simd/archsimd"
	"unsafe"
)

//go:noescape
func crc32cSSE42(crc uint32, p []byte) uint32

//go:noescape
func popcountWordsSSE42(words []uint64) int

//go:noescape
func hasControlBytesAVX(p []byte) bool

//go:noescape
func indexByteAVX(p []byte, target byte) int

// CRC32C computes the hardware-accelerated Castagnoli CRC-32C checksum using
// SSE4.2 CRC32Q/CRC32B instructions.
func CRC32C(p []byte) uint32 {
	return crc32cSSE42(0, p)
}

// PopcountWords sums the number of set bits across words using hardware POPCNTQ.
func PopcountWords(words []uint64) int {
	return popcountWordsSSE42(words)
}

// HasControlOrNewline reports whether p contains NUL (0x00), CR ('\r'), or LF ('\n').
// On AVX2 hosts it scans 32 bytes/iter via Go 1.27 simd/archsimd; on baseline
// x86-64-v2 + AVX hosts it runs the 16-byte VEX AVX assembly kernel.
func HasControlOrNewline(p []byte) bool {
	if hostHasAVX2 && len(p) >= 32 {
		vNul := archsimd.BroadcastUint8x32(0)
		vCR := archsimd.BroadcastUint8x32('\r')
		vLF := archsimd.BroadcastUint8x32('\n')
		i := 0
		for ; i+32 <= len(p); i += 32 {
			v := archsimd.LoadUint8x32(p[i:])
			m := v.Equal(vNul).Or(v.Equal(vCR)).Or(v.Equal(vLF))
			if m.ToBits() != 0 {
				return true
			}
		}
		p = p[i:]
	}
	return hasControlBytesAVX(p)
}

// HasControlOrNewlineString performs a zero-allocation SIMD scan of s for
// NUL, CR, or LF control characters.
func HasControlOrNewlineString(s string) bool {
	if len(s) == 0 {
		return false
	}
	// #nosec G103 -- read-only zero-copy string-to-byte view for SIMD control-byte scan
	raw := unsafe.Slice(unsafe.StringData(s), len(s))
	return HasControlOrNewline(raw)
}

// IndexByte returns the index of the first instance of target in p, or -1 if absent.
func IndexByte(p []byte, target byte) int {
	if hostHasAVX2 && len(p) >= 32 {
		needle := archsimd.BroadcastUint8x32(target)
		i := 0
		for ; i+32 <= len(p); i += 32 {
			mask := archsimd.LoadUint8x32(p[i:]).Equal(needle).ToBits()
			if mask != 0 {
				return i + bits.TrailingZeros32(mask)
			}
		}
		if rest := indexByteAVX(p[i:], target); rest >= 0 {
			return i + rest
		}
		return -1
	}
	return indexByteAVX(p, target)
}

// IndexNewline returns the index of the first '\n' byte in p, or -1 if absent.
func IndexNewline(p []byte) int {
	return IndexByte(p, '\n')
}

// CountByte counts occurrences of target in p using Go 1.27 simd/archsimd
// (256-bit AVX2 or 128-bit AVX) paired with hardware POPCNT.
func CountByte(p []byte, target byte) int {
	total := 0
	i := 0
	if hostHasAVX2 && len(p) >= 32 {
		needle32 := archsimd.BroadcastUint8x32(target)
		for ; i+32 <= len(p); i += 32 {
			mask := archsimd.LoadUint8x32(p[i:]).Equal(needle32).ToBits()
			total += bits.OnesCount32(mask)
		}
	}
	if i+16 <= len(p) {
		needle16 := archsimd.BroadcastUint8x16(target)
		for ; i+16 <= len(p); i += 16 {
			mask := archsimd.LoadUint8x16(p[i:]).Equal(needle16).ToBits()
			total += bits.OnesCount16(mask)
		}
	}
	for ; i < len(p); i++ {
		if p[i] == target {
			total++
		}
	}
	return total
}

// CountByteString counts occurrences of target in s without allocating.
func CountByteString(s string, target byte) int {
	if len(s) == 0 {
		return 0
	}
	// #nosec G103 -- read-only zero-copy string-to-byte view for SIMD byte counting
	raw := unsafe.Slice(unsafe.StringData(s), len(s))
	return CountByte(raw, target)
}

// ToLowerASCII writes an ASCII-lowercased copy of src into dst (growing dst if
// needed) using Go 1.27 simd/archsimd vector range comparisons.
func ToLowerASCII(dst, src []byte) []byte {
	if cap(dst) < len(src) {
		dst = make([]byte, len(src))
	} else {
		dst = dst[:len(src)]
	}
	i := 0
	if hostHasAVX2 && len(src) >= 32 {
		vA := archsimd.BroadcastUint8x32('A')
		vZ := archsimd.BroadcastUint8x32('Z')
		vDelta := archsimd.BroadcastUint8x32('a' - 'A')
		for ; i+32 <= len(src); i += 32 {
			v := archsimd.LoadUint8x32(src[i:])
			upper := v.GreaterEqual(vA).And(v.LessEqual(vZ))
			v.Add(vDelta.Masked(upper)).Store(dst[i:])
		}
	}
	if i+16 <= len(src) {
		vA := archsimd.BroadcastUint8x16('A')
		vZ := archsimd.BroadcastUint8x16('Z')
		vDelta := archsimd.BroadcastUint8x16('a' - 'A')
		for ; i+16 <= len(src); i += 16 {
			v := archsimd.LoadUint8x16(src[i:])
			upper := v.GreaterEqual(vA).And(v.LessEqual(vZ))
			v.Add(vDelta.Masked(upper)).Store(dst[i:])
		}
	}
	for ; i < len(src); i++ {
		c := src[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		dst[i] = c
	}
	return dst
}
