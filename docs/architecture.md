# MediumPilot architecture

Status: Phase 1 design. No Go code exists yet; this document describes what the later phases will build.

MediumPilot is a local-first MCP server that lets Claude Desktop read a Medium RSS feed, manage local Markdown drafts, and hand a draft over for manual publishing.

It never calls a Medium API. It touches Medium in two ways only: reading a public RSS feed, and opening `https://medium.com/new-story` in the user's browser. The user reviews and publishes by hand, and MediumPilot never reports an article as published.

## Hexagonal Architecture

The core defines interfaces (ports) for what it needs. Adapters plug into them.

| Term | In MediumPilot |
| --- | --- |
| Core | `domain` and `application` |
| Port | `ArticleRepository`, `DraftRepository`, `Browser`, `Clipboard` |
| Outbound adapter | RSS, filesystem, browser, clipboard |
| Inbound adapter | MCP server |
| Composition root | `cmd/mediumpilot/main.go` |

## Dependency direction

Source code dependencies point inward. Arrows mean "imports".

```mermaid
flowchart LR
    main["cmd/mediumpilot<br/>(composition root)"]
    config["config"]
    subgraph IN["Inbound adapter"]
        mcp["mcp"]
    end
    subgraph CORE["Application core"]
        services["services"] --> ports["ports"]
        ports --> domain["domain"]
        services --> domain
    end
    subgraph OUT["Outbound adapters"]
        rss["medium (RSS)"]
        fs["filesystem"]
        br["browser"]
        cb["clipboard"]
    end
    mcp --> services
    mcp --> domain
    rss --> domain
    fs --> domain
    main --> config
    main --> mcp
    main --> services
    main --> rss
    main --> fs
    main --> br
    main --> cb
```

Outbound adapters do not import `ports`: Go interfaces are satisfied implicitly, and the compiler checks the match where `main.go` passes an adapter to a service constructor.

At runtime, calls flow outward through the ports:

```mermaid
sequenceDiagram
    participant C as Claude Desktop
    participant M as MCP adapter
    participant S as DraftService
    participant P as DraftRepository (port)
    participant F as Filesystem adapter
    C->>M: medium_create_draft (JSON over stdio)
    M->>S: CreateDraft(ctx, title, content)
    S->>S: build and validate domain.Draft
    S->>P: Create(ctx, draft)
    P->>F: dispatched to the implementation
    F-->>S: nil or domain error
    S-->>M: draft or error
    M-->>C: structured result or safe message
```

## Packages

All paths except the composition root are under `internal/`.

| Package | Responsibility | May import |
| --- | --- | --- |
| `domain` | Entities, validation, sentinel errors | Standard library, no I/O |
| `application/ports` | Interfaces the core needs | `domain` |
| `application/services` | Use cases | `domain`, `ports` |
| `adapters/inbound/mcp` | Schemas, thin handlers, error translation | `services`, `domain`, MCP SDK |
| `adapters/outbound/medium` | Fetch and parse RSS | `domain`, gofeed |
| `adapters/outbound/filesystem` | Markdown files, frontmatter, atomic writes | `domain`, standard library |
| `adapters/outbound/browser` | Open allowed URLs | Standard library |
| `adapters/outbound/clipboard` | Copy text | Standard library |
| `config` | Load and validate settings | Standard library |
| `cmd/mediumpilot` | Wiring, logging, shutdown | Everything |

Tests sit beside the code they cover. RSS fixtures live in `adapters/outbound/medium/testdata/`, so no test needs a live feed. Phase 3 adds a test that fails if the core imports an adapter, the MCP SDK or gofeed.

## Rules at the boundaries

- **Errors:** the MCP SDK sends a handler's error text to the client, so the MCP adapter translates errors to safe messages first. A raw wrapped error could expose filesystem paths.
- **Logs:** logs go to stderr. Stdout carries the MCP protocol.
- **URLs:** the feed comes from configuration, never from a tool argument, so a tool call cannot make the server fetch an arbitrary URL.
- **Commands:** browser and clipboard commands are fixed. User-controlled text is never used to build a command.

## Known limitations

These describe Medium's behaviour from general knowledge and still need checking against the live site:

- The feed holds roughly the 10 latest posts, and search covers only what the feed returns.
- Feed content may be partial, especially for member-only posts.
- Medium's editor may show pasted Markdown literally instead of formatting it. Phase 7 revisits this.
