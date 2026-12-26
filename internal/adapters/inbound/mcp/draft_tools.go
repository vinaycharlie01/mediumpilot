package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

type createDraftInput struct {
	Title   string   `json:"title" jsonschema:"title on a single line, at most 200 characters"`
	Content string   `json:"content" jsonschema:"article body in Markdown, at most 1 MiB; put <<name.excalidraw.png>> alone on a line where a diagram belongs"`
	Tags    []string `json:"tags,omitempty" jsonschema:"up to 5 Medium tags of at most 25 characters each; entered in Medium's publish dialog, not in the text"`
}

type importArticleInput struct {
	ID string `json:"id" jsonschema:"article id from medium_get_articles or medium_search_articles"`
}

type draftIDInput struct {
	ID string `json:"id" jsonschema:"draft id from medium_create_draft or medium_list_drafts"`
}

type updateDraftInput struct {
	ID      string   `json:"id" jsonschema:"draft id from medium_create_draft or medium_list_drafts"`
	Title   *string  `json:"title,omitempty" jsonschema:"new title on a single line, at most 200 characters; omit to keep the title"`
	Content *string  `json:"content,omitempty" jsonschema:"new article body in Markdown, at most 1 MiB, replacing the whole body; omit to keep the body"`
	Tags    []string `json:"tags,omitempty" jsonschema:"new list of up to 5 Medium tags replacing the old list; [] removes all tags; omit to keep the tags"`
}

type deletedOutput struct {
	ID      string `json:"id"`
	Deleted bool   `json:"deleted"`
	Note    string `json:"note"`
}

type noInput struct{}

type draftSummary struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Tags      []string `json:"tags,omitempty"`
	CreatedAt string   `json:"created_at" jsonschema:"RFC 3339 time"`
	UpdatedAt string   `json:"updated_at" jsonschema:"RFC 3339 time"`
	Diagrams  []string `json:"diagrams,omitempty" jsonschema:"diagram images the text mentions; save each with medium_save_diagram"`
}

type draftsOutput struct {
	Count  int            `json:"count"`
	Drafts []draftSummary `json:"drafts"`
}

type draftOutput struct {
	draftSummary
	Content string `json:"content" jsonschema:"article body in Markdown"`
}

func (s *Server) addDraftTools() {
	additive, closedWorld := false, false
	addTool(s, &sdk.Tool{
		Name: "medium_create_draft",
		Description: "Save a new Markdown draft in its own folder on this computer. Mark each diagram with <<name.excalidraw.png>> and then draw it with medium_save_diagram. " +
			"Existing drafts are never changed, and nothing is sent to Medium.",
		Annotations: &sdk.ToolAnnotations{DestructiveHint: &additive, OpenWorldHint: &closedWorld},
	}, s.createDraft)
	openWorld := true
	addTool(s, &sdk.Tool{
		Name: "medium_import_article",
		Description: "Save an article of the configured feed as a new local Markdown draft, with its tags, so that it can be edited and published again by hand. " +
			"Needs the whole story in the feed (has_full_text); member-only stories cannot be imported. Nothing is sent to Medium.",
		Annotations: &sdk.ToolAnnotations{DestructiveHint: &additive, OpenWorldHint: &openWorld},
	}, s.importArticle)
	idempotent, destructive := true, true
	addTool(s, &sdk.Tool{
		Name: "medium_update_draft",
		Description: "Change the title, body or tags of a saved draft; fields left out are kept. " +
			"The body is replaced as a whole, so read the draft first. Nothing is sent to Medium.",
		Annotations: &sdk.ToolAnnotations{DestructiveHint: &destructive, IdempotentHint: idempotent, OpenWorldHint: &closedWorld},
	}, s.updateDraft)
	addTool(s, &sdk.Tool{
		Name: "medium_delete_draft",
		Description: "Delete a saved draft from the drafts list. Its folder, with the images, is moved to the .trash folder of the drafts directory, " +
			"from where the user can restore it by hand. Stories on Medium are not affected.",
		Annotations: &sdk.ToolAnnotations{DestructiveHint: &destructive, IdempotentHint: false, OpenWorldHint: &closedWorld},
	}, s.deleteDraft)
	addTool(s, &sdk.Tool{
		Name:        "medium_list_drafts",
		Description: "List the drafts saved on this computer, most recently updated first.",
		Annotations: readOnly(false),
	}, s.listDrafts)
	addTool(s, &sdk.Tool{
		Name:        "medium_read_draft",
		Description: "Read one saved draft by id.",
		Annotations: readOnly(false),
	}, s.readDraft)
}

func (s *Server) createDraft(ctx context.Context, in createDraftInput) (draftSummary, error) {
	draft, err := s.drafts.CreateDraft(ctx, in.Title, in.Content, in.Tags)
	return toDraftSummary(draft), err
}

func (s *Server) importArticle(ctx context.Context, in importArticleInput) (draftSummary, error) {
	draft, err := s.imports.ImportArticle(ctx, in.ID)
	return toDraftSummary(draft), err
}

func (s *Server) listDrafts(ctx context.Context, _ noInput) (draftsOutput, error) {
	drafts, err := s.drafts.ListDrafts(ctx)
	out := draftsOutput{Count: len(drafts), Drafts: make([]draftSummary, 0, len(drafts))}
	for _, draft := range drafts {
		out.Drafts = append(out.Drafts, toDraftSummary(draft))
	}
	return out, err
}

func (s *Server) readDraft(ctx context.Context, in draftIDInput) (draftOutput, error) {
	draft, err := s.drafts.GetDraft(ctx, in.ID)
	return draftOutput{draftSummary: toDraftSummary(draft), Content: draft.Content}, err
}

func (s *Server) updateDraft(ctx context.Context, in updateDraftInput) (draftSummary, error) {
	change := domain.DraftChange{Title: in.Title, Content: in.Content}
	if in.Tags != nil {
		change.Tags = &in.Tags
	}
	draft, err := s.drafts.UpdateDraft(ctx, in.ID, change)
	return toDraftSummary(draft), err
}

func (s *Server) deleteDraft(ctx context.Context, in draftIDInput) (deletedOutput, error) {
	if err := s.drafts.DeleteDraft(ctx, in.ID); err != nil {
		return deletedOutput{}, err
	}
	return deletedOutput{ID: in.ID, Deleted: true, Note: "moved to the .trash folder of the drafts directory"}, nil
}

func toDraftSummary(draft domain.Draft) draftSummary {
	return draftSummary{
		ID:        draft.ID,
		Title:     draft.Title,
		Tags:      draft.Tags,
		CreatedAt: formatTime(draft.CreatedAt),
		UpdatedAt: formatTime(draft.UpdatedAt),
		Diagrams:  draft.DiagramFiles(),
	}
}
