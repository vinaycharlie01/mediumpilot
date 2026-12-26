package services

import (
	"context"
	"fmt"
	"slices"

	"github.com/vinaycharlie01/mediumpilot/internal/application/ports"
	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

// SavedDiagram describes a picture that was stored next to its draft.
type SavedDiagram struct {
	File     string // name inside the draft's folder
	Marker   string // text that stands for the picture in the draft
	InDraft  bool   // the draft contains the marker
	Width    int
	Height   int
	Warnings []string
}

// DiagramService draws diagrams for drafts.
type DiagramService struct {
	drafts   ports.DraftRepository
	images   ports.ImageRepository
	renderer ports.DiagramRenderer
}

// NewDiagramService returns a service that draws with renderer and stores the
// result in images.
func NewDiagramService(drafts ports.DraftRepository, images ports.ImageRepository, renderer ports.DiagramRenderer) *DiagramService {
	return &DiagramService{drafts: drafts, images: images, renderer: renderer}
}

// SaveDiagram draws elements and stores the picture with the draft, replacing
// an earlier version of the same name.
func (s *DiagramService) SaveDiagram(ctx context.Context, draftID, name, elements string) (SavedDiagram, error) {
	file, err := domain.DiagramFile(name)
	if err != nil {
		return SavedDiagram{}, err
	}
	draft, err := loadDraft(ctx, s.drafts, draftID)
	if err != nil {
		return SavedDiagram{}, err
	}
	diagram, err := s.renderer.Render(ctx, elements)
	if err != nil {
		return SavedDiagram{}, fmt.Errorf("draw diagram: %w", err)
	}
	if err := s.images.SaveImage(ctx, draftID, file, diagram.PNG); err != nil {
		return SavedDiagram{}, fmt.Errorf("save diagram: %w", err)
	}
	return SavedDiagram{
		File:     file,
		Marker:   domain.DiagramMarker(file),
		InDraft:  slices.Contains(draft.DiagramFiles(), file),
		Width:    diagram.Width,
		Height:   diagram.Height,
		Warnings: diagram.Warnings,
	}, nil
}
