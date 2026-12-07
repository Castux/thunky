package source

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// reLineBreak splits lines for diagnostic rendering in Log.
var reLineBreak = regexp.MustCompile(`\n\r?`)

// A Source is one loaded source file: its path and full text. Spans (SourcePos)
// point into it.
type Source struct {
	Path string
	Text string
}

// A SourcePos is a span within a source file: a start offset and length into
// File.Text. The zero value (nil File) means "no known location".
type SourcePos struct {
	File   *Source
	Start  int
	Length int
}

type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
	SeverityInfo    Severity = "info"
)

var colors = map[Severity]int{
	SeverityError:   31, // Red
	SeverityWarning: 33, // Yellow
	SeverityInfo:    34, // Blue
}

// colorEnabled is true when stderr is an interactive terminal and NO_COLOR is unset.
var colorEnabled = func() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	fi, err := os.Stderr.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}()

func colorText(txt string, color int) string {
	if !colorEnabled {
		return txt
	}
	return fmt.Sprintf("\x1b[%d;1m%s\x1b[0m", color, txt)
}

func toSpace(r rune) rune {
	if !unicode.IsSpace(r) {
		return ' '
	}
	return r
}

// A Diagnostic is one message Log reported: an error or a warning, with the
// informational notes ("here", "imported here") that followed it.
type Diagnostic struct {
	Message  string
	Pos      SourcePos
	Severity Severity
	Notes    []Diagnostic
}

// captured, when non-nil, receives what Log reports instead of stderr.
var captured *[]Diagnostic

// Capture runs f and returns the diagnostics Log reported meanwhile, without
// printing them. An informational message is attached to the diagnostic before
// it. Not safe for concurrent use: Log is global.
func Capture(f func()) []Diagnostic {
	var list []Diagnostic
	saved := captured
	captured = &list
	defer func() { captured = saved }()
	f()
	return list
}

// Log prints a located diagnostic: the path/line/column, the message, the
// offending source line, and an underline of the span, all colored by severity.
//
// Diagnostics go to stderr, where the color detection already looks, so that a
// program's own output (show/write/peek, on stdout) can be redirected on its own
// without ANSI escapes and compiler noise landing in the file.
func Log(msg string, loc SourcePos, severity Severity) {
	if captured != nil {
		list := *captured
		if severity == SeverityInfo && len(list) > 0 {
			last := &list[len(list)-1]
			last.Notes = append(last.Notes, Diagnostic{Message: msg, Pos: loc, Severity: severity})
		} else {
			*captured = append(list, Diagnostic{Message: msg, Pos: loc, Severity: severity})
		}
		return
	}
	// The zero SourcePos has no file. Nothing reaches Log with one today, but
	// reporting the message unlocated beats dereferencing nil.
	if loc.File == nil {
		fmt.Fprintln(os.Stderr, msg)
		return
	}

	text := loc.File.Text

	breaks := reLineBreak.FindAllStringIndex(text[:loc.Start], -1)
	lineIndex := len(breaks)

	lineStart := 0
	if lineIndex > 0 {
		lineStart = breaks[len(breaks)-1][0] + 1
	}

	lineEnd := loc.Start
	nextBreak := reLineBreak.FindStringIndex(text[loc.Start:])
	if len(nextBreak) != 0 {
		lineEnd += nextBreak[0]
	}

	// A SourcePos is a byte span, but a column and a caret run are counted in
	// characters: source lines hold arbitrary UTF-8 (string literals, comments),
	// and byte arithmetic would misreport the column and over-draw the caret.
	line := text[lineStart:lineEnd]
	byteCol := loc.Start - lineStart
	byteEnd := min(len(line), byteCol+loc.Length)
	column := utf8.RuneCountInString(line[:byteCol])
	width := utf8.RuneCountInString(line[byteCol:byteEnd])

	fmt.Fprintf(os.Stderr, "%s:%d:%d: %s\n", loc.File.Path, lineIndex+1, column+1, msg)

	coloredLine := line[:byteCol] +
		colorText(line[byteCol:byteEnd], colors[severity]) +
		line[byteEnd:]

	underline := strings.Map(toSpace, line[:byteCol]) +
		colorText(strings.Repeat("^", width), colors[severity])

	fmt.Fprintln(os.Stderr, coloredLine)
	fmt.Fprintln(os.Stderr, underline)
}

// To returns the span from the start of a to the end of b. Both must be in the
// same file.
func (a SourcePos) To(b SourcePos) SourcePos {
	if a.File != b.File {
		panic("Cannot merge SourcePos from different files")
	}

	return SourcePos{
		File:   a.File,
		Start:  a.Start,
		Length: b.Start + b.Length - a.Start,
	}
}
