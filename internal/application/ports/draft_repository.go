package ports

import (
	"context"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

// DraftRepository stores drafts.
type DraftRepository interface {
	// Create returns domain.ErrDraftExists rather than replace a draft.
	Create(ctx context.Context, draft domain.Draft) error
	// Get returns domain.ErrDraftNotFound when there is no such draft.
	Get(ctx context.Context, id string) (*domain.Draft, error)
	// List returns every readable draft, most recently updated first.
	List(ctx context.Context) ([]domain.Draft, error)
}
