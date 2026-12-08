# Compiler regression tests

Together with the runnable examples of the documentation (checked by
`etc/check-docs.py`), this is the **conformance suite** of Thunky 2: see
[LANGUAGE.md §1](../docs/LANGUAGE.md#1-introduction).

These are **golden** tests of the single execution engine (the flat-bytecode
G-machine): every program is run once and its combined stdout/stderr and exit
code must be **byte-identical** to the recorded expectation. The golden files
were produced by the pre-rewrite tree-walking interpreter (the frozen oracle),
so any divergence is an engine bug — or a deliberate change that must be
re-blessed.

They test *compiler correctness* and are deliberately separate from the
in-language standard-library unit tests in
[`examples/core_tests.þ`](../examples/core_tests.þ), which check what the
library computes rather than whether the engine reproduces the oracle.

## Running

Two equivalent ways, pick whichever fits your loop:

```sh
tests/run.sh                 # bash (Git Bash / WSL / macOS / Linux)
tests/run.sh patterns        # only the "patterns" category
pwsh tests/run.ps1           # PowerShell (Windows)
powershell -File tests/run.ps1 patterns
```

Each builds the binary, runs every case, and prints a categorized `PASS`/`FAIL`
list with a final count; a non-zero exit means at least one case diverged, or
that no case ran at all. The shell runners feed each case's input as raw bytes,
so the invalid-UTF-8 case works.

Both harnesses run in CI (`.github/workflows/test.yml`), on Linux and on
Windows PowerShell 5.1 — they are two implementations of the same contract and
have drifted apart before.

After a deliberate output change, regenerate the expectations and review the
diff before committing:

```sh
tests/run.sh --bless [category]    # rewrites <name>.expected / <name>.exit
```

## Layout

```text
tests/cases/<category>/<name>.þ          one test program
tests/cases/<category>/<name>.in         optional: fed to that program as stdin, and as its input-file argument
tests/cases/<category>/<name>.expected   golden combined stdout+stderr
tests/cases/<category>/<name>.exit       golden exit code (only when non-zero)
tests/cases/<category>/<name>.flags      optional: command-line flags passed before the path
```

Categories (each with at least two cases): `arithmetic`, `comparison`,
`literals`, `tuples`, `lists`, `strings`, `operators`, `lambdas`, `patterns`,
`let`, `laziness`, `lexing`, `modules`, `partial-application`, `higher-order`,
`output`, `stdin`, `errors`, `adts`, `types`, `type-errors`,
`exhaustiveness`.

`types` holds inference goldens: each case has a `.flags` of `--dump-types`, so
its expectation is the type of every binding. `type-errors` and
`exhaustiveness` hold programs the type checker must reject (or, for a total
match, accept), with the exact message.

The `lexing` and `errors` categories cover programs that *should* fail: a stray
character or an unterminated string for the first; for the second, a located
runtime error (a partial lambda's unhandled case, `unreachable`, a zero divisor, a number out of range for `write` or
`bwrite`, invalid UTF-8 on `stdin`) or a v1 run-time shape error that is now a
compile-time type error. The recorded message and exit code must be reproduced
exactly.

`soundness_test.go` (the root package, `go test .`) runs every case the type
checker accepts and fails if one stops with an error that typing rules out — a
non-number given to arithmetic, applying a non-function, a failed match.

## Adding a test

Drop a `.þ` program into the right category (add a sibling `.in` if it reads
standard input), run the harness with `--bless`, and review the generated
`.expected` file — it becomes the authority. The program must produce
**deterministic** output — use `show`, `peek`, `write`, or `eval` to force and
print a result so the comparison has something to diff. There is nothing else
to register; the harnesses discover files by walking `tests/cases`.

A case must not print to stdout after something reaches stderr (a warning
followed by the program's output): `run.sh` interleaves the two streams, but
`run.ps1` reads all of stdout, then all of stderr, so the two would disagree.
Print the result with `abort` instead, as `modules/unused-import` does.
