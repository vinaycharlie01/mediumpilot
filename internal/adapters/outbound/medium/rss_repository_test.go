package medium

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

// serve returns a repository whose feed is answered by handler on a local server.
func serve(t *testing.T, handler http.HandlerFunc) *RSSRepository {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	repository := NewRSSRepository(server.URL+"/feed", 5*time.Second, slog.New(slog.DiscardHandler))
	repository.client.Transport = server.Client().Transport
	return repository
}

func serveFixture(t *testing.T) *RSSRepository {
	t.Helper()
	feed, err := os.ReadFile("testdata/user_feed.xml")
	if err != nil {
		t.Fatal(err)
	}
	return serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/xml; charset=UTF-8")
		_, _ = w.Write(feed)
	})
}

func TestListParsesFeed(t *testing.T) {
	articles, err := serveFixture(t).List(t.Context(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(articles) != 3 {
		t.Fatalf("got %d articles, want 3 (the item without a link is skipped)", len(articles))
	}
	want := domain.Article{
		ID:          "0123456789ab",
		Title:       "Hexagonal Go & Ports",
		URL:         "https://medium.com/@example/hexagonal-go-0123456789ab",
		Description: "Intro Adapters plug in. Done",
		Content:     "## Intro\n\nAdapters **plug** in.\n\nDone\n",
		Tags:        []string{"golang", "hexagonal-architecture"},
		PublishedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		UpdatedAt:   time.Date(2026, 1, 3, 4, 5, 6, 789000000, time.UTC),
		Author:      "Example Author",
	}
	if !reflect.DeepEqual(articles[0], want) {
		t.Errorf("article = %+v\nwant      %+v", articles[0], want)
	}
	// A member-only story: an excerpt and no full text.
	if got := articles[1]; got.Description != "A short excerpt about testing." || got.Content != "" || got.Tags != nil {
		t.Errorf("excerpt article = %+v", got)
	}
	if got := articles[2]; len(got.ID) != 16 || !got.PublishedAt.IsZero() {
		t.Errorf("fallback article = %+v", got)
	}
}

func TestListHonoursLimit(t *testing.T) {
	articles, err := serveFixture(t).List(t.Context(), 1)
	if err != nil || len(articles) != 1 {
		t.Errorf("got %d articles, err = %v", len(articles), err)
	}
}

func TestGet(t *testing.T) {
	repository := serveFixture(t)
	article, err := repository.Get(t.Context(), "ba9876543210")
	if err != nil || article.Title != "Member story" {
		t.Errorf("article = %+v, err = %v", article, err)
	}
	if _, err := repository.Get(t.Context(), "missing"); !errors.Is(err, domain.ErrArticleNotFound) {
		t.Errorf("err = %v", err)
	}
}

func TestSearch(t *testing.T) {
	repository := serveFixture(t)
	for query, want := range map[string]int{"adapters": 1, "example author": 2, "alert": 0} {
		articles, err := repository.Search(t.Context(), query, 10)
		if err != nil || len(articles) != want {
			t.Errorf("Search(%q) = %d articles, %v; want %d", query, len(articles), err, want)
		}
	}
	if articles, err := repository.Search(t.Context(), "example", 1); err != nil || len(articles) != 1 {
		t.Errorf("limited search = %d articles, %v", len(articles), err)
	}
}

func TestFetchFailures(t *testing.T) {
	tests := map[string]http.HandlerFunc{
		"server error":  func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) },
		"malformed xml": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<rss><channel><item>")) },
		"not a feed":    func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html></html>")) },
		"too large": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`<rss version="2.0"><channel><title>` + strings.Repeat("a", maxFeedBytes) + `</title></channel></rss>`))
		},
		"plain http redirect": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://example.com/feed", http.StatusFound)
		},
		"redirect loop": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, r.URL.Path, http.StatusFound)
		},
	}
	for name, handler := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := serve(t, handler).List(t.Context(), 1); !errors.Is(err, domain.ErrFeedUnavailable) {
				t.Errorf("err = %v, want ErrFeedUnavailable", err)
			}
		})
	}
}

func TestFetchStopsWithContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	repository := serve(t, func(_ http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done()
	})
	if _, err := repository.List(ctx, 1); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestNoFeedConfigured(t *testing.T) {
	repository := NewRSSRepository("", time.Second, slog.New(slog.DiscardHandler))
	if _, err := repository.List(t.Context(), 1); !errors.Is(err, domain.ErrFeedNotConfigured) {
		t.Errorf("err = %v", err)
	}
}

func TestFeedURLs(t *testing.T) {
	tests := map[string]struct {
		build       func(string) (string, error)
		input, want string
	}{
		"user":             {UserFeedURL, "ada.l", "https://medium.com/feed/@ada.l"},
		"publication":      {PublicationFeedURL, "my-pub", "https://medium.com/feed/my-pub"},
		"topic":            {TopicFeedURL, "golang", "https://medium.com/feed/tag/golang"},
		"custom":           {CustomFeedURL, "https://blog.example.com/feed", "https://blog.example.com/feed"},
		"user with path":   {UserFeedURL, "a/../b", ""},
		"dots only":        {PublicationFeedURL, "..", ""},
		"empty":            {TopicFeedURL, "", ""},
		"plain http":       {CustomFeedURL, "http://example.com/feed", ""},
		"file":             {CustomFeedURL, "file:///etc/passwd", ""},
		"with credentials": {CustomFeedURL, "https://user:pass@example.com/feed", ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := tt.build(tt.input)
			if got != tt.want || (tt.want == "") != errors.Is(err, domain.ErrInvalid) {
				t.Errorf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestPlainText(t *testing.T) {
	tests := map[string]string{
		"<b>G</b>o &amp; more<br>next": "Go & more next",
		"<style>p{}</style><p>x</p>":   "x",
		"éééééééééééééééééééééé":       strings.Repeat("é", 20) + "…",
	}
	for input, want := range tests {
		if got := plainText(input, 20); got != want {
			t.Errorf("plainText(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestRefuseNonPublic(t *testing.T) {
	cases := map[string]bool{ // address: allowed
		"162.159.153.4:443":       true,
		"[2606:4700::6810:1]:443": true,
		"127.0.0.1:443":           false,
		"[::1]:443":               false,
		"10.1.2.3:443":            false,
		"172.16.0.1:443":          false,
		"192.168.1.1:443":         false,
		"169.254.169.254:80":      false,
		"100.64.0.1:443":          false,
		"0.0.0.0:443":             false,
		"[::ffff:127.0.0.1]:443":  false,
		"[fe80::1]:443":           false,
		"[fc00::1]:443":           false,
		"224.0.0.1:443":           false,
		"not-an-address":          false,
	}
	for address, allowed := range cases {
		err := refuseNonPublic("tcp", address, nil)
		if (err == nil) != allowed {
			t.Errorf("refuseNonPublic(%q) = %v, want allowed=%v", address, err, allowed)
		}
	}
}

func TestFetchRefusesLoopback(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("the server must not be reached")
	}))
	t.Cleanup(server.Close)

	repository := NewRSSRepository(server.URL+"/feed", 5*time.Second, slog.New(slog.DiscardHandler))
	_, err := repository.List(t.Context(), 10)
	if !errors.Is(err, domain.ErrFeedUnavailable) || !errors.Is(err, errNonPublicAddress) {
		t.Fatalf("List() error = %v, want ErrFeedUnavailable wrapping errNonPublicAddress", err)
	}
}
