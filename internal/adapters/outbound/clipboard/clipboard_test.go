package clipboard

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

func TestCopy(t *testing.T) {
	const content = "# Héllo\n\n- **bold** item\n\n$(rm -rf /) `x`"
	var gotInput []byte
	var gotProgram string
	var gotArgs []string
	run := func(_ context.Context, input []byte, program string, args ...string) error {
		gotInput, gotProgram, gotArgs = input, program, args
		return nil
	}
	if err := New("darwin", run, slog.New(slog.DiscardHandler)).Copy(t.Context(), content); err != nil {
		t.Fatal(err)
	}
	if gotProgram != "/usr/bin/osascript" || !slices.Equal(gotArgs, commands["darwin"].args) {
		t.Errorf("program = %q, args = %q", gotProgram, gotArgs)
	}
	for _, arg := range gotArgs {
		if strings.Contains(arg, "Héllo") {
			t.Errorf("content leaked into arguments: %q", arg)
		}
	}
	var got payload
	if err := json.Unmarshal(gotInput, &got); err != nil {
		t.Fatal(err)
	}
	if got.Text != content {
		t.Errorf("text = %q", got.Text)
	}
	for _, want := range []string{"<h1>Héllo</h1>", "<li><strong>bold</strong> item</li>", "<code>x</code>"} {
		if !strings.Contains(got.HTML, want) {
			t.Errorf("html = %q, missing %q", got.HTML, want)
		}
	}
}

func TestCopyFailures(t *testing.T) {
	boom := errors.New("boom")
	run := func(context.Context, []byte, string, ...string) error { return boom }
	logger := slog.New(slog.DiscardHandler)
	if err := New("darwin", run, logger).Copy(t.Context(), "x"); !errors.Is(err, boom) {
		t.Errorf("err = %v", err)
	}
	if err := New("plan9", run, logger).Copy(t.Context(), "x"); !errors.Is(err, domain.ErrUnsupportedPlatform) {
		t.Errorf("err = %v", err)
	}
}
