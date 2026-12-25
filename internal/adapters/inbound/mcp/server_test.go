package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vinaycharlie01/mediumpilot/internal/application/services"
	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

// fakeWorld stands in for everything outside the application.
type fakeWorld struct {
	articles []domain.Article
	feedErr  error
	copied   string
	opened   string
	desktop  error
	elements string // last diagram drawn
}

func (f *fakeWorld) List(context.Context, int) ([]domain.Article, error) {
	return f.articles, f.feedErr
}

func (f *fakeWorld) Get(_ context.Context, id string) (*domain.Article, error) {
	for _, article := range f.articles {
		if article.ID == id {
			return &article, nil
		}
	}
	return nil, domain.ErrArticleNotFound
}

func (f *fakeWorld) Search(context.Context, string, int) ([]domain.Article, error) {
	return nil, f.feedErr
}

func (f *fakeWorld) Copy(_ context.Context, content string) error {
	f.copied = content
	return f.desktop
}

func (f *fakeWorld) Open(_ context.Context, url string) error {
	f.opened = url
	return f.desktop
}

type fakeDrafts struct {
	drafts []domain.Draft
	images []string
}

func (f *fakeDrafts) SaveImage(_ context.Context, _, file string, _ []byte) error {
	f.images = append(f.images, file)
	return nil
}

func (f *fakeDrafts) ListImages(context.Context, string) ([]string, error) { return f.images, nil }

func (f *fakeWorld) Render(_ context.Context, elements string) (domain.Diagram, error) {
	f.elements = elements
	return domain.Diagram{Width: 2, Height: 1}, nil
}

func (f *fakeDrafts) Create(_ context.Context, draft domain.Draft) error {
	f.drafts = append(f.drafts, draft)
	return nil
}

func (f *fakeDrafts) Get(_ context.Context, id string) (*domain.Draft, error) {
	for _, draft := range f.drafts {
		if draft.ID == id {
			return &draft, nil
		}
	}
	return nil, domain.ErrDraftNotFound
}

func (f *fakeDrafts) List(context.Context) ([]domain.Draft, error) { return f.drafts, nil }

func (f *fakeDrafts) Update(_ context.Context, draft domain.Draft) error {
	for i := range f.drafts {
		if f.drafts[i].ID == draft.ID {
			f.drafts[i] = draft
			return nil
		}
	}
	return domain.ErrDraftNotFound
}

func (f *fakeDrafts) Delete(_ context.Context, id string) error {
	for i := range f.drafts {
		if f.drafts[i].ID == id {
			f.drafts = slices.Delete(f.drafts, i, i+1)
			return nil
		}
	}
	return domain.ErrDraftNotFound
}

// connect starts the server on an in-memory transport and returns a client.
func connect(t *testing.T, world *fakeWorld) *sdk.ClientSession {
	t.Helper()
	drafts := &fakeDrafts{}
	now := func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }
	articles := services.NewArticleService(world)
	draftService := services.NewDraftService(drafts, now, func() string { return "x1" })
	server := NewServer("test",
		articles,
		draftService,
		services.NewImportService(articles, draftService),
		services.NewDiagramService(drafts, drafts, world),
		services.NewPublishingService(drafts, drafts, world, world),
		slog.New(slog.DiscardHandler),
	)
	clientSide, serverSide := sdk.NewInMemoryTransports()
	if _, err := server.sdk.Connect(t.Context(), serverSide, nil); err != nil {
		t.Fatal(err)
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func call(t *testing.T, session *sdk.ClientSession, tool string, args map[string]any) *sdk.CallToolResult {
	t.Helper()
	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: protocol error: %v", tool, err)
	}
	return result
}

// structured calls a tool that must succeed and decodes its structured result.
func structured[T any](t *testing.T, session *sdk.ClientSession, tool string, args map[string]any) T {
	t.Helper()
	result := call(t, session, tool, args)
	if result.IsError {
		t.Fatalf("%s failed: %s", tool, text(result))
	}
	data, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var out T
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func text(result *sdk.CallToolResult) string {
	var parts []string
	for _, content := range result.Content {
		if c, ok := content.(*sdk.TextContent); ok {
			parts = append(parts, c.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func TestToolsAreRegistered(t *testing.T) {
	result, err := connect(t, &fakeWorld{}).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range result.Tools {
		names = append(names, tool.Name)
		if tool.Description == "" || tool.InputSchema == nil || tool.OutputSchema == nil || tool.Annotations == nil {
			t.Errorf("%s lacks a description, schema or annotations", tool.Name)
		}
	}
	slices.Sort(names)
	want := []string{
		"medium_copy_draft", "medium_create_draft", "medium_delete_draft", "medium_get_article", "medium_get_articles",
		"medium_import_article", "medium_list_drafts", "medium_open_editor", "medium_prepare_publish", "medium_read_draft",
		"medium_save_diagram", "medium_search_articles", "medium_update_draft",
	}
	if !slices.Equal(names, want) {
		t.Errorf("tools = %v\nwant    %v", names, want)
	}
}

func TestArticleTools(t *testing.T) {
	long := strings.Repeat("é", summaryRunes+50)
	session := connect(t, &fakeWorld{articles: []domain.Article{{ID: "a", Title: "T", URL: "https://medium.com/p/a", Description: long}}})

	list := structured[articlesOutput](t, session, "medium_get_articles", nil)
	if list.Count != 1 || list.Articles[0].Excerpt != strings.Repeat("é", summaryRunes)+"…" || list.Articles[0].PublishedAt != "" {
		t.Errorf("list = %+v", list)
	}
	if article := structured[articleOutput](t, session, "medium_get_article", map[string]any{"id": "a"}); article.Excerpt != long {
		t.Errorf("article = %+v", article)
	}
	if found := structured[articlesOutput](t, session, "medium_search_articles", map[string]any{"query": "x"}); found.Count != 0 || found.Articles == nil {
		t.Errorf("empty search = %+v, want an empty list and not null", found)
	}
}

func TestDraftToPublishingFlow(t *testing.T) {
	world := &fakeWorld{}
	session := connect(t, world)

	created := structured[draftSummary](t, session, "medium_create_draft", map[string]any{"title": "My Post", "content": "Body"})
	id := map[string]any{"id": created.ID}
	if list := structured[draftsOutput](t, session, "medium_list_drafts", nil); list.Count != 1 || !reflect.DeepEqual(list.Drafts[0], created) {
		t.Errorf("list = %+v", list)
	}
	if draft := structured[draftOutput](t, session, "medium_read_draft", id); draft.ID != created.ID || draft.Content != "Body" {
		t.Errorf("draft = %+v", draft)
	}
	prepared := structured[preparedOutput](t, session, "medium_prepare_publish", id)
	if prepared.Markdown != "# My Post\n\nBody" || prepared.Published || world.copied != "" {
		t.Errorf("prepared = %+v, clipboard = %q", prepared, world.copied)
	}
	if copied := structured[copiedOutput](t, session, "medium_copy_draft", id); !copied.Copied || world.copied != prepared.Markdown {
		t.Errorf("copied = %+v, clipboard = %q", copied, world.copied)
	}
	if opened := structured[openedOutput](t, session, "medium_open_editor", nil); opened.URL != world.opened {
		t.Errorf("opened = %+v, browser = %q", opened, world.opened)
	}
}

func TestUpdateAndDeleteDraft(t *testing.T) {
	session := connect(t, &fakeWorld{})
	created := structured[draftSummary](t, session, "medium_create_draft",
		map[string]any{"title": "Old", "content": "Body", "tags": []string{"go", "rss"}})

	updated := structured[draftSummary](t, session, "medium_update_draft", map[string]any{"id": created.ID, "title": "New"})
	if updated.ID != created.ID || updated.Title != "New" || !slices.Equal(updated.Tags, []string{"go", "rss"}) {
		t.Errorf("title update = %+v", updated)
	}
	structured[draftSummary](t, session, "medium_update_draft", map[string]any{"id": created.ID, "content": "New body", "tags": []string{}})
	draft := structured[draftOutput](t, session, "medium_read_draft", map[string]any{"id": created.ID})
	if draft.Title != "New" || draft.Content != "New body" || draft.Tags != nil {
		t.Errorf("draft after updates = %+v", draft)
	}

	deleted := structured[deletedOutput](t, session, "medium_delete_draft", map[string]any{"id": created.ID})
	if !deleted.Deleted || deleted.ID != created.ID {
		t.Errorf("deleted = %+v", deleted)
	}
	if list := structured[draftsOutput](t, session, "medium_list_drafts", nil); list.Count != 0 {
		t.Errorf("list after delete = %+v", list)
	}
	for tool, args := range map[string]map[string]any{
		"medium_delete_draft": {"id": created.ID},
		"medium_update_draft": {"id": created.ID, "title": "x"},
	} {
		result := call(t, session, tool, args)
		if !result.IsError || !strings.Contains(text(result), "draft not found") {
			t.Errorf("%s on a deleted draft: IsError = %v, text = %q", tool, result.IsError, text(result))
		}
	}
}

func TestImportArticleFlow(t *testing.T) {
	world := &fakeWorld{articles: []domain.Article{
		{ID: "full", Title: "Cache in Go", URL: "https://medium.com/p/full", Content: "## Part\n\nText\n", Tags: []string{"golang", "redis"}},
		{ID: "member", Title: "Member story", URL: "https://medium.com/p/member", Description: "Teaser"},
	}}
	session := connect(t, world)

	article := structured[articleDetailOutput](t, session, "medium_get_article", map[string]any{"id": "full"})
	if article.Content != "## Part\n\nText\n" || !article.HasFullText || !slices.Equal(article.Tags, []string{"golang", "redis"}) {
		t.Errorf("article = %+v", article)
	}
	imported := structured[draftSummary](t, session, "medium_import_article", map[string]any{"id": "full"})
	if imported.Title != "Cache in Go" || !slices.Equal(imported.Tags, []string{"golang", "redis"}) {
		t.Errorf("imported = %+v", imported)
	}
	draft := structured[draftOutput](t, session, "medium_read_draft", map[string]any{"id": imported.ID})
	if draft.Content != "## Part\n\nText\n" {
		t.Errorf("draft content = %q", draft.Content)
	}
	prepared := structured[preparedOutput](t, session, "medium_prepare_publish", map[string]any{"id": imported.ID})
	if !slices.Equal(prepared.Tags, []string{"golang", "redis"}) {
		t.Errorf("prepared tags = %q", prepared.Tags)
	}
	result := call(t, session, "medium_import_article", map[string]any{"id": "member"})
	if !result.IsError || !strings.Contains(text(result), "only an excerpt") {
		t.Errorf("member import: IsError = %v, text = %q", result.IsError, text(result))
	}
}

func TestInvalidInputIsRejected(t *testing.T) {
	tests := map[string]struct {
		tool string
		args map[string]any
	}{
		"missing id":       {"medium_read_draft", nil},
		"wrong type":       {"medium_get_articles", map[string]any{"limit": "ten"}},
		"limit too large":  {"medium_get_articles", map[string]any{"limit": 51}},
		"unknown argument": {"medium_open_editor", map[string]any{"url": "https://evil.example"}},
		"traversal":        {"medium_read_draft", map[string]any{"id": "../../etc/passwd"}},
		"empty query":      {"medium_search_articles", map[string]any{"query": " "}},
		"empty title":      {"medium_create_draft", map[string]any{"title": "", "content": "x"}},
	}
	world := &fakeWorld{}
	session := connect(t, world)
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if result := call(t, session, tt.tool, tt.args); !result.IsError {
				t.Errorf("accepted: %s", text(result))
			}
		})
	}
	if world.opened != "" {
		t.Errorf("browser opened %q", world.opened)
	}
}

func TestErrorsDoNotLeakDetails(t *testing.T) {
	const secret = "/Users/someone/private"
	path := &fs.PathError{Op: "open", Path: secret, Err: errors.New("denied")}
	tests := map[string]struct {
		err  error
		want string
	}{
		"unknown":       {path, errInternal.Error()},
		"feed":          {fmt.Errorf("%w: %w", domain.ErrFeedUnavailable, path), "could not be read"},
		"feed timeout":  {fmt.Errorf("%w: %w", domain.ErrFeedUnavailable, context.DeadlineExceeded), "timed out"},
		"unconfigured":  {domain.ErrFeedNotConfigured, "MEDIUMPILOT_USERNAME"},
		"wrapped value": {fmt.Errorf("%s: %w", secret, &domain.ValidationError{Field: "limit", Reason: "bad"}), "invalid limit: bad"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			result := call(t, connect(t, &fakeWorld{feedErr: tt.err}), "medium_get_articles", nil)
			got := text(result)
			if !result.IsError || !strings.Contains(got, tt.want) || strings.Contains(got, secret) {
				t.Errorf("IsError = %v, text = %q, want %q", result.IsError, got, tt.want)
			}
		})
	}
}

func TestUnsupportedDesktop(t *testing.T) {
	session := connect(t, &fakeWorld{desktop: domain.ErrUnsupportedPlatform})
	if result := call(t, session, "medium_open_editor", nil); !result.IsError || !strings.Contains(text(result), "not supported") {
		t.Errorf("result = %q", text(result))
	}
}

func TestDiagramFlow(t *testing.T) {
	world := &fakeWorld{}
	session := connect(t, world)
	created := structured[draftSummary](t, session, "medium_create_draft", map[string]any{"title": "T", "content": "<<flow.excalidraw.png>>"})
	if !slices.Equal(created.Diagrams, []string{"flow.excalidraw.png"}) {
		t.Errorf("diagrams = %v", created.Diagrams)
	}
	id := map[string]any{"id": created.ID}
	if prepared := structured[preparedOutput](t, session, "medium_prepare_publish", id); len(prepared.Missing) != 1 {
		t.Errorf("missing = %v, want the diagram that is not drawn", prepared.Missing)
	}
	// Both ways a model may send the elements reach the renderer as JSON.
	for _, elements := range []any{`[{"type":"text"}]`, []any{map[string]any{"type": "text"}}} {
		saved := structured[savedDiagramOutput](t, session, "medium_save_diagram", map[string]any{"draft_id": created.ID, "name": "flow", "elements": elements})
		if !saved.InDraft || saved.File != "flow.excalidraw.png" || world.elements != `[{"type":"text"}]` {
			t.Errorf("saved = %+v, elements = %q", saved, world.elements)
		}
	}
	if prepared := structured[preparedOutput](t, session, "medium_prepare_publish", id); len(prepared.Missing) != 0 || len(prepared.Diagrams) != 1 {
		t.Errorf("prepared = %+v", prepared)
	}
}
