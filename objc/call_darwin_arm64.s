#include "textflag.h"

// int loadCall(call *c)
//
// Runs on the system stack. Sets the registers and stack words that c lists,
// calls c.fn and stores the result registers back in c.
TEXT loadCall<>(SB), NOSPLIT|NOFRAME, $0
	SUB	$32, RSP
	STP	(R29, R30), 0(RSP)
	MOVD	R19, 16(RSP)
	MOVD	RSP, R29
	MOVD	R0, R19

	MOVD	144(R19), R1	// c.nstack
	CBZ	R1, registers
	ADD	$1, R1, R2
	AND	$~1, R2	// the stack stays 16-byte aligned
	LSL	$3, R2
	SUB	R2, RSP
	MOVD	RSP, R2
	ADD	$152, R19, R3	// c.stack
words:
	MOVD.P	8(R3), R4
	MOVD.P	R4, 8(R2)
	SUB	$1, R1
	CBNZ	R1, words

registers:
	FLDPD	80(R19), (F0, F1)
	FLDPD	96(R19), (F2, F3)
	FLDPD	112(R19), (F4, F5)
	FLDPD	128(R19), (F6, F7)
	MOVD	0(R19), R16
	LDP	24(R19), (R2, R3)
	LDP	40(R19), (R4, R5)
	LDP	56(R19), (R6, R7)
	MOVD	72(R19), R8
	LDP	8(R19), (R0, R1)
	CALL	(R16)
	STP	(R0, R1), 8(R19)
	FSTPD	(F0, F1), 80(R19)
	FSTPD	(F2, F3), 96(R19)

	MOVD	$0, R0
	MOVD	R29, RSP
	MOVD	16(RSP), R19
	LDP	0(RSP), (R29, R30)
	ADD	$32, RSP
	RET

// The function every block points to.
TEXT blockEntry<>(SB), NOSPLIT|NOFRAME, $0
	MOVD	ZR, R16
	JMP	entry<>(SB)

// The C functions NewFunc hands out, slotSize bytes each.
#define SLOT(n)	MOVD	$(n), R16; JMP	entry<>(SB);
#define SLOTS4(n)	SLOT(n) SLOT(n+1) SLOT(n+2) SLOT(n+3)
#define SLOTS16(n)	SLOTS4(n) SLOTS4(n+4) SLOTS4(n+8) SLOTS4(n+12)
#define SLOTS64(n)	SLOTS16(n) SLOTS16(n+16) SLOTS16(n+32) SLOTS16(n+48)
TEXT slotEntries<>(SB), NOSPLIT|NOFRAME, $0
	SLOTS64(1)
	SLOTS64(65)
	SLOTS64(129)
	SLOTS64(193)

// Where C calls in, with R16 the slot of the function or 0 for a block. Saves
// the registers a C function must preserve, stores the arguments in a Msg, and
// has the runtime run enter(msg) as Go.
//
//	0    the arguments of runtime.cgocallback
//	32   saved registers
//	192  Msg
TEXT entry<>(SB), NOSPLIT|NOFRAME, $0
	SUB	$368, RSP
	STP	(R29, R30), 32(RSP)
	STP	(R19, R20), 48(RSP)
	STP	(R21, R22), 64(RSP)
	STP	(R23, R24), 80(RSP)
	STP	(R25, R26), 96(RSP)
	STP	(R27, g), 112(RSP)
	FSTPD	(F8, F9), 128(RSP)
	FSTPD	(F10, F11), 144(RSP)
	FSTPD	(F12, F13), 160(RSP)
	FSTPD	(F14, F15), 176(RSP)
	ADD	$32, RSP, R29

	STP	(R0, R1), 192(RSP)
	STP	(R2, R3), 208(RSP)
	STP	(R4, R5), 224(RSP)
	STP	(R6, R7), 240(RSP)
	FSTPD	(F0, F1), 256(RSP)
	FSTPD	(F2, F3), 272(RSP)
	FSTPD	(F4, F5), 288(RSP)
	FSTPD	(F6, F7), 304(RSP)
	STP	(R8, R16), 320(RSP)	// hidden, slot
	ADD	$368, RSP, R0
	STP	(R0, ZR), 336(RSP)	// stack, nr
	STP	(ZR, ZR), 352(RSP)	// nf, off

	MOVD	·enterFn(SB), R0
	MOVD	(R0), R0
	MOVD	R0, 8(RSP)
	ADD	$192, RSP, R1
	MOVD	R1, 16(RSP)
	MOVD	ZR, 24(RSP)
	CALL	runtime·cgocallback(SB)

	LDP	192(RSP), (R0, R1)
	FLDPD	256(RSP), (F0, F1)
	FLDPD	272(RSP), (F2, F3)

	LDP	32(RSP), (R29, R30)
	LDP	48(RSP), (R19, R20)
	LDP	64(RSP), (R21, R22)
	LDP	80(RSP), (R23, R24)
	LDP	96(RSP), (R25, R26)
	LDP	112(RSP), (R27, g)
	FLDPD	128(RSP), (F8, F9)
	FLDPD	144(RSP), (F10, F11)
	FLDPD	160(RSP), (F12, F13)
	FLDPD	176(RSP), (F14, F15)
	ADD	$368, RSP
	RET

// Jumps to the imported functions, whose addresses Go code cannot take, and
// the addresses of the jumps.

TEXT jump_dlopen<>(SB), NOSPLIT|NOFRAME, $0
	JMP	gesso_dlopen(SB)

DATA ·dlopen+0(SB)/8, $jump_dlopen<>(SB)
GLOBL ·dlopen(SB), NOPTR, $8

TEXT jump_dlsym<>(SB), NOSPLIT|NOFRAME, $0
	JMP	gesso_dlsym(SB)

DATA ·dlsym+0(SB)/8, $jump_dlsym<>(SB)
GLOBL ·dlsym(SB), NOPTR, $8

TEXT jump_dlerror<>(SB), NOSPLIT|NOFRAME, $0
	JMP	gesso_dlerror(SB)

DATA ·dlerror+0(SB)/8, $jump_dlerror<>(SB)
GLOBL ·dlerror(SB), NOPTR, $8

TEXT jump_objc_msgSend<>(SB), NOSPLIT|NOFRAME, $0
	JMP	gesso_objc_msgSend(SB)

DATA ·msgSend+0(SB)/8, $jump_objc_msgSend<>(SB)
GLOBL ·msgSend(SB), NOPTR, $8

TEXT jump_objc_msgSendSuper<>(SB), NOSPLIT|NOFRAME, $0
	JMP	gesso_objc_msgSendSuper(SB)

DATA ·msgSendSuper+0(SB)/8, $jump_objc_msgSendSuper<>(SB)
GLOBL ·msgSendSuper(SB), NOPTR, $8

TEXT jump_objc_getClass<>(SB), NOSPLIT|NOFRAME, $0
	JMP	gesso_objc_getClass(SB)

DATA ·getClass+0(SB)/8, $jump_objc_getClass<>(SB)
GLOBL ·getClass(SB), NOPTR, $8

TEXT jump_objc_getProtocol<>(SB), NOSPLIT|NOFRAME, $0
	JMP	gesso_objc_getProtocol(SB)

DATA ·getProtocol+0(SB)/8, $jump_objc_getProtocol<>(SB)
GLOBL ·getProtocol(SB), NOPTR, $8

TEXT jump_sel_registerName<>(SB), NOSPLIT|NOFRAME, $0
	JMP	gesso_sel_registerName(SB)

DATA ·selReg+0(SB)/8, $jump_sel_registerName<>(SB)
GLOBL ·selReg(SB), NOPTR, $8

TEXT jump_objc_allocateClassPair<>(SB), NOSPLIT|NOFRAME, $0
	JMP	gesso_objc_allocateClassPair(SB)

DATA ·allocateClassPair+0(SB)/8, $jump_objc_allocateClassPair<>(SB)
GLOBL ·allocateClassPair(SB), NOPTR, $8

TEXT jump_objc_registerClassPair<>(SB), NOSPLIT|NOFRAME, $0
	JMP	gesso_objc_registerClassPair(SB)

DATA ·registerPair+0(SB)/8, $jump_objc_registerClassPair<>(SB)
GLOBL ·registerPair(SB), NOPTR, $8

TEXT jump_class_addProtocol<>(SB), NOSPLIT|NOFRAME, $0
	JMP	gesso_class_addProtocol(SB)

DATA ·addProtocol+0(SB)/8, $jump_class_addProtocol<>(SB)
GLOBL ·addProtocol(SB), NOPTR, $8

TEXT jump_class_addMethod<>(SB), NOSPLIT|NOFRAME, $0
	JMP	gesso_class_addMethod(SB)

DATA ·addMethod+0(SB)/8, $jump_class_addMethod<>(SB)
GLOBL ·addMethod(SB), NOPTR, $8

TEXT jump_imp_implementationWithBlock<>(SB), NOSPLIT|NOFRAME, $0
	JMP	gesso_imp_implementationWithBlock(SB)

DATA ·impOfBlock+0(SB)/8, $jump_imp_implementationWithBlock<>(SB)
GLOBL ·impOfBlock(SB), NOPTR, $8

DATA ·loadCallPC+0(SB)/8, $loadCall<>(SB)
GLOBL ·loadCallPC(SB), NOPTR, $8

DATA ·blockEntryPC+0(SB)/8, $blockEntry<>(SB)
GLOBL ·blockEntryPC(SB), NOPTR, $8

DATA ·globalBlockClass+0(SB)/8, $gesso_NSConcreteGlobalBlock(SB)
GLOBL ·globalBlockClass(SB), NOPTR, $8

DATA ·slotEntriesPC+0(SB)/8, $slotEntries<>(SB)
GLOBL ·slotEntriesPC(SB), NOPTR, $8
