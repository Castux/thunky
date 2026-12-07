//! The Zed extension's code: it starts Thunky's language server, `thunky
//! --lsp`, with the `thunky` found on the PATH of the project's shell. Syntax
//! highlighting needs none of this: it is the tree-sitter grammar.

use zed_extension_api::{self as zed, LanguageServerId, Result};

struct Thunky;

impl zed::Extension for Thunky {
    fn new() -> Self {
        Thunky
    }

    fn language_server_command(
        &mut self,
        _id: &LanguageServerId,
        worktree: &zed::Worktree,
    ) -> Result<zed::Command> {
        let command = worktree.which("thunky").ok_or_else(|| {
            "thunky was not found on the PATH: install it from \
             https://github.com/Castux/thunky/releases (or `go install` it), \
             then restart the language server"
                .to_string()
        })?;
        Ok(zed::Command {
            command,
            args: vec!["--lsp".to_string()],
            env: worktree.shell_env(),
        })
    }
}

zed::register_extension!(Thunky);
