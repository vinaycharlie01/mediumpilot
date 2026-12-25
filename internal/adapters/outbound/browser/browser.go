// Package browser opens Medium pages in the user's default browser.
package browser

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"os/exec"
	"time"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

// openTimeout bounds the launcher, not the browser: "open" exits as soon as it
// has handed the URL over.
const openTimeout = 10 * time.Second

const allowedHost = "medium.com"

// launchers maps GOOS to the program that opens a URL. The path is absolute so
// that PATH cannot select another program. To support a new platform, add its
// launcher here; one that keeps running with the browser needs its own Runner.
var launchers = map[string]string{
	"darwin": "/usr/bin/open",
}

// Runner runs a program with arguments, without a shell.
type Runner func(ctx context.Context, program string, args ...string) error

// Browser opens allowed URLs.
type Browser struct {
	platform string
	run      Runner
	logger   *slog.Logger
}

// New returns a Browser for a platform named as in runtime.GOOS.
func New(platform string, run Runner, logger *slog.Logger) *Browser {
	return &Browser{platform: platform, run: run, logger: logger}
}

// Open hands rawURL to the browser. Only https pages on medium.com are allowed.
func (b *Browser) Open(ctx context.Context, rawURL string) error {
	target, err := allowedURL(rawURL)
	if err != nil {
		return err
	}
	program, ok := launchers[b.platform]
	if !ok {
		return fmt.Errorf("%w: cannot open a browser on %s", domain.ErrUnsupportedPlatform, b.platform)
	}
	ctx, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()
	if err := b.run(ctx, program, target); err != nil {
		b.logger.ErrorContext(ctx, "browser failed", "error", err)
		return fmt.Errorf("run browser launcher: %w", err)
	}
	return nil
}

// allowedURL compares the whole host, which also refuses a port, and returns the
// parsed form so that the launcher sees exactly what was checked.
func allowedURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != allowedHost || u.User != nil {
		return "", domain.ErrURLNotAllowed
	}
	return u.String(), nil
}

// Exec is the Runner for real use. The program's output is discarded, because
// this process's stdout carries the MCP protocol.
func Exec(ctx context.Context, program string, args ...string) error {
	return exec.CommandContext(ctx, program, args...).Run()
}
