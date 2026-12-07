package syntax

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// formatNumber renders a float literal the same way the value printer does.
func formatNumber(num float64) string {
	return strconv.FormatFloat(num, 'g', -1, 64)
}

// dumpast.go renders the AST (ast.go) as an indented tree. It is one of three
// inspection dumps (the others are the Core IR and the bytecode), reached by the
// --dump-ast flag; see main.go. The AST is the parser's faithful picture of the
// source, so this dump shows structure and literal values exactly as parsed — no
// resolution, slot, or capture information, because none exists yet. Positions are
// omitted: they are byte offsets, recoverable from the source, and only clutter
// the structure the dump is meant to expose.

// DumpAST renders the program body followed by every imported module's bindings,
// modules in sorted order for a stable result.
func DumpAST(program *Program, modules map[string]*Module) string {
	var sb strings.Builder
	sb.WriteString("; thunky AST\n\n")

	if len(program.Imports) > 0 {
		sb.WriteString("imports ")
		for i, name := range program.Imports {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(name.Value)
		}
		sb.WriteByte('\n')
	}
	sb.WriteString("program\n")
	writeASTExpr(&sb, program.Body, "", true)

	var names []string
	for name := range modules {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		mod := modules[name]
		if p := &mod.Internal; len(p.Types)+len(p.Aliases)+len(p.Signatures)+len(p.Bindings) > 0 {
			fmt.Fprintf(&sb, "\nmodule %s, internal\n", name)
			writeASTDecls(&sb, p, "", true)
		}
		fmt.Fprintf(&sb, "\nmodule %s\n", name)
		writeASTDecls(&sb, &mod.Decls, "", true)
	}
	return sb.String()
}

// writeASTDecls writes a binding list's declarations: types, aliases and
// signatures as one line each, then every binding with its expression tree.
// last says whether the final entry closes the enclosing tree level.
func writeASTDecls(sb *strings.Builder, d *Decls, prefix string, last bool) {
	total := len(d.Types) + len(d.Aliases) + len(d.Signatures) + len(d.Bindings)
	k := 0
	next := func() bool { k++; return last && k == total }
	for _, t := range d.Types {
		var ctors []string
		for _, c := range t.Ctors {
			ctor := c.Name.Value
			for _, f := range c.Fields {
				ctor += " " + TypeExprAtomString(f)
			}
			ctors = append(ctors, ctor)
		}
		astLine(sb, prefix, next(), "type %s = %s", declHead(t.Name, t.Params), strings.Join(ctors, " | "))
	}
	for _, a := range d.Aliases {
		astLine(sb, prefix, next(), "alias %s = %s", declHead(a.Name, a.Params), TypeExprString(a.Type))
	}
	for _, sig := range d.Signatures {
		astLine(sb, prefix, next(), "signature %s : %s", sig.Name.Value, TypeExprString(sig.Type))
	}
	for _, b := range d.Bindings {
		isLast := next()
		astLine(sb, prefix, isLast, "bind %s", b.Name.Value)
		nextPrefix := prefix + "│   "
		if isLast {
			nextPrefix = prefix + "    "
		}
		writeASTExpr(sb, b.Expression, nextPrefix, true)
	}
}

func declHead(name *Upper, params []*Name) string {
	s := name.Value
	for _, p := range params {
		s += " " + p.Value
	}
	return s
}

// astLine writes one tree node: prefix, a prong (├── or └──), and the node content.
func astLine(sb *strings.Builder, prefix string, isLast bool, format string, args ...any) {
	sb.WriteString(prefix)
	if isLast {
		sb.WriteString("└── ")
	} else {
		sb.WriteString("├── ")
	}
	fmt.Fprintf(sb, format, args...)
	sb.WriteByte('\n')
}

func writeASTExpr(sb *strings.Builder, expr Expression, prefix string, isLast bool) {
	switch e := expr.(type) {
	case *NumberLiteral:
		astLine(sb, prefix, isLast, "num %s", formatNumber(e.Value))

	case *StringLiteral:
		astLine(sb, prefix, isLast, "str %q", e.Value)

	case *Name:
		astLine(sb, prefix, isLast, "name %s", e.Value)

	case *QualifiedName:
		astLine(sb, prefix, isLast, "qualified %s.%s", e.Module, e.Value)

	case *Operation:
		if e.Operator == "" {
			astLine(sb, prefix, isLast, "apply")
		} else {
			astLine(sb, prefix, isLast, "operation %q", e.Operator)
		}
		nextPrefix := prefix
		if isLast {
			nextPrefix += "    "
		} else {
			nextPrefix += "│   "
		}
		for i, operand := range e.Operands {
			writeASTExpr(sb, operand, nextPrefix, i == len(e.Operands)-1)
		}

	case *Lambda:
		kind := "lambda"
		if e.Partial {
			kind = "partial lambda"
		}
		astLine(sb, prefix, isLast, "%s (%d case(s))", kind, len(e.Cases))
		nextPrefix := prefix
		if isLast {
			nextPrefix += "    "
		} else {
			nextPrefix += "│   "
		}
		for i, c := range e.Cases {
			caseIsLast := i == len(e.Cases)-1
			astLine(sb, nextPrefix, caseIsLast, "case #%d", i)
			casePrefix := nextPrefix
			if caseIsLast {
				casePrefix += "    "
			} else {
				casePrefix += "│   "
			}
			astLine(sb, casePrefix, false, "pattern")
			writeASTPattern(sb, c.Pattern, casePrefix+"│   ", true)
			astLine(sb, casePrefix, true, "body")
			writeASTExpr(sb, c.Expression, casePrefix+"    ", true)
		}

	case *Let:
		astLine(sb, prefix, isLast, "let (%d binding(s))", len(e.Bindings))
		nextPrefix := prefix
		if isLast {
			nextPrefix += "    "
		} else {
			nextPrefix += "│   "
		}
		writeASTDecls(sb, &e.Decls, nextPrefix, false)
		astLine(sb, nextPrefix, true, "in")
		writeASTExpr(sb, e.Expression, nextPrefix+"    ", true)

	case *TupleExpr:
		astLine(sb, prefix, isLast, "tuple (arity %d)", len(e.SubExpressions))
		nextPrefix := prefix
		if isLast {
			nextPrefix += "    "
		} else {
			nextPrefix += "│   "
		}
		for i, sub := range e.SubExpressions {
			writeASTExpr(sb, sub, nextPrefix, i == len(e.SubExpressions)-1)
		}

	case *List:
		astLine(sb, prefix, isLast, "list (%d element(s))", len(e.SubExpressions))
		nextPrefix := prefix
		if isLast {
			nextPrefix += "    "
		} else {
			nextPrefix += "│   "
		}
		for i, sub := range e.SubExpressions {
			writeASTExpr(sb, sub, nextPrefix, i == len(e.SubExpressions)-1)
		}

	case *ConRef:
		astLine(sb, prefix, isLast, "constructor %s", conRefString(e))

	case *Annot:
		astLine(sb, prefix, isLast, "annotation : %s", TypeExprString(e.Type))
		nextPrefix := prefix
		if isLast {
			nextPrefix += "    "
		} else {
			nextPrefix += "│   "
		}
		writeASTExpr(sb, e.Expr, nextPrefix, true)

	default:
		astLine(sb, prefix, isLast, "<unknown expression %T>", expr)
	}
}

func writeASTPattern(sb *strings.Builder, pattern Pattern, prefix string, isLast bool) {
	switch p := pattern.(type) {
	case *Name:
		astLine(sb, prefix, isLast, "var %s", p.Value)

	case *NumberLiteral:
		astLine(sb, prefix, isLast, "num %s", formatNumber(p.Value))

	case *Wildcard:
		astLine(sb, prefix, isLast, "wildcard")

	case *AsPattern:
		astLine(sb, prefix, isLast, "as %s", p.Name.Value)
		nextPrefix := prefix
		if isLast {
			nextPrefix += "    "
		} else {
			nextPrefix += "│   "
		}
		writeASTPattern(sb, p.Pattern, nextPrefix, true)

	case *TuplePattern:
		astLine(sb, prefix, isLast, "tuple-pattern (arity %d)", len(p.SubPatterns))
		nextPrefix := prefix
		if isLast {
			nextPrefix += "    "
		} else {
			nextPrefix += "│   "
		}
		for i, sub := range p.SubPatterns {
			writeASTPattern(sb, sub, nextPrefix, i == len(p.SubPatterns)-1)
		}

	case *ConPattern:
		astLine(sb, prefix, isLast, "constructor-pattern %s (%d field(s))", conRefString(p.Con), len(p.Args))
		nextPrefix := prefix
		if isLast {
			nextPrefix += "    "
		} else {
			nextPrefix += "│   "
		}
		for i, sub := range p.Args {
			writeASTPattern(sb, sub, nextPrefix, i == len(p.Args)-1)
		}

	default:
		astLine(sb, prefix, isLast, "<unknown pattern %T>", pattern)
	}
}

func conRefString(c *ConRef) string {
	if c.Module != "" {
		return c.Module + "." + c.Value
	}
	return c.Value
}

// TypeExprString renders a type expression in source syntax.
func TypeExprString(t TypeExpr) string {
	switch x := t.(type) {
	case *TFun:
		from := TypeExprString(x.From)
		if _, ok := x.From.(*TFun); ok {
			from = "(" + from + ")"
		}
		return from + " -> " + TypeExprString(x.To)
	case *TApp:
		s := typeNameString(x.Head)
		for _, a := range x.Args {
			s += " " + TypeExprAtomString(a)
		}
		return s
	default:
		return TypeExprAtomString(t)
	}
}

// TypeExprAtomString renders a type expression, parenthesized unless atomic.
func TypeExprAtomString(t TypeExpr) string {
	switch x := t.(type) {
	case *TName:
		return typeNameString(x)
	case *TVar:
		return x.Name
	case *THole:
		return "_"
	case *TTuple:
		parts := make([]string, len(x.Elems))
		for i, e := range x.Elems {
			parts[i] = TypeExprString(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	default:
		return "(" + TypeExprString(t) + ")"
	}
}

func typeNameString(n *TName) string {
	if n.Module != "" {
		return n.Module + "." + n.Name
	}
	return n.Name
}
