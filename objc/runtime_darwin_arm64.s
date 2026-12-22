//go:build !cgo

#include "textflag.h"

// void gesso_rt_init(g *g0, void (*setg)(g*))
//
// Runs first of all, on the main thread. The runtime has guessed that the
// stack is 64 KB; replace the guess with its real lower bound, less some room
// for red zones, since AppKit can be many frames deep when it calls Go.
TEXT gesso_rt_init(SB), NOSPLIT|NOFRAME, $0
	SUB	$32, RSP
	STP	(R29, R30), 0(RSP)
	STP	(R19, R20), 16(RSP)
	MOVD	RSP, R29
	MOVD	R0, R19
	MOVD	R1, ·setg(SB)
	CALL	gesso_pthread_self(SB)
	MOVD	R0, R20
	CALL	gesso_pthread_get_stackaddr_np(SB)
	MOVD	R0, 0(R19)	// g.stack.lo, for now the top
	MOVD	R20, R0
	CALL	gesso_pthread_get_stacksize_np(SB)
	MOVD	0(R19), R1
	SUB	R0, R1
	ADD	$8192, R1
	MOVD	R1, 0(R19)
	LDP	16(RSP), (R19, R20)
	LDP	0(RSP), (R29, R30)
	ADD	$32, RSP
	RET

// void gesso_rt_stack_bounds(uintptr bounds[2])
TEXT gesso_rt_stack_bounds(SB), NOSPLIT|NOFRAME, $0
	SUB	$32, RSP
	STP	(R29, R30), 0(RSP)
	STP	(R19, R20), 16(RSP)
	MOVD	RSP, R29
	MOVD	R0, R19
	CALL	gesso_pthread_self(SB)
	MOVD	R0, R20
	CALL	gesso_pthread_get_stackaddr_np(SB)
	MOVD	R0, 8(R19)
	MOVD	R20, R0
	CALL	gesso_pthread_get_stacksize_np(SB)
	MOVD	8(R19), R1
	SUB	R0, R1
	MOVD	R1, 0(R19)
	LDP	16(RSP), (R19, R20)
	LDP	0(RSP), (R29, R30)
	ADD	$32, RSP
	RET

// void gesso_rt_thread_start(struct {g *g; uintptr *tls; void (*fn)(void)} *ts)
//
// Starts a detached thread that runs fn, which is always runtime.mstart, on
// g. Signals stay blocked on it until the runtime has set the thread up.
//
//	0   saved registers
//	32  pthread_t
//	40  all signals
//	48  the signal mask to restore
//	56  pthread_attr_t (64 bytes)
TEXT gesso_rt_thread_start(SB), NOSPLIT|NOFRAME, $0
	SUB	$128, RSP
	STP	(R29, R30), 0(RSP)
	STP	(R19, R20), 16(RSP)
	MOVD	RSP, R29
	MOVD	0(R0), R19
	MOVD	16(R0), R1
	MOVD	R1, ·mstart(SB)
	ADD	$56, RSP, R0
	CALL	gesso_pthread_attr_init(SB)
	CBNZ	R0, fail
	ADD	$56, RSP, R0
	ADD	$8, R19, R1	// g.stack.hi holds the size; mstart works out the bounds
	CALL	gesso_pthread_attr_getstacksize(SB)
	CBNZ	R0, fail
	ADD	$56, RSP, R0
	MOVD	$2, R1	// PTHREAD_CREATE_DETACHED
	CALL	gesso_pthread_attr_setdetachstate(SB)
	MOVD	$-1, R1
	MOVD	R1, 40(RSP)
	MOVD	$3, R0	// SIG_SETMASK
	ADD	$40, RSP, R1
	ADD	$48, RSP, R2
	CALL	gesso_pthread_sigmask(SB)
	MOVD	$100, R20	// tries, for EAGAIN
again:
	ADD	$32, RSP, R0
	ADD	$56, RSP, R1
	MOVD	$threadMain<>(SB), R2
	MOVD	R19, R3
	CALL	gesso_pthread_create(SB)
	CBZ	R0, started
	SUB	$1, R20
	CBNZ	R20, again
	B	fail
started:
	MOVD	$3, R0
	ADD	$48, RSP, R1
	MOVD	$0, R2
	CALL	gesso_pthread_sigmask(SB)
	LDP	16(RSP), (R19, R20)
	LDP	0(RSP), (R29, R30)
	ADD	$128, RSP
	RET
fail:
	BRK

// void *threadMain(g *g): where threads started above begin.
TEXT threadMain<>(SB), NOSPLIT|NOFRAME, $0
	SUB	$160, RSP
	STP	(R29, R30), 0(RSP)
	STP	(R19, R20), 16(RSP)
	STP	(R21, R22), 32(RSP)
	STP	(R23, R24), 48(RSP)
	STP	(R25, R26), 64(RSP)
	STP	(R27, g), 80(RSP)
	FSTPD	(F8, F9), 96(RSP)
	FSTPD	(F10, F11), 112(RSP)
	FSTPD	(F12, F13), 128(RSP)
	FSTPD	(F14, F15), 144(RSP)
	MOVD	RSP, R29
	MOVD	R0, R19
	MOVD	·setg(SB), R1
	CALL	(R1)
	MOVD	R19, g
	MOVD	·mstart(SB), R1
	CALL	(R1)
	MOVD	$0, R0
	LDP	16(RSP), (R19, R20)
	LDP	32(RSP), (R21, R22)
	LDP	48(RSP), (R23, R24)
	LDP	64(RSP), (R25, R26)
	LDP	80(RSP), (R27, g)
	FLDPD	96(RSP), (F8, F9)
	FLDPD	112(RSP), (F10, F11)
	FLDPD	128(RSP), (F12, F13)
	FLDPD	144(RSP), (F14, F15)
	LDP	0(RSP), (R29, R30)
	ADD	$160, RSP
	RET

// void gesso_rt_setenv(char *kv[2]), so that os.Setenv is seen by C.
TEXT gesso_rt_setenv(SB), NOSPLIT|NOFRAME, $0
	MOVD	$1, R2
	LDP	0(R0), (R0, R1)
	JMP	gesso_setenv(SB)

// void gesso_rt_unsetenv(char *k[1])
TEXT gesso_rt_unsetenv(SB), NOSPLIT|NOFRAME, $0
	MOVD	0(R0), R0
	JMP	gesso_unsetenv(SB)

TEXT gesso_rt_nop(SB), NOSPLIT|NOFRAME, $0
	RET
