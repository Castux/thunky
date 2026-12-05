#!/usr/bin/env bash
# Bundles a program, the standard library, and optional input into the one
# stream the interpreter can read.
#
#   bundle.sh program.þ [input-file] | thunky examples/interpreter/interp.þ
#
# Every core module is included; the interpreter parses only the ones the
# program actually imports, so the unused ones cost nothing.
set -euo pipefail
cd "$(dirname "$0")/../.."

program="$1"
input="${2:-}"

for module in core/*.þ; do
    name="$(basename "$module" .þ)"
    echo "@@@ module $name"
    cat "$module"
done

echo "@@@ input"
# A section is delimited by the next marker line, and the interpreter joins a
# section's lines without a final line feed. One is always added after the
# input, so that the input reaches the program exactly as it is in the file,
# whether it ends in a newline or not.
if [ -n "$input" ]; then
    cat "$input"
fi
echo

echo "@@@ main"
cat "$program"
