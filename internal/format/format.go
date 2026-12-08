// Package format prints Thunky source in its canonical layout
// (docs/FMT-PROPOSAL.md): tabs, 100 columns, sorted imports, one blank line
// after `module` and around `where`, declarations indented one level, and per construct a flat form used
// when it fits and a broken form otherwise.
//
// The printer works on the syntax tree, with the comments the lexer collects
// on the side. Comments are re-attached by position: one on its own line in
// the source is printed on its own line before the next element; one after
// code is kept at the end of that element's line. Patterns and literals are
// printed from their source text, since the tree holds them desugared or by
// value. Whatever the layout, the result is checked: it must parse to the same
// tree with the same comments in the same order, or Source returns an error
// and the caller keeps the original.
package format

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
)

// Width is the line width the layout aims for, a tab counting as TabWidth.
const (
	Width    = 100
	TabWidth = 4
)

// ErrSyntax reports a file that does not lex or parse; its diagnostics were
// logged through source.Log.
var ErrSyntax = errors.New("the file does not parse")

// Source returns the canonical layout of the program or module text, whose
// path is used in diagnostics.
func Source(path, text string) (string, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	tokens, comments := syntax.LexWithComments(path, text)
	if tokens == nil {
		return "", ErrSyntax
	}
	p := &printer{src: text, tokens: tokens, comments: comments}
	if isModule(tokens) {
		mod := syntax.ParseModule(tokens)
		if mod == nil {
			return "", ErrSyntax
		}
		p.module(mod)
	} else {
		prog := syntax.ParseProgram(tokens)
		if prog == nil {
			return "", ErrSyntax
		}
		p.program(prog)
	}
	out := p.finish()
	if err := check(path, text, out); err != nil {
		return "", err
	}
	return out, nil
}

func isModule(tokens []syntax.Token) bool {
	i := 0
	if len(tokens) > 0 && tokens[0].Kind == "import" {
		for i < len(tokens) && tokens[i].Kind != "in" {
			i++
		}
		i++
	}
	return i < len(tokens) && tokens[i].Kind == "module"
}

// check verifies that out parses to the same tree as the original text, with
// the same comments in the same order.
func check(path, text, out string) error {
	var a, b string
	var ca, cb []string
	diags := source.Capture(func() {
		a, ca = shape(path, text)
		b, cb = shape(path, out)
	})
	if len(diags) > 0 || b == "" {
		return fmt.Errorf("internal error: the formatted text does not parse")
	}
	if a != b {
		return fmt.Errorf("internal error: the formatted text parses to a different tree")
	}
	if strings.Join(ca, "\n") != strings.Join(cb, "\n") {
		return fmt.Errorf("internal error: the formatted text moves or loses comments")
	}
	return nil
}

func shape(path, text string) (string, []string) {
	tokens, comments := syntax.LexWithComments(path, text)
	if tokens == nil {
		return "", nil
	}
	var texts []string
	for _, c := range comments {
		texts = append(texts, strings.TrimSpace(c.Value))
	}
	var node any
	if isModule(tokens) {
		m := syntax.ParseModule(tokens)
		if m == nil {
			return "", nil
		}
		sortImports(m.Imports)
		node = m
	} else {
		pr := syntax.ParseProgram(tokens)
		if pr == nil {
			return "", nil
		}
		sortImports(pr.Imports)
		node = pr
	}
	return dump(node), texts
}

func sortImports(imports []*syntax.Name) {
	sort.SliceStable(imports, func(i, j int) bool { return imports[i].Value < imports[j].Value })
}

// ---------------------------------------------------------------- printer

type printer struct {
	src      string
	tokens   []syntax.Token
	comments []syntax.Token
	next     int // the first comment not yet printed

	out     strings.Builder
	line    strings.Builder // the current line, not yet in out
	col     int
	ind     int  // the indentation of the current line
	needNL  bool // a trailing comment ended the line
	lastEnd int  // source offset of the end of the last printed element
}

func (p *printer) finish() string {
	p.flushAll(0)
	p.endLine()
	s := strings.TrimRight(p.out.String(), "\n")
	return s + "\n"
}

func (p *printer) endLine() {
	p.out.WriteString(strings.TrimRight(p.line.String(), " \t"))
	p.out.WriteByte('\n')
	p.line.Reset()
}

// atLineStart reports whether only indentation is on the current line.
func (p *printer) atLineStart() bool {
	return strings.TrimLeft(p.line.String(), "\t") == ""
}

func (p *printer) newline(ind int) {
	p.endLine()
	p.line.WriteString(strings.Repeat("\t", ind))
	p.col = ind * TabWidth
	p.ind = ind
	p.needNL = false
}

// blank ends the line with an empty line after it.
func (p *printer) blank(ind int) {
	p.endLine()
	p.newline(ind)
}

func (p *printer) write(s string) {
	if p.needNL {
		p.newline(p.ind)
	}
	p.line.WriteString(s)
	if strings.IndexByte(s, '\n') >= 0 {
		// A multi-line string literal: its lines go out as written, and the
		// column counts from its last line break.
		full := p.line.String()
		i := strings.LastIndexByte(full, '\n')
		p.out.WriteString(full[:i+1])
		p.line.Reset()
		p.line.WriteString(full[i+1:])
		p.col = width(full[i+1:])
		return
	}
	p.col += width(s)
}

func width(s string) int { return utf8.RuneCountInString(s) }

func (p *printer) fits(s string) bool { return p.col+width(s) <= Width }

// ---------------------------------------------------------------- comments

// commentsIn reports whether an unprinted comment starts in [from, to).
func (p *printer) commentsIn(from, to int) bool {
	for i := p.next; i < len(p.comments); i++ {
		c := p.comments[i].Pos.Start
		if c >= to {
			return false
		}
		if c >= from {
			return true
		}
	}
	return false
}

func hasBlank(s string) bool {
	nl := 0
	for _, r := range s {
		switch r {
		case '\n':
			nl++
			if nl >= 2 {
				return true
			}
		case ' ', '\t', '\r':
		default:
			nl = 0
		}
	}
	return false
}

// element starts an element of a broken list on a fresh line at ind: the
// comments before it on their own lines, and the blank lines of the source
// between them when keepBlank (collapsed to one). first says the element
// directly follows an opener, so no line break precedes the first thing.
func (p *printer) element(start, ind int, first, keepBlank, noBlank bool) {
	prev := p.lastEnd
	for p.next < len(p.comments) && p.comments[p.next].Pos.Start < start {
		c := p.comments[p.next]
		if !first || !p.atLineStart() {
			p.newline(ind)
			if keepBlank && !noBlank && hasBlank(p.src[min(prev, c.Pos.Start):c.Pos.Start]) {
				p.newline(ind)
			}
		}
		p.write(c.Value)
		prev = c.Pos.Start + c.Pos.Length
		p.lastEnd = prev
		p.next++
		first = false
		noBlank = false
	}
	if !first || !p.atLineStart() {
		p.newline(ind)
		if keepBlank && !noBlank && hasBlank(p.src[min(prev, start):start]) {
			p.newline(ind)
		}
	}
}

// leading prints the comments before start on their own lines, when there
// are any (inside an expression being broken).
func (p *printer) leading(start, ind int) {
	for p.next < len(p.comments) && p.comments[p.next].Pos.Start < start {
		c := p.comments[p.next]
		if !p.atLineStart() {
			p.newline(ind)
		}
		p.write(c.Value)
		p.lastEnd = c.Pos.Start + c.Pos.Length
		p.next++
		p.newline(ind)
	}
}

// trailing prints a comment that follows end on the same source line, at the
// end of the current line.
func (p *printer) trailing(end int) {
	for p.next < len(p.comments) {
		c := p.comments[p.next]
		if c.Pos.Start < end || strings.ContainsRune(p.src[end:c.Pos.Start], '\n') {
			return
		}
		p.line.WriteString(" " + c.Value)
		p.col += 1 + width(c.Value)
		p.lastEnd = c.Pos.Start + c.Pos.Length
		p.next++
		p.needNL = true
		end = p.lastEnd
	}
}

func (p *printer) flushAll(ind int) {
	prev := p.lastEnd
	for p.next < len(p.comments) {
		c := p.comments[p.next]
		if !p.atLineStart() || p.out.Len() > 0 {
			p.newline(ind)
			if hasBlank(p.src[min(prev, c.Pos.Start):c.Pos.Start]) {
				p.newline(ind)
			}
		}
		p.write(c.Value)
		prev = c.Pos.Start + c.Pos.Length
		p.next++
	}
}

// ---------------------------------------------------------------- spans

func span(n syntax.Node) (int, int) {
	pos := syntax.NodePos(n)
	return pos.Start, pos.Start + pos.Length
}

func (p *printer) text(n syntax.Node) string {
	a, b := span(n)
	return p.src[a:b]
}

// tokenAfter returns the first token of the given kind starting at or after
// offset.
func (p *printer) tokenAfter(offset int, kind string) (syntax.Token, bool) {
	i := sort.Search(len(p.tokens), func(i int) bool { return p.tokens[i].Pos.Start >= offset })
	for ; i < len(p.tokens); i++ {
		if p.tokens[i].Kind == kind {
			return p.tokens[i], true
		}
	}
	return syntax.Token{}, false
}

// collapse joins the source text from a to b on one line, runs of whitespace
// outside string literals becoming one space.
func collapse(s string) string {
	var sb strings.Builder
	space := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"' || c == '\'':
			j := i + 1
			for j < len(s) && s[j] != c {
				if c == '"' && s[j] == '\\' {
					j++
				}
				j++
			}
			if space && sb.Len() > 0 {
				sb.WriteByte(' ')
			}
			space = false
			sb.WriteString(s[i:min(j+1, len(s))])
			i = j
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			space = true
		default:
			if space && sb.Len() > 0 {
				sb.WriteByte(' ')
			}
			space = false
			sb.WriteByte(c)
		}
	}
	return sb.String()
}

// pattern returns a lambda case's pattern as written, on one line. It has no
// side effect: flat layouts measure with it.
func (p *printer) pattern(c *syntax.LambdaCase) string {
	_, end := span(c.Pattern)
	arrow, ok := p.tokenAfter(end, "->")
	if !ok {
		return collapse(p.text(c.Pattern))
	}
	raw := p.src[c.Start.Start:arrow.Pos.Start]
	if p.commentsIn(c.Start.Start, arrow.Pos.Start) {
		return strings.TrimRight(raw, " \t\n")
	}
	return collapse(raw)
}

// emitPattern is pattern for printing: a pattern with a comment inside is
// kept as written, and its comments count as printed.
func (p *printer) emitPattern(c *syntax.LambdaCase) string {
	s := p.pattern(c)
	_, end := span(c.Pattern)
	if arrow, ok := p.tokenAfter(end, "->"); ok {
		for p.next < len(p.comments) && p.comments[p.next].Pos.Start < arrow.Pos.Start {
			p.next++
		}
	}
	return s
}

// ---------------------------------------------------------------- files

func (p *printer) header(firstToken int) {
	prev := 0
	wrote := false
	for p.next < len(p.comments) && p.comments[p.next].Pos.Start < firstToken {
		c := p.comments[p.next]
		if wrote {
			p.newline(0)
			if hasBlank(p.src[prev:c.Pos.Start]) {
				p.newline(0)
			}
		}
		p.write(c.Value)
		prev = c.Pos.Start + c.Pos.Length
		wrote = true
		p.next++
	}
	if wrote {
		p.newline(0)
		if hasBlank(p.src[prev:firstToken]) {
			p.newline(0)
		}
	}
	p.lastEnd = prev
}

func (p *printer) imports(imports []*syntax.Name) bool {
	if len(imports) == 0 {
		return false
	}
	names := make([]string, len(imports))
	for i, n := range imports {
		names[i] = n.Value
	}
	sort.Strings(names)
	p.write("import")
	for i, n := range names {
		piece := n
		if i < len(names)-1 {
			piece += ","
		} else {
			piece += " in"
		}
		if !p.fits(" " + piece) {
			p.newline(1)
			p.write(piece)
			continue
		}
		p.write(" " + piece)
	}
	in, _ := p.tokenAfter(imports[len(imports)-1].Pos.Start, "in")
	p.lastEnd = in.Pos.Start + in.Pos.Length
	p.trailing(p.lastEnd)
	return true
}

func (p *printer) program(prog *syntax.Program) {
	p.header(p.tokens[0].Pos.Start)
	if p.imports(prog.Imports) {
		p.newline(0)
	}
	start, end := span(prog.Body)
	p.leading(start, 0)
	p.expr(prog.Body, 0)
	p.lastEnd = end
	p.trailing(end)
}

func (p *printer) module(mod *syntax.Module) {
	p.header(p.tokens[0].Pos.Start)
	if p.imports(mod.Imports) {
		p.blank(0)
	}
	kw, _ := p.tokenAfter(0, "module")
	p.write("module")
	p.lastEnd = kw.Pos.Start + kw.Pos.Length
	p.trailing(p.lastEnd)
	p.blank(1)
	p.decls(sorted(&mod.Decls), 1, true)
	if internal := sorted(&mod.Internal); len(internal) > 0 {
		kw, _ := p.tokenAfter(p.lastEnd, "where")
		p.element(kw.Pos.Start, 1, false, false, false)
		p.newline(0)
		p.write("where")
		p.lastEnd = kw.Pos.Start + kw.Pos.Length
		p.trailing(p.lastEnd)
		p.blank(1)
		p.decls(internal, 1, true)
	}
}

// sorted returns a declaration list's entries in source order.
func sorted(d *syntax.Decls) []syntax.Node {
	var all []syntax.Node
	for _, t := range d.Types {
		all = append(all, t)
	}
	for _, a := range d.Aliases {
		all = append(all, a)
	}
	for _, s := range d.Signatures {
		all = append(all, s)
	}
	for _, b := range d.Bindings {
		all = append(all, b)
	}
	sort.SliceStable(all, func(i, j int) bool {
		a, _ := span(all[i])
		b, _ := span(all[j])
		return a < b
	})
	return all
}

// decls prints a declaration list, one per line at ind, separated by commas.
// A module's lists (first) start on the current, empty line.
func (p *printer) decls(ds []syntax.Node, ind int, first bool) {
	for i, d := range ds {
		start, end := span(d)
		if first && i == 0 {
			p.element(start, ind, true, true, true)
		} else {
			// No blank line between a signature and its binding.
			noBlank := false
			if i > 0 {
				if sig, ok := ds[i-1].(*syntax.Signature); ok {
					if b, ok := d.(*syntax.Binding); ok && sig.Name.Value == b.Name.Value {
						noBlank = true
					}
				}
			}
			p.element(start, ind, false, true, noBlank)
		}
		p.decl(d, ind)
		if i < len(ds)-1 {
			p.write(",")
		}
		p.lastEnd = end
		if comma, ok := p.tokenAfter(end, ","); ok && i < len(ds)-1 && !strings.ContainsRune(p.src[end:comma.Pos.Start], '\n') {
			p.lastEnd = comma.Pos.Start + 1
		}
		p.trailing(end)
	}
}

func (p *printer) decl(d syntax.Node, ind int) {
	switch d := d.(type) {
	case *syntax.Binding:
		if start, _ := span(d.Expression); p.commentsIn(d.Name.Pos.Start, start) {
			// A comment between the name and the value: the value goes on
			// the next lines, after it.
			p.write(d.Name.Value + " =")
			p.newline(ind + 1)
			p.leading(start, ind+1)
			p.expr(d.Expression, ind+1)
			return
		}
		p.write(d.Name.Value + " = ")
		p.expr(d.Expression, ind)
	case *syntax.Signature:
		p.write(d.Name.Value + " : ")
		p.typeBroken(d.Type, ind)
	case *syntax.TypeDecl:
		p.typeDecl(d, ind)
	case *syntax.AliasDecl:
		p.write("alias " + head(d.Name.Value, d.Params) + " = ")
		p.typeBroken(d.Type, ind)
	}
}

func head(name string, params []*syntax.Name) string {
	for _, a := range params {
		name += " " + a.Value
	}
	return name
}

// ---------------------------------------------------------------- types

func (p *printer) typeDecl(d *syntax.TypeDecl, ind int) {
	if start, end := span(d); p.commentsIn(start, end) {
		p.verbatim(d)
		return
	}
	p.write("type " + head(d.Name.Value, d.Params) + " = ")
	for i, c := range d.Ctors {
		s := c.Name.Value
		for _, f := range c.Fields {
			s += " " + typeAtom(f)
		}
		switch {
		case i == 0:
			p.write(s)
		case p.fits(" | " + s + ","):
			p.write(" | " + s)
		default:
			p.newline(ind + 1)
			p.write("| " + s)
		}
	}
}

// verbatim prints a node's source text as written, marking the comments in it
// printed.
func (p *printer) verbatim(n syntax.Node) {
	start, end := span(n)
	for p.next < len(p.comments) && p.comments[p.next].Pos.Start < end {
		p.next++
	}
	p.write(p.src[start:end])
}

// typeBroken prints a type, breaking before each `->` of its top-level chain
// when it does not fit.
func (p *printer) typeBroken(t syntax.TypeExpr, ind int) {
	if start, end := span(t); p.commentsIn(start, end) {
		p.verbatim(t)
		return
	}
	if s := typeString(t); p.fits(s + ",") {
		p.write(s)
		return
	}
	var parts []syntax.TypeExpr
	for {
		f, ok := t.(*syntax.TFun)
		if !ok {
			parts = append(parts, t)
			break
		}
		parts = append(parts, f.From)
		t = f.To
	}
	for i, part := range parts {
		s := typeString(part)
		if _, isFun := part.(*syntax.TFun); isFun {
			s = "(" + s + ")"
		}
		if i == 0 {
			p.write(s)
			continue
		}
		p.newline(ind + 1)
		p.write("-> " + s)
	}
}

func typeString(t syntax.TypeExpr) string {
	switch t := t.(type) {
	case *syntax.TFun:
		from := typeString(t.From)
		if _, ok := t.From.(*syntax.TFun); ok {
			from = "(" + from + ")"
		}
		return from + " -> " + typeString(t.To)
	case *syntax.TApp:
		s := typeName(t.Head)
		for _, a := range t.Args {
			s += " " + typeAtom(a)
		}
		return s
	default:
		return typeAtom(t)
	}
}

func typeAtom(t syntax.TypeExpr) string {
	switch t := t.(type) {
	case *syntax.TName:
		return typeName(t)
	case *syntax.TVar:
		return t.Name
	case *syntax.THole:
		return "_"
	case *syntax.TTuple:
		parts := make([]string, len(t.Elems))
		for i, e := range t.Elems {
			parts[i] = typeString(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	default:
		return "(" + typeString(t) + ")"
	}
}

func typeName(t *syntax.TName) string {
	if t.Module != "" {
		return t.Module + "." + t.Name
	}
	return t.Name
}

// ---------------------------------------------------------------- expressions

type position int

const (
	top     position = iota // a binding's value, a body, an element
	operand                 // an operand of a pipe or composition chain
	arg                     // the head or an argument of an application
)

func (p *printer) isBrace(l *syntax.Lambda) bool {
	return l.Partial || strings.HasPrefix(p.src[l.Start.Start:], "{")
}

func (p *printer) needsParens(e syntax.Expression, pos position) bool {
	switch e := e.(type) {
	case *syntax.Let:
		return pos != top
	case *syntax.Lambda:
		return pos != top && !p.isBrace(e)
	case *syntax.Operation:
		if pos == arg {
			return true
		}
		return pos == operand && e.Operator != ""
	case *syntax.AsExpr:
		return pos != top
	}
	return false
}

// flat returns e on one line, or false if it cannot be: a comment inside, a
// string literal spanning lines, a let with more than one declaration.
func (p *printer) flat(e syntax.Expression, pos position) (string, bool) {
	if start, end := span(e); p.commentsIn(start, end) {
		return "", false
	}
	s, ok := p.flatBare(e)
	if ok && p.needsParens(e, pos) {
		s = "(" + s + ")"
	}
	return s, ok
}

func (p *printer) flatBare(e syntax.Expression) (string, bool) {
	switch e := e.(type) {
	case *syntax.Name:
		return e.Value, true
	case *syntax.QualifiedName:
		return e.Module + "." + e.Value, true
	case *syntax.ConRef:
		if e.Module != "" {
			return e.Module + "." + e.Value, true
		}
		return e.Value, true
	case *syntax.NumberLiteral:
		return p.text(e), true
	case *syntax.StringLiteral:
		s := p.text(e)
		return s, !strings.ContainsRune(s, '\n')
	case *syntax.Wildcard:
		return "_", true
	case *syntax.AsExpr:
		s, ok := p.flat(e.Expr, arg)
		return s + " as " + e.Name.Value, ok
	case *syntax.List:
		return p.flatSeq(e.SubExpressions, "; ")
	case *syntax.TupleExpr:
		return p.flatSeq(e.SubExpressions, ", ")
	case *syntax.Annot:
		s, ok := p.flat(e.Expr, top)
		return "(" + s + " : " + typeString(e.Type) + ")", ok
	case *syntax.Operation:
		pos, sep := arg, " "
		if e.Operator != "" {
			pos, sep = operand, " "+e.Operator+" "
		}
		parts := make([]string, len(e.Operands))
		for i, o := range e.Operands {
			s, ok := p.flat(o, pos)
			if !ok {
				return "", false
			}
			parts[i] = s
		}
		return strings.Join(parts, sep), true
	case *syntax.Lambda:
		cases := make([]string, len(e.Cases))
		for i, c := range e.Cases {
			body, ok := p.flat(c.Expression, top)
			if !ok {
				return "", false
			}
			cases[i] = p.pattern(c) + " -> " + body
		}
		if !p.isBrace(e) {
			return cases[0], true
		}
		open := "{ "
		if e.Partial {
			open = "{! "
		}
		return open + strings.Join(cases, ", ") + " }", true
	case *syntax.Let:
		ds := sorted(&e.Decls)
		if len(ds) != 1 {
			return "", false
		}
		d, ok := p.flatDecl(ds[0])
		if !ok {
			return "", false
		}
		body, ok := p.flat(e.Expression, top)
		return "let " + d + " in " + body, ok
	}
	return "", false
}

func (p *printer) flatSeq(es []syntax.Expression, sep string) (string, bool) {
	parts := make([]string, len(es))
	for i, e := range es {
		s, ok := p.flat(e, top)
		if !ok {
			return "", false
		}
		parts[i] = s
	}
	return "[" + strings.Join(parts, sep) + "]", true
}

func (p *printer) flatDecl(d syntax.Node) (string, bool) {
	switch d := d.(type) {
	case *syntax.Binding:
		s, ok := p.flat(d.Expression, top)
		return d.Name.Value + " = " + s, ok
	case *syntax.Signature:
		return d.Name.Value + " : " + typeString(d.Type), true
	}
	return "", false
}

// expr prints e at the current position; continuation lines are indented
// from ind, the indentation of the line it starts on.
func (p *printer) expr(e syntax.Expression, ind int) {
	p.exprAt(e, ind, top)
}

func (p *printer) exprAt(e syntax.Expression, ind int, pos position) {
	start, end := span(e)
	p.leading(start, ind)
	if s, ok := p.flat(e, pos); ok && p.fits(s) {
		p.write(s)
		p.lastEnd = end
		return
	}
	parens := p.needsParens(e, pos)
	if parens {
		p.write("(")
	}
	switch e := e.(type) {
	case *syntax.Operation:
		if e.Operator == "" {
			p.app(e, ind)
		} else {
			p.chain(e, ind)
		}
	case *syntax.Lambda:
		if p.isBrace(e) {
			p.brace(e, ind)
		} else {
			p.arrow(e, ind)
		}
	case *syntax.Let:
		p.let(e, ind)
	case *syntax.List:
		p.seq(e.SubExpressions, ";", start, ind)
	case *syntax.TupleExpr:
		p.seq(e.SubExpressions, ",", start, ind)
	case *syntax.Annot:
		p.write("(")
		p.expr(e.Expr, ind)
		p.write(" : " + typeString(e.Type) + ")")
	case *syntax.AsExpr:
		p.exprAt(e.Expr, ind, arg)
		p.write(" as " + e.Name.Value)
	default:
		p.write(p.text(e))
	}
	if parens {
		p.write(")")
	}
	p.lastEnd = end
}

// hugs reports whether e, printed broken, can keep its start on the current
// line and break only inside a bracket it ends with: a brace lambda, a list
// or tuple, an arrow lambda (whose body breaks), or an application or chain
// whose other parts are flat and whose last part hugs. A let does not hug:
// broken, it starts on a line of its own (except as a binding's value).
func (p *printer) hugs(e syntax.Expression) bool {
	switch e := e.(type) {
	case *syntax.Lambda:
		// A brace lambda breaks between its braces, an arrow lambda after its
		// arrow.
		return true
	case *syntax.List, *syntax.TupleExpr:
		// A list that fits on a line of its own is better broken before than
		// hugged: hugging would spread a short list over three lines.
		s, ok := p.flat(e, top)
		return !ok || (p.ind+1)*TabWidth+width(s) > Width
	case *syntax.Operation:
		_, ok := p.hugPrefix(e)
		return ok
	}
	return false
}

// hugPrefix returns the flat text of an operation up to its last operand,
// separator included, when every part before it is flat and the last one
// hugs.
func (p *printer) hugPrefix(op *syntax.Operation) (string, bool) {
	n := len(op.Operands)
	last := op.Operands[n-1]
	pos, sep := arg, " "
	if op.Operator != "" {
		pos, sep = operand, " "+op.Operator+" "
	}
	lastStart, _ := span(last)
	if p.commentsIn(op.Start.Start, lastStart) || !p.hugs(last) {
		return "", false
	}
	var parts []string
	for _, o := range op.Operands[:n-1] {
		s, ok := p.flat(o, pos)
		if !ok {
			return "", false
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, sep) + sep, true
}

// hugWidth is the width of the first line of a hugging operation.
func (p *printer) hugWidth(op *syntax.Operation, prefix string) int {
	last := op.Operands[len(op.Operands)-1]
	pos := arg
	if op.Operator != "" {
		pos = operand
	}
	w := width(prefix) + p.hugLine(last)
	if p.needsParens(last, pos) {
		w++
	}
	return w
}

// hugLine is the width of e's first line when e is printed hugging, through
// to the bracket it opens; a huge value if it does not hug.
func (p *printer) hugLine(e syntax.Expression) int {
	switch e := e.(type) {
	case *syntax.Lambda:
		if p.isBrace(e) {
			return 2
		}
		return width(p.pattern(e.Cases[0])) + 3
	case *syntax.List, *syntax.TupleExpr:
		if p.hugs(e) {
			return 1
		}
	case *syntax.Operation:
		if prefix, ok := p.hugPrefix(e); ok {
			return p.hugWidth(e, prefix)
		}
	}
	return Width + 1
}

// firstLine is the width of what e prints before its first line break when
// broken; a huge value if even that is unknown.
func (p *printer) firstLine(e syntax.Expression) int {
	switch e := e.(type) {
	case *syntax.Operation:
		// The broken form starts with the first operand, unless the whole
		// operation hugs its last one and that start is shorter.
		w := Width
		if s, ok := p.flat(e.Operands[0], operand); ok {
			w = width(s)
		}
		if prefix, ok := p.hugPrefix(e); ok {
			w = min(w, p.hugWidth(e, prefix))
		}
		return w
	case *syntax.Lambda:
		if p.isBrace(e) {
			return 1
		}
		return width(p.pattern(e.Cases[0])) + 3
	case *syntax.List, *syntax.TupleExpr:
		return 1
	case *syntax.Let:
		return 3
	case *syntax.StringLiteral:
		s := p.text(e)
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			return width(s[:i])
		}
		return width(s)
	default:
		if s, ok := p.flat(e, top); ok {
			return width(s)
		}
	}
	return Width
}

// body prints the body of an arrow (after `->`): on the same line when its
// first line fits there, otherwise on the next line, indented.
func (p *printer) body(e syntax.Expression, ind int) {
	if s, ok := p.flat(e, top); ok && p.fits(" "+s) {
		p.write(" " + s)
		_, p.lastEnd = span(e)
		return
	}
	start, _ := span(e)
	sameLine := false
	if !p.commentsIn(p.lastEnd, start) {
		switch e := e.(type) {
		case *syntax.Let:
			// A broken let starts on a line of its own.
		case *syntax.Operation:
			if e.Operator != "" {
				// A chain keeps its first operand on the line, its stages
				// below.
				s, ok := p.flat(e.Operands[0], operand)
				sameLine = ok && p.fits(" "+s)
			}
			sameLine = sameLine || p.col+1+p.hugLine(e) <= Width
		default:
			sameLine = p.col+1+p.hugLine(e) <= Width
		}
	}
	if sameLine {
		p.write(" ")
		p.expr(e, ind)
		return
	}
	p.newline(ind + 1)
	p.leading(start, ind+1)
	p.expr(e, ind+1)
}

func (p *printer) arrow(l *syntax.Lambda, ind int) {
	// Patterns and arrows of a chain x -> y -> body stay on one line.
	var pats []string
	var e syntax.Expression = l
	for {
		inner, ok := e.(*syntax.Lambda)
		if !ok || p.isBrace(inner) {
			break
		}
		pats = append(pats, p.emitPattern(inner.Cases[0]))
		e = inner.Cases[0].Expression
	}
	p.write(strings.Join(pats, " -> ") + " ->")
	p.body(e, ind)
}

func (p *printer) brace(l *syntax.Lambda, ind int) {
	if l.Partial {
		p.write("{!")
	} else {
		p.write("{")
	}
	p.lastEnd = l.Start.Start + 1
	p.trailing(p.lastEnd)
	for i, c := range l.Cases {
		start, end := span(c)
		p.element(start, ind+1, false, true, i == 0)
		p.write(p.emitPattern(c) + " ->")
		p.body(c.Expression, ind+1)
		if i < len(l.Cases)-1 {
			p.write(",")
		}
		p.lastEnd = end
		p.trailing(end)
	}
	_, end := span(l)
	p.element(end-1, ind, false, false, true)
	p.write("}")
}

func (p *printer) let(l *syntax.Let, ind int) {
	ds := sorted(&l.Decls)
	bodyStart, _ := span(l.Expression)
	if len(ds) == 1 {
		if d, ok := p.flatDecl(ds[0]); ok && !p.commentsIn(l.Start.Start, bodyStart) && p.fits("let "+d+" in") {
			p.write("let " + d + " in")
			p.newline(ind + 1)
			p.expr(l.Expression, ind+1)
			return
		}
	}
	p.write("let")
	p.lastEnd = l.Start.Start + 3
	p.trailing(p.lastEnd)
	for i, d := range ds {
		start, end := span(d)
		noBlank := i == 0
		if i > 0 {
			if sig, ok := ds[i-1].(*syntax.Signature); ok {
				if b, ok := d.(*syntax.Binding); ok && sig.Name.Value == b.Name.Value {
					noBlank = true
				}
			}
		}
		p.element(start, ind+1, false, true, noBlank)
		p.decl(d, ind+1)
		if i < len(ds)-1 {
			p.write(",")
		}
		p.lastEnd = end
		p.trailing(end)
	}
	in, _ := p.tokenAfter(p.lastEnd, "in")
	p.element(in.Pos.Start, ind, false, false, true)
	p.write("in")
	p.lastEnd = in.Pos.Start + 2
	p.trailing(p.lastEnd)
	p.element(bodyStart, ind+1, false, false, true)
	p.expr(l.Expression, ind+1)
}

func (p *printer) chain(op *syntax.Operation, ind int) {
	// Hug: everything but a last operand that hugs fits on this line.
	if prefix, ok := p.hugPrefix(op); ok && p.col+p.hugWidth(op, prefix) <= Width {
		p.write(prefix)
		p.exprAt(op.Operands[len(op.Operands)-1], ind, operand)
		return
	}
	p.exprAt(op.Operands[0], ind, operand)
	for _, o := range op.Operands[1:] {
		start, end := span(o)
		p.element(start, ind+1, false, true, false)
		p.write(op.Operator + " ")
		p.exprAt(o, ind+1, operand)
		p.lastEnd = end
		p.trailing(end)
	}
}

func (p *printer) app(op *syntax.Operation, ind int) {
	args := op.Operands[1:]
	// Hug: the head and every argument but a last one that hugs fit here.
	if prefix, ok := p.hugPrefix(op); ok && p.col+p.hugWidth(op, prefix) <= Width {
		p.write(prefix)
		p.exprAt(args[len(args)-1], ind, arg)
		return
	}
	// Hanging: the head and the arguments that fit, then one per line.
	p.exprAt(op.Operands[0], ind, arg)
	broken := false
	for _, a := range args {
		start, end := span(a)
		if !broken {
			if s, ok := p.flat(a, arg); ok && p.fits(" "+s) && !p.commentsIn(p.lastEnd, start) {
				p.write(" " + s)
				p.lastEnd = end
				continue
			}
			broken = true
		}
		p.element(start, ind+1, false, false, true)
		p.exprAt(a, ind+1, arg)
		p.lastEnd = end
		p.trailing(end)
	}
}

// seq prints a broken list or tuple: filled when every element is flat, one
// element per line otherwise.
func (p *printer) seq(es []syntax.Expression, sep string, start, ind int) {
	if len(es) == 0 {
		p.write("[]")
		return
	}
	p.write("[")
	p.lastEnd = start + 1
	p.trailing(p.lastEnd)
	_, end := spanOf(es)
	flats := make([]string, len(es))
	fill := !p.commentsIn(start, end)
	for i, e := range es {
		s, ok := p.flat(e, top)
		// Filled only if every element fits on a line of its own.
		fill = fill && ok && (ind+1)*TabWidth+width(s)+1 <= Width
		flats[i] = s
	}
	if fill {
		p.newline(ind + 1)
		for i, s := range flats {
			piece := s
			if i < len(flats)-1 {
				piece += sep
			}
			if i > 0 {
				if p.fits(" " + piece) {
					piece = " " + piece
				} else {
					p.newline(ind + 1)
				}
			}
			p.write(piece)
		}
		_, p.lastEnd = span(es[len(es)-1])
		p.newline(ind)
		p.write("]")
		return
	}
	for i, e := range es {
		s, e2 := span(e)
		p.element(s, ind+1, false, true, i == 0)
		p.expr(e, ind+1)
		if i < len(es)-1 {
			p.write(sep)
		}
		p.lastEnd = e2
		p.trailing(e2)
	}
	close, _ := p.tokenAfter(p.lastEnd, "]")
	p.element(close.Pos.Start, ind, false, false, true)
	p.write("]")
}

func spanOf(es []syntax.Expression) (int, int) {
	a, _ := span(es[0])
	_, b := span(es[len(es)-1])
	return a, b
}
