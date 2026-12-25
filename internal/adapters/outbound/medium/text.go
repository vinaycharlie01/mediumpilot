package medium

import (
	"strings"

	"golang.org/x/net/html"
)

// plainText turns feed HTML into one line of text of at most maxRunes. Feed
// content is untrusted, so markup and scripts are dropped, not passed on.
func plainText(source string, maxRunes int) string {
	tokenizer := html.NewTokenizer(strings.NewReader(source))
	var b strings.Builder
	hidden := 0
	for {
		switch tokenizer.Next() {
		case html.ErrorToken: // end of input
			return truncate(strings.Join(strings.Fields(b.String()), " "), maxRunes)
		case html.TextToken:
			if hidden == 0 {
				b.Write(tokenizer.Text())
			}
		case html.StartTagToken:
			name, _ := tokenizer.TagName()
			if isHidden(string(name)) {
				hidden++
			}
			separate(&b, string(name))
		case html.EndTagToken:
			name, _ := tokenizer.TagName()
			if isHidden(string(name)) && hidden > 0 {
				hidden--
			}
			separate(&b, string(name))
		case html.SelfClosingTagToken:
			b.WriteByte(' ')
		}
	}
}

func isHidden(tag string) bool { return tag == "script" || tag == "style" }

// separate keeps words of neighbouring blocks apart, but leaves inline markup
// such as "<b>G</b>o" in one word.
func separate(b *strings.Builder, tag string) {
	switch tag {
	case "a", "b", "code", "em", "i", "s", "span", "strong", "sub", "sup", "u":
	default:
		b.WriteByte(' ')
	}
}

func truncate(text string, maxRunes int) string {
	count := 0
	for i := range text {
		if count == maxRunes {
			return strings.TrimSpace(text[:i]) + "…"
		}
		count++
	}
	return text
}
