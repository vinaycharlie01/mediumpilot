package mcp

import (
	"context"
	"encoding/json"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

type saveDiagramInput struct {
	DraftID  string `json:"draft_id" jsonschema:"id of the draft the diagram belongs to"`
	Name     string `json:"name" jsonschema:"name used in the draft's marker, such as request-flow for <<request-flow.excalidraw.png>>; lower-case letters, digits and hyphens"`
	Elements any    `json:"elements" jsonschema:"all Excalidraw elements of the finished diagram, as a JSON list or a string holding one: the same elements as for the Excalidraw create_view tool, or the content of an .excalidraw file"`
}

type savedDiagramOutput struct {
	DraftID  string   `json:"draft_id"`
	File     string   `json:"file" jsonschema:"PNG file in the draft's folder"`
	Marker   string   `json:"marker" jsonschema:"text that stands for the picture in the draft"`
	InDraft  bool     `json:"in_draft" jsonschema:"whether the draft contains the marker; if not, add it with medium_update_draft"`
	Width    int      `json:"width"`
	Height   int      `json:"height"`
	Warnings []string `json:"warnings,omitempty" jsonschema:"what could not be drawn as asked"`
}

func (s *Server) addDiagramTools() {
	replaces, closedWorld := true, false
	addTool(s, &sdk.Tool{
		Name: "medium_save_diagram",
		Description: "Draw an Excalidraw diagram as a high-resolution PNG and save it in the draft's folder, for a <<name.excalidraw.png>> marker in the draft. " +
			"Send every element of the finished diagram. Saving the same name again replaces the picture. Nothing is sent to Medium.",
		Annotations: &sdk.ToolAnnotations{DestructiveHint: &replaces, IdempotentHint: true, OpenWorldHint: &closedWorld},
	}, s.saveDiagram)
}

func (s *Server) saveDiagram(ctx context.Context, in saveDiagramInput) (savedDiagramOutput, error) {
	// Models send the list either as JSON or as a string that holds JSON.
	elements, ok := in.Elements.(string)
	if !ok {
		data, err := json.Marshal(in.Elements)
		if err != nil {
			return savedDiagramOutput{}, &domain.ValidationError{Field: "diagram elements", Reason: "must be JSON"}
		}
		elements = string(data)
	}
	saved, err := s.diagrams.SaveDiagram(ctx, in.DraftID, in.Name, elements)
	return savedDiagramOutput{
		DraftID:  in.DraftID,
		File:     saved.File,
		Marker:   saved.Marker,
		InDraft:  saved.InDraft,
		Width:    saved.Width,
		Height:   saved.Height,
		Warnings: saved.Warnings,
	}, err
}
