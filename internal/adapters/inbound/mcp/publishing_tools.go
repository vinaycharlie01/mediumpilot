package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vinaycharlie01/mediumpilot/internal/application/services"
)

type preparedOutput struct {
	DraftID   string   `json:"draft_id"`
	Title     string   `json:"title"`
	Markdown  string   `json:"markdown" jsonschema:"text to paste into Medium, with the title on top"`
	Tags      []string `json:"tags,omitempty" jsonschema:"tags to enter in Medium's publish dialog"`
	WordCount int      `json:"word_count"`
	Diagrams  []string `json:"diagrams,omitempty" jsonschema:"image files in the draft's folder that the text mentions"`
	Missing   []string `json:"missing_diagrams,omitempty" jsonschema:"mentioned in the text but not drawn yet; save each with medium_save_diagram"`
	Published bool     `json:"published" jsonschema:"always false: only the user can publish, on Medium's website"`
	NextSteps []string `json:"next_steps"`
}

type copiedOutput struct {
	DraftID   string   `json:"draft_id"`
	Copied    bool     `json:"copied"`
	Missing   []string `json:"missing_diagrams,omitempty" jsonschema:"mentioned in the text but not drawn yet; save each with medium_save_diagram"`
	Published bool     `json:"published" jsonschema:"always false: only the user can publish, on Medium's website"`
	NextSteps []string `json:"next_steps"`
}

type openedOutput struct {
	URL     string `json:"url"`
	Message string `json:"message"`
}

func (s *Server) addPublishingTools() {
	addTool(s, &sdk.Tool{
		Name:        "medium_prepare_publish",
		Description: "Prepare a saved draft for manual publishing: returns the final Markdown and the steps left to the user. Does not publish.",
		Annotations: readOnly(false),
	}, s.preparePublish)
	closedWorld := false
	addTool(s, &sdk.Tool{
		Name:        "medium_copy_draft",
		Description: "Copy a prepared draft to the clipboard, replacing what is there. Use only when the user asks for it.",
		Annotations: &sdk.ToolAnnotations{IdempotentHint: true, OpenWorldHint: &closedWorld},
	}, s.copyDraft)
	additive := false
	addTool(s, &sdk.Tool{
		Name:        "medium_open_editor",
		Description: "Open the Medium editor in the user's browser, where the user pastes, reviews and publishes. Uses the browser's own Medium login.",
		Annotations: &sdk.ToolAnnotations{DestructiveHint: &additive},
	}, s.openEditor)
}

func (s *Server) preparePublish(ctx context.Context, in draftIDInput) (preparedOutput, error) {
	prepared, err := s.publishing.PrepareDraft(ctx, in.ID)
	return preparedOutput{
		DraftID:   prepared.DraftID,
		Title:     prepared.Title,
		Markdown:  prepared.Markdown,
		Tags:      prepared.Tags,
		WordCount: prepared.WordCount,
		Diagrams:  prepared.Diagrams,
		Missing:   prepared.MissingDiagrams,
		NextSteps: prepared.NextSteps,
	}, err
}

func (s *Server) copyDraft(ctx context.Context, in draftIDInput) (copiedOutput, error) {
	prepared, err := s.publishing.CopyDraftToClipboard(ctx, in.ID)
	return copiedOutput{DraftID: prepared.DraftID, Copied: err == nil, Missing: prepared.MissingDiagrams, NextSteps: prepared.NextSteps}, err
}

func (s *Server) openEditor(ctx context.Context, _ noInput) (openedOutput, error) {
	return openedOutput{
		URL:     services.MediumEditorURL,
		Message: "The browser was asked to open the Medium editor. Nothing has been published.",
	}, s.publishing.OpenMediumEditor(ctx)
}
