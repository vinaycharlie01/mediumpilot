//go:build feedcheck

// This check runs only on request, against a saved Medium feed:
//
//	MEDIUM_FEED=/path/to/feed.xml go test -tags feedcheck -run TestFeedRoundTrip ./internal/adapters/outbound/mediumhtml/
//
// Each item's content:encoded goes through ToMarkdown and Render, and the
// result must show the same story. The comparison ignores what a reader
// cannot see: tag spelling (b or strong), attribute order, whitespace that a
// browser collapses, and the order of nested marks.
package mediumhtml

import (
	"os"
	"strings"
	"testing"

	"github.com/mmcdole/gofeed"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

func TestFeedRoundTrip(t *testing.T) {
	file, err := os.Open(os.Getenv("MEDIUM_FEED"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	feed, err := gofeed.NewParser().Parse(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range feed.Items {
		t.Run(item.Title, func(t *testing.T) {
			markdown, err := ToMarkdown(item.Content)
			if err != nil {
				t.Fatal(err)
			}
			rendered, err := Render(markdown)
			if err != nil {
				t.Fatal(err)
			}
			want, got := story(t, item.Content), story(t, rendered)
			for i := range max(len(want), len(got)) {
				var w, g string
				if i < len(want) {
					w = want[i]
				}
				if i < len(got) {
					g = got[i]
				}
				if w != g {
					t.Errorf("block %d differs\nfeed:     %q\nrendered: %q", i, w, g)
					return
				}
			}
			t.Logf("%d blocks identical, %d bytes of Markdown", len(want), len(markdown))
		})
	}
}

// story lists the blocks of a story as a reader sees them.
func story(t *testing.T, source string) []string {
	t.Helper()
	body := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(source), body)
	if err != nil {
		t.Fatal(err)
	}
	var blocks []string
	var walk func(*html.Node, string)
	walk = func(n *html.Node, list string) {
		if n.Type != html.ElementNode {
			return
		}
		add := func(kind, text string) {
			if text != "" {
				blocks = append(blocks, kind+": "+text)
			}
		}
		switch n.DataAtom {
		case atom.P:
			if a := onlyLink(n); a != "" {
				add("link", a)
				return
			}
			add("p", runs(n))
		case atom.H1:
			add("h1", runs(n))
		case atom.H2, atom.H3:
			add("h3", runs(n))
		case atom.H4, atom.H5, atom.H6:
			add("h4", runs(n))
		case atom.Li:
			add("li "+list, runs(n))
		case atom.Blockquote:
			add("quote", runs(n))
		case atom.Pre:
			add("pre", preText(n))
		case atom.Hr:
			blocks = append(blocks, "hr")
		case atom.Figure:
			if frame := find(n, atom.Iframe); frame != nil {
				add("link", strings.Trim(embed(frame), "<>"))
				return
			}
			if img := find(n, atom.Img); img != nil && !isTracker(img) {
				caption := ""
				if fc := find(n, atom.Figcaption); fc != nil {
					caption = strings.Join(strings.Fields(textOf(fc)), " ")
				}
				add("figure", attr(img, "src")+" alt="+strings.Join(strings.Fields(attr(img, "alt")), " ")+" caption="+caption)
			}
		case atom.Ul, atom.Ol:
			for _, c := range children(n) {
				walk(c, n.Data)
			}
		default:
			for _, c := range children(n) {
				walk(c, list)
			}
		}
	}
	for _, n := range nodes {
		walk(n, "")
	}
	return blocks
}

// onlyLink returns the target of a paragraph that is nothing but a link to
// itself, which is how an embed comes back from Markdown.
func onlyLink(p *html.Node) string {
	var a *html.Node
	for _, c := range children(p) {
		switch {
		case c.Type == html.TextNode && strings.TrimSpace(c.Data) == "":
		case c.Type == html.ElementNode && c.DataAtom == atom.A && a == nil:
			a = c
		default:
			return ""
		}
	}
	if a == nil || strings.TrimSpace(textOf(a)) != attr(a, "href") {
		return ""
	}
	return attr(a, "href")
}

// runs writes text with its marks, as [bi]text for bold and italic, so that
// two blocks compare equal when they look the same.
func runs(block *html.Node) string {
	type run struct{ marks, text string }
	var out []run
	var walk func(*html.Node, string)
	walk = func(n *html.Node, marks string) {
		switch {
		case n.Type == html.TextNode:
			text := collapseSpace(n.Data)
			if strings.TrimSpace(text) == "" {
				marks = "" // marks on spaces do not show
			}
			if len(out) > 0 && out[len(out)-1].marks == marks {
				out[len(out)-1].text += text
				return
			}
			out = append(out, run{marks, text})
		case n.Type != html.ElementNode:
		case n.DataAtom == atom.Br:
			out = append(out, run{"", "⏎"})
		case n.DataAtom == atom.Img:
			if !isTracker(n) {
				out = append(out, run{"", "[img " + attr(n, "src") + "]"})
			}
		case n.DataAtom == atom.Script || n.DataAtom == atom.Style:
		default:
			add := map[atom.Atom]string{atom.Strong: "b", atom.B: "b", atom.Em: "i", atom.I: "i", atom.Code: "c"}[n.DataAtom]
			if n.DataAtom == atom.A {
				add = "a(" + attr(n, "href") + ")"
			}
			next := marks
			if add != "" && !strings.Contains(marks, add) {
				next = sortMarks(marks + add + ";")
			}
			for _, c := range children(n) {
				walk(c, next)
			}
		}
	}
	walk(block, "")
	var b strings.Builder
	for _, r := range out {
		lead, core, trail := splitSpace(r.text)
		b.WriteString(lead)
		if r.marks != "" && core != "" {
			b.WriteString("[" + r.marks + "]" + core + "[/]")
		} else {
			b.WriteString(core)
		}
		b.WriteString(trail)
	}
	text := strings.Join(strings.Fields(strings.ReplaceAll(b.String(), "⏎", " ⏎ ")), " ")
	return strings.Trim(text, " ⏎")
}

func sortMarks(marks string) string {
	parts := strings.Split(strings.TrimSuffix(marks, ";"), ";")
	for i := range parts {
		for j := i + 1; j < len(parts); j++ {
			if parts[j] < parts[i] {
				parts[i], parts[j] = parts[j], parts[i]
			}
		}
	}
	return strings.Join(parts, ";") + ";"
}

func splitSpace(s string) (lead, core, trail string) {
	core = strings.TrimSpace(s)
	if core == "" {
		return s, "", ""
	}
	start := strings.Index(s, core)
	return s[:start], core, s[start+len(core):]
}
