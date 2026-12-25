package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

type createDraftInput struct {
	Title   string `json:"title" jsonschema:"title on a single line, at most 200 characters"`
	Content string `json:"content" jsonschema:"article body in Markdown, at most 1 MiB"`
}

type draftIDInput struct {
	ID string `json:"id" jsonschema:"draft id from medium_create_draft or medium_list_drafts"`
}

type noInput struct{}

type draftSummary struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	CreatedAt string `json:"created_at" jsonschema:"RFC 3339 time"`
	UpdatedAt string `json:"updated_at" jsonschema:"RFC 3339 time"`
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
		Name:        "medium_create_draft",
		Description: "Save a new Markdown draft on this computer. Existing drafts are never changed, and nothing is sent to Medium.",
		Annotations: &sdk.ToolAnnotations{DestructiveHint: &additive, OpenWorldHint: &closedWorld},
	}, s.createDraft)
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
	draft, err := s.drafts.CreateDraft(ctx, in.Title, in.Content)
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

func toDraftSummary(draft domain.Draft) draftSummary {
	return draftSummary{
		ID:        draft.ID,
		Title:     draft.Title,
		CreatedAt: formatTime(draft.CreatedAt),
		UpdatedAt: formatTime(draft.UpdatedAt),
	}
}
