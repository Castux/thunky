package syntax

import (
	"fmt"
	"math"
	"math/big"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Castux/thunky/v2/internal/source"
)

var (
	reWhitespace = regexp.MustCompile(`^\s+`)
	// A comment runs to the end of the line, or to the end of the file when the
	// last line has no terminator (a file — or an editor buffer — may end on a
	// comment with no trailing newline).
	reComment = regexp.MustCompile(`^--[^\n\r]*(\r?\n|$)`)
	// A value name may end in `!`, the mark of a partial function (one that
	// can reach a partial lambda); see types/partial.go.
	reIdentifier = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*!?`)
	// A '…' string is raw: it runs to the next quote, and a backslash is an
	// ordinary character. A "…" string is scanned by lexEscaped.
	reRawString = regexp.MustCompile(`^'[^']*'`)
	// A number literal: an optional minus sign glued to the digits, then a
	// hexadecimal (0x), binary (0b) or decimal literal, the last with an
	// optional fraction and exponent.
	reNumber = regexp.MustCompile(`^-?(0x[0-9a-fA-F]+|0b[01]+|[0-9]+(\.[0-9]+)?([eE][+-]?[0-9]+)?)`)
)

// ParseNumber returns the value of a number literal as reNumber admits it, or
// an error when it is out of range for a 64-bit float. Hexadecimal and binary
// literals are integers, rounded to the nearest float like decimal ones.
func ParseNumber(text string) (float64, error) {
	digits, negative := strings.CutPrefix(text, "-")
	var v float64
	if len(digits) > 2 && (digits[1] == 'x' || digits[1] == 'b') {
		base := 16
		if digits[1] == 'b' {
			base = 2
		}
		n, ok := new(big.Int).SetString(digits[2:], base)
		if !ok {
			return 0, strconv.ErrSyntax
		}
		v, _ = new(big.Float).SetInt(n).Float64()
		if math.IsInf(v, 0) {
			return 0, strconv.ErrRange
		}
	} else {
		var err error
		if v, err = strconv.ParseFloat(digits, 64); err != nil {
			return 0, err
		}
	}
	if negative {
		v = -v
	}
	return v, nil
}

type Token struct {
	Kind  string
	Value string
	Pos   source.SourcePos
}

// Number returns a number token's value. LexContent validates every literal it
// admits, so this cannot fail on a token the lexer produced.
func (t Token) Number() float64 {
	v, err := ParseNumber(t.Value)
	if err != nil {
		panic("Token.Number: not a valid number literal: " + t.Value)
	}
	return v
}

// IsKeyword reports whether s is a reserved word.
func IsKeyword(s string) bool { return keywords[s] }

var keywords = map[string]bool{
	"let":      true,
	"in":       true,
	"import":   true,
	"module":   true,
	"type":     true,
	"alias":    true,
	"as":       true,
	"internal": true,
}

var symbols = []string{
	"->", "<*", "*>", "{!",
	">", "<", ".", "=", ",", ";", ":", "|",
	"(", ")", "{", "}", "[", "]",
}

func Lex(path string) []Token {
	text, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Could not read file: %s\n", path)
		return nil
	}
	return LexContent(path, string(text))
}

func LexContent(path string, content string) []Token {
	return lexContent(path, content, nil)
}

// LexWithComments lexes like LexContent and also returns the comments, as
// tokens of kind "comment" whose Value is the text from `--` to the end of the
// line (line break excluded). The formatter needs them; the compiler does not.
func LexWithComments(path string, content string) ([]Token, []Token) {
	var comments []Token
	tokens := lexContent(path, content, &comments)
	return tokens, comments
}

func lexContent(path string, content string, comments *[]Token) []Token {
	file := &source.Source{
		Path: path,
		Text: content,
	}

	var tokens []Token
	head := 0
	src := content

lexLoop:
	for head < len(src) {

		// 1. Consume whitespace
		if match := reWhitespace.FindString(src[head:]); len(match) > 0 {
			head += len(match)
			continue lexLoop
		}

		// 2. Consume comments
		if match := reComment.FindString(src[head:]); len(match) > 0 {
			if comments != nil {
				text := strings.TrimRight(match, "\r\n")
				*comments = append(*comments, Token{Kind: "comment", Value: text,
					Pos: source.SourcePos{File: file, Start: head, Length: len(text)}})
			}
			head += len(match)
			continue lexLoop
		}

		// 3. Keywords and identifiers
		if match := reIdentifier.FindString(src[head:]); len(match) > 0 {
			// Only a lowercase value name takes the mark: anywhere else the `!`
			// is left to be reported as an unexpected character.
			if bare := strings.TrimSuffix(match, "!"); bare != match &&
				(keywords[bare] || bare == "_" || (bare[0] >= 'A' && bare[0] <= 'Z')) {
				match = bare
			}
			pos := source.SourcePos{File: file, Start: head, Length: len(match)}
			token := Token{Value: match, Pos: pos}

			// One global lexical rule: an identifier with an uppercase initial
			// names a type or a constructor, everywhere; any other identifier is
			// a value, a module or a type variable. `_` alone is the wildcard
			// (in a pattern) or the hole (in a type).
			switch {
			case keywords[match]:
				token.Kind = match
			case match == "_":
				token.Kind = "_"
			case match[0] >= 'A' && match[0] <= 'Z':
				token.Kind = "upper"
			default:
				token.Kind = "identifier"
			}

			tokens = append(tokens, token)
			head += len(match)
			continue lexLoop
		}

		// 4. Symbols (Check for multi-character symbols first)
		for _, symbol := range symbols {
			if strings.HasPrefix(src[head:], symbol) {
				pos := source.SourcePos{File: file, Start: head, Length: len(symbol)}
				token := Token{Kind: symbol, Value: symbol, Pos: pos}

				tokens = append(tokens, token)
				head += len(symbol)
				continue lexLoop
			}
		}

		// 5. String literals: '…' raw, "…" with escapes.
		if match := reRawString.FindString(src[head:]); len(match) > 0 {
			pos := source.SourcePos{File: file, Start: head, Length: len(match)}
			token := Token{Kind: "string", Value: match[1 : len(match)-1], Pos: pos}

			tokens = append(tokens, token)
			head += len(match)
			continue lexLoop
		}
		if src[head] == '"' {
			value, length, ok := lexEscaped(file, src, head)
			if !ok {
				return nil
			}
			pos := source.SourcePos{File: file, Start: head, Length: length}
			tokens = append(tokens, Token{Kind: "string", Value: value, Pos: pos})
			head += length
			continue lexLoop
		}

		// 6. Number literals
		if match := reNumber.FindString(src[head:]); len(match) > 0 {
			pos := source.SourcePos{File: file, Start: head, Length: len(match)}

			// A letter, digit or underscore glued to a literal makes it
			// malformed (0x, 1e, 0b2, 12ab), rather than a literal followed by
			// a name.
			if end := head + len(match); end < len(src) && isNameByte(src[end]) {
				pos.Length = len(match) + len(reIdentifier.FindString(src[end:]))
				source.Log("malformed number literal", pos, source.SeverityError)
				return nil
			}

			// The literal is well-formed by construction, so the only way
			// ParseNumber can fail is ErrRange — a literal too large for a
			// float64. Catch it here, where there is a position to report:
			// Token.Number() has none, and its assertion panic is not the
			// parser's "expect" sentinel, so Recover() would re-raise it as a Go
			// stack dump.
			if _, err := ParseNumber(match); err != nil {
				source.Log("number literal out of range for a 64-bit float", pos, source.SeverityError)
				return nil
			}

			token := Token{Kind: "number", Value: match, Pos: pos}

			tokens = append(tokens, token)
			head += len(match)
			continue lexLoop
		}

		// 7. Fail state. A quote here means reRawString found no closing one:
		// naming that beats reporting the quote as an unexpected character.
		if src[head] == '\'' {
			pos := source.SourcePos{File: file, Start: head, Length: 1}
			source.Log("unterminated string literal", pos, source.SeverityError)
			return nil
		}

		// Report the offending character as a whole rune: slicing one byte
		// would cut a multi-byte character into mojibake.
		r, size := utf8.DecodeRuneInString(src[head:])
		pos := source.SourcePos{File: file, Start: head, Length: size}
		if r == utf8.RuneError && size == 1 {
			source.Log(fmt.Sprintf("invalid UTF-8 byte 0x%02x", src[head]), pos, source.SeverityError)
		} else {
			source.Log(fmt.Sprintf("unexpected character '%c'", r), pos, source.SeverityError)
		}
		return nil
	}

	// Append "eof" token at the end of the file.
	eofLoc := source.SourcePos{File: file, Start: head, Length: 0}
	tokens = append(tokens, Token{Kind: "eof", Pos: eofLoc})

	return tokens
}

func isNameByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isHexByte(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// lexEscaped scans the "…" string literal starting at src[head], which may
// span lines, and decodes its escapes: \n, \t, \r, \\, \" and \u followed by
// the longest run of one to six hexadecimal digits, naming a Unicode scalar
// value (so a hexadecimal character right after it needs the six-digit form:
// "\u0000e9f" is é then f). It returns the decoded text and the literal's
// length in bytes, or logs an error and returns false.
func lexEscaped(file *source.Source, src string, head int) (string, int, bool) {
	var sb strings.Builder
	i := head + 1
	fail := func(start, length int, msg string) (string, int, bool) {
		source.Log(msg, source.SourcePos{File: file, Start: start, Length: length}, source.SeverityError)
		return "", 0, false
	}
	for i < len(src) {
		c := src[i]
		if c == '"' {
			return sb.String(), i + 1 - head, true
		}
		if c != '\\' {
			sb.WriteByte(c)
			i++
			continue
		}
		if i+1 >= len(src) {
			break
		}
		switch e := src[i+1]; e {
		case 'n':
			sb.WriteByte('\n')
		case 't':
			sb.WriteByte('\t')
		case 'r':
			sb.WriteByte('\r')
		case '\\', '"':
			sb.WriteByte(e)
		case 'u':
			n := 0
			for n < 6 && i+2+n < len(src) && isHexByte(src[i+2+n]) {
				n++
			}
			if n == 0 {
				return fail(i, 2, `malformed escape: \u is followed by one to six hexadecimal digits`)
			}
			hex := src[i+2 : i+2+n]
			r, _ := strconv.ParseUint(hex, 16, 32)
			if r > utf8.MaxRune || r >= 0xD800 && r <= 0xDFFF {
				return fail(i, 2+n, fmt.Sprintf(`\u%s is not a Unicode scalar value`, hex))
			}
			sb.WriteRune(rune(r))
			i += 2 + n
			continue
		default:
			r, size := utf8.DecodeRuneInString(src[i+1:])
			return fail(i, 1+size, fmt.Sprintf(`unknown escape sequence \%c: a backslash is written \\, or the string quoted '…', which has no escapes`, r))
		}
		i += 2
	}
	return fail(head, 1, "unterminated string literal")
}
