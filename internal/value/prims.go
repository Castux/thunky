package value

import (
	"fmt"
	"math"
)

type PrimOp uint8

const (
	PrimAdd PrimOp = iota
	PrimSub
	PrimMul
	PrimDiv
	PrimFdiv
	PrimMod
	PrimFmod
	PrimPow
	PrimSqrt
	PrimExp
	PrimLog
	PrimSin
	PrimCos
	PrimAtan2
	PrimEq
	PrimLt
	PrimLte
	PrimGte
	PrimGt
	PrimNeq

	PrimEqual
	PrimEval
	PrimPeek
	PrimShow
	PrimWrite
	PrimBwrite
	PrimString
	PrimHash
	PrimUnreachable
	PrimAbort

	PrimSeq // seq a b: force a to WHNF, return b unforced (the only non-numeric,
	// non-structural prim — handled directly by the machine, never by EvalPrim or
	// EvalStructuralBuiltin)

	primOpCount // sentinel for array sizing
)

// PrimNames gives the source-level name of each PrimOp, indexed by the dense enum.
// Used in error messages and bytecode/IR dumps.
var PrimNames = [primOpCount]string{
	PrimAdd: "add", PrimSub: "sub", PrimMul: "mul", PrimDiv: "div",
	PrimFdiv: "fdiv", PrimMod: "mod", PrimFmod: "fmod", PrimPow: "pow",
	PrimSqrt: "sqrt", PrimExp: "exp", PrimLog: "log", PrimSin: "sin", PrimCos: "cos", PrimAtan2: "atan2",
	PrimEq: "eq", PrimLt: "lt", PrimLte: "lte", PrimGte: "gte", PrimGt: "gt", PrimNeq: "neq",
	PrimEqual: "equal",
	PrimEval:  "eval", PrimPeek: "peek", PrimShow: "show", PrimWrite: "write", PrimBwrite: "bwrite", PrimString: "string",
	PrimHash:        "hash",
	PrimUnreachable: "unreachable", PrimAbort: "abort",
	PrimSeq: "seq",
}

// PrimName returns the source-level name of a primitive operation.
func PrimName(op PrimOp) string {
	if int(op) < len(PrimNames) {
		return PrimNames[op]
	}
	return fmt.Sprintf("prim(%d)", op)
}

// PrimArity gives each PrimOp's required number of arguments, indexed by the dense enum.
var PrimArity = [primOpCount]int{
	PrimAdd: 2, PrimSub: 2, PrimMul: 2, PrimDiv: 2, PrimFdiv: 2, PrimMod: 2, PrimFmod: 2, PrimPow: 2,
	PrimSqrt: 1, PrimExp: 1, PrimLog: 1, PrimSin: 1, PrimCos: 1, PrimAtan2: 2,
	PrimEq: 2, PrimLt: 2, PrimLte: 2, PrimGte: 2, PrimGt: 2, PrimNeq: 2,
	PrimEqual: 2,
	PrimEval:  1, PrimPeek: 1, PrimShow: 1, PrimWrite: 1, PrimBwrite: 1, PrimString: 1,
	PrimHash:        1,
	PrimUnreachable: 1, PrimAbort: 1,
	PrimSeq: 2,
}

// BoolInfo describes builtin.Bool's two constructors, False (tag 0) and True
// (tag 1). The builtins build Bools without seeing core, so the lowerer maps
// builtin.Bool's constructors to these shared descriptors rather than making its
// own: every Bool in a program, whoever built it, has one of these two infos.
var BoolInfo = [2]*ConInfo{
	{Name: "False", Type: "Bool", Tag: 0},
	{Name: "True", Type: "Bool", Tag: 1},
}

// FalseValue and TrueValue are the two Bool values, shared.
var (
	FalseValue = ConValue(&Con{Info: BoolInfo[0]})
	TrueValue  = ConValue(&Con{Info: BoolInfo[1]})
)

// BoolValue encodes a Go bool as a builtin.Bool.
func BoolValue(b bool) Value {
	if b {
		return TrueValue
	}
	return FalseValue
}

// EvalPrim executes a saturated numeric primitive. The machine forces every
// operand and verifies it is a number before calling (see finishBuiltin), so
// the kernels read .Num directly — re-checking the tag here would be pure
// duplication on the hot path.
//
// Note the argument order: the comparison and subtraction builtins are
// threshold-first (`sub a b` is b - a, `lt a b` is b < a), so args[1] is the
// left operand of the arithmetic.
func EvalPrim(op PrimOp, args []Value) Value {
	if len(args) == 1 {
		return EvalPrim1(op, args[0].Num)
	}
	return EvalPrim2(op, args[0].Num, args[1].Num)
}

// EvalPrim1 runs a unary numeric kernel on an already-forced operand.
func EvalPrim1(op PrimOp, a float64) Value {
	switch op {
	case PrimSqrt:
		return NumberValue(math.Sqrt(a))
	case PrimExp:
		return NumberValue(math.Exp(a))
	case PrimLog:
		return NumberValue(math.Log(a))
	case PrimSin:
		return NumberValue(math.Sin(a))
	case PrimCos:
		return NumberValue(math.Cos(a))
	default:
		panic("EvalPrim1: not a unary numeric primitive")
	}
}

// exactInt reports whether div and mod can run on int64: the divisor a is not
// zero and both truncated operands are in range. Otherwise they are computed in
// floating point, on the truncated operands: a zero divisor gives an infinity
// or a NaN, like fdiv and fmod, and so does an infinite or NaN operand.
func exactInt(a, b float64) bool {
	return a != 0 && math.Abs(a) < 1<<63 && math.Abs(b) < 1<<63
}

// EvalPrim2 runs a binary numeric kernel on already-forced operands, where a
// is the first source-level argument and b the second.
func EvalPrim2(op PrimOp, a, b float64) Value {
	switch op {
	case PrimAdd:
		return NumberValue(b + a)
	case PrimSub:
		return NumberValue(b - a)
	case PrimMul:
		return NumberValue(b * a)
	case PrimDiv:
		a, b = math.Trunc(a), math.Trunc(b)
		if exactInt(a, b) {
			return NumberValue(float64(int64(b) / int64(a)))
		}
		return NumberValue(math.Trunc(b / a))
	case PrimFdiv:
		return NumberValue(b / a)
	case PrimAtan2:
		// atan2 y x: the angle of the point (x, y), first argument first.
		return NumberValue(math.Atan2(a, b))
	case PrimMod:
		a, b = math.Trunc(a), math.Trunc(b)
		if exactInt(a, b) {
			return NumberValue(float64(int64(b) % int64(a)))
		}
		return NumberValue(math.Mod(b, a))
	case PrimFmod:
		return NumberValue(math.Mod(b, a))
	case PrimPow:
		return NumberValue(math.Pow(b, a))
	case PrimEq:
		return BoolValue(a == b)
	case PrimNeq:
		return BoolValue(a != b)
	case PrimLt:
		return BoolValue(b < a)
	case PrimLte:
		return BoolValue(b <= a)
	case PrimGte:
		return BoolValue(b >= a)
	case PrimGt:
		return BoolValue(b > a)
	default:
		panic("EvalPrim2: not a binary numeric primitive")
	}
}
