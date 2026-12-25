package browser

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

type recorder struct {
	calls [][]string
	err   error
}

func (r *recorder) run(_ context.Context, program string, args ...string) error {
	r.calls = append(r.calls, append([]string{program}, args...))
	return r.err
}

func newBrowser(platform string, r *recorder) *Browser {
	return New(platform, r.run, slog.New(slog.DiscardHandler))
}

func TestOpen(t *testing.T) {
	r := &recorder{}
	if err := newBrowser("darwin", r).Open(t.Context(), "https://medium.com/new-story"); err != nil {
		t.Fatal(err)
	}
	want := []string{"/usr/bin/open", "https://medium.com/new-story"}
	if len(r.calls) != 1 || !slices.Equal(r.calls[0], want) {
		t.Errorf("calls = %q, want %q", r.calls, want)
	}
}

func TestOpenRefusesOtherURLs(t *testing.T) {
	r := &recorder{}
	browser := newBrowser("darwin", r)
	for _, url := range []string{
		"", "http://medium.com/", "file:///etc/passwd", "javascript:alert(1)", "-a Calculator",
		"https://evil.com/", "https://medium.com.evil.com/", "https://medium.com@evil.com/",
		"https://user@medium.com/", "https://medium.com:8443/",
	} {
		if err := browser.Open(t.Context(), url); !errors.Is(err, domain.ErrURLNotAllowed) {
			t.Errorf("Open(%q) err = %v, want ErrURLNotAllowed", url, err)
		}
	}
	if len(r.calls) != 0 {
		t.Errorf("commands were run: %q", r.calls)
	}
}

func TestOpenFailures(t *testing.T) {
	r := &recorder{err: errors.New("boom")}
	if err := newBrowser("darwin", r).Open(t.Context(), "https://medium.com/"); !errors.Is(err, r.err) {
		t.Errorf("err = %v", err)
	}
	if err := newBrowser("plan9", r).Open(t.Context(), "https://medium.com/"); !errors.Is(err, domain.ErrUnsupportedPlatform) {
		t.Errorf("err = %v", err)
	}
}
