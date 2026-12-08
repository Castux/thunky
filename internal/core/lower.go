package core

import (
	"fmt"

	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
	"github.com/Castux/thunky/v2/internal/value"
)

// lower.go translates the resolved AST into the Core IR (core.go). It is where
// laziness becomes explicit: every position that must stay unevaluated until
// demanded — a function argument, a data field, a let/module binding — becomes a
// Thunk, and every other position is built directly. Three lowering modes
// split demanded from lazy positions:
//
//   - lowerTail(e): e's value is demanded now. An application flattens its spine
//     (no intermediate node); a let stores its bindings then continues in tail
//     position; everything else is a value.
//   - lowerArg(e): e is an argument or a data field, so it must stay lazy. Anything
//     that could force when entered (an application, a pipe, a let) becomes a
//     thunk; atoms and pure constructors are built directly.
//   - lowerValue(e): builds a value (literal, constructor, name, closure,
//     composition). Its compound parts are lowered with lowerArg so they stay lazy.
//
// Name resolution facts come from resolve.go; this pass turns each use into an
// addressing mode (local slot, upvalue slot, or module slot) and assigns frame
// slots for pattern bindings and lets.

type Lowerer struct {
	res      *syntax.Resolution
	locals   map[syntax.Node]localDef // defining Node → its frame and slot
	modSlots map[*syntax.Binding]int  // module public binding → its environment slot
	current  *FrameBuilder
	conInfos map[*syntax.Ctor]*value.ConInfo
	owner    string // the innermost named binding being lowered
	strict   *strictness

	inlinable   map[*syntax.Binding]bool      // see inline.go
	subst       map[*syntax.Name]substitution // inlined parameters standing for arguments
	inlineDepth int
}

type localDef struct {
	frame *FrameBuilder
	slot  int
}

// FrameBuilder tracks slot allocation for one activation (the program body, a
// module binding, or a lambda) and the upvalues a nested lambda captures from it.
// freeNames and slotNames are debug-only; they are never read by the machine.
type FrameBuilder struct {
	parent    *FrameBuilder
	node      syntax.Node
	size      int
	free      []Addr   // captured free variables, in the parent's addressing
	freeNames []string // name of each entry in free, parallel
	slotNames []string // name of each local slot, indexed by slot number
}

func (fb *FrameBuilder) setSlotName(slot int, name string) {
	for len(fb.slotNames) <= slot {
		fb.slotNames = append(fb.slotNames, "")
	}
	fb.slotNames[slot] = name
}

// nameForAddr returns the debug name of a variable reached via addr in this frame.
func (fb *FrameBuilder) nameForAddr(addr Addr) string {
	switch addr.Kind {
	case AddrLocal:
		if addr.Slot < len(fb.slotNames) {
			return fb.slotNames[addr.Slot]
		}
	case AddrUpvalue:
		if addr.Slot < len(fb.freeNames) {
			return fb.freeNames[addr.Slot]
		}
	}
	return ""
}

func (fb *FrameBuilder) allocate() int {
	s := fb.size
	fb.size++
	return s
}

// resolveUpvalue returns how the current frame reaches a variable defined at
// (defFrame, defSlot). If it is this frame's own slot, that is a local; otherwise
// it is threaded down as an upvalue through every intervening frame's capture list.
func (fb *FrameBuilder) resolveUpvalue(defFrame *FrameBuilder, defSlot int) Addr {
	if fb == defFrame {
		return Addr{Kind: AddrLocal, Slot: defSlot}
	}

	parentAddr := fb.parent.resolveUpvalue(defFrame, defSlot)

	for i, freeAddr := range fb.free {
		if freeAddr == parentAddr {
			return Addr{Kind: AddrUpvalue, Slot: i}
		}
	}

	slot := len(fb.free)
	fb.free = append(fb.free, parentAddr)
	fb.freeNames = append(fb.freeNames, fb.parent.nameForAddr(parentAddr))
	return Addr{Kind: AddrUpvalue, Slot: slot}
}

// Lower produces the Core for the program body (wrapped in a memoising thunk that
// carries the body's frame size) and for every module's public bindings.
func Lower(program *syntax.Program, modules map[string]*syntax.Module, res *syntax.Resolution) (Expr, map[string][]Bind) {
	l := &Lowerer{
		res:      res,
		locals:   make(map[syntax.Node]localDef),
		modSlots: make(map[*syntax.Binding]int),
		conInfos: make(map[*syntax.Ctor]*value.ConInfo),
		strict:   analyzeStrictness(program, modules, res),

		inlinable: findInlinable(modules, res),
		subst:     make(map[*syntax.Name]substitution),
	}

	// Only module bindings reachable from the program body are compiled. The rest
	// are dead code: laziness means an unreferenced binding never runs, and the
	// resolver has already checked every module independently, so dropping them
	// changes nothing observable — it only spares them a compiled span and a startup
	// thunk. Module binding slots are needed before any body is lowered, since
	// modules (and the program) may reference each other in any order; they are
	// assigned densely over the surviving bindings, per module in declaration order,
	// so the module environment a slot indexes stays gap-free.
	reachable := reachableModuleBindings(program, res)
	for _, mod := range modules {
		slot := 0
		for _, pb := range mod.AllBindings() {
			if reachable[pb] {
				l.modSlots[pb] = slot
				slot++
			}
		}
	}

	modBinds := make(map[string][]Bind)
	for modName, mod := range modules {
		var binds []Bind
		for _, pb := range mod.AllBindings() {
			if !reachable[pb] {
				continue
			}
			fb := &FrameBuilder{node: mod}
			l.current = fb
			l.owner = pb.Name.Value
			body := l.lowerTail(pb.Expression)
			binds = append(binds, Bind{
				Slot: l.modSlots[pb],
				Name: pb.Name.Value,
				Body: Thunk{Body: body, Frame: fb.size, Name: pb.Name.Value, Pos: syntax.NodePos(pb.Expression)},
			})
		}
		modBinds[modName] = binds
	}

	fb := &FrameBuilder{node: program}
	l.current = fb
	mainBody := l.lowerTail(program.Body)
	// The program body has no binding name, so it never appears in a trace and its
	// thunk is left anonymous.
	mainThunk := Thunk{Body: mainBody, Frame: fb.size, Name: ""}

	return mainThunk, modBinds
}

// reachableModuleBindings computes the set of module public bindings transitively
// referenced from the program body: a binding is live if the body uses it, or a
// live binding's right-hand side uses it. It reads the resolver's facts — a plain
// name resolving to a module binding, or any qualified name — so it needs no extra
// analysis, just a worklist closure over the "references" relation.
func reachableModuleBindings(program *syntax.Program, res *syntax.Resolution) map[*syntax.Binding]bool {
	reachable := make(map[*syntax.Binding]bool)
	var worklist []*syntax.Binding

	collectRefs := func(expr syntax.Expression) {
		syntax.Traverse(expr, func(n syntax.Node) {
			switch x := n.(type) {
			case *syntax.Name:
				if fact, ok := res.Uses[x]; ok && fact.Kind == syntax.ResolveModule {
					worklist = append(worklist, fact.Def.(*syntax.Binding))
				}
			case *syntax.QualifiedName:
				if b, ok := res.Quals[x]; ok {
					worklist = append(worklist, b)
				}
			}
		}, nil)
	}

	collectRefs(program.Body)
	for len(worklist) > 0 {
		b := worklist[len(worklist)-1]
		worklist = worklist[:len(worklist)-1]
		if reachable[b] {
			continue
		}
		reachable[b] = true
		collectRefs(b.Expression)
	}
	return reachable
}

// lowerTail lowers an expression in demanded position.
func (l *Lowerer) lowerTail(expr syntax.Expression) Expr {
	expr = unannotate(expr)
	if s, ok := l.substituted(expr); ok {
		return l.asCaller(s.owner, func() Expr { return l.lowerTail(s.expr) })
	}
	switch e := expr.(type) {
	case *syntax.Operation:
		switch e.Operator {
		case "":
			return l.lowerApp(e)
		case ">", "<":
			return l.lowerPipe(e.Operator, e.Operands, syntax.NodePos(e))
		default: // "*>", "<*": a composition is a value
			return l.lowerValue(e)
		}
	case *syntax.Let:
		return l.lowerLet(e)
	default:
		return l.lowerValue(expr)
	}
}

// lowerArg lowers an expression in a lazy position (argument or data field).
func (l *Lowerer) lowerArg(expr syntax.Expression) Expr {
	expr = unannotate(expr)
	if s, ok := l.substituted(expr); ok {
		return l.asCaller(s.owner, func() Expr { return l.lowerArg(s.expr) })
	}
	switch e := expr.(type) {
	case *syntax.Operation:
		if _, ok := l.saturatedCtor(e); ok {
			// Building a constructor never forces: build it directly.
			return l.lowerApp(e)
		}
		switch e.Operator {
		case "", ">", "<": // an application/pipe may force when entered → defer it
			return Thunk{Body: l.lowerTail(e), Pos: syntax.NodePos(e)}
		default: // a composition only builds a value → build it directly
			return l.lowerValue(e)
		}
	case *syntax.Let:
		return Thunk{Body: l.lowerTail(e), Pos: syntax.NodePos(e)}
	default:
		return l.lowerValue(expr)
	}
}

// lowerValue builds a value: a literal, a constructor, a name, a closure, or a
// composition. Compound parts are lowered with lowerArg so they stay lazy.
func (l *Lowerer) lowerValue(expr syntax.Expression) Expr {
	expr = unannotate(expr)
	switch e := expr.(type) {
	case *syntax.NumberLiteral:
		return Num{Val: e.Value}

	case *syntax.StringLiteral:
		// Decoded once into a shared immutable cons list of code points.
		return Const{Val: value.FoldStringValue(e.Value)}

	case *syntax.TupleExpr:
		var fields []Expr
		for _, sub := range e.SubExpressions {
			fields = append(fields, l.lowerArg(sub))
		}
		return Tuple{Fields: fields}

	case *syntax.List:
		// Sugar for the builtin List and Empty.
		current := l.nullary(l.res.ListEmpty)
		for i := len(e.SubExpressions) - 1; i >= 0; i-- {
			current = l.construct(l.res.ListCons, []Expr{l.lowerArg(e.SubExpressions[i]), current})
		}
		return current

	case *syntax.ConRef:
		ctor := l.res.Cons[e]
		if len(ctor.Fields) == 0 {
			return l.nullary(ctor)
		}
		info := l.conInfo(ctor)
		return Const{Val: value.BuiltinValue(&value.Builtin{Con: info, Arity: info.Arity, Name: info.Name})}

	case *syntax.Name:
		return l.lowerName(e)

	case *syntax.QualifiedName:
		if n, ok := l.res.BuiltinQuals[e]; ok {
			return l.lowerName(n)
		}
		binding := l.res.Quals[e]
		return Var{Addr: Addr{Kind: AddrModule, Module: e.Module, Slot: l.modSlots[binding]}}

	case *syntax.Lambda:
		return l.lowerLambda(e)

	case *syntax.Operation:
		// Only compositions reach here; application and pipe are handled by callers.
		return l.lowerCompose(e)
	}

	panic(fmt.Sprintf("lowerValue: unexpected expression %T", expr))
}

// lowerApp flattens an application spine `f a1 … an` in tail position.
// When the head is a builtin name applied to exactly its arity of arguments,
// it emits Prim directly — no Builtin value is built, no spine saturation in
// the reducer. lowerArg still wraps any forcing sub-expression in a thunk;
// the machine forces those when executing the Prim opcode.
func (l *Lowerer) lowerApp(op *syntax.Operation) Expr {
	pos := syntax.NodePos(op)

	if ctor, ok := l.saturatedCtor(op); ok {
		var fields []Expr
		for _, arg := range op.Operands[1:] {
			fields = append(fields, l.lowerArg(arg))
		}
		return l.construct(ctor, fields)
	}

	if name, ok := op.Operands[0].(*syntax.Name); ok {
		if fact := l.res.Uses[name]; fact.Kind == syntax.ResolveBuiltin {
			if b := value.InitialBuiltins[name.Value]; b != nil && len(op.Operands)-1 == b.Arity {
				args := make([]Expr, b.Arity)
				for k := range args {
					args[k] = l.lowerArg(op.Operands[k+1])
				}
				return Prim{Op: b.Prim, Args: args, Pos: pos}
			}
		}
	}

	if lam, ok := unannotate(op.Operands[0]).(*syntax.Lambda); ok && len(op.Operands) == 2 {
		return l.lowerMatch(lam, l.lowerArg(op.Operands[1]))
	}

	// A head that is a substituted parameter (flip's f) is replaced by what it
	// stands for, so that the call can still saturate a builtin, be inlined or
	// match on the spot.
	if s, ok := l.substituted(unannotate(op.Operands[0])); ok {
		h := unannotate(s.expr)
		var operands []syntax.Expression
		if inner, ok := h.(*syntax.Operation); ok && inner.Operator == "" {
			operands = append(append(operands, inner.Operands...), op.Operands[1:]...)
		} else if _, ok := h.(*syntax.Operation); !ok {
			operands = append([]syntax.Expression{h}, op.Operands[1:]...)
		}
		if operands != nil {
			return l.lowerApp(&syntax.Operation{Operator: "", Operands: operands, Start: op.Start, End: op.End})
		}
	}

	if e, ok := l.tryInline(op.Operands[0], op.Operands[1:], pos); ok {
		return e
	}

	head := l.lowerTail(op.Operands[0])
	var args []Expr
	for k := 1; k < len(op.Operands); k++ {
		args = append(args, l.lowerArg(op.Operands[k]))
	}
	l.markStrict(op.Operands[0], args)
	return App{Head: head, Args: args, Pos: pos}
}

// markStrict marks the arguments of a call to head that the callee certainly
// forces (see strict.go), so that the compiler may evaluate them in place.
func (l *Lowerer) markStrict(head syntax.Expression, args []Expr) {
	for i, ok := range l.strict.strictArgs(head, len(args)) {
		if t, isThunk := args[i].(Thunk); ok && isThunk {
			t.Strict = true
			args[i] = t
		}
	}
}

// lowerPipe lowers `>` / `<` chains to nested single-argument applications:
// `a > b > c` is `c (b a)` and `a < b < c` is `a (b c)`. The folded remainder is
// carried in a lazy thunk; the same whole-chain position is threaded through every
// level so error locations line up.
func (l *Lowerer) lowerPipe(operator string, operands []syntax.Expression, pos source.SourcePos) Expr {
	if len(operands) == 1 {
		return l.lowerTail(operands[0])
	}

	var head syntax.Expression
	var rest []syntax.Expression
	if operator == ">" {
		head, rest = operands[len(operands)-1], operands[:len(operands)-1]
	} else { // "<"
		head, rest = operands[0], operands[1:]
	}

	// A head that is a substituted parameter is replaced by what it stands for.
	if s, ok := l.substituted(unannotate(head)); ok {
		ops := append([]syntax.Expression(nil), operands...)
		if operator == ">" {
			ops[len(ops)-1] = s.expr
		} else {
			ops[0] = s.expr
		}
		return l.lowerPipe(operator, ops, pos)
	}

	// `x > f a` with f inlinable: inline `f a x`.
	var callee syntax.Expression
	var given []syntax.Expression
	switch h := unannotate(head).(type) {
	case *syntax.Name, *syntax.QualifiedName:
		callee = h
	case *syntax.Operation:
		if h.Operator == "" {
			callee, given = h.Operands[0], h.Operands[1:]
		}
	}
	if callee != nil {
		if b, _ := l.inlinee(callee); b != nil {
			piped := rest[0]
			if len(rest) > 1 {
				piped = &syntax.Operation{Operator: operator, Operands: rest,
					Start: rest[0].FirstPos(), End: rest[len(rest)-1].LastPos()}
			}
			args := append(append([]syntax.Expression(nil), given...), piped)
			if e, ok := l.tryInline(callee, args, pos); ok {
				return e
			}
		}
	}

	var arg Expr
	if len(rest) == 1 {
		arg = l.lowerArg(rest[0])
	} else {
		arg = Thunk{Body: l.lowerPipe(operator, rest, pos)}
	}
	if prim, ok := l.pipePrim(head, arg, pos); ok {
		return prim
	}
	if lam, ok := unannotate(head).(*syntax.Lambda); ok {
		return l.lowerMatch(lam, arg)
	}
	coreHead := l.lowerTail(head)
	if op, ok := unannotate(head).(*syntax.Operation); ok && op.Operator == "" {
		// `x > f a` calls f with a and x: the stage's own application and the
		// piped argument together decide saturation.
		if app, ok := coreHead.(App); ok {
			all := append(append([]Expr(nil), app.Args...), arg)
			l.markStrict(op.Operands[0], all)
			copy(app.Args, all)
			arg = all[len(all)-1]
		}
	} else {
		args := []Expr{arg}
		l.markStrict(head, args)
		arg = args[0]
	}
	return App{Head: coreHead, Args: []Expr{arg}, Pos: pos}
}

// pipePrim lowers a pipe stage that saturates a builtin, `x > add 1` or
// `add 1 < x`, to the Prim that `add 1 x` lowers to, rather than to an
// application of the partial builtin `add 1`.
func (l *Lowerer) pipePrim(head syntax.Expression, arg Expr, pos source.SourcePos) (Expr, bool) {
	var name *syntax.Name
	var given []syntax.Expression
	switch h := unannotate(head).(type) {
	case *syntax.Name:
		name = h
	case *syntax.Operation:
		if h.Operator != "" {
			return nil, false
		}
		n, ok := h.Operands[0].(*syntax.Name)
		if !ok {
			return nil, false
		}
		name, given = n, h.Operands[1:]
	default:
		return nil, false
	}
	if l.res.Uses[name].Kind != syntax.ResolveBuiltin {
		return nil, false
	}
	b := value.InitialBuiltins[name.Value]
	if b == nil || len(given)+1 != b.Arity {
		return nil, false
	}
	args := make([]Expr, 0, b.Arity)
	for _, g := range given {
		args = append(args, l.lowerArg(g))
	}
	return Prim{Op: b.Prim, Args: append(args, arg), Pos: pos}, true
}

// lowerCompose builds a Compose. Operands are functions applied lazily when
// the composition is, so each is lowered with lowerArg. Fns stays in source order;
// codegen reverses it for forward composition (see compile.go).
func (l *Lowerer) lowerCompose(op *syntax.Operation) Expr {
	var fns []Expr
	for _, operand := range op.Operands {
		fns = append(fns, l.lowerArg(operand))
	}
	return Compose{Forward: op.Operator == "*>", Fns: fns}
}

// lowerLet lowers a let in tail position. Slots for all bindings are allocated
// first so a right-hand side may refer to a later binding (or itself); the binding
// thunks share the frame by reference, which is what makes recursion work.
func (l *Lowerer) lowerLet(let *syntax.Let) Expr {
	slots := make([]int, len(let.Bindings))
	for i, b := range let.Bindings {
		slots[i] = l.current.allocate()
		l.locals[b] = localDef{frame: l.current, slot: slots[i]}
		l.current.setSlotName(slots[i], b.Name.Value)
	}

	binds := make([]Bind, len(let.Bindings))
	saved := l.owner
	for i, b := range let.Bindings {
		l.owner = b.Name.Value
		body := l.lowerTail(b.Expression)
		binds[i] = Bind{
			Slot: slots[i],
			Name: b.Name.Value,
			Body: Thunk{Body: body, Name: b.Name.Value, Pos: syntax.NodePos(b.Expression)},
		}
	}
	l.owner = saved
	return Let{Binds: binds, Body: l.lowerTail(let.Expression)}
}

// lowerMatch lowers a lambda literal applied to one argument in place: its
// cases' pattern variables take fresh slots of the current frame. Unlike a
// closure's cases, those of a match do not share slots: a thunk elsewhere in
// the same frame may run later and allocate after them.
func (l *Lowerer) lowerMatch(lam *syntax.Lambda, subject Expr) Expr {
	if t, ok := subject.(Thunk); ok && refutable(lam.Cases[0].Pattern) {
		t.Strict = true
		subject = t
	}
	cases := make([]Case, len(lam.Cases))
	for i, c := range lam.Cases {
		cases[i] = Case{Pattern: l.lowerPattern(c.Pattern), Body: l.lowerTail(c.Expression)}
	}
	return Match{Subject: subject, Cases: cases, NoMatch: noMatchPos(lam), Owner: l.owner}
}

// lowerLambda lowers a lambda into a Lambda node. Each case shares the closure
// frame (the cases reset the slot counter so they overlap, and Frame is the
// largest); the upvalue capture list accumulates across all cases.
func (l *Lowerer) lowerLambda(lam *syntax.Lambda) Expr {
	fb := &FrameBuilder{parent: l.current, node: lam}
	l.current = fb

	// Leading layers of one case binding a name (or `_`) are parameters of the
	// same activation: binding a name forces nothing, so taking the arguments
	// together, when all are there, changes nothing observable.
	var argSlots []int
	for len(argSlots) < maxArity-1 && len(lam.Cases) == 1 {
		next, ok := unannotate(lam.Cases[0].Expression).(*syntax.Lambda)
		if !ok {
			break
		}
		switch p := lam.Cases[0].Pattern.(type) {
		case *syntax.Name:
			argSlots = append(argSlots, l.bindSlot(p))
		case *syntax.Wildcard:
			argSlots = append(argSlots, -1)
		default:
			next = nil
		}
		if next == nil {
			break
		}
		lam = next
	}

	var cases []Case
	maxSize := 0
	for _, c := range lam.Cases {
		saved := fb.size
		pat := l.lowerPattern(c.Pattern)
		body := l.lowerTail(c.Expression)
		if fb.size > maxSize {
			maxSize = fb.size
		}
		cases = append(cases, Case{Pattern: pat, Body: body, Frame: fb.size - saved})
		fb.size = saved // the next case reuses the same slots
	}

	free := fb.free
	freeNames := fb.freeNames
	l.current = fb.parent
	return Lambda{Cases: cases, Free: free, FreeNames: freeNames, Frame: maxSize, ArgSlots: argSlots, NoMatch: noMatchPos(lam), Owner: l.owner}
}

// maxArity bounds the parameters a closure takes at once.
const maxArity = 8

// noMatchPos is the source span covering a lambda's whole pattern set, used to
// locate a non-exhaustive match.
func noMatchPos(lam *syntax.Lambda) source.SourcePos {
	if lam == nil || len(lam.Cases) == 0 {
		return source.SourcePos{}
	}
	cases := lam.Cases
	return cases[0].Pattern.FirstPos().To(cases[len(cases)-1].Pattern.LastPos())
}

func (l *Lowerer) lowerName(e *syntax.Name) Expr {
	if s, ok := l.substituted(e); ok {
		return l.asCaller(s.owner, func() Expr { return l.lowerArg(s.expr) })
	}
	fact := l.res.Uses[e]
	switch fact.Kind {
	case syntax.ResolveBuiltin:
		switch e.Value {
		case "stdin":
			return Stdin{}
		case "bstdin":
			return Stdin{Bytes: true}
		}
		return Const{Val: value.BuiltinValue(value.InitialBuiltins[e.Value])}

	case syntax.ResolveModule:
		return Var{Addr: Addr{Kind: AddrModule, Module: fact.Module.Name, Slot: l.modSlots[fact.Def.(*syntax.Binding)]}}

	case syntax.ResolveLocal:
		ld := l.locals[fact.Def]
		return Var{Addr: l.current.resolveUpvalue(ld.frame, ld.slot)}
	}
	panic("lowerName: unknown resolution kind")
}

// lowerPattern translates a pattern. Constructors of builtin.List match as the
// empty value and the cons cell; every other constructor (builtin.Bool's
// included) matches by its ConInfo. Pattern variables allocate a
// frame slot here and keep their name for traces and show.
func (l *Lowerer) lowerPattern(p syntax.Pattern) Pattern {
	switch pat := p.(type) {
	case *syntax.Name:
		slot := l.bindSlot(pat)
		return PatternVar{Slot: slot, Name: pat.Value}

	case *syntax.Wildcard:
		return PatternWild{}

	case *syntax.NumberLiteral:
		return PatternConst{Val: value.NumberValue(pat.Value)}

	case *syntax.TuplePattern:
		var fields []Pattern
		for _, sub := range pat.SubPatterns {
			fields = append(fields, l.lowerPattern(sub))
		}
		return PatternTuple{Fields: fields}

	case *syntax.AsPattern:
		slot := l.bindSlot(pat.Name)
		return PatternAs{Slot: slot, Name: pat.Name.Value, Inner: l.lowerPattern(pat.Pattern)}

	case *syntax.ConPattern:
		ctor := l.res.Cons[pat.Con]
		var fields []Pattern
		for _, sub := range pat.Args {
			fields = append(fields, l.lowerPattern(sub))
		}
		switch ctor.Type {
		case l.res.List:
			if len(fields) == 0 {
				return PatternEmpty{}
			}
			return PatternCons{Head: fields[0], Tail: fields[1]}
		}
		return PatternCon{Info: l.conInfo(ctor), Fields: fields}
	}
	panic(fmt.Sprintf("lowerPattern: unexpected pattern %T", p))
}

func (l *Lowerer) bindSlot(name *syntax.Name) int {
	slot := l.current.allocate()
	l.locals[name] = localDef{frame: l.current, slot: slot}
	l.current.setSlotName(slot, name.Value)
	return slot
}

// unannotate strips type annotations, which are erased.
func unannotate(expr syntax.Expression) syntax.Expression {
	for {
		a, ok := expr.(*syntax.Annot)
		if !ok {
			return expr
		}
		expr = a.Expr
	}
}

// saturatedCtor reports whether op applies a constructor to exactly its arity.
func (l *Lowerer) saturatedCtor(op *syntax.Operation) (*syntax.Ctor, bool) {
	if op.Operator != "" {
		return nil, false
	}
	ref, ok := unannotate(op.Operands[0]).(*syntax.ConRef)
	if !ok {
		return nil, false
	}
	ctor := l.res.Cons[ref]
	return ctor, len(ctor.Fields) > 0 && len(op.Operands)-1 == len(ctor.Fields)
}

// conInfo returns the run-time description of a constructor, one per Ctor.
func (l *Lowerer) conInfo(ctor *syntax.Ctor) *value.ConInfo {
	if info, ok := l.conInfos[ctor]; ok {
		return info
	}
	if ctor.Type == l.res.Bool {
		// The builtins' Bools: see value.BoolInfo.
		l.conInfos[ctor] = value.BoolInfo[ctor.Index]
		return value.BoolInfo[ctor.Index]
	}
	info := &value.ConInfo{
		Name:  ctor.Name.Value,
		Type:  ctor.Type.Name.Value,
		Tag:   ctor.Index,
		Arity: len(ctor.Fields),
		List:  ctor.Type == l.res.List && len(ctor.Fields) == 2,
	}
	l.conInfos[ctor] = info
	return info
}

// nullary is the value of a constructor without fields.
func (l *Lowerer) nullary(ctor *syntax.Ctor) Expr {
	if ctor.Type == l.res.List {
		return Const{Val: value.EmptyList}
	}
	return Const{Val: value.MakeCon(l.conInfo(ctor), nil)}
}

// construct builds a saturated constructor from its (lazy) fields.
func (l *Lowerer) construct(ctor *syntax.Ctor, fields []Expr) Expr {
	if ctor.Type == l.res.List {
		return Cons{Head: fields[0], Tail: fields[1]}
	}
	return Con{Info: l.conInfo(ctor), Fields: fields}
}
