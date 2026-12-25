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
| 7 | Creating a draft never overwrites an existing one | Overwrite flag | `DraftRepository` has no `Update`, so `UpdatedAt` equals `CreatedAt` in v1. |
| 8 | No `drafts/` folder in the repository | Folder in the repository | Drafts live in `~/.mediumpilot/drafts/`; a repository folder risks committing private writing. |
| 9 | Articles hold a plain-text excerpt, not HTML | Pass feed HTML through | Feed content is untrusted and may be incomplete; text is safer and shorter. |
| 10 | Drafts are Markdown files with frontmatter whose strings are JSON-quoted | A YAML library | JSON strings are valid YAML, so titles are safe and no dependency is added. |
| 11 | Browser and clipboard support macOS only | Also Linux and Windows | Only a platform that someone can test should claim support. Adding one is an entry in a table, plus a runner if its program behaves differently. |
| 12 | The clipboard receives Markdown | Rich text | Rich text needs a Markdown renderer and more macOS-specific code. Worth adding if pasting Markdown into Medium proves inconvenient. |
| 13 | No feed cache | Cache for a few minutes | Simpler, always current, and a person's use causes little traffic. |

## Dependencies

| Module | Version | Notes |
| --- | --- | --- |
| `github.com/modelcontextprotocol/go-sdk` | v1.9.1 | `mcp.AddTool` infers schemas from Go structs and validates input before the handler runs. |
| `github.com/mmcdole/gofeed` | v1.7.0 | Supports context, a custom HTTP client and `MaxByteSize`. Requires Go 1.26 or newer. |
| `golang.org/x/net` | v0.65.0 | HTML tokenizer that turns feed content into text. gofeed already depends on it. |
