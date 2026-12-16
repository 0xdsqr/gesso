#include "textflag.h"

// func bgra16(dst, src unsafe.Pointer, n int)
//
// VLD4 splits 16 pixels into a register per channel, and VST4 puts them back
// together from registers in a row, so reordering them is two moves.
TEXT ·bgra16(SB), NOSPLIT, $0-24
	MOVD dst+0(FP), R0
	MOVD src+8(FP), R1
	MOVD n+16(FP), R2
	VMOVI $255, V7.B16

loop:
	VLD4.P 64(R1), [V0.B16, V1.B16, V2.B16, V3.B16]
	VMOV   V2.B16, V4.B16
	VMOV   V1.B16, V5.B16
	VMOV   V0.B16, V6.B16
	VST4.P [V4.B16, V5.B16, V6.B16, V7.B16], 64(R0)
	SUBS   $1, R2
	BNE    loop
	RET
