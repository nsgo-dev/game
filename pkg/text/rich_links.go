package text

// RichLink is a clickable link span in rich markup. Start and End are rune offsets in PlainText.
type RichLink struct {
	ID         string
	Start, End int
}

// ParseRichLinks returns the [link=id]...[/link] spans of src. It is ParseRich(src).Links, so Start and End are rune offsets into the PlainText ParseRich produces for the same markup: rich-style and link tags count zero, escaped brackets count once, icons and pauses count zero, and markup ParseRich keeps as literal text (unknown, mismatched or unclosed tags) counts as that text. A link containing another link is dropped along with the inner link because links cannot be nested.
func ParseRichLinks(src string) []RichLink {
	return ParseRich(src).Links
}
