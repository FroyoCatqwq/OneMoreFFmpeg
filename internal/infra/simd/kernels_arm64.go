//go:build arm64 && goexperiment.simd

package simd

import (
	"bytes"
	"hash/crc32"
	"math/bits"
	"simd/archsimd"
	"unsafe"
)

var castagnoliTable = crc32.MakeTable(crc32.Castagnoli)

// CRC32C computes the hardware-accelerated Castagnoli CRC-32C checksum.
func CRC32C(p []byte) uint32 {
	return crc32.Checksum(p, castagnoliTable)
}

// PopcountWords sums the number of set bits across words.
func PopcountWords(words []uint64) int {
	total := 0
	for _, w := range words {
		total += bits.OnesCount64(w)
	}
	return total
}

// HasControlOrNewline reports whether p contains NUL (0x00), CR ('\r'), or LF ('\n')
// using Go 1.27 simd/archsimd ARM64 NEON vectors.
func HasControlOrNewline(p []byte) bool {
	vNul := archsimd.BroadcastUint8x16(0)
	vCR := archsimd.BroadcastUint8x16('\r')
	vLF := archsimd.BroadcastUint8x16('\n')
	ones := archsimd.BroadcastUint8x16(1)
	var tmp [16]byte
	i := 0
	for ; i+16 <= len(p); i += 16 {
		v := archsimd.LoadUint8x16(p[i:])
		m := v.Equal(vNul).Or(v.Equal(vCR)).Or(v.Equal(vLF))
		ones.Masked(m).Store(tmp[:])
		for _, b := range tmp {
			if b != 0 {
				return true
			}
		}
	}
	for ; i < len(p); i++ {
		b := p[i]
		if b == 0 || b == '\r' || b == '\n' {
			return true
		}
	}
	return false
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
	return bytes.IndexByte(p, target)
}

// IndexNewline returns the index of the first '\n' byte in p, or -1 if absent.
func IndexNewline(p []byte) int {
	return bytes.IndexByte(p, '\n')
}

// CountByte counts occurrences of target in p using Go 1.27 simd/archsimd NEON.
func CountByte(p []byte, target byte) int {
	needle := archsimd.BroadcastUint8x16(target)
	ones := archsimd.BroadcastUint8x16(1)
	var tmp [16]byte
	total := 0
	i := 0
	for ; i+16 <= len(p); i += 16 {
		m := archsimd.LoadUint8x16(p[i:]).Equal(needle)
		ones.Masked(m).Store(tmp[:])
		for _, b := range tmp {
			total += int(b)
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

// ToLowerASCII writes an ASCII-lowercased copy of src into dst using ARM64 NEON.
func ToLowerASCII(dst, src []byte) []byte {
	if cap(dst) < len(src) {
		dst = make([]byte, len(src))
	} else {
		dst = dst[:len(src)]
	}
	vA := archsimd.BroadcastUint8x16('A')
	vZ := archsimd.BroadcastUint8x16('Z')
	vDelta := archsimd.BroadcastUint8x16('a' - 'A')
	i := 0
	for ; i+16 <= len(src); i += 16 {
		v := archsimd.LoadUint8x16(src[i:])
		upper := v.GreaterEqual(vA).And(v.LessEqual(vZ))
		v.Add(vDelta.Masked(upper)).Store(dst[i:])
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
