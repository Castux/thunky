// CodeMirror 5 mode for Thunky. Mirrors the real lexer
// (internal/syntax/lexer.go): line comments `--`, raw strings '...' and
// strings "..." with backslash escapes, the keywords, identifiers (an
// uppercase initial is a type or a constructor), numbers (signed; decimal with
// exponent, hexadecimal, binary), the arrow, the pipe and compose operators,
// and the `:` and `|` of signatures and type declarations. Strings are matched
// within one line.

CodeMirror.defineMode("thunky", () => {
    // The primitives the resolver puts in the root scope (value/prims.go).
    // Highlighting them separately from user names makes examples readable
    // without the mode having to know the standard library.
    const BUILTINS = new Set([
        "add", "sub", "mul", "div", "fdiv", "mod", "fmod", "pow", "sqrt",
        "exp", "log", "sin", "cos", "atan2",
        "eq", "neq", "lt", "lte", "gt", "gte",
        "equal", "eval", "seq", "hash", "string",
        "peek", "show", "write", "bwrite",
        "stdin", "bstdin", "unreachable", "abort",
    ]);

    return {
        token(stream) {
            if (stream.match(/^--.*/)) return "comment";
            if (stream.match(/^('[^']*'|"(\\.|[^"\\])*")/)) return "string";
            if (stream.match(/^-?(0x[0-9a-fA-F]+|0b[01]+|\d+(\.\d+)?([eE][+-]?\d+)?)/)) return "number";
            if (stream.match(/^(let|in|import|module|internal|type|alias|as)\b/)) return "keyword";

            const word = stream.match(/^[a-zA-Z_][a-zA-Z0-9_]*/);
            if (word) {
                if (/^[A-Z]/.test(word[0])) return "type";
                // A trailing ! marks a partial function (one that can fail on a case it leaves unhandled).
                if (stream.eat("!")) return "partial";
                return BUILTINS.has(word[0]) ? "builtin" : "variable";
            }

            if (stream.match(/^(->|<\*|\*>|>|<|:|\|)/)) return "operator";
            stream.next();
            return null;
        },
        lineComment: "--",
    };
});

CodeMirror.defineMIME("text/x-thunky", "thunky");
