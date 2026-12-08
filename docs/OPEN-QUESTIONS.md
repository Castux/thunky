# Open questions and future work

What is not settled or not done, and what was decided against.

## In progress

- **`thunky fmt`** is experimental ([FMT-PROPOSAL.md](FMT-PROPOSAL.md)): its
  layout is to be settled from `etc/fmt-preview.sh`, and the choices marked
  **Default** there confirmed. Then: `--diff`; reformatting `core/`,
  `examples/`, `bench/` and `tests/cases/` in one commit; `thunky fmt --check`
  in CI; formatting in the language server.
- **A memory limit** flag, stopping with a clean "out of memory" error.

## Deferred

- **The I/O model.** Adding builtins is additive; changing the model (a
  command list as the program's value, an `IO` type) is not.
- **Diagnostics** beyond the current messages.
- **Projects of more than one directory.**
- **Linear algebra:** `lu`, `qr`, `leastSquares`, `cholesky`, `eigenSym`, and
  elimination over other scalars (integers mod p, rationals, `bigint`).

## Declined

Guards, `thunky test`, `thunky doc`, a REPL or `-e`, and a native `BigInt`
(the library is written in Thunky).

## Out of scope

Records with named fields (additive later), type classes (explicit comparators
and overloading by import instead), an integer type (`Number` is binary64;
`bigint` covers the rest), an FFI, concurrency, a package registry.

---

## Proposals from the 2.0 RC review

A review of the whole project at commit `92f240d` (2026-12-08): the compiler
and runtime, the language and its library, and the tooling. Each item is a
proposal, not a decision. Items are numbered by area: **C** compiler and
runtime, **L** language, **S** standard library, **T** tooling.

Every behaviour quoted was reproduced on that commit (darwin/arm64, Go
1.26.4). Items marked *(read, not run)* come from reading the code only.
Timings are single runs with `/usr/bin/time -l`; "RSS" is peak resident
memory.

Baseline, all green: `go vet`, `go test ./...`, `tests/run.sh` (146 cases),
`etc/check-docs.py` (349 runnable examples), `examples/core_tests.þ`
(826 assertions), `node web/smoke.mjs`.

### Summary: what to settle before 2.0.0

These either break a stated guarantee, or cannot be changed after the release
without breaking programs.

| Item | Why before 2.0 |
| --- | --- |
| [C1](#c1-the-strictness-pass-changes-what-a-program-prints) | the optimizer changes output order and which error is reported; a regression from rc5 |
| [C2](#c2-a-soundness-hole-an-annotation-over-an-overloaded-name) | a type-checked program reaches a machine guard |
| [C3](#c3-internal-compiler-errors-on-ill-typed-programs) | exit 70 on ordinary type errors |
| [C4](#c4-diagnostics-lose-the-source-line-on-a-last-line-without-newline) | every diagnostic, in every tool |
| [C5](#c5-go-stack-overflows) | `equal`, `eval`, `show`, `hash` and the parser die with a Go trace |
| [L1](#l1-write-and-the-trailing-newline) | the reference and the implementation disagree on `write` |
| [L2](#l2-equal-and-hash-on-abstract-types) | `equal` and `hash` see through abstract types |
| [L3](#l3-the-u-escape) | a syntax change, breaking later |
| [S1](#s1-bugs) | library bugs, several of them hangs |
| [S2](#s2-arguments-out-of-range) | `take -1`, `range 5 3`: the behaviour becomes the contract |
| [S3](#s3-space-length-ranges-and-container-updates) | `length` of a long list takes gigabytes |
| [S5](#s5-names-and-signatures-to-fix-while-they-can-change) | names and argument orders freeze at 2.0 |
| [C6](#c6-output-is-unbuffered-and-write-errors-are-ignored), [T1](#t1-the-playground-freezes-on-output-heavy-programs) | output speed; the playground freezes |

---

### C. Compiler and runtime

#### C1. The strictness pass changes what a program prints

`internal/core/strict.go` marks an argument strict when the callee certainly
forces it, and the argument is then evaluated before the call. Whatever the
callee does *before* forcing it (output, `abort`, `unreachable`, a partial
lambda) now happens after, or not at all.

| Program | 2.0.0 (unreleased) | rc5, and [§9](LANGUAGE.md#9-evaluation) |
| --- | --- | --- |
| `let f = x -> seq (show 1) (add x 1) in show (f (show 2))` | `2 1 3` | `1 2 3` |
| `let g = a -> b -> add a b in g (show 1) (show 2)` | `2 1` | `1 2` |
| `let f = x -> seq (unreachable "first") (add x 1) in f (abort "second")` | `second` | `reached the unreachable: first` |
| `check = n -> rest -> seq ({ True -> abort "negative", False -> 0 } (lt 0 n)) rest`, called as `check -1 (loop 1)` with `loop = n -> loop n` | does not terminate | `negative` |

The same function called through an alias (`h = g`) keeps the lazy order, so
the behaviour depends on whether the call is "known". The last row
contradicts `4.Core IR and Lowering.md`, "only the order of evaluation
changes, never whether the program terminates".

Options:

1. **Restrict the analysis** (recommended): an argument is strict only if
   nothing observable can precede its forcing in the callee. That means no
   output builtin, `abort`, `unreachable` or partial lambda reachable before
   the force, and no forcing of *another* argument that the caller passes an
   observable expression for. `seq`'s second operand never counts.
2. **Keep the analysis, evaluate in the callee's order**: the strict
   arguments are evaluated at the call site in the order the callee forces
   them. Fixes the order of two arguments, not output inside the callee.
3. **Specify the relaxed semantics**: [§9](LANGUAGE.md#9-evaluation) says
   that the order of output, and which of several errors is reported, is
   unspecified between a strict function and its arguments, as GHC does for
   exceptions. This gives up "printed in the order they are evaluated" as a
   reasoning tool for `show` and `peek` debugging.

Whichever is chosen: a switch that disables `strict.go` and `inline.go`
(a hidden flag or an environment variable), and a test that runs
`tests/cases` and the examples both ways and compares outputs. Nothing
currently compares optimized against unoptimized evaluation.

#### C2. A soundness hole: an annotation over an overloaded name

`internal/types/check.go:430-438`: `Annot` generalizes without resolving or
pinning the overloads pending inside it.

```text
-- ma.þ:  module e = [1; 2]
-- mb.þ:  module e = 5
import ma, mb in
{ List h _ -> h 3, Empty -> 0 } (e : List _)
```

prints `cannot apply 1, it is not a function`: a machine guard, on a program
that type-checks. The same site makes an annotation with a type variable
unable to decide an overload: `(size : a -> Number) 0` with two `size`
candidates reports "no size fits here" although one does.

Fix: in `Annot`, `resolvePending(start, false)` then `pinPending(start)`
before leaving the level and generalizing. Add both programs to
`tests/cases/overloading` and to `soundness_test.go`.

#### C3. Internal compiler errors on ill-typed programs

Both print the correct type error, then exit 70:

| Program | Panic | Where |
| --- | --- | --- |
| `{ [a, b] -> 1, [a, b, c] -> 2 } [1, 2]` | index out of range | `check.go:475` runs the exhaustiveness check on cases that failed to type; `exhaust.go:132` |
| `import maybe in { Some -> 1, None -> 2 } None` | same | same |
| `let type T = C a in { C x -> 1 } 0` | `*types.TVar, not *types.TFun` | `decls.go:69` gives a rejected constructor the scheme `∀a.a`; `check.go:540` asserts a function |

Fix: skip `checkExhaustive` for a lambda one of whose cases failed; give the
fallback scheme the constructor's arity. A test asserting "an ill-typed
program never exits 70" over generated inputs finds both at once
([C12](#c12-tests)).

#### C4. Diagnostics lose the source line on a last line without newline

`internal/source/source.go:125-129`: `lineEnd` stays at the error's start
when no line break follows.

```sh
printf 'show (add 1 "x")' > t.þ; thunky t.þ
```

prints `show (add 1 ` and an empty caret line. Every stage is affected, and
so are `fmt`, `pointfree` (whose input is `<arguments>`, never
newline-terminated) and the playground. Fix: `lineEnd = len(text)` when
there is no break.

In the same file, `reLineBreak` is `\n\r?` (line 13), the reverse of CRLF:
the excerpt of a CRLF file keeps its `\r`. It should be `\r?\n`.

#### C5. Go stack overflows

A Go stack overflow is fatal and cannot be recovered: the process prints a
32 KB runtime trace and exits 2, the status documented as "a bad command
line". `exit.go` acknowledges it. Reproduced:

| Program | Limit observed |
| --- | --- |
| `equal (range 1 n) (range 1 n)` | fine at 1e6 (3.4 s, 2.6 GB RSS), overflows at 3e6 |
| `eval (range 1 20000000)` | overflows |
| `string`/`show` of a 2e6-deep left-nested constructor value | overflows |
| `let xs = List 1 xs in hash xs` | overflows: `hash` has no cycle check, `equal` and `show` do |
| `show ` + 1e6 `[`, or 3e6 `(`; 1e6 nested `let` | overflows in the parser (100 000 levels are fine) |
| a flat pipe of 1e6 stages | overflows in `lowerPipe` (`internal/core/lower.go:444`) |

The reducer itself keeps its depth on an explicit stack; these are the
remaining Go recursions.

- **Structural builtins** (`internal/value/equal.go`, `builtins.go`,
  `show.go`): `DeepEqual`, `FullNormalForm` and `computeHash` recurse on
  `Tail`. Make the list spine a loop (as `collectListSpine` already is) and
  keep recursion for heads and fields only, with an explicit work stack or a
  depth guard that raises a `RuntimeError` beyond some depth. `hash` needs
  either the cycle check or a documented "does not terminate on a cyclic
  value" that is true (an error, not a crash).
- **`DeepEqual`'s `seen` map** records every pair it visits: 2.6 GB for two
  lists of 1e6 numbers. Record only pairs where both sides are thunks seen
  before forcing (the only way a cycle arises), or start recording past a
  depth.
- **Parser and lowerer**: a nesting counter in the parser reporting an
  ordinary diagnostic ("nested too deeply") at, say, 10 000 levels;
  `lowerPipe` as a loop.
- **`debug.SetMaxStack`** lowered, so that whatever is left fails in
  seconds rather than after allocating 1 GB of stack. Does not make it
  recoverable.

`bench/README.md`, "Deep-thunk ceiling", still says a flat `sum`/`foldr`
over a long list overflows the Go stack; that has not been true since the
explicit reduction stack (`foldr add 0 (range 1 5000000)` runs, in 7 s and
5 GB).

#### C6. Output is unbuffered, and write errors are ignored

`internal/value/builtins.go:48,76`: `write` calls `fmt.Printf("%c")` per code
point, `bwrite` one `os.Stdout.Write` per byte, with no buffer and no error
check.

- `write` of 2e6 characters makes 2e6 system calls (0.8 s of system time out
  of 3.7 s). Under wasm every one is a `postMessage`
  ([T1](#t1-the-playground-freezes-on-output-heavy-programs)).
- `thunky prog.þ >&-` exits 0 having written nothing; so would a full disk.

Proposal: one `bufio.Writer` over stdout, owned by the machine, flushed on
exit, on a run-time error (before the message), and before a read of
standard input that would block (so that a prompt appears before the
program waits); a failed write is a run-time error, exit 1. With
[C9](#c9-one-pipeline-no-process-globals) the writer is injected rather than
`os.Stdout`.

#### C7. Space: accumulators and the reduction stack

The explicit reduction stack has no bound, and a lazily accumulated value
has no bound either. Measured on an idle machine:

| Program | Time | RSS |
| --- | ---: | ---: |
| `let go = acc -> n -> n > { 0 -> acc, _ -> go (add acc n) (sub 1 n) } in show (go 0 10000000)` | 7.0 s | 7.6 GB |
| `length (range 1 10000000)` | 16.8 s | 7.3 GB |
| `foldr add 0 (range 1 5000000)` | 7.0 s | 5.0 GB |
| `sum (range 1 10000000)` (strict `foldl`) | 9.2 s | 13 MB |

About 500–700 bytes per pending step. The first row is the loop every
newcomer writes; the tutorial (ch. 11) explains the `seq` fix, but the
compiler could do it.

- **Strictness through the result** (the largest win for users). A function
  is strict in a parameter that every branch either forces or *returns*, or
  passes in a strict position of a tail call (to itself included, by the
  existing fixpoint). `go` above is then strict in `acc`, and the loop runs
  in constant space. This is sound: the argument is evaluated only when the
  call itself is. It is subject to [C1](#c1-the-strictness-pass-changes-what-a-program-prints):
  with option 1 there, only when nothing observable precedes.
- **Smaller frames.** `StackFrame` is 88 bytes (kind, a 32-byte `Value`, a
  24-byte position and three pointers, most of them unused per kind): a
  16-byte frame holding a kind and one pointer, with the argument's position
  in a side table or in the instruction, halves the stack. `Thunk` is 120
  bytes: `Name` can be an index into `Prog.Names`, `Read` moved to a
  separate stream type, `Forced` folded into `Code`.
- **Whole-frame capture** (IMPROVEMENTS.md §2, untouched) is what makes each
  pending thunk pin its activation's frame.
- **The memory limit** (in progress) turns the rest into a clean error.
  `debug.SetMemoryLimit` alone does not stop a Go program; the limit needs a
  check, in the allocation path of the reduction stack or on a timer reading
  `runtime/metrics`, that raises a `RuntimeError` with the reduction trace.
  Under wasm the ceiling is 4 GiB and the failure is a raw Go panic (two
  catalogue examples hit it): the same check with a lower default there.

#### C8. Throughput of list pipelines

`sum (range 1 10000000)` allocates 15.4 GB for a 13 MB live heap: 1.5 KB and
920 ns per element, against about 110 ns per call on `fib`. The allocation
profile is spread over `reduce` (40 %: thunks, argument frames), `runCode`
(38 %: frames, closures), `applyMulti`, `ConsValue` and `captureEnv`. In the
CPU profile, 57 % of samples are in `runtime.kevent` and another 20 % in
thread wake-ups: collector workers started and parked several hundred times
a second by a tiny, fast-churning heap. (macOS profiles are biased toward
system calls; the allocation figures are exact.)

Proposals, in order of expected return:

1. **Measure a GC floor.** A minimum heap target (a ballast, or
   `debug.SetGCPercent` raised while the live heap is under some tens of MB)
   makes collections rarer when the heap is tiny. IMPROVEMENTS.md records
   `GOGC` as "changes nothing"; my runs with environment variables were
   inconclusive (noisy machine), so this is to be measured, not assumed.
2. **`range`, `upFrom` and `iterate` as library code** cost a thunk for the
   element, one for the tail and a `succ` chain for skipped elements
   ([S3](#s3-space-length-ranges-and-container-updates)): a strict `upFrom`
   halves `sum (range …)` (1.0 s → 0.53 s at 1e6, library audit).
3. **Decision trees for matches** and **known-arity direct calls**
   (IMPROVEMENTS.md §11): cases are still tried in turn.
4. **`Value` at 32 bytes** (tag, float, interface). Every frame slot,
   operand, field and argument pays it. A 16-byte form (a float64 plus one
   pointer, the tag derived from the pointer's type word or NaN-boxed)
   halves frames and cons cells; it is a large, mechanical change, to weigh
   against clarity.

The bench covers function calls and matching well and list pipelines
through `sort` and `list-churn` only; none exercises `range`/`map`/`filter`/
`foldl` at length, containers, strings or output. Add `pipeline`
(`range > map > filter > sum`), `hashmap` (1e5 inserts and lookups),
`text` (`lines`/`split`/`parseNumber` on a generated input) and `output`
(1e6 characters). The release table is then the regression record; it is
run by hand, which is enough as long as it is run before each tag.

#### C9. One pipeline, no process globals

The sequence lex → parse → load → resolve → check → lower → compile → run is
written out three times: `main.go:163-200`, `main_wasm.go:52-150` (with its
own module loader) and `internal/driver` (used by the LSP and the tests).
They have drifted: the wasm loader tries `.th` before `.þ`, has its own
"Module not found", and restricts `--dump-types` differently; `main.go`
cannot check a module file ([T7](#t7-command-line)) though `driver.Analyze`
can.

The runtime and front end also rest on process-wide state:

| State | Where |
| --- | --- |
| `globalMachine`, `value.Force`, `value.RaiseBuiltinError` hooks | `internal/backend/machine.go:205-212` |
| the stdin streams and reader | `internal/value/stdin.go:12-16` |
| `os.Stdout`, `os.Stderr`, `os.Exit` inside packages | `value/builtins.go`, `source/source.go`, `source/errors.go`, `backend.RunSafe`, `syntax/lexer.go` |
| `source.captured`, `colorEnabled` | `internal/source/source.go:77` |
| `types.noCompress` | `internal/types/types.go:87` |

Consequences: one program per process (the playground instantiates the
wasm afresh per run because of it), no parallel Go tests of the machine, a
language server that must serialize everything, and a runtime that cannot
be embedded or tested with captured output without redirecting file
descriptors.

Proposal:

- `driver.Build(loader, path, source) (*backend.Program, []Diagnostic)` and
  `driver.Run(prog, Env{Stdin, Stdout, Stderr}) error`, used by `main.go`,
  `main_wasm.go`, the LSP and the tests. `driver.Loader` gains an in-memory
  directory for the playground's modules.
- Diagnostics are values (`source.Diagnostic`) collected in a sink passed
  down, printed only by the entry points; no package calls `os.Exit`.
- The machine owns its stdin streams and output writer; `Force` is a method
  reached through the machine passed to the structural builtins, not a
  package variable.

#### C10. The checker writes into the resolver's facts

`internal/types/overload.go:66,79` and `check.go:516` write the resolved
overload into `syntax.Resolution` (`res.Uses`, `res.Cons`), while the
package comment and `0.Overview.md` say the checker "writes nothing".
Lowering, the strictness analysis, the inliner and the partial check all
depend on those writes, silently: running them on an unchecked resolution
gives wrong code, not an error. `check.go:516` also commits a constructor
choice by arity alone, before the types agree.

Proposal: the checker returns its choices in a table of its own
(`Checker.Resolved`), and lowering takes both. The documents then say what
is true: types are erased, overload choices are not.

#### C11. Compile-time blowups

None matters for ordinary programs: `--dump-types examples/core_tests.þ`,
with 5 800 lines of library, takes 0.04 s. The pathological cases:

| Input | Time | Cause |
| --- | ---: | --- |
| exhaustiveness: N `Bool` columns, a pair of rows per column pair; N = 40 / 48 / 56 | 0.8 s / 12.6 s / > 120 s | `useful` (`exhaust.go:173`) is exponential, as Maranget's algorithm is |
| 10 000 string cases; 100 000 number cases | 8.4 s; 14.7 s | quadratic in the number of cases (`specialize`, `heads`) |
| 100 000 nested list literals or lambdas | 51 s; > 60 s | `adjust` re-walks the type at every bind (`unify.go:85`) |
| `--dump-ast` of 10 000 nested lambdas | 20 s | the dumper |

Proposal: a work budget in the exhaustiveness check, ending in "this match
is too complex to check" rather than a hang; a cached level per type node in
`adjust`; index the first column by constructor in `specialize`. Low
priority, except the budget (a language server must not hang on a
keystroke).

#### C12. Tests

- `internal/types`, `core`, `source`, `driver` and `value` have no Go test;
  `syntax` has one. Everything rests on the 146 golden cases (4 on laziness)
  and the library's own tests. That is a sound base; what it cannot find is
  what this review found by generation.
- **Fuzz targets** (`go test -fuzz`), each with an oracle already at hand:
  the lexer and parser never panic; an ill-typed program never exits 70
  ([C3](#c3-internal-compiler-errors-on-ill-typed-programs)); `format.Source`
  is idempotent and preserves the tree; `pointfree.Transform` preserves the
  value; optimized and unoptimized evaluation agree
  ([C1](#c1-the-strictness-pass-changes-what-a-program-prints)); the
  exhaustiveness check agrees with brute-force enumeration on small types (a
  400-matrix run found no mismatch).
- **Static analysis in CI**: `gofmt -l` flags `internal/core/core.go` and
  `internal/syntax/lexer.go`; `golangci-lint` reports 19 issues, among them
  the unchecked stdout writes and two unused functions
  (`format.go:970 firstLine`, `pointfree/term.go:149 patVars`). Also dead:
  `Parser.PosStack` (`parser.go:12`), `_ = sig` (`check.go:286`).
- Error handling uses three conventions (the parser's `panic("expect")`
  sentinel, the checker's `abort{}`, bare assertions). One is enough: a
  typed panic per package, recovered at its entry point.

#### C13. Diagnostics

- Two types of the same name from different modules print alike:
  `expected: T@1:13 / found: T@1:13` (`types.go:148`). Print `t1.T`, and the
  file for a local type.
- A missing-case witness for a list or string match prints desugared
  (`missing: List _ (List _ (List _ _))`): print `[_; _; _; …]`.
- `1 2` reports "this function is not a function".
- The parser stops at the first error of a file; an empty file prints two
  blank lines after `1:1: expected expression`.
- `import stack, stack` is accepted silently.
- Invalid UTF-8 inside a `"…"` literal is accepted as U+FFFD; outside a
  string it is an error. Reject both.
- A UTF-8 byte-order mark is "unexpected character" (the compiler, `fmt`
  and the LSP alike): skip one at the start of a file.
- A comment ended by a bare carriage return is rejected
  (`lexer.go:21`: `printf 'show 1 -- c\r'` gives "unexpected character '-'").
- **Warnings**: only unused imports are reported. Unused `let` bindings and
  unused pattern variables (not starting with `_`) are the cheap, high-value
  additions; a shadowing warning is debatable in a language without
  reassignment.

---

### L. Language

#### L1. `write` and the trailing newline

[§10](LANGUAGE.md#output) says `write` prints "without adding a newline".
It adds one (`builtins.go`, `fmt.Println()` after the loop):
`seq (write "x") (write "y")` prints two lines. `tests/cases/output`
pins the newline; `text.writeList` and `writeTable` rely on it;
`examples/life.þ` and `sokoban.þ` say the opposite of the reference and use
`bwrite` on ASCII to avoid it.

Options:

1. **`write` adds nothing** (the reference as written; recommended), and
   the library gains `text.writeLine`. Breaking for every program that
   relies on the newline, so now or never. `bwrite` stops being the only
   way to print a prompt or a progress bar.
2. **Keep the newline, fix the reference**, and add a builtin without it
   (`put`?). Additive, but leaves the asymmetry with `bwrite`.

#### L2. `equal` and `hash` on abstract types

`equal`, `hash`, `string` and `show` inspect representations, so they see
through the abstraction of a `where` section:

```text
import set, treemap, hashmap, core in
equal (set.fromList [1; 2; 3; 17; 33]) (set.fromList [33; 17; 3; 2; 1])        -- False
equal (treemap.fromList compare [[1,1]; …; [5,5]]) (the same, reversed)        -- False
equal (hashmap.fromList [[1,1]; [2,2]]) (hashmap.remove 3 (… with 3 added))    -- False
show (set.fromList [1; 2])     -- Set (Bin 4683767303448305 1 True Tip (Bin …))
```

and `hash` disagrees likewise. So a set of sets, or a map keyed by sets or
maps, silently misbehaves, and no module provides its own `equal`. A value
holding a comparator (`heap`, `treemap`, `treeset`) contains a function:
`hash` of it is a run-time error.

Options:

1. **Canonical representations where possible, and say so elsewhere.**
   `hashmap` and `set` can be canonical (a trie's shape depends only on its
   keys if buckets are ordered and removal re-compacts); balanced trees
   cannot in general. Document per module whether `equal` is meaningful.
2. **Per-module `equal`, `hash` and `toString`** (`set.equal`,
   `treemap.equal eqValue`), and the container modules take them as
   parameters when keys are not plain data. Explicit, consistent with
   "explicit comparators instead of type classes", heavier to use.
3. **Make the builtins refuse abstract types**: the checker knows, at each
   use of `equal`/`hash`, whether the argument's type mentions a type
   exported abstract; reject it ("`Set` is abstract: use `set.equal`").
   Sound only for monomorphic uses (a polymorphic `nub` hides the type), so
   it is a lint rather than a guarantee, but it catches the direct mistake.

2 and 3 together are the consistent answer; 1 is the cheap one. Whatever is
chosen, `show` of an abstract value could print `<Set>` rather than its
innards: constructors already carry their type's name at run time
(`ConInfo.Type`), and the lowerer knows which types are internal.

#### L3. The `\u` escape

`\uX…` takes the longest run of 1 to 6 hexadecimal digits: `"䆼"` is one
code point (U+41BC), `"\u41 bc"` is `A bc`, and to follow `é` with `f` one
writes `\u0000e9f`. The reader cannot tell where an escape ends without
counting. Proposal: `\u{41}bc`, braces required, 1 to 6 digits, as Rust,
Swift and JavaScript do; the brace-less form becomes an error with a
message giving the braced spelling. A syntax change: before 2.0 or not at
all.

#### L4. Debug output goes to standard output

`peek` and `show` print to stdout, where the program's result goes: a
`peek` left in a pipeline corrupts the output of a program used in a shell
pipe, and there is no way to print to stderr at all. Options: `peek` prints
to stderr (it is the debugging tool; `show` stays the output tool); or a
new `trace : String -> a -> a` on stderr. The first changes no type and
costs one golden test.

#### L5. Programs cannot see their command line

`thunky prog.þ input.txt` wires a file to `stdin`; nothing else reaches the
program: no arguments, no environment, no second file, no exit status other
than 0 and `abort`'s 1. The I/O model is deferred, and these are additive
under the current one:

- `args : List String`, a value like `stdin` (`thunky prog.þ -- a b c`);
- `abortWith : Number -> String -> a`, or leave exit statuses alone;
- reading a named file lazily (`readFile : String -> String`) is the first
  step off the "one input" model, and is where the deferred question starts:
  it is not referentially transparent across runs any more than `stdin` is,
  but it makes evaluation order observable in a new way (a file changed
  between two reads). Worth deciding with the I/O model, not before.

#### L6. Imports: selection and renaming

Imports are all-or-nothing and unqualified, and overloading resolves
clashes by type. Two costs:

- **Library evolution.** Any name added to a library module can make an
  existing program ambiguous. After 2.0, adding a function to `list` is a
  potentially breaking change for every program that imports `list` and
  another module.
- **Reading.** Nothing at a use says where `insert` comes from; the
  examples qualify by hand "to say which one at a glance".

Proposals, all additive:

1. `import list (map, filter), hashmap in`: only the listed names enter the
   flat layer; the module stays usable qualified.
2. `import hashmap as h in`: a qualifier of the importer's choosing, and
   nothing unqualified.
3. A stated compatibility rule: within 2.x, library modules may gain names;
   a program that wants to be immune qualifies or selects.

#### L7. Local files shadow the library, for the library too

`import m` looks beside the program, then in the working directory, then in
the embedded library, *including for the library's own imports*
(`internal/driver/driver.go:59-63`). A file `maybe.þ` beside the program
breaks `import list` with errors inside `core/list.þ` and no hint. Running
a program from a directory that happens to hold a `list.þ` changes its
meaning.

Proposal: an embedded module's imports resolve in the library only; the
working directory is dropped from the search (the program's directory is
the project); and a local module shadowing a library one draws a note when
it causes an error, or a warning always.

#### L8. Trailing separators

Declaration lists and lambda cases take no trailing comma, so adding or
reordering the last item touches two lines, and commenting out the last
binding breaks the file. A list literal already allows a trailing `;`.
Proposal: allow one trailing `,` in declaration lists and case lists
(a tuple cannot: `[a,]` would be a one-tuple). The formatter then decides
whether to write it. Additive.

#### L9. Smaller points

- **`compare` on NaN is `Equal`**, `math.signum NaN` is `1`, `max NaN 1`
  and `max 1 NaN` differ, a NaN key in a `hashmap` is never found again and
  accumulates. Arithmetic is total by design (`div` by zero gives NaN), so
  NaN reaches ordinary code: state the rule once in the reference (NaN
  compares as … / containers reject it), and make `compare` and `maximum`
  consistent with it.
- **The program's value is discarded.** `add 1 2` as a program prints
  nothing and exits 0. A warning when the body's type is not that of an
  output builtin's result would catch it, at the price of a special case;
  or accept it as the first lesson of the tutorial.
- **`show` of a string** is `[97; 98]`: types are erased, and `String` is
  an alias. It makes `show ["ab"]`, error messages (`unhandled case: Err
  [98; 111; …]`) and debugging of text painful. Within the current design:
  `peek`/`show` could print a list whose elements are all valid printable
  code points, of length ≥ 2, as a string literal. A heuristic, and
  `[72; 105]` meant as numbers prints as `"Hi"`. Outside it: `String` as a
  nominal type. Listed as an open question, not a proposal.
- **The self-dependence error** ("the value of x depends on itself") has a
  trace but no location: the thunk's template knows its binding's position.
- **`'…'` cannot contain `'`** and has no escape at all; fine, but a
  doubled quote (`''`) would make it complete.

---

### S. Standard library

#### S1. Bugs

| Function | Behaviour | Proposal |
| --- | --- | --- |
| `heap.union` (`heap.þ:68`) | merges trees structurally: with different comparators the result is not a heap (`toList` gives `[1; 2; 3; 9; 8]`) | re-insert the other heap's elements, as `treemap.union` does |
| `text.parseNumber` (`text.þ:160`) | not correctly rounded: `parseNumber (string x)` differs from `x` for 20 % of random doubles; `"1e-320"` is `0`, `"1.7976931348623157e308"` is `+Inf`. `json.parse` and `parser.number` inherit it | a builtin `number : String -> Maybe Number`, the inverse of `string` (the runtime has `strconv`); the grammar stays in the library |
| `json.parse` | `"😀"` gives two surrogates, which `write` then rejects; accepts `01` and raw control characters | combine surrogate pairs; reject the rest |
| `json.stringify` | prints `NaN` and `+Inf`, which are not JSON | `null`, or a `Result` |
| `math.isqrt` (`math.þ:161`) | `isqrt 1e300` does not terminate (above 2⁵³, `pred r` is `r`) | `floor (sqrt n)` beyond 2⁵³ |
| `math.gcd` | does not terminate on NaN or an infinity | return NaN |
| `math.floorMod`, `floorDiv` | wrong for a negative divisor: `floorMod -3 -7` is `-4` (−1 expected), `floorDiv -2 7` is `-3` (−4) | fix, or document "positive divisor" on both |
| `math.round` | `round 0.49999999999999994` is `1` | `floor` then compare the fraction |
| `bit.rotateLeft`, `rotateRight` | a count above 32: `rotateLeft 40 5` does not terminate, `rotateRight 33 5` is wrong | reduce the count mod 32 |
| `bigint.mulSmall` | `mulSmall -1 zero` is a negative zero, not `equal` to `zero` | normalize the sign |
| `bigint.div`, `mod`, `bigfloat.div` | by zero: `0`, silently | `unreachable`/a `Maybe`, or document |
| `bigfloat.parse` | accepts `"1e2e1"` and `"1e2.0"` | parse the exponent as a signed integer |
| `bigfloat.toNumber` | `NaN` once the precision passes about 1024 bits | reduce the mantissa to 53 bits first |
| `bigfloat.toString 0 x` | `"3."` | no dot at zero decimals |
| `linsys.addEquation` | pivots on an explicit zero coefficient: `NaN` in `values` | drop zero coefficients first |
| `result.value!` | typed `Result a String -> a` though the body is polymorphic | `Result a e -> a` |
| `comb.subsets` | documented "shortest first"; gives `[[]; [3]; [2]; [2; 3]; …]` | fix the order or the sentence |

Also non-terminating on arguments outside their contract: `bigfloat.sqrt`
of a negative, `bigfloat.fromNumber p Inf`, `bigint.fromNumber NaN`,
`bigint.pow` with a negative exponent, `list.cycle []`, `math.digitsBase 1`.
Each needs a guard or a sentence.

#### S2. Arguments out of range

List functions do not validate counts and indexes, and what they do instead
is inconsistent:

| Call | Result |
| --- | --- |
| `take -1 [1; 2; 3]`, `take 1.5 l` | the whole list (`drop -1 l` is `[]`) |
| `range 5 3`, `range 0 2.5`, `replicate -1 x` | an infinite list |
| `slice 3 1 l` | `[3; 4; 5]` |
| `replaceAt 5 9 [1; 2]`; `replaceAt -1 9 [1; 2]` | `[1; 2; 9]`; `[1; 2; 9; 1; 2]` |
| `splitAt -1 l` | `[l, []]` |

Proposal: `take` and `drop` treat a count `≤ 0` as 0 (compare with `lte`,
not match on `0`), which fixes `range`, `replicate`, `slice` and `splitAt`
with them; `replaceAt` out of range returns the list unchanged; a
non-integer count is truncated. One rule, stated in STDLIB.md's conventions:
"a count below zero is zero; an index out of range changes nothing".

#### S3. Space: `length`, ranges and container updates

At 1e6 elements unless stated:

| Call | Time, RSS | With the fix |
| --- | --- | --- |
| `length (replicate 1000000 0)` | 1.4 s, 1.05 GB | strict fold: 0.55 s, 13 MB |
| `length (range 1 10000000)` | 16.8 s, 7.3 GB | |
| `last (range 0 1000000)`; `nth 1000000 (upFrom 0)` | 6.6 s, 0.9 GB; 4.6 s, 1.0 GB | strict `upFrom`: 0.3 s, 12 MB |
| `times 1000000 (add 1) 0` | 0.75 s, 0.95 GB | `seq`: 0.35 s, 12 MB |
| `findIndex (eq 999999) l` | 1.3 GB | (`find`: 12 MB) |
| `maximumOr`, `minimumOr`, `maximumBy` | 0.3 GB | the same body as a local `let`: 12 MB |
| `partition`, `unzip`, `span` | 2.2, 2.3, 1.5 GB; do not terminate on an infinite list | lazy pairs |
| 1e6 `hashmap.updateOr k (add 1) 1` over 1000 keys | 12 s, 5.8 GB (`treemap`: 19 s, 7.2 GB) | forcing the value: 7.6 s, 13 MB |

- **`length`** (`list.þ:27`). The comment says the strict fold measured 30 %
  slower at 200 000 elements; after the 2.0 performance pass it is 2.5×
  faster, and bounded. Every function that measures a list inherits it.
  Make it `foldl (n -> _ -> succ n) 0`, re-measure `reverse` likewise.
- **`upFrom`, `downFrom`, `iterate`, `range`**: force the element before
  building the cell (`upFrom = n -> seq n (List n (upFrom (succ n)))`).
  `iterate` cannot in general (its function may be meant lazily); `range`
  over numbers can.
- **`span`, `partition`, `unzip`, `unzip3`** build their pair by matching
  the recursive result: write them with a lazy pair
  (`let r = span f t in [List h (first r), second r]`), which also makes
  them productive on infinite lists.
- **`update`, `updateOr`, `set` on `hashmap` and `treemap`** should force
  the stored value: a counter updated a million times is the tutorial's own
  example of a leak, `examples/wordfreq.þ` and `random-chisquare.þ` carry
  the workaround. Strict-in-value containers, as Haskell's `Map.Strict`,
  are the right default in a language where the user cannot see thunks; a
  lazy value is still expressible by wrapping it in a function.
- **`maximum` family**: the retention disappears when the same body is a
  local binding, so the cause is in the compiler (in-module inlining keeping
  the scanned list alive), not the library. To investigate with
  `internal/backend/space_test.go`, which should gain these cases and
  `length`.
- **`stdin` is retained whole**: it is one shared value, so a program that
  reads 1.2 MB of input once, strictly, peaks at 385 MB. The stream's head
  is held by the machine (`value/stdin.go`, `stdinStream`): once
  `PushStdin` has handed it out, the machine could drop its own reference
  when the program has a single use of `stdin` (known at compile time).

#### S4. Complexity

| Function | Now | Proposal |
| --- | --- | --- |
| `list.hasPrefix` (`list.þ:479`) | computes `length prefix` per call; `hasInfix` is Θ(n·m) even without a match: 7.6 s on 20 000 × 2 000 | `stripPrefix p l > isSome`: 0.06 s; `split`, `replace`, `text.format` gain too |
| `split`, `splitWith`, `words`, `replace` | through `spans`/`inits`: 5–9 s on 1.15 MB, where `lines` takes 0.7 s | a single pass, as `lines` |
| `set.size` (`set.þ:37`) | O(n), allocates the key list; `treemap.size` is O(1) | store or count directly |
| `bigint.parse`, `fromDigits` | one `mulSmall 10` per digit: 22.6 s for 6 000 digits | nine digits per step, or divide and conquer |
| `bigint.toString` | quadratic in time *and* memory: 2⁴⁰⁰⁰⁰ takes 19 s and 6.8 GB | divide and conquer on powers of 10⁹ |
| `json.parse` | 2.1 MB takes 59 s and 6.2 GB | at least state the limit; the parser combinators retain their input |
| `hashmap`, `treemap`, `heap` at 1e6 inserts | 20 s / 7.3 GB, 40 s / 2.2 GB, 16 s / 3.3 GB | mostly the laziness above; re-measure after [S3](#s3-space-length-ranges-and-container-updates) |

#### S5. Names and signatures to fix while they can change

- **`fromList`, `singleton`, `empty`** are shared by modules at types that
  unify (`set.fromList : List a -> Set a` against
  `hashmap.fromList : List [k, v] -> HashMap k v`), and every consumer
  (`size`, `toList`, `isEmpty`) is overloaded too, so
  `[[3, 1]] > fromList > size` is ambiguous with nothing to pin it.
  STDLIB.md's "names are reused only with different types" is not true of
  constructors. Either say that constructors are written qualified (the
  examples already do), or rename the pair-taking ones (`hashmap.fromPairs`)
  so that they cannot collide.
- **`updateOr k f def m`** puts the default third; every other `…Or`, and
  `maybe.fold def f`, put it first.
- **The `x` / `x!` / `xOr` triple** is incomplete: `maximumOn`/`minimumOn`
  (neither), `maximumBy` (no `Or`), `lookup` and `find` (neither),
  `bigfloat.parse` (no `!`), `text.parseNumber` (no `Or`),
  `treemap.lookupLT/LE/GT/GE` (neither). Complete it, or state which
  functions get the triple (those whose failure is an empty container).
- **Container vocabulary**: `heap` has no `singleton`; `hashmap` and
  `treemap` have `filterKeys`/`filterValues` but no entry-wise `filter`,
  `map` or fold; no pop-max on `treemap`/`treeset`.
- **Placement**: `maybe.somes`, `list.allOrNone`, `list.mapFilter` and
  `result.allOk` are one family in three modules; `list.times` is not about
  lists (`core`); `text.compare` is the only lexicographic comparison of
  lists (`list.compareBy`, with `text.compare` as its instance); `core` has
  no Bool `xor` (an example defines its own).
- **Near-duplicates and misleading names**: `list.size` is `length`;
  `init` (a `Maybe`) beside `dropLast` (total); `spans` beside `span`;
  `replace` (sublist) beside `replaceAt` (element).
- **`text`** is ASCII-only for `isAlpha`, `toUpper`, `lowercase`, and the
  table says "is a letter"; `isSpace` lacks form feed, which the lexer
  treats as whitespace. Say "ASCII" in the names' descriptions, or cover
  Latin-1; full Unicode case mapping wants a builtin.
- **`foldl`'s step is `acc -> x -> acc`** while containers are data-last
  (`insert x s`), so the library itself writes `foldl (s -> x -> insert x s)`
  seven times. Changing `foldl` is not worth the break; a
  `foldInto : (x -> acc -> acc) -> acc -> List x -> acc` (or accepting the
  lambdas) is the question.

#### S6. What programs re-implement

Evidence is the examples: a helper defined locally in several of them is a
gap.

| Missing | Seen in |
| --- | --- |
| counting and grouping into a map: `fromListWith`, `frequencies`, `groupOn` | `wordfreq`, `random-chisquare`, `huffman` |
| `parseNumber` or abort (`text.number!`-like) | aoc 02, 05, 08, 09, 10, euler p011, and LANGUAGE.md §7's own example |
| comparator composition ("then by") | `wordfreq`, `huffman` |
| primes, `isPrime`, factorization, divisors; `Number` mod-pow, binomial | five examples |
| number formatting: fixed decimals, base n | `huffman` (`round2`) |
| UTF-8 encode and decode for `bwrite`/`bstdin` | none can do it today |
| 3-tuple accessors; `windows n`, `foldl1`, `unfold`, `until`, `updateAt`, `takeLast` | `dijkstra`, aoc 08 and others |
| a 2D grid (coordinates into a `hashmap`, neighbours) | aoc 04, 06, `sokoban` |
| `random.pick`, a float range; `bigint` mod-inverse, `lcm`, from bytes; `bigfloat.floor`/`round`/`toBigInt` | `rsa-code` and others |

A `numtheory` module and a `grid` module would each replace code in five
examples; the rest are single functions.

#### S7. Documentation and tests of the library

- **Stale comments in `core/`.** The language server shows the comment above
  a binding as its documentation, so these are user-visible. Old names:
  `maybe.þ:43,57,67,79`, `result.þ:17,30`, `list.þ:209,322,475-485,530-566`,
  `comb.þ:37`, `matrix.þ:44`, `text.þ:18,34,46`. Comments above the wrong
  binding: `list.þ:411,489,665,741,447`, `hashmap.þ:51`, `bigint.þ:156`,
  `math.þ:90`, `bit.þ:115`. `examples/dijkstra.þ`'s header still describes
  `on gt` and association lists.
- LANGUAGE.md §11 says twenty-two modules, STDLIB.md twenty-six (there are
  twenty-six). `bigfloat.mantissa`, `exponent` and `precision` are exported
  and undocumented. STDLIB.md:163-169 is changelog prose about removed
  functions.
- **A check that each exported name is documented and each documented name
  exported** belongs in `etc/check-docs.py`: types already agree
  everywhere, so the check passes today except for the three above.
- **Untested exports**: 68 public bindings never appear in
  `examples/core_tests.þ`, among them most of `result`, the
  inverse trigonometry and logarithms of `math`, `hashmap.union` and
  `mapValues`, `queue.popBack`, most of `mat3` and `vec3`. The same script
  can list them; the bugs of [S1](#s1-bugs) are concentrated in functions
  with no test on their edge cases.

---

### T. Tooling

#### T1. The playground freezes on output-heavy programs

`web/worker.js:37-41` posts one message per write, the runtime makes one
write per character or per `show` ([C6](#c6-output-is-unbuffered-and-write-errors-are-ignored)),
and `web/playground.js:386` rebuilds the whole output text on each message.
With 200 000 `show`s the page's main thread does not answer for over 60 s
(the program takes 2.4 s under node), and with an infinite printing loop the
Stop button cannot be clicked. Proposal: buffer in the runtime (C6), batch
in the worker (flush every 50 ms or 64 KB), append instead of rebuilding,
and cap the retained output with a "truncated" line.

`web/smoke.mjs` drives the wasm directly: the worker path (timeout, Stop,
re-run) is covered only by `page-smoke.mjs`.

#### T2. Language server: robustness

| Input | Now | Proposal |
| --- | --- | --- |
| a truncated body, a frame without `Content-Length`, a JSON array | the server exits 1 (`server.go:72-78`) | answer `-32700`/`-32600`, continue; only EOF and I/O errors are fatal |
| `Content-Length: 99999999999999` | Go "out of memory", exit 2 (`protocol.go:54`) | cap the length |
| a document nested 1e6 deep | stack overflow, the server dies | the parser's depth limit ([C5](#c5-go-stack-overflows)) |
| a pathological match | the server hangs on the keystroke | the exhaustiveness budget ([C11](#c11-compile-time-blowups)) |
| completion past the end of the document | an edit range outside the document (`completion.go:50`) | clamp the position |

Protocol details: requests before `initialize` and after `shutdown` are
answered; `exit` without `shutdown` exits 0; an unknown `$/…` request gets a
null result rather than `-32601`. None matters to current clients.

Held: 600 requests at random positions over 9 methods, 27 broken or
half-typed documents, UTF-16 columns after non-BMP characters, 521 code
actions applied without introducing an error, rename's refusals.

#### T3. Language server: gaps

- **Latency** is fine at current sizes (44 ms to re-analyse
  `core_tests.þ` and its 26 imports), but every `didChange` re-analyses
  every open document synchronously, with no debounce and no cancellation:
  30 queued changes take 1.3 s before the next answer. Debounce analysis
  (analyse on the newest text when the queue drains), and cache the parsed
  library modules, which never change during a session.
- Hover, definition and references return nothing in an importer while an
  imported module has an error; completion already falls back to the last
  good analysis. Do the same for the three.
- A module changed on disk while not open is not seen until an open
  document changes: handle `workspace/didChangeWatchedFiles`.
- Untitled documents (`untitled:` URIs) get no diagnostics.
- Workspace symbols, references and rename look in the root and the file's
  own directory only, not recursively (tied to the deferred "projects of
  more than one directory").
- Diagnostics are published under a URI the server rebuilds
  (`a.%C3%BE`), code-action edits under the client's (`a.þ`): keep the
  client's URI per document. *(Read, not run against a strict client.)*
- The library cache directory is named after the whole version string, one
  per build, never removed (7 on this machine), and its copies are writable
  and count as workspace files for rename: key it by a content hash, make
  the files read-only.
- Missing features, by value: formatting (planned), folding ranges,
  selection ranges, incremental sync (unnecessary at these sizes).
- **Zed extension**: `highlights.scm` only (no `indents`, `outline`,
  `brackets`), version 0.1.0, installable as a dev extension only.
  `web/thunky-mode.js` ends a string at the end of the line; strings span
  lines.

#### T4. `thunky fmt`

On the 275 files of `core/`, `examples/`, `tests/cases/` and `bench/`: 260
format (the other 15 are the deliberately malformed cases), all 260 are
idempotent, none changes its syntax tree beyond the order of imports, all
keep their comments, no crash. 53 are already canonical.

- **Comments inside a construct move out of it.** The self-check compares
  the sequence of comments, not their attachment:

  | Before | After |
  | --- | --- |
  | `x -> -- c` / `  x` | `x -> x` / `-- c` |
  | `import list, -- c` / ` core in 1` | `import core, list in` / `-- c` / `1` |
  | `let x = 1, -- c1` | `let -- c1` / `x = 1,` |
  | `show [x, -- c6` / `y]` | `show [ -- c6` / `x, y` / `]` |

  A trailing comment belongs to the element before it, and forces one
  element per line. This is the one correctness-of-intent problem left.
- FMT-PROPOSAL.md:30 lists reordering imports as a non-goal; line 103
  decides they are sorted, and they are. §2 documents `--diff` as existing.
- Layouts to look at in the pending review: an orphan last argument
  (`examples/countdown.þ`), a pipe chain joined and then broken inside its
  last lambda (`rosetta/word-wrap.þ`), a multi-line string pushing its
  application onto two lines.
- The in-place write truncates then writes (`fmt.go:82`): write a temporary
  file and rename. *(Read, not run.)*
- The planned "reformat everything" commit moves line and column numbers in
  the goldens of `tests/cases`: it needs a re-bless in the same commit, and
  a way to do it (`tests/run.sh --bless`).

#### T5. `thunky pointfree`

About 80 probes, no wrong result. Cosmetic: a string literal is printed
with its control characters raw (`print.go:251`); a `_` parameter is kept
as a lambda (`_ -> 1` should be `const 1`); an annotation is dropped
silently; `-x` is read as an expression where `--bogus` is a usage error.

#### T6. Tests and CI

- **`tests/run.sh nosuchcategory` exits 0** with "0 passed, 0 failed"
  (`run.sh:120`); the README promises a failure, and `run.ps1` does fail.
- `run.sh:100` drops the case's flags when re-running with an input file;
  `run.ps1` keeps them. Neither has a per-case timeout, and no workflow
  sets `timeout-minutes`: a hanging case costs six hours.
- **`pages.yml` deploys without waiting for the tests**: it runs beside
  `test.yml` on the same push, so the comment in `test.yml` ("a broken
  snippet cannot reach the published site") is not enforced. Gate the
  deployment on the test workflow.
- **`release.yml`** runs vet, the goldens and `core_tests` on Linux only: no
  `go test`, no `check-docs`, no Windows run, and none of the six
  cross-built binaries is executed, not even `--version`. `go-version:
  "1.25"` floats, so `-trimpath` does not make a release reproducible; the
  actions are pinned by tag, not by hash. Proposal: the release job calls
  the test workflow (`workflow_call`), pins the Go patch version, runs the
  native binary's `--version`, and checks that CHANGELOG.md has a section
  for the tag.
- **Coverage**: no macOS runner, though it is the development platform; the
  examples run weekly under wasm only, never natively; `etc/check-docs.py`
  uses whatever `./thunky` is at the root, which was a stale build here
  (build to a temporary path, or take `--binary`).
- Static analysis and fuzzing: [C12](#c12-tests).
- Stale numbers: `pages.yml:34` (575 assertions) and `test.yml:50` (623)
  for 826; `web/runner.js:17` (3.87 MB) for 4.9 MB; `tests/README.md` omits
  the categories `overloading`, `parsing` and `partial`.

#### T7. Command line

- **`--to-file` can overwrite its input**: `thunky --dump-ast --to-file
  a.ast` replaces the source with its dump, and any dump silently replaces
  a sibling `prog.ast`/`.types`/`.ir`/`.bc`. Append the extension
  (`prog.þ.ast`) and refuse when the output is the input.
- **A module file cannot be checked**: `thunky geo.th` and
  `--dump-types geo.th` say "expected expression" at `module`. Either check
  it (the driver can: [C9](#c9-one-pipeline-no-process-globals)) and print
  its interface with `--dump-types`, or say "this file is a module". A
  `thunky check <file>` (types and warnings, nothing run) would serve
  modules, editors without the LSP, and CI; it is `--dump-types` without
  the dump.
- A program named like a library module it imports (`heap.þ` with
  `import heap`) imports itself, with a parser-level message
  ([L7](#l7-local-files-shadow-the-library-for-the-library-too)).
- An unreadable program: `Could not read file: nosuch.þ`, with no `thunky:`
  prefix and no cause; the same text for a directory.
- No `--` to end the flags (needed for [L5](#l5-programs-cannot-see-their-command-line)'s
  `args`); `thunky help` is read as a path; flags after `--lsp` are ignored.
- No Go test covers flag parsing or exit statuses 2 and 70.

Held: exit statuses 0/1/2 as documented, diagnostics on stderr only, colour
only on a terminal and honouring `NO_COLOR`, immediate exit on SIGPIPE and
SIGINT.
