// Package clipboard copies text to the user's clipboard.
package clipboard

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

const copyTimeout = 5 * time.Second

// programs maps GOOS to a program that copies its standard input. The path is
// absolute so that PATH cannot select another program.
var programs = map[string]string{
	"darwin": "/usr/bin/pbcopy",
}

// Runner runs a program with input on its standard input, without a shell.
type Runner func(ctx context.Context, input, program string) error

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

// Copy replaces the clipboard with content.
func (c *Clipboard) Copy(ctx context.Context, content string) error {
	program, ok := programs[c.platform]
	if !ok {
		return fmt.Errorf("%w: cannot use the clipboard on %s", domain.ErrUnsupportedPlatform, c.platform)
	}
	ctx, cancel := context.WithTimeout(ctx, copyTimeout)
	defer cancel()
	if err := c.run(ctx, content, program); err != nil {
		c.logger.ErrorContext(ctx, "clipboard failed", "error", err)
		return fmt.Errorf("run clipboard program: %w", err)
	}
	return nil
}

// Exec is the Runner for real use. The content travels on standard input, never
// as an argument. An app started from the macOS desktop has no locale, and
// pbcopy then garbles non-ASCII text, so the locale is set here.
func Exec(ctx context.Context, input, program string) error {
	cmd := exec.CommandContext(ctx, program)
	cmd.Stdin = strings.NewReader(input)
	cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8")
	return cmd.Run()
}
