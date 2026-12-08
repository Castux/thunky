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
