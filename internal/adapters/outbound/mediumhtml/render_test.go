package mediumhtml

import "testing"

func TestRender(t *testing.T) {
	tests := []struct {
		name, markdown, want string
	}{
		{"title then headings", "# Title\n\n# Part\n\n## Section\n\n### Sub\n\n#### Deeper", "<h1>Title</h1><h3>Part</h3><h3>Section</h3><h4>Sub</h4><h4>Deeper</h4>"},
		{"level-1 heading not first", "Intro\n\n# Part", "<p>Intro</p><h3>Part</h3>"},
		{"inline marks", "**b** *i* `c` [l](https://x.dev)", `<p><strong>b</strong> <em>i</em> <code>c</code> <a href="https://x.dev">l</a></p>`},
		{"autolink", "<https://x.dev/a>", `<p><a href="https://x.dev/a">https://x.dev/a</a></p>`},
		{"bare url stays text", "see https://x.dev", "<p>see https://x.dev</p>"},
		{"soft break is a space", "one\ntwo", "<p>one two</p>"},
		{"hard break kept", "one  \ntwo\\\nthree", "<p>one<br>two<br>three</p>"},
		// The bug Medium showed: a loose list pasted as blank bullets.
		{"loose list has no blank items", "- **A**\n  *why* x\n\n- **B**", "<ul><li><strong>A</strong> <em>why</em> x</li><li><strong>B</strong></li></ul>"},
		{"item paragraphs join with breaks", "- one\n\n  two", "<ul><li>one<br>two</li></ul>"},
		{"nested list is flattened", "- a\n  - b\n    - c\n- d", "<ul><li>a</li><li>b</li><li>c</li><li>d</li></ul>"},
		{"empty item dropped", "- a\n-\n- b", "<ul><li>a</li><li>b</li></ul>"},
		{"ordered list keeps numbers across a split", "3. a\n\n   ```\n   x\n   ```\n4. b", `<ol start="3"><li>a</li></ol><pre>x</pre><ol start="4"><li>b</li></ol>`},
		{"comment keeps lists apart", "- a\n\n<!-- -->\n\n- b", "<ul><li>a</li></ul><ul><li>b</li></ul>"},
		{"code block", "```go\nfunc f() {\n\treturn a < b\n}\n```", "<pre>func f() {<br>    return a &lt; b<br>}</pre>"},
		{"blank code lines keep one block", "```\na\n\n\nb\n```", "<pre>a<br> <br> <br>b</pre>"},
		{"diagram marker stays text", "<<flow.excalidraw.png>>", "<p>&lt;&lt;flow.excalidraw.png&gt;&gt;</p>"},
		{"table becomes paragraphs", "| Day | Topic |\n| - | - |\n| 1 | Arrays |\n|  | Strings |", "<p><strong>Day:</strong> 1<br><strong>Topic:</strong> Arrays</p><p><strong>Topic:</strong> Strings</p>"},
		{"quote per paragraph", "> one\n>\n> two", "<blockquote>one</blockquote><blockquote>two</blockquote>"},
		{"image is a figure", "![alt](https://x.dev/a.png)", `<figure><img src="https://x.dev/a.png" alt="alt"></figure>`},
		{"image title is the caption", `![a \[b\] &amp; c](https://x.dev/a.png "A \"big\" one")`, `<figure><img src="https://x.dev/a.png" alt="a [b] &amp; c"><figcaption>A &#34;big&#34; one</figcaption></figure>`},
		{"image url escaped", "![x](<https://x.dev/a b.png>)", `<figure><img src="https://x.dev/a%20b.png" alt="x"></figure>`},
		{"dangerous image url dropped", "![x](javascript:alert(1))", `<figure><img src="" alt="x"></figure>`},
		{"strikethrough stays plain", "~~old~~ new", "<p>old new</p>"},
		{"separator", "a\n\n---\n\nb", "<p>a</p><hr><p>b</p>"},
		{"raw html dropped", "<script>alert(1)</script>\n\nok <b>x</b>", "<p>ok x</p>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Render(tt.markdown)
			if err != nil {
				t.Fatal(err)
			}
			if want := CharsetTag + tt.want; got != want {
				t.Errorf("Render(%q)\n got %q\nwant %q", tt.markdown, got, want)
			}
		})
	}
}
