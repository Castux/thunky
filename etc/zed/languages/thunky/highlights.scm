; Thunky 2 highlights. Kept identical to etc/zed/languages/thunky/highlights.scm
; in the main repository, which is the copy Zed reads.
;
; The general `identifier` capture excludes builtins and `!` names, so that no
; node gets two competing captures.

; ----------------------------------------------------------------- keywords
["import" "in" "let" "module" "internal" "type" "alias" "as"] @keyword

; ----------------------------------------------------------------- builtins
((identifier) @function.builtin
 (#match? @function.builtin
  "^(add|sub|mul|div|fdiv|mod|fmod|pow|sqrt|exp|log|sin|cos|atan2|eq|neq|lt|lte|gte|gt|equal|hash|string|eval|peek|show|write|bwrite|stdin|bstdin|seq|unreachable|abort)$"))

; ------------------------------------------- partial bindings: a trailing `!`
((identifier) @variable.special
 (#match? @variable.special "!$"))

; -------------------------------------------------- types and constructors
(type_identifier) @type
(type_variable) @type
(type_hole) @type
(constructor) @constructor

; ----------------------------------------------------------------- modules
(import_clause (identifier) @namespace)
(qualified_name module: (identifier) @namespace)
(qualified_constructor module: (identifier) @namespace)
(qualified_type module: (identifier) @namespace)

; ----------------------------------------------------------------- operators
["->" ">" "<" "*>" "<*" "|" ":" "="] @operator

; --------------------------------------------------------------- punctuation
["(" ")" "[" "]" "{" "{!" "}"] @punctuation.bracket
["," ";" "."] @punctuation.delimiter
(wildcard) @variable.special

; ----------------------------------------------------------------- literals
(number) @number
(string) @string
(escape_sequence) @string.escape
(comment) @comment

; ----------------------------------------------------------------- names
((identifier) @variable
 (#not-match? @variable "!$")
 (#not-match? @variable
  "^(add|sub|mul|div|fdiv|mod|fmod|pow|sqrt|exp|log|sin|cos|atan2|eq|neq|lt|lte|gte|gt|equal|hash|string|eval|peek|show|write|bwrite|stdin|bstdin|seq|unreachable|abort)$"))
