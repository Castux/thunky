# Thunky — Language Reference

Thunky (also written Þunky) is a minimalistic, purely functional language with
lazy evaluation and static types. A whole program is a single expression,
functions are pure, evaluation is lazy throughout, and every program is
type-checked before it runs — with types inferred, so a program needs no
annotation at all.

## Contents

1. [Design principles](#1-design-principles)
2. [Running a program](#2-running-a-program)
3. [Programs and modules](#3-programs-and-modules)
4. [Lexical elements](#4-lexical-elements)
5. [Grammar](#5-grammar)
6. [Types](#6-types)
7. [Type declarations](#7-type-declarations)
8. [Signatures and annotations](#8-signatures-and-annotations)
9. [Expressions](#9-expressions)
10. [Operators](#10-operators)
11. [Lambdas and pattern matching](#11-lambdas-and-pattern-matching)
12. [Bindings: `let`](#12-bindings-let)
13. [Lists, strings, and other sugar](#13-lists-strings-and-other-sugar)
14. [Lazy evaluation](#14-lazy-evaluation)
15. [Built-in functions](#15-built-in-functions)
16. [Standard library](STDLIB.md)

---

## 1. Design principles

- **A program is an expression.** There are no statements. Running a program
  evaluates its single body expression; output happens only through the
  side-effecting builtins `peek`, `show`, `write`, and `bwrite`.
- **Static types, inferred.** Every program is checked with Hindley–Milner
  inference before it runs. A type error stops compilation, with a located
  message. Annotations are optional everywhere: a program with none is fully
  inferred and fully checked, and signatures only pin what was inferred
  ([§8](#8-signatures-and-annotations)).
- **Types are erased.** Nothing at run time depends on a type: no type
  classes, no type-directed dispatch. A program computes the same result with
  no, some or all of its signatures.
- **Few built-in types.** The only primitive type is `Number`. Tuples and
  functions are built in; everything else — `Bool`, `List`, `Maybe`, and the
  programmer's own types — is declared in Thunky
  ([§7](#7-type-declarations)).
- **Purity.** Functions have no mutable state and no side effects beyond the
  output builtins. A value, once bound, never changes.
- **No variables, only bindings.** Names are bound to expressions by `let … in`
  or by lambda patterns; they are never reassigned.
- **Pattern matching is fundamental.** Function application *is* pattern
  matching: every lambda matches its argument against a pattern, and a lambda
  with several cases chooses among them by matching. Every match must be total
  ([§11](#11-lambdas-and-pattern-matching)).
- **Laziness.** Expressions are evaluated as late as possible and only as far as
  needed. This makes infinite and self-referential data structures ordinary tools
  (see [§14](#14-lazy-evaluation)).

## 2. Running a program

```sh
thunky <path> [input]
```

Loads the file at `<path>`, loads the modules it imports, resolves names,
type-checks, lowers everything, and evaluates the program body on the G-machine.
Anything the program prints via `peek`, `show`, `write`, or `bwrite` appears on
standard output. A lexical, syntactic, name-resolution or type error is reported
with a located diagnostic and the program does not run; a run-time error is
reported with a source location and a reduction trace.

The optional `[input]` is a file that `stdin` and `bstdin` read from instead of
the process's standard input (byte-exact, so it works the same on every shell;
PowerShell has no `<` redirection). Without it they read standard input. More
than one input file is a command-line error (exit `2`); an unreadable one exits `1`.

Diagnostics go to **standard error**, so a program's output can be redirected on
its own: `thunky prog.þ > out.txt` puts only what the program printed in the
file. The exit code is `0` on success, `1` for any error in the program (compile
or run time), `2` for a bad command line, and `70` for a failed assertion inside
the compiler — that last one is a bug in Thunky and asks to be reported.

`thunky --help` lists the flags. `--dump-types` prints the inferred type of
every binding of the program, and of the modules it imports explicitly, as
signature lines ready to copy into the source ([§8](#8-signatures-and-annotations)).
The other stage dumps are `--dump-ast`, `--dump-core` and `--dump-bytecode`;
`--to-file` writes any of them beside the program. `thunky --version` reports
the build.

**Module search order.** For each import `name`, the runtime looks for
`name.th` (or `name.þ`) in, in order: the **directory holding the program being
run**, then the **current working directory**, then the standard library
embedded in the binary (see [§16](STDLIB.md)). A program can
therefore be shipped with its helper modules beside it and run by path from
anywhere — `thunky some/where/prog.þ` resolves `import helper` to
`some/where/helper.th`.

A local file always shadows the built-in module of the same name, which
includes the program itself: a program stored as `json.þ` shadows the `json`
library for its own run.

In the browser there is no filesystem to search, so the embedded library is all
that resolves by default; the playground supplies a program's local modules to
the runtime explicitly, and those are searched first, in the same order.

## 3. Programs and modules

A *program* is an optional import clause followed by a single expression:

```thunky-static
import math, mymodule in
  <expression>
```

A *module* is a file named `<name>.th` (or `<name>.þ`) that begins with an
optional import clause, then the keyword `module`, then a comma-separated list
of declarations: bindings, signatures, and type and alias declarations. Every
declaration in a module is public:

```thunky-static
import math in

module

type Shape = Circle Number | Rect Number Number,

area : Shape -> Number,
area = { Circle r -> mul 3.14159 (mul r r), Rect w h -> mul w h },

double = x -> mul 2 x
```

**The builtin module.** Every program and module implicitly imports one
module, `builtin` (`core/builtin.þ`). It declares the types the language itself
depends on — `Bool`, `List` and `String`, which comparisons return and literals
build — and holds the signatures of the builtins ([§15](#15-built-in-functions)).
`True`, `Empty`, `List`, `[1; 2]` and `eq` therefore need no import. Every
library module is imported explicitly, `core`, `list` and `maybe` included:
`map`, `if` and `Some` need their module.

Imports make the names of the imported module's declarations available
**unqualified** in the importing unit: its bindings, its types and aliases, and
its constructors. They can also be reached **qualified** as `module.name` (a
value) or `module.Name` (a type or a constructor), but only for the modules
explicitly listed in the `import` clause (and `builtin.Name`, which is always
available) — a module loaded transitively (because another module imports it)
is not in scope by either form. The qualified form always reaches the
intended declaration.

**Overloaded names.** The builtin module and the imports form one flat layer:
they do not shadow one another, and their order does not matter. A value or
constructor that several of them define is *overloaded*, and an unqualified use
of it is resolved by type: the type checker keeps the candidates whose type fits
the use, and chooses when one is left. The choice is made at the end of the
binding group the use is in, after its signature (if any) has been checked, so
a signature decides the choices inside its binding, point-free ones included:

```thunky-static
import list, set in
let
  dropZeros : List Number -> List Number,
  dropZeros = removeAll 0 *> remove 0  -- list.remove or set.remove?
in …                                    -- the signature decides: list's
```

A choice still open at the end of a `let` group waits for the uses of the
binding; at the top level (a module binding, or the program), it is an error —
"`remove` is ambiguous here", with the candidates that fit — fixed by qualifying
the name or adding a signature. No candidate fitting is an ordinary type error,
which lists them all. Two imports defining a name with the same type therefore
never silently replace one another: every use is ambiguous until qualified.
Type names are not chosen by type: a type defined by several imports must be
qualified wherever it is used.

Above the flat layer, scoping is lexical as usual: a unit's own declarations
shadow every import and the builtin module (inside a module, its own `add` is
the one meant), and `let` bindings and pattern variables shadow everything
outside them.

Overloading is deliberately limited to the flat layer: one binding list cannot
define a name twice, even at different types. That keeps three properties:
every program type-checks without signatures; a use is resolved only when a
single candidate fits, never by a hidden priority between overlapping ones;
and qualifying a name (`vec2.add`) always resolves it. A type and its
operations therefore go in a module of their own, which serves as its
namespace (`vec2`, `vector`, `matrix`).

```thunky-static
import list, mod2 in
  show mod2.foo            -- qualified access; mod2 must be in the import clause
```

An import the unit never uses — nothing it declares is named, qualified or
not, as a value, a constructor or a type — draws a warning:

```text
prog.þ:1:14: warning: module text is imported but not used
```

A warning does not stop compilation. With overloading, a module counts as used
only where a use was resolved to it, not where it merely offered a candidate.

Modules may import one another, and **circular imports are permitted** — each
module is loaded exactly once regardless of import order, and because all module
bindings are created before any is evaluated, mutually recursive definitions across
modules resolve correctly. The type checker treats the module bindings of the
whole program as one graph for the same reason ([§6](#6-types)).

The standard library modules are ordinary modules embedded in the binary; see
[§16](STDLIB.md) for the full catalogue.

## 4. Lexical elements

Source must be UTF-8. Whitespace separates tokens but is otherwise insignificant.

- **Comments** start with `--` and run to the end of the line.
- **Identifiers** match `[a-zA-Z_][a-zA-Z0-9_]*`. One global rule splits them:
  an identifier with an **uppercase initial** names a type or a constructor,
  everywhere; any other identifier names a value, a module or a type variable.
  A value name may end in **`!`** (`head!`), the mark of a partial function
  ([§11](#partial-functions-the--mark)).
- **`_`** alone is the wildcard in a pattern and the hole in a type.
- **Keywords** are reserved and may not be used as identifiers: `let`, `in`,
  `module`, `import`, `type`, `alias`, `as`.
- **Numbers** match `[0-9]+(\.[0-9]+)?`. There is a single numeric type; integer
  and fractional literals both denote it. A literal too large for a 64-bit float
  is a lexical error.
- **Strings** are enclosed in matching single quotes `'…'` or double quotes
  `"…"`. A string denotes a list of its Unicode code points (see
  [§13](#13-lists-strings-and-other-sugar)). A string cannot contain its own
  quote character.
- **Symbols**: `->`, `<*`, `*>`, `>`, `<`, `.`, `=`, `,`, `;`, `:`, `|`, `(`,
  `)`, `{`, `}`, `[`, `]`. The multi-character symbols are matched before their
  prefixes.

## 5. Grammar

The grammar is a [Parsing Expression Grammar](https://en.wikipedia.org/wiki/Parsing_expression_grammar).
Terminals `Name` (a lowercase identifier), `ConName` (an uppercase one),
`Number`, and `String` are as defined in [§4](#4-lexical-elements).

**This grammar is the authoritative definition of the syntax.** The sections that
follow explain and illustrate it, but they introduce no syntax beyond what is
written here — there are no hidden forms in the prose.

```ebnf
Program  := Import? Expr
Module   := Import? 'module' DeclList

Import   := 'import' Name ( ',' Name )* 'in'
DeclList := Decl ( ',' Decl )*
Decl     := Binding | Signature | TypeDecl | AliasDecl
Binding  := Name '=' Expr
Signature := Name ':' Type

TypeDecl  := 'type' ConName Name* '=' Ctor ( '|' Ctor )*
Ctor      := ConName TypeAtom*
AliasDecl := 'alias' ConName Name* '=' Type

Type     := TypeApp ( '->' Type )?
TypeApp  := TypeName TypeAtom* | TypeAtom
TypeAtom := TypeName | Name | '_' | '(' Type ')'
          | '[' Type ( ',' Type )+ ']'
TypeName := ConName | Name '.' ConName

Expr   := Let | Lambda | Operation
Let    := 'let' DeclList 'in' Expr
Lambda := Pattern '->' Expr

Operation :=
    Operand ( '>'  Operand )* |
    Operand ( '<'  Operand )* |
    Operand ( '*>' Operand )* |
    Operand ( '<*' Operand )*
Operand     := Application | AtomicExpr
Application := AtomicExpr+

AtomicExpr := QualifiedName | Name | ConRef | Number | String
            | Tuple | List | Lambda | '(' Expr ')' | '(' Expr ':' Type ')'
QualifiedName := Name '.' Name
ConRef        := ConName | Name '.' ConName

Tuple      := '[' Expr ( ',' Expr )+ ']'
List       := '[' ']' | '[' Expr ( ';' Expr )* ';'? ']'
Lambda     := LambdaCase | '{' LambdaCase ( ',' LambdaCase )* '}'
LambdaCase := Pattern '->' Expr

Pattern  := ConRef PatAtom* ( 'as' Name )? | PatAtom ( 'as' Name )?
PatAtom  := Name | '_' | Number | ConRef | '(' Pattern ')'
          | '[' Pattern ( ',' Pattern )+ ']'
```

Notes:

- There is **no operator precedence among the four operators**, and they may not
  be mixed within a single chain. Use parentheses to combine different operators.
- Application binds tighter than any operator: in `f x > g`, `f x` is applied
  first.
- A `Pattern` is syntactically a restricted `Expr`. The parser parses the
  left-hand side of a `->` as an expression and then checks that it is a legal
  pattern; this is why tuple patterns and tuple expressions look identical.
- **The separator alone decides list against tuple**: any comma makes a tuple
  (of at least two fields), otherwise it is a list. `[]` is the empty list and
  `[a]` a one-element list; a trailing `;` is accepted (`[a;]`).
- `as` binds loosest in a pattern: `List h t as l` names the whole list.
  Nested constructor patterns and `as` inside a constructor argument need
  parentheses: `Some (Some x)`, `Some (List h t as l)`.
- `module.name` is a value and `module.Name` a type or constructor.

## 6. Types

The type language has five forms; every other type is declared in Thunky
([§7](#7-type-declarations)):

```text
Number              the one primitive
[A, B, …]           a tuple: structural, two fields or more
A -> B              a function; -> associates to the right
T A1 … An           a named type applied to its arguments: List Number, Maybe a
a, key, elem        a type variable: any lowercase name
```

In signatures and annotations, `_` is a **hole**: a part of the type left for
inference to fill in ([§8](#8-signatures-and-annotations)).

At run time a value is a number, a tuple, a function (a lambda, builtin,
constructor or composition), or a value of a declared type, built by one of its
constructors. Functions are first-class values. Types are erased: nothing at
run time records a value's type.

### Inference

Every binding's type is inferred (Hindley–Milner, with let-polymorphism):

- **Every `let` and module binding is generalized**, so a binding that does not
  care about part of its argument's type works at every type. There is no
  value restriction (nothing is mutable) and no monomorphism restriction (there
  are no type classes, so generalizing never turns a value into a function and a
  polymorphic constant such as `emptyList = []` stays shared and memoized).
- One compiled body serves every type a polymorphic binding is used at: values
  are uniform at run time.
- **Binding groups.** The bindings of a `let`, and the module bindings of the
  whole program, are mutually recursive. The checker splits them into strongly
  connected components of the reference graph, checks those in dependency order
  and generalizes after each. Recursion inside one component is monomorphic: a
  function that calls itself at a different type needs a signature
  ([§8](#8-signatures-and-annotations)).
- Each lambda case binds its pattern's variables monomorphically in its body.

```
let
  twice = x -> [x, x],
  map2 = f -> { Empty -> [], List h t -> List (f h) (map2 f t) }
in
  [map2 twice [1; 2], map2 twice "ab"]
```

Here `twice : a -> [a, a]` and `map2 : (a -> b) -> List a -> List b`, used at
both `Number` and `String` in the body.

### Equivalence and conversion

Two types of the same shape are interchangeable only when they are literally the
same type:

- **Aliases are the same type.** `alias String = List Number` makes a `String`
  a `List Number`: every list function applies to strings.
- **Tuples are structural.** `[Number, String]` is one type wherever it is
  written.
- **Declared types are nominal.** After `type UserId = UserId Number` and
  `type OrderId = OrderId Number`, the two are distinct and neither is a
  `Number`. Keeping them apart is the reason to declare them.
- **Conversion is an ordinary function**: `{ UserId n -> OrderId n }`.

### Booleans

`Bool` is declared in the builtin module as `type Bool = False | True`. The comparison
builtins return it, `if` takes it, and a lambda branches on it by matching its
constructors: `{ True -> …, False -> … }`. Like every constructor, they print
as written: `show (eq 1 1)` prints `True`.

### What can still fail at run time

A well-typed program can still stop on: an explicit `crash`, `unreachable` or
`abort` ([§11](#partial-functions-the--mark): the `!` mark tracks `crash`),
`div`/`mod` by zero, a number that
is not a code point given to `write` or not a byte given to `bwrite`, or invalid
UTF-8 on `stdin`. Matches are total, so a failed match is impossible; `equal`
and `hash` on functions keep their identity semantics.

## 7. Type declarations

A binding list (a `let` or a module) may declare types:

```thunky-static
type Bool = False | True,                        -- in core
type List a = Empty | List a (List a),           -- in list
alias String = List Number,                      -- in list
type Maybe a = None | Some a,                    -- in maybe
type Tree a = Leaf | Node (Tree a) a (Tree a),
type Json = JNull | JBool Bool | JNumber Number | JString String
          | JArray (List Json) | JObject (List [String, Json]),
alias Table k v = List [k, v]
```

`type` declares a **nominal algebraic type**: its name, its parameters, and its
constructors separated by `|`, each with its positional field types. `alias`
declares a **synonym**, expanded wherever it is used; it is a separate keyword
because `type Point = Point` would otherwise be ambiguous between a synonym and
a one-constructor type. Every variable on the right must be a parameter on the
left; a recursive alias is an error (declare a type instead). A named type
must be applied to exactly its parameters; there are no higher kinds.

An alias is transparent to the checker, but messages and `--dump-types` name a
type as it was written where it came from: a signature's `Vector` prints as
`Vector`, a string literal as `String`, and a variable shows the alias of the
type it was inferred from. An error message ends with the definition of each
alias it shows, `(Vector = List Number)`. Two aliases of one type are not told
apart: a `Vector` passed where a `String` is expected is accepted.

### Constructors

Each constructor is a curried function of its fields, or a plain value when it
has none. Fields are lazy, exactly like tuple fields:

```thunky-static
Circle : Number -> Shape
Rect   : Number -> Number -> Shape
List   : a -> List a -> List a
Empty  : List a
Node   : Tree a -> a -> Tree a -> Tree a
Leaf   : Tree a
```

A constructor may be partially applied, mapped and piped like any function:

```
import list, maybe in
let type Shape = Circle Number | Rect Number Number in
show [map (Rect 1) [2; 3], [1; 2] > map Some]
```

A constructor may share its type's name, as `List` does: types and constructors
live in separate namespaces — in a type, `List` is the type; in an expression or
a pattern, it is the constructor.

Types and constructors are scoped exactly like value bindings: a module's
declarations are importable, available unqualified, and reachable as
`module.Name` when two imports clash; a `let`'s are visible in its bindings and
body. Nothing special applies to the names `List`, `Empty` or `True`: a local
declaration shadows the builtin module's; an import that also defines `Empty`
overloads it, and each use of `Empty` is the one its type calls for
([§3](#3-programs-and-modules)); `builtin.Empty` always names the list's.

`show` prints a constructor value as it would be written, parenthesizing
compound fields and negative numbers: `Some 3`, `Node Leaf 1 Leaf`,
`Some (Some (-2))`. `equal` and `hash` take the constructor into account.

## 8. Signatures and annotations

A **signature** is its own entry in a binding list, `name : Type`, placed
anywhere in the same `let` or module list as the binding it describes. A
signature without a binding, or two signatures for one name, is an error.

```thunky-static
module

map : (a -> b) -> List a -> List b,
map = f -> { Empty -> [], List h t -> List (f h) (map f t) },

length : List a -> Number,
length = { Empty -> 0, List _ t -> add 1 (length t) },

parse : String -> Maybe [_, String],      -- partial: _ is inferred
parse = …
```

**Meaning.** A signature requires the definition to be at least as general as
the declared type. Its type variables are **rigid**: `f : a -> a` must work for
every `a`, so `f = x -> add x 1` is rejected. A signature can only make a
binding's type equal to or more specific than the inferred one: adding
signatures never changes what a program computes, only what it accepts.

**Holes.** `_` in a type is filled in by inference, so a signature can be
pinned one part at a time. A hole may become a concrete type; a type variable
may not, since it promises polymorphism.

**Polymorphic recursion.** A binding whose signature has no hole enters the
environment with its declared type before its body is checked. Recursion
through it is therefore polymorphic, which a function on a nested type needs:

```
let
  type Nest a = Flat a | Deep (Nest [a, a]),
  depth : Nest a -> Number,
  depth = { Flat _ -> 0, Deep n -> add 1 (depth n) }
in
  depth (Deep (Deep (Flat [[1, 2], [3, 4]])))
```

**Scoped type variables.** A signature's variables scope over its binding's
body, so a local helper can be annotated in terms of them. Within that body,
`a` in an inner signature is the outer `a`, not a fresh one:

```
import list in
let
  pairWith : a -> List b -> List [a, b],
  pairWith = x -> ys -> let
    tag : b -> [a, b],
    tag = y -> [x, y]
  in map tag ys
in
  pairWith 0 "ab"
```

**Annotations.** `(e : T)` annotates any expression in place. It is checked
and erased. Its type's own variables are rigid and quantified over that one
annotation; variables in scope from an enclosing signature keep their meaning.

```
show ([] : List Number)
```

**Write first, pin later.** `thunky --dump-types prog.þ` prints every
binding's type — top-level and local, with its location — as signature lines
ready to paste in or correct. A binding that already has a signature prints as
declared.

## 9. Expressions

### Atomic expressions

- **Number literal** — e.g. `42`, `3.14`.
- **String literal** — e.g. `"hi"`, denoting a `String`, a list of code points.
- **Name** — a reference to a binding (from a `let`, a lambda pattern, an import,
  or a builtin). A name must be bound; an unbound name is a compile-time error.
- **Qualified name** — `module.name`, a binding of a module in scope.
- **Constructor** — `Some`, `Empty`, `module.Name`.
- **Tuple** — `[e1, e2, …]`, two fields or more.
- **List** — `[]`, `[e]`, `[e1; e2; …]`: sugar for the `List` and `Empty`
  constructors (see [§13](#13-lists-strings-and-other-sugar)).
- **Lambda** (brace form) — `{ pattern -> body, … }`, a lambda with one or more
  cases written in braces (see [§11](#11-lambdas-and-pattern-matching)).
- **Parenthesized expression** — `( e )`, grouping only. Parentheses do **not**
  form tuples.
- **Annotated expression** — `( e : T )` ([§8](#8-signatures-and-annotations)).

> **Brackets vs. parentheses.** `( … )` only groups. `[ … ]` builds tuples (with
> `,`) or lists (with `;`, or a single element, or none). `{ … }` is the brace
> form of lambda.

### Application

Functions are applied by juxtaposition: `f x`. Application is left-associative,
so `f a b c` means `((f a) b) c`. Combined with currying (a function returning a
function), this gives multi-argument functions and partial application:

```
let add3 = x -> y -> z -> add x (add y z) in
  add3 10 20 30                     -- 60
```

```
let addFive = add 5 in addFive 10   -- 15  (partial application)
```

## 10. Operators

Thunky has four binary operators, all concerning function application or
composition. They come in two symmetrical pairs — *pipe* (which applies to a
value present in the chain) and *compose* (which builds a new function) — each
pair pointing in either direction.

| Operator | Name | `a OP b OP c` is | Direction |
|----------|------|------------------|-----------|
| `>` | pipe right | `c (b a)` | value flows left → right |
| `<` | pipe left | `a (b c)` | value flows right → left |
| `*>` | compose right | `\x -> c (b (a x))` | `a` runs first |
| `<*` | compose left | `\x -> a (b (c x))` | `c` runs first |

`>` (pipe right) threads a value through a sequence of functions and reads in
evaluation order; `<` (pipe left) is ordinary application written with the
function on the left, useful for removing parentheses; `*>` and `<*` build a new
function by composition without a value yet present, in the forward and
mathematical directions respectively.

None of the four may be mixed with another in the same chain without parentheses,
and application binds tighter than all of them. The pipe operators associate so
that the value flows through the chain in the named direction; the compose
operators associate to the right.

```
show (5 > add 1 > mul 2)          -- 12 : mul 2 (add 1 5)
```

```
show (mul 2 < add 1 < 5)          -- 12 : mul 2 (add 1 5)
```

```
show ((add 1 *> mul 2) 5)         -- 12 : add 1 first, then mul 2
```

```
show ((add 1 <* mul 2) 5)         -- 11 : mul 2 first, then add 1
```

A type error in a pipe is reported at the stage that does not accept the value
flowing into it.

## 11. Lambdas and pattern matching

### Lambda

A lambda is `pattern -> body`. All functions are anonymous; bind one to a name
with `let` if you want to refer to it.

```
let increment = x -> add x 1 in increment 10    -- 11
```

The body extends as far right as possible, so `x -> y -> e` is
`x -> (y -> e)`.

### Patterns

A pattern decides whether a value is accepted and what names it binds:

| Pattern | Matches | Type |
| --- | --- | --- |
| `x` | anything, binds `x`, forces nothing | any |
| `_` | anything, binds nothing, may repeat | any |
| `42` | that number | `Number` |
| `[p1, …, pn]`, n ≥ 2 | a tuple, each field against its pattern | `[A1, …, An]` |
| `C p1 … pn` | constructor `C` with every field matched | the declared type |
| `Empty`, `List p q` | the empty list, a non-empty list | `List a` |
| `[]`, `[p]`, `[p1; …; pn]` | a list of exactly that length, each element against its pattern | `List a` |
| `"abc"` | exactly that string | `String` |
| `True`, `False` | the two booleans | `Bool` |
| `p as x` | what `p` matches, also binding the whole value to `x` | that of `p` |

- A **name** pattern does not force the value (see [§14](#14-lazy-evaluation)).
- A **number** pattern forces the argument to a number and compares.
- A **tuple** or **constructor** pattern forces the argument only far enough to
  see its constructor; the fields stay unforced unless a nested pattern forces
  them.
- A **list or string literal** pattern is sugar for the list constructors:
  `[p; q]` is `List p (List q Empty)`, `"ab"` is `List 97 (List 98 Empty)`.
  They always mean the builtin `List` and `Empty`, whatever those names mean
  where the pattern is written, and mix freely with constructor patterns:
  `List 47 rest` matches a string starting with `/`. A match on strings, like
  one on numbers, needs a case for the rest.
- The pattern `List h t` matches only a non-empty list, even though it reads
  like the type's name.

Patterns nest to any depth, and may mix matching with binding at each level:

```
([a, [b, c]] -> add a (add b c)) [1, [2, 3]]   -- 6; a tuple pattern inside a tuple pattern
```

```
{
  [0, n] -> n,                         -- a number pattern nested in a tuple pattern
  [m, n] -> add m n
} [0, 7]                               -- 7
```

```
{ List x (List y _) -> add x y, _ -> 0 } [1; 2; 3]   -- 3: the first two elements
```

Names introduced by a pattern shadow outer bindings of the same name within the
body.

### Multiple-case lambda

A lambda can be written with braces to give it multiple cases, each with its own
pattern. The cases are comma-separated:

```thunky-static
{ pattern1 -> body1, pattern2 -> body2, … }
```

When applied, the argument is matched against each case's pattern in order; the
first case that matches is chosen and its body returned. Every case has the same
argument type and the same result type.

```
{ 0 -> 1, 1 -> 0, n -> add n 100 } 7    -- 107; 0↦1, 1↦0, otherwise +100
```

```
let last = {
  List x Empty -> x,
  List _ t     -> last t,
  Empty        -> 0
} in last [3; 4; 5]                      -- 5
```

Cases that would otherwise nest flatten into one match over a tuple of the
values involved. Sub-patterns are tried left to right and cases top to bottom,
so the flat form forces exactly what the nested form would, in the same order:

```
import maybe in
let both = a -> b -> [a, b] > {
  [Some x, Some y] -> Some (add x y),
  [None, _] -> None,
  [_, None] -> None
} in show [both (Some 1) (Some 2), both None (Some 2)]
```

### Exhaustiveness

**Every match must be total.** A lambda that does not cover its argument type,
or that has a case no value can reach (the cases before it match everything it
matches), is a compile-time error. The check (Maranget's algorithm) works on the
whole pattern matrix, so it understands flattened tuple matches as well as
nested ones, and its message names a missing case. A match on numbers always
needs a catch-all case, since the number domain is infinite.

A **deliberate failure** is written as a case whose body calls the builtin
`crash : String -> a`. Because `crash` returns any type, it fits wherever the
missing case's result would go, and like everything else it runs only if that
case is reached and forced. It stops the program with the message, the source
position and the reduction trace:

```thunky-static
head! = {
  List h _ -> h,
  Empty -> crash "head!: empty list"
}
```

### Partial functions: the `!` mark

Every match is exhaustive, but a case can still be left *unhandled* on
purpose, by ending it in `crash`: `head!` does not handle the empty list. The
`!` mark makes that visible. A **named binding** — a module binding or a `let`
binding — **is partial** when its definition mentions `crash` or a partial
binding anywhere inside it. **A partial binding must be named with a trailing
`!`, and a binding so named must be partial**; the compiler reports either
mismatch:

```text
first can crash (through crash): name it first!
second can crash (through list.head!): name it second!
safe! cannot crash: name it safe
```

So `!` in a name means "this contains cases nobody handled, assumed not to
happen" — an unvalidated input, typically. The library follows the rule:
`head` returns a `Maybe`, `head!` crashes on the empty list.

There are three ways to stop a program, and only the first one is unhandled:

| | Meaning | Marks its caller | Prints |
| --- | --- | --- | --- |
| `crash msg` | a case left unhandled, assumed not to happen | yes | the message, its location and the reduction trace: a bug if it fires |
| `unreachable msg` | a case that cannot happen, though no coverage check can see why (an index already checked, a stream known to be infinite) | no | "reached the unreachable: …", location, trace: a bug if it fires |
| `abort msg` | a case *handled* by deciding to stop: input the program validated and refuses | no | only the message; exit status 1 |

A program that validates its input with `abort` and matches every case stays
free of `!`:

```
import list, maybe, text in
let
  number = s -> text.toNumber s > orAbort (prepend "not a number: " s)
in
  show (list.sum (map number ["3"; "4"; "5"]))   -- 12; with "x5" in the list: not a number: x5
```

`maybe.orAbort msg` and `result.orAbort` do the unwrapping. `abort` is allowed
anywhere, but a library should not decide to end the program: it returns a
`Maybe` or a `Result`, or offers a `!` form, and leaves the decision to its
caller.

- Pattern variables are free; the mark propagates through every named binding.
  A program's body has no name and is not checked.
- A function passed as an argument is blamed where it is named: `map head! l`
  makes the binding that writes it partial; `map` stays total.
- The mark means "may crash *when its value is forced*": under laziness,
  `let x! = head! [] in 0` does not crash. It applies to plain values too: a
  value computed from `toNumber! stdin` is partial.
- The check is conservative: `if (isEmpty l) 0 (head! l)` cannot crash but is
  marked. Write the match it stands for (`{ [] -> 0, List h _ -> h }`), use a
  total form (`headOr 0 l`), or `unreachable` for a case the check cannot see.
- The builtins' own run-time errors (division by zero, an invalid byte for
  `bwrite`, hashing a function) are not tracked.

## 12. Bindings: `let`

```thunky-static
let decl1, decl2, … in body
```

`let` binds names within `body`. Its declarations are bindings (`name = expr`),
signatures (`name : Type`), and type and alias declarations. Bindings in one
`let` are **mutually visible**: each right-hand side may refer to any name in
the group, including itself. Because of laziness this enables recursion, mutual
recursion, and self-referential data. Every binding is generalized
([§6](#6-types)).

```
let
  a = 5,
  b = 6
in
  show (add a b)                       -- 11
```

```
let
  fact = { 1 -> 1, n -> mul n (fact (sub 1 n)) }
in
  show (fact 5)                        -- 120
```

Inner bindings shadow outer ones:

```
let a = 10 in
  let a = 20 in
    show a                             -- 20
```

A self-referential lazy structure is an ordinary definition:

```
import list in
let fibonacci = prepend [1; 1] (zipWith add fibonacci (drop 1 fibonacci)) in
  show (take 10 fibonacci)             -- [1; 1; 2; 3; 5; 8; 13; 21; 34; 55]
```

## 13. Lists, strings, and other sugar

### Lists

`List` is an ordinary declared type, in the builtin module:

```thunky-static
type List a = Empty | List a (List a)
```

List literals are sugar for its constructors:

| Expression | Means | Type |
| --- | --- | --- |
| `[]` | `Empty` | `List a` |
| `[a]`, `[a;]` | `List a Empty` | `List A` |
| `[a; b; c]` | `List a (List b (List c Empty))` | `List A` |
| `[a, b]`, `[a, b, c]` | a tuple | `[A, B]`, `[A, B, C]` |
| `"ab"` | `[97; 98]` | `String` |

All elements of a list have the same type; a group of values of different types
is a tuple. Lists are taken apart through their constructors:

```
import math in
let length = {
  Empty    -> 0,
  List _ t -> succ (length t)
} in
  show (length [1; 2; 3])              -- 3
```

`[a; b]` means `builtin.List a (builtin.List b builtin.Empty)` wherever it is
written: a local declaration of another `List` or `Empty` shadows the names, not
the sugar. The list functions are in the `list` module.

At run time a `List` cell is a dedicated two-field cell, distinct from a
2-tuple, so output routines print a list with semicolons (`[1; 2; 3]`) and a
tuple with commas (`[1, 2]`), never confusing the two.

### Strings are lists of code points

`alias String = List Number`: a string literal denotes the list of its Unicode
code points, so every list function works on strings. The `write` builtin prints
a string as characters.

```
write "hello"                          -- prints: hello
```

```
import list in
write (prepend "ab" "cd")              -- prints: abcd
```

## 14. Lazy evaluation

Evaluation is lazy: an expression is reduced only when something needs its value,
and then only to the depth required. Reduction is forced by:

- **applying a function** — the function position of an application is reduced
  until it is known to be a function (a closure, builtin, constructor or
  composition);
- **matching a number pattern** — the argument is reduced fully to a number and
  compared;
- **matching a tuple or constructor pattern** — the argument is reduced just far
  enough to learn its constructor; the fields remain unreduced thunks until
  something forces them. This holds for single-constructor types too: matching
  `UserId n` forces the argument. Matching a *name* or `_` forces nothing;
- **calling an arithmetic or comparison builtin** — the numeric arguments are
  reduced to numbers;
- **`eval` / `show` / `peek` / `write`** — `eval` and `show` force a value to
  *full* normal form (everything inside it); `peek` does the same but with output
  bounded in width and depth; `write` forces the spine and elements of a string.

Every expression is **memoized**: once reduced to weak head normal form, the
result is shared, so it is never recomputed and further reduction resumes where it
stopped. This holds for *all* values — not just names bound by `let` or a pattern,
but also unnamed arguments, tuple and constructor fields, and the intermediate
results of a pipe. Together with mutual `let` bindings, memoization makes
self-referential definitions efficient — `fibonacci` above computes each element
once. Types change none of this: a well-typed program forces exactly what it
would force without its types.

A consequence for the output builtins: `peek`, `show`, `write`, and `bwrite`
return their argument, but because every value is computed at most once, threading
a value through several of them prints each one's view once — `xs > peek > show`
prints exactly two lines, not three.

A consequence of laziness is that infinite structures are fine as long as only a
finite part is forced:

```
import list in
show (take 5 (upFrom 1))               -- [1; 2; 3; 4; 5]
```

## 15. Built-in functions

Builtins are the primitive operations available without importing anything;
everything else is defined in the standard library modules in Thunky itself.
Their types are the bodiless signatures of the builtin module
(`core/builtin.þ`), the one place where a signature has no binding: each names
a primitive the runtime implements. `Bool`, `List` and `String` in them are the
builtin module's, whatever those names mean where a builtin is used.

The binary arithmetic and comparison builtins take their arguments in an order
chosen for **partial application and piping**: the *first* argument is the
right-hand operand. This makes `sub 1` mean "subtract one", `mod 10` mean "reduce
modulo ten", `div 2` mean "halve", and `lt 0` mean "is less than zero". All
comparison builtins follow the same **threshold-first, value-second** convention:
`(lt 0)`, `(lte 0)`, `(gte 0)`, `(gt 0)` read naturally as predicates meaning
"is negative", "is non-positive", "is non-negative", and "is positive".

| Builtin | Type | Result | Notes |
|---------|------|--------|-------|
| `add a b` | `Number -> Number -> Number` | `a + b` | |
| `mul a b` | `Number -> Number -> Number` | `a * b` | |
| `sub a b` | `Number -> Number -> Number` | `b - a` | argument order: `sub 1 x = x - 1` |
| `div a b` | `Number -> Number -> Number` | `b / a` (integer) | truncating integer division; `a = 0` is a runtime error |
| `fdiv a b` | `Number -> Number -> Number` | `b / a` (real) | floating-point division; `a = 0` yields an infinity or a NaN |
| `mod a b` | `Number -> Number -> Number` | `b mod a` (integer) | `mod 10 x = x mod 10`; `a = 0` is a runtime error |
| `fmod a b` | `Number -> Number -> Number` | `b mod a` (real) | floating-point remainder; `a = 0` yields a NaN |
| `pow a b` | `Number -> Number -> Number` | `b ^ a` (real) | `pow 2 x = x²` |
| `sqrt a` | `Number -> Number` | `√a` | |
| `eq a b` | `Number -> Number -> Bool` | `a = b` | |
| `lt a b` | `Number -> Number -> Bool` | `b < a` | `lt 0 x = x < 0` |
| `lte a b` | `Number -> Number -> Bool` | `b ≤ a` | `lte 10 x = x ≤ 10` |
| `gte a b` | `Number -> Number -> Bool` | `b ≥ a` | `gte 0 x = x ≥ 0` |
| `gt a b` | `Number -> Number -> Bool` | `b > a` | `gt 0 x = x > 0` |
| `neq a b` | `Number -> Number -> Bool` | `a ≠ b` | |
| `equal a b` | `a -> a -> Bool` | structural equality | structural; forces as needed; functions compare equal only by identity |
| `hash a` | `a -> Number` | an integer in `[0, 2^53)` derived from the structure of `a` | structural; used by `hashmap`; equal values always produce equal hashes; the low 53 bits of a 64-bit FNV-1a hash, since 2^53 (`math.maxInt`) bounds the integers a number holds exactly; not cryptographic |
| `string a` | `a -> String` | the text `show` would print | structural |
| `seq a b` | `a -> b -> b` | `b` | forces `a` to weak head normal form first; the tool for strictness (see `foldlStrict`) |
| `eval a` | `a -> a` | `a`, forced to full normal form | structural |
| `peek a` | `a -> a` | `a` | prints `a` (width/depth-bounded), then returns it |
| `show a` | `a -> a` | `a` | prints `a` (unbounded), then returns it |
| `write s` | `String -> String` | `s` | prints `s` as text, then returns it |
| `bwrite l` | `List Number -> List Number` | `l` | prints `l` as raw bytes (integers 0–255), then returns it |
| `stdin` | `String` (a value) | standard input as a lazy list of code points | see below |
| `bstdin` | `List Number` (a value) | standard input as a lazy list of raw byte values | see below |
| `crash msg` | `String -> a` | never returns | stops the program with `msg`, its location and the reduction trace; makes its caller partial ([§11](#partial-functions-the--mark)) |
| `unreachable msg` | `String -> a` | never returns | the same, for a case that cannot happen; does not make its caller partial |
| `abort msg` | `String -> a` | never returns | a handled stop: prints only `msg` and exits with status 1; does not make its caller partial |

**Structural builtins.** `equal`, `hash`, `string`, `show`, `peek` and `eval`
inspect the erased run-time structure of a value where a parametric function
would treat it as opaque — by its type alone, `string : a -> String` would have
to be constant. This is sound, because none of them returns a value of type `a`
it was not given; it only means the "free theorems" do not hold for code that
calls them. `equal` shares one variable between its arguments, so
`equal 1 "1"` is rejected at compile time.

`peek`, `show`, `write`, and `bwrite` are the only ways a program produces
output; each returns its argument so it can be inserted into an expression.
`bwrite` is the binary counterpart to `write`: it treats each element as a raw
byte value (`0`–`255`) with no Unicode encoding; a value outside that range, or
a code point `write` cannot encode, is a run-time error. `string` is the pure
counterpart to `show`: it returns the same unbounded representation as a list
of code points instead of printing it, useful for building formatted output.
`add`, `mul`, and `eq` are commutative, so their argument order is immaterial.

`seq a b` is the strictness primitive: it forces `a` to weak head normal form and
returns `b` (unevaluated). It is the building block for strict accumulation — a
left fold that builds its accumulator lazily (`foldl`, `foldr`) holds the whole
chain unforced until the end, which for a long list is an *O(n)*-deep, *O(n)*-live
computation; `foldlStrict` uses `seq` to force the accumulator at each step and
so runs in constant depth and live space. Unlike `eval`, `seq` forces only to weak
head normal form (the outermost constructor), not all the way down.

`seq` is a builtin for speed, not for expressiveness: it can be written in Thunky
itself. Matching a constructor or literal pattern forces the subject to weak head
normal form in order to test it, and that happens even when a later catch-all case
is the one that matches — so a two-case lambda on a number forces its argument
and then ignores what it found:

```
let
	mySeq = a -> b -> a > { 0 -> b, _ -> b },
	x = peek 42
in
	mySeq x 'forced x first' > write
```

(Unlike `seq`, this one only takes numbers: a pattern fixes its argument's type.)

### Comparator convention

The binary comparison builtins follow a **threshold-first** convention: the first argument is the reference value (the threshold), and the second is the value being tested. `lt 4` is a predicate meaning "is less than 4". The natural reading is with the pipe operator:

```
let x = 3 in
show [
  x > lt 4,      -- True : is x less than 4?
  x > gt 0,      -- True : is x positive?
  x > gte 100    -- False : is x at least 100?
]
```

Written as a direct call `lt 4 x` the order looks reversed, but the meaning is the same: `x < 4`. Think of the first argument as *fixing the threshold* and producing a predicate.

This convention makes partial application idiomatic:

```
import core, list in
let xs = [3; 8; 0; 12; 1] in
show [
  filter (lt 10) xs,        -- [3; 8; 0; 1]  : keep elements less than 10
  takeWhile (gt 0) xs,      -- [3; 8]        : take while positive
  sortBy compare xs         -- [0; 1; 3; 8; 12] : ascending
]
```

**Three-way comparison** uses `core`'s `type Ordering = Less | Equal |
Greater` and follows the same rule: `compare a b` is how `b` compares to `a`,
so `x > compare 3` reads "x compared to 3". Every ordered type in the library
provides a `compare` of this shape (`core` for numbers, `text` for strings,
`bigint`, `bigfloat`); the name is overloaded and each use is resolved by type,
so `sortBy compare` sorts a list of any of them. Functions that take a
comparator — `list.sortBy`, `maximumBy`, `heap.empty` — take one of this shape:
`sortBy compare` is ascending, `sortBy (flip compare)` descending, and
`sortBy (on compare f)` orders by the key `f`.

### Standard input

`stdin` and `bstdin` are not functions but **values**: each is the standard input
presented as a list ([§13](#13-lists-strings-and-other-sugar)). They are **lazy**
— input is read only as far as the list is forced, and forcing a cell whose data
has not yet arrived **blocks** until it does. End of input is the empty list,
so the ordinary list functions work on them directly.

- `stdin : String` decodes the input as UTF-8 text into a list of Unicode code
  points. A byte sequence that is not valid UTF-8 is a run-time error. It is the
  natural input counterpart to `write`.
- `bstdin : List Number` ("binary stdin") is the input as a list of raw byte
  values (`0`–`255`), with no decoding.

Both draw from the same underlying input and denote a single shared stream:
every reference to `stdin` (or `bstdin`) sees the same once-read sequence, so the
same character is never delivered twice.

```
import list in
write (take 5 stdin)        -- echo the first five characters of the input
```

## 16. Standard library

The standard library — the twenty-two modules embedded in the binary, with their
types, interfaces and conventions — has a reference of its own:
[STDLIB.md](STDLIB.md).
