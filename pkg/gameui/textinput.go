package gameui

import (
	"unicode"
	"unicode/utf8"
)

// KeyboardKind hints at the native keyboard requested by a text field.
type KeyboardKind uint8

const (
	// KeyboardText requests the platform's default text keyboard.
	KeyboardText KeyboardKind = iota
	// KeyboardNumber requests a numeric keypad.
	KeyboardNumber
	// KeyboardEmail requests a keyboard laid out for email addresses.
	KeyboardEmail
	// KeyboardURL requests a keyboard laid out for URLs.
	KeyboardURL
	// KeyboardASCII requests a keyboard limited to ASCII characters.
	KeyboardASCII
)

// TextInputOptions describes portable validation before a native input bridge applies text.
type TextInputOptions struct {
	// MaxLength limits the text to this many runes; zero or less means no limit.
	MaxLength int
	// PrintableOnly removes control characters (Unicode category Cc, which includes C0, DEL and C1).
	PrintableOnly bool
	// Secret asks the native field to hide the text, as for a password.
	Secret bool
	// Keyboard is the native keyboard hint.
	Keyboard KeyboardKind
}

// NormalizeTextInput replaces invalid UTF-8 with U+FFFD, removes control characters when PrintableOnly is set, and truncates the text to MaxLength runes.
func NormalizeTextInput(text string, options TextInputOptions) string {
	if !utf8.ValidString(text) {
		text = string([]rune(text))
	}
	out := []rune(text)
	write := 0
	for _, r := range out {
		if options.PrintableOnly && unicode.IsControl(r) {
			continue
		}
		out[write] = r
		write++
	}
	out = out[:write]
	if options.MaxLength > 0 && len(out) > options.MaxLength {
		out = out[:options.MaxLength]
	}
	return string(out)
}
