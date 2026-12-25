package clipboard

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

func TestCopy(t *testing.T) {
	const content = "# Héllo\n$(rm -rf /) `x`"
	var gotInput, gotProgram string
	run := func(_ context.Context, input, program string) error {
		gotInput, gotProgram = input, program
		return nil
	}
	if err := New("darwin", run, slog.New(slog.DiscardHandler)).Copy(t.Context(), content); err != nil {
		t.Fatal(err)
	}
	if gotInput != content || gotProgram != "/usr/bin/pbcopy" {
		t.Errorf("input = %q, program = %q", gotInput, gotProgram)
	}
}

func TestCopyFailures(t *testing.T) {
	boom := errors.New("boom")
	run := func(context.Context, string, string) error { return boom }
	logger := slog.New(slog.DiscardHandler)
	if err := New("darwin", run, logger).Copy(t.Context(), "x"); !errors.Is(err, boom) {
		t.Errorf("err = %v", err)
	}
	if err := New("plan9", run, logger).Copy(t.Context(), "x"); !errors.Is(err, domain.ErrUnsupportedPlatform) {
		t.Errorf("err = %v", err)
	}
}
