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
16. [Standard library](#16-standard-library)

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
embedded in the binary (see [§16](#16-standard-library)). A program can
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

```thunky-static
import list, mod2 in
  show mod2.foo            -- qualified access; mod2 must be in the import clause
```

Modules may import one another, and **circular imports are permitted** — each
module is loaded exactly once regardless of import order, and because all module
bindings are created before any is evaluated, mutually recursive definitions across
modules resolve correctly. The type checker treats the module bindings of the
whole program as one graph for the same reason ([§6](#6-types)).

The standard library modules are ordinary modules embedded in the binary; see
[§16](#16-standard-library) for the full catalogue.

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

A well-typed program can still stop on: an explicit `crash` or `unreachable`
— which the `!` mark tracks ([§11](#partial-functions-the--mark)) —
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

Since every match is exhaustive, `crash` is the only way a function can fail by
itself (apart from the builtins' own run-time errors, [§6](#6-types)). The
compiler tracks it: a **module binding is partial** when its definition
mentions `crash` or a partial module binding anywhere inside it, local `let`s
and lambdas included. **A partial module binding must be named with a trailing
`!`, and a binding so named must be partial**; the compiler reports either
mismatch:

```text
first can crash (through crash): name it first!
second can crash (through list.head!): name it second!
safe! cannot crash: name it safe
```

So a `!` in a name always means "this can stop the program", and a program
that uses no `!` name (and no `unreachable`) cannot crash except through a
builtin's run-time error. The library follows the rule: `head` returns a
`Maybe`, `head!` crashes on the empty list.

- Local names (`let` bindings, pattern variables) are free: the mark propagates
  through them to the enclosing module binding. A program's body has no name and
  is not checked.
- A function passed as an argument is blamed where it is named: `map head! l`
  makes the binding that writes it partial; `map` stays total.
- The mark means "may crash *when its result is forced*": under laziness,
  `let x = head! [] in 0` does not crash.
- The check is conservative: `if (isEmpty l) 0 (head! l)` cannot crash but is
  marked. Write the match it stands for (`{ [] -> 0, List h _ -> h }`), or use
  a total form (`headOr 0 l`). For a case that truly cannot happen but that a
  coverage check cannot see — an index already checked, a stream known to be
  infinite — use the builtin `unreachable : String -> a`: it stops the program
  like `crash` (saying the unreachable was reached), but does not make its
  caller partial.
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
let fibonacci = prepend [1; 1] (zipWith add fibonacci (tail! fibonacci)) in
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

The standard library is a collection of Thunky modules **embedded in the
Thunky binary** — no separate installation is needed. Modules are written in
Thunky itself and are split by concern across thirteen files in `core/`, plus
`builtin.þ`, which declares `Bool`, `List`, `String` and the builtins' types
([§3](#3-programs-and-modules), [§15](#15-built-in-functions)).

**Module search order.** For every `import name`, the runtime checks the
directory of the program being run, then the working directory, then the
embedded library ([§2](#2-running-a-program)). Placing your own `list.þ` (or any
other core module name) beside your program **shadows** the built-in one for
that run. The builtin module is the exception: it is always the embedded one.

### Core modules

Every module is imported explicitly, including `core`, `list` and `maybe`,
which nearly every program uses. Only the builtin module is imported
implicitly ([§3](#3-programs-and-modules)).

The tables below list each module's **public interface**: the bindings that are
supported and will not change shape without notice. Each binding's type is its
signature in the module's source, where every public binding has one.

Thunky has no privacy mechanism — every binding in a module is importable — so
each module's internals are reachable too. Around sixty bindings are in that
position, most of them in `bigint` (its limb arithmetic: `magAdd`, `magDivMod`,
`normalize`, …) and `json` (its recursive-descent parser: `parseValue`,
`parseEscape`, …), where the interesting code is naturally written as a stack of
small helpers.

**Conventions.** The library follows these throughout:

1. Data last, threshold first: `sub 1 x` is `x - 1`, `lt 4 x` is `x < 4`,
   `compare a b` is how `b` compares to `a`, `bigint.mod d n` is `n mod d`.
2. One name per operation across modules: containers share `empty`,
   `singleton`, `fromList`, `toList`, `isEmpty`, `size`, `has`, `get`, `getOr`,
   `hasKey`, `set`, `insert`, `remove`, `update`, `updateOr`, `keys`, `values`,
   `mapValues`, `union`; ordered types share `compare`. A use is resolved by type
   ([§3](#3-programs-and-modules)); names are reused only with different types.
3. The plain name is total; a partial form carries a `!` (`head!`,
   `toNumber!`), and a default form ends in `Or` (`headOr`).
4. Predicates are `isX` and return `Bool`; comparators return `Ordering`.
5. `Maybe` for absence, `Result` when the failure has a reason to give. **Anything not in a table below is an implementation detail**:
usable if you are reading the source anyway, but undocumented, unstable, and
not something to build on.

---

#### `core` — combinators, tuple accessors, and boolean logic

Boolean logic over `Bool`, which the builtin module declares ([§6](#6-types)).

**Combinators**

| Name | Type | Description |
|------|------|-------------|
| `id` | `a -> a` | identity: `id x = x` |
| `compose f g` | `(a -> b) -> (c -> a) -> c -> b` | right-to-left composition: `(compose f g) x = f (g x)` |
| `flip f` | `(a -> b -> c) -> b -> a -> c` | flip first two arguments: `flip f x y = f y x` |
| `curry f` | `([a, b] -> c) -> a -> b -> c` | `curry f x y = f [x, y]` |
| `uncurry f` | `(a -> b -> c) -> [a, b] -> c` | `uncurry f [x, y] = f x y` |
| `const c` | `a -> b -> a` | constant function: `const c x = c` |
| `on f g` | `(a -> a -> b) -> (c -> a) -> c -> c -> b` | apply `g` to two arguments then `f`: `(on f g) x y = f (g x) (g y)` |
| `ap f g` | `(a -> b -> c) -> (a -> b) -> a -> c` | apply both to one argument, `f x` consuming `g x`: `(ap f g) x = f x (g x)` |
| `fork h f g` | `(a -> b -> c) -> (d -> a) -> (d -> b) -> d -> c` | apply `f` and `g` to one argument, combine with `h`: `(fork h f g) x = h (f x) (g x)` |
| `dup f` | `(a -> a -> b) -> a -> b` | pass one argument to `f` twice: `dup f x = f x x` (`dup mul` squares) |
| `applyTo a f` | `a -> (a -> b) -> b` | apply `f` to `a`, the pipe as a function: `applyTo a f = a > f` |
| `fix f` | `(a -> a) -> a` | fixed-point combinator: `fix f = f (fix f)` |
| `pair a b` | `a -> b -> [a, b]` | the 2-tuple `[a, b]`; `first` and `second` take it apart |
| `first [a, b]` | `[a, b] -> a` | first element of a 2-tuple |
| `second [a, b]` | `[a, b] -> b` | second element of a 2-tuple |

`on`, `ap`, and `fork` are the three ways to run a value through inner functions
before combining the results, and they are what make a pipeline point-free where
`compose` alone cannot. `on` applies the *same* `g` to *two* arguments — the
comparator idiom, `sortBy (on compare second)`. `ap` and `fork` apply *two different*
functions to the *same* argument: `ap` lets `f x` be the combining function, while
`fork` names the combiner up front, which is usually what you want. They are
interdefinable — `fork h f g` is `ap (f *> h) g`. `dup f` is the special case
`ap f id`, where the second function is the identity.

`applyTo` is `flip id`: it turns a value into "apply to this value", for when
the value is fixed and the function varies — `map (applyTo 3) fs` applies each
function in `fs` to `3`.

```
import core, list in
let mean = fork fdiv length sum in    -- fdiv a b = b / a, so this is sum / length
show [ap add (mul 2) 5, mean [1; 2; 3; 4]]    -- [15, 2.5]
```

**Booleans / control flow**

| Name | Type | Description |
|------|------|-------------|
| `Bool` | type | `False \| True` |
| `if cond t f` | `Bool -> a -> a -> a` | `t` when `cond` is `True`, `f` when it is `False` |
| `and a b` | `Bool -> Bool -> Bool` | logical and (short-circuits: if `a` is `False`, `b` is not evaluated) |
| `or a b` | `Bool -> Bool -> Bool` | logical or (short-circuits: if `a` is `True`, `b` is not evaluated) |
| `not b` | `Bool -> Bool` | logical not |

**Ordering**

| Name | Type | Description |
|------|------|-------------|
| `Ordering` | type | `Less \| Equal \| Greater`, the result of a three-way comparison |
| `compare a b` | `Number -> Number -> Ordering` | how `b` compares to `a`: `Less` if `b < a`, `Greater` if `b > a`, else `Equal` (threshold first, like `lt`) |

`compare` is overloaded by the ordered types of other modules (`text.compare`,
`bigint.compare`, `bigfloat.compare`), and `on compare f` compares by a key of
any of them ([§15](#comparator-convention)).

For more than two branches, chain `if` with the left pipe: each `if` takes the
rest of the chain as its else branch, so

```thunky-static
if c1 x1
< if c2 x2
< x3
```

is `if c1 x1 (if c2 x2 x3)` without the nesting. Conditions after the first true
one are not evaluated. Branch values that contain a `>` pipe must be
parenthesized, since operators do not mix in one chain. When the result should
be a `Maybe`, wrap the branches and end with `None`:
`if c1 (Some x1) < if c2 (Some x2) < None`.

`core` used to carry a variadic `case cond1 val1 … else defval` for this. It was
removed: the shape of each argument depended on the *value* of the one before
it — `else` was the number `2` — so nothing about a call said how many branches
it had, and a mis-stepped chain failed somewhere else entirely. `maybe.elseWhen`,
which chained after `maybe.when` and was closed by `maybe.default` (now `withDefault`), was removed
in 1.2 for the `if` chain: it built and unwrapped a `Maybe` at every step, for
no gain in clarity.

---

#### `maybe` — optional values

`type Maybe a = None | Some a`: a value of type `Maybe a` is either `None`
(absent) or `Some x` (present). Match on the constructors
directly — `{ None -> …, Some x -> … }` — or use the functions below.

**Construction and tests**

| Name | Type | Description |
|------|------|-------------|
| `isSome m` | `Maybe a -> Bool` | `True` if `m` is `Some x` |
| `isNone m` | `Maybe a -> Bool` | `True` if `m` is `None` |

**Transformation and extraction**

| Name | Type | Description |
|------|------|-------------|
| `fmap f m` | `(a -> b) -> Maybe a -> Maybe b` | apply `f` to the wrapped value; propagate `None` |
| `andThen f m` | `(a -> Maybe b) -> Maybe a -> Maybe b` | apply `f` to the wrapped value and return its result; propagate `None`: chains steps that may each fail |
| `orElse other m` | `Maybe a -> Maybe a -> Maybe a` | `m` if it is `Some`, otherwise `other` |
| `when cond x` | `Bool -> a -> Maybe a` | `Some x` if `cond` holds, `None` otherwise |
| `value! m` | `Maybe a -> a` | the wrapped value; crashes on `None` |
| `withDefault def m` | `a -> Maybe a -> a` | the wrapped value, or `def` if `None` |
| `fold def f m` | `b -> (a -> b) -> Maybe a -> b` | `f` applied to the wrapped value, or `def` if `None` |
| `toList m` | `Maybe a -> List a` | `[x]` for `Some x`, `[]` for `None` |
| `fromList l` | `List a -> Maybe a` | `Some` first element of `l`, or `None` if it is empty |
| `cat ms` | `List (Maybe a) -> List a` | the values of the `Some`s, in order |

```
import core, maybe in

let safeDivide = x -> y ->
  if (eq y 0)
    None
    (Some (fdiv y x))             -- fdiv is threshold-first: fdiv y x is x / y
in
show [
  maybe.fmap (mul 2) (safeDivide 10 5),   -- Some 4
  maybe.fmap (mul 2) (safeDivide 10 0),   -- None
  maybe.withDefault 0 (safeDivide 10 0)       -- 0
]
```

---

#### `result` — outcomes with a reason

`type Result a e = Ok a | Err e`: `Ok x` holds a value, `Err e` the reason the
operation failed. `Maybe` is for plain absence; a `Result` says why
(`json.parse` returns the offset and the reason). The names follow `maybe`'s and
overload them by type.

| Name | Type | Description |
|------|------|-------------|
| `isOk r`, `isErr r` | `Result a e -> Bool` | which one it is |
| `fmap f r` | `(a -> b) -> Result a e -> Result b e` | `f` applied to the value; `Err` passes through |
| `mapErr f r` | `(e -> f) -> Result a e -> Result a f` | `f` applied to the reason; `Ok` passes through |
| `andThen f r` | `(a -> Result b e) -> Result a e -> Result b e` | chains steps that may each fail; the first `Err` passes through |
| `withDefault def r` | `a -> Result a e -> a` | the value, or `def` for `Err` |
| `fold onErr onOk r` | `(e -> b) -> (a -> b) -> Result a e -> b` | one function for each case |
| `toMaybe r` | `Result a e -> Maybe a` | `Some` value, or `None` (the reason is dropped) |
| `fromMaybe e m` | `e -> Maybe a -> Result a e` | `Ok` of the value, or `Err e` for `None` |
| `value! r` | `Result a String -> a` | the value; crashes with the reason for `Err` |

---

#### `math` — numeric operations

The arithmetic and comparison primitives (`add`, `mul`, `sub`, `div`, `fdiv`,
`mod`, `fmod`, `pow`, `sqrt`, `eq`, `lt`, `lte`, `gte`, `gt`, `neq`) are
builtins, always in scope without an import — see [§15](#15-built-in-functions).
This module adds the derived operations.

| Name | Type | Description |
|------|------|-------------|
| `maxInt` | `Number` | `2^53` = `9007199254740992`: every integer from `-maxInt` to `maxInt` is a `Number` exactly, and `add 1 maxInt` is `maxInt` again; also the bound of the builtin `hash`, which is in `[0, maxInt)` |
| `succ` | `Number -> Number` | `add 1` |
| `pred` | `Number -> Number` | `sub 1` |
| `negate n` | `Number -> Number` | arithmetic negation |
| `signum n` | `Number -> Number` | sign of `n`: `-1`, `0`, or `1` |
| `abs n` | `Number -> Number` | absolute value |
| `max a b` | `Number -> Number -> Number` | larger of `a`, `b` |
| `min a b` | `Number -> Number -> Number` | smaller of `a`, `b` |
| `clamp lo hi n` | `Number -> Number -> Number -> Number` | clamp `n` to `[lo, hi]` |
| `trunc n` | `Number -> Number` | round towards zero |
| `floor n` | `Number -> Number` | round towards −∞ |
| `ceil n` | `Number -> Number` | round towards +∞ |
| `round n` | `Number -> Number` | round half-up |
| `isInteger n` | `Number -> Bool` | `True` if `n` has no fractional part |
| `floorMod a n` | `Number -> Number -> Number` | `n mod a`, always in `[0, a)` for positive `a` — unlike `mod`, which truncates toward zero |
| `even n` | `Number -> Bool` | `True` if `n mod 2 = 0` |
| `odd n` | `Number -> Bool` | `True` if `n mod 2 ≠ 0` |
| `gcd a b` | `Number -> Number -> Number` | greatest common divisor |
| `lcm a b` | `Number -> Number -> Number` | least common multiple |
| `factorial n` | `Number -> Number` | `n!` for non-negative integer `n` |
| `digitsBase b n` | `Number -> Number -> List Number` | digits of non-negative integer `n` in base `b`, most significant first (`digitsBase 2 6 = [1; 1; 0]`, `digitsBase 16 255 = [15; 15]`) |
| `digits n` | `Number -> List Number` | decimal digits of non-negative integer `n` as a list, `digitsBase 10` (`digits 123 = [1; 2; 3]`, `digits 0 = [0]`) |
| `divMod d n` | `Number -> Number -> [Number, Number]` | `[div d n, mod d n]`, threshold first like `div` |
| `isqrt n` | `Number -> Number` | the largest integer whose square is at most `n` (exact, where `floor (sqrt n)` can be off by one for large `n`); `0` for `n < 0` |

---

#### `list` — list operations and infinite lists

Functions over `type List a = Empty | List a (List a)` and `alias String =
List Number`, which the builtin module declares
([§13](#13-lists-strings-and-other-sugar)).

**Construction**

| Name | Type | Description |
|------|------|-------------|
| `singleton x` | `a -> List a` | the one-element list `[x]` |
| `replicate n x` | `Number -> a -> List a` | a list of `n` copies of `x` |
| `range a b` | `Number -> Number -> List Number` | `[a; a+1; …; b-1]` — half-open, `b` excluded |
| `rangeIncl a b` | `Number -> Number -> List Number` | `[a; a+1; …; b]` — both endpoints inclusive; `range a (succ b)` |

**Inspection**

| Name | Type | Description |
|------|------|-------------|
| `isEmpty l` | `List a -> Bool` | `True` if `l` is the empty list |
| `length l` | `List a -> Number` | number of elements |
| `size l` | `List a -> Number` | `length`, under the name every container shares |
| `has e l` | `a -> List a -> Bool` | `True` if `e` occurs in `l` (structural equality) |
| `lookup key l` | `a -> List [a, b] -> Maybe b` | search an association list `[[k1, v1]; …]`; `Some v` for the first matching key, or `None` |

**Accessors.** Each comes in three forms: the plain name returns a `Maybe`, the
`!` form crashes on the empty list or an index past the end
([§11](#partial-functions-the--mark)), and the `…Or` form takes a default.

| Name | Type | Description |
|------|------|-------------|
| `head l` | `List a -> Maybe a` | `Some` first element, or `None` if `l` is empty |
| `tail l` | `List a -> Maybe (List a)` | `Some` of everything but the first element, or `None` |
| `last l` | `List a -> Maybe a` | `Some` last element, or `None` |
| `init l` | `List a -> Maybe (List a)` | `Some` of everything but the last element, or `None` |
| `nth n l` | `Number -> List a -> Maybe a` | `Some` element at zero-based index `n`, or `None` if `l` has `n` elements or fewer |
| `maximum l` | `List Number -> Maybe Number` | `Some` largest element, or `None` |
| `minimum l` | `List Number -> Maybe Number` | `Some` smallest element, or `None` |
| `uncons l` | `List a -> Maybe [a, List a]` | `Some [h, t]`, or `None` if `l` is empty |
| `head! l`, `tail! l`, `last! l`, `init! l` | `List a -> a`, `List a -> List a`, … | the same without the `Maybe`; crash on `[]` |
| `nth! n l` | `Number -> List a -> a` | element at index `n`; crashes if `l` is too short |
| `maximum! l`, `minimum! l` | `List Number -> Number` | largest / smallest element; crash on `[]` |
| `headOr def l` | `a -> List a -> a` | first element, or `def` if `l` is empty |
| `lastOr def l` | `a -> List a -> a` | last element, or `def` if `l` is empty |
| `nthOr def n l` | `a -> Number -> List a -> a` | element at index `n`, or `def` if `l` is too short |
| `maximumOr def l` | `Number -> List Number -> Number` | largest element, or `def` if `l` is empty |
| `minimumOr def l` | `Number -> List Number -> Number` | smallest element, or `def` if `l` is empty |

`maximumOr def` is not `foldlStrict max def`: the default stands in for the
answer, it does not take part in the comparison, so `maximumOr 0 [-5; -3]` is
`-3` rather than `0`.

Prefer `headOr 0 x` to `if (isEmpty x) 0 (head! x)`: it states the
requirement once, in the accessor, rather than twice — and the latter is marked
partial ([§11](#partial-functions-the--mark)).

**Modification**

| Name | Type | Description |
|------|------|-------------|
| `prepend prefix xs` | `List a -> List a -> List a` | `prefix` followed by `xs`; `prepend prefix` is a partial that prepends a fixed prefix |
| `append suffix xs` | `List a -> List a -> List a` | `xs` followed by `suffix`; natural in a pipe: `xs > append suffix` |
| `reverse l` | `List a -> List a` | reverse the order of elements |
| `intersperse sep l` | `a -> List a -> List a` | insert `sep` between every pair of elements |
| `join sep ls` | `List a -> List (List a) -> List a` | flatten a list of lists with `sep` between each |
| `remove e l` | `a -> List a -> List a` | remove the first occurrence of `e` |
| `removeAll val l` | `a -> List a -> List a` | remove every occurrence of `val` |
| `replace old new l` | `a -> a -> List a -> List a` | replace the first occurrence of `old` with `new` |
| `replaceAll old new l` | `a -> a -> List a -> List a` | replace every occurrence of `old` with `new` |
| `replaceAt idx val l` | `Number -> a -> List a -> List a` | overwrite the element at zero-based index `idx` |
| `insertAt idx val l` | `Number -> a -> List a -> List a` | insert `val` before index `idx`, shifting the rest right |
| `removeAt idx l` | `Number -> List a -> List a` | remove the element at zero-based index `idx` |
| `nub l` | `List a -> List a` | remove duplicates, keeping the first occurrence of each value; O(n²) comparisons, but lazy: works on infinite lists. For large finite lists, `set.fromList *> set.toList` is O(n log n) |

**Higher-order**

| Name | Type | Description |
|------|------|-------------|
| `map f l` | `(a -> b) -> List a -> List b` | apply `f` to every element |
| `mapIndex f l` | `(Number -> a -> b) -> List a -> List b` | apply `f index element`, with zero-based indices |
| `filter p l` | `(a -> Bool) -> List a -> List a` | keep the elements for which `p` returns `1` |
| `filterIndex p l` | `(Number -> a -> Bool) -> List a -> List a` | keep the elements for which `p index element` returns `1` |
| `mapFilter f l` | `(a -> Maybe b) -> List a -> List b` | apply `f` (returning a `Maybe`) to each element, dropping `None` and unwrapping `Some` — a transformation and a filter in one pass |
| `allOrNone l` | `List (Maybe a) -> Maybe (List a)` | `Some` list of every value, or `None` if any element is `None` — the all-or-nothing counterpart to `mapFilter` |
| `flatMap f l` | `(a -> List b) -> List a -> List b` | map `f` over `l`, then flatten the resulting list of lists |
| `find p l` | `(a -> Bool) -> List a -> Maybe a` | `Some x` for the first element satisfying `p`, or `None` |
| `findIndex p l` | `(a -> Bool) -> List a -> Maybe Number` | `Some i` for the zero-based index of the first element satisfying `p`, or `None` |
| `foldr f acc l` | `(a -> b -> b) -> b -> List a -> b` | right-associative reduction: `f l1 (f l2 (… (f ln acc)))` |
| `foldl f acc l` | `(a -> b -> a) -> a -> List b -> a` | left-associative reduction: `f (… (f (f acc l1) l2) …) ln` |
| `foldlStrict f acc l` | `(a -> b -> a) -> a -> List b -> a` | `foldl` that forces the accumulator at each step (via `seq`), so a long list runs in constant depth and live space — see [§15](#15-built-in-functions) |
| `foldlMaybe f acc l` | `(a -> b -> Maybe a) -> a -> List b -> Maybe a` | left fold with early exit: `f acc x` returns a `Maybe`; `Some acc'` continues, `None` aborts the whole fold as `None` without forcing the rest of `l` (which may be infinite). Result is `Some` of the final accumulator. Strict like `foldlStrict`: each new accumulator is forced to WHNF, so a long list runs in constant depth |
| `scanl f acc l` | `(a -> b -> a) -> a -> List b -> List a` | successive left-fold results, starting with `acc`: `[z; f z a; f (f z a) b; …]` |
| `scanr f acc l` | `(a -> b -> b) -> b -> List a -> List b` | successive right-fold results, ending with `acc` |

**Aggregation**

| Name | Type | Description |
|------|------|-------------|
| `sum l` | `List Number -> Number` | sum of a list of numbers (`0` for `[]`) |
| `product l` | `List Number -> Number` | product of a list of numbers (`True` for `[]`) |
| `orList l` | `List Bool -> Bool` | logical OR over a list of booleans |
| `andList l` | `List Bool -> Bool` | logical AND over a list of booleans |
| `anyMatch p l` | `(a -> Bool) -> List a -> Bool` | `True` if `p` holds for at least one element |
| `allMatch p l` | `(a -> Bool) -> List a -> Bool` | `True` if `p` holds for every element (`True` for `[]`) |
| `noneMatch p l` | `(a -> Bool) -> List a -> Bool` | `True` if `p` holds for no element (`True` for `[]`) |
| `count p l` | `(a -> Bool) -> List a -> Number` | number of elements satisfying `p` |

**Slicing and splitting**

| Name | Type | Description |
|------|------|-------------|
| `take n l` | `Number -> List a -> List a` | the first `n` elements |
| `drop n l` | `Number -> List a -> List a` | everything after the first `n` elements |
| `slice a b l` | `Number -> Number -> List a -> List a` | the elements between indices `a` and `b`, `b` excluded |
| `takeWhile p l` | `(a -> Bool) -> List a -> List a` | the longest prefix for which `p` holds |
| `dropWhile p l` | `(a -> Bool) -> List a -> List a` | what remains after that prefix |
| `span p l` | `(a -> Bool) -> List a -> [List a, List a]` | `[prefix for which p holds, rest]` |
| `splitAt n l` | `Number -> List a -> [List a, List a]` | `[first n elements, rest]` — `span` by index |
| `chunksOf n l` | `Number -> List a -> List (List a)` | split `l` into consecutive sublists of length `n` (the last may be shorter) |
| `tails l` | `List a -> List (List a)` | all successive suffixes: `[l; tail l; …; []]` |
| `inits l` | `List a -> List (List a)` | all successive prefixes: `[[]; …; init l; l]` |
| `spans l` | `List a -> List [List a, List a]` | `inits` zipped with `tails` — `[prefix, suffix]` at every split point; used to search for substrings |
| `groupBy f l` | `(a -> a -> Bool) -> List a -> List (List a)` | split into runs of consecutive elements where `f head elem` is `True`; `groupBy equal` groups equal neighbours |
| `partition p l` | `(a -> Bool) -> List a -> [List a, List a]` | `[matching, rest]` |
| `flatten l` | `List (List a) -> List a` | concatenate a list of lists into one list |

`tails`, `inits` and `spans` are built so that walking the outer list is *O(n)*
and a prefix costs its own length only if something forces it. The search idiom
`spans s > find (…)`, which inspects the suffix at each split point and keeps the
prefix of the one that matches, is therefore linear; the sublist functions
below are built on it. Forcing *every* prefix is *O(n²)* — that is the size of
the answer.

**Sublists: prefixes, separators, padding**

These work on any list; on strings they are the usual text operations.

| Name | Type | Description |
|------|------|-------------|
| `startsWith pref l` | `List a -> List a -> Bool` | `True` if `l` begins with `pref` |
| `endsWith suff l` | `List a -> List a -> Bool` | `True` if `l` ends with `suff` |
| `hasSub sub l` | `List a -> List a -> Bool` | `True` if `sub` occurs in `l` as a contiguous run |
| `stripPrefix pref l` | `List a -> List a -> Maybe (List a)` | `Some` of what follows `pref` in `l`, or `None` if `l` does not begin with it |
| `splitOne sep l` | `List a -> List a -> Maybe [List a, List a]` | `Some [before, after]` around the first occurrence of `sep`, or `None` |
| `split sep l` | `List a -> List a -> List (List a)` | the parts of `l` between occurrences of `sep`; `[l]` if there are none; `split [] l` cuts `l` into one-element lists |
| `replaceSub old new l` | `List a -> List a -> List a -> List a` | replace the first occurrence of `old` with `new` |
| `replaceAllSub old new l` | `List a -> List a -> List a -> List a` | replace every occurrence of `old` with `new` |
| `splitOneWith f l` | `(a -> Bool) -> List a -> Maybe [List a, List a, List a]` | split at the first run of elements satisfying `f`: `Some [before, matched, after]`, or `None` |
| `splitWith f l` | `(a -> Bool) -> List a -> List (List a)` | split on all runs satisfying `f`; the sections between them (empty ones included at the boundaries) |
| `replaceOneWith f repl l` | `(a -> Bool) -> (List a -> List a) -> List a -> List a` | replace the first run satisfying `f` with `repl run`; `l` unchanged if there is none |
| `replaceAllWith f repl l` | `(a -> Bool) -> (List a -> List a) -> List a -> List a` | replace every run satisfying `f` with `repl run` |
| `padLeft n fill l` | `Number -> a -> List a -> List a` | `l` preceded by enough `fill` to make it at least `n` long |
| `padRight n fill l` | `Number -> a -> List a -> List a` | `l` followed by enough `fill` to make it at least `n` long |

`join sep ls` (under **Modification**) is the inverse of `split sep`.

**Zipping and reshaping**

| Name | Type | Description |
|------|------|-------------|
| `zip a b` | `List a -> List b -> List [a, b]` | pair up elements: `[[a1, b1]; [a2, b2]; …]`, stopping at the shorter |
| `zipWith f a b` | `(a -> b -> c) -> List a -> List b -> List c` | combine two lists element-wise with `f` |
| `zip3 a b c` | `List a -> List b -> List c -> List [a, b, c]` | as `zip`, for three lists |
| `zipWith3 f a b c` | `(a -> b -> c -> d) -> List a -> List b -> List c -> List d` | as `zipWith`, for three lists |
| `unzip l` | `List [a, b] -> [List a, List b]` | turn `[[a1, b1]; …]` into `[[a1; …], [b1; …]]` |
| `transpose rows` | `List (List a) -> List (List a)` | turn a list of rows into a list of columns; stops at the shortest row |

**Sorting**

| Name | Type | Description |
|------|------|-------------|
| `sortBy cmp l` | `(a -> a -> Ordering) -> List a -> List a` | ascending under `cmp`, a comparator in the style of `compare`; stable (elements that compare `Equal` keep their order); a bottom-up merge sort, O(n log n) in every case, and lazy: `sortBy cmp l > head` costs O(n) |
| `sort l` | `List Number -> List Number` | `sortBy compare` on numbers (`text.sort` on strings) |
| `sortOn key l` | `(a -> Number) -> List a -> List a` | ascending by a numeric key, computed once per element; stable. For a key of another ordered type, `sortBy (on compare key)` |
| `maximumBy cmp l`, `minimumBy cmp l` | `(a -> a -> Ordering) -> List a -> Maybe a` | the largest / smallest element under `cmp` (the first of equals), or `None` |
| `maximumBy! cmp l`, `minimumBy! cmp l` | `(a -> a -> Ordering) -> List a -> a` | the same, crashing on `[]` |

```
import core, list, text in
show [
  sortBy (flip compare) [3; 1; 2],                     -- [3; 2; 1]
  sortOn length ["ccc"; "a"; "bb"] > map length,       -- [1; 2; 3]
  text.sort ["pear"; "fig"] > map length               -- [3; 4]: "fig" first
]
```

**Infinite lists**

Each of these produces a lazy, unbounded list; consume it with `take`,
`takeWhile`, or a pattern match.

| Name | Type | Description |
|------|------|-------------|
| `iterate f x` | `(a -> a) -> a -> List a` | `[x; f x; f (f x); …]` |
| `upFrom n` | `Number -> List Number` | `[n; n+1; n+2; …]` |
| `downFrom n` | `Number -> List Number` | `[n; n-1; n-2; …]` |
| `repeat x` | `a -> List a` | `[x; x; x; …]` |
| `cycle l` | `List a -> List a` | `l` repeated end to end, forever |
| `times n f x` | `Number -> (a -> a) -> a -> a` | *not* a list: apply `f` to `x` exactly `n` times; `x` itself for `n <= 0` |

```
import list in
show [
  list.take 8 (list.upFrom 1),         -- [1; 2; 3; 4; 5; 6; 7; 8]
  list.sort [3; 1; 4; 1; 5],           -- [1; 1; 3; 4; 5]
  list.take 6 (list.cycle [1; 2; 3])   -- [1; 2; 3; 1; 2; 3]
]
```

---

#### `comb` — combinatorics

| Name | Type | Description |
|------|------|-------------|
| `subsets l` | `List a -> List (List a)` | power set — all subsets of `l` (including `[]`, shortest first) |
| `subsetsWithRest n l` | `Number -> List a -> List [List a, List a]` | all ways to pick `n` elements; each result is `[chosen, rest]` |
| `choose n l` | `Number -> List a -> List (List a)` | all `n`-element subsets of `l` (= `map first (subsetsWithRest n l)`) |
| `pairs l` | `List a -> List [a, a]` | all 2-tuples `[a, b]` where `a` appears before `b` in `l` |
| `cross a b` | `List a -> List b -> List [a, b]` | Cartesian product — all 2-tuples `[x, y]` with `x` from `a`, `y` from `b` |
| `sequences k l` | `Number -> List a -> List (List a)` | all lists of length `k` drawn from `l`, with repetition: `n^k` of them for `n` elements, in lexicographic order |
| `permutations l` | `List a -> List (List a)` | all permutations of `l` |

`pairs` and `cross` yield 2-tuples, so a `[a, b]` pattern destructures
them. `choose` yields lists at every `n`, so `choose 2` gives the same
selections as `pairs` but as two-element lists `[a; b]`.

```
import list, comb in
show [
  comb.choose 2 [1; 2; 3],              -- [[1; 2]; [1; 3]; [2; 3]]
  comb.pairs [1; 2; 3],                 -- [[1, 2]; [1, 3]; [2, 3]]
  comb.permutations [1; 2; 3],          -- [[1; 2; 3]; [1; 3; 2]; [2; 1; 3]; …]
  comb.cross [1;2] [3;4],               -- [[1, 3]; [1, 4]; [2, 3]; [2, 4]]
  comb.sequences 2 [0; 1],              -- [[0; 0]; [0; 1]; [1; 0]; [1; 1]]
  comb.subsets [1; 2]                   -- [[]; [2]; [1]; [1; 2]]
]
```

---

#### `heap` — priority queues (leftist heaps)

A heap carries its comparator, in the style of `compare`, and keeps the element
that comes first under it at the top: `heap.empty compare` is a min-heap of
numbers, `heap.empty (flip compare)` a max-heap, `heap.empty (on compare
first)` orders pairs by their first field. Equal elements are not kept in any
particular order. `insert`, `pop` and `union` are O(log n); `top` is O(1).

`type Heap a = Heap (a -> a -> Ordering) (HeapTree a)`, over a leftist tree
`type HeapTree a = Leaf | Node Number a (HeapTree a) (HeapTree a)`. Go through
the functions below rather than the constructors.

| Name | Type | Description |
|------|------|-------------|
| `empty cmp` | `(a -> a -> Ordering) -> Heap a` | the empty heap ordered by `cmp` |
| `fromList cmp l` | `(a -> a -> Ordering) -> List a -> Heap a` | the elements of a finite list |
| `toList h` | `Heap a -> List a` | the elements, first first (O(n log n)) |
| `isEmpty h`, `size h` | `Heap a -> Bool`, `Heap a -> Number` | inspection (`size` is O(n)) |
| `insert x h` | `a -> Heap a -> Heap a` | `h` with `x` added |
| `top h` | `Heap a -> Maybe a` | `Some` first element, or `None` if empty |
| `pop h` | `Heap a -> Maybe (Heap a)` | `Some` heap without its first element, or `None` |
| `uncons h` | `Heap a -> Maybe [a, Heap a]` | `top` and `pop` in one step |
| `top! h`, `pop! h` | `Heap a -> a`, `Heap a -> Heap a` | the same, crashing on an empty heap |
| `union h1 h2` | `Heap a -> Heap a -> Heap a` | the elements of both, ordered by `h1`'s comparator |

```
import core, list, maybe, heap in
let tasks = heap.fromList (on compare first) [[3, "write"]; [1, "plan"]; [2, "test"]] in
show (heap.toList tasks > map first)                  -- [1; 2; 3]
```

---

#### `table` — association lists

A *table* is a list of `[key, value]` pairs in a type of its own,
`type Table k v = Table (List [k, v])`; `fromList` and `toList` convert. Keys
are compared with `equal` (structural equality); lookups use the first entry for
a key, and `set` replaces every entry for its key. Every operation is O(n):
`hashmap` shares these names, for many keys.

| Name | Type | Description |
|------|------|-------------|
| `empty` | `Table k v` | the empty table |
| `singleton k v` | `k -> v -> Table k v` | single-entry table |
| `fromList pairs`, `toList t` | `List [k, v] -> Table k v`, `Table k v -> List [k, v]` | conversion; the first pair for a key is the one `get` finds |
| `isEmpty t`, `size t` | `Table k v -> Bool`, `Table k v -> Number` | inspection |
| `get k t` | `k -> Table k v -> Maybe v` | `Some v` for the first entry with key `k`, or `None` |
| `getOr def k t` | `v -> k -> Table k v -> v` | value for key `k`, or `def` if absent |
| `hasKey k t`, `hasValue v t` | `k -> Table k v -> Bool`, `v -> Table k v -> Bool` | membership |
| `set k v t` | `k -> v -> Table k v -> Table k v` | `k` bound to `v`, in front, and no other entry for `k` |
| `remove k t` | `k -> Table k v -> Table k v` | without the entries for `k` |
| `update k f t` | `k -> (v -> v) -> Table k v -> Table k v` | `f` applied to the value for `k`; no-op if absent |
| `updateOr k f def t` | `k -> (v -> v) -> v -> Table k v -> Table k v` | `f` applied if `k` is present; `k` set to `def` if absent |
| `keys t`, `values t` | `Table k v -> List k`, `Table k v -> List v` | in order |
| `mapValues f t` | `(v -> w) -> Table k v -> Table k w` | `f` applied to every value |
| `filterByKey p t`, `filterByValue p t` | `(k -> Bool) -> Table k v -> Table k v`, … | the entries whose key (value) satisfies `p` |
| `union t1 t2` | `Table k v -> Table k v -> Table k v` | the entries of both, `t1`'s first; for a key in both, `t1`'s value |

```
import table in
let t = table.fromList [["x", 10]; ["y", 20]] > table.set "z" 30 in
show [table.get "x" t, table.getOr 0 "w" t, table.size t]   -- [Some 10, 0, 3]
```

---

#### `hashmap` — hash maps

A *hashmap* (`type HashMap k v = Tip | Bin Number k v (HashMap k v) (HashMap k v)`) is a binary search tree keyed by hash codes, providing expected O(log n) insertion, lookup, and removal. Keys are hashed with the builtin `hash` and compared for equality with `equal`. Key enumeration order is hash order (neither insertion order nor sort order).

The tree is never rebalanced. It does not need to be: `hash` scatters keys, so whatever the insertion order, the tree has the shape of a binary search tree built in random order — average depth about 2 ln n, height about 2.4 log₂ n. Measured over 100,000 keys (consecutive integers, multiples of 1000, pairs, strings): average depth 20.5–21.9, height 38–41, against log₂ n = 16.6. Keys with equal hashes (distinct values that collide) go right and are told apart by `equal`.

Use `hashmap` instead of `table` when the number of entries is large enough that O(n) traversal matters. For small maps and readable literals, `table` is simpler.

| Name | Type | Description |
|------|------|-------------|
| `empty` | `HashMap k v` | the empty hashmap |
| `singleton k v` | `k -> v -> HashMap k v` | single-entry hashmap |
| `fromList pairs` | `List [k, v] -> HashMap k v` | build a hashmap from a finite list of `[k, v]` pairs; for a repeated key the last pair wins (unlike `table`, where the first does) |
| `toList m` | `HashMap k v -> List [k, v]` | all `[k, v]` pairs, in hash order |
| `isEmpty m`, `size m` | `HashMap k v -> Bool`, `HashMap k v -> Number` | inspection (`size` is O(n)) |
| `hasKey k m` | `k -> HashMap k v -> Bool` | `True` if `k` is present; O(log n) |
| `get k m` | `k -> HashMap k v -> Maybe v` | `Some v` if `k` is present, `None` otherwise; O(log n) |
| `getOr def k m` | `v -> k -> HashMap k v -> v` | value for `k`, or `def` if absent; O(log n) |
| `set k v m` | `k -> v -> HashMap k v -> HashMap k v` | insert or replace the entry for `k`; O(log n) |
| `remove k m` | `k -> HashMap k v -> HashMap k v` | remove the entry for `k`; O(log n) |
| `update k f m` | `k -> (v -> v) -> HashMap k v -> HashMap k v` | apply `f` to the value at `k`; no-op if absent; O(log n) |
| `updateOr k f def m` | `k -> (v -> v) -> v -> HashMap k v -> HashMap k v` | apply `f` if `k` is present; insert `def` if absent; O(log n) |
| `keys m` | `HashMap k v -> List k` | all keys in hash order |
| `values m` | `HashMap k v -> List v` | all values in hash order |
| `mapValues f m` | `(v -> w) -> HashMap k v -> HashMap k w` | `f` applied to every value |
| `union m1 m2` | `HashMap k v -> HashMap k v -> HashMap k v` | the entries of both; for a key in both, `m1`'s value |

```
import hashmap in
let m = hashmap.empty
      > hashmap.set "x" 10
      > hashmap.set "y" 20
in
show [hashmap.get "x" m, hashmap.getOr 0 "z" m]   -- [Some 10, 0]
```

**`hashmap` and `table` share their interface** (`empty`, `singleton`,
`fromList`, `toList`, `isEmpty`, `size`, `get`, `getOr`, `hasKey`, `set`,
`remove`, `update`, `updateOr`, `keys`, `values`, `mapValues`, `union`), so
switching one for the other is a change of import. Two differences remain: a
table keeps its entries in order and finds the *first* pair for a repeated key
in `fromList`, a hashmap uses hash order and keeps the *last*; and
`hasValue`, `filterByKey` and `filterByValue` are `table`'s only.

---

#### `set` — hash sets

A *set* (`type Set a = Set (HashMap a Bool)`) is an unordered collection of
distinct values: the key set of a hashmap, so membership, insertion and removal
cost one `hash` and an expected O(log n) walk. Elements are compared with
`equal`; any value without a function in it can be an element. `toList` gives
them in hash order.

`set.fromList *> set.toList` is the O(n log n) way to the
distinct elements of a finite list; `list.nub` is lazy and keeps the order, but
is O(n²).

| Name | Type | Description |
|------|------|-------------|
| `empty` | `Set a` | the empty set |
| `singleton x` | `a -> Set a` | the set holding `x` alone |
| `fromList l` | `List a -> Set a` | the distinct elements of the finite list `l` |
| `toList s` | `Set a -> List a` | the elements, in hash order |
| `isEmpty s` | `Set a -> Bool` | `True` if `s` has no elements |
| `size s` | `Set a -> Number` | the number of elements; O(n) |
| `has x s` | `a -> Set a -> Bool` | `True` if `x` is in `s` |
| `insert x s` | `a -> Set a -> Set a` | `s` with `x` added |
| `remove x s` | `a -> Set a -> Set a` | `s` without `x` |
| `union a b` | `Set a -> Set a -> Set a` | the elements of `a` or `b` |
| `intersection a b` | `Set a -> Set a -> Set a` | the elements of both |
| `difference a b` | `Set a -> Set a -> Set a` | the elements of `a` not in `b` |
| `isSubset a b` | `Set a -> Set a -> Bool` | `True` if every element of `a` is in `b` |

```
import core, list, set in
let seen = set.fromList "mississippi" in
show [set.size seen, set.has (head! "s") seen]   -- [4, True]
```

---

#### `bit` — bitwise operations on 32-bit integers

Built from the existing arithmetic; there are no bitwise builtins. A 32-bit
value and the sum of two of them are exactly representable in the float64 a
Thunky number is, so the results are exact. Every operation takes and returns a
value in `[0, 2^32)`; use `wrap` to bring anything else into range.

`and`, `or` and `not` overload `core`'s logical operations by type: on
numbers they are bitwise, on `Bool`s logical.

| Name | Type | Description |
|------|------|-------------|
| `width`, `size`, `maxValue` | `Number` | `32`, `2^32`, `2^32 - 1` |
| `wrap n` | `Number -> Number` | bring any integer into `[0, 2^32)` by two's-complement wrapping |
| `and a b`, `or a b`, `xor a b` | `Number -> Number -> Number` | the bitwise logical operations |
| `not n` | `Number -> Number` | one's complement within 32 bits |
| `shiftLeft k n`, `shiftRight k n` | `Number -> Number -> Number` | shift by `k`; left shifts drop bits past bit 31 |
| `rotateLeft k n`, `rotateRight k n` | `Number -> Number -> Number` | rotate by `k` |
| `bitAt k n` | `Number -> Number -> Number` | bit `k` (0 is least significant) as `0` or `1` |
| `testBit k n` | `Number -> Number -> Bool` | `True` when bit `k` is set |
| `setBit k n`, `clearBit k n`, `flipBit k n` | `Number -> Number -> Number` | single-bit edits |
| `popCount n` | `Number -> Number` | how many bits are set |
| `toBits n`, `fromBits bits` | `Number -> List Number`, `List Number -> Number` | to and from a list of 32 bits, least significant first |
| `toHex n` | `Number -> String` | eight lowercase hex digits |

```
import bit in
show [bit.xor 12 10, bit.popCount 255, bit.toHex 3735928559]
```

---

#### `bigint` and `bigfloat` — arbitrary-precision integers and floats

A Thunky number is a float64: exact for integers to 2^53, and 53 bits of
significand. `bigint` lifts the first limit, `bigfloat` (built on it) the
second.

The operations have the plain names (`add`, `mul`, `compare`, `toString`, …),
overloading the builtins and each other by type: `add a b` on two `BigInt`s is
`bigint.add`. A number literal is a `Number`, so mixing needs a conversion:
`n > add (bigint.fromNumber 1)`. They read well qualified too, as below.

An **integer** is `type BigInt = BigInt Number (List Number)`: a sign (1 or
-1) and a magnitude, a little-endian list of 32-bit limbs; zero is
`BigInt 1 []`. A **float** is `type BigFloat = BigFloat BigInt Number Number`:
mantissa, exponent and precision, meaning `mantissa * 2^exponent` held to
`precision` significand bits — precision travels with the value, so a computation inherits it instead of
consulting a global setting. Results are truncated toward zero.

The non-commutative operations put the operand first and the value last —
`bigint.sub k n` is `n - k`, `bigint.mod d n` is `n mod d`, `bigint.pow e b` is `b^e` — for
the same reason the `sub`, `div`, `mod` and `pow` builtins do: it is the order
that makes partial application and piping work. `n > bigint.mod m` reduces n; had
the library used mathematical order it would silently have reduced m by n.

Base 2^32 is the largest that keeps a limb, and the sum of two limbs, exactly
representable. Multiplication splits limbs into 16-bit halves, whose products
stay under 2^32, because a full limb product would reach 2^64.

Division is Knuth's Algorithm D: the dividend is consumed a limb at a time into
a running remainder, and each quotient limb is estimated from the top two limbs
of the remainder over the top limb of the divisor, then corrected downward.
Normalising both operands so the divisor's top limb has its high bit set — which
cannot change the quotient — bounds that correction at two steps, which is what
makes the estimate safe rather than hopeful.

| Name | Type | Description |
|------|------|-------------|
| `bigint.zero`, `bigint.one` | `BigInt` | constants |
| `bigint.fromNumber n`, `bigint.fromString s` | `Number -> BigInt`, `String -> BigInt` | conversion in; exact below 2^53 for a number |
| `bigint.toString n`, `bigint.toNumber n`, `bigint.digits n` | `BigInt -> String`, `BigInt -> Number`, `BigInt -> List Number` | conversion out (`bigint.digits` is decimal, most significant first) |
| `bigint.add a b`, `bigint.mul a b` | `BigInt -> BigInt -> BigInt` | arithmetic |
| `bigint.sub k n` | `BigInt -> BigInt -> BigInt` | `n - k` |
| `bigint.mulSmall k n` | `Number -> BigInt -> BigInt` | multiply by a plain number, cheaper than a full multiply |
| `bigint.divMod d n`, `bigint.div d n`, `bigint.mod d n` | `BigInt -> BigInt -> [BigInt, BigInt]`, `BigInt -> BigInt -> BigInt` | truncating division of `n` by `d` (schoolbook, one pass per limb); the remainder takes the sign of `n` |
| `bigint.pow e b` | `Number -> BigInt -> BigInt` | `b^e` by squaring, non-negative `e` |
| `bigint.powMod m e b` | `BigInt -> Number -> BigInt -> BigInt` | `b^e mod m` for a plain-number `e`, reducing at every step so the operands stay the size of `m` |
| `bigint.powModBig m e b` | `BigInt -> BigInt -> BigInt -> BigInt` | the same with `e` an arbitrary-precision integer — a plain `e` cannot exceed 2^53 |
| `bigint.negate n`, `bigint.abs n`, `bigint.sign n`, `bigint.isZero n` | `BigInt -> BigInt`, `BigInt -> Number`, `BigInt -> Bool` | sign handling |
| `bigint.compare a b` | `BigInt -> BigInt -> Ordering` | how `b` compares to `a`, like `core.compare` |
| `bigint.lt t n`, `bigint.lte t n`, `bigint.gt t n`, `bigint.gte t n` | `BigInt -> BigInt -> Bool` | threshold-first predicates, like the builtins |
| `bigfloat.fromNumber p n`, `bigfloat.fromInt p n` | `Number -> Number -> BigFloat`, `Number -> BigInt -> BigFloat` | build at precision `p` (bits) |
| `bigfloat.withPrecision p x` | `Number -> BigFloat -> BigFloat` | the same value carried at another precision |
| `bigfloat.add a b`, `bigfloat.mul a b` | `BigFloat -> BigFloat -> BigFloat` | arithmetic; the result takes the larger precision |
| `bigfloat.sub k x`, `bigfloat.div d x` | `BigFloat -> BigFloat -> BigFloat` | `x - k` and `x / d` |
| `bigfloat.negate x`, `bigfloat.isZero x`, `bigfloat.compare a b` | `BigFloat -> BigFloat`, `BigFloat -> Bool`, `BigFloat -> BigFloat -> Ordering` | as for integers |
| `bigfloat.lt t x`, `bigfloat.lte t x`, `bigfloat.gt t x`, `bigfloat.gte t x` | `BigFloat -> BigFloat -> Bool` | threshold-first predicates |
| `bigfloat.sqrt x` | `BigFloat -> BigFloat` | Newton's method to the working precision |
| `bigfloat.toString digits x` | `Number -> BigFloat -> String` | decimal rendering with that many places, truncated |

```
import bigint, bigfloat, text in
[
  bigint.toString (bigint.pow 100 (bigint.fromNumber 2));
  bigfloat.toString 20 (bigfloat.sqrt (bigfloat.fromNumber 200 2))
] > text.writeList
```

---

#### `json` — JSON parsing and printing

A JSON document is a value of type `Json`, one constructor per JSON type, and a
path step is a `Step`:

```thunky-static
type Json = JNull | JBool Bool | JNumber Number | JString String
          | JArray (List Json) | JObject (List [String, Json]),
type Step = Key String | Index Number
```

A consumer matches the constructors directly:

```thunky-static
total = {
  JNumber n     -> n,
  JArray items  -> items > map total > sum,
  JObject pairs -> pairs > map (second *> total) > sum,
  _             -> 0
}
```

Objects keep their pairs in document order, so printing a parsed document gives
it back unchanged; `get` is therefore O(n) in the number of keys, and `toTable`
hands the pairs to the `table` module.

| Name | Type | Description |
|------|------|-------------|
| `parse text` | `String -> Result Json String` | `Ok value`, or `Err` with the offset and reason of the first error |
| `parse! text` | `String -> Json` | the document; crashes with `parse`'s reason if it is not valid JSON |
| `stringify value` | `Json -> String` | compact text |
| `stringifyPretty indent value` | `Number -> Json -> String` | one member or element per line, indented |
| `isNull value` | `Json -> Bool` | |
| `get key value` | `String -> Json -> Maybe Json` | an object member, or `None` |
| `at index value` | `Number -> Json -> Maybe Json` | an array element, or `None` |
| `path steps value` | `List Step -> Json -> Maybe Json` | follow a chain of `Key k` and `Index i` steps |
| `asNumber`, `asString`, `asBool`, `asArray`, `asObject` | `Json -> Maybe Number`, … | extract, or `None` on a type mismatch |
| `toTable value` | `Json -> Table String Json` | an object's pairs as a `table` |

```
import core, list, json, result in
[json.parse '{"a":[1, 2]}' > result.fmap (json.stringifyPretty 2);
 json.parse '{"a":[1, 2}' > result.fmap json.stringify]
> map (result.fold id id) > map write > eval
```

---

#### `text` — string formatting and parsing

Strings are lists of Unicode code points, so all `list` functions work on them,
including the sublist ones that are the usual string operations (`split`,
`join`, `startsWith`, `replaceAllSub`, `padLeft`, …); this module adds what is
specific to text: characters, lines and words, formatting, and parsing.

**Characters**

Thunky string literals have no escape sequences, so characters that would
normally be written as `\t`, `\n`, etc. must be expressed as integers.

| Name | Type | Description |
|------|------|-------------|
| `char s` | `List a -> a` | the code point of the first character of `s`: the idiomatic character literal, `char 'A'` = `65`, `char '0'` = `48`. Its argument is a non-empty literal, so its empty case is `unreachable` rather than a crash, and `char` is not partial |

The named constants cover the characters that cannot be written literally:

| Constant | Value | Usual escape |
|----------|-------|--------------|
| `nul` | 0 | `\0` |
| `tab` | 9 | `\t` |
| `lf` | 10 | `\n` |
| `cr` | 13 | `\r` |
| `esc` | 27 | `\e` |
| `space` | 32 | |
| `dquote` | 34 | `\"` |
| `quote` | 39 | `\'` (string delimiter — cannot appear in a literal) |
| `backslash` | 92 | `\\` |

**Formatting**

| Name | Type | Description |
|------|------|-------------|
| `lines s` | `String -> List String` | split on line feeds, treating a preceding carriage return as part of the same break (so `"\n"` and `"\r\n"` both end a line, a lone `"\r"` is left alone); a single trailing newline does not add an empty last line, so `lines ""` is `[]` |
| `unlines ls` | `List String -> String` | join with line feeds, without a trailing one — `unlines (lines s)` returns `s` when `s` does not end in a newline |
| `words s` | `String -> List String` | split on runs of whitespace, discarding the empty pieces around them |
| `unwords ws` | `List String -> String` | join with single spaces |
| `trim s` | `String -> String` | remove leading/trailing whitespace |
| `format template values` | `String -> List String -> String` | fill `template` from `values`, left to right: each `%s` takes the next string |

Render other values with `string` first. In a `format` template, `%%s` is
those two characters literally and any other `%` is itself, so `"5% of"` needs no escaping. A placeholder with no value
left is copied through unchanged and surplus values are ignored. String literals
may span lines, so a template can be a whole block of text.

```
import text in
text.format "%s scored %s out of %s" ["Ada"; string 449; string 461] > write
```

**Character classification and conversion**

All functions below take a Unicode code point (an integer, as found in a Thunky string).

| Name | Type | Description |
|------|------|-------------|
| `isDigit c` | `Number -> Bool` | `True` if `c` is `'0'`–`'9'` |
| `isLower c` | `Number -> Bool` | `True` if `c` is `'a'`–`'z'` |
| `isUpper c` | `Number -> Bool` | `True` if `c` is `'A'`–`'Z'` |
| `isAlpha c` | `Number -> Bool` | `True` if `c` is a letter |
| `isAlphaNum c` | `Number -> Bool` | `True` if `c` is a letter or digit |
| `isSpace c` | `Number -> Bool` | `True` if `c` is `space`, `tab`, `lf`, or `cr` |
| `toLower c` | `Number -> Number` | lowercase the character; non-uppercase returned unchanged |
| `toUpper c` | `Number -> Number` | uppercase the character; non-lowercase returned unchanged |
| `stringToLower s` | `String -> String` | lowercase a whole string |
| `stringToUpper s` | `String -> String` | uppercase a whole string |
| `digitToInt c` | `Number -> Number` | digit character → integer (`char '5'` → `5`) |
| `intToDigit n` | `Number -> Number` | integer → digit character (`5` → `char '5'`) |

**Numbers**

| Name | Type | Description |
|------|------|-------------|
| `toNumber s` | `String -> Maybe Number` | `Some` number written in `s`, or `None` if `s` is not exactly one decimal number: an optional sign, digits, optionally a fraction (`.` and digits) and an exponent (`e`/`E`, optional sign, digits). Nothing else is accepted, not even surrounding spaces |
| `toNumber! s` | `String -> Number` | the same, crashing (and quoting `s`) if it is not a number |

The digits are read as one integer and scaled by a power of ten once, so
`toNumber "2.0025"` is the same number as the literal `2.0025`.

**Ordering**

| Name | Type | Description |
|------|------|-------------|
| `compare a b` | `String -> String -> Ordering` | how string `b` compares to `a`, code point by code point; overloads `core.compare` |
| `sort l` | `List String -> List String` | ascending; overloads `list.sort` |

Comparison is code point by code point, so uppercase sorts before lowercase,
and a string sorts before any string that extends it (`"ab"` before `"abc"`).

```
import text, list in
eval < map write [
  list.join ", " ["a"; "b"; "c"];     -- a, b, c
  map text.toUpper "hello"            -- HELLO
]
```

```
import list, text in
show [text.toNumber "123", text.toNumber "12x", list.split "," "one,two,three" > length]
```

**Output**

| Name | Type | Description |
|------|------|-------------|
| `writeList l` | `List String -> List String` | print one string of `l` per line; returns `l` |
| `tableLines rows` | `List (List String) -> List String` | rows of cells as a list of aligned lines, columns separated by two spaces |
| `writeTable rows` | `List (List String) -> List (List String)` | print `rows` as an aligned table; returns `rows` |

`writeList` and `writeTable` return their argument, so they sit in a pipeline the
way `write` and `show` do. `tableLines` is the pure counterpart of `writeTable`,
for a report assembled before it is printed.

Each row is a list of string cells. Columns are padded to the widest cell,
right-aligned when every cell in the column reads as a number and left-aligned
otherwise; short rows are padded with empty cells. Render other values with
`string` first: `xs > map string > writeList`.

```
import text in
text.writeTable [
  ["word"; "count"];
  ["the"; string 1204];
  ["extraordinarily"; string 5]
]
```
