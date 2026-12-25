package ports

import "context"

// ImageRepository keeps the pictures of a draft in the same place as its text.
type ImageRepository interface {
	// SaveImage stores a PNG under a name from domain.DiagramFile. It replaces
	// an image of that name, because a diagram is usually redrawn a few times.
	// It returns domain.ErrDraftNotFound when there is no such draft.
	SaveImage(ctx context.Context, draftID, file string, png []byte) error
	// ListImages returns the names of a draft's images.
	ListImages(ctx context.Context, draftID string) ([]string, error)
}
