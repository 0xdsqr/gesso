#include "textflag.h"

// The Go assembler has no names for the widening multiplies and the narrowing
// shifts, so those are given as words, with what they are beside them.
//
// Blending one channel is (c*a + d*(255-a)) / 255 rounded to the nearest.
// With t the sum, that is (t + (t+128)>>8 + 128) >> 8: URSHR gives the middle
// term and RADDHN adds it, rounds and keeps the high byte.

// ALPHA scales the mask in V3 by the colour's alpha in V1, m*a/255 rounded
// down, and leaves 255 less that in V4. V2 is all ones.
#define ALPHA \
	WORD $0x2e21c070 \ // UMULL  V16.8H, V3.8B, V1.8B
	WORD $0x6f181610 \ // USRA   V16.8H, V16.8H, #8
	VADD V2.H8, V16.H8, V16.H8 \
	WORD $0x0f088603 \ // SHRN   V3.8B, V16.8H, #8
	WORD $0x2e205864   // MVN    V4.8B, V3.8B

// BLEND8 blends the colour in V0, as whole pixels, over the low half of V5.
#define BLEND8 \
	WORD $0x2e23c010 \ // UMULL  V16.8H, V0.8B, V3.8B
	WORD $0x2e2480b0 \ // UMLAL  V16.8H, V5.8B, V4.8B
	WORD $0x6f182618 \ // URSHR  V24.8H, V16.8H, #8
	WORD $0x2e384205   // RADDHN V5.8B, V16.8H, V24.8H

// func blendMaskNEON(dst, mask *byte, w, h, stride, mstride int, col uint32, alpha uint8)
TEXT ·blendMaskNEON(SB), NOSPLIT, $0-53
	MOVD  dst+0(FP), R0
	MOVD  mask+8(FP), R1
	MOVD  w+16(FP), R2
	MOVD  h+24(FP), R3
	MOVD  stride+32(FP), R4
	MOVD  mstride+40(FP), R5
	MOVWU col+48(FP), R6
	MOVBU alpha+52(FP), R7
	VDUP  R6, V0.S4
	VDUP  V0.B[0], V20.B16
	VDUP  V0.B[1], V21.B16
	VDUP  V0.B[2], V22.B16
	VDUP  V0.B[3], V23.B16
	VDUP  R7, V1.B16
	MOVD  $1, R8
	VDUP  R8, V2.H8

row:
	MOVD R0, R9
	MOVD R1, R10
	SUBS $8, R2, R11
	BLT  tail

eight:
	MOVD.P 8(R10), R12
	CBZ    R12, skip
	VMOV   R12, V3.D[0]
	ALPHA
	VLD4   (R9), [V5.B8, V6.B8, V7.B8, V8.B8]
	WORD   $0x2e23c290 // UMULL  V16.8H, V20.8B, V3.8B
	WORD   $0x2e23c2b1 // UMULL  V17.8H, V21.8B, V3.8B
	WORD   $0x2e23c2d2 // UMULL  V18.8H, V22.8B, V3.8B
	WORD   $0x2e23c2f3 // UMULL  V19.8H, V23.8B, V3.8B
	WORD   $0x2e2480b0 // UMLAL  V16.8H, V5.8B, V4.8B
	WORD   $0x2e2480d1 // UMLAL  V17.8H, V6.8B, V4.8B
	WORD   $0x2e2480f2 // UMLAL  V18.8H, V7.8B, V4.8B
	WORD   $0x2e248113 // UMLAL  V19.8H, V8.8B, V4.8B
	WORD   $0x6f182618 // URSHR  V24.8H, V16.8H, #8
	WORD   $0x6f182639 // URSHR  V25.8H, V17.8H, #8
	WORD   $0x6f18265a // URSHR  V26.8H, V18.8H, #8
	WORD   $0x6f18267b // URSHR  V27.8H, V19.8H, #8
	WORD   $0x2e384205 // RADDHN V5.8B, V16.8H, V24.8H
	WORD   $0x2e394226 // RADDHN V6.8B, V17.8H, V25.8H
	WORD   $0x2e3a4247 // RADDHN V7.8B, V18.8H, V26.8H
	WORD   $0x2e3b4268 // RADDHN V8.8B, V19.8H, V27.8H
	VST4   [V5.B8, V6.B8, V7.B8, V8.B8], (R9)

skip:
	ADD  $32, R9
	SUBS $8, R11
	BGE  eight

tail:
	// R11 is what is left, less eight, so its low bits are what is left.
	TBZ    $2, R11, two
	MOVWU.P 4(R10), R12
	CBZ    R12, skip4
	VMOV   R12, V3.D[0]
	ALPHA
	VZIP1  V3.B8, V3.B8, V3.B8
	VZIP1  V3.B16, V3.B16, V3.B16
	WORD   $0x6e205864 // MVN    V4.16B, V3.16B
	VLD1   (R9), [V5.B16]
	WORD   $0x2e23c010 // UMULL   V16.8H, V0.8B, V3.8B
	WORD   $0x6e23c011 // UMULL2  V17.8H, V0.16B, V3.16B
	WORD   $0x2e2480b0 // UMLAL   V16.8H, V5.8B, V4.8B
	WORD   $0x6e2480b1 // UMLAL2  V17.8H, V5.16B, V4.16B
	WORD   $0x6f182618 // URSHR   V24.8H, V16.8H, #8
	WORD   $0x6f182639 // URSHR   V25.8H, V17.8H, #8
	WORD   $0x2e384205 // RADDHN  V5.8B, V16.8H, V24.8H
	WORD   $0x6e394225 // RADDHN2 V5.16B, V17.8H, V25.8H
	VST1   [V5.B16], (R9)

skip4:
	ADD $16, R9

two:
	TBZ    $1, R11, one
	MOVHU.P 2(R10), R12
	CBZ    R12, skip2
	VMOV   R12, V3.D[0]
	ALPHA
	VZIP1  V3.B8, V3.B8, V3.B8
	VZIP1  V3.B8, V3.B8, V3.B8
	WORD   $0x2e205864 // MVN    V4.8B, V3.8B
	VLD1   (R9), [V5.B8]
	BLEND8
	VST1   [V5.B8], (R9)

skip2:
	ADD $8, R9

one:
	TBZ   $0, R11, next
	MOVBU (R10), R12
	CBZ   R12, next
	VMOV  R12, V3.D[0]
	ALPHA
	VDUP  V3.B[0], V3.B8
	VDUP  V4.B[0], V4.B8
	MOVWU (R9), R12
	VMOV  R12, V5.D[0]
	BLEND8
	VMOV  V5.S[0], R12
	MOVW  R12, (R9)

next:
	ADD  R4, R0
	ADD  R5, R1
	SUBS $1, R3
	BNE  row
	RET

// func fadeNEON(dst *byte, n int, src uint32, keep uint8)
//
// Each pixel becomes src plus keep/255 of itself, 16 at a time.
TEXT ·fadeNEON(SB), NOSPLIT, $0-21
	MOVD  dst+0(FP), R0
	MOVD  n+8(FP), R1
	MOVWU src+16(FP), R2
	MOVBU keep+20(FP), R3
	VDUP  R2, V0.S4
	VDUP  R3, V1.B16

loop:
	VLD1   (R0), [V4.B16, V5.B16, V6.B16, V7.B16]
	WORD   $0x2e21c090 // UMULL   V16.8H, V4.8B, V1.8B
	WORD   $0x6e21c091 // UMULL2  V17.8H, V4.16B, V1.16B
	WORD   $0x2e21c0b2 // UMULL   V18.8H, V5.8B, V1.8B
	WORD   $0x6e21c0b3 // UMULL2  V19.8H, V5.16B, V1.16B
	WORD   $0x2e21c0d4 // UMULL   V20.8H, V6.8B, V1.8B
	WORD   $0x6e21c0d5 // UMULL2  V21.8H, V6.16B, V1.16B
	WORD   $0x2e21c0f6 // UMULL   V22.8H, V7.8B, V1.8B
	WORD   $0x6e21c0f7 // UMULL2  V23.8H, V7.16B, V1.16B
	WORD   $0x6f182618 // URSHR   V24.8H, V16.8H, #8
	WORD   $0x6f182639 // URSHR   V25.8H, V17.8H, #8
	WORD   $0x6f18265a // URSHR   V26.8H, V18.8H, #8
	WORD   $0x6f18267b // URSHR   V27.8H, V19.8H, #8
	WORD   $0x6f18269c // URSHR   V28.8H, V20.8H, #8
	WORD   $0x6f1826bd // URSHR   V29.8H, V21.8H, #8
	WORD   $0x6f1826de // URSHR   V30.8H, V22.8H, #8
	WORD   $0x6f1826ff // URSHR   V31.8H, V23.8H, #8
	WORD   $0x2e384204 // RADDHN  V4.8B, V16.8H, V24.8H
	WORD   $0x6e394224 // RADDHN2 V4.16B, V17.8H, V25.8H
	WORD   $0x2e3a4245 // RADDHN  V5.8B, V18.8H, V26.8H
	WORD   $0x6e3b4265 // RADDHN2 V5.16B, V19.8H, V27.8H
	WORD   $0x2e3c4286 // RADDHN  V6.8B, V20.8H, V28.8H
	WORD   $0x6e3d42a6 // RADDHN2 V6.16B, V21.8H, V29.8H
	WORD   $0x2e3e42c7 // RADDHN  V7.8B, V22.8H, V30.8H
	WORD   $0x6e3f42e7 // RADDHN2 V7.16B, V23.8H, V31.8H
	VADD   V0.B16, V4.B16, V4.B16
	VADD   V0.B16, V5.B16, V5.B16
	VADD   V0.B16, V6.B16, V6.B16
	VADD   V0.B16, V7.B16, V7.B16
	VST1.P [V4.B16, V5.B16, V6.B16, V7.B16], 64(R0)
	SUBS   $1, R1
	BNE    loop
	RET
