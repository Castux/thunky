package syntax

import (
	"reflect"
	"regexp"

	"github.com/Castux/thunky/v2/internal/source"
)

type Node interface {
	FirstPos() source.SourcePos
	LastPos() source.SourcePos
}

func NodePos(node Node) source.SourcePos {
	return node.FirstPos().To(node.LastPos())
}

// A node's span is the tokens the parser consumed for it: a composite node
// records its first and last token (Start, End), so that it covers the
// parentheses around a first or last child, which leave no node of their
// own. A node built without tokens (list pattern sugar, a synthetic program)
// falls back to the span of its children.
func or(set source.SourcePos, computed func() source.SourcePos) source.SourcePos {
	if set.File != nil {
		return set
	}
	return computed()
}

var reName = regexp.MustCompile(`\w+$`)

func NodeType(node Node) string {
	return reName.FindString(reflect.TypeOf(node).String())
}

func (x *Program) FirstPos() source.SourcePos { return x.Start }
func (x *Program) LastPos() source.SourcePos  { return or(x.End, x.Body.LastPos) }

func (x *Module) FirstPos() source.SourcePos { return x.Start }
func (x *Module) LastPos() source.SourcePos  { return x.End }

func (x *Binding) FirstPos() source.SourcePos { return x.Name.FirstPos() }
func (x *Binding) LastPos() source.SourcePos  { return or(x.End, x.Expression.LastPos) }

func (x *Signature) FirstPos() source.SourcePos { return x.Name.FirstPos() }
func (x *Signature) LastPos() source.SourcePos  { return or(x.End, x.Type.LastPos) }

func (x *TypeDecl) FirstPos() source.SourcePos { return x.Start }
func (x *TypeDecl) LastPos() source.SourcePos  { return x.Ctors[len(x.Ctors)-1].LastPos() }

func (x *Ctor) FirstPos() source.SourcePos { return x.Name.Pos }
func (x *Ctor) LastPos() source.SourcePos {
	if x.End.File != nil {
		return x.End
	}
	if len(x.Fields) > 0 {
		return x.Fields[len(x.Fields)-1].LastPos()
	}
	return x.Name.Pos
}

func (x *AliasDecl) FirstPos() source.SourcePos { return x.Start }
func (x *AliasDecl) LastPos() source.SourcePos  { return or(x.End, x.Type.LastPos) }

func (x *TName) FirstPos() source.SourcePos { return x.Start }
func (x *TName) LastPos() source.SourcePos  { return x.End }

func (x *TVar) FirstPos() source.SourcePos { return x.Pos }
func (x *TVar) LastPos() source.SourcePos  { return x.Pos }

func (x *TApp) FirstPos() source.SourcePos { return x.Head.FirstPos() }
func (x *TApp) LastPos() source.SourcePos  { return or(x.End, x.Args[len(x.Args)-1].LastPos) }

func (x *TFun) FirstPos() source.SourcePos { return or(x.Start, x.From.FirstPos) }
func (x *TFun) LastPos() source.SourcePos  { return or(x.End, x.To.LastPos) }

func (x *TTuple) FirstPos() source.SourcePos { return x.Start }
func (x *TTuple) LastPos() source.SourcePos  { return x.End }

func (x *THole) FirstPos() source.SourcePos { return x.Pos }
func (x *THole) LastPos() source.SourcePos  { return x.Pos }

func (x *Let) FirstPos() source.SourcePos { return x.Start }
func (x *Let) LastPos() source.SourcePos  { return or(x.End, x.Expression.LastPos) }

func (x *Lambda) FirstPos() source.SourcePos { return x.Start }
func (x *Lambda) LastPos() source.SourcePos  { return x.End }

func (x *LambdaCase) FirstPos() source.SourcePos { return or(x.Start, x.Pattern.FirstPos) }
func (x *LambdaCase) LastPos() source.SourcePos  { return or(x.End, x.Expression.LastPos) }

func (x *TuplePattern) FirstPos() source.SourcePos { return x.Start }
func (x *TuplePattern) LastPos() source.SourcePos  { return x.End }

func (x *ConPattern) FirstPos() source.SourcePos { return or(x.Start, x.Con.FirstPos) }
func (x *ConPattern) LastPos() source.SourcePos {
	if x.End.File != nil {
		return x.End
	}
	if len(x.Args) > 0 {
		return x.Args[len(x.Args)-1].LastPos()
	}
	return x.Con.LastPos()
}

func (x *AsPattern) FirstPos() source.SourcePos { return or(x.Start, x.Pattern.FirstPos) }
func (x *AsPattern) LastPos() source.SourcePos  { return or(x.End, x.Name.LastPos) }

func (x *Operation) FirstPos() source.SourcePos { return or(x.Start, x.Operands[0].FirstPos) }
func (x *Operation) LastPos() source.SourcePos {
	return or(x.End, x.Operands[len(x.Operands)-1].LastPos)
}

func (x *Name) FirstPos() source.SourcePos { return x.Pos }
func (x *Name) LastPos() source.SourcePos  { return x.Pos }

func (x *Upper) FirstPos() source.SourcePos { return x.Pos }
func (x *Upper) LastPos() source.SourcePos  { return x.Pos }

func (x *QualifiedName) FirstPos() source.SourcePos { return x.Start }
func (x *QualifiedName) LastPos() source.SourcePos  { return x.End }

func (x *ConRef) FirstPos() source.SourcePos { return x.Start }
func (x *ConRef) LastPos() source.SourcePos  { return x.End }

func (x *NumberLiteral) FirstPos() source.SourcePos { return x.Pos }
func (x *NumberLiteral) LastPos() source.SourcePos  { return x.Pos }

func (x *StringLiteral) FirstPos() source.SourcePos { return x.Pos }
func (x *StringLiteral) LastPos() source.SourcePos  { return x.Pos }

func (x *TupleExpr) FirstPos() source.SourcePos { return x.Start }
func (x *TupleExpr) LastPos() source.SourcePos  { return x.End }

func (x *List) FirstPos() source.SourcePos { return x.Start }
func (x *List) LastPos() source.SourcePos  { return x.End }

func (x *Annot) FirstPos() source.SourcePos { return x.Start }
func (x *Annot) LastPos() source.SourcePos  { return x.End }

func (x *Wildcard) FirstPos() source.SourcePos { return x.Pos }
func (x *Wildcard) LastPos() source.SourcePos  { return x.Pos }

func (x *AsExpr) FirstPos() source.SourcePos { return or(x.Start, x.Expr.FirstPos) }
func (x *AsExpr) LastPos() source.SourcePos  { return or(x.End, x.Name.LastPos) }

func TraverseList[N Node](list []N, pre, post func(n Node)) {
	for _, node := range list {
		Traverse(node, pre, post)
	}
}

func traverseDecls(d *Decls, pre, post func(n Node)) {
	TraverseList(d.Types, pre, post)
	TraverseList(d.Aliases, pre, post)
	TraverseList(d.Signatures, pre, post)
	TraverseList(d.Bindings, pre, post)
}

// Traverse walks a tree in source structure, calling pre before and post after
// each node's children. Declaration names (binding names, pattern variables,
// type and constructor names being declared, type parameters) are visited as
// the *Name / *Upper nodes they are; callers that resolve uses must tell them
// apart (see the resolver's `defining` set).
func Traverse(node Node, pre, post func(n Node)) {

	if pre != nil {
		pre(node)
	}

	switch n := node.(type) {
	case *Program:
		TraverseList(n.Imports, pre, post)
		Traverse(n.Body, pre, post)

	case *Module:
		TraverseList(n.Imports, pre, post)
		traverseDecls(&n.Internal, pre, post)
		traverseDecls(&n.Decls, pre, post)

	case *Binding:
		Traverse(n.Name, pre, post)
		Traverse(n.Expression, pre, post)

	case *Signature:
		Traverse(n.Name, pre, post)
		Traverse(n.Type, pre, post)

	case *TypeDecl:
		TraverseList(n.Ctors, pre, post)

	case *Ctor:
		TraverseList(n.Fields, pre, post)

	case *AliasDecl:
		Traverse(n.Type, pre, post)

	case *TApp:
		Traverse(n.Head, pre, post)
		TraverseList(n.Args, pre, post)

	case *TFun:
		Traverse(n.From, pre, post)
		Traverse(n.To, pre, post)

	case *TTuple:
		TraverseList(n.Elems, pre, post)

	case *Let:
		traverseDecls(&n.Decls, pre, post)
		Traverse(n.Expression, pre, post)

	case *Lambda:
		TraverseList(n.Cases, pre, post)

	case *LambdaCase:
		Traverse(n.Pattern, pre, post)
		Traverse(n.Expression, pre, post)

	case *TuplePattern:
		TraverseList(n.SubPatterns, pre, post)

	case *ConPattern:
		Traverse(n.Con, pre, post)
		TraverseList(n.Args, pre, post)

	case *AsPattern:
		Traverse(n.Pattern, pre, post)
		Traverse(n.Name, pre, post)

	case *Operation:
		TraverseList(n.Operands, pre, post)

	case *TupleExpr:
		TraverseList(n.SubExpressions, pre, post)

	case *List:
		TraverseList(n.SubExpressions, pre, post)

	case *Annot:
		Traverse(n.Expr, pre, post)
		Traverse(n.Type, pre, post)

	case *AsExpr:
		Traverse(n.Expr, pre, post)
		Traverse(n.Name, pre, post)
	}

	if post != nil {
		post(node)
	}
}
