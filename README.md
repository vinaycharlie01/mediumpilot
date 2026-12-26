# MediumPilot

MediumPilot is a local MCP server that lets Claude Desktop read a Medium RSS feed, keep Markdown drafts on your computer, and hand a draft over for you to publish.

It never calls a Medium API. It reads one public RSS feed and can open Medium's editor in your browser. **It cannot publish: you review and publish every story yourself on Medium.**

## Tools

| Tool | What it does |
| --- | --- |
| `medium_get_articles` | Lists recent articles from the configured feed |
| `medium_get_article` | Returns one article with its tags and, when the feed carries it, the whole story as Markdown |
| `medium_search_articles` | Searches the articles in the feed, including their tags |
| `medium_create_draft` | Saves a new Markdown draft, optionally with up to 5 tags |
| `medium_import_article` | Saves a published article of the feed as a new draft, with its tags |
| `medium_list_drafts` | Lists saved drafts |
| `medium_read_draft` | Reads one draft |
| `medium_update_draft` | Changes the title, body or tags of a draft |
| `medium_delete_draft` | Deletes a draft by moving it to `~/.mediumpilot/drafts/.trash/` |
| `medium_save_diagram` | Draws an Excalidraw diagram as a PNG in the draft's folder |
| `medium_prepare_publish` | Returns the final Markdown, the remaining steps and any diagram still missing |
| `medium_copy_draft` | Copies the prepared draft to the clipboard |
| `medium_open_editor` | Opens `https://medium.com/new-story` in your browser |

The clipboard and browser tools work on macOS only. On other systems they return a clear error, and the other eleven tools still work.

### Diagrams

A draft marks the place of a diagram with a line such as `<<request-flow.excalidraw.png>>`. Claude designs the diagram, with the Excalidraw connector if you have added it, and `medium_save_diagram` turns the same elements into a PNG next to the draft:

```text
~/.mediumpilot/drafts/20260102-my-post-x1y2z3/
├── draft.md
└── request-flow.excalidraw.png
```

![A diagram drawn by medium_save_diagram](docs/images/sample.excalidraw.png)

Images are about 2,000 pixels wide in Excalidraw's hand-drawn style. MediumPilot draws them itself, so this needs no browser, Node or internet access. It supports shapes, lines, arrows, freehand drawing and text. Embedded pictures are left out, and emoji appear as boxes; the tool reports both.

The connector is optional and is added in Claude, not in MediumPilot: look for **Excalidraw** in Claude's connector list. MediumPilot never contacts it.

Medium cannot take a picture from your computer through pasted text. After pasting the draft, open its folder, drag each image to its `<<…>>` line, and delete the line. In Finder, press Cmd+Shift+G and enter `~/.mediumpilot/drafts`.

### Medium's format

`medium_copy_draft` copies the draft as formatted text in the HTML that Medium itself uses in its RSS feeds, with the Markdown as a plain-text fallback. Pasted into the story body, it keeps:

| Markdown | On Medium |
| --- | --- |
| `# Title` (first line) | Story title |
| `##` / `###` and deeper | Large heading / small heading |
| `**bold**`, `*italic*`, `` `code` ``, `[link](url)`, `<url>` | The same marks |
| `- item`, `1. item` | Bulleted and numbered lists (flat: nested items move up a level) |
| `> quote` | Quote |
| ```` ``` ```` fenced code | Code block; a blank line inside holds one space, so that Medium does not split the block |
| `<<name.excalidraw.png>>` | Stays as text, for you to replace with the image |
| `![alt](url "caption")` alone on a line | Image with caption (the image must be at a public `https` URL) |
| `---` | Section separator |
| A table | One paragraph of "Header: value" lines per row (Medium has no tables) |

Tags are not part of the text: enter them in Medium's publish dialog, where `medium_prepare_publish` lists them. To embed a video or gist, put its link alone on a line, then in the Medium editor click at the end of the link and press Enter.

## Build

You need Go 1.26 or newer.

```sh
git clone https://github.com/vinaycharlie01/mediumpilot.git
cd mediumpilot
go build -o bin/mediumpilot ./cmd/mediumpilot
./bin/mediumpilot -version   # prints: dev
```

## Set up Claude Desktop on macOS

1. Open Claude Desktop's settings, go to **Developer** and choose **Edit Config**. The file is `~/Library/Application Support/Claude/claude_desktop_config.json`.
2. Add the server, with the absolute path of your binary and your Medium username:

   ```json
   {
     "mcpServers": {
       "mediumpilot": {
         "command": "/absolute/path/to/mediumpilot/bin/mediumpilot",
         "env": {
           "MEDIUMPILOT_USERNAME": "your-medium-username"
         }
       }
     }
   }
   ```

3. Quit Claude Desktop completely with Cmd+Q and open it again.
4. Check that `mediumpilot` and its thirteen tools appear in the list of connected tools.

Then try these in a chat:

1. "Show my latest Medium articles."
2. "Create a Medium draft titled *Hello* with a short introduction."
3. "Prepare that draft for publishing and copy it to my clipboard."
4. "Open the Medium editor."
5. Paste the draft, check the formatting, and publish it yourself.

Medium login is not handled by MediumPilot. The browser uses the session you already have.

## Configuration

Settings come from `~/.mediumpilot/config.json`, or the file named by `MEDIUMPILOT_CONFIG`. Environment variables override the file.

| Environment variable | JSON key | Meaning | Default |
| --- | --- | --- | --- |
| `MEDIUMPILOT_USERNAME` | `username` | Feed of a user profile | none |
| `MEDIUMPILOT_PUBLICATION` | `publication` | Feed of a publication on medium.com | none |
| `MEDIUMPILOT_TOPIC` | `topic` | Feed of a topic, such as `golang` | none |
| `MEDIUMPILOT_FEED_URL` | `feed_url` | Complete https feed URL, for a publication on its own domain | none |
| `MEDIUMPILOT_DRAFTS_DIR` | `drafts_dir` | Drafts directory, absolute or starting with `~/` | `~/.mediumpilot/drafts` |
| `MEDIUMPILOT_HTTP_TIMEOUT` | `http_timeout` | Time limit for reading the feed, at most `2m` | `15s` |
| `MEDIUMPILOT_LOG_LEVEL` | `log_level` | `debug`, `info`, `warn` or `error` | `info` |

Set at most one of the four feeds. Without a feed, the article tools explain what is missing and the draft tools still work.

```json
{
  "username": "your-medium-username",
  "log_level": "info"
}
```

## Limitations

- RSS is read-only and returns only the most recent posts, about 10 per feed when tested. Search covers those posts, not all of Medium.
- Medium's feed carries the whole story for most posts, which MediumPilot converts to Markdown. Member-only stories carry only an excerpt, and cannot be imported.
- Medium's editor may show pasted Markdown literally, so check headings, links and code blocks after pasting.
- MediumPilot changes a draft only through `medium_update_draft`, and deletes it only by moving it to `~/.mediumpilot/drafts/.trash/`. You can also edit the files in `~/.mediumpilot/drafts/` with any editor.

## Troubleshooting

If Medium still splits a code block, use Medium's own code block instead: on an empty line, type three backticks, then paste the code from `draft.md` into it.

MediumPilot logs to stderr, which Claude Desktop saves in `~/Library/Logs/Claude/mcp-server-mediumpilot.log`. Logs contain draft ids and errors, never article or draft text.

## Development

```sh
go test ./...
go vet ./...
go test -race ./...
```

Tests need no network and no Medium account. See [the architecture](docs/architecture.md) and [the design decisions](docs/decisions.md).
