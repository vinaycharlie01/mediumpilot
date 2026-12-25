package mediumhtml

import (
	"os"
	"strings"
	"testing"
)

func TestToMarkdown(t *testing.T) {
	tests := []struct {
		name, html, want string
	}{
		{"headings", "<h1>T</h1><h2>A</h2><h3>B</h3><h4>C</h4><h6>D</h6>", "# T\n\n## A\n\n## B\n\n### C\n\n### D"},
		{"marks", `<p><strong>b</strong> <em>i</em> <b>b2</b> <i>i2</i> <code>c</code> <a href="https://x.dev">l</a></p>`, "**b** *i* **b2** *i2* `c` [l](https://x.dev)"},
		{"nested marks", "<p><strong><em>both</em></strong></p>", "***both***"},
		{"spaces move outside marks", "<p>a<strong> b </strong>c<em> </em>d</p>", "a **b** c d"},
		{"neighbouring marks merge", "<p><strong>a</strong><strong>b</strong></p>", "**ab**"},
		{"autolink", `<p><a href="https://x.dev">https://x.dev</a></p>`, "<https://x.dev>"},
		{"relative link is not an autolink", `<p><a href="#top">#top</a></p>`, "[#top](#top)"},
		// Seen in a real feed: the space sat inside the link.
		{"spaces move outside links", `<p>the <a href="https://x.dev">first </a>article</p>`, "the [first](https://x.dev) article"},
		{"javascript link dropped", `<p><a href="javascript:alert(1)">x</a></p>`, "x"},
		{"link target with spaces", `<p><a href="https://x.dev/a b">x</a></p>`, "[x](<https://x.dev/a b>)"},
		{"breaks", "<p>one<br>two<br><br>three<br></p>", "one\\\ntwo\\\n\\\nthree"},
		{"lists", "<ul><li>a</li><li>b<br>c</li></ul><ol><li>x</li><li>y</li></ol>", "- a\n- b\\\n  c\n\n1. x\n2. y"},
		{"lists of one kind stay apart", "<ul><li>a</li></ul><ul><li>b</li></ul>", "- a\n\n<!-- -->\n\n- b"},
		{"ordered start", `<ol start="4"><li>x</li></ol>`, "4. x"},
		{"empty items dropped", "<ul><li></li><li>a</li><li> </li></ul>", "- a"},
		{"quote", "<blockquote>a<br>b</blockquote>", "> a\\\n> b"},
		{"code block", "<pre>if a &lt; b {<br>    <strong>x</strong>()<br>}</pre>", "```\nif a < b {\n    x()\n}\n```"},
		{"code with backticks", "<pre>```<br>x</pre><p><code>a`b</code></p>", "````\n```\nx\n````\n\n``a`b``"},
		{"figure with caption", `<figure><img alt="A *b*" src="https://x.dev/a.png" /><figcaption>The "c" one</figcaption></figure>`, `![A \*b\*](https://x.dev/a.png "The \"c\" one")`},
		{"youtube embed", `<figure><iframe src="https://cdn.embedly.com/widgets/media.html?src=https%3A%2F%2Fwww.youtube.com%2Fembed%2Fabc&url=https%3A%2F%2Fwww.youtube.com%2Fwatch%3Fv%3Dabc&type=text%2Fhtml"></iframe></figure>`, "<https://www.youtube.com/watch?v=abc>"},
		{"gist embed", `<iframe src="" width="0" height="0"><a href="https://medium.com/media/123/href">https://medium.com/media/123/href</a></iframe>`, "<https://medium.com/media/123/href>"},
		{"tracking pixel dropped", `<p>a</p><img src="https://medium.com/_/stat?event=post.clientViewed&referrerSource=full_rss&postId=1" width="1" height="1" alt="">`, "a"},
		{"separator", "<p>a</p><hr><p>b</p>", "a\n\n---\n\nb"},
		{"scripts and styles dropped", "<script>alert(1)</script><style>p{}</style><p>ok<script>x</script></p>", "ok"},
		{"unknown markup keeps its text", "<div><p>a <span>b</span> <u>c</u></p></div>", "a b c"},
		{"text that looks like markdown", "<p>*a* _b_ [c] `d` &lt;e&gt; &amp;amp; ~f~ \\</p>", "\\*a\\* \\_b\\_ \\[c\\] \\`d\\` \\<e> \\&amp; \\~f\\~ \\\\"},
		{"line starts that look like blocks", "<p># a<br>- b<br>+ c<br>1. d<br>2) e<br>&gt; f<br>==</p>", "\\# a\\\n\\- b\\\n\\+ c\\\n1\\. d\\\n2\\) e\\\n\\> f\\\n\\=="},
		{"heading ending in hash", "<h3>C#</h3>", "## C\\#"},
		{"no-break space kept", "<p>a\u00a0b</p>", "a\u00a0b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ToMarkdown(tt.html)
			if err != nil {
				t.Fatal(err)
			}
			if want := tt.want + "\n"; got != want {
				t.Errorf("ToMarkdown(%q)\n got %q\nwant %q", tt.html, got, want)
			}
		})
	}
}

func TestToMarkdownEmpty(t *testing.T) {
	for _, source := range []string{"", "   ", `<img src="https://medium.com/_/stat?x" width="1" height="1">`, "<p> </p><script>x</script>"} {
		if got, err := ToMarkdown(source); err != nil || got != "" {
			t.Errorf("ToMarkdown(%q) = %q, %v", source, got, err)
		}
	}
}

// TestRoundTrip converts Medium HTML to Markdown and back. Every element of
// the fixture is written the way Medium writes it, so the result must be the
// same HTML, byte for byte.
func TestRoundTrip(t *testing.T) {
	raw, err := os.ReadFile("testdata/medium_story.html")
	if err != nil {
		t.Fatal(err)
	}
	story := strings.TrimSpace(string(raw))
	markdown, err := ToMarkdown(story)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Render(markdown)
	if err != nil {
		t.Fatal(err)
	}
	if want := CharsetTag + story; got != want {
		t.Errorf("round trip changed the story\nmarkdown:\n%s\n got %q\nwant %q", markdown, got, want)
	}
}

// TestMarkdownRoundTrip goes the other way: Markdown that MediumPilot writes,
// rendered and imported again, must render to the same HTML.
func TestMarkdownRoundTrip(t *testing.T) {
	for _, markdown := range []string{
		"# Title\n\n*Subtitle*\n\n## Part\n\nText with **bold**, *em* and `code`.\n\n- a\n- b\n\n1. x\n2. y\n\n```go\nx := 1\n```\n",
		"![A cat](https://x.dev/cat.png \"My cat\")\n\n> Quote\n\n---\n\n<https://www.youtube.com/watch?v=abc>\n",
		"Odd text: 2 * 3 = 6, snake_case, a < b, [x], C#, 50% & more.\n",
	} {
		first, err := Render(markdown)
		if err != nil {
			t.Fatal(err)
		}
		imported, err := ToMarkdown(strings.TrimPrefix(first, CharsetTag))
		if err != nil {
			t.Fatal(err)
		}
		second, err := Render(imported)
		if err != nil {
			t.Fatal(err)
		}
		if first != second {
			t.Errorf("markdown %q\nimported as %q\n first %q\nsecond %q", markdown, imported, first, second)
		}
	}
}
