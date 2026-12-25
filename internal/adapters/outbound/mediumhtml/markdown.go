package mediumhtml

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// ToMarkdown turns Medium HTML, such as the content:encoded of a feed item,
// into Markdown that Render writes back as the same story. Feed content is
// untrusted, so only Medium's own markup is kept; scripts, styles and other
// elements are dropped and their text, if any, stays plain.
//
// Medium's view-tracking image is dropped. An embed (an iframe, for a video or
// a gist) becomes a link to the embedded page on a line of its own; Medium's
// editor turns such a link back into an embed when it is pasted on an empty
// line and followed by Enter.
func ToMarkdown(source string) (string, error) {
	body := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(source), body)
	if err != nil {
		return "", fmt.Errorf("parse html: %w", err)
	}
	c := &converter{}
	c.blocks(nodes)
	if len(c.out) == 0 {
		return "", nil
	}
	return strings.Join(c.out, "\n\n") + "\n", nil
}

// converter collects Markdown blocks.
type converter struct {
	out      []string
	lastList string // marker kind of the previous block, if it was a list
}

func (c *converter) add(block, list string) {
	if block == "" {
		return
	}
	if list != "" && list == c.lastList {
		// Two lists in a row would merge into one; an HTML comment, which
		// Render leaves out, keeps them apart.
		c.out = append(c.out, "<!-- -->")
	}
	c.out = append(c.out, block)
	c.lastList = list
}

// blockTags start a block of their own. Other nodes at block level, such as
// text or an image directly in the body, are gathered into a paragraph.
var blockTags = map[atom.Atom]bool{
	atom.P: true, atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true,
	atom.Ul: true, atom.Ol: true, atom.Blockquote: true, atom.Pre: true, atom.Figure: true, atom.Hr: true,
	atom.Div: true, atom.Section: true, atom.Article: true, atom.Header: true, atom.Footer: true,
	atom.Iframe: true, atom.Table: true, atom.Script: true, atom.Style: true,
}

func (c *converter) blocks(nodes []*html.Node) {
	var loose []*html.Node
	flush := func() {
		c.add(paragraph(inline(loose)), "")
		loose = nil
	}
	for _, n := range nodes {
		if n.Type == html.ElementNode && blockTags[n.DataAtom] {
			flush()
			c.block(n)
			continue
		}
		loose = append(loose, n)
	}
	flush()
}

func (c *converter) block(n *html.Node) {
	switch n.DataAtom {
	case atom.P:
		c.add(paragraph(inline(children(n))), "")
	case atom.H1:
		c.add(heading("#", n), "")
	case atom.H2, atom.H3:
		c.add(heading("##", n), "")
	case atom.H4, atom.H5, atom.H6:
		c.add(heading("###", n), "")
	case atom.Ul:
		c.add(list(n, false), "-")
	case atom.Ol:
		c.add(list(n, true), "1.")
	case atom.Blockquote:
		c.add(prefixLines(paragraph(inline(children(n))), "> ", "> "), "")
	case atom.Pre:
		c.add(fence(preText(n)), "")
	case atom.Figure:
		c.add(figure(n), "")
	case atom.Hr:
		c.add("---", "")
	case atom.Iframe:
		c.add(embed(n), "")
	case atom.Script, atom.Style:
		// Dropped: not part of the story.
	default: // containers such as div and section
		c.blocks(children(n))
	}
}

func heading(marker string, n *html.Node) string {
	text := strings.TrimSpace(strings.ReplaceAll(inline(children(n)), hardBreak, " "))
	if text == "" {
		return ""
	}
	if strings.HasSuffix(text, "#") { // a closing "#" sequence would be dropped
		text = text[:len(text)-1] + `\#`
	}
	return marker + " " + text
}

func list(n *html.Node, ordered bool) string {
	var items []string
	number := 1
	if ordered {
		if start, err := strconv.Atoi(attr(n, "start")); err == nil && start >= 0 {
			number = start
		}
	}
	for _, li := range children(n) {
		if li.Type != html.ElementNode || li.DataAtom != atom.Li {
			continue
		}
		text := paragraph(inline(children(li)))
		if text == "" {
			continue
		}
		marker := "- "
		if ordered {
			marker = strconv.Itoa(number) + ". "
			number++
		}
		items = append(items, prefixLines(text, marker, strings.Repeat(" ", len(marker))))
	}
	return strings.Join(items, "\n")
}

// fence wraps code in a fence longer than any run of backticks inside it.
func fence(code string) string {
	if strings.TrimSpace(code) == "" {
		return ""
	}
	marker := strings.Repeat("`", max(3, longestRun(code, '`')+1))
	return marker + "\n" + code + "\n" + marker
}

// preText is the text of a code block. Medium separates lines with <br> and
// may mark up words inside the block, which Markdown cannot show, so markup
// is dropped.
func preText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		switch {
		case n.Type == html.TextNode:
			b.WriteString(n.Data)
		case n.Type == html.ElementNode && n.DataAtom == atom.Br:
			b.WriteByte('\n')
		default:
			for _, c := range children(n) {
				walk(c)
			}
		}
	}
	walk(n)
	code := strings.ReplaceAll(b.String(), "\r", "")
	return strings.Trim(blankLine.ReplaceAllString(code, ""), "\n")
}

// blankLine finds the space that Render puts on a blank line of code.
var blankLine = regexp.MustCompile(`(?m)^ $`)

func figure(n *html.Node) string {
	if frame := find(n, atom.Iframe); frame != nil {
		return embed(frame)
	}
	img := find(n, atom.Img)
	if img == nil || isTracker(img) {
		return ""
	}
	caption := ""
	if fc := find(n, atom.Figcaption); fc != nil {
		caption = strings.Join(strings.Fields(textOf(fc)), " ")
	}
	return image(img, caption)
}

func image(img *html.Node, caption string) string {
	src := strings.TrimSpace(attr(img, "src"))
	if src == "" {
		return ""
	}
	out := "![" + escapeText(strings.Join(strings.Fields(attr(img, "alt")), " ")) + "](" + destination(src)
	if caption != "" {
		out += ` "` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(caption) + `"`
	}
	return out + ")"
}

// embedURLPattern finds a link in the fallback text of an iframe, which is
// how Medium's feed points to gists and other media.
var embedURLPattern = regexp.MustCompile(`https?://[^\s"'<>]+`)

// embed returns the embedded page as a link on its own line. Medium wraps
// most embeds in an embed.ly URL whose url (or src) parameter names the page.
func embed(frame *html.Node) string {
	link := attr(frame, "src")
	if u, err := url.Parse(link); err == nil && link != "" {
		for _, key := range []string{"url", "src"} {
			if inner := u.Query().Get(key); strings.HasPrefix(inner, "http") {
				link = inner
				break
			}
		}
	}
	if !strings.HasPrefix(link, "http") {
		link = embedURLPattern.FindString(textOf(frame))
	}
	if link == "" {
		return ""
	}
	return "<" + link + ">"
}

// isTracker reports Medium's 1×1 view-counting image, which ends every feed item.
func isTracker(img *html.Node) bool {
	if attr(img, "width") == "1" && attr(img, "height") == "1" {
		return true
	}
	u, err := url.Parse(attr(img, "src"))
	return err == nil && strings.HasSuffix(u.Host, "medium.com") && strings.HasPrefix(u.Path, "/_/stat")
}

// hardBreak is how inline writes <br>.
const hardBreak = "\\\n"

// inline turns inline HTML into Markdown on one or more lines, joined with
// hard breaks.
func inline(nodes []*html.Node) string {
	var b strings.Builder
	for _, n := range mergeSiblings(nodes) {
		writeInline(&b, n)
	}
	return b.String()
}

func writeInline(b *strings.Builder, n *html.Node) {
	switch n.Type {
	case html.TextNode:
		b.WriteString(escapeText(collapseSpace(n.Data)))
		return
	case html.ElementNode:
	default:
		return
	}
	switch n.DataAtom {
	case atom.Br:
		b.WriteString(hardBreak)
	case atom.Strong, atom.B:
		b.WriteString(emphasis("**", inline(children(n))))
	case atom.Em, atom.I:
		b.WriteString(emphasis("*", inline(children(n))))
	case atom.Code:
		b.WriteString(codeSpan(textOf(n)))
	case atom.A:
		b.WriteString(link(n))
	case atom.Img:
		if !isTracker(n) {
			b.WriteString(image(n, ""))
		}
	case atom.Script, atom.Style, atom.Iframe:
		// Dropped inside text.
	case atom.P, atom.Div, atom.Li, atom.Ul, atom.Ol, atom.Figure, atom.Figcaption,
		atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Blockquote, atom.Pre:
		// A block inside text, which Medium does not write: keep its words
		// apart from the neighbouring text.
		b.WriteByte(' ')
		b.WriteString(inline(children(n)))
		b.WriteByte(' ')
	default: // span, u, sup and others Medium does not keep: text only
		b.WriteString(inline(children(n)))
	}
}

// mergeSiblings joins neighbouring elements of the same kind, such as
// <strong>a</strong><strong>b</strong>, which Markdown cannot write apart.
func mergeSiblings(nodes []*html.Node) []*html.Node {
	var out []*html.Node
	for _, n := range nodes {
		if len(out) > 0 && sameMark(out[len(out)-1], n) {
			prev := out[len(out)-1]
			merged := &html.Node{Type: html.ElementNode, Data: prev.Data, DataAtom: prev.DataAtom}
			for _, c := range append(children(prev), children(n)...) {
				merged.AppendChild(clone(c))
			}
			out[len(out)-1] = merged
			continue
		}
		out = append(out, n)
	}
	return out
}

func sameMark(a, b *html.Node) bool {
	if a.Type != html.ElementNode || b.Type != html.ElementNode {
		return false
	}
	kind := func(n *html.Node) atom.Atom {
		switch n.DataAtom {
		case atom.B:
			return atom.Strong
		case atom.I:
			return atom.Em
		}
		return n.DataAtom
	}
	return (kind(a) == atom.Strong || kind(a) == atom.Em) && kind(a) == kind(b)
}

func clone(n *html.Node) *html.Node {
	c := &html.Node{Type: n.Type, Data: n.Data, DataAtom: n.DataAtom, Attr: n.Attr}
	for _, child := range children(n) {
		c.AppendChild(clone(child))
	}
	return c
}

// emphasis wraps text in a delimiter. Spaces move outside, because Markdown
// does not accept "** a **"; text of spaces only stays as it is.
func emphasis(delimiter, text string) string {
	core := strings.TrimSpace(text)
	if core == "" {
		return text
	}
	lead := text[:len(text)-len(strings.TrimLeft(text, " "))]
	trail := text[len(strings.TrimRight(text, " ")):]
	return lead + delimiter + core + delimiter + trail
}

func codeSpan(code string) string {
	code = strings.ReplaceAll(code, "\n", " ")
	if code == "" {
		return ""
	}
	ticks := strings.Repeat("`", longestRun(code, '`')+1)
	if strings.HasPrefix(code, "`") || strings.HasSuffix(code, "`") || (strings.HasPrefix(code, " ") && strings.HasSuffix(code, " ") && strings.TrimSpace(code) != "") {
		return ticks + " " + code + " " + ticks
	}
	return ticks + code + ticks
}

// link writes a link. Spaces at the edges of its text move outside, as for
// emphasis, so that "<a>first </a>article" keeps its space.
func link(n *html.Node) string {
	full := inline(children(n))
	text := strings.TrimSpace(full)
	if text == "" {
		return full
	}
	lead := full[:len(full)-len(strings.TrimLeft(full, " "))]
	trail := full[len(strings.TrimRight(full, " ")):]
	href := strings.TrimSpace(attr(n, "href"))
	switch {
	case href == "" || strings.HasPrefix(strings.ToLower(href), "javascript:"):
		return full
	case text == escapeText(href) && autolinkable(href):
		return lead + "<" + href + ">" + trail
	}
	return lead + "[" + text + "](" + destination(href) + ")" + trail
}

// autolinkable reports whether <target> is read as a link, not as raw HTML.
func autolinkable(target string) bool {
	lower := strings.ToLower(target)
	return (strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "mailto:")) &&
		!strings.ContainsAny(target, " <>")
}

// destination writes a link target so that spaces and brackets cannot end it early.
func destination(target string) string {
	if strings.ContainsAny(target, " ()<>") {
		return "<" + strings.NewReplacer("<", "%3C", ">", "%3E").Replace(target) + ">"
	}
	return target
}

// paragraph tidies inline Markdown into lines that cannot start a block.
func paragraph(md string) string {
	lines := strings.Split(md, "\n")
	for i, line := range lines {
		line = strings.TrimLeft(line, " ")
		if i == len(lines)-1 {
			line = strings.TrimRight(line, " ")
		}
		lines[i] = escapeLineStart(line)
	}
	md = strings.Join(lines, "\n")
	for strings.HasSuffix(md, hardBreak) {
		md = strings.TrimRight(strings.TrimSuffix(md, hardBreak), " ")
	}
	return strings.TrimSpace(md)
}

// lineStart matches text that would begin a block if it started a line:
// headings, quotes, list markers, and setext or thematic-break lines.
var lineStart = regexp.MustCompile(`^(#|>|[-+](?:\s|$)|=+\s*$|\d{1,9}[.)](?:\s|$))`)

func escapeLineStart(line string) string {
	m := lineStart.FindStringIndex(line)
	if m == nil {
		return line
	}
	at := 0
	if c := line[0]; c >= '0' && c <= '9' { // escape the dot of "1. ", not the digit
		at = strings.IndexAny(line, ".)")
	}
	return line[:at] + `\` + line[at:]
}

// entityLike matches text that Markdown would read as a character reference.
var entityLike = regexp.MustCompile(`^&(?:#[0-9]{1,7}|#[xX][0-9a-fA-F]{1,6}|[A-Za-z][A-Za-z0-9]{1,31});`)

// escapeText backslash-escapes the characters that could start Markdown
// syntax in the middle of a line.
func escapeText(s string) string {
	var b strings.Builder
	for i, r := range s {
		switch r {
		case '\\', '`', '*', '_', '[', ']', '<', '~':
			b.WriteByte('\\')
		case '&':
			if entityLike.MatchString(s[i:]) {
				b.WriteByte('\\')
			}
		}
		b.WriteRune(r)
	}
	return b.String()
}

// collapseSpace turns runs of HTML whitespace into one space, as a browser
// shows them. A no-break space is text, not whitespace, and stays.
func collapseSpace(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		if r == ' ' || r == '\n' || r == '\t' || r == '\r' || r == '\f' {
			space = true
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(r)
	}
	if space {
		b.WriteByte(' ')
	}
	return b.String()
}

func prefixLines(text, first, rest string) string {
	if text == "" {
		return ""
	}
	return first + strings.ReplaceAll(text, "\n", "\n"+rest)
}

func longestRun(s string, c byte) int {
	longest, run := 0, 0
	for i := range len(s) {
		if s[i] == c {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	return longest
}

func children(n *html.Node) []*html.Node {
	var out []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		out = append(out, c)
	}
	return out
}

func find(n *html.Node, a atom.Atom) *html.Node {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.DataAtom == a {
			return c
		}
		if found := find(c, a); found != nil {
			return found
		}
	}
	return nil
}

func textOf(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
