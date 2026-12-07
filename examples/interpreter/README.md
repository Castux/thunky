# Thunky, in Thunky

> **Deprecated.** This interpreter is no longer kept in step with the language.
> It follows Thunky 2 up to the builtin module, literal patterns and the `!`
> mark (its sources compile and it reads the current library), but not
> overloading by type: imports here still shadow one another. Its conformance
> score below predates the `overloading/` and `partial/` test cases and is not
> re-measured. It may be brought up to date later.

A Thunky 2 interpreter written in Thunky 2: lexer, parser, evaluator and
driver, in 1108 lines across five files, against the 4845 lines of Go it models
(`internal/syntax`, `internal/core`, `internal/backend`). It leaves out the
1637 of `internal/types`: types are erased, so a well-typed program runs the
same without them, and this interpreter checks none.

```sh
examples/interpreter/bundle.sh myprogram.þ | thunky examples/interpreter/interp.þ
examples/interpreter/bundle.sh myprogram.þ input.txt | thunky examples/interpreter/interp.þ
examples/interpreter/run-cases.sh          # the conformance corpus
```

| File | |
|------|--|
| `lex.th` | source text to tokens, with offsets |
| `parse.th` | tokens to a syntax tree; desugars pipes, composition and annotations, skips types |
| `value.th` | runtime values, and rendering them the way the compiler does |
| `eval.th` | environments, pattern matching, application, evaluation, primitives |
| `interp.þ` | the driver: reads a bundle, loads modules, runs the program |
| `bundle.sh` | packs a program, the standard library and its input into one stream |
| `run-cases.sh` | runs `tests/cases/` through it and diffs against `.expected` |

`dump-tokens.þ` and `dump-ast.þ` print the lexer's and the parser's output for
the program on their standard input.

## What it scores

**68 of the 116 conformance cases pass**, compared against the `.expected`
files the *compiler* produced — so nothing here is graded against a hand-written
answer. Every failure is a diagnostic case:

| Failing | Why |
|---------|-----|
| 13 `type-errors/`; 5 `errors/` (`apply-non-function`, `bad-write`, `bad-bwrite-type`, `non-number-arith`, `no-pattern-match`); 4 `exhaustiveness/` | the compiler rejects the program before it runs: a type error, or a match that is not exhaustive or has an unreachable case. This checks no types, so it runs the program, and prints what it computes until something cannot go on |
| 4 `types/` | they run the compiler with `--dump-types`, and expect the inferred signatures |
| 2 `errors/` (`unbound-name`, `duplicate-binding`) | name resolution errors, which the compiler reports before running; here an unbound name is reported only if it is reached, and a duplicate binding is the later one |
| 5 `lexing/`, 6 `parsing/` | the message text and format differ from the compiler's |
| 9 `errors/` (`partial-lambda`, `unreachable-lazy-message`, `div-by-zero`, `mod-by-zero`, `partial-head`, two `bad-write-…`, two `bad-bwrite-…`) | the same run-time error stops the program, with the same message, but located in the interpreter's source rather than the interpreted program's |

No case that tests *language semantics* fails. Numbers, strings, tuples, lists,
declared types and constructors (as values, as functions, in patterns, with
`as` and `_`), a local `List`/`Empty` pair taking over list literals,
multi-case lambdas, `let` with mutual recursion, all four operators, imports
and qualified names, laziness, infinite structures, `peek`'s bounds, `stdin`
and `bstdin` all behave. Beyond the corpus, `examples/core_tests.þ` — 623
assertions over the whole standard library — interprets to output identical to
the compiled run's. `errors/stdin-invalid-utf8` passes
by construction:
the bundle carries the invalid byte, and the host fails reading it with the
compiler's own message.

## The two things worth reading it for

**Laziness is inherited, not implemented.** The evaluator has no thunk type, no
memo table, and no forcing machinery. An application is one line:

```
EApply f a -> apply (expression env f) (expression env a),
```

The host does not evaluate the argument in order to build that call, so the
object language is call-by-name for free; and because the host memoises every
value once forced, and the argument is a single shared host value, it is
call-by-*need*. On a strict host the same interpreter needs an explicit thunk
object and a mutable store. That an interpreted `take 5 (upFrom 1)` terminates,
and an interpreted self-referential `fibs` produces `[0; 1; 1; 2; 3; 5; 8; 13]`,
is the evidence.

**The recursive knots tie themselves.** A `let` group's environment contains
values evaluated *in that same environment*:

```
letEnv = outer -> decls ->
	let inner = bindAll (declarations "" inner decls) outer
	in inner,
```

The module table is the same shape one level up — a module's declarations are
evaluated in an environment built from the modules it imports, and the table is
defined in terms of itself, so circular imports work and nothing is parsed until
something names it. Bundling all twelve standard library modules therefore costs
nothing for a program that imports two, beyond the prelude every program
imports.

## What the types changed

The Thunky 1 interpreter encoded tokens, syntax trees and runtime values as
tuples tagged with small integers, told apart by their arity. Each is now a
declared type — `Token`, `Expr`, `Pattern`, `Decl`, `Value`, `Primitive` — and
every match on one is checked for exhaustiveness, so a new syntax form cannot
be forgotten by the evaluator. Where a match is partial on purpose, the case it
leaves out is a type error in the interpreted program, which the compiler would
have rejected; it ends in `abort`, the interpreter refusing the program.

Three representation decisions come from the compiler's own run time:

- **`False` and `True` are two fixed constructors** (`VData` with negative
  identities), because the comparison builtins build them without seeing
  any declaration; `builtin.Bool`'s declaration binds its names to those two.
  **`builtin.List` cells are `VCons` and `VEmpty`**, distinct from tuples, which is what lets
  `show` print `[1, []]` and `[1]` apart. Every other constructor is `VData`.
- **A constructor's identity is where it is declared.** The lexer numbers each
  source's offsets from an origin of its own, so a declaration's offset is
  unique across the program, and two `type T = A`s in different scopes stay
  distinct.
- **A constructor pattern is resolved by looking its name up**, in the scope the
  lambda was written in, and what the name is bound to says how to match:
  `VEmpty` or the list cell constructor for a list, an identity for anything
  else. Constructors and values share one map; the
  uppercase initial keeps them apart. List and string literals are built from
  `builtin.List` and `builtin.Empty`, which no declaration shadows.

## What it cost

`tests/cases/laziness/infinite-take.þ` runs in 54 ms natively and 1.8 s
interpreted, nearly all of it fixed: parsing the library modules it imports
(`core` and `list`, and through `list`, `maybe` and `math`) takes most of it. Past that the interpreter is about
200 times slower than the compiled program — a strict sum over 5,000 numbers
costs it 6 s, where natively 50,000 take 0.3 s.

Most of that is names. Every reference is a lookup, and a lookup in a hash map
written in Thunky walks a tree of a dozen levels, each one a few comparisons
and calls of `if`; an insertion copies such a path. Keeping the names bound by
patterns on a short list in front of the map, so that binding an argument
costs nothing and finding it little, halved the run time of that sum. The rest
would need names resolved before evaluation — positions in a frame instead of
strings in a map — which is a compiler pass this interpreter does not have.

## Deliberately not done

**Type checking.** Hindley–Milner inference, exhaustiveness and unreachability
checks, signatures: everything `internal/types` does. A type or alias
declaration is parsed for its constructors and arities and nothing else; a
signature or an annotation is parsed and dropped.

**Diagnostics.** The compiler reports errors with a source location, the
offending line, a caret span and a reduction trace. This interpreter reports
parse errors with a line and column, and stops on a run-time error with the
host's `abort` or `unreachable` — the former located nowhere, the latter in
its own source, not the program's. Matching the
compiler's output would mean carrying positions through every value and every
application, which is a bigger change than the evaluator itself.

**Function identity.** Natively `equal f f` is 1 and `show` prints a named
function by its name; here functions are never equal and always print as
`<function>`. A pure host has no identity to compare, and the name is the
compiler's own bookkeeping.

**A module system for the interpreted program.** The interpreter can only read
standard input, so its input is a bundle; a program cannot import a module the
bundle did not carry.

## Notes from building it

Four bugs are recorded in the source where they happened, because each is a
property of the language rather than a slip:

- **The argument order of `sub`, hidden by commutativity.** `apply` appends
  arguments as they arrive, and `runPrimitive` reversed them again. `add 1 2`
  was right, so arithmetic looked fine; `sub 1 n` computed `1 - n`, so a
  countdown ran *away* from its base case. It surfaced as 92,028 evaluations of
  a three-step recursion, and was found by counting evaluations rather than by
  reading code — there is no debugger, and `peek` prints a value rather than a
  trace.
- **`eval` is a builtin with no namespace.** The evaluator's main function was
  called `eval`, which shadowed the builtin for every importer; the driver's
  `run > eval` then built a partial application and printed nothing at all —
  exit 0, no output, no error. It is called `expression` for that reason. A
  later missed rename left one `eval extended body`, where the *builtin* `eval`
  silently accepted an environment and returned it. Under Thunky 2 that one
  would not have type-checked.
- **`[head, tail]` versus `[head; tail]` in the value representation.** In
  Thunky 1 a cons cell's items were a two-element list, and written with a
  comma it was a two-tuple instead — so every list was one element long, and
  `write "hello"` printed `h`. A cell is now `VCons head tail`, and the mistake
  is a type error.
- **`show` renders before it prints.** Writing the rendering as it is produced
  interleaves any output that rendering causes — a `peek` inside the value —
  with the line being printed. The compiler builds the whole line first, so
  `show` and `peek` force their rendering with `eval` before writing it.

Failure is still a value in the parser: every parser returns `Ok value rest` or
`Err message offset`, and `andThen` passes failures along. Thunky 1 had no way
out of a computation, so the evaluator could only report a runtime error and
carry on with an empty tuple; Thunky 2's `abort` gives it one, and it stops the
way the compiled program would.
