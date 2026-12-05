package syntax

import (
	"sort"

	"github.com/Castux/thunky/internal/source"
)

// resolve.go binds every use of a name to its definition. There are three
// namespaces, told apart by spelling and position:
//
//   - values: a lowercase name in an expression (a binding, a pattern variable,
//     or a builtin);
//   - constructors: an uppercase name in an expression or a pattern;
//   - types: an uppercase name in a type (a type declaration, an alias, or the
//     one built-in type, Number).
//
// Constructors and values never collide (their spellings differ), so they share
// one table per scope; types have their own. The outermost scope holds the
// builtin module (core/builtin.þ: Bool, List, String, and the primitives);
// every program and module then sees its own import clause, then its own
// declarations: each later scope shadows the earlier ones.
//
// List and string literals are sugar for the builtin List and Empty, wherever
// they are written. The facts are plain use → definition maps.

// BuiltinModule is the module every program and module imports implicitly. It
// declares the types the language depends on and, as bodiless signatures, the
// types of the primitives (KnownBuiltins).
const BuiltinModule = "builtin"

type ResolveKind uint8

const (
	ResolveLocal ResolveKind = iota
	ResolveModule
	ResolveBuiltin
)

type ResolutionFact struct {
	Kind   ResolveKind
	Def    Node    // The defining *Binding or *Name; nil for builtins
	Module *Module // Set if Kind == ResolveModule
}

// NumberType stands for the one built-in type in Types. It declares no
// constructors.
var NumberType = &TypeDecl{Name: &Upper{Value: "Number"}}

type Resolution struct {
	Errors int
	Uses   map[*Name]ResolutionFact
	Quals  map[*QualifiedName]*Binding
	Cons   map[*ConRef]*Ctor
	Types  map[*TName]Node // *TypeDecl (NumberType for Number) or *AliasDecl
	Sigs   map[*Binding]*Signature

	// Bool and List are builtin.Bool and builtin.List, known by identity: their
	// run-time representation is fixed (shared values for False and True, the
	// cons cell and the empty value for lists). ListCons and ListEmpty are
	// List's constructors, which list and string literals build.
	Bool                *TypeDecl
	List                *TypeDecl
	ListCons, ListEmpty *Ctor

	// Builtins maps each primitive's name to its signature in the builtin
	// module.
	Builtins map[string]*Signature

	// ModuleOf maps every module-level binding to its module.
	ModuleOf map[*Binding]*Module
}

type scope struct {
	node  Node
	binds map[string]Node // values and constructors
	types map[string]Node // types and aliases
}

type Resolver struct {
	program *Program
	modules map[string]*Module

	res      *Resolution
	imported map[string]bool
	stack    []*scope
	defining map[*Name]bool
	patterns map[Node]bool // every node inside a lambda case's pattern
}

func Resolve(program *Program, modules map[string]*Module) *Resolution {
	r := &Resolver{
		program: program,
		modules: modules,
		res: &Resolution{
			Uses:     make(map[*Name]ResolutionFact),
			Quals:    make(map[*QualifiedName]*Binding),
			Cons:     make(map[*ConRef]*Ctor),
			Types:    make(map[*TName]Node),
			Builtins: make(map[string]*Signature),
			Sigs:     make(map[*Binding]*Signature),
			ModuleOf: make(map[*Binding]*Module),
		},
		imported: make(map[string]bool),
		defining: make(map[*Name]bool),
		patterns: make(map[Node]bool),
	}
	r.run()
	return r.res
}

// KnownBuiltins lists the builtin value names.
var KnownBuiltins = []string{
	"add", "sub", "mul", "div", "fdiv", "mod", "fmod", "pow", "sqrt",
	"eq", "lt", "lte", "gte", "gt", "neq",
	"eval", "peek", "show", "write", "bwrite", "equal", "string", "hash", "stdin", "bstdin",
	"seq", "crash",
}

func (r *Resolver) errorf(msg string, pos source.SourcePos) {
	source.Log(msg, pos, source.SeverityError)
	r.res.Errors++
}

func (r *Resolver) pushScope(node Node) {
	r.stack = append(r.stack, &scope{node: node, binds: make(map[string]Node), types: make(map[string]Node)})
}

func (r *Resolver) popScope() {
	r.stack = r.stack[:len(r.stack)-1]
}

func (r *Resolver) currentScope() *scope {
	return r.stack[len(r.stack)-1]
}

func (r *Resolver) defineIn(table map[string]Node, name string, def Node, pos source.SourcePos) {
	if existing, ok := table[name]; ok {
		source.Log(name+" was already defined", pos, source.SeverityInfo)
		var existPos source.SourcePos
		if existing != nil {
			existPos = existing.FirstPos()
		}
		r.errorf("here", existPos)
		return
	}
	table[name] = def
}

func (r *Resolver) define(name string, def Node, pos source.SourcePos) {
	r.defineIn(r.currentScope().binds, name, def, pos)
}

// defineDecls declares a binding list's names in the current scope: its
// bindings, its types and aliases, and the constructors of its types.
func (r *Resolver) defineDecls(d *Decls) {
	s := r.currentScope()
	for _, b := range d.Bindings {
		r.defineIn(s.binds, b.Name.Value, b, b.Name.Pos)
		r.defining[b.Name] = true
	}
	for _, t := range d.Types {
		r.defineIn(s.types, t.Name.Value, t, t.Name.Pos)
		for _, c := range t.Ctors {
			r.defineIn(s.binds, c.Name.Value, c, c.Name.Pos)
		}
	}
	for _, a := range d.Aliases {
		r.defineIn(s.types, a.Name.Value, a, a.Name.Pos)
	}
}

// pairSignatures attaches each signature to the binding of the same name in the
// same list. A signature without a binding, or two for one name, is an error.
func (r *Resolver) pairSignatures(d *Decls) {
	byName := make(map[string]*Binding)
	for _, b := range d.Bindings {
		byName[b.Name.Value] = b
	}
	for _, sig := range d.Signatures {
		r.defining[sig.Name] = true
		b := byName[sig.Name.Value]
		if b == nil {
			r.errorf("signature for "+sig.Name.Value+" has no binding in the same list", sig.Name.Pos)
			continue
		}
		if prev, ok := r.res.Sigs[b]; ok {
			source.Log("second signature for "+sig.Name.Value, sig.Name.Pos, source.SeverityInfo)
			r.errorf("first one here", prev.Name.Pos)
			continue
		}
		r.res.Sigs[b] = sig
	}
}

func (r *Resolver) importModule(name string, pos source.SourcePos) {
	mod := r.modules[name]
	if mod == nil {
		r.errorf("module "+name+" was not loaded", pos)
		return
	}
	r.imported[name] = true
	r.pushScope(mod)
	s := r.currentScope()
	// An imported module's names were checked for duplicates where it is
	// defined; here they are simply made visible.
	for _, b := range mod.Bindings {
		s.binds[b.Name.Value] = b
	}
	for _, t := range mod.Types {
		s.types[t.Name.Value] = t
		for _, c := range t.Ctors {
			s.binds[c.Name.Value] = c
		}
	}
	for _, a := range mod.Aliases {
		s.types[a.Name.Value] = a
	}
}

// handleImports imports the explicit imports (the builtin module is already
// in the outermost scope).
func (r *Resolver) handleImports(imports []*Name) {
	for _, imp := range imports {
		r.defining[imp] = true
		r.importModule(imp.Value, imp.Pos)
	}
}

func (r *Resolver) resolveName(name *Name) {
	for i := len(r.stack) - 1; i >= 0; i-- {
		s := r.stack[i]
		if def, ok := s.binds[name.Value]; ok {
			kind := ResolveLocal
			var mod *Module
			if s.node == nil {
				kind = ResolveBuiltin
			} else if m, isMod := s.node.(*Module); isMod {
				kind = ResolveModule
				mod = m
			}
			r.res.Uses[name] = ResolutionFact{Kind: kind, Def: def, Module: mod}
			return
		}
	}
	r.errorf("no definition for "+name.Value, name.Pos)
}

func (r *Resolver) qualifiedModule(module string, pos source.SourcePos) *Module {
	if !r.imported[module] {
		r.errorf("module "+module+" was not imported", pos)
		return nil
	}
	return r.modules[module]
}

func (r *Resolver) resolveQualified(name *QualifiedName) {
	mod := r.qualifiedModule(name.Module, name.Start)
	if mod == nil {
		return
	}
	for _, b := range mod.Bindings {
		if b.Name.Value == name.Value {
			r.res.Quals[name] = b
			return
		}
	}
	r.errorf("no definition for "+name.Value+" in module "+name.Module, name.Start)
}

// lookupCtor finds the constructor a name means in the current scope, or nil.
func (r *Resolver) lookupCtor(name string) *Ctor {
	for i := len(r.stack) - 1; i >= 0; i-- {
		if def, ok := r.stack[i].binds[name]; ok {
			c, _ := def.(*Ctor)
			return c
		}
	}
	return nil
}

func moduleCtor(mod *Module, name string) *Ctor {
	for _, t := range mod.Types {
		for _, c := range t.Ctors {
			if c.Name.Value == name {
				return c
			}
		}
	}
	return nil
}

func (r *Resolver) resolveConRef(ref *ConRef) {
	if ref.Module != "" {
		mod := r.qualifiedModule(ref.Module, ref.Start)
		if mod == nil {
			return
		}
		if c := moduleCtor(mod, ref.Value); c != nil {
			r.res.Cons[ref] = c
			return
		}
		r.errorf("no constructor "+ref.Value+" in module "+ref.Module, NodePos(ref))
		return
	}
	if c := r.lookupCtor(ref.Value); c != nil {
		r.res.Cons[ref] = c
		return
	}
	r.errorf("no constructor named "+ref.Value, NodePos(ref))
}

func (r *Resolver) resolveTypeName(t *TName) {
	if t.Module != "" {
		mod := r.qualifiedModule(t.Module, t.Start)
		if mod == nil {
			return
		}
		for _, d := range mod.Types {
			if d.Name.Value == t.Name {
				r.res.Types[t] = d
				return
			}
		}
		for _, a := range mod.Aliases {
			if a.Name.Value == t.Name {
				r.res.Types[t] = a
				return
			}
		}
		r.errorf("no type "+t.Name+" in module "+t.Module, NodePos(t))
		return
	}
	for i := len(r.stack) - 1; i >= 0; i-- {
		if def, ok := r.stack[i].types[t.Name]; ok {
			r.res.Types[t] = def
			return
		}
	}
	r.errorf("no type named "+t.Name, NodePos(t))
}

func (r *Resolver) markPattern(p Pattern) {
	Traverse(p, func(n Node) { r.patterns[n] = true }, nil)
}

func (r *Resolver) getNamesInPattern(patt Pattern) []*Name {
	var names []*Name
	Traverse(patt, func(n Node) {
		if nm, ok := n.(*Name); ok {
			names = append(names, nm)
		}
	}, nil)
	return names
}

func (r *Resolver) run() {
	if !r.loadBuiltinModule() {
		return
	}
	r.resetToBuiltins()
	r.analyze(r.program)

	names := make([]string, 0, len(r.modules))
	for name := range r.modules {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		mod := r.modules[name]
		for _, b := range mod.Bindings {
			r.res.ModuleOf[b] = mod
		}
		r.resetToBuiltins()
		r.analyze(mod)
	}
}

// loadBuiltinModule checks the builtin module's shape and records what it
// declares: Bool, List and its constructors, and one signature per primitive.
func (r *Resolver) loadBuiltinModule() bool {
	mod := r.modules[BuiltinModule]
	if mod == nil {
		r.errorf("the builtin module was not loaded", source.SourcePos{})
		return false
	}
	errors := r.res.Errors
	if len(mod.Imports) > 0 || len(mod.Bindings) > 0 {
		r.errorf("the builtin module has only types, aliases and signatures", mod.FirstPos())
	}
	for _, t := range mod.Types {
		switch {
		case t.Name.Value == "Bool" && len(t.Params) == 0 && len(t.Ctors) == 2 &&
			t.Ctors[0].Name.Value == "False" && t.Ctors[1].Name.Value == "True" &&
			len(t.Ctors[0].Fields) == 0 && len(t.Ctors[1].Fields) == 0:
			r.res.Bool = t
		case t.Name.Value == "List" && len(t.Params) == 1 && len(t.Ctors) == 2 &&
			t.Ctors[0].Name.Value == "Empty" && t.Ctors[1].Name.Value == "List" &&
			len(t.Ctors[0].Fields) == 0 && len(t.Ctors[1].Fields) == 2:
			r.res.List = t
			r.res.ListEmpty, r.res.ListCons = t.Ctors[0], t.Ctors[1]
		}
	}
	if r.res.Bool == nil || r.res.List == nil {
		r.errorf("the builtin module must declare Bool = False | True and List a = Empty | List a (List a)", mod.FirstPos())
	}
	known := make(map[string]bool, len(KnownBuiltins))
	for _, b := range KnownBuiltins {
		known[b] = true
	}
	for _, sig := range mod.Signatures {
		switch {
		case !known[sig.Name.Value]:
			r.errorf(sig.Name.Value+" is not a primitive", sig.Name.Pos)
		case r.res.Builtins[sig.Name.Value] != nil:
			r.errorf("second signature for "+sig.Name.Value, sig.Name.Pos)
		default:
			r.res.Builtins[sig.Name.Value] = sig
		}
	}
	for _, b := range KnownBuiltins {
		if r.res.Builtins[b] == nil {
			r.errorf("the builtin module has no signature for the primitive "+b, mod.FirstPos())
		}
	}
	return r.res.Errors == errors
}

// resetToBuiltins starts a unit's scope stack with the outermost scope: the
// primitives, Number, and the builtin module's types and constructors.
func (r *Resolver) resetToBuiltins() {
	r.stack = nil
	r.imported = map[string]bool{BuiltinModule: true}
	r.pushScope(nil) // builtin scope
	s := r.currentScope()
	for _, b := range KnownBuiltins {
		s.binds[b] = nil
	}
	s.types["Number"] = NumberType
	mod := r.modules[BuiltinModule]
	for _, t := range mod.Types {
		s.types[t.Name.Value] = t
		for _, c := range t.Ctors {
			s.binds[c.Name.Value] = c
		}
	}
	for _, a := range mod.Aliases {
		s.types[a.Name.Value] = a
	}
}

func (r *Resolver) analyze(root Node) {
	Traverse(root, func(n Node) {
		switch node := n.(type) {
		case *Program:
			r.handleImports(node.Imports)
		case *Module:
			r.handleImports(node.Imports)
			r.pushScope(node)
			r.defineDecls(&node.Decls)
			if node.Name != BuiltinModule {
				r.pairSignatures(&node.Decls)
			} else {
				for _, sig := range node.Signatures {
					r.defining[sig.Name] = true
				}
			}
		case *Let:
			r.pushScope(node)
			r.defineDecls(&node.Decls)
			r.pairSignatures(&node.Decls)
		case *Lambda:
			r.pushScope(node)
		case *LambdaCase:
			r.pushScope(node)
			r.markPattern(node.Pattern)
			for _, name := range r.getNamesInPattern(node.Pattern) {
				r.define(name.Value, name, name.Pos)
				r.defining[name] = true
			}
		case *Name:
			if !r.defining[node] {
				r.resolveName(node)
			}
		case *QualifiedName:
			r.resolveQualified(node)
		case *ConRef:
			r.resolveConRef(node)
		case *TName:
			r.resolveTypeName(node)
		case *Wildcard:
			if !r.patterns[node] {
				r.errorf("_ is only allowed in a pattern", node.Pos)
			}
		case *AsExpr:
			r.errorf("as is only allowed in a pattern", NodePos(node))
		}
	}, func(n Node) {
		for len(r.stack) > 0 && r.currentScope().node == n {
			r.popScope()
		}
	})
}
