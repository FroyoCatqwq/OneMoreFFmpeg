//go:build amd64 && amd64.v2

#include "textflag.h"

// func crc32cSSE42(crc uint32, p []byte) uint32
// Computes IEEE Castagnoli CRC-32C using hardware SSE4.2 CRC32Q/CRC32B instructions.
TEXT ·crc32cSSE42(SB), NOSPLIT, $0-36
	MOVL  crc+0(FP), AX
	NOTL  AX
	MOVQ  p_base+8(FP), SI
	MOVQ  p_len+16(FP), CX

	CMPQ  CX, $8
	JL    tail_bytes

loop8:
	CRC32Q (SI), AX
	ADDQ   $8, SI
	SUBQ   $8, CX
	CMPQ   CX, $8
	JGE    loop8

tail_bytes:
	TESTQ CX, CX
	JZ    done

loop1:
	CRC32B (SI), AX
	INCQ   SI
	DECQ   CX
	JNZ    loop1

done:
	NOTL AX
	MOVL AX, ret+32(FP)
	RET

// func popcountWordsSSE42(words []uint64) int
// Sums set bits across words using hardware x86-64-v2 POPCNTQ.
TEXT ·popcountWordsSSE42(SB), NOSPLIT, $0-32
	MOVQ  words_base+0(FP), SI
	MOVQ  words_len+8(FP), CX
	XORQ  AX, AX
	TESTQ CX, CX
	JZ    pop_done

pop_loop:
	POPCNTQ (SI), DX
	ADDQ    DX, AX
	ADDQ    $8, SI
	DECQ    CX
	JNZ     pop_loop

pop_done:
	MOVQ AX, ret+24(FP)
	RET

// func hasControlBytesAVX(p []byte) bool
// Scans p for NUL (0x00), CR (0x0D), or LF (0x0A) using VEX-encoded AVX 128-bit
// instructions (runs on all x86-64-v2 + AVX CPUs without requiring AVX2).
TEXT ·hasControlBytesAVX(SB), NOSPLIT, $0-25
	MOVQ  p_base+0(FP), SI
	MOVQ  p_len+8(FP), CX
	XORQ  BX, BX

	CMPQ  CX, $16
	JL    ctrl_scalar

	VPXOR   X0, X0, X0            // X0 = 0x00 * 16
	MOVL    $0x0d0d0d0d, AX
	VMOVD   AX, X1
	VPSHUFD $0, X1, X1            // X1 = '\r' * 16
	MOVL    $0x0a0a0a0a, AX
	VMOVD   AX, X2
	VPSHUFD $0, X2, X2            // X2 = '\n' * 16

ctrl_avx_loop:
	VMOVDQU  (SI)(BX*1), X3
	VPCMPEQB X0, X3, X4
	VPCMPEQB X1, X3, X5
	VPCMPEQB X2, X3, X6
	VPOR     X4, X5, X4
	VPOR     X4, X6, X4
	VPMOVMSKB X4, DX
	TESTL    DX, DX
	JNZ      ctrl_found
	ADDQ     $16, BX
	MOVQ     CX, AX
	SUBQ     BX, AX
	CMPQ     AX, $16
	JGE      ctrl_avx_loop

ctrl_scalar:
	CMPQ BX, CX
	JGE  ctrl_not_found
	MOVBLZX (SI)(BX*1), AX
	TESTB   AL, AL
	JZ      ctrl_found
	CMPB    AL, $0x0d
	JE      ctrl_found
	CMPB    AL, $0x0a
	JE      ctrl_found
	INCQ    BX
	JMP     ctrl_scalar

ctrl_found:
	MOVB $1, ret+24(FP)
	RET

ctrl_not_found:
	MOVB $0, ret+24(FP)
	RET

// func indexByteAVX(p []byte, target byte) int
// Locates the first occurrence of target in p using VEX-encoded AVX 128-bit
// VPCMPEQB + VPMOVMSKB + BSFL (16 bytes per iteration).
TEXT ·indexByteAVX(SB), NOSPLIT, $0-40
	MOVQ    p_base+0(FP), SI
	MOVQ    p_len+8(FP), CX
	MOVBLZX target+24(FP), R8
	XORQ    BX, BX

	CMPQ    CX, $16
	JL      idx_scalar

	MOVL    R8, AX
	IMUL3L  $0x01010101, AX, AX
	VMOVD   AX, X0
	VPSHUFD $0, X0, X0

idx_avx_loop:
	VMOVDQU   (SI)(BX*1), X1
	VPCMPEQB  X0, X1, X1
	VPMOVMSKB X1, DX
	TESTL     DX, DX
	JNZ       idx_avx_hit
	ADDQ      $16, BX
	MOVQ      CX, AX
	SUBQ      BX, AX
	CMPQ      AX, $16
	JGE       idx_avx_loop

idx_scalar:
	CMPQ    BX, CX
	JGE     idx_not_found
	MOVBLZX (SI)(BX*1), AX
	CMPB    AL, R8
	JE      idx_ret
	INCQ    BX
	JMP     idx_scalar

idx_avx_hit:
	BSFL DX, DX
	ADDQ DX, BX

idx_ret:
	MOVQ BX, ret+32(FP)
	RET

idx_not_found:
	MOVQ $-1, ret+32(FP)
	RET
