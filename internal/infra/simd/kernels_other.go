//go:build !amd64 && !arm64 && goexperiment.simd

package simd

import (
	"bytes"
	"hash/crc32"
	"math/bits"
)

var castagnoliTable = crc32.MakeTable(crc32.Castagnoli)

func CRC32C(p []byte) uint32 { return crc32.Checksum(p, castagnoliTable) }

func PopcountWords(words []uint64) int {
	total := 0
	for _, w := range words {
		total += bits.OnesCount64(w)
	}
	return total
}

func HasControlOrNewline(p []byte) bool {
	for _, b := range p {
		if b == 0 || b == '\r' || b == '\n' {
			return true
		}
	}
	return false
}

func HasControlOrNewlineString(s string) bool {
	for i := range len(s) {
		b := s[i]
		if b == 0 || b == '\r' || b == '\n' {
			return true
		}
	}
	return false
}

func IndexByte(p []byte, target byte) int { return bytes.IndexByte(p, target) }

func IndexNewline(p []byte) int { return bytes.IndexByte(p, '\n') }

func CountByte(p []byte, target byte) int { return bytes.Count(p, []byte{target}) }

func CountByteString(s string, target byte) int { return bytes.Count([]byte(s), []byte{target}) }

func ToLowerASCII(dst, src []byte) []byte {
	if cap(dst) < len(src) {
		dst = make([]byte, len(src))
	} else {
		dst = dst[:len(src)]
	}
	for i, c := range src {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		dst[i] = c
	}
	return dst
}
