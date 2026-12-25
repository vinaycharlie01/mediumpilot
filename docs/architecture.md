# MediumPilot architecture

MediumPilot is a local-first MCP server that lets Claude Desktop read a Medium RSS feed, manage local Markdown drafts, and hand a draft over for manual publishing.

It never calls a Medium API. It touches Medium in two ways only: reading a public RSS feed, and opening `https://medium.com/new-story` in the user's browser. The user reviews and publishes by hand, and MediumPilot never reports an article as published.

## Hexagonal Architecture

The core defines interfaces (ports) for what it needs. Adapters plug into them.

| Term | In MediumPilot |
| --- | --- |
| Core | `domain` and `application` |
| Port | `ArticleRepository`, `DraftRepository`, `Browser`, `Clipboard` |
| Outbound adapter | Medium RSS, filesystem, browser, clipboard |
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
        ex["excalidraw"]
        br["browser"]
        cb["clipboard"]
    end
    mcp --> services
    mcp --> domain
    rss --> domain
    fs --> domain
    ex --> domain
    br --> domain
    cb --> domain
    main --> config
    main --> mcp
    main --> services
    main --> rss
    main --> fs
    main --> ex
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
| `domain` | Entities, validation, search matching, sentinel errors | Standard library, no I/O |
| `application/ports` | Interfaces the core needs | `domain` |
| `application/services` | Use cases | `domain`, `ports` |
| `adapters/inbound/mcp` | Schemas, thin handlers, error translation | `services`, `domain`, MCP SDK |
| `adapters/outbound/medium` | Fetch and parse RSS | `domain`, `mediumhtml`, gofeed, `x/net/html` |
| `adapters/outbound/mediumhtml` | Convert Markdown to Medium's HTML and back; no I/O | goldmark, `x/net/html` |
| `adapters/outbound/filesystem` | A folder per draft with Markdown, frontmatter and images; atomic writes | `domain`, standard library |
| `adapters/outbound/excalidraw` | Draw Excalidraw elements as PNG; no I/O | `domain`, `x/image` |
| `adapters/outbound/browser` | Open allowed URLs | `domain`, standard library |
| `adapters/outbound/clipboard` | Copy drafts as rich text | `domain`, `mediumhtml`, standard library |
| `config` | Load and validate settings | Standard library |
| `cmd/mediumpilot` | Wiring, logging, shutdown | Everything |

Tests sit beside the code they cover. RSS fixtures live in `adapters/outbound/medium/testdata/`, so no test needs a live feed. `internal/architecture_test.go` enforces this table: it fails when a package imports something that is not listed for it.

## Why each port exists

| Port | External system it hides | What a second implementation could be |
| --- | --- | --- |
| `ArticleRepository` | The network and the feed format | Another feed, or a cache in front of the RSS one |
| `DraftRepository` | The disk and the file format | SQLite or a Git repository |
| `ImageRepository` | Where a draft's images are kept; the filesystem adapter implements it together with `DraftRepository` | Object storage |
| `DiagramRenderer` | Drawing, fonts and the PNG format | Excalidraw's own exporter in a browser |
| `Browser` | Platform-specific launchers | Linux or Windows support |
| `Clipboard` | Platform-specific programs | Other platforms |

Each one is also what lets the services be tested without a network, disk or desktop. The clock and the ID suffix are plain functions, because an interface would add nothing.

## Security

| Risk | Protection |
| --- | --- |
| Path traversal and unsafe filenames | Draft IDs allow only `a-z`, `0-9` and hyphens, and all file access goes through `os.Root`, which also refuses symbolic links that lead outside. |
| Overwriting drafts | A new draft is a finished temporary folder that is renamed into place, which fails if the name holds a draft. |
| Oversized or hostile diagrams | JSON size, elements, points, text and coordinates are limited, the picture is at most 4,000 pixels a side, and drawing stops after 20 seconds. |
| Reading by other users | New directories have mode `0700` and files `0600`. |
| Arbitrary URLs | No tool accepts a URL. The browser adapter allows only `https://medium.com`. The feed comes from configuration, must be https, and may redirect only to https. Every connection, redirects included, must reach a public IP address, checked after DNS resolution, so neither a redirect nor a DNS answer can turn the fetch towards this machine or its local network (SSRF). |
| Command injection | Programs are absolute paths fixed in the code, run without a shell. Draft text travels on standard input. |
| Oversized or malformed feeds | Responses are limited to 10 MiB and to the configured time. An unusable item is skipped. |
| Untrusted article content | Markup and scripts are removed, and the server tells the client to treat article text as data. Prompt injection through plain text remains possible, so keep an eye on what Claude does after reading articles. |
| Leaking details to the client | The MCP SDK sends a handler's error text to the client, so the MCP adapter replaces every error with a known safe message. |
| Private text in logs | Logs hold ids, sizes, durations and errors, never article or draft text. They go to stderr, because stdout carries the MCP protocol. |

## Adding a storage adapter

1. Create a package under `internal/adapters/outbound/`, for example `sqlite`.
2. Implement `ports.DraftRepository` and `ports.ImageRepository` as they are documented, including the `domain` errors they return.
3. Construct it in `cmd/mediumpilot/main.go` in place of `filesystem.NewDraftRepository`.
4. Add the package and its imports to `internal/architecture_test.go`.

No service or MCP tool changes.

## Adding an inbound adapter

1. Create a package under `internal/adapters/inbound/`, for example `cli`.
2. Take the services as constructor arguments, translate input into service calls, and translate errors as `mcp/errors.go` does.
3. Start it from `main.go`, or from a second program under `cmd/`.
4. Add the package and its imports to `internal/architecture_test.go`.

## Known limitations

The README lists the limits that follow from RSS and manual publishing. Two notes for developers:

- Every article tool call fetches the feed again. If that turns out to be too much traffic, a cache can wrap `ArticleRepository`.
- Listing drafts reads every draft file, which is fine for hundreds of drafts and not meant for many thousands.
