package runner

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

var (
	// ErrEmptyCommand is returned when a configured command string contains no executable tokens.
	ErrEmptyCommand = errors.New("コマンドが空です")
	// ErrUnterminatedQuote is returned when a command string contains an unclosed single or double quote.
	ErrUnterminatedQuote = errors.New("コマンド内のクォートが閉じられていません")
)

// @relation(SPEC-019)
// ParseCommandArgs splits a command-line string into argv tokens while respecting single/double quotes
// and backslash escapes, preserving Windows file paths such as `"C:\Program Files\tool\bin.exe" --flag`.
func ParseCommandArgs(input string) ([]string, error) {
	if strings.TrimSpace(input) == "" {
		return nil, ErrEmptyCommand
	}

	var args []string
	var cur strings.Builder
	inToken := false
	var quote rune // 0, '\'', or '"'

	runes := []rune(input)
	for i := 0; i < len(runes); i++ {
		ch := runes[i]

		switch quote {
		case '\'':
			if ch == '\'' {
				quote = 0
			} else {
				cur.WriteRune(ch)
			}
		case '"':
			if ch == '\\' && i+1 < len(runes) {
				next := runes[i+1]
				if next == '"' {
					cur.WriteRune(next)
					i++
					continue
				}
			}
			if ch == '"' {
				quote = 0
			} else {
				cur.WriteRune(ch)
			}
		default:
			if unicode.IsSpace(ch) {
				if inToken {
					args = append(args, cur.String())
					cur.Reset()
					inToken = false
				}
				continue
			}
			if ch == '\'' || ch == '"' {
				quote = ch
				inToken = true
				continue
			}
			if ch == '\\' && i+1 < len(runes) {
				next := runes[i+1]
				if unicode.IsSpace(next) || next == '\'' || next == '"' {
					cur.WriteRune(next)
					inToken = true
					i++
					continue
				}
			}
			cur.WriteRune(ch)
			inToken = true
		}
	}

	if quote != 0 {
		return nil, fmt.Errorf("%w: %q", ErrUnterminatedQuote, input)
	}
	if inToken {
		args = append(args, cur.String())
	}
	if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
		return nil, ErrEmptyCommand
	}
	return args, nil
}
