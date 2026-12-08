Thunky (Þunky): a toy programming language and its compiler

- Purely functional, statically typed (Hindley–Milner inference, types erased), lazily evaluated. Language definition in docs/LANGUAGE.md, standard library reference in docs/STDLIB.md (README.md is the short tour); undecided design questions in docs/OPEN-QUESTIONS.md; the type system's design in docs/TYPES-V2-DESIGN.md.
- Compiler in Go. Architecture: `internal/{source,syntax,types,value,core,backend}` (`types` is the checker, between resolution and lowering); `internal/driver` loads a file and its modules and runs the front end, for `main.go` and the language server `internal/lsp` (`thunky --lsp`, used by the Zed extension in `etc/zed`). Demos/tests: `examples/`, `tests/`.
- `thunky pointfree` subcommand (lambdas → `core` combinators, like pointfree.io): `pointfree.go` + `internal/pointfree`, documented in docs/POINTFREE.md, tested by `go test ./internal/pointfree/` (checks outputs on the real engine).
- Browser build: `main_wasm.go` (js/wasm entry) + `web/` (docs site & playground, assembled by `web/build.sh`, deployed to GitHub Pages by `.github/workflows/pages.yml`, smoke-tested headlessly with `node web/smoke.mjs`).

These reference documents MUST be kept up to date. They should be both human-readable and useful as context for an LLM.

I am a 15 years programmer, I worked in network security, games, education.

- Do not dumb down anything, unless I specifically ask for clarification, simplification or explanations.
- Keep your style concise and to the point. You are a tool. No chitchat.
- Do not make assumptions beyond what is in the context files. In doubt, propose several solutions and ask.

The unit tests in examples/core_tests.þ, written in Thunky itself, can be used as a quick regression test. If they all pass, it is likely that the compiler is still working.

## Tuple vs list literals

In Thunky 2, `[` … `]` uses **commas for tuples** and **semicolons (or a single element, or none) for lists**:

- `[a, b]` — a 2-element tuple (fixed size, fields of any types)
- `[a; b]` — a 2-element list = `List a (List b Empty)`
- `[a, b, c]` — a 3-element **tuple**; `[a; b; c]` — a 3-element **list**
- `[a]` (also `[a;]`) — a 1-element **list**; there are no 1-tuples
- `[]` — the empty list, `Empty`

Any comma makes a tuple. `[[k, v]]` is a one-element list of pairs; `[[1, 2]; [3, 4]]` a two-element one.

A list's elements all have one type: values of different types go in a tuple. Lists are taken apart through their constructors, `Empty` and `List h t`, or with list and string literal patterns (`[]`, `[x]`, `[a; b]`, `"abc"`), which are sugar for them; `[h, t]` as a pattern matches a pair, not a list cell. Optional values are `Some x` / `None` (type `Maybe a`), not `[x]` / `[]`. Truth values are `True` / `False` (type `Bool`), not numbers.

Every match must be exhaustive and have no unreachable case, except a **partial lambda** `{! … }`, which deliberately leaves the values its cases miss unhandled (`head! = {! List h _ -> h }`): one of them fails at run time with `head!: unhandled case: []`, the binding name and the location. There is no `crash` builtin.

## Partial functions: the `!` mark

A named binding (module or `let`) that contains a partial lambda or mentions a `!` binding, anywhere in its definition, must be named with a trailing `!`, and a `!` name must be partial: the compiler checks both. `!` means "contains cases left unhandled". Library accessors come in pairs: `head : List a -> Maybe a` and `head! : List a -> a` (likewise `tail`, `last`, `init`, `nth`, `maximum`, `minimum`, `heap.top`, `heap.pop`; `maybe.value!`), plus the `…Or def` forms. For a case that cannot happen but a coverage check cannot see, use `unreachable "message"`; for a case handled by stopping (input the program refuses), `abort "message"` (prints only the message, exit 1), or `maybe.orAbort msg` / `result.orAbort`. Neither marks its caller. Prefer total matches and `orAbort` validation to `!` in programs. Builtin run-time errors (`write` of a non-code-point, …) are not tracked; arithmetic has none: `div`/`mod`/`fdiv`/`fmod` by zero give an infinity or NaN.

## Imports

The only implicit import is the builtin module, `core/builtin.þ`: it declares `Bool`, `List`, `String` and, as bodiless signatures, the builtins' types. Every library module, `core`, `list` and `maybe` included, is imported explicitly: `map` needs `import list`, `if` needs `import core`, `Some` needs `import maybe`. `True`, `Empty`, `List`, literals and builtins need nothing.

Imports (and the builtin module) do not shadow one another: a name defined by several of them is overloaded, and each unqualified use is resolved by type at the end of its binding group (a signature helps decide); an unresolved choice at the top level is an "ambiguous" error, fixed by qualifying (`list.length`, `builtin.add`) or adding a signature. A unit's own declarations, `let`s and pattern variables still shadow imports.

## Comparator convention

The builtin comparators (`lt`, `lte`, `gt`, `gte`) are **threshold-first**: the first argument is the reference value, the second is the value being tested. `lt 4` is the predicate "is less than 4". The natural reading is through the pipe: `x > lt 4` reads as "is x less than 4?". Written as `lt 4 x` it appears reversed but means the same thing: `x < 4`.

The whole standard library is built around this convention:
- `filter (lt 10) xs` — keep elements less than 10
- `takeWhile (gt 0) xs` — take while positive
- `compare a b` (`core`, type `Ordering = Less | Equal | Greater`) is how `b` compares to `a`

Three-way comparators have `compare`'s shape, and every ordered type provides an overloaded `compare` (`core` for numbers, `text`, `bigint`, `bigfloat`):
- `sortBy compare xs` — ascending (stable merge sort); `sortBy (flip compare)` descending; `sortBy (on compare f)` by key; `sortOn f` for a numeric key
- `heap.empty compare` — min-heap (the element that comes first is on top); `heap.empty (flip compare)` max-heap; the heap carries its comparator, so `insert x h`, `pop h`, `uncons h`

## Containers

`list`, `set`, `hashmap`, `treemap`, `treeset`, `queue` and `heap` share names (`empty`, `singleton`, `fromList`, `toList`, `isEmpty`, `size`, `get`, `getOr`, `has`, `hasKey`, `set`, `insert`, `remove`, `update`, `updateOr`, `keys`, `values`, `mapValues`, `union`), resolved by type. `treemap`/`treeset` are ordered and carry their comparator like `heap` (`treemap.empty compare`). There is no association-list type: use `hashmap`, or `list.lookup` on a list of pairs.
