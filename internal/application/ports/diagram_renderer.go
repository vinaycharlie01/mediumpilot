package ports

import (
	"context"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

// DiagramRenderer turns a diagram's source into a picture.
type DiagramRenderer interface {
	// Render draws Excalidraw elements given as JSON. It returns a
	// domain.ValidationError for elements it cannot read.
	Render(ctx context.Context, elements string) (domain.Diagram, error)
}
