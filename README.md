<p align="center">
  <img src="logo.svg" alt="Thunky" width="112" height="112">
</p>

# Thunky (Þunky)

Thunky (also written Þunky) is a toy programming language built to explore compiler construction,
pure functional programming, lazy evaluation and type inference. It is minimalistic
and functional: a program is a single expression, functions are pure, evaluation
is lazy throughout, and every program is statically typed — with the types
inferred, so a program needs no annotation at all.

## Quick overview

- **Lazy evaluation** — expressions are reduced only as far as needed, enabling
  infinite lists and self-referential definitions as ordinary programming tools.
- **Static types, inferred** — Hindley–Milner inference with let-polymorphism
  checks every program before it runs, and a type error stops compilation with
  a located message. Signatures (`name : Type`) are optional and only pin what
  was inferred; `thunky --dump-types` prints them, ready to paste. Types are
  erased: nothing at run time depends on them.
- **Few built-in types** — the only primitive is `Number`; tuples and functions
  are built in. Everything else — `Bool`, `List`, `Maybe`, `String` (a list of
  code points) and your own types — is declared in Thunky as an algebraic type:
  `type Shape = Circle Number | Rect Number Number`.
- **Pattern matching everywhere** — function application is pattern matching;
  a lambda with multiple cases `{ pat -> body, … }` is the primary control-flow
  construct. Every match must be exhaustive: a missing case is a compile error
  that names it.
- **Purity** — no mutable state, no implicit effects; output is produced only
  via the `show`, `write`, `bwrite`, and `peek` builtins.
- **Four operators** — `>` (pipe), `<` (reverse-pipe), `*>` and `<*` (forward
  and backward composition) — cover the common function-chaining idioms.
- **Standard library in Thunky** — `core`, `list`, `math`, `text`, `maybe`,
  `result`, `comb`, `heap`, `hashmap`, `set`, `treemap`, `treeset`, `queue`,
  `random`, `bit`, `bigint`, `bigfloat`, `parser`, `json`, and the linear
  algebra modules `vec2`,
  `vec3`, `mat2`, `mat3`, `vector`, `matrix` and `linsys` are written in the
  language itself, with a signature on every public binding, and embedded in
  the binary. Only `builtin`, which declares `Bool`, `List`, `String` and the
  builtins' types, is imported implicitly.
  `bit`, `bigint` and `bigfloat` are worth a look
  as a demonstration: 32-bit bitwise operations and arbitrary-precision
  arithmetic, both built from the ordinary float64 arithmetic with no builtins
  added for them.

For the full language reference see [docs/LANGUAGE.md](docs/LANGUAGE.md), and
for the standard library [docs/STDLIB.md](docs/STDLIB.md).

## Installing

Prebuilt binaries for Linux, macOS and Windows (amd64 and arm64) are attached
to every [release](https://github.com/Castux/thunky/releases). Each archive
holds a single `thunky` executable with the standard library embedded in it;
there is nothing else to install.

With a Go toolchain (1.25 or newer), building it yourself is one line:

```sh
go install github.com/Castux/thunky/v2@latest  # installs `thunky` into $GOBIN
```

Or from a clone:

```sh
go build -o thunky .
```

## Usage

```sh
thunky <path> [input]
```

Runs the program at `<path>` on the G-machine. If `[input]` is given, `stdin` and
`bstdin` read from that file instead of standard input (handy in PowerShell, which
has no `<`). Modules are searched for first
beside the program, then in the current directory (`name.th` or `name.þ`), then
in the embedded standard library — so a program can be shipped with its helper
modules and run by path from anywhere. Errors are reported with source
locations on standard error; runtime errors include a reduction trace. Only what
the program itself prints goes to standard output, so `thunky prog.þ > out.txt`
captures the program's output alone.

To inspect the compiler's intermediate forms instead of running the program, pass
one or more dump flags:

```sh
thunky --dump-ast       <path>   # the parsed AST
thunky --dump-types     <path>   # the inferred type of every binding, as signatures
thunky --dump-core      <path>   # the lowered Core IR (slots, captures, thunks)
thunky --dump-bytecode  <path>   # the compiled flat bytecode
```

Any dump flag emits the requested stage(s) to stdout and skips execution. Add
`--to-file` to write each one to a sibling file instead (`.ast`, `.types`, `.ir`, `.bc`).
See [docs/implementation/0.Overview.md](docs/implementation/0.Overview.md#inspecting-the-stages) for the format.

**Editors.** `thunky --lsp` is a language server: an editor that speaks the
Language Server Protocol gets the compiler's errors and warnings as you type,
the type of a binding on hover and as inlay hints, completion (the names in
scope with their types, a module's after `module.`, the modules an import can
name), go to definition (into the standard library too), find references and
highlight them, rename across the files of a project, the outline of a file
and a search of a project's declarations, the signature of the function being
applied, semantic highlighting (functions, parameters, constructors, library
names), and fixes: add the
cases a match misses, add the inferred signature, qualify an
ambiguous name, remove an unused import, fix a `!` mark, turn nested
applications into a `<` or `>` chain, rewrite a lambda point-free. The Zed extension in
[etc/zed](etc/README.md) starts it; nano and micro get highlighting.

`thunky --help` lists every flag; `thunky --version` reports the build. The
exit code is `0` on success, `1` for an error in the program, `2` for a bad
command line, and `70` for a bug in the compiler.

### `pointfree`

A second command rewrites a lambda expression into point-free form using the
`core` combinators, in the spirit of Haskell's pointfree.io:

```sh
go install github.com/Castux/thunky/v2/cmd/pointfree@latest

pointfree "xs -> fdiv (length xs) (sum xs)"    # fork fdiv length sum
pointfree "x -> mul 2 (add 1 x)"               # add 1 *> mul 2
pointfree --math "x -> mul 2 (add 1 x)"        # mul 2 <* add 1
```

See [docs/POINTFREE.md](docs/POINTFREE.md) for what it can and cannot eliminate.

## Example

The program below demonstrates an import, recursive and mutually-visible `let`
bindings, a lazy infinite stream, pattern-matching lambdas, a signature, a
declared type, and the pipe and compose operators.

```
import core, list, math in

let

  -- Primality test: n is prime when no divisor exists in [2, sqrt n]
  divides = d -> n -> eq 0 (mod n d),
  isPrime = n -> rangeIncl 2 (floor (sqrt n)) > none (divides n) > and (gte 2 n),
  primes  = upFrom 2 > filter isPrime,    -- lazy infinite stream of primes

  -- Fibonacci as a self-referential lazy stream (laziness makes this safe)
  fibs = prepend [1; 1] (zipWith add fibs (drop 1 fibs)),

  -- Insertion sort: one case per constructor of List, foldr to build the result
  insert : Number -> List Number -> List Number,
  insert = x -> {
    Empty         -> [x],
    List h t as l -> if (lte h x) (List x l) (List h (insert x t))
  },
  isort = foldr insert [],

  -- A declared algebraic type, and a total function over it
  type Shape = Circle Number | Rect Number Number,
  area = { Circle r -> mul 3.14159 (mul r r), Rect w h -> mul w h }

in

show [
  take 10 primes,                 -- [2; 3; 5; 7; 11; 13; 17; 19; 23; 29]
  take 10 fibs,                   -- [1; 1; 2; 3; 5; 8; 13; 21; 34; 55]
  isort [5; 2; 8; 1; 9; 3],       -- [1; 2; 3; 5; 8; 9]
  map area [Circle 1; Rect 2 3]   -- [3.14159; 6]
]
```

Key things illustrated:

- `upFrom 2 > filter isPrime` — the infinite list of naturals filtered to
  primes; only as many elements are produced as `take 10` demands.
- `fibs` refers to itself in its own definition; laziness prevents infinite
  regress.
- `insert` has one case per constructor of `type List a = Empty | List a (List a)`;
  `[x]` is sugar for `List x Empty`, and `as l` names the whole cell. `if`
  takes the `Bool` that `lte` returns.
- `lte h x` reads as "`x ≤ h`" (threshold-first argument order); `gte 2 n`
  reads as "`n ≥ 2`".
- `foldr insert []` builds the sorted list right-to-left using insertion.
- Only `insert` has a signature, and it could go: every type is inferred
  (`isPrime : Number -> Bool`, `area : Shape -> Number`, …).
- `if` and `and` come from `core`; `map`, `filter` and the rest from `list`;
  `floor` from `math`. `Empty`, `List`, `True` and the literals need no import:
  the builtin module declares them.
- The program body is a single `show` call that prints a 4-tuple of lists.

Delete the `Rect` case from `area` and the program does not compile:

```text
prog.þ:23:12: this match does not cover every value
  missing: Rect _ _
  (add a case for it, or leave it unhandled on purpose with a partial lambda: {! … })
```

## Documentation

| Document | Contents |
|----------|----------|
| [docs/tutorial/](docs/tutorial/README.md) | Hands-on tutorial: 15 chapters from first program to a complete build, with exercises |
| [docs/LANGUAGE.md](docs/LANGUAGE.md) | Full language reference: grammar, types, operators, builtins |
| [docs/STDLIB.md](docs/STDLIB.md) | Standard library reference: every module's interface, and the library's conventions |
| [docs/POINTFREE.md](docs/POINTFREE.md) | The `pointfree` command: lambdas to combinators, its rules and limits |
| [docs/implementation/](docs/implementation/0.Overview.md) | How the compiler works, stage by stage: lexer, parser, resolver, Core IR, bytecode, G-machine |
| [docs/implementation/IMPROVEMENTS.md](docs/implementation/IMPROVEMENTS.md) | Optimization worklog: what was proposed, tried, measured, and rejected |
| [CHANGELOG.md](CHANGELOG.md) | What changed between releases |

## Try it in the browser

The compiler and runtime also build to WebAssembly (`main_wasm.go`), powering a
static documentation site with a playground: every Thunky code snippet in the
language reference and tutorial is editable, and every one that is a whole
program is runnable in place (fragments are editable but have no Run button).
The language reference stays one file here, but the site shows each of its
numbered chapters as a page of its own, like the tutorial's.
The playground itself offers a full editor with example programs, stdin, stage
dumps (AST / Core IR / bytecode), and shareable URLs.

Its example picker carries everything in `examples/`, including all of
[Project Euler](examples/euler/README.md) and
[Rosetta Code](examples/rosetta/README.md). Choosing one that reads input
pre-fills the stdin box with its data file, and one that imports a local module
(`examples/euler/euler.th`) has it fetched and handed to the runtime — the
browser has no filesystem to resolve an import against, so the page supplies
those modules itself.

The site is deployed to GitHub Pages by `.github/workflows/pages.yml`. One-time
setup on the GitHub repository:

1. **Settings → Pages → Build and deployment → Source: "GitHub Actions"**
   (not "Deploy from a branch").
2. The workflow deploys on pushes to `master`; adjust the `branches:` trigger
   if that changes. The *Run workflow* button (workflow_dispatch) deploys
   manually from any state.

The workflow runs `go vet` and the golden suite, builds the wasm binary with the
pinned Go version, assembles the site, smoke-tests the wasm build under Node
against `examples/core_tests.þ`, and publishes — so a red test suite does not
deploy. To build and preview locally:

```sh
web/build.sh            # assembles the site (incl. the wasm build) into _site/
python -m http.server -d _site
node web/smoke.mjs _site examples/core_tests.þ   # headless check of the wasm build
node web/page-smoke.mjs _site                    # headless check of the pages themselves
```

The two smoke tests cover different things: `smoke.mjs` runs a Thunky program
through the wasm binary under Node, while `page-smoke.mjs` drives a headless
Chrome over the DevTools protocol and checks that the documentation renders, a
snippet runs, the language reference's chapter pages match its headings and its
links find them, the playground runs, and a share link round-trips its program
and its standard input. Both run in CI, and neither needs anything installed.

## Contributing

Thunky is a learning project — built to explore compiler construction, not to be
depended on. Issues and pull requests are welcome all the same; expect replies
to be leisurely.

If you change the compiler, `tests/run.sh` (or `tests/run.ps1` on Windows) must
stay green and `examples/core_tests.þ` must exit 0. Both run in CI, along with
`go vet`, the documentation snippet checker, and the two site smoke tests. A deliberate change to output
means re-blessing the golden files — review that diff before committing it.

## License

[MIT](LICENSE.md) — see LICENSE.md for the full text.
