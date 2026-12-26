// Package mediumhtml converts between Markdown drafts and the HTML that Medium
// uses for story bodies. It does no I/O.
//
// The format is taken from what Medium itself publishes in content:encoded of
// its RSS feeds: h3 and h4 headings, p, strong, em, code, a, flat ul and ol
// lists with one line per item, blockquote, pre with <br> between lines,
// figure with img and figcaption, hr, and br. Tags follow each other without
// whitespace. Render writes exactly this subset and ToMarkdown reads it back,
// so that ToMarkdown(html) rendered again gives the same story.
package mediumhtml

import (
	"bytes"
	"fmt"
	"html"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// markdown parses CommonMark plus GitHub tables and strikethrough. Bare URLs
// are not turned into links: Medium keeps such text as it is, and a link is
// written <https://…>. Only the inline renderer is used; blocks are written by
// writer.
var markdown = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough))

// CharsetTag makes a browser decode pasted HTML as UTF-8. Render starts with it.
const CharsetTag = `<meta charset="utf-8">`

// Render turns Markdown into Medium HTML:
//
//   - The first block, if it is a level-1 heading, is the story title (h1).
//     Other level-1 and level-2 headings become Medium's large heading (h3),
//     deeper ones its small heading (h4).
//   - Lists are flat, and each item is one line of text: Medium has no nested
//     lists and no paragraphs inside items. Nested items move up a level, extra
//     paragraphs in an item join with line breaks, and other blocks end the list.
//   - An image alone in a paragraph is a figure; its title is the caption.
//   - Medium has no tables, so each table row becomes a paragraph of
//     "Header: value" lines. It has no strikethrough, so the text stays plain.
//   - Code blocks are <pre> with <br> between lines, and tabs become 4 spaces.
//     A blank line holds one space, which keeps the block in one piece.
//   - No whitespace between tags, since Medium turns it into empty blocks.
//   - Raw HTML in the draft is left out.
func Render(content string) (string, error) {
	src := []byte(content)
	doc := markdown.Parser().Parse(text.NewReader(src))
	w := &writer{src: src, first: true}
	w.out.WriteString(CharsetTag)
	for c := doc.FirstChild(); c != nil; c = c.NextSibling() {
		w.block(c)
	}
	if w.err != nil {
		return "", fmt.Errorf("render markdown: %w", w.err)
	}
	return w.out.String(), nil
}

// writer writes Markdown blocks as Medium HTML.
type writer struct {
	src   []byte
	out   strings.Builder
	first bool // no block written yet
	err   error
}

func (w *writer) block(n ast.Node) {
	first := w.first
	w.first = false
	switch n := n.(type) {
	case *ast.Heading:
		w.wrap(headingTag(n.Level, first), strings.ReplaceAll(w.inline(n), "<br>", " "))
	case *ast.Paragraph, *ast.TextBlock:
		if image, ok := n.FirstChild().(*ast.Image); ok && n.ChildCount() == 1 {
			w.figure(image)
			return
		}
		w.wrap("p", w.inline(n))
	case *ast.ThematicBreak:
		w.out.WriteString("<hr>")
	case *ast.Blockquote:
		w.blockquote(n)
	case *ast.FencedCodeBlock, *ast.CodeBlock:
		w.code(n)
	case *ast.List:
		w.list(n)
	case *east.Table:
		w.table(n)
	case *ast.HTMLBlock:
		// Raw HTML is left out.
	default:
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			w.block(c)
		}
	}
}

func headingTag(level int, first bool) string {
	switch {
	case level == 1 && first:
		return "h1"
	case level <= 2:
		return "h3"
	default:
		return "h4"
	}
}

// figure writes an image as goldmark would, URL-escaped and with dangerous
// URLs such as javascript: left out, then adds the title as the caption.
func (w *writer) figure(image *ast.Image) {
	var src []byte
	if !gmhtml.IsDangerousURL(image.Destination) {
		src = util.EscapeHTML(util.URLEscape(image.Destination, true))
	}
	fmt.Fprintf(&w.out, `<figure><img src="%s" alt="%s">`, src, html.EscapeString(plain(image, w.src)))
	if caption := strings.TrimSpace(string(unescape(image.Title))); caption != "" {
		fmt.Fprintf(&w.out, "<figcaption>%s</figcaption>", html.EscapeString(caption))
	}
	w.out.WriteString("</figure>")
}

// blockquote writes each paragraph as its own quote; Medium quotes hold one
// paragraph. Other blocks inside the quote are written as usual.
func (w *writer) blockquote(n *ast.Blockquote) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c.(type) {
		case *ast.Paragraph, *ast.TextBlock:
			w.wrap("blockquote", w.inline(c))
		default:
			w.block(c)
		}
	}
}

func (w *writer) code(n ast.Node) {
	lines := n.Lines()
	parts := make([]string, 0, lines.Len())
	for i := range lines.Len() {
		segment := lines.At(i)
		line := strings.TrimRight(string(segment.Value(w.src)), "\r\n")
		if line == "" {
			// Medium stores blank lines in a code block, but pasting two <br> in a
			// row ends the block and splits the code in two. A space prevents it.
			line = " "
		}
		parts = append(parts, html.EscapeString(strings.ReplaceAll(line, "\t", "    ")))
	}
	w.wrap("pre", strings.Join(parts, "<br>"))
}

// list writes a list and the lists nested in it as one flat list. A block that
// a list item cannot hold ends the list, and the list resumes after it.
func (w *writer) list(l *ast.List) {
	tag := "ul"
	if l.IsOrdered() {
		tag = "ol"
	}
	number, open := l.Start, false
	closeList := func() {
		if open {
			fmt.Fprintf(&w.out, "</%s>", tag)
			open = false
		}
	}
	writeItem := func(lines []string) {
		if !open {
			if tag == "ol" && number > 1 {
				fmt.Fprintf(&w.out, `<ol start="%d">`, number)
			} else {
				fmt.Fprintf(&w.out, "<%s>", tag)
			}
			open = true
		}
		w.wrap("li", strings.Join(lines, "<br>"))
		number++
	}
	var items func(l *ast.List)
	items = func(l *ast.List) {
		for item := l.FirstChild(); item != nil; item = item.NextSibling() {
			var lines []string
			flush := func() {
				if len(lines) > 0 {
					writeItem(lines)
					lines = nil
				}
			}
			for c := item.FirstChild(); c != nil; c = c.NextSibling() {
				switch c := c.(type) {
				case *ast.Paragraph, *ast.TextBlock:
					if line := w.inline(c); line != "" {
						lines = append(lines, line)
					}
				case *ast.List:
					flush()
					items(c)
				default:
					flush()
					closeList()
					w.block(c)
				}
			}
			flush()
		}
	}
	items(l)
	closeList()
}

// table writes each body row as a paragraph of "Header: value" lines, leaving
// out empty cells.
func (w *writer) table(t *east.Table) {
	var headers []string
	for row := t.FirstChild(); row != nil; row = row.NextSibling() {
		var cells []string
		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			cells = append(cells, w.inline(cell))
		}
		if _, ok := row.(*east.TableHeader); ok {
			headers = cells
			continue
		}
		var lines []string
		for i, cell := range cells {
			if cell == "" {
				continue
			}
			if i < len(headers) && headers[i] != "" {
				cell = "<strong>" + headers[i] + ":</strong> " + cell
			}
			lines = append(lines, cell)
		}
		w.wrap("p", strings.Join(lines, "<br>"))
	}
}

// unsupportedInline is markup that goldmark writes but Medium does not keep.
var unsupportedInline = strings.NewReplacer(
	"<!-- raw HTML omitted -->", "",
	"<del>", "", "</del>", "",
)

// inline renders the inline content of a block on one line. Soft line breaks
// become spaces, as a browser would show them, and hard ones stay <br>.
func (w *writer) inline(n ast.Node) string {
	var b bytes.Buffer
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if err := markdown.Renderer().Render(&b, w.src, c); err != nil && w.err == nil {
			w.err = err
		}
	}
	s := strings.ReplaceAll(b.String(), "<br>\n", "<br>")
	s = unsupportedInline.Replace(s)
	return strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
}

// plain returns the text of n's inline content without markup, as goldmark
// uses for an image's alt text.
func plain(n ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch c := c.(type) {
		case *ast.Text:
			b.Write(unescape(c.Value(src)))
			if c.SoftLineBreak() || c.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(c.Value)
		case *ast.CodeSpan:
			for g := c.FirstChild(); g != nil; g = g.NextSibling() {
				if t, ok := g.(*ast.Text); ok {
					b.Write(t.Value(src))
				}
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return strings.TrimSpace(b.String())
}

// unescape resolves backslash escapes and character references, which goldmark
// keeps in the source text until it writes it.
func unescape(b []byte) []byte {
	return util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations(b)))
}

// wrap writes inner in tag, unless inner is empty: Medium shows an empty
// element as a blank paragraph or bullet.
func (w *writer) wrap(tag, inner string) {
	if inner == "" {
		return
	}
	fmt.Fprintf(&w.out, "<%s>%s</%s>", tag, inner, tag)
}
