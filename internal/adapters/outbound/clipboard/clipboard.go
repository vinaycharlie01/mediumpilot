// Package clipboard copies drafts to the user's clipboard as rich text.
//
// Medium's editor ignores Markdown syntax in pasted plain text, so the draft is
// rendered to HTML and placed on the clipboard together with the Markdown. A
// browser pastes the HTML as formatted text; other apps fall back to Markdown.
package clipboard

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"time"

	"github.com/vinaycharlie01/mediumpilot/internal/adapters/outbound/mediumhtml"
	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

const copyTimeout = 5 * time.Second

// command is a program and its fixed arguments. The path is absolute so that
// PATH cannot select another program.
type command struct {
	program string
	args    []string
}

// pasteboardScript reads {"html", "text"} as JSON on standard input and puts
// both on the general pasteboard. The content never appears in the arguments.
const pasteboardScript = `ObjC.import('AppKit');
var data = $.NSFileHandle.fileHandleWithStandardInput.readDataToEndOfFile;
var payload = JSON.parse($.NSString.alloc.initWithDataEncoding(data, $.NSUTF8StringEncoding).js);
var board = $.NSPasteboard.generalPasteboard;
board.clearContents;
board.setStringForType($(payload.html), $.NSPasteboardTypeHTML);
board.setStringForType($(payload.text), $.NSPasteboardTypeString);
undefined;`

// commands maps GOOS to the program that fills the clipboard.
var commands = map[string]command{
	"darwin": {program: "/usr/bin/osascript", args: []string{"-l", "JavaScript", "-e", pasteboardScript}},
}

// Runner runs a program with input on its standard input, without a shell.
type Runner func(ctx context.Context, input []byte, program string, args ...string) error

// Clipboard copies text with the platform's own program.
type Clipboard struct {
	platform string
	run      Runner
	logger   *slog.Logger
}

// New returns a Clipboard for a platform named as in runtime.GOOS.
func New(platform string, run Runner, logger *slog.Logger) *Clipboard {
	return &Clipboard{platform: platform, run: run, logger: logger}
}

// payload is what the pasteboard script reads.
type payload struct {
	HTML string `json:"html"`
	Text string `json:"text"`
}

// Copy replaces the clipboard with content, given as Markdown, in both its
// rendered HTML form and its Markdown source.
func (c *Clipboard) Copy(ctx context.Context, content string) error {
	cmd, ok := commands[c.platform]
	if !ok {
		return fmt.Errorf("%w: cannot use the clipboard on %s", domain.ErrUnsupportedPlatform, c.platform)
	}
	html, err := mediumhtml.Render(content)
	if err != nil {
		return err
	}
	input, err := json.Marshal(payload{HTML: html, Text: content})
	if err != nil {
		return fmt.Errorf("encode clipboard content: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, copyTimeout)
	defer cancel()
	if err := c.run(ctx, input, cmd.program, cmd.args...); err != nil {
		c.logger.ErrorContext(ctx, "clipboard failed", "error", err)
		return fmt.Errorf("run clipboard program: %w", err)
	}
	return nil
}

// Exec is the Runner for real use. The content travels on standard input, never
// as an argument. An app started from the macOS desktop has no locale, so the
// locale is set here to keep non-ASCII text intact.
func Exec(ctx context.Context, input []byte, program string, args ...string) error {
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Stdin = bytes.NewReader(input)
	cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w: %s", err, bytes.TrimSpace(stderr.Bytes()))
	}
	return nil
}
