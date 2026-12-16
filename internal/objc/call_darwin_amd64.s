#include "textflag.h"

// int loadCall(call *c)
//
// Runs on the system stack. Sets the registers and stack words that c lists,
// calls c.fn and stores the result registers back in c.
TEXT loadCall<>(SB), NOSPLIT|NOFRAME, $0
	PUSHQ	BP
	MOVQ	SP, BP
	PUSHQ	BX
	SUBQ	$8, SP
	MOVQ	DI, BX

	MOVQ	144(BX), CX	// c.nstack
	TESTQ	CX, CX
	JEQ	registers
	LEAQ	1(CX), AX
	ANDQ	$~1, AX	// the stack stays 16-byte aligned
	SHLQ	$3, AX
	SUBQ	AX, SP
	XORL	AX, AX
words:
	MOVQ	152(BX)(AX*8), DX	// c.stack
	MOVQ	DX, 0(SP)(AX*8)
	INCQ	AX
	CMPQ	AX, CX
	JNE	words

registers:
	MOVSD	80(BX), X0
	MOVSD	88(BX), X1
	MOVSD	96(BX), X2
	MOVSD	104(BX), X3
	MOVSD	112(BX), X4
	MOVSD	120(BX), X5
	MOVSD	128(BX), X6
	MOVSD	136(BX), X7
	MOVQ	0(BX), R11
	MOVQ	8(BX), DI
	MOVQ	16(BX), SI
	MOVQ	24(BX), DX
	MOVQ	32(BX), CX
	MOVQ	40(BX), R8
	MOVQ	48(BX), R9
	MOVL	$8, AX	// floating-point registers used, for variadic functions
	CALL	R11
	MOVQ	AX, 8(BX)
	MOVQ	DX, 16(BX)
	MOVSD	X0, 80(BX)
	MOVSD	X1, 88(BX)

	XORL	AX, AX
	LEAQ	-8(BP), SP
	POPQ	BX
	POPQ	BP
	RET

// The function every block points to. Saves the registers a C function must
// preserve, stores the arguments in a Msg, and has the runtime run
// callBlock(msg) as Go.
//
//	0    the arguments of runtime.cgocallback
//	32   Msg
//	200  saved registers
TEXT blockEntry<>(SB), NOSPLIT|NOFRAME, $0
	PUSHQ	BP
	MOVQ	SP, BP
	SUBQ	$240, SP
	MOVQ	BX, 200(SP)
	MOVQ	R12, 208(SP)
	MOVQ	R13, 216(SP)
	MOVQ	R14, 224(SP)
	MOVQ	R15, 232(SP)
	MOVQ	DI, 32(SP)
	MOVQ	SI, 40(SP)
	MOVQ	DX, 48(SP)
	MOVQ	CX, 56(SP)
	MOVQ	R8, 64(SP)
	MOVQ	R9, 72(SP)
	MOVQ	$0, 160(SP)	// hidden
	MOVSD	X0, 96(SP)
	MOVSD	X1, 104(SP)
	MOVSD	X2, 112(SP)
	MOVSD	X3, 120(SP)
	MOVSD	X4, 128(SP)
	MOVSD	X5, 136(SP)
	MOVSD	X6, 144(SP)
	MOVSD	X7, 152(SP)
	MOVQ	$0, 168(SP)	// nr

	MOVQ	·callBlockFn(SB), AX
	MOVQ	(AX), AX
	MOVQ	AX, 0(SP)
	LEAQ	32(SP), AX
	MOVQ	AX, 8(SP)
	MOVQ	$0, 16(SP)
	CALL	runtime·cgocallback(SB)

	MOVQ	32(SP), AX
	MOVQ	40(SP), DX
	MOVSD	96(SP), X0
	MOVSD	104(SP), X1

	MOVQ	200(SP), BX
	MOVQ	208(SP), R12
	MOVQ	216(SP), R13
	MOVQ	224(SP), R14
	MOVQ	232(SP), R15
	ADDQ	$240, SP
	POPQ	BP
	RET

// The same for a block that returns a Rect: the first argument is the address
// to write it to, and the block comes second.
TEXT rectEntry<>(SB), NOSPLIT|NOFRAME, $0
	PUSHQ	BP
	MOVQ	SP, BP
	SUBQ	$240, SP
	MOVQ	BX, 200(SP)
	MOVQ	R12, 208(SP)
	MOVQ	R13, 216(SP)
	MOVQ	R14, 224(SP)
	MOVQ	R15, 232(SP)
	MOVQ	SI, 32(SP)
	MOVQ	DX, 40(SP)
	MOVQ	CX, 48(SP)
	MOVQ	R8, 56(SP)
	MOVQ	R9, 64(SP)
	MOVQ	$0, 72(SP)
	MOVQ	DI, 160(SP)	// hidden
	MOVSD	X0, 96(SP)
	MOVSD	X1, 104(SP)
	MOVSD	X2, 112(SP)
	MOVSD	X3, 120(SP)
	MOVSD	X4, 128(SP)
	MOVSD	X5, 136(SP)
	MOVSD	X6, 144(SP)
	MOVSD	X7, 152(SP)
	MOVQ	$0, 168(SP)	// nr

	MOVQ	·callBlockFn(SB), AX
	MOVQ	(AX), AX
	MOVQ	AX, 0(SP)
	LEAQ	32(SP), AX
	MOVQ	AX, 8(SP)
	MOVQ	$0, 16(SP)
	CALL	runtime·cgocallback(SB)

	MOVQ	32(SP), AX
	MOVQ	40(SP), DX
	MOVSD	96(SP), X0
	MOVSD	104(SP), X1

	MOVQ	200(SP), BX
	MOVQ	208(SP), R12
	MOVQ	216(SP), R13
	MOVQ	224(SP), R14
	MOVQ	232(SP), R15
	ADDQ	$240, SP
	POPQ	BP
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

TEXT jump_objc_msgSend_stret<>(SB), NOSPLIT|NOFRAME, $0
	JMP	gesso_objc_msgSend_stret(SB)

DATA ·msgSendStret+0(SB)/8, $jump_objc_msgSend_stret<>(SB)
GLOBL ·msgSendStret(SB), NOPTR, $8

DATA ·loadCallPC+0(SB)/8, $loadCall<>(SB)
GLOBL ·loadCallPC(SB), NOPTR, $8

DATA ·blockEntryPC+0(SB)/8, $blockEntry<>(SB)
GLOBL ·blockEntryPC(SB), NOPTR, $8

DATA ·rectEntryPC+0(SB)/8, $rectEntry<>(SB)
GLOBL ·rectEntryPC(SB), NOPTR, $8

DATA ·globalBlockClass+0(SB)/8, $gesso_NSConcreteGlobalBlock(SB)
GLOBL ·globalBlockClass(SB), NOPTR, $8
