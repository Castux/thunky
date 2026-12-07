# pointfree — lambdas to combinators

`pointfree` is a separate command that rewrites a Thunky expression into
point-free form, in the spirit of Haskell's [pointfree.io](http://pointfree.io).
The output is built from the combinators of the `core` module (see
[the standard library reference](STDLIB.md#core--combinators-tuple-accessors-and-boolean-logic))
and printed with Thunky's composition and pipe operators. The source is in
`cmd/pointfree` (the command line) and `internal/pointfree` (everything else).

```sh
go install github.com/Castux/thunky/v2/cmd/pointfree@latest
# or, from a clone:
go build -o pointfree ./cmd/pointfree
```

In an editor, the language server (`thunky --lsp`) offers the same
transformation as a code action on the innermost lambda around the cursor, in
both styles. It replaces the lambda in place (parenthesized when a braced
lambda stood as an argument), adds `core` or `list` to the import clause when
the result uses their combinators, and is offered only if the file still
type-checks afterwards.

## Usage

```sh
pointfree [--math] [--raw] [expression…]
```

The expression is the arguments joined by spaces, or standard input if there
are none. An optional `import … in` clause is accepted and echoed in the
output. Syntax errors are reported like the compiler's, with exit code `1`. A
bad command line exits with `2`.

| Flag | Effect |
|------|--------|
| `--math` | compose with `<*` and pipe with `<`. The default is `*>` and `>` |
| `--raw` | print the bare bracket abstraction, with no rewrite rules applied |

```text
$ pointfree "xs -> fdiv (length xs) (sum xs)"
fork fdiv length sum
$ pointfree "x -> y -> lt (second x) (second y)"
on lt second
$ pointfree "x -> mul 2 (add 1 x)"
add 1 *> mul 2
$ pointfree --math "x -> mul 2 (add 1 x)"
mul 2 <* add 1
$ pointfree "f -> xs -> filter (x -> not (f x)) xs"
compose not *> filter
$ pointfree "f -> x -> f (f x)"
dup compose
$ pointfree "[a, b] -> add a b"
uncurry add
$ pointfree "x -> [x; 2; 3]"
flip List [2; 3]
$ pointfree "xs -> map (add 1) (map (mul 2) xs)"
map (mul 2 *> add 1)
$ pointfree "x -> {0 -> x, n -> n}"
flip { 0 -> id, n -> const n }
```

### Names in the output

Free names in the input are assumed to mean what `import core, list, maybe`
binds them to. `core.flip` and the other qualified core combinators are read as
the unqualified ones. The output uses, unqualified:

- `id`, `const`, `flip`, `compose`, `ap`, `fork`, `on`, `dup`, `applyTo`,
  `fix`, `uncurry`, `pair`, `first`, `second` (from `core`);
- the list constructors `List` and `Empty`, and `singleton` (from `list`), only
  when a list literal has to be abstracted over (a 2-tuple uses `pair`);
- `gt`, `lt`, `gte`, `lte` and the commutative builtins, when `flip` of a
  builtin collapses (`flip lt` is `gt`);
- `map`, whose fusion rule takes it to be `list.map`.

A variable bound in the input that has one of those names, or the name of a
free variable used elsewhere, is renamed (`id` → `id1`) so it cannot capture a
combinator in a lambda that survives into the output.

## What is eliminated

The input is converted to a term and every bound variable gets a name unique
in the whole expression. Then:

- **Operators** become applications: `a > f` is `f a`, `f < a` is `f a`, and
  `f *> g` and `g <* f` are `compose g f`.
- **`let`** is split into strongly connected groups, in dependency order:
  - a non-recursive binding used once, and not under a lambda, is inlined;
  - any other non-recursive binding becomes `(x -> body) e`, which shares `e`
    exactly as the `let` did;
  - a self-recursive binding becomes `fix (x -> e)`;
  - a mutually recursive group of two or more stays a `let`.
- **Single-name lambdas** `x -> e` are removed by bracket abstraction,
  innermost first:

  | Body `e` | `x -> e` becomes |
  |----------|------------------|
  | no `x` in `e` | `const e` |
  | `x` | `id` |
  | `f x`, no `x` in `f` | `f` (eta) |
  | `f a`, `x` only in `a` | `compose f (x -> a)` |
  | `f a`, `x` only in `f` | `flip (x -> f) a` |
  | `f a`, `x` in both | `ap (x -> f) (x -> a)` |
  | `[a, b]` / `[a; b; …]` | as `pair a b` / nested `List` ending in `Empty` |
  | `{ p1 -> e1, … }` | `flip { p1 -> x -> e1, … }` |

  The last row applies to a lambda that could not be eliminated itself, such as
  one with several cases or a literal pattern. It moves `x` into each branch,
  so the branches become point-free and the cases stay.
- **2-tuple patterns** `[a, b] -> e`, nested to any depth with names at the
  leaves, become `uncurry (a -> b -> e)`. Both force the argument to a 2-tuple
  when applied, so strictness is unchanged.

These are kept as written, with their variables named. Everything around them
is still made point-free:

- lambdas with several cases, or with number, constructor, wildcard or `as`
  patterns (apart from the moving-in described above);
- tuples of three or more elements that contain the variable being abstracted
  (no constructor for them exists in the library);
- mutually recursive `let` groups.

## Rewrite rules

After each lambda is eliminated, and once more at the end, the term is
simplified bottom-up until nothing changes. The rules, written as equations:

```text
id x                 = x
const a b            = a
flip f a b           = f b a
compose f g x        = f (g x)
flip (flip f)        = f
flip add             = add            (also mul, eq, neq, equal)
flip lt              = gt             (gt↔lt, lte↔gte: comparators are threshold-first)
flip const           = const id
flip id              = applyTo
flip applyTo         = id
applyTo a f          = f a
flip (f ∘ g) a       = flip f a ∘ g
id ∘ f = f ∘ id      = f
const a ∘ g          = const a
f ∘ const a          = const (f a)
(a ∘ b) ∘ c          = a ∘ (b ∘ c)
map a ∘ map b        = map (a ∘ b)
flip compose h ∘ f ∘ h = on f h
ap (const f) g       = f ∘ g
ap f (const b)       = flip f b
ap (h ∘ f) g         = fork h f g
fork h id g          = ap h g
ap f id              = dup f          (after the fork rule: fork h f id, not dup (f *> h))
curry id             = pair
curry (uncurry f)    = f
uncurry const        = first
uncurry (const id)   = second
uncurry f [a, b]     = f a b
fix (const a)        = a
pair a b             = [a, b]
List a Empty         = [a]
List a [b; …]        = [a; b; …]
flip List Empty      = singleton
ap f g x, fork h f g x, dup f x, on f g x y: β-reduced only when x (and y) are atomic
```

Here `∘` is `compose`, printed `g *> f` (or `f <* g`). Every rule either shrinks
the term or moves `flip` and `compose` towards a fixed normal form, and none of
them works in the other direction, so simplification terminates. A step limit
guards it anyway.

### Printing

- A composition chain prints as `f1 *> f2 *> …`, in the order the functions
  run.
- A nested application `f (g (h x))`, with at least two functions outside the
  innermost application, prints as the pipeline `h x > g > f`. So does a
  composition applied to a value: `(g *> f) x` is `x > g > f`. With `--math`
  these are `f <* g` and `f < g < h x`.
- A 2-tuple whose second element is a list prints as a list literal.

## Semantics

The rewrites preserve the value of every application under lazy evaluation,
with two caveats that pointfree.io shares:

- **Eta.** `x -> f x` becomes `f`, and Thunky can tell the two apart in two
  places. `seq` forces a lambda without running it, while it does run `f` to
  get it to a function. `equal` compares functions by identity.
- **Error behaviour.** A failed pattern match in the input can turn into a
  failed match inside `uncurry` or `first`, at the same point in evaluation but
  with a different message and trace.

Sharing is preserved. No rule duplicates a non-atomic term, a `let` binding is
only inlined when it is used once and not under a lambda, and the combinators
pass their arguments as shared thunks. `ap`/`fork`/`on` use their argument
twice but evaluate it once.

The result is not unique, and it is not always more readable. Recursion through
`fix` and nested tuple patterns give correct but opaque terms, for example:

```text
$ pointfree "let fact = {1 -> 1, n -> mul n (fact (sub 1 n))} in fact"
fix (flip { 1 -> const 1, n -> applyTo (sub 1 n) *> mul n })
```

[Tutorial chapter 13](tutorial/13-point-free-style.md) discusses when a point-free
form is worth keeping.

## Implementation

`internal/pointfree`, one file per stage:

| File | Contents |
|------|----------|
| `term.go` | the `Term` and `Pattern` types, free-variable tests, substitution |
| `convert.go` | AST → `Term`: renaming apart, operator and `let` desugaring (Tarjan SCCs) |
| `abstract.go` | lambda elimination and bracket abstraction |
| `rewrite.go` | the rewrite rules and the fixpoint driver |
| `print.go` | `Term` → Thunky source, in the forward or mathematical style |
| `pointfree.go` | `Transform`, the entry point: parse, convert, eliminate, simplify, print |

The parser and lexer are those of `internal/syntax`, so the input language is
exactly Thunky's. `pointfree_test.go` checks the printed output of each case
and that the output parses and is idempotent. It also runs the input and the
output on sample arguments on the real engine, against the standard library in
`core/`, and requires `equal` to hold.
