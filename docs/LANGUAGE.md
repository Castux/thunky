# Thunky — Language Reference

Thunky (also written Þunky) is a small, purely functional language with lazy
evaluation and static types. A program is a single expression; every program
is type-checked before it runs, with types inferred, so a program needs no
annotation at all.

This document defines the language. The standard library has its own
reference, [STDLIB.md](STDLIB.md); the [tutorial](tutorial/README.md) teaches
the language from the start.

## Contents

1. [Introduction](#1-introduction)
2. [Lexical elements](#2-lexical-elements)
3. [Grammar](#3-grammar)
4. [Types](#4-types)
5. [Declarations and scope](#5-declarations-and-scope)
6. [Expressions](#6-expressions)
7. [Partial functions](#7-partial-functions)
8. [Modules and programs](#8-modules-and-programs)
9. [Evaluation](#9-evaluation)
10. [Built-in functions](#10-built-in-functions)
11. [Standard library](#11-standard-library)
12. [The thunky command](#12-the-thunky-command)

---

## 1. Introduction

**Principles.**

- **A program is an expression.** There are no statements. Output happens only
  through the builtins `show`, `peek`, `write` and `bwrite`, as their
  applications are evaluated.
- **Static types, inferred.** Hindley–Milner inference checks every program
  before it runs. Signatures are optional: they restrict what is accepted,
  never what an accepted program computes.
- **Types are erased.** Nothing at run time depends on a type: there are no
  type classes and no type-directed dispatch. Overloaded names are resolved
  at compile time ([§8](#8-modules-and-programs)).
- **One primitive type.** `Number` is primitive, tuples and functions are
  built in, and every other type (`Bool`, `List`, `Maybe`, …) is declared in
  Thunky.
- **Purity.** A name is bound once and never reassigned; functions have no
  effect other than the output of the output builtins.
- **Pattern matching.** Every function is a lambda that matches its argument
  against one or more patterns. Every match is exhaustive, unless it is
  marked partial, and a partial function's name says so with `!`.
- **Laziness.** An expression is evaluated only when its value is needed, at
  most once.

**Notation.** The syntax is given as a parsing expression grammar
([§3](#3-grammar)): `:=` defines a rule, `|` is ordered choice, `?`, `*` and
`+` mean optional, zero or more and one or more, and terminals are quoted. In
type schemes, uppercase letters `A`, `B`, `A1` … stand for arbitrary types and
lowercase `a`, `b` for type variables. Examples are
complete programs unless marked otherwise; `-- 12` after an expression gives
its value.

**Conformance.** Two suites make up the conformance suite of Thunky 2:
the golden tests in [`tests/cases`](../tests/README.md), each a program with
its exact output and exit status, and every runnable example in this
reference, [STDLIB.md](STDLIB.md), the [tutorial](tutorial/README.md) and
the README, checked by `etc/check-docs.py`. A change that alters either,
other than a bug fix, is a change to the language.

## 2. Lexical elements

Source text is UTF-8. It is split into tokens from left to right, each the
longest prefix that forms a token; whitespace (space, tab, carriage return,
line feed, form feed) and comments separate tokens and are otherwise ignored.
Tokens need no separator when the boundary is unambiguous: `f(x)` is `f`, `(`,
`x`, `)`. A character that starts no token is an error.

**Comments** start with `--` and run to the end of the line. `-` is otherwise
only the sign of a number literal: there is no minus operator (subtraction is
`sub`, negation `math.negate`), and a `-` not glued to digits is an error.

**Identifiers** are `[a-zA-Z_][a-zA-Z0-9_]*`. The case of the first character
decides the class, everywhere:

- a **name** starts with a lowercase letter or `_` and may end with one `!`
  (`head!`, [§7](#7-partial-functions)). It denotes a value, a module or a type
  variable;
- a **constructor name** (`ConName`) starts with an uppercase letter. It denotes
  a type, an alias or a constructor, and cannot carry `!`.

`_` alone is not a name: it is the wildcard in patterns and the hole in types.

**Keywords** are reserved and are not names: `alias`, `as`, `import`, `in`,
`let`, `module`, `type`, `where`.

**Numbers** are an optional `-` glued to the digits, then a decimal,
hexadecimal or binary literal:

| Form | Pattern | Examples |
| --- | --- | --- |
| decimal | `[0-9]+(\.[0-9]+)?([eE][+-]?[0-9]+)?` | `42`, `3.14`, `1e9`, `2.5e-3` |
| hexadecimal | `0x[0-9a-fA-F]+` | `0xFF`, `0x1f` |
| binary | `0b[01]+` | `0b1010` |

`-3`, `-0x10` and `-1e3` are literals, also as patterns (`{ -1 -> … }`). A
literal is read as the nearest 64-bit floating-point value; one beyond the
largest finite value is an error. A letter, digit or `_` glued to a literal
makes it malformed (`0x`, `1e`, `0b2`, `12ab`). Because the sign belongs to the
literal, `f x-1` is `f x (-1)`.

**Strings** are `"…"` or `'…'`, and may span lines. A string literal denotes
the list of its Unicode code points ([§6](#lists-and-strings)).

- `"…"` runs to the next unescaped `"` and decodes escapes. A backslash
  followed by anything else is an error.

  | Escape | Code point |
  | --- | --- |
  | `\n` `\t` `\r` | line feed, tab, carriage return |
  | `\\` `\"` | backslash, double quote |
  | `\uX…` | the Unicode scalar value written by the longest run of 1 to 6 hexadecimal digits: `\ue9` is `é`, `\u1F600` is `😀`; a hexadecimal character right after needs the six-digit form, `\u0000e9f` is `é` then `f` |

- `'…'` is raw: it runs to the next `'`, and a backslash is an ordinary
  character, which suits text full of backslashes (`'C:\dev'`, patterns). It
  cannot contain `'`.

**Symbols** are `->` `<*` `*>` `{!` `>` `<` `.` `=` `,` `;` `:` `|` `(` `)` `{` `}`
`[` `]`.

## 3. Grammar

This grammar is the complete syntax; the sections that follow give its meaning
and introduce no other form. `Name`, `ConName`, `Number` and `String` are the
tokens of [§2](#2-lexical-elements).

```ebnf
Program     := Imports? Expr
Module      := Imports? 'module' DeclList? ( 'where' DeclList? )?
Imports     := 'import' Name ( ',' Name )* 'in'

DeclList    := Decl ( ',' Decl )*
Decl        := TypeDecl | AliasDecl | Signature | Binding
TypeDecl    := 'type' ConName Name* '=' Ctor ( '|' Ctor )*
Ctor        := ConName TypeAtom*
AliasDecl   := 'alias' ConName Name* '=' Type
Signature   := Name ':' Type
Binding     := Name '=' Expr

Type        := TypeApp ( '->' Type )?
TypeApp     := TypeName TypeAtom* | TypeAtom
TypeAtom    := TypeName | Name | '_' | '(' Type ')' | '[' Type ( ',' Type )+ ']'
TypeName    := Name '.' ConName | ConName

Expr        := Let | Lambda | Operation
Let         := 'let' DeclList 'in' Expr
Lambda      := Pattern '->' Expr

Operation   := Application ( '>' Application )+
             | Application ( '<' Application )+
             | Application ( '*>' Application )+
             | Application ( '<*' Application )+
             | Application
Application := Atom+
Atom        := QualifiedName | ConRef | Name | Number | String
             | '(' Expr ':' Type ')' | '(' Expr ')'
             | '[' ']' | '[' Expr ( ',' Expr )+ ']' | '[' Expr ( ';' Expr )* ';'? ']'
             | ( '{' | '{!' ) Lambda ( ',' Lambda )* '}'
QualifiedName := Name '.' Name
ConRef      := Name '.' ConName | ConName

Pattern     := ( ConRef PatAtom+ | PatAtom ) ( 'as' Name )?
PatAtom     := ConRef | Name | '_' | Number | String | '(' Pattern ')'
             | '[' ']' | '[' Pattern ( ',' Pattern )+ ']' | '[' Pattern ( ';' Pattern )* ';'? ']'
```

- **Operators do not mix.** A chain uses one of the four operators; combining
  two needs parentheses. Application binds tighter than any operator.
- **A lambda extends as far right as possible**, and only an `Expr` can be one:
  as an argument or an operand it must be parenthesized or braced, `map
  (x -> add x 1) l`, `l > map { x -> add x 1 }`. The same holds for `let`.
- **The separator decides between list and tuple.** Any comma makes a tuple,
  of at least two fields; otherwise the brackets hold a list. `[]` is the empty
  list, `[a]` and `[a;]` one-element lists. There are no one-field tuples, and
  parentheses only group.
- **Lists of declarations, cases and elements** take no trailing separator,
  except a list literal's `;`.
- **`as` binds loosest** in a pattern: `List h t as l` names the whole list.
  A constructor pattern with fields, or an `as` pattern, is parenthesized as
  the field of another: `Some (Some x)`, `Some (List h t as l)`.
- The parser reads the left side of `->` as an expression and then checks that
  it has the form of a `Pattern`.

## 4. Types

### Type forms

```text
Number               the primitive type
[A1, …, An]          a tuple, n ≥ 2: structural
A -> B               a function; -> associates to the right
T A1 … An            a declared type or alias applied to its arguments: List Number
a, key               a type variable: a name
_                    a hole, in signatures and annotations only (§5)
```

A declared type or alias is applied to exactly as many arguments as it has
parameters; there are no higher kinds and no partial application of types.

**Values.** At run time a value is a number, a tuple, a function (a lambda, a
builtin, a constructor applied to fewer arguments than its fields, or a
composition), or a constructor applied to all its fields. Types are erased:
nothing at run time records a value's type.

### Numbers

`Number` is the IEEE 754 binary64 type. Integers are exact up to 2⁵³ in
magnitude. `NaN`, `+Inf` and `-Inf` arise from operations (`fdiv 0 1` is
`+Inf`), never from literals. Comparisons follow IEEE 754: `NaN` equals
nothing, itself included, and `-0` equals `0`.

### Builtin types

The builtin module ([§8](#8-modules-and-programs)) declares:

```thunky-static
type Bool = False | True,
type List a = Empty | List a (List a),
alias String = List Number
```

The comparison builtins return `Bool`; list and string literals build `List`
values ([§6](#lists-and-strings)). These declarations are ordinary: they can be
shadowed, and the compiler knows them by identity, not by name.

### Equivalence

- **An alias is its expansion.** `String` and `List Number` are the same type,
  and so are two aliases of one type.
- **Tuple and function types are structural**: `[Number, String]` is one type
  wherever it is written.
- **Declared types are nominal.** After `type UserId = UserId Number` and
  `type OrderId = OrderId Number`, `UserId`, `OrderId` and `Number` are three
  distinct types. Converting is an ordinary function, `{ UserId n -> OrderId n }`.

### Inference

Every expression's type is inferred by Hindley–Milner inference with
let-polymorphism:

- **Bindings are generalized.** The type of a `let` or module binding is
  quantified over the type variables that no enclosing binding constrains, so
  it can be used at different types. There is no value restriction (nothing is
  mutable) and no monomorphism restriction. The variables of an overloaded use
  still undecided at the end of its group are not generalized
  ([§8](#overloading)).
- **Binding groups.** The bindings of one declaration list, and the module
  bindings of the whole program, are split into strongly connected components
  of the reference graph, checked in dependency order and generalized after
  each. Within a component, recursion is monomorphic, unless the binding has a
  complete signature ([§5](#signatures)).
- **Pattern variables are monomorphic** in their case's body.
- One compiled body serves every type a binding is used at: values are uniform
  at run time. A polymorphic constant (`none = []`) is computed once, like
  any other.

```
let
  twice = x -> [x, x],
  map2 = f -> { Empty -> [], List h t -> List (f h) (map2 f t) }
in
  [map2 twice [1; 2], map2 twice "ab"]
```

Here `twice : a -> [a, a]` and `map2 : (a -> b) -> List a -> List b`, used at
`Number` and at `String`.

**Messages name aliases as written.** An alias is transparent to the checker,
but a type that came from an alias (a signature's `Vector`, a string literal's
`String`) is printed under its name in messages and by `--dump-types`, and an
error message ends with the definition of each alias it shows:
`(Vector = List Number)`.

## 5. Declarations and scope

### Declaration lists

A **declaration list** is the body of a module or of a `let`. It holds, in any
order, bindings (`name = expr`), signatures (`name : Type`), and type and alias
declarations. Every name declared in it is visible in the whole list, before
and after its declaration, and in the `let`'s body: bindings may be recursive
and mutually recursive.

There are three namespaces, and a declaration list defines a name at most once
in each:

- **values**: bindings, and pattern variables;
- **constructors**, used in expressions and patterns;
- **types**: declared types and aliases, used in types.

A type and a constructor can therefore share a name, as `List` does. Within one
pattern, a name is bound at most once: `[x, x] -> …` is an error.

### Scope

Scoping is lexical. From innermost to outermost:

1. the variables of a lambda case's pattern, in that case's body;
2. the declarations of each enclosing `let`, in its declaration list and body;
3. the unit's own declarations (a module's list);
4. the **flat layer**: the builtin module and the imported modules, where a
   name defined by several of them is overloaded ([§8](#overloading)).

An inner declaration shadows every outer one of the same name and namespace.
List and string literals are the exception: they always mean the builtin
`List` and `Empty`, whatever those names mean where the literal is written.

### Type declarations

```thunky-static
type Shape = Circle Number | Rect Number Number,
type Tree a = Leaf | Node (Tree a) a (Tree a),
type Json = JNull | JBool Bool | JNumber Number | JString String
          | JArray (List Json) | JObject (List [String, Json]),
alias Table k v = List [k, v]
```

`type` declares a **nominal algebraic type**: its name, its parameters (distinct
names), and its constructors separated by `|`, each followed by the types of
its fields. A type may be recursive. Every type variable in a field must be a
parameter; a parameter need not appear in any field.

Each constructor is a curried function of its fields, or a constant when it has
none:

```thunky-static
Circle : Number -> Shape
Node   : Tree a -> a -> Tree a -> Tree a
Leaf   : Tree a
```

A constructor may be partially applied, piped and passed like any function.
Its fields are evaluated lazily.

`alias` declares a **synonym**: `Name a1 … an` stands for its right side, with
the arguments substituted. Every type variable on the right must be a
parameter; an alias may not refer to itself, directly or through other aliases
(declare a type instead). Holes are not allowed in either declaration.

### Signatures

A **signature** `name : Type` gives the type of the binding of the same name in
the same declaration list. A signature without a binding, or a second signature
for one binding, is an error. (The builtin module alone has signatures without
bindings: they type the builtins.)

```thunky-static
map : (a -> b) -> List a -> List b,
map = f -> { Empty -> [], List h t -> List (f h) (map f t) },

parse : String -> Maybe [_, String],
parse = …
```

- **Rigid variables.** The binding must be at least as general as its
  signature: `f : a -> a` must work for every `a`, so `f = x -> add x 1` is
  rejected. A signature can make a type more specific than the inferred one,
  never more general.
- **Holes.** `_` is filled in by inference, and may become any type, including
  a concrete one: a signature can be written one part at a time.
- **Polymorphic recursion.** A binding whose signature has no hole has its
  declared type before its body is checked, so it can recurse at another type,
  as a function on a nested type must:

  ```
  let
    type Nest a = Flat a | Deep (Nest [a, a]),
    depth : Nest a -> Number,
    depth = { Flat _ -> 0, Deep n -> add 1 (depth n) }
  in
    depth (Deep (Deep (Flat [[1, 2], [3, 4]])))
  ```

- **Scoped type variables.** A signature's variables scope over its binding's
  body: in a signature or annotation inside it, `a` is the outer `a`.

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

**Annotations.** `(e : T)` gives the type of one expression, with the same
rules; its own variables are rigid and quantified over the annotation alone.
`([] : List Number)` is the empty list of numbers.

Signatures and annotations are checked and erased. A program computes the same
result with or without them, whenever it compiles without them; some programs
need one (polymorphic recursion, an overloaded use that nothing else decides).

## 6. Expressions

### Atoms

| Form | Meaning |
| --- | --- |
| `42`, `3.5` | a number |
| `"ab"`, `'ab'` | a `String`: the list `[97; 98]` |
| `x` | the value bound to the name `x` in scope ([§5](#scope)) |
| `m.x` | the value `x` of the imported module `m` ([§8](#qualified-names)) |
| `C`, `m.C` | a constructor |
| `[e1, …, en]`, n ≥ 2 | a tuple |
| `[]`, `[e]`, `[e1; …; en]` | a list ([below](#lists-and-strings)) |
| `{ p1 -> e1, … }` | a lambda ([below](#lambdas)) |
| `(e)` | `e` |
| `(e : T)` | `e`, checked against `T` ([§5](#signatures)) |

A tuple's fields and a list's elements are evaluated lazily.

### Application

`f x` applies `f` to `x`. Application is left-associative, `f a b` being
`(f a) b`, and every function takes one argument: a function of several
arguments is a function returning a function, so it can be applied partially.

```
let add3 = x -> y -> z -> add x (add y z) in
  [add3 10 20 30, (add3 1 2) 3]            -- [60, 6]
```

### Operators

The four operators apply and compose functions:

| Operator | `a OP b OP c` is | |
| --- | --- | --- |
| `>` | `c (b a)` | pipe: the value flows to the right |
| `<` | `a (b c)` | pipe: application written right to left |
| `*>` | `x -> c (b (a x))` | composition, `a` first |
| `<*` | `x -> a (b (c x))` | composition, `c` first |

```
[5 > add 1 > mul 2, mul 2 < add 1 < 5, (add 1 *> mul 2) 5, (add 1 <* mul 2) 5]   -- [12, 12, 12, 11]
```

A composition is a function value; applying it applies its parts in order. A
type error in a chain is reported at the operand that does not accept the
value reaching it.

### Let

`let decls in e` evaluates to `e`, in the scope of the declaration list `decls`
([§5](#5-declarations-and-scope)). The bindings are evaluated lazily, each at
most once ([§9](#9-evaluation)), so a binding may refer to itself to build a
cyclic or infinite value:

```
import list in
let fibs = prepend [1; 1] (zipWith add fibs (drop 1 fibs)) in
  take 10 fibs                             -- [1; 1; 2; 3; 5; 8; 13; 21; 34; 55]
```

### Lambdas

`p -> e` is a function with one case; `{ p1 -> e1, …, pn -> en }` a function
with n cases; `{! p1 -> e1, … }` a **partial lambda**, whose cases may leave
values unhandled ([§7](#7-partial-functions)). Applied to a value, a lambda
matches it against the patterns in order and evaluates the body of the first
case that matches, in the scope of that pattern's variables. All cases have one
argument type and one result type.

```
{ 0 -> 1, 1 -> 0, n -> add n 100 } 7       -- 107
```

### Patterns

| Pattern | Matches | Type |
| --- | --- | --- |
| `x` | anything, binding it to `x` | any |
| `_` | anything | any |
| `42` | a number equal to `42` | `Number` |
| `"ab"` | the string `"ab"` | `String` |
| `[p1, …, pn]` | a tuple whose fields match `p1` … `pn` | `[A1, …, An]` |
| `C p1 … pn` | a value built by `C`, whose n fields match `p1` … `pn` | `C`'s type |
| `[]`, `[p1; …; pn]` | a list of exactly n elements matching `p1` … `pn` | `List A` |
| `p as x` | what `p` matches, also binding the whole value to `x` | `p`'s type |

A constructor pattern gives exactly as many fields as the constructor has.
List and string patterns are sugar for the builtin list constructors: `[p; q]`
is `List p (List q Empty)` and `"ab"` is `List 97 (List 98 Empty)`, so they
combine with constructor patterns (`List 47 rest` matches a string that starts
with `/`). Patterns nest to any depth.

Sub-patterns are matched left to right, and a match forces the value only as
far as the patterns require ([§9](#what-forces-evaluation)):

```
import maybe in
let both = a -> b -> [a, b] > {
  [Some x, Some y] -> Some (add x y),
  [None, _] -> None,
  [_, None] -> None
} in [both (Some 1) (Some 2), both None (Some 2)]   -- [Some 3, None]
```

### Exhaustiveness

**Every lambda must be exhaustive, except a partial one, and no lambda may
have an unreachable case.** A lambda that some value of its argument type
matches no case of is an error naming a missing case; a case every value
matched by is matched by earlier cases is an error too. A match on numbers or
strings needs a case that matches any value.

A partial lambda `{! … }` is the reverse: it must leave some value unhandled,
and one that covers every value is an error.

### Lists and strings

`List` is the type `type List a = Empty | List a (List a)` of the builtin
module. List literals are sugar for its constructors:

| Literal | Means |
| --- | --- |
| `[]` | `Empty` |
| `[a]`, `[a;]` | `List a Empty` |
| `[a; b; c]` | `List a (List b (List c Empty))` |

The elements of a list have one type; values of different types go in a tuple.
The sugar always builds the builtin `List`, whatever the names `List` and
`Empty` mean where it is written.

`String` is an alias of `List Number`: a string literal
denotes the list of its Unicode code points, `"ab"` being `[97; 98]`. Every
list function applies to strings; `write` prints one as text
([§10](#output)).

## 7. Partial functions

A **partial lambda** `{! p1 -> e1, … }` leaves the values its cases do not match
unhandled, deliberately:

```thunky-static
head! = {! List h _ -> h }
```

Applied to an unhandled value, it stops the program with the value, the
innermost named binding it is in, the location of its patterns and a reduction
trace:

```text
core/list.þ:45:13: head!: unhandled case: []
```

The `!` mark makes partiality visible in names:

- A **named binding** (a module or `let` binding) **is partial** when its
  definition contains a partial lambda, or mentions a partial binding,
  anywhere inside it.
- **A partial binding must be named with a trailing `!`, and a binding so named
  must be partial.** Either mismatch is a compile-time error:

  ```text
  first is partial (through a partial lambda): name it first!
  second is partial (through list.head!): name it second!
  safe! is not partial: name it safe
  ```

`!` therefore means "contains a case nobody handled, assumed not to happen".
The library pairs a total form with a partial one: `head` returns a `Maybe`,
`head!` fails on the empty list.

Two builtins stop a program without making their caller partial:

| Builtin | Meaning | Prints |
| --- | --- | --- |
| `unreachable msg` | a case that cannot happen, though no check can see why | `reached the unreachable: msg`, location and trace |
| `abort msg` | a case handled by stopping: input the program refuses | the message alone; exit status 1 |

- The mark is checked on named bindings only. A pattern variable never needs
  it, and the program's body has no name.
- A function is blamed where it is named: `map head! l` makes the binding that
  writes it partial, not `map`.
- Partial means "may fail *when forced*": `let x! = head! [] in 0` does not
  fail.
- The check is syntactic and conservative: `if (isEmpty l) 0 (head! l)` cannot
  fail but is partial. Write the match it stands for (`{ [] -> 0, List h _ ->
  h }`), use a total form (`headOr 0 l`), or `unreachable`.
- The run-time errors of other builtins (`write` of a number that is not a
  code point, …) are not tracked.

A program that validates its input with `abort` and matches every case is free
of `!`:

```
import list, maybe, text in
let number = s -> text.parseNumber s > orAbort (prepend "not a number: " s) in
  list.sum (map number ["3"; "4"; "5"])    -- 12; with "x5": not a number: x5
```

## 8. Modules and programs

### Programs and modules

A **program** is a file holding an optional import clause and one expression,
its body. A **module** is a file holding an optional import clause, the keyword
`module` and a declaration list:

```thunky-static
import math in
module

  type Shape = Circle Number | Rect Number Number,

  area : Shape -> Number,
  area = { Circle r -> mul 3.14159 (mul r r), Rect w h -> mul w h }
```

The file run by `thunky` is a program; an imported file is a module named after
it. A module's declarations are in scope in the whole module.

### Internal declarations

A module may end with a `where` section, its **internal declarations**:
they are visible only inside the module, and those after `module` are its
**interface**, all an import sees. By convention the declarations of both
sections are indented one level.

```thunky-static
module

  empty : Stack a,
  empty = wrap [],

  push : a -> Stack a -> Stack a,
  push = x -> { Stack l -> wrap (List x l) }

where

  type Stack a = Stack (List a),
  wrap = Stack
```

The two sections are one scope: every declaration sees every other, and a name
declared in both is declared twice (an error). They differ only in what an
import sees.

An internal type or alias that the interface names (in a signature, a
constructor's field, an alias) is exported **abstract**: an import can write
`stack.Stack Number`, but not use or match its constructors. An internal type
the interface never names is not exported at all. A qualified use of an
internal name is the error "x is internal to module m".

### Imports

`import m1, m2 in` makes each listed module's declarations — bindings, types,
aliases and constructors — visible unqualified in the unit, in the flat layer
([§5](#scope)). Every unit also imports the **builtin module**
(`core/builtin.þ`) implicitly: it declares `Bool`, `List` and `String` and the
signatures of the builtins ([§10](#10-built-in-functions)), so `True`, `Empty`,
`[1; 2]` and `eq` need no import. Every other module, `core`, `list` and
`maybe` included, is imported explicitly.

Modules may import one another circularly. Each is loaded once, and all module
bindings exist before any is evaluated, so definitions may be mutually
recursive across modules.

An import whose module the unit never uses, qualified or not, as a value, a
constructor or a type, draws a warning. A module counts as used where a use was
resolved to it, not where it merely offered an overload candidate. A warning
does not stop compilation.

### Qualified names

`m.x` denotes the value `x` of module `m`, and `m.C` its type or constructor
`C`, for a module `m` listed in the unit's import clause, or `builtin`. A module
loaded only because another module imports it is not reachable. A qualified
name denotes exactly one declaration: it is never overloaded.

### Overloading

The builtin module and the imports form one layer, in which no module shadows
another and the order of imports does not matter. A value or constructor name
defined by several of them is **overloaded**, and each unqualified use of it is
resolved by type:

1. Each candidate whose type unifies with the use's type is kept.
2. At the end of the binding group the use is in, after the group's signatures
   are checked, a use with one candidate left is resolved to it; a use with none
   is a type error listing the candidates.
3. A use with several candidates left waits for the enclosing group, its type
   variables kept out of generalization; at the top level (a module binding or
   the program), it is an error, "`remove` is ambiguous here", resolved by
   qualifying the name or adding a signature.

Unification only removes candidates, so resolving a use as soon as one
candidate is left never changes the outcome. There is no priority between
candidates: two imports defining a name at the same type make every use
ambiguous until qualified.

```thunky-static
import list, set in
let
  dropZeros : List Number -> List Number,
  dropZeros = removeAll 0 *> remove 0      -- list.remove: the signature decides
in …
```

Type names are not overloaded: a type name defined by several imports must be
qualified wherever it is used.

Overloading exists only in the flat layer. A declaration list cannot define a
name twice, even at different types, and the unit's own declarations shadow
the flat layer: inside a module that defines `add`, the plain `add` is that
one, and `builtin.add` the builtin. This keeps three properties: a program
type-checks without signatures, a use is resolved only when exactly one
candidate fits, and a qualified name always resolves. A type and its
operations therefore go in a module of their own, which serves as their
namespace (`vec2`, `vector`, `matrix`).

### Module search

For `import m`, the file `m.th`, or else `m.þ`, is looked for in:

1. the directory of the program being run;
2. the current working directory;
3. the standard library embedded in the binary.

The first found is used: a local file shadows the library module of the same
name, and a program named `json.þ` is its own `json` module. In the browser
the playground supplies the program's local modules first, then the embedded
library.

## 9. Evaluation

### Running a program

Running a program evaluates its body to weak head normal form (its outermost
constructor, tuple, number or function) and discards the value. Everything a
program prints is printed by output builtins applied along the way, in the
order they are evaluated. Nothing else is evaluated:

```text
[show 1, show 2]          prints nothing: the tuple's fields are not needed
show [show 1, show 2]     prints 1, 2, then [1, 2]
```

### Laziness

An expression is evaluated when its value is needed, and only to weak head
normal form; its parts are evaluated when they are needed in turn. Every value
is **memoized**: once evaluated, a binding, an argument, a field or an
intermediate result is shared and never evaluated again. A binding may
therefore refer to itself, and infinite structures are ordinary values as long
as a finite part is used:

```
import list in
take 5 (upFrom 1)                          -- [1; 2; 3; 4; 5]
```

### What forces evaluation

- **Application** evaluates the function position to a function.
- **Matching** a number pattern evaluates the value to a number; a tuple,
  constructor, list or string pattern evaluates it to weak head normal form,
  even for a type of one constructor. A name or `_` evaluates nothing. Fields
  are evaluated only as nested patterns require.
- **Builtins** evaluate their arguments as [§10](#10-built-in-functions)
  states: arithmetic and comparisons their numbers; `seq` its first argument
  to weak head normal form; `equal`, `hash`, `string`, `eval` and `show`
  their arguments fully, `peek` to a bounded depth; `write` and `bwrite` the list and its
  elements.
- **Running the program** evaluates its body to weak head normal form.

Types change none of this: a well-typed program evaluates exactly what it
would without its types.

### Run-time errors

A well-typed program stops with an error, a source location and a reduction
trace on:

- a partial lambda applied to a value it leaves unhandled;
- `unreachable`; `abort`, which prints only its message;
- `write` given a number that is not a Unicode code point, `bwrite` one that is
  not an integer from 0 to 255;
- `hash` of a value containing a function;
- `stdin` reading input that is not valid UTF-8;
- a value that depends on itself without progress, `let x = add 1 x in x`:
  forcing it needs it while it is being computed. This error has a trace but
  no source location.

No other match can fail, since every other lambda is exhaustive. A computation
that never reaches a value, such as a function calling itself with the same
argument (`let f = n -> f n in f 1`), is not detected: its evaluation does not
terminate.

## 10. Built-in functions

The builtins are the primitives the runtime implements. Their types are the
signatures of the builtin module; they need no import, and `builtin.name`
always reaches one.

**Argument order.** A binary builtin takes its *right* operand first, so that
its partial application reads as an operation: `sub 1` subtracts one, `div 2`
halves, `lt 0` is "is negative", and `x > lt 4` reads "x is less than 4". The
library follows the same order ([STDLIB.md](STDLIB.md#conventions)).

| Builtin | Type | Value |
| --- | --- | --- |
| `add a b` | `Number -> Number -> Number` | `a + b` |
| `sub a b` | `Number -> Number -> Number` | `b − a` |
| `mul a b` | `Number -> Number -> Number` | `a × b` |
| `fdiv a b` | `Number -> Number -> Number` | `b / a`; `fdiv 0 x` is an infinity or `NaN` |
| `div a b` | `Number -> Number -> Number` | `b / a` on integers: both truncated toward zero, the quotient too; `div 2` of −7 is −3; `div 0 x` (and `div 0.5 x`) is an infinity or `NaN` |
| `mod a b` | `Number -> Number -> Number` | the remainder of `div a b`, with the sign of `b`: `mod 3` of −7 is −1; `NaN` when `a` truncates to 0 or `b` is infinite |
| `fmod a b` | `Number -> Number -> Number` | `b − a × trunc(b / a)`, on reals; `fmod 0 x` is `NaN` |
| `pow a b` | `Number -> Number -> Number` | `bᵃ`: `pow 2 x` is `x²` |
| `sqrt a` | `Number -> Number` | `√a`; `NaN` for `a < 0` |
| `exp a`, `log a` | `Number -> Number` | `eᵃ`, and the natural logarithm: `NaN` for `a < 0`, −∞ at 0 |
| `sin a`, `cos a` | `Number -> Number` | trigonometry, in radians |
| `atan2 y x` | `Number -> Number -> Number` | the angle of the point (x, y), in (−π, π]; the first argument is `y`, as everywhere else this function exists |
| `eq a b` | `Number -> Number -> Bool` | `a = b` |
| `neq a b` | `Number -> Number -> Bool` | `a ≠ b` |
| `lt a b` | `Number -> Number -> Bool` | `b < a` |
| `lte a b` | `Number -> Number -> Bool` | `b ≤ a` |
| `gt a b` | `Number -> Number -> Bool` | `b > a` |
| `gte a b` | `Number -> Number -> Bool` | `b ≥ a` |
| `equal a b` | `a -> a -> Bool` | structural equality |
| `hash a` | `a -> Number` | a structural hash, an integer in [0, 2⁵³) |
| `string a` | `a -> String` | the text `show` prints for `a` |
| `seq a b` | `a -> b -> b` | `b`, after evaluating `a` to weak head normal form |
| `eval a` | `a -> a` | `a`, evaluated fully |
| `show a` | `a -> a` | `a`, after printing it |
| `peek a` | `a -> a` | `a`, after printing it within bounds |
| `write s` | `String -> String` | `s`, after printing it as text |
| `bwrite l` | `List Number -> List Number` | `l`, after writing its elements as bytes |
| `stdin` | `String` | the standard input, decoded from UTF-8 |
| `bstdin` | `List Number` | the standard input, as bytes |
| `unreachable msg` | `String -> a` | stops the program ([§7](#7-partial-functions)) |
| `abort msg` | `String -> a` | stops the program with exit status 1 ([§7](#7-partial-functions)) |

### Structural builtins

`equal`, `hash`, `string`, `eval`, `show` and `peek` inspect a value's run-time
structure, which a parametric function could not: by its type alone,
`string : a -> String` would be constant. They never return a value of type `a`
they were not given, so the type system stays sound; only the "free theorems"
fail for code that calls them.

- `equal` compares numbers as IEEE 754 does, tuples field by field, and
  constructor values by constructor and then field by field, evaluating only as
  far as needed to find a difference. Functions are equal only if they are the
  same value: `equal (add 1) (add 1)` is `False`. Its two arguments share a
  type, so `equal 1 "1"` is rejected.
- `hash` is consistent with `equal` on values without functions (equal values
  hash equally); it is the low 53 bits of a 64-bit FNV-1a hash, not
  cryptographic.

### Output

`show`, `peek`, `write` and `bwrite` are the only output; each returns its
argument, so it can be inserted anywhere in an expression, and prints when that
application is evaluated. Like every value, the application is evaluated once:
`let x = show 1 in add x x` prints `1` once, and `xs > peek > show` prints two
lines.

`show` prints a value as it would be written, followed by a newline:

- numbers: integers of magnitude up to 2⁵³ in full (`-0` as `-0`), others in
  the shortest form that reads back exactly (`0.1`, `1e-06`, `1e+21`), and
  `NaN`, `+Inf`, `-Inf`;
- tuples with commas (`[1, 2]`), lists with semicolons (`[1; 2]`): the two
  never print alike. A string is a list and prints as its code points:
  `show "ab"` prints `[97; 98]`;
- constructor values as applied, parenthesizing a field that is an applied
  constructor or a negative number: `Some (Some (-2))`, `Node Leaf 1 Leaf`;
- functions as `<function>`, except that a module binding prints as its name
  (`map`).

A cyclic value prints the name of its binding where it repeats. `peek` prints
like `show` but at most 100 elements per list and 50 levels of nesting, which
makes it safe on infinite values. `string` returns the text `show` would print,
without printing it.

`write` prints a string as UTF-8 text, without adding a newline. `bwrite`
writes each element as one byte.

### Standard input

`stdin` and `bstdin` are values, not functions: each is the whole standard
input as a lazy list, read as far as it is evaluated. Evaluating a part that
has not arrived yet waits for it; the end of input is the end of the list.
`stdin` decodes UTF-8 into code points, `bstdin` gives the bytes undecoded.
Both read one shared stream: every reference sees the same once-read input.

```thunky-static
import list in
write (take 5 stdin)                       -- echo the first five characters
```

## 11. Standard library

The standard library is twenty-two modules written in Thunky and embedded in
the binary. Its reference is [STDLIB.md](STDLIB.md).

## 12. The thunky command

```sh
thunky [flags] <path> [input]
```

`thunky` loads the program at `<path>` and the modules it imports, checks it
and runs it. Diagnostics go to standard error, so standard output holds only
what the program prints. Errors found before running (lexical, syntax,
resolution, type) are reported with their location and the program does not
run; warnings do not stop it.

`[input]` names a file that `stdin` and `bstdin` read instead of standard
input, byte for byte. More than one is a command-line error.

| Exit status | Meaning |
| --- | --- |
| `0` | success |
| `1` | an error in the program, at compile or run time, or `abort`; an unreadable input file |
| `2` | a bad command line |
| `70` | an internal error of the compiler: a bug in Thunky |

| Flag | Effect |
| --- | --- |
| `--dump-types` | print the type of every binding of the program and of the modules it imports explicitly, as signatures ready to paste, and do not run |
| `--dump-ast`, `--dump-core`, `--dump-bytecode` | print the parsed syntax, the lowered core or the bytecode, and do not run |
| `--to-file` | write each dump to a file beside the program instead of standard output |
| `--lsp` | run the language server on standard input and output, for an editor; takes no path |
| `--version`, `--help` | print the version, or the usage and flags |

Two subcommands take the place of the path: `thunky fmt [--check] [files…]`
lays source files out (experimental, see [FMT-PROPOSAL.md](FMT-PROPOSAL.md)), and
`thunky pointfree [--math] [--raw] [expression…]` rewrites an expression into
point-free form (see [POINTFREE.md](POINTFREE.md)).
