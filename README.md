# MediumPilot

MediumPilot is a local MCP server that lets Claude Desktop read a Medium RSS feed, keep Markdown drafts on your computer, and hand a draft over for you to publish.

It never calls a Medium API. It reads one public RSS feed and can open Medium's editor in your browser. **It cannot publish: you review and publish every story yourself on Medium.**

## Tools

| Tool | What it does |
| --- | --- |
| `medium_get_articles` | Lists recent articles from the configured feed |
| `medium_get_article` | Returns one article with a longer excerpt |
| `medium_search_articles` | Searches the articles in the feed |
| `medium_create_draft` | Saves a new Markdown draft |
| `medium_list_drafts` | Lists saved drafts |
| `medium_read_draft` | Reads one draft |
| `medium_prepare_publish` | Returns the final Markdown and the remaining steps |
| `medium_copy_draft` | Copies the prepared draft to the clipboard |
| `medium_open_editor` | Opens `https://medium.com/new-story` in your browser |

The clipboard and browser tools work on macOS only. On other systems they return a clear error, and the other seven tools still work.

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
4. Check that `mediumpilot` and its nine tools appear in the list of connected tools.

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
- An article is a plain-text excerpt of at most 4,000 characters. Member-only stories may contain much less.
- Medium's editor may show pasted Markdown literally, so check headings, links and code blocks after pasting.
- Drafts are never changed or deleted by MediumPilot. Edit the files in `~/.mediumpilot/drafts/` with any editor.

## Troubleshooting

MediumPilot logs to stderr, which Claude Desktop saves in `~/Library/Logs/Claude/mcp-server-mediumpilot.log`. Logs contain draft ids and errors, never article or draft text.

## Development

```sh
go test ./...
go vet ./...
go test -race ./...
```

Tests need no network and no Medium account. See [the architecture](docs/architecture.md) and [the design decisions](docs/decisions.md).
