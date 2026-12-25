// Package ports declares what the application needs from the outside world.
// The interfaces live here, next to their consumer, so that infrastructure
// depends on the application and not the other way round.
package ports

import (
	"context"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

// ArticleRepository reads articles from a read-only source. An implementation
// covers only what its source returns, which for RSS is the most recent posts.
type ArticleRepository interface {
	// List returns at most limit articles in the order of the source.
	List(ctx context.Context, limit int) ([]domain.Article, error)
	// Get returns domain.ErrArticleNotFound when the source has no such article.
	Get(ctx context.Context, id string) (*domain.Article, error)
	// Search returns at most limit articles for which Article.Matches is true.
	Search(ctx context.Context, query string, limit int) ([]domain.Article, error)
}
