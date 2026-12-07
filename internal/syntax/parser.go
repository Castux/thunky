package syntax

import (
	"fmt"

	"github.com/Castux/thunky/v2/internal/source"
)

type Parser struct {
	Tokens   []Token
	Head     int
	PosStack []source.SourcePos
}

func (p *Parser) Is(kind string) bool {
	if p.Head >= len(p.Tokens) {
		return false
	}
	return p.Tokens[p.Head].Kind == kind
}

func (p *Parser) Peek(offset int) Token {
	return p.Tokens[p.Head+offset]
}

func (p *Parser) Pos() source.SourcePos {
	return p.Peek(0).Pos
}

func (p *Parser) PrevPos() source.SourcePos {
	return p.Peek(-1).Pos
}

func (p *Parser) Consume() Token {
	tok := p.Peek(0)
	p.Head++
	return tok
}

func (p *Parser) Accept(kind string) bool {
	tok := p.Peek(0)
	if tok.Kind == kind {
		p.Head++
		return true
	}
	return false
}

func (p *Parser) Expect(kind string) Token {
	tok := p.Peek(0)
	if tok.Kind == kind {
		p.Head++
		return tok
	}
	source.Log(fmt.Sprintf("expected %s, found %s instead", kind, tok.Kind), tok.Pos, source.SeverityError)
	panic("expect")
}

func (p *Parser) parseImports() []*Name {
	imports := []*Name{}
	if p.Accept("import") {
		for {
			imports = append(imports, p.ParseName())
			if !p.Accept(",") {
				break
			}
		}
		p.Expect("in")
	}
	return imports
}

func (p *Parser) ParseProgram() *Program {
	start := p.Pos()
	imports := p.parseImports()
	expr := p.ParseExpression()
	end := p.PrevPos()
	p.Expect("eof")

	return &Program{Imports: imports, Body: expr, Start: start, End: end}
}

func (p *Parser) ParseModule() *Module {
	start := p.Pos()
	imports := p.parseImports()
	var private Decls
	if p.Accept("let") {
		private = p.parseDecls()
		p.Expect("in")
	}
	p.Expect("module")
	decls := p.parseDecls()
	end := p.PrevPos()
	p.Expect("eof")

	return &Module{
		Imports: imports,
		Private: private,
		Decls:   decls,
		Start:   start,
		End:     end,
	}
}

// parseDecls parses a comma-separated binding list: bindings, signatures, and
// type and alias declarations, in any order.
func (p *Parser) parseDecls() Decls {
	var d Decls
	for {
		switch {
		case p.Is("type"):
			d.Types = append(d.Types, p.parseTypeDecl())
		case p.Is("alias"):
			d.Aliases = append(d.Aliases, p.parseAliasDecl())
		default:
			name := p.ParseName()
			if p.Accept(":") {
				ty := p.ParseType()
				d.Signatures = append(d.Signatures, &Signature{Name: name, Type: ty, End: p.PrevPos()})
			} else {
				p.Expect("=")
				expr := p.ParseExpression()
				d.Bindings = append(d.Bindings, &Binding{Name: name, Expression: expr, End: p.PrevPos()})
			}
		}
		if !p.Accept(",") {
			break
		}
	}
	return d
}

func (p *Parser) parseUpper() *Upper {
	tok := p.Expect("upper")
	return &Upper{Value: tok.Value, Pos: tok.Pos}
}

func (p *Parser) parseTypeParams() []*Name {
	var params []*Name
	for p.Is("identifier") {
		params = append(params, p.ParseName())
	}
	return params
}

func (p *Parser) parseTypeDecl() *TypeDecl {
	start := p.Expect("type").Pos
	decl := &TypeDecl{Name: p.parseUpper(), Params: p.parseTypeParams(), Start: start}
	p.Expect("=")
	for {
		ctor := &Ctor{Name: p.parseUpper(), Type: decl, Index: len(decl.Ctors)}
		for {
			atom := p.parseTypeAtom(false)
			if atom == nil {
				break
			}
			ctor.Fields = append(ctor.Fields, atom)
		}
		ctor.End = p.PrevPos()
		decl.Ctors = append(decl.Ctors, ctor)
		if !p.Accept("|") {
			break
		}
	}
	return decl
}

func (p *Parser) parseAliasDecl() *AliasDecl {
	start := p.Expect("alias").Pos
	decl := &AliasDecl{Name: p.parseUpper(), Params: p.parseTypeParams(), Start: start}
	p.Expect("=")
	decl.Type = p.ParseType()
	decl.End = p.PrevPos()
	return decl
}

// --- Types ---

// ParseType parses `TypeApp ('->' Type)?`.
func (p *Parser) ParseType() TypeExpr {
	start := p.Pos()
	left := p.parseTypeApp()
	if p.Accept("->") {
		to := p.ParseType()
		return &TFun{From: left, To: to, Start: start, End: p.PrevPos()}
	}
	return left
}

func (p *Parser) atTypeName() bool {
	return p.Is("upper") || (p.Is("identifier") && p.Peek(1).Kind == ".")
}

func (p *Parser) parseTypeApp() TypeExpr {
	if p.atTypeName() {
		head := p.parseTypeName()
		var args []TypeExpr
		for {
			atom := p.parseTypeAtom(false)
			if atom == nil {
				break
			}
			args = append(args, atom)
		}
		if len(args) == 0 {
			return head
		}
		return &TApp{Head: head, Args: args, End: p.PrevPos()}
	}
	return p.parseTypeAtom(true)
}

func (p *Parser) parseTypeName() *TName {
	if p.Is("identifier") {
		mod := p.Consume()
		p.Expect(".")
		name := p.Expect("upper")
		return &TName{Module: mod.Value, Name: name.Value, Start: mod.Pos, End: name.Pos}
	}
	name := p.Expect("upper")
	return &TName{Name: name.Value, Start: name.Pos, End: name.Pos}
}

func (p *Parser) parseTypeAtom(mandatory bool) TypeExpr {
	switch {
	case p.atTypeName():
		return p.parseTypeName()
	case p.Is("identifier"):
		tok := p.Consume()
		return &TVar{Name: tok.Value, Pos: tok.Pos}
	case p.Is("_"):
		return &THole{Pos: p.Consume().Pos}
	case p.Accept("("):
		t := p.ParseType()
		p.Expect(")")
		return t
	case p.Is("["):
		start := p.Consume().Pos
		elems := []TypeExpr{p.ParseType()}
		for p.Accept(",") {
			elems = append(elems, p.ParseType())
		}
		if len(elems) < 2 {
			source.Log("a tuple type has at least two fields", start.To(p.Pos()), source.SeverityError)
			panic("expect")
		}
		p.Expect("]")
		return &TTuple{Elems: elems, Start: start, End: p.PrevPos()}
	}
	if mandatory {
		source.Log("expected a type", p.Pos(), source.SeverityError)
		panic("expect")
	}
	return nil
}

// --- Expressions ---

func (p *Parser) ParseName() *Name {
	ident := p.Expect("identifier")
	return &Name{Value: ident.Value, Pos: ident.Pos}
}

// parseQualified parses `name`, `Con`, `module.name` or `module.Con`.
func (p *Parser) parseQualified() Expression {
	if p.Is("upper") {
		tok := p.Consume()
		return &ConRef{Value: tok.Value, Start: tok.Pos, End: tok.Pos}
	}

	ident := p.Expect("identifier")
	if p.Accept(".") {
		if p.Is("upper") {
			tok := p.Consume()
			return &ConRef{Module: ident.Value, Value: tok.Value, Start: ident.Pos, End: tok.Pos}
		}
		ident2 := p.Expect("identifier")
		return &QualifiedName{
			Module: ident.Value,
			Value:  ident2.Value,
			Start:  ident.Pos,
			End:    ident2.Pos,
		}
	}

	return &Name{Value: ident.Value, Pos: ident.Pos}
}

// parsePatternSide parses an operation optionally followed by `as name`.
// Patterns are parsed as expressions and validated afterwards (ToPattern); `as`
// binds loosest, so it closes the operation.
func (p *Parser) parsePatternSide() Expression {
	start := p.Pos()
	expr := p.ParseOperation()
	if p.Accept("as") {
		expr = &AsExpr{Expr: expr, Name: p.ParseName(), Start: start, End: p.PrevPos()}
	}
	return expr
}

func (p *Parser) toPatternOrFail(expr Expression) Pattern {
	patt := ToPattern(expr)
	if patt == nil {
		source.Log("invalid pattern for lambda", NodePos(expr), source.SeverityError)
		panic("expect")
	}
	return patt
}

func (p *Parser) ParseExpression() Expression {

	if p.Is("let") {
		return p.ParseLet()
	}

	start := p.Pos()
	expr := p.parsePatternSide()

	if p.Accept("->") {
		patt := p.toPatternOrFail(expr)
		body := p.ParseExpression()
		end := p.PrevPos()
		expr = &Lambda{
			Cases: []*LambdaCase{{Pattern: patt, Expression: body, Start: start, End: end}},
			Start: start,
			End:   end,
		}
	}
	return expr
}

func (p *Parser) ParseLet() *Let {
	start := p.Pos()
	p.Expect("let")
	decls := p.parseDecls()
	p.Expect("in")
	expr := p.ParseExpression()

	return &Let{Decls: decls, Expression: expr, Start: start, End: p.PrevPos()}
}

func (p *Parser) ParseLambdaCase() *LambdaCase {
	start := p.Pos()
	expr := p.parsePatternSide()
	patt := p.toPatternOrFail(expr)
	p.Expect("->")
	body := p.ParseExpression()
	return &LambdaCase{Pattern: patt, Expression: body, Start: start, End: p.PrevPos()}
}

var operators = map[string]bool{
	">":  true,
	"<":  true,
	"*>": true,
	"<*": true,
}

func (p *Parser) ParseOperation() Expression {
	start := p.Pos()
	apps := []Expression{}

	apps = append(apps, p.ParseApplication())
	op := p.Peek(0).Value
	if operators[op] {
		for p.Accept(op) {
			apps = append(apps, p.ParseApplication())
		}
	}

	if len(apps) == 1 {
		return apps[0]
	}

	return &Operation{Operator: op, Operands: apps, Start: start, End: p.PrevPos()}
}

func (p *Parser) ParseApplication() Expression {
	start := p.Pos()
	atoms := []Expression{}
	atoms = append(atoms, p.ParseAtomic(true))

	for {
		atom := p.ParseAtomic(false)
		if atom == nil {
			break
		}
		atoms = append(atoms, atom)
	}

	if len(atoms) == 1 {
		return atoms[0]
	}

	return &Operation{Operator: "", Operands: atoms, Start: start, End: p.PrevPos()}
}

func (p *Parser) ParseAtomic(mandatory bool) Expression {
	start := p.Pos()

	if p.Is("identifier") || p.Is("upper") {
		return p.parseQualified()
	}

	if p.Is("_") {
		return &Wildcard{Pos: p.Consume().Pos}
	}

	if p.Is("number") {
		tok := p.Consume()
		return &NumberLiteral{Value: tok.Number(), Pos: start}
	}

	if p.Is("string") {
		tok := p.Consume()
		return &StringLiteral{Value: tok.Value, Pos: start}
	}

	if p.Accept("(") {
		expr := p.ParseExpression()
		if p.Accept(":") {
			ty := p.ParseType()
			p.Expect(")")
			return &Annot{Expr: expr, Type: ty, Start: start, End: p.PrevPos()}
		}
		p.Expect(")")
		return expr
	}

	if p.Accept("[") {
		// The separator alone decides: any comma makes a tuple (of at least two
		// fields), otherwise it is a list. `[]` is the empty list, `[a]` and
		// `[a;]` are one-element lists.
		exprs := []Expression{}

		if p.Accept("]") {
			return &List{SubExpressions: exprs, Start: start, End: p.PrevPos()}
		}

		exprs = append(exprs, p.ParseExpression())

		if p.Accept(",") {
			for {
				exprs = append(exprs, p.ParseExpression())
				if !p.Accept(",") {
					break
				}
			}
			p.Expect("]")
			return &TupleExpr{SubExpressions: exprs, Start: start, End: p.PrevPos()}
		}

		for p.Accept(";") {
			if p.Is("]") {
				break
			}
			exprs = append(exprs, p.ParseExpression())
		}
		p.Expect("]")
		return &List{SubExpressions: exprs, Start: start, End: p.PrevPos()}
	}

	if p.Is("{") || p.Is("{!") {
		partial := p.Consume().Kind == "{!"
		cases := []*LambdaCase{}
		for {
			cases = append(cases, p.ParseLambdaCase())
			if !p.Accept(",") {
				break
			}
		}
		p.Expect("}")

		return &Lambda{Cases: cases, Partial: partial, Start: start, End: p.PrevPos()}
	}

	if mandatory {
		source.Log("expected expression", p.Peek(0).Pos, source.SeverityError)
		panic("expect")
	}

	return nil
}

// ToPattern converts an expression parsed on the left of `->` into a pattern,
// or returns nil if it is not one. List and string literal patterns are sugar
// for the builtin list constructors, qualified so that no declaration or import
// changes their meaning: "ab" is builtin.List 97 (builtin.List 98
// builtin.Empty), [p; q] is builtin.List p (builtin.List q builtin.Empty).
func ToPattern(expr Expression) Pattern {
	switch e := expr.(type) {
	case *StringLiteral:
		runes := []rune(e.Value)
		elems := make([]Pattern, len(runes))
		for i, r := range runes {
			elems[i] = &NumberLiteral{Value: float64(r), Pos: e.Pos}
		}
		return listPattern(elems, e.Pos, e.Pos)
	case *List:
		elems := make([]Pattern, len(e.SubExpressions))
		for i, sub := range e.SubExpressions {
			if elems[i] = ToPattern(sub); elems[i] == nil {
				return nil
			}
		}
		return listPattern(elems, e.Start, e.End)
	case *Name:
		return e
	case *Wildcard:
		return e
	case *NumberLiteral:
		return e
	case *ConRef:
		return &ConPattern{Con: e}
	case *AsExpr:
		inner := ToPattern(e.Expr)
		if inner == nil {
			return nil
		}
		return &AsPattern{Pattern: inner, Name: e.Name, Start: e.Start, End: e.End}
	case *TupleExpr:
		subs := []Pattern{}
		for _, tsub := range e.SubExpressions {
			tmp := ToPattern(tsub)
			if tmp == nil {
				return nil
			}
			subs = append(subs, tmp)
		}
		return &TuplePattern{SubPatterns: subs, Start: e.Start, End: e.End}
	case *Operation:
		if e.Operator != "" {
			return nil
		}
		con, ok := e.Operands[0].(*ConRef)
		if !ok {
			return nil
		}
		var args []Pattern
		for _, sub := range e.Operands[1:] {
			tmp := ToPattern(sub)
			if tmp == nil {
				return nil
			}
			args = append(args, tmp)
		}
		return &ConPattern{Con: con, Args: args, Start: e.Start, End: e.End}
	}
	return nil
}

// listPattern builds the constructor pattern a list or string literal pattern
// stands for.
func listPattern(elems []Pattern, start, end source.SourcePos) Pattern {
	ref := func(name string) *ConRef {
		return &ConRef{Module: BuiltinModule, Value: name, Start: start, End: end}
	}
	var p Pattern = &ConPattern{Con: ref("Empty")}
	for i := len(elems) - 1; i >= 0; i-- {
		p = &ConPattern{Con: ref("List"), Args: []Pattern{elems[i], p}}
	}
	return p
}

// ----------- //

func Recover() {
	if r := recover(); r != nil {
		if r != "expect" {
			panic(r)
		}
	}
}

func ParseProgram(tokens []Token) *Program {
	defer Recover()

	parser := Parser{Tokens: tokens}
	return parser.ParseProgram()
}

func ParseModule(tokens []Token) *Module {
	defer Recover()

	parser := Parser{Tokens: tokens}
	return parser.ParseModule()
}
