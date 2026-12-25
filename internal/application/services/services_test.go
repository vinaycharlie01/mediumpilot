package services

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

var testTime = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

type fakeArticles struct {
	articles []domain.Article
	err      error
	limit    int
	query    string
}

func (f *fakeArticles) List(_ context.Context, limit int) ([]domain.Article, error) {
	f.limit = limit
	return f.articles, f.err
}

func (f *fakeArticles) Get(_ context.Context, id string) (*domain.Article, error) {
	for _, article := range f.articles {
		if article.ID == id {
			return &article, nil
		}
	}
	return nil, domain.ErrArticleNotFound
}

func (f *fakeArticles) Search(_ context.Context, query string, limit int) ([]domain.Article, error) {
	f.query, f.limit = query, limit
	return f.articles, f.err
}

type fakeDrafts map[string]domain.Draft

func (f fakeDrafts) Create(_ context.Context, draft domain.Draft) error {
	if _, ok := f[draft.ID]; ok {
		return domain.ErrDraftExists
	}
	f[draft.ID] = draft
	return nil
}

func (f fakeDrafts) Get(_ context.Context, id string) (*domain.Draft, error) {
	draft, ok := f[id]
	if !ok {
		return nil, domain.ErrDraftNotFound
	}
	return &draft, nil
}

func (f fakeDrafts) List(context.Context) ([]domain.Draft, error) {
	var drafts []domain.Draft
	for _, draft := range f {
		drafts = append(drafts, draft)
	}
	return drafts, nil
}

type fakeBrowser struct {
	url string
	err error
}

func (f *fakeBrowser) Open(_ context.Context, url string) error {
	f.url = url
	return f.err
}

type fakeClipboard struct {
	content string
	err     error
}

func (f *fakeClipboard) Copy(_ context.Context, content string) error {
	f.content = content
	return f.err
}

func wantError(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
}

func TestArticleServiceLimits(t *testing.T) {
	tests := map[string]struct {
		limit, want int
		err         error
	}{
		"default":   {limit: 0, want: DefaultArticleLimit},
		"explicit":  {limit: 3, want: 3},
		"largest":   {limit: MaxArticleLimit, want: MaxArticleLimit},
		"negative":  {limit: -1, err: domain.ErrInvalid},
		"too large": {limit: MaxArticleLimit + 1, err: domain.ErrInvalid},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			repository := &fakeArticles{}
			service := NewArticleService(repository)
			_, err := service.ListArticles(t.Context(), tt.limit)
			wantError(t, err, tt.err)
			if repository.limit != tt.want {
				t.Errorf("list limit = %d, want %d", repository.limit, tt.want)
			}
			_, err = service.SearchArticles(t.Context(), "go", tt.limit)
			wantError(t, err, tt.err)
		})
	}
}

func TestArticleServiceErrors(t *testing.T) {
	service := NewArticleService(&fakeArticles{err: domain.ErrFeedUnavailable})
	_, err := service.ListArticles(t.Context(), 1)
	wantError(t, err, domain.ErrFeedUnavailable)
	_, err = service.SearchArticles(t.Context(), "go", 1)
	wantError(t, err, domain.ErrFeedUnavailable)
	_, err = service.SearchArticles(t.Context(), "  ", 1)
	wantError(t, err, domain.ErrInvalid)
	_, err = service.SearchArticles(t.Context(), strings.Repeat("a", 201), 1)
	wantError(t, err, domain.ErrInvalid)
	_, err = service.GetArticle(t.Context(), "")
	wantError(t, err, domain.ErrInvalid)
	_, err = service.GetArticle(t.Context(), "missing")
	wantError(t, err, domain.ErrArticleNotFound)
}

func TestArticleServiceTrimsInput(t *testing.T) {
	repository := &fakeArticles{articles: []domain.Article{{ID: "a"}}}
	service := NewArticleService(repository)
	if _, err := service.SearchArticles(t.Context(), " go ", 1); err != nil || repository.query != "go" {
		t.Errorf("query = %q, err = %v", repository.query, err)
	}
	if article, err := service.GetArticle(t.Context(), " a "); err != nil || article.ID != "a" {
		t.Errorf("article = %+v, err = %v", article, err)
	}
}

func TestDraftService(t *testing.T) {
	service := NewDraftService(fakeDrafts{}, func() time.Time { return testTime }, func() string { return "x1" })
	created, err := service.CreateDraft(t.Context(), "My Post", "Body")
	if err != nil {
		t.Fatal(err)
	}
	if created.ID != "20260102-my-post-x1" || !created.CreatedAt.Equal(testTime) {
		t.Errorf("created = %+v", created)
	}
	if got, err := service.GetDraft(t.Context(), created.ID); err != nil || got != created {
		t.Errorf("GetDraft = %+v, %v", got, err)
	}
	if drafts, err := service.ListDrafts(t.Context()); err != nil || len(drafts) != 1 {
		t.Errorf("ListDrafts = %+v, %v", drafts, err)
	}
	_, err = service.CreateDraft(t.Context(), "My Post", "Other")
	wantError(t, err, domain.ErrDraftExists)
	_, err = service.CreateDraft(t.Context(), "", "Body")
	wantError(t, err, domain.ErrInvalid)
	_, err = service.GetDraft(t.Context(), "../secret")
	wantError(t, err, domain.ErrInvalid)
	_, err = service.GetDraft(t.Context(), "missing")
	wantError(t, err, domain.ErrDraftNotFound)
}

func TestPrepareDraftAddsTitleOnce(t *testing.T) {
	tests := map[string]string{
		"Body text":              "# Title\n\nBody text",
		"# Title\n\nBody text":   "# Title\n\nBody text",
		"\n# Title\r\nBody text": "# Title\r\nBody text",
		"# Titles\n":             "# Title\n\n# Titles\n",
	}
	for content, want := range tests {
		drafts := fakeDrafts{"a": {ID: "a", Title: "Title", Content: content}}
		got, err := NewPublishingService(drafts, &fakeBrowser{}, &fakeClipboard{}).PrepareDraft(t.Context(), "a")
		if err != nil {
			t.Fatal(err)
		}
		if got.Markdown != want {
			t.Errorf("Markdown for %q = %q, want %q", content, got.Markdown, want)
		}
	}
}

func TestPublishingService(t *testing.T) {
	browser, clipboard := &fakeBrowser{}, &fakeClipboard{}
	service := NewPublishingService(fakeDrafts{"a": {ID: "a", Title: "T", Content: "one two"}}, browser, clipboard)

	prepared, err := service.CopyDraftToClipboard(t.Context(), "a")
	if err != nil || clipboard.content != prepared.Markdown || prepared.WordCount != 2 {
		t.Errorf("prepared = %+v, clipboard = %q, err = %v", prepared, clipboard.content, err)
	}
	if err := service.OpenMediumEditor(t.Context()); err != nil || browser.url != MediumEditorURL {
		t.Errorf("url = %q, err = %v", browser.url, err)
	}

	clipboard.err, browser.err = domain.ErrUnsupportedPlatform, domain.ErrUnsupportedPlatform
	_, err = service.CopyDraftToClipboard(t.Context(), "a")
	wantError(t, err, domain.ErrUnsupportedPlatform)
	wantError(t, service.OpenMediumEditor(t.Context()), domain.ErrUnsupportedPlatform)
	_, err = service.PrepareDraft(t.Context(), "missing")
	wantError(t, err, domain.ErrDraftNotFound)
}
