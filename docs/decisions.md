# Design decisions

Status: all decisions below are proposed, pending approval of Phase 1.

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

## Dependencies

| Module | Version checked | Notes |
| --- | --- | --- |
| `github.com/modelcontextprotocol/go-sdk` | v1.9.1 | `mcp.AddTool` infers schemas from Go structs and validates input before the handler runs. |
| `github.com/mmcdole/gofeed` | v1.7.0 | Supports context, a custom HTTP client and `MaxByteSize`. Requires Go 1.26 or newer. |
