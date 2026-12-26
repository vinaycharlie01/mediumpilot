package services

import (
	"context"
	"errors"
	"reflect"
	"slices"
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

func (f fakeDrafts) Update(_ context.Context, draft domain.Draft) error {
	if _, ok := f[draft.ID]; !ok {
		return domain.ErrDraftNotFound
	}
	f[draft.ID] = draft
	return nil
}

func (f fakeDrafts) Delete(_ context.Context, id string) error {
	if _, ok := f[id]; !ok {
		return domain.ErrDraftNotFound
	}
	delete(f, id)
	return nil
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
	created, err := service.CreateDraft(t.Context(), "My Post", "Body", []string{" golang ", "Golang", ""})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID != "20260102-my-post-x1" || !created.CreatedAt.Equal(testTime) || !reflect.DeepEqual(created.Tags, []string{"golang"}) {
		t.Errorf("created = %+v", created)
	}
	if got, err := service.GetDraft(t.Context(), created.ID); err != nil || !reflect.DeepEqual(got, created) {
		t.Errorf("GetDraft = %+v, %v", got, err)
	}
	if drafts, err := service.ListDrafts(t.Context()); err != nil || len(drafts) != 1 {
		t.Errorf("ListDrafts = %+v, %v", drafts, err)
	}
	_, err = service.CreateDraft(t.Context(), "My Post", "Other", nil)
	wantError(t, err, domain.ErrDraftExists)
	_, err = service.CreateDraft(t.Context(), "", "Body", nil)
	wantError(t, err, domain.ErrInvalid)
	_, err = service.CreateDraft(t.Context(), "Six tags", "Body", []string{"a", "b", "c", "d", "e", "f"})
	wantError(t, err, domain.ErrInvalid)
	_, err = service.CreateDraft(t.Context(), "Long tag", "Body", []string{strings.Repeat("x", domain.MaxTagRunes+1)})
	wantError(t, err, domain.ErrInvalid)
	_, err = service.GetDraft(t.Context(), "../secret")
	wantError(t, err, domain.ErrInvalid)
	_, err = service.GetDraft(t.Context(), "missing")
	wantError(t, err, domain.ErrDraftNotFound)
}

func TestImportService(t *testing.T) {
	articles := NewArticleService(&fakeArticles{articles: []domain.Article{
		{ID: "full", Title: "Full story", Content: "## Part\n\nText\n", Tags: []string{"go", "redis", "Go", "a", "b", "c", "d"}},
		{ID: "excerpt", Title: "Member story", Description: "Only a teaser"},
	}})
	drafts := fakeDrafts{}
	service := NewImportService(articles, NewDraftService(drafts, func() time.Time { return testTime }, func() string { return "x1" }))

	draft, err := service.ImportArticle(t.Context(), "full")
	if err != nil {
		t.Fatal(err)
	}
	if draft.Title != "Full story" || draft.Content != "## Part\n\nText\n" || !reflect.DeepEqual(draft.Tags, []string{"go", "redis", "a", "b", "c"}) {
		t.Errorf("draft = %+v", draft)
	}
	if _, ok := drafts[draft.ID]; !ok {
		t.Errorf("draft %s was not saved", draft.ID)
	}
	_, err = service.ImportArticle(t.Context(), "excerpt")
	wantError(t, err, domain.ErrArticleNoContent)
	_, err = service.ImportArticle(t.Context(), "missing")
	wantError(t, err, domain.ErrArticleNotFound)
}

func TestUpdateAndDeleteDraft(t *testing.T) {
	now := testTime
	drafts := fakeDrafts{}
	service := NewDraftService(drafts, func() time.Time { return now }, func() string { return "x1" })
	created, err := service.CreateDraft(t.Context(), "My Post", "Body", nil)
	if err != nil {
		t.Fatal(err)
	}
	now = testTime.Add(time.Hour)
	content := "New body"
	updated, err := service.UpdateDraft(t.Context(), created.ID, domain.DraftChange{Content: &content})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "My Post" || drafts[created.ID].Content != "New body" || !updated.UpdatedAt.Equal(now) || !updated.CreatedAt.Equal(testTime) {
		t.Errorf("updated = %+v, stored = %+v", updated, drafts[created.ID])
	}
	if _, err := service.UpdateDraft(t.Context(), created.ID, domain.DraftChange{}); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("empty change error = %v, want ErrInvalid", err)
	}
	if _, err := service.UpdateDraft(t.Context(), "../x", domain.DraftChange{Content: &content}); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("bad id error = %v, want ErrInvalid", err)
	}
	if err := service.DeleteDraft(t.Context(), created.ID); err != nil || len(drafts) != 0 {
		t.Errorf("DeleteDraft() = %v, drafts = %v", err, drafts)
	}
	if err := service.DeleteDraft(t.Context(), created.ID); !errors.Is(err, domain.ErrDraftNotFound) {
		t.Errorf("second DeleteDraft() = %v, want ErrDraftNotFound", err)
	}
}

func TestPrepareDraftListsTags(t *testing.T) {
	drafts := fakeDrafts{"a": {ID: "a", Title: "T", Content: "x", Tags: []string{"golang", "redis"}}}
	got, err := NewPublishingService(drafts, fakeImages{}, &fakeBrowser{}, &fakeClipboard{}).PrepareDraft(t.Context(), "a")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Tags, []string{"golang", "redis"}) || !slices.Contains(got.NextSteps, "In Medium's publish dialog, add the tags: golang, redis.") {
		t.Errorf("prepared = %+v", got)
	}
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
		got, err := NewPublishingService(drafts, fakeImages{}, &fakeBrowser{}, &fakeClipboard{}).PrepareDraft(t.Context(), "a")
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
	service := NewPublishingService(fakeDrafts{"a": {ID: "a", Title: "T", Content: "one two"}}, fakeImages{}, browser, clipboard)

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

// fakeImages holds the image names of each draft.
type fakeImages map[string][]string

func (f fakeImages) SaveImage(_ context.Context, draftID, file string, _ []byte) error {
	f[draftID] = append(f[draftID], file)
	return nil
}

func (f fakeImages) ListImages(_ context.Context, draftID string) ([]string, error) {
	return f[draftID], nil
}

type fakeRenderer struct{ err error }

func (f fakeRenderer) Render(context.Context, string) (domain.Diagram, error) {
	return domain.Diagram{PNG: []byte("png"), Width: 2, Height: 1}, f.err
}

func TestDiagramService(t *testing.T) {
	drafts := fakeDrafts{"a": {ID: "a", Title: "T", Content: "Text\n\n<<flow.excalidraw.png>>\n"}}
	images := fakeImages{}
	service := NewDiagramService(drafts, images, fakeRenderer{})

	saved, err := service.SaveDiagram(t.Context(), "a", "flow", "[]")
	want := SavedDiagram{File: "flow.excalidraw.png", Marker: "<<flow.excalidraw.png>>", InDraft: true, Width: 2, Height: 1}
	if err != nil || !reflect.DeepEqual(saved, want) || !slices.Contains(images["a"], want.File) {
		t.Errorf("saved = %+v, images = %v, err = %v", saved, images, err)
	}
	if saved, err := service.SaveDiagram(t.Context(), "a", "other.excalidraw.png", "[]"); err != nil || saved.InDraft {
		t.Errorf("saved = %+v, err = %v; want InDraft false", saved, err)
	}
	_, err = service.SaveDiagram(t.Context(), "a", "../flow", "[]")
	wantError(t, err, domain.ErrInvalid)
	_, err = service.SaveDiagram(t.Context(), "missing", "flow", "[]")
	wantError(t, err, domain.ErrDraftNotFound)
	_, err = NewDiagramService(drafts, images, fakeRenderer{err: domain.ErrInvalid}).SaveDiagram(t.Context(), "a", "bad", "x")
	wantError(t, err, domain.ErrInvalid)
	if len(images["a"]) != 2 {
		t.Errorf("a failed call saved an image: %v", images)
	}
}

func TestPrepareDraftReportsDiagrams(t *testing.T) {
	drafts := fakeDrafts{"a": {ID: "a", Title: "T", Content: "<<one.excalidraw.png>>\n\n<<two.excalidraw.png>>"}}
	got, err := NewPublishingService(drafts, fakeImages{"a": {"one.excalidraw.png"}}, &fakeBrowser{}, &fakeClipboard{}).PrepareDraft(t.Context(), "a")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Diagrams, []string{"one.excalidraw.png"}) || !slices.Equal(got.MissingDiagrams, []string{"two.excalidraw.png"}) {
		t.Errorf("diagrams = %v, missing = %v", got.Diagrams, got.MissingDiagrams)
	}
	if !strings.Contains(got.NextSteps[0], "two.excalidraw.png") {
		t.Errorf("first step = %q, want the missing diagram", got.NextSteps[0])
	}
}
