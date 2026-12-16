//go:build !cgo

#include "textflag.h"

// The Intel versions of the functions described in runtime_darwin_arm64.s.

// void gesso_rt_init(g *g0, void (*setg)(g*))
TEXT gesso_rt_init(SB), NOSPLIT|NOFRAME, $0
	PUSHQ	BP
	MOVQ	SP, BP
	PUSHQ	BX
	PUSHQ	R12
	MOVQ	DI, BX
	MOVQ	SI, ·setg(SB)
	CALL	gesso_pthread_self(SB)
	MOVQ	AX, R12
	MOVQ	AX, DI
	CALL	gesso_pthread_get_stackaddr_np(SB)
	MOVQ	AX, 0(BX)
	MOVQ	R12, DI
	CALL	gesso_pthread_get_stacksize_np(SB)
	SUBQ	AX, 0(BX)
	ADDQ	$8192, 0(BX)
	POPQ	R12
	POPQ	BX
	POPQ	BP
	RET

// void gesso_rt_stack_bounds(uintptr bounds[2])
TEXT gesso_rt_stack_bounds(SB), NOSPLIT|NOFRAME, $0
	PUSHQ	BP
	MOVQ	SP, BP
	PUSHQ	BX
	PUSHQ	R12
	MOVQ	DI, BX
	CALL	gesso_pthread_self(SB)
	MOVQ	AX, R12
	MOVQ	AX, DI
	CALL	gesso_pthread_get_stackaddr_np(SB)
	MOVQ	AX, 8(BX)
	MOVQ	AX, 0(BX)
	MOVQ	R12, DI
	CALL	gesso_pthread_get_stacksize_np(SB)
	SUBQ	AX, 0(BX)
	POPQ	R12
	POPQ	BX
	POPQ	BP
	RET

// void gesso_rt_thread_start(struct {g *g; uintptr *tls; void (*fn)(void)} *ts)
//
//	0   pthread_t
//	8   all signals
//	16  the signal mask to restore
//	24  pthread_attr_t (64 bytes)
TEXT gesso_rt_thread_start(SB), NOSPLIT|NOFRAME, $0
	PUSHQ	BP
	MOVQ	SP, BP
	PUSHQ	BX
	PUSHQ	R12
	SUBQ	$96, SP
	MOVQ	0(DI), BX
	MOVQ	16(DI), AX
	MOVQ	AX, ·mstart(SB)
	LEAQ	24(SP), DI
	CALL	gesso_pthread_attr_init(SB)
	TESTL	AX, AX
	JNE	fail
	LEAQ	24(SP), DI
	LEAQ	8(BX), SI
	CALL	gesso_pthread_attr_getstacksize(SB)
	TESTL	AX, AX
	JNE	fail
	LEAQ	24(SP), DI
	MOVL	$2, SI
	CALL	gesso_pthread_attr_setdetachstate(SB)
	MOVQ	$-1, 8(SP)
	MOVL	$3, DI
	LEAQ	8(SP), SI
	LEAQ	16(SP), DX
	CALL	gesso_pthread_sigmask(SB)
	MOVL	$100, R12
again:
	LEAQ	0(SP), DI
	LEAQ	24(SP), SI
	LEAQ	threadMain<>(SB), DX
	MOVQ	BX, CX
	CALL	gesso_pthread_create(SB)
	TESTL	AX, AX
	JEQ	started
	DECL	R12
	JNE	again
	JMP	fail
started:
	MOVL	$3, DI
	LEAQ	16(SP), SI
	MOVL	$0, DX
	CALL	gesso_pthread_sigmask(SB)
	ADDQ	$96, SP
	POPQ	R12
	POPQ	BX
	POPQ	BP
	RET
fail:
	INT	$3

// void *threadMain(g *g)
TEXT threadMain<>(SB), NOSPLIT|NOFRAME, $0
	PUSHQ	BP
	MOVQ	SP, BP
	PUSHQ	BX
	PUSHQ	R12
	PUSHQ	R13
	PUSHQ	R14
	PUSHQ	R15
	SUBQ	$8, SP
	MOVQ	·setg(SB), AX
	CALL	AX
	MOVQ	·mstart(SB), AX
	CALL	AX
	XORL	AX, AX
	ADDQ	$8, SP
	POPQ	R15
	POPQ	R14
	POPQ	R13
	POPQ	R12
	POPQ	BX
	POPQ	BP
	RET

// void gesso_rt_setenv(char *kv[2])
TEXT gesso_rt_setenv(SB), NOSPLIT|NOFRAME, $0
	MOVQ	8(DI), SI
	MOVQ	0(DI), DI
	MOVL	$1, DX
	JMP	gesso_setenv(SB)

// void gesso_rt_unsetenv(char *k[1])
TEXT gesso_rt_unsetenv(SB), NOSPLIT|NOFRAME, $0
	MOVQ	0(DI), DI
	JMP	gesso_unsetenv(SB)

TEXT gesso_rt_nop(SB), NOSPLIT|NOFRAME, $0
	RET
