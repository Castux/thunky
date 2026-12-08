# etc — editor support and repository tooling

Things that are not the compiler and not the site, but are worth keeping.

## `check-docs.py`

Runs every runnable fenced code block in `docs/` exactly the way the site's Run
buttons do, and fails if any of them does not compile and run. It is the reason
a broken snippet cannot reach the published documentation.

```sh
go build -o thunky .
python etc/check-docs.py [--verbose]
```

Runs in CI on every push (`.github/workflows/test.yml`). Its sibling,
`web/check-examples.mjs`, does the same job for the playground's example
catalogue.

## Editor support

Syntax highlighting for three editors, all recognising `.th` and `.þ`:

| Path | Editor | Install |
|------|--------|---------|
| [`nano/thunky.nanorc`](nano/thunky.nanorc) | GNU nano | copy to `/usr/share/nano/`, `include` it from your nanorc |
| [`micro/thunky.yaml`](micro/thunky.yaml) | micro | copy to `~/.config/micro/syntax/` |
| [`zed/`](zed/) | Zed | install as a dev extension |

The nano and micro files are regex-based and colour keywords, builtins, types and
constructors (an uppercase initial), literals,
comments and operators. The Zed extension is a real tree-sitter integration, and
it is split across two repositories:

- [`zed/`](zed/) here holds the extension — `extension.toml` plus
  `languages/thunky/{config.toml,highlights.scm}`.
- The grammar itself lives in
  [`Castux/tree-sitter-thunky`](https://github.com/Castux/tree-sitter-thunky),
  because Zed only consumes a grammar it can clone at a pinned commit.

Zed clones that repo at the `commit` in `[grammars.thunky]` and compiles
`src/parser.c` to wasm itself, so **after every grammar change you must
regenerate and commit `src/` there, push, and bump the hash here** — otherwise
Zed keeps building the old parser. The highlight queries Zed applies are
`zed/languages/thunky/highlights.scm` in this repo, not the grammar repo's
`queries/highlights.scm`; the two are identical today and should be kept that
way.

All four are current for Thunky 2: the keywords `type`, `alias` and `as`,
uppercase names as types and constructors, `!`-marked partial names, the `:`
and `|` symbols, and the full builtin list of
[`docs/LANGUAGE.md`](../docs/LANGUAGE.md). The tree-sitter grammar also parses
type and alias declarations, signatures, annotations, constructor patterns and
tuples apart from lists, so it tells types, type variables and constructors
apart.

The extension also starts the **language server**, `thunky --lsp`, for
diagnostics as you type, hover, completion, inlay hints, go to definition,
references, rename, symbols, signature help, semantic tokens and code
actions
(see the [README](../README.md#usage)). Its Rust part, `zed/src/lib.rs`, only
finds `thunky` on the PATH of the project's shell and runs it with `--lsp`; the
server is the compiler's (`internal/lsp`). A `thunky` without `--lsp`
(2.0.0-rc4 or older) leaves the server failing to start, and highlighting
working.

### Installing the Zed extension

1. Install Rust with rustup: Zed compiles a dev extension's Rust part itself.
2. Put a `thunky` that has `--lsp` on your PATH.
3. In Zed, open the command palette and run **zed: install dev extension**.
4. Select this repository's `etc/zed` directory.

Inlay hints (the type after each binding without a signature) are off in Zed
by default: turn them on with `"inlay_hints": { "enabled": true }` in its
settings, or toggle them from the editor's controls.

Zed clones the grammar at the pinned commit, builds it to wasm, and applies to
`.th` and `.þ` files. After changing the grammar or the queries, run
**zed: rebuild dev extension** (or reinstall it) from the Extensions page.
To try a grammar commit that is not pushed yet, point
`[grammars.thunky].repository` at the local clone
(`file:///D:/dev/tree-sitter-thunky`) for the test, and restore the GitHub URL
before committing.
