#!/usr/bin/env bash
# fmt-preview.sh: format every Thunky source of the repository into
# fmt-preview/, without touching the originals, for review at a glance:
#
#   fmt-preview/<path>        the formatted file, beside the original's path
#   fmt-preview/changes.diff  one unified diff of every change
#   fmt-preview/SUMMARY.md    per file: lines before and after, lines changed,
#                             and the files the formatter refused
#
# Usage: etc/fmt-preview.sh   (from anywhere; builds thunky first)
set -u
cd "$(dirname "$0")/.."
bin=./thunky.fmt.exe
go build -o "$bin" . || exit 1
trap 'rm -f "$bin"' EXIT

out=fmt-preview
rm -rf "$out"
mkdir -p "$out"
: >"$out/changes.diff"
{
	echo "# thunky fmt preview"
	echo
	echo "Every \`.þ\` and \`.th\` file of the repository, formatted by \`thunky fmt\`"
	echo "(docs/FMT-PROPOSAL.md). Originals untouched. \`changes.diff\` has every"
	echo "change in one file."
	echo
	echo "| File | Lines before | Lines after | Changed lines |"
	echo "| --- | ---: | ---: | ---: |"
} >"$out/SUMMARY.md"

refused=""
same=0
changed=0
while IFS= read -r f; do
	mkdir -p "$out/$(dirname "$f")"
	if ! "$bin" fmt <"$f" >"$out/$f" 2>"$out/.err"; then
		refused="$refused\n| \`$f\` | $(head -1 "$out/.err" | sed 's/|/\\|/g') |"
		rm -f "$out/$f"
		continue
	fi
	if cmp -s "$f" "$out/$f"; then
		same=$((same + 1))
		continue
	fi
	changed=$((changed + 1))
	diff -u --label "a/$f" --label "b/$f" "$f" "$out/$f" >>"$out/changes.diff"
	n=$(diff "$f" "$out/$f" | grep -c '^[<>]')
	echo "| \`$f\` | $(wc -l <"$f") | $(wc -l <"$out/$f") | $n |" >>"$out/SUMMARY.md"
done < <(git -c core.quotepath=off ls-files '*.þ' '*.th')
rm -f "$out/.err"

{
	echo
	echo "$changed files changed, $same already in the canonical layout."
	echo
	echo "## Refused (do not parse: the syntax-error tests)"
	echo
	echo "| File | Reason |"
	echo "| --- | --- |"
	printf "%b\n" "$refused" | sed '/^$/d'
} >>"$out/SUMMARY.md"
echo "fmt-preview/: $changed changed, $same unchanged; see fmt-preview/SUMMARY.md"
