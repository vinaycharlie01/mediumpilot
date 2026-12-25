# Design decisions

Each row is a decision the code follows, with the main alternative.

| # | Decision | Alternative | Why |
| --- | --- | --- | --- |
| 1 | Hexagonal Architecture | Flat package, layered | Four external systems, and more adapters are planned. The cost is more packages. |
| 2 | No Medium API; RSS is read-only and publishing is manual | Medium API | The project does not rely on API access, and RSS cannot publish. |
| 3 | One feed, set in configuration | Feed as a tool argument | `ArticleRepository` has no feed parameter, and tool calls cannot trigger arbitrary fetches. |
| 4 | Search matching is a domain rule, `Article.Matches(query)` | Matching inside the RSS adapter | Keeps the port unchanged without putting business rules in an adapter. |
| 5 | JSON configuration file, overridden by environment variables | YAML | The standard library reads JSON, so no extra dependency. |
| 6 | Time and ID generation are injected functions | New ports | An interface adds nothing here. |
| 7 | Creating a draft never overwrites an existing one; changing one is a separate tool, and deleting moves the file to `.trash/` | Overwrite flag on create; deleting the file | An explicit `medium_update_draft` keeps accidental overwrites impossible. Updates replace the file atomically (temporary file and rename). Deleted drafts are private writing, so they stay recoverable by hand. |
| 8 | No `drafts/` folder in the repository | Folder in the repository | Drafts live in `~/.mediumpilot/drafts/`; a repository folder risks committing private writing. |
| 9 | Articles hold a plain-text excerpt and, when the feed carries it, the whole story as Markdown; never feed HTML | Pass feed HTML through | Feed content is untrusted. Converting it keeps only Medium's own markup, drops scripts and the tracking image, and gives text a draft can hold. |
| 10 | Drafts are Markdown files with frontmatter whose strings are JSON-quoted | A YAML library | JSON strings are valid YAML, so titles are safe and no dependency is added. |
| 11 | Browser and clipboard support macOS only | Also Linux and Windows | Only a platform that someone can test should claim support. Adding one is an entry in a table, plus a runner if its program behaves differently. |
| 12 | The clipboard receives HTML rendered from the Markdown, plus the Markdown as plain text | Markdown only | Medium's editor shows pasted Markdown syntax literally. goldmark renders the HTML; `osascript` writes both formats to the macOS pasteboard, reading the content from standard input. |
| 13 | No feed cache | Cache for a few minutes | Simpler, always current, and a person's use causes little traffic. |
| 14 | One codec, `mediumhtml`, defines Medium's format in both directions, taken from the HTML Medium publishes in `content:encoded` | goldmark's HTML renderer for export and an HTML-to-Markdown library for import | Medium keeps a small subset of HTML and turns whitespace between tags into empty blocks. A single pair of functions, tested to round-trip byte for byte, keeps export and import in step. goldmark parses Markdown (CommonMark plus tables); `x/net/html` parses HTML as browsers do. A build-tagged test checks real feeds. |
| 15 | Drafts carry up to 5 tags of at most 25 characters, stored in the frontmatter | Tags in the text | Medium sets tags in its publish dialog, not in the story, and accepts at most five. |
| 16 | Each draft has a folder with `draft.md` and its images; older `<id>.md` files keep working and move into a folder with their first image | One flat folder for everything | A picture belongs to one draft, keeps the name used in the text, and is deleted and restored with it. |
| 17 | MediumPilot draws the PNG itself from the Excalidraw elements | Excalidraw's exporter through Node or a browser | The Excalidraw connector returns no image file. A Go renderer keeps the single binary, works offline and needs no other program. It follows Excalidraw's style but not every pixel. |
| 18 | A diagram is a `<<name.excalidraw.png>>` marker that stays visible in the pasted text | A Markdown image with a local path | Medium loads pasted images only from public URLs, so a local path would silently lose the picture. The marker shows where it goes. |
| 19 | A blank line in a code block is copied with one space | Two line breaks in a row | Pasting code with blank lines split it into several blocks. A normal space, unlike a no-break space, does not break code that a reader copies. Import removes it again. |

## Dependencies

| Module | Version | Notes |
| --- | --- | --- |
| `github.com/modelcontextprotocol/go-sdk` | v1.9.1 | `mcp.AddTool` infers schemas from Go structs and validates input before the handler runs. |
| `github.com/mmcdole/gofeed` | v1.7.0 | Supports context, a custom HTTP client and `MaxByteSize`. Requires Go 1.26 or newer. |
| `golang.org/x/net` | v0.65.0 | HTML5 parser and tokenizer for feed content. gofeed already depends on it. |
| `github.com/yuin/goldmark` | v1.7.13 | CommonMark-compliant Markdown parser with GitHub tables; no dependencies of its own. |
| `golang.org/x/image` | v0.49.0 | Rasterizer, font reader and the Go fonts, for diagrams. |

The repository also contains the Excalifont font (`internal/adapters/outbound/excalidraw/font/`), under the SIL Open Font License 1.1 in the same folder.
