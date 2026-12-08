package backend

import (
	"fmt"
	"os"

	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/value"
)

// Machine is the STG-style push/enter reducer. It executes the flat bytecode
// produced by compile.go and keeps an explicit, heap-allocated reduction stack.
// Every strict point — forcing a thunk, applying an argument, forcing a builtin's
// operand or a match scrutinee — is a frame on that stack rather than a Go
// recursive call, so it forces values of arbitrary depth in bounded Go stack.
type Machine struct {
	Prog *Program
	// moduleEnvs holds each module's binding thunks, indexed by module index
	// (Prog.ModuleNames position) — the same integer a PushModule instruction
	// carries in its A operand. Resolving module references to a slice index keeps
	// the build loop free of the per-access string-keyed map lookup it used before.
	moduleEnvs [][]value.Value

	// The shared operand buffer runCode builds values on. Exactly one activation
	// runs on it at a time: when a body suspends at a strict point it snapshots its
	// live operands into its contState, so the buffer is free for the forcing it
	// triggers and is restored on resume (see runCode / resume).
	opstack []value.Value

	// The shared subject buffer the match instructions work on, scratch in the
	// same way as opstack: a suspension snapshots it.
	substack []value.Value

	// The application span and reduction stack of the builtin currently running,
	// so a structural builtin (write, bwrite, …) can locate and trace its error
	// without threading them through every helper.
	builtinPos   source.SourcePos
	builtinStack []StackFrame

	// Suspended activations no longer referenced, reused by suspend: a
	// suspension is resumed exactly once, and resume copies out what it needs.
	freeConts []*contState
}

// StackFrameKind distinguishes the five entries the reduction stack can hold.
type StackFrameKind uint8

const (
	argFrame      StackFrameKind = iota // an argument waiting to be applied to the head
	updateFrame                         // memoise the WHNF result back into a thunk
	runFrame                            // resume a suspended body activation (see contState)
	primArgsFrame                       // force a saturated builtin's args, then run its kernel
	seqFrame                            // seq: once its first arg is WHNF, continue with Arg (its second)
)

// joinUpdate and squeezeUpdates keep a loop whose recursive call is reached by
// entering a thunk from stacking one update frame per iteration.
//
// Entering thunk B while an update frame for thunk A is on top means A is
// waiting for exactly the value B will produce: the frames are adjacent, so
// nothing can come between them and change the result, and A's own activation
// has ended (a suspended one would have left a run frame on top). That covers
// most loops: `seq a b` continues into b, a thunk; `if c t f` returns its pattern
// variable t or f, an indirection thunk standing for a branch thunk; and a
// composition hands its function the thunk wrapping `second arg`. The frames
// themselves are small; what makes accumulating them a leak is that each pins its
// thunk and each thunk pins the locals its body captured — the list a `filter`
// is scanning, or every board an animation loop has drawn.
//
// joinUpdate, the main path, keeps A's frame and pushes none for B: B becomes an
// indirection to A, and A drops its environment. Every iteration then reuses the
// one frame, and each B is garbage as soon as its creator lets go of it. The
// pointers run from the newer thunk to the older one on purpose. The reverse
// (squeezeUpdates below: A becomes an indirection to B and its frame is dropped)
// bounds the stack, but leaves a forward chain A → B → C → … of indirections,
// and whatever roots A — a `show` argument, a match suspended on A, the subject
// of `headSafe` in `filter p *> headSafe` — keeps the whole chain alive.
//
// A points at B while B runs, and is marked BlackHole. That edge is only forced
// if A is re-entered while it is still under evaluation, which only a program
// whose value depends on itself does; such a program diverged before and still
// does. It closes a cycle (B points at A), which is why skipIndirections stops
// at a BlackHole: a pattern variable may well be bound to a thunk under
// evaluation without forcing it, as in `fibs = prepend [0; 1] (zipWith add fibs
// (tail fibs))`.
//
// Named code thunks (let and module bindings) are never joined: their frames are
// what a reduction trace is made of. Pattern-variable indirections are joined
// despite their names: they are what `if` returns, so exempting them would leave
// every if-loop leaking. The cost is that they drop out of the trace — an error
// inside a branch reached through `if` used to be traced `r → f → f → f → t`,
// one `f` per iteration, and is now traced `r`.
//
// GHC does the same collapse, but from threadPaused at a safe point rather than
// on entry. That variant was tried here and does not work: by the time the stack
// is walked, the loop's update frames have prim and run frames interleaved
// between them (40 update frames in 23 separate runs, measured on life.þ), and
// adjacency is a now-or-never property at the moment of entry.
func joinUpdate(stack []StackFrame, entering *value.Thunk, enteringValue value.Value) bool {
	if len(stack) == 0 {
		return false
	}
	top := stack[len(stack)-1]
	// A thunk already under evaluation on this stack would join itself.
	if top.Kind != updateFrame || top.Thunk == entering {
		return false
	}
	if entering.Name != "" && entering.Code != value.NoCode {
		return false
	}
	owner := top.Thunk
	owner.Code = value.BlackHole
	owner.Value = enteringValue
	owner.Locals = nil
	owner.Upvalues = nil
	entering.Code = value.NoCode
	entering.Value = value.ThunkValue(owner)
	entering.Forced = false
	entering.Locals = nil
	entering.Upvalues = nil
	return true
}

// squeezeUpdates is the fallback for entering a named code thunk, which keeps a
// frame of its own: anonymous frames directly beneath it become indirections to
// it and are dropped (see joinUpdate for why this direction is the weaker one).
// Named frames are left in place for the trace.
func squeezeUpdates(stack []StackFrame, entering *value.Thunk, enteringValue value.Value) []StackFrame {
	for len(stack) > 0 {
		top := stack[len(stack)-1]
		// A thunk already under evaluation on this stack would become an
		// indirection to itself; leave those alone.
		if top.Kind != updateFrame || top.Thunk == entering {
			break
		}
		if top.Thunk.Name != "" {
			break
		}
		older := top.Thunk
		older.Value = enteringValue
		older.Forced = false
		older.Code = value.NoCode
		older.Locals = nil
		older.Upvalues = nil
		stack = stack[:len(stack)-1]
	}
	return stack
}

// StackFrame is one entry of the reduction stack.
type StackFrame struct {
	Kind  StackFrameKind
	Arg   value.Value      // valid when Kind == argFrame
	Pos   source.SourcePos // valid when Kind == argFrame
	Thunk *value.Thunk     // valid when Kind == updateFrame
	Cont  *contState       // valid when Kind == runFrame
	Prim  *primArgs        // valid when Kind == primArgsFrame
}

// contState is a suspended body activation: the state runCode needs to resume
// after a strict point (a Prim or a Match instruction) had to force a value that
// was not yet in WHNF. Rather than forcing it on the Go call stack — the recursion
// that made deep evaluation overflow — runCode snapshots itself into a contState,
// pushes a runFrame, and hands the value to the single reduce loop. When that value
// reaches WHNF, reduce writes it into the recorded slot and re-enters runCode at pc,
// which re-executes the suspending instruction (now finding the slot in WHNF).
//
// pc points at the suspending instruction itself, so resumption re-runs it. operands
// and subjects are snapshots (the live buffers are scratch, reused by the forcing).
// Exactly one activation is ever running on the shared operand and subject
// buffers: all suspended ancestors hold theirs safely in their contState, and a
// structural kernel that re-enters the machine hands it the part of each buffer
// above the live entries.
type contState struct {
	pc       PC
	locals   []value.Value
	upvalues []value.Value
	operands []value.Value
	subjects []value.Value
	arg      value.Value
	noMatch  source.SourcePos

	// On resume, the forced value is written here before runCode re-executes the
	// suspending instruction: into subjects[injectIdx] for a Match, operands[injectIdx]
	// for a Prim.
	injectSubjects bool
	injectIdx      int
}

// primArgs drives the forcing of a saturated numeric builtin's arguments through the
// reduce loop (the spine-application path, where a Builtin value gathers its last
// argument). idx is the next argument to force; when all are forced the kernel runs.
type primArgs struct {
	op   value.PrimOp
	args []value.Value
	idx  int
	pos  source.SourcePos
}

func NewMachine(prog *Program) *Machine {
	m := &Machine{Prog: prog}
	// WHNF re-enters the machine through this package-level handle (show, equal,
	// the prim kernels, and the stdin streams all force values without a Machine
	// receiver). A program runs one Machine, so a single handle suffices.
	globalMachine = m
	// Install the runtime hooks the value package calls but cannot implement: forcing
	// requires running compiled code, and structural-builtin errors are located and
	// traced against the live reduction stack. The value package declares these as
	// nil function variables; nothing forces before a Machine exists.
	value.Force = WHNF
	value.RaiseBuiltinError = m.raiseBuiltinError
	return m
}

// Run initialises module environments and reduces the main body to WHNF.
func (m *Machine) Run() value.Value {
	// Create module environments so modules can refer to each other. They are
	// indexed by module index (Prog.ModuleNames position) so PushModule reaches one
	// with a direct slice index; a module that was never referenced has no name in
	// ModuleNames and so no env, but it is also never accessed.
	m.moduleEnvs = make([][]value.Value, len(m.Prog.ModuleNames))
	for i, modName := range m.Prog.ModuleNames {
		mbs := m.Prog.Modules[modName]
		env := make([]value.Value, len(mbs))
		for j, mb := range mbs {
			env[j] = value.ThunkValue(&value.Thunk{
				Code:   mb.Code,
				Locals: make([]value.Value, mb.Frame),
				Name:   mb.Name,
			})
		}
		m.moduleEnvs[i] = env
	}

	// Reduce the main body. runFrom may itself suspend (its head needs forcing);
	// reduce drives the returned stack to completion either way.
	mainLocals := make([]value.Value, m.Prog.EntryFrame)
	control, stack, _ := m.runFrom(m.Prog.Entry, mainLocals, nil, nil)
	return m.reduce(control, stack)
}

// RunSafe wraps Run with RuntimeError recovery.
func RunSafe(m *Machine) (result value.Value) {
	defer func() {
		if r := recover(); r != nil {
			if rerr, ok := r.(*source.RuntimeError); ok {
				source.ReportRuntimeError(rerr)
				os.Exit(1)
			}
			panic(r)
		}
	}()
	return m.Run()
}

// --- WHNF (the re-entrant entry point for show/equal/prims) ---

// WHNF forces a value to weak head normal form. An already-forced thunk is
// followed cheaply; anything that still needs work — an unforced thunk (code
// thunk, stdin cell, or pattern-binding indirection) or a pending application
// from a composition — is handed to the full reducer, which pushes the right
// update frames and memoises. It is the re-entrant entry point used by show,
// DeepEqual, FullNormalForm, and the primitive kernels (installed as value.Force);
// routing every force through the same reducer keeps update-frame handling and
// memoisation in one place.
func WHNF(v value.Value) value.Value {
	for {
		switch v.Tag {
		case value.ThunkTag:
			thunk := v.Thunk()
			if !thunk.Forced {
				return globalMachine.reduce(v, nil)
			}
			v = thunk.Value // forced thunks always hold a WHNF value
		case value.ApplyTag:
			return globalMachine.reduce(v, nil)
		default:
			return v
		}
	}
}

// globalMachine is set during NewMachine so WHNF can re-enter the machine.
var globalMachine *Machine

// --- the reducer ---

// reduce is the main reduction loop and the only place evaluation depth is kept.
// control is the current value in hand; stack is the explicit, heap-allocated
// reduction stack. Every strict point — forcing a thunk, applying an argument,
// forcing a builtin's operand, forcing a match subject — is expressed as a frame on
// this stack rather than a Go recursive call, so the loop forces values of arbitrary
// depth in bounded Go stack. (Structural builtins — show/eval/equal/hash — still
// recurse over a value's *structure* in Go; that is a separate, shallow-by-data path.)
func (m *Machine) reduce(control value.Value, stack []StackFrame) value.Value {
	for {
		switch control.Tag {
		case value.ThunkTag:
			thunk := control.Thunk()
			if thunk.Forced {
				control = thunk.Value // forced thunks always hold a WHNF value
				continue
			}
			if thunk.Read != nil {
				thunk.Value = thunk.Read()
				thunk.Forced = true
				control = thunk.Value
				continue
			}
			if thunk.Code >= 0 {
				// Code thunk: push an update frame to memoise, then run its body. The
				// body may run to a head (control := head) or suspend at a strict point
				// (control := the value it needs forced); either way the loop continues.
				// Entered in tail position of another thunk, it shares that thunk's
				// update frame instead of pushing its own (see joinUpdate).
				code, locals, upvalues := thunk.Code, thunk.Locals, thunk.Upvalues
				if joinUpdate(stack, thunk, control) {
					control, stack, _ = m.runFrom(code, locals, upvalues, stack)
					continue
				}
				stack = squeezeUpdates(stack, thunk, control)
				stack = append(stack, StackFrame{Kind: updateFrame, Thunk: thunk})
				blackhole(thunk)
				control, stack, _ = m.runFrom(code, locals, upvalues, stack)
				continue
			}
			if thunk.Code == value.BlackHole && thunk.Value.Tag != value.ThunkTag {
				m.raiseRuntimeError(selfDependent(thunk), source.SourcePos{}, stack)
			}
			// Graph-style indirection (NoCode): continue with the value it stands
			// for. When that is already in WHNF (a pattern variable bound to an
			// evaluated value), memoise it on the spot; this also keeps joinUpdate
			// from turning a variable that is read again into a permanent
			// indirection. Otherwise share the frame on top, or push an update frame.
			if v, ok := shallowWHNF(thunk.Value); ok {
				thunk.Value = v
				thunk.Forced = true
				control = v
				continue
			}
			if next := thunk.Value; joinUpdate(stack, thunk, control) {
				control = next
				continue
			}
			stack = squeezeUpdates(stack, thunk, control)
			stack = append(stack, StackFrame{Kind: updateFrame, Thunk: thunk})
			control = thunk.Value
			blackhole(thunk)
			continue

		case value.ApplyTag:
			// Unwind Apply nodes (only created by composition reduction).
			ap := control.Apply()
			stack = append(stack, StackFrame{Kind: argFrame, Arg: ap.Arg, Pos: ap.Pos})
			control = ap.Fn
			continue
		}

		// control is WHNF. Interact with the stack.
		if len(stack) == 0 {
			return control
		}

		frame := stack[len(stack)-1]

		switch frame.Kind {
		case updateFrame:
			// Write back the WHNF result into the thunk, and drop the environment
			// that produced it. Nothing reads Locals/Upvalues once Forced is set
			// (the check above short-circuits before the Code path), and keeping
			// them alive keeps every value the body captured alive with them —
			// for a value derived from its predecessor, that retains the whole
			// ancestry and turns an iterative program into a space leak.
			frame.Thunk.Value = control
			frame.Thunk.Forced = true
			frame.Thunk.Locals = nil
			frame.Thunk.Upvalues = nil
			stack = stack[:len(stack)-1]

		case runFrame:
			// A suspended activation whose forced value is now in hand: inject it into
			// the recorded slot and resume the body (which re-executes the instruction
			// that suspended). Resumption may run to a head or suspend again.
			stack = stack[:len(stack)-1]
			cs := frame.Cont
			if cs.injectSubjects {
				cs.subjects[cs.injectIdx] = control
			} else {
				cs.operands[cs.injectIdx] = control
			}
			control, stack, _ = m.resume(cs, stack)

		case primArgsFrame:
			// A saturated numeric builtin gathering forced operands. Store the operand
			// just forced; force the next, or run the kernel once all are in WHNF.
			pa := frame.Prim
			pa.args[pa.idx] = control
			pa.idx++
			if pa.idx < len(pa.args) {
				control = pa.args[pa.idx]
			} else {
				stack = stack[:len(stack)-1]
				control = m.finishBuiltin(pa.op, pa.args, pa.pos, stack)
			}

		case seqFrame:
			// seq's first argument is now in WHNF; its result is the second argument
			// (held in Arg), continued unforced.
			stack = stack[:len(stack)-1]
			control = frame.Arg

		case argFrame:
			// Apply control to the argument.
			switch control.Tag {
			case value.ClosureTag:
				closure := control.Closure()
				if len(closure.ArgSlots) > 0 {
					control, stack = m.applyMulti(closure, stack)
					continue
				}
				stack = stack[:len(stack)-1] // consume the argument
				// Run the closure's match+body code. The Case instruction resets the
				// subject; on match failure the match instructions jump to the next Case
				// (or NoMatch). This may run to a head or suspend at a strict point.
				locals := make([]value.Value, closure.Frame)
				control, stack, _ = m.runCode(closure.Code, locals, closure.Env, m.opstack[:0], m.substack[:0], frame.Arg, closure.NoMatch, stack)

			case value.BuiltinTag:
				b := control.Builtin()
				stack = stack[:len(stack)-1]
				newArgs := make([]value.Value, len(b.Args)+1)
				copy(newArgs, b.Args)
				newArgs[len(b.Args)] = frame.Arg
				if len(newArgs) == b.Arity {
					if b.Con != nil {
						// A constructor function, saturated: build the value.
						control = value.MakeCon(b.Con, newArgs)
					} else if b.Prim == value.PrimSeq {
						// seq a b: force a to WHNF (continue with it as control), then
						// resume with b via a seqFrame. seq must not force b.
						stack = append(stack, StackFrame{Kind: seqFrame, Arg: newArgs[1]})
						control = newArgs[0]
					} else {
						// Saturated: force every argument to WHNF through the loop via a
						// primArgsFrame, then run the kernel (finishBuiltin). Forcing the
						// arguments here — rather than letting a structural kernel force them
						// inline through Go-recursive WHNF — is what keeps a deep argument
						// chain (e.g. iterated hash) off the Go stack.
						stack = append(stack, StackFrame{Kind: primArgsFrame, Prim: &primArgs{op: b.Prim, args: newArgs, pos: frame.Pos}})
						control = newArgs[0]
					}
				} else {
					// Partial application: return a new Builtin with one more arg.
					control = value.BuiltinValue(&value.Builtin{
						Prim:  b.Prim,
						Arity: b.Arity,
						Args:  newArgs,
						Name:  b.Name,
						Con:   b.Con,
					})
				}

			case value.CompositionTag:
				// (first *> second) arg → first (second arg). The inner application
				// is wrapped in an indirection thunk, so it is memoised and can share
				// an update frame like any other thunk. A bare Apply node would be
				// neither: in `filter p *> headSafe`, the match in headSafe suspended
				// on it would keep it — and through its argument, every cell filter
				// has scanned — alive until filter returns.
				comp := control.Composition()
				inner := value.ApplyValue(comp.Second, frame.Arg, frame.Pos)
				stack[len(stack)-1] = StackFrame{
					Kind: argFrame,
					Arg:  value.ThunkValue(&value.Thunk{Code: value.NoCode, Value: inner}),
					Pos:  frame.Pos,
				}
				control = comp.First

			default:
				m.raiseRuntimeError(
					"cannot apply "+value.StringifyValue(control)+", it is not a function",
					frame.Pos, stack)
			}
		}
	}
}

// blackhole marks a thunk whose update frame has just been pushed as under
// evaluation, and lets go of what it was computed from: its environment, or the
// value an indirection stood for. While the frame is live, nothing reads them —
// re-entering the thunk means its value depends on itself — and holding them
// would keep alive everything the computation has since moved past: in
// `filter p *> head`, the composition's inner application `filter p l` would
// keep every cell of l that filter has scanned while it loops in tail calls.
// Its Value (the number 0) is never read: a BlackHole whose Value is not a
// thunk is one of these (joinUpdate's point at the thunk computing them).
func blackhole(t *value.Thunk) {
	t.Code = value.BlackHole
	t.Value = value.Value{}
	t.Locals = nil
	t.Upvalues = nil
}

// selfDependent is the error for re-entering a thunk under evaluation.
func selfDependent(t *value.Thunk) string {
	if t.Name != "" {
		return "the value of " + t.Name + " depends on itself"
	}
	return "a value depends on itself"
}

// skipIndirections follows v through forced thunks and unforced indirection
// thunks (NoCode) to the first value that is neither: a WHNF value, a code thunk,
// a stdin cell, or a BlackHole. Every thunk on the way stands for the same value
// as the one it leads to, so binding to the end of the path instead of its start
// changes nothing but the length of the path.
func skipIndirections(v value.Value) value.Value {
	for v.Tag == value.ThunkTag {
		t := v.Thunk()
		if !t.Forced && (t.Code != value.NoCode || t.Read != nil) {
			break
		}
		v = t.Value
	}
	return v
}

// shallowWHNF returns v in WHNF if that needs no reduction — v is already a
// constructor/number/function, or a chain of already-forced thunks — reporting ok.
// It reports ok == false for anything that needs the reducer (an unforced code or
// stdin thunk, or a pending application); the caller then suspends and lets the
// reduce loop force it. This is the fast, allocation-free path that keeps matching
// an already-evaluated value off the suspension machinery.
func shallowWHNF(v value.Value) (value.Value, bool) {
	for {
		switch v.Tag {
		case value.ThunkTag:
			t := v.Thunk()
			if t.Forced {
				v = t.Value
				continue
			}
			return v, false
		case value.ApplyTag:
			return v, false
		default:
			return v, true
		}
	}
}

// isStructural reports whether a primitive forces its own arguments (and may recurse
// over their structure) rather than expecting the machine to force them first.
func isStructural(op value.PrimOp) bool {
	switch op {
	case value.PrimEqual, value.PrimEval, value.PrimPeek, value.PrimShow,
		value.PrimWrite, value.PrimBwrite, value.PrimString, value.PrimHash, value.PrimUnreachable, value.PrimAbort:
		return true
	}
	return false
}

// finishBuiltin runs a saturated builtin once every argument is in WHNF. A structural
// builtin's kernel may still walk its arguments' structure (and re-enter the reducer
// for deeper sub-values), but its top-level arguments are already forced, so a deep
// argument *chain* was reduced on the explicit stack rather than the Go stack. A
// numeric builtin first checks every argument is a number, naming the operation on
// failure, then evaluates the kernel.
func (m *Machine) finishBuiltin(op value.PrimOp, args []value.Value, pos source.SourcePos, stack []StackFrame) value.Value {
	if isStructural(op) {
		// A structural kernel may force deeper structure, which may run another
		// builtin (unreachable's message may call equal); that one must not leave its
		// location behind for this one's errors, so it is restored on return.
		savedPos, savedStack := m.builtinPos, m.builtinStack
		m.builtinPos = pos
		m.builtinStack = stack
		result := value.EvalStructuralBuiltin(op, args)
		m.builtinPos, m.builtinStack = savedPos, savedStack
		return result
	}
	return m.numericPrim(op, args, pos, stack)
}

// numericPrim runs an arithmetic or comparison kernel on operands already in
// WHNF. It never re-enters the machine, so args may alias the operand buffer.
func (m *Machine) numericPrim(op value.PrimOp, args []value.Value, pos source.SourcePos, stack []StackFrame) value.Value {
	for i := range args {
		if args[i].Tag != value.NumberTag {
			m.raiseRuntimeError("argument to "+value.PrimNames[op]+" is not a number", pos, stack)
		}
	}
	return value.EvalPrim(op, args)
}

// suspend records a body activation that must wait for a value to be forced.
// The live operand buffer is scratch, reused by the forcing, so it is copied
// into a slice the contState owns. contStates and their operand slices are
// recycled (see resume).
func (m *Machine) suspend(pc PC, locals, upvalues, operands, subjects []value.Value, arg value.Value, noMatch source.SourcePos, injectSubjects bool, injectIdx int) *contState {
	var cs *contState
	if n := len(m.freeConts); n > 0 {
		cs = m.freeConts[n-1]
		m.freeConts = m.freeConts[:n-1]
	} else {
		cs = &contState{}
	}
	cs.pc, cs.locals, cs.upvalues, cs.arg, cs.noMatch = pc, locals, upvalues, arg, noMatch
	cs.operands = append(cs.operands[:0], operands...)
	cs.subjects = append(cs.subjects[:0], subjects...)
	cs.injectSubjects, cs.injectIdx = injectSubjects, injectIdx
	return cs
}

// --- runCode: body execution (build + match), suspendable at strict points ---

// runFrom starts a fresh thunk body. A thunk body never matches, so it has no
// subject stack, argument, or no-match span.
func (m *Machine) runFrom(pc PC, locals, upvalues []value.Value, stack []StackFrame) (value.Value, []StackFrame, bool) {
	return m.runCode(pc, locals, upvalues, m.opstack[:0], m.substack[:0], value.Value{}, source.SourcePos{}, stack)
}

// resume continues a suspended activation: it restores the snapshot operands into the
// shared scratch buffer (free at this point — no other activation is running) and
// re-enters runCode at the suspending instruction, whose strict slot is now in WHNF.
//
// Once its fields are read, the contState is released for reuse: it was popped
// with its runFrame, and nothing else refers to it. Its references are cleared
// so that a free contState keeps nothing alive.
func (m *Machine) resume(cs *contState, stack []StackFrame) (value.Value, []StackFrame, bool) {
	operands := append(m.opstack[:0], cs.operands...)
	subjects := append(m.substack[:0], cs.subjects...)
	pc, locals, upvalues, arg, noMatch := cs.pc, cs.locals, cs.upvalues, cs.arg, cs.noMatch
	clear(cs.operands)
	clear(cs.subjects)
	cs.locals, cs.upvalues, cs.arg = nil, nil, value.Value{}
	m.freeConts = append(m.freeConts, cs)
	return m.runCode(pc, locals, upvalues, operands, subjects, arg, noMatch, stack)
}

// runCode executes a contiguous body span — the match instructions of a closure case
// (if any), then its build instructions — over the given frames and operand buffer.
// It returns one of:
//   - (head, stack, false): the body reached Enter; head is its head value.
//   - (toForce, stack, true): the body hit a strict point and suspended; it pushed a
//     runFrame and returns the value the reduce loop must force. On resume the forced
//     value is in the recorded slot and execution re-runs the suspending instruction.
//
// Building never forces; only the Prim and Match instructions do, and they do so by
// suspending rather than calling the reducer recursively.
func (m *Machine) runCode(pc PC, locals, upvalues, operands, subjects []value.Value, arg value.Value, noMatch source.SourcePos, stack []StackFrame) (value.Value, []StackFrame, bool) {
	for {
		in := m.Prog.Code[pc]
		pc++

		switch in.Op {
		// --- Match instructions ---
		case Case:
			// Reset the subject stack to just the closure's argument.
			subjects = subjects[:0]
			subjects = append(subjects, arg)

		case MatchNumber:
			n := len(subjects)
			subject := subjects[n-1]
			fv, ok := shallowWHNF(subject)
			if !ok {
				cs := m.suspend(pc-1, locals, upvalues, operands, subjects, arg, noMatch, true, n-1)
				stack = append(stack, StackFrame{Kind: runFrame, Cont: cs})
				return subject, stack, true
			}
			subjects = subjects[:n-1]
			if fv.Tag != value.NumberTag || fv.Num != m.Prog.Consts[in.A].Num {
				pc = PC(in.B) // jump to fail target
			}

		// The four constructor tests share their prologue (force the subject,
		// suspending if it needs reduction) but are separate cases: the match
		// opcodes are the machine's hottest path after application.
		case MatchCons:
			n := len(subjects)
			subject := subjects[n-1]
			fv, ok := shallowWHNF(subject)
			if !ok {
				cs := m.suspend(pc-1, locals, upvalues, operands, subjects, arg, noMatch, true, n-1)
				stack = append(stack, StackFrame{Kind: runFrame, Cont: cs})
				return subject, stack, true
			}
			subjects = subjects[:n-1]
			if c, ok := fv.Ref.(*value.Cons); ok && fv.Tag == value.ConsTag {
				subjects = append(subjects, c.Tail, c.Head) // Head on top: matched first
			} else {
				pc = PC(in.B)
			}

		case MatchEmpty:
			n := len(subjects)
			subject := subjects[n-1]
			fv, ok := shallowWHNF(subject)
			if !ok {
				cs := m.suspend(pc-1, locals, upvalues, operands, subjects, arg, noMatch, true, n-1)
				stack = append(stack, StackFrame{Kind: runFrame, Cont: cs})
				return subject, stack, true
			}
			subjects = subjects[:n-1]
			if t, ok := fv.Ref.(*value.Tuple); !ok || fv.Tag != value.TupleTag || len(t.Fields) != 0 {
				pc = PC(in.B)
			}

		case MatchTuple:
			n := len(subjects)
			subject := subjects[n-1]
			fv, ok := shallowWHNF(subject)
			if !ok {
				cs := m.suspend(pc-1, locals, upvalues, operands, subjects, arg, noMatch, true, n-1)
				stack = append(stack, StackFrame{Kind: runFrame, Cont: cs})
				return subject, stack, true
			}
			subjects = subjects[:n-1]
			if t, ok := fv.Ref.(*value.Tuple); ok && fv.Tag == value.TupleTag && len(t.Fields) == int(in.A) {
				for j := len(t.Fields) - 1; j >= 0; j-- {
					subjects = append(subjects, t.Fields[j])
				}
			} else {
				pc = PC(in.B)
			}

		case MatchCon:
			n := len(subjects)
			subject := subjects[n-1]
			fv, ok := shallowWHNF(subject)
			if !ok {
				cs := m.suspend(pc-1, locals, upvalues, operands, subjects, arg, noMatch, true, n-1)
				stack = append(stack, StackFrame{Kind: runFrame, Cont: cs})
				return subject, stack, true
			}
			subjects = subjects[:n-1]
			if c, ok := fv.Ref.(*value.Con); ok && fv.Tag == value.ConTag && c.Info == m.Prog.Cons[in.A] {
				for j := len(c.Fields) - 1; j >= 0; j-- {
					subjects = append(subjects, c.Fields[j])
				}
			} else {
				pc = PC(in.B)
			}

		case Skip:
			subjects = subjects[:len(subjects)-1]

		case BindAs:
			// Like Bind, but the subject stays for the inner pattern to match.
			locals[in.A] = skipIndirections(subjects[len(subjects)-1])

		case Bind:
			// The subject is stored as it is: no indirection, no name. One that is
			// itself an unforced indirection — typically a parameter passed on
			// unchanged, like acc and f in foldr's `f h (foldr f acc t)` — is
			// bound to what it stands for, so no chain of indirections back to the
			// first call's argument builds up.
			n := len(subjects)
			locals[in.A] = skipIndirections(subjects[n-1])
			subjects = subjects[:n-1]

		case NoMatch:
			msg := "unhandled case: " + value.StringifyValue(arg)
			if owner := m.Prog.Closures[in.A].Owner; owner != "" {
				msg = owner + ": " + msg
			}
			m.raiseRuntimeError(msg, noMatch, stack)

		case Subject:
			arg = operands[len(operands)-1]
			operands = operands[:len(operands)-1]

		case NoMatchAt:
			msg := "unhandled case: " + value.StringifyValue(arg)
			if in.B >= 0 {
				msg = m.Prog.Names[in.B] + ": " + msg
			}
			m.raiseRuntimeError(msg, m.Prog.Posns[in.A], stack)

		// --- Build instructions ---
		case PushConst:
			operands = append(operands, m.Prog.Consts[in.A])

		case PushLocal:
			operands = append(operands, locals[in.A])

		case PushUpvalue:
			operands = append(operands, upvalues[in.A])

		case PushModule:
			operands = append(operands, m.moduleEnvs[in.A][in.B])

		case PushStdin:
			operands = append(operands, value.StdinCodePoints())

		case PushBstdin:
			operands = append(operands, value.StdinBytes())

		case MakeCons:
			n := len(operands)
			operands[n-2] = value.ConsValue(operands[n-2], operands[n-1])
			operands = operands[:n-1]

		case MakeTuple:
			n := len(operands)
			k := int(in.A)
			t := value.NewTuple(k)
			copy(t.Fields, operands[n-k:])
			operands = append(operands[:n-k], value.TupleValue(t))

		case MakeCon:
			info := m.Prog.Cons[in.A]
			n := len(operands)
			k := info.Arity
			fields := make([]value.Value, k)
			copy(fields, operands[n-k:])
			operands = append(operands[:n-k], value.ConValue(&value.Con{Info: info, Fields: fields}))

		case MakeCompose:
			n := len(operands)
			operands[n-2] = value.Value{Tag: value.CompositionTag, Ref: &value.Composition{
				First: operands[n-2], Second: operands[n-1],
			}}
			operands = operands[:n-1]

		case MakeClosure:
			tmpl := &m.Prog.Closures[in.A]
			env := m.captureEnv(tmpl.Capture, locals, upvalues)
			operands = append(operands, value.ClosureValue(&value.Closure{
				Code:     tmpl.Code,
				Env:      env,
				Frame:    tmpl.Frame,
				NoMatch:  tmpl.NoMatch,
				ArgSlots: tmpl.ArgSlots,
			}))

		case MakeThunk:
			tmpl := &m.Prog.Thunks[in.A]
			name := ""
			if tmpl.Name >= 0 {
				name = m.Prog.Names[tmpl.Name]
			}
			operands = append(operands, value.ThunkValue(&value.Thunk{
				Code:     tmpl.Code,
				Locals:   locals,
				Upvalues: upvalues,
				Name:     name,
			}))

		case StoreLet:
			tmpl := &m.Prog.Thunks[in.B]
			name := ""
			if tmpl.Name >= 0 {
				name = m.Prog.Names[tmpl.Name]
			}
			locals[in.A] = value.ThunkValue(&value.Thunk{
				Code:     tmpl.Code,
				Locals:   locals,
				Upvalues: upvalues,
				Name:     name,
			})

		case PushArg:
			n := len(operands)
			stack = append(stack, StackFrame{
				Kind: argFrame,
				Arg:  operands[n-1],
				Pos:  m.Prog.Posns[in.A],
			})
			operands = operands[:n-1]

		case Prim:
			op := value.PrimOp(in.A)
			arity := value.PrimArity[op]
			base := len(operands) - arity
			if op == value.PrimSeq {
				// seq a b: force only a (operands[base]); the result is b, unforced.
				a := operands[base]
				if fv, ok := shallowWHNF(a); ok {
					operands[base] = fv
				} else {
					cs := m.suspend(pc-1, locals, upvalues, operands, subjects, arg, noMatch, false, base)
					stack = append(stack, StackFrame{Kind: runFrame, Cont: cs})
					return a, stack, true
				}
				b := operands[base+1]
				operands = operands[:base]
				operands = append(operands, b)
				break
			}
			// Force each operand to WHNF, suspending on any that needs reduction.
			// Re-execution resumes here with that operand forced in place, so the scan
			// advances rather than repeating work. Forcing the operands here — for
			// structural builtins too — keeps a deep argument chain off the Go stack;
			// the kernel then runs in finishBuiltin with its top-level arguments in WHNF.
			for j := base; j < len(operands); j++ {
				fv, ok := shallowWHNF(operands[j])
				if !ok {
					cs := m.suspend(pc-1, locals, upvalues, operands, subjects, arg, noMatch, false, j)
					stack = append(stack, StackFrame{Kind: runFrame, Cont: cs})
					return operands[j], stack, true
				}
				operands[j] = fv
			}
			if !isStructural(op) {
				r := m.numericPrim(op, operands[base:], m.Prog.Posns[in.B], stack)
				operands = append(operands[:base], r)
				break
			}
			// Copy the (now forced) arguments out and pop them before running a
			// structural kernel: it may re-enter the reducer, which reuses the
			// shared operand buffer this slice aliases.
			args := make([]value.Value, arity)
			copy(args, operands[base:])
			operands = operands[:base]
			// The operands below base are live (an enclosing call computing its
			// operands in place): the kernel's re-entries get the buffer above
			// them.
			saved, savedSubjects := m.opstack, m.substack
			m.opstack, m.substack = operands[base:base], subjects[len(subjects):len(subjects)]
			result := m.finishBuiltin(op, args, m.Prog.Posns[in.B], stack)
			m.opstack, m.substack = saved, savedSubjects
			operands = append(operands, result)

		case Eval:
			// Suspend this activation, resuming after Eval with the value in a
			// fresh operand slot, then run the thunk body in its place: same
			// frames, empty operand buffer. Its head is reduced by the caller
			// (the reduce loop) down to the runFrame pushed here.
			operands = append(operands, value.Value{})
			cs := m.suspend(pc, locals, upvalues, operands, subjects, arg, noMatch, false, len(operands)-1)
			stack = append(stack, StackFrame{Kind: runFrame, Cont: cs})
			pc = m.Prog.Thunks[in.A].Code
			operands = operands[:0]
			subjects = subjects[:0]
			arg, noMatch = value.Value{}, source.SourcePos{}

		case Enter:
			head := operands[len(operands)-1]
			m.opstack = operands[:0] // keep the backing arrays
			m.substack = subjects[:0]
			return head, stack, false

		default:
			panic(fmt.Sprintf("machine: unexpected opcode %d in runCode", in.Op))
		}
	}
}

// applyMulti applies a closure of several parameters to the arguments on top
// of the stack (the first on top): it runs if they are all there, otherwise it
// returns the partial application that carries them.
func (m *Machine) applyMulti(closure *value.Closure, stack []StackFrame) (value.Value, []StackFrame) {
	need := len(closure.ArgSlots) + 1 - len(closure.Args)
	avail := 0
	for avail < need && avail < len(stack) && stack[len(stack)-1-avail].Kind == argFrame {
		avail++
	}
	if avail < need {
		pap := *closure
		pap.Args = make([]value.Value, len(closure.Args), len(closure.Args)+avail)
		copy(pap.Args, closure.Args)
		for i := 0; i < avail; i++ {
			pap.Args = append(pap.Args, stack[len(stack)-1-i].Arg)
		}
		return value.ClosureValue(&pap), stack[:len(stack)-avail]
	}
	locals := make([]value.Value, closure.Frame)
	k := 0
	for _, a := range closure.Args {
		if s := closure.ArgSlots[k]; s >= 0 {
			locals[s] = a
		}
		k++
	}
	top := len(stack) - 1
	for ; k < len(closure.ArgSlots); k++ {
		if s := closure.ArgSlots[k]; s >= 0 {
			locals[s] = stack[top].Arg
		}
		top--
	}
	last := stack[top].Arg
	stack = stack[:top]
	control, stack, _ := m.runCode(closure.Code, locals, closure.Env, m.opstack[:0], m.substack[:0], last, closure.NoMatch, stack)
	return control, stack
}

// --- helpers ---

func (m *Machine) captureEnv(captures []Capture, locals, upvalues []value.Value) []value.Value {
	if len(captures) == 0 {
		return nil
	}
	env := make([]value.Value, len(captures))
	for i, cap := range captures {
		if cap.FromUpvalue {
			env[i] = upvalues[cap.Slot]
		} else {
			env[i] = locals[cap.Slot]
		}
	}
	return env
}

// raiseRuntimeError panics with a RuntimeError carrying the reduction trace.
func (m *Machine) raiseRuntimeError(message string, pos source.SourcePos, stack []StackFrame) {
	// Walk the stack from the outermost frame inward, collecting the names of the
	// bindings being forced — this is the reduction-trace skeleton.
	var trace []string
	for i := 0; i < len(stack); i++ {
		if stack[i].Kind == updateFrame && stack[i].Thunk.Name != "" {
			trace = append(trace, stack[i].Thunk.Name)
		}
	}
	panic(&source.RuntimeError{
		Message: message,
		Pos:     pos,
		HasPos:  pos.File != nil,
		Trace:   trace,
	})
}

// raiseBuiltinError reports an error from inside a structural builtin, locating it
// at the builtin's application span and tracing it through the reduction stack
// active when the builtin was entered. It is installed as value.RaiseBuiltinError.
func (m *Machine) raiseBuiltinError(message string) {
	m.raiseRuntimeError(message, m.builtinPos, m.builtinStack)
}
