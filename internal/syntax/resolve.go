package syntax

import (
	"sort"

	"github.com/Castux/thunky/v2/internal/source"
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
// declarations.
//
// The builtin module and the imports form one flat layer: they do not shadow
// one another. A value or constructor name defined by several of them is
// overloaded; the resolver records every candidate (Overloads, ConOverloads)
// and the type checker picks the one the types allow, filling in Uses or Cons.
// A type name defined by several is an error: types are not chosen by type.
// A unit's own declarations, its lets and its lambda variables shadow the
// whole layer, as usual.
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

	// String is builtin.String, the alias string literals are typed with so
	// that messages name it; nil if the builtin module does not declare it.
	String *AliasDecl

	// Builtins maps each primitive's name to its signature in the builtin
	// module.
	Builtins map[string]*Signature

	// Overloads and ConOverloads hold the candidates of each unqualified use
	// of a name that several imports (or an import and the builtin module)
	// define. The type checker resolves them into Uses and Cons.
	Overloads    map[*Name][]ResolutionFact
	ConOverloads map[*ConRef][]*Ctor

	// BuiltinQuals maps each qualified builtin value (`builtin.add`) to a
	// synthetic unqualified name resolved to the builtin, which the later
	// passes treat like any use of it.
	BuiltinQuals map[*QualifiedName]*Name

	// ModuleOf maps every module-level binding to its module.
	ModuleOf map[*Binding]*Module
}

type scope struct {
	node     Node
	imported bool            // the builtin scope or an import: the flat layer
	binds    map[string]Node // values and constructors
	types    map[string]Node // types and aliases
}

type Resolver struct {
	program *Program
	modules map[string]*Module

	res      *Resolution
	imported map[string]bool
	stack    []*scope
	defining map[*Name]bool
	patterns map[Node]bool // every node inside a lambda case's pattern

	exportedTypes map[*Module]map[string]Node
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

			Overloads:    make(map[*Name][]ResolutionFact),
			ConOverloads: make(map[*ConRef][]*Ctor),
			BuiltinQuals: make(map[*QualifiedName]*Name),
			Sigs:         make(map[*Binding]*Signature),
			ModuleOf:     make(map[*Binding]*Module),
		},
		imported: make(map[string]bool),
		defining: make(map[*Name]bool),
		patterns: make(map[Node]bool),

		exportedTypes: make(map[*Module]map[string]Node),
	}
	r.run()
	return r.res
}

// KnownBuiltins lists the builtin value names.
var KnownBuiltins = []string{
	"add", "sub", "mul", "div", "fdiv", "mod", "fmod", "pow", "sqrt",
	"eq", "lt", "lte", "gte", "gt", "neq",
	"eval", "peek", "show", "write", "bwrite", "equal", "string", "hash", "stdin", "bstdin",
	"seq", "unreachable", "abort",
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
		r.errorf(name+" was already defined", pos)
		var existPos source.SourcePos
		if existing != nil {
			existPos = existing.FirstPos()
		}
		source.Log("here", existPos, source.SeverityInfo)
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
			r.errorf("second signature for "+sig.Name.Value, sig.Name.Pos)
			source.Log("first one here", prev.Name.Pos, source.SeverityInfo)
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
	s.imported = true
	// An imported module's names were checked for duplicates where it is
	// defined; here its interface is simply made visible.
	for _, b := range mod.Bindings {
		s.binds[b.Name.Value] = b
	}
	for _, t := range mod.Types {
		for _, c := range t.Ctors {
			s.binds[c.Name.Value] = c
		}
	}
	for name, def := range r.exported(mod) {
		s.types[name] = def
	}
}

// exported returns the type names an import of mod sees (Module.ExportedTypes),
// computed once per module.
func (r *Resolver) exported(mod *Module) map[string]Node {
	if t, ok := r.exportedTypes[mod]; ok {
		return t
	}
	t := mod.ExportedTypes()
	r.exportedTypes[mod] = t
	return t
}

// handleImports imports the explicit imports (the builtin module is already
// in the outermost scope).
func (r *Resolver) handleImports(imports []*Name) {
	for _, imp := range imports {
		r.defining[imp] = true
		r.importModule(imp.Value, imp.Pos)
	}
}

// lookup finds what name means in table (binds or types) of the current scope
// stack: the innermost definition outside the flat layer, or else every
// definition in it (deduplicated: a module imported twice is one candidate).
func (r *Resolver) lookup(name string, table func(*scope) map[string]Node) (defs []Node, scopes []*scope) {
	for i := len(r.stack) - 1; i >= 0; i-- {
		s := r.stack[i]
		def, ok := table(s)[name]
		if !ok {
			continue
		}
		if !s.imported {
			if len(defs) == 0 {
				return []Node{def}, []*scope{s}
			}
			continue
		}
		dup := false
		for j, d := range defs {
			if d == def && (def != nil || scopes[j].node == s.node) {
				dup = true
			}
		}
		if !dup {
			defs = append(defs, def)
			scopes = append(scopes, s)
		}
	}
	return defs, scopes
}

func binds(s *scope) map[string]Node { return s.binds }
func types(s *scope) map[string]Node { return s.types }

func factIn(s *scope, def Node) ResolutionFact {
	kind := ResolveLocal
	var mod *Module
	if s.node == nil {
		kind = ResolveBuiltin
	} else if m, isMod := s.node.(*Module); isMod {
		kind = ResolveModule
		mod = m
	}
	return ResolutionFact{Kind: kind, Def: def, Module: mod}
}

func (r *Resolver) resolveName(name *Name) {
	defs, scopes := r.lookup(name.Value, binds)
	var facts []ResolutionFact
	for i, def := range defs {
		if _, isCtor := def.(*Ctor); !isCtor {
			facts = append(facts, factIn(scopes[i], def))
		}
	}
	switch len(facts) {
	case 0:
		r.errorf("no definition for "+name.Value, name.Pos)
	case 1:
		r.res.Uses[name] = facts[0]
	default:
		r.res.Overloads[name] = facts
	}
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
	if name.Module == BuiltinModule {
		if _, ok := r.res.Builtins[name.Value]; ok {
			synthetic := &Name{Value: name.Value, Pos: name.Start}
			r.res.Uses[synthetic] = ResolutionFact{Kind: ResolveBuiltin}
			r.res.BuiltinQuals[name] = synthetic
			return
		}
	}
	for _, b := range mod.Bindings {
		if b.Name.Value == name.Value {
			r.res.Quals[name] = b
			return
		}
	}
	r.errorf(missingIn(mod, name.Value, "no definition for "+name.Value), name.Start)
}

// lookupCtors finds the constructors a name means in the current scope: one,
// or several from the flat layer.
func (r *Resolver) lookupCtors(name string) []*Ctor {
	defs, _ := r.lookup(name, binds)
	var ctors []*Ctor
	for _, def := range defs {
		if c, ok := def.(*Ctor); ok {
			ctors = append(ctors, c)
		}
	}
	return ctors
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
		r.errorf(missingIn(mod, ref.Value, "no constructor "+ref.Value), NodePos(ref))
		return
	}
	switch ctors := r.lookupCtors(ref.Value); len(ctors) {
	case 0:
		r.errorf("no constructor named "+ref.Value, NodePos(ref))
	case 1:
		r.res.Cons[ref] = ctors[0]
	default:
		r.res.ConOverloads[ref] = ctors
	}
}

func (r *Resolver) resolveTypeName(t *TName) {
	if t.Module != "" {
		mod := r.qualifiedModule(t.Module, t.Start)
		if mod == nil {
			return
		}
		if def := r.exported(mod)[t.Name]; def != nil {
			r.res.Types[t] = def
			return
		}
		r.errorf(missingIn(mod, t.Name, "no type "+t.Name), NodePos(t))
		return
	}
	defs, scopes := r.lookup(t.Name, types)
	switch len(defs) {
	case 0:
		r.errorf("no type named "+t.Name, NodePos(t))
	case 1:
		r.res.Types[t] = defs[0]
	default:
		names := ""
		for i, s := range scopes {
			if i > 0 {
				names += ", "
			}
			names += ScopeModuleName(s.node) + "." + t.Name
		}
		r.errorf("type "+t.Name+" is defined by several imports ("+names+"): qualify it", NodePos(t))
	}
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
		for _, b := range mod.AllBindings() {
			r.res.ModuleOf[b] = mod
		}
		r.resetToBuiltins()
		r.analyzeModule(mod)
	}
}

// analyzeModule resolves a module with let scoping: its private declarations
// in a scope over the imports, then its public ones in a scope over that. Both
// scopes belong to the module, so a use of either kind of binding is a
// module-level reference.
func (r *Resolver) analyzeModule(mod *Module) {
	r.handleImports(mod.Imports)
	r.pushScope(mod)
	// The public types, aliases and constructors are visible in the private
	// part too: a private helper of a public data type (json's parser and
	// Json) needs them, and a type cannot be re-exported under another name
	// the way a value can.
	r.defineDecls(&Decls{Types: mod.Types, Aliases: mod.Aliases})
	r.defineDecls(&mod.Private)
	r.pairSignatures(&mod.Private)
	r.analyzeDecls(&mod.Private)

	r.pushScope(mod)
	r.defineDecls(&mod.Decls)
	if mod.Name != BuiltinModule {
		r.pairSignatures(&mod.Decls)
	} else {
		for _, sig := range mod.Signatures {
			r.defining[sig.Name] = true
		}
	}
	r.analyzeDecls(&mod.Decls)
}

func (r *Resolver) analyzeDecls(d *Decls) {
	for _, list := range [][]Node{nodes(d.Types), nodes(d.Aliases), nodes(d.Signatures), nodes(d.Bindings)} {
		for _, n := range list {
			r.analyze(n)
		}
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
	if len(mod.Imports) > 0 || len(mod.AllBindings()) > 0 ||
		len(mod.Private.Types)+len(mod.Private.Aliases)+len(mod.Private.Signatures) > 0 {
		r.errorf("the builtin module has only types, aliases and signatures, all public", mod.FirstPos())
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
	for _, a := range mod.Aliases {
		if a.Name.Value == "String" && len(a.Params) == 0 {
			r.res.String = a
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
	s.imported = true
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

// ScopeModuleName names the module a flat-layer definition comes from.
func ScopeModuleName(node Node) string {
	if m, ok := node.(*Module); ok {
		return m.Name
	}
	return BuiltinModule
}

// missingIn words the error for a qualified name mod has no public definition
// of: "private to mod" when its private declarations define it.
func missingIn(mod *Module, name, missing string) string {
	p := &mod.Private
	private := false
	for _, b := range p.Bindings {
		private = private || b.Name.Value == name
	}
	for _, t := range p.Types {
		private = private || t.Name.Value == name
		for _, c := range t.Ctors {
			private = private || c.Name.Value == name
		}
	}
	for _, a := range p.Aliases {
		private = private || a.Name.Value == name
	}
	if private {
		return name + " is private to module " + mod.Name
	}
	return missing + " in module " + mod.Name
}
