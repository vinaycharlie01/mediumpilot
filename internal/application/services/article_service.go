// Package services implements MediumPilot's use cases on top of the ports.
package services

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/vinaycharlie01/mediumpilot/internal/application/ports"
	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

const (
	// DefaultArticleLimit applies when the caller passes no limit.
	DefaultArticleLimit = 10
	// MaxArticleLimit is the largest limit a caller may ask for.
	MaxArticleLimit = 50

	maxQueryRunes     = 200
	maxArticleIDBytes = 200
)

// ArticleService reads articles.
type ArticleService struct {
	repository ports.ArticleRepository
}

// NewArticleService returns a service that reads from repository.
func NewArticleService(repository ports.ArticleRepository) *ArticleService {
	return &ArticleService{repository: repository}
}

// ListArticles returns the latest articles. A limit of 0 means the default.
func (s *ArticleService) ListArticles(ctx context.Context, limit int) ([]domain.Article, error) {
	limit, err := articleLimit(limit)
	if err != nil {
		return nil, err
	}
	articles, err := s.repository.List(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("list articles: %w", err)
	}
	return articles, nil
}

// GetArticle returns the article with the given ID.
func (s *ArticleService) GetArticle(ctx context.Context, id string) (domain.Article, error) {
	id = strings.TrimSpace(id)
	if id == "" || len(id) > maxArticleIDBytes {
		return domain.Article{}, &domain.ValidationError{Field: "article id", Reason: "must be an id returned by the article list"}
	}
	article, err := s.repository.Get(ctx, id)
	if err != nil {
		return domain.Article{}, fmt.Errorf("get article: %w", err)
	}
	return *article, nil
}

// SearchArticles returns the articles that contain every word of query.
func (s *ArticleService) SearchArticles(ctx context.Context, query string, limit int) ([]domain.Article, error) {
	query = strings.TrimSpace(query)
	if query == "" || utf8.RuneCountInString(query) > maxQueryRunes {
		return nil, &domain.ValidationError{Field: "query", Reason: fmt.Sprintf("must have 1 to %d characters", maxQueryRunes)}
	}
	limit, err := articleLimit(limit)
	if err != nil {
		return nil, err
	}
	articles, err := s.repository.Search(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("search articles: %w", err)
	}
	return articles, nil
}

func articleLimit(limit int) (int, error) {
	if limit == 0 {
		return DefaultArticleLimit, nil
	}
	if limit < 0 || limit > MaxArticleLimit {
		return 0, &domain.ValidationError{Field: "limit", Reason: fmt.Sprintf("must be between 1 and %d", MaxArticleLimit)}
	}
	return limit, nil
}
