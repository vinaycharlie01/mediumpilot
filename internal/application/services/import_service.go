package services

import (
	"context"
	"fmt"
	"strings"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

// ImportService turns articles of the feed into local drafts, so that a
// published story can be edited and published again by hand.
type ImportService struct {
	articles *ArticleService
	drafts   *DraftService
}

// NewImportService returns a service that reads with articles and saves with drafts.
func NewImportService(articles *ArticleService, drafts *DraftService) *ImportService {
	return &ImportService{articles: articles, drafts: drafts}
}

// ImportArticle saves the article with the given ID as a new draft, with its
// full text and tags. It fails with domain.ErrArticleNoContent when the feed
// has only an excerpt, rather than saving an incomplete story.
func (s *ImportService) ImportArticle(ctx context.Context, id string) (domain.Draft, error) {
	article, err := s.articles.GetArticle(ctx, id)
	if err != nil {
		return domain.Draft{}, err
	}
	if strings.TrimSpace(article.Content) == "" {
		return domain.Draft{}, fmt.Errorf("import article: %w", domain.ErrArticleNoContent)
	}
	tags := domain.NormalizeTags(article.Tags)
	tags = tags[:min(len(tags), domain.MaxTags)]
	draft, err := s.drafts.CreateDraft(ctx, article.Title, article.Content, tags)
	if err != nil {
		return domain.Draft{}, fmt.Errorf("import article: %w", err)
	}
	return draft, nil
}
