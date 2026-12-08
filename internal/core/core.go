package core

import (
	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/value"
)

type Expr interface{ coreExpr() }

func (Num) coreExpr()     {}
func (Const) coreExpr()   {}
func (Stdin) coreExpr()   {}
func (Var) coreExpr()     {}
func (App) coreExpr()     {}
func (Compose) coreExpr() {}
func (Cons) coreExpr()    {}
func (Tuple) coreExpr()   {}
func (Con) coreExpr()     {}
func (Prim) coreExpr()    {}
func (Let) coreExpr()     {}
func (Lambda) coreExpr()  {}
func (Thunk) coreExpr()   {}
func (Match) coreExpr()   {}

type Num struct{ Val float64 }
type Const struct{ Val value.Value }

// Stdin is a reference to one of the two standard-input streams: the code-point
// stream, or the byte stream when Bytes is set. It is a node of its own rather
// than a Const holding the stream value, because the stream is a stateful thunk
// that is created on demand at run time — a constant pool is for immutable
// values, and one holding a live stream has nothing sensible to render in the
// AST or bytecode dumps.
type Stdin struct{ Bytes bool }

type Var struct{ Addr Addr }

type App struct {
	Head Expr
	Args []Expr
	Pos  source.SourcePos
}

type Compose struct {
	Forward bool
	Fns     []Expr
}

// Cons is a list cell: builtin.List's `List` constructor, saturated.
type Cons struct{ Head, Tail Expr }

// Tuple is a tuple of arity >= 2. (The empty list is the constant EmptyList.)
type Tuple struct{ Fields []Expr }

// Con is a saturated constructor of a declared type other than List,
// with lazy fields. A nullary one is a shared constant instead (Const).
type Con struct {
	Info   *value.ConInfo
	Fields []Expr
}

type Prim struct {
	Op   value.PrimOp
	Args []Expr
	Pos  source.SourcePos
}

type Let struct {
	Binds []Bind
	Body  Expr
}

type Lambda struct {
	Cases     []Case
	Free      []Addr
	FreeNames []string // debug: name of each captured variable, parallel to Free
	Frame     int
	// ArgSlots are the frame slots of the parameters before the last, for a
	// lambda of several layers taken as one (`f -> acc -> { … }`): arity
	// len(ArgSlots)+1, the cases those of the last layer. -1 is a `_`.
	ArgSlots []int
	NoMatch   source.SourcePos // span of the whole pattern set, for the "unhandled case" error
	Owner     string           // the innermost named binding the lambda is in, for that error
}

// Match is a lambda literal applied on the spot to one argument (`x > { … }`,
// `{ … } x`): its cases run in the enclosing activation, their pattern
// variables in slots of the enclosing frame, with no closure built. Subject is
// lowered as an argument; it is marked Strict when the first case's pattern
// forces it. It only occurs where an application may (lowerTail).
type Match struct {
	Subject Expr
	Cases   []Case
	NoMatch source.SourcePos
	Owner   string
}

type Thunk struct {
	Body  Expr
	Frame int
	Name  string
	Pos   source.SourcePos // debug: definition site, for the bytecode dump

	// Strict marks an argument the callee certainly forces (see strict.go):
	// the compiler may evaluate it in place rather than build the thunk.
	Strict bool
}

type AddrKind uint8

const (
	AddrLocal AddrKind = iota
	AddrUpvalue
	AddrModule
)

type Addr struct {
	Kind   AddrKind
	Slot   int
	Module string
}

type Bind struct {
	Slot int
	Name string
	Body Expr
}

type Case struct {
	Pattern Pattern
	Body    Expr
	Frame   int
}

type Pattern interface{ corePattern() }

func (PatternTuple) corePattern() {}
func (PatternCons) corePattern()  {}
func (PatternEmpty) corePattern() {}
func (PatternCon) corePattern()   {}
func (PatternVar) corePattern()   {}
func (PatternWild) corePattern()  {}
func (PatternAs) corePattern()    {}
func (PatternConst) corePattern() {}

// PatternTuple matches a tuple of arity len(Fields) >= 2.
type PatternTuple struct {
	Fields []Pattern
}

// PatternCons matches a non-empty list (`List h t`); PatternEmpty the empty one.
type PatternCons struct {
	Head, Tail Pattern
}

type PatternEmpty struct{}

// PatternCon matches a constructor of a declared type other than List.
type PatternCon struct {
	Info   *value.ConInfo
	Fields []Pattern
}

// PatternWild matches anything and binds nothing (`_`).
type PatternWild struct{}

// PatternAs binds the whole value to Slot, then matches Inner (`p as x`).
type PatternAs struct {
	Slot  int
	Name  string
	Inner Pattern
}

type PatternVar struct {
	Slot int
	Name string // the bound variable's name, kept for traces and show
}

type PatternConst struct {
	Val value.Value
}
