package mcp

import (
	"context"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

// summaryRunes keeps lists short; medium_get_article returns the whole excerpt.
const summaryRunes = 300

type listArticlesInput struct {
	Limit int `json:"limit,omitempty" jsonschema:"number of articles, 1 to 50; default 10"`
}

type getArticleInput struct {
	ID string `json:"id" jsonschema:"article id from medium_get_articles or medium_search_articles"`
}

type searchArticlesInput struct {
	Query string `json:"query" jsonschema:"words that must all occur in the title, excerpt or author"`
	Limit int    `json:"limit,omitempty" jsonschema:"number of articles, 1 to 50; default 10"`
}

type articleOutput struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	URL         string   `json:"url"`
	Author      string   `json:"author,omitempty"`
	Tags        []string `json:"tags,omitempty" jsonschema:"the story's Medium tags"`
	PublishedAt string   `json:"published_at,omitempty" jsonschema:"RFC 3339 time"`
	UpdatedAt   string   `json:"updated_at,omitempty" jsonschema:"RFC 3339 time of the last edit"`
	HasFullText bool     `json:"has_full_text" jsonschema:"whether the feed carries the whole story, which medium_import_article needs"`
	Excerpt     string   `json:"excerpt,omitempty" jsonschema:"plain text from the feed; may be incomplete"`
}

type articleDetailOutput struct {
	articleOutput
	Content string `json:"content,omitempty" jsonschema:"the whole story in Markdown, when the feed carries it"`
}

type articlesOutput struct {
	Count    int             `json:"count"`
	Articles []articleOutput `json:"articles"`
}

func (s *Server) addArticleTools() {
	addTool(s, &sdk.Tool{
		Name:        "medium_get_articles",
		Description: "Fetch the most recent articles from the configured Medium RSS feed, with short excerpts.",
		Annotations: readOnly(true),
	}, s.listArticles)
	addTool(s, &sdk.Tool{
		Name:        "medium_get_article",
		Description: "Retrieve one article of the configured feed by id, with its tags and, when the feed carries it, the whole story in Markdown. Member-only stories have an excerpt only.",
		Annotations: readOnly(true),
	}, s.getArticle)
	addTool(s, &sdk.Tool{
		Name:        "medium_search_articles",
		Description: "Search the recent articles in the configured feed. This does not search all of Medium.",
		Annotations: readOnly(true),
	}, s.searchArticles)
}

func (s *Server) listArticles(ctx context.Context, in listArticlesInput) (articlesOutput, error) {
	articles, err := s.articles.ListArticles(ctx, in.Limit)
	return toArticlesOutput(articles), err
}

func (s *Server) getArticle(ctx context.Context, in getArticleInput) (articleDetailOutput, error) {
	article, err := s.articles.GetArticle(ctx, in.ID)
	return articleDetailOutput{articleOutput: toArticleOutput(article), Content: article.Content}, err
}

func (s *Server) searchArticles(ctx context.Context, in searchArticlesInput) (articlesOutput, error) {
	articles, err := s.articles.SearchArticles(ctx, in.Query, in.Limit)
	return toArticlesOutput(articles), err
}

func toArticlesOutput(articles []domain.Article) articlesOutput {
	out := articlesOutput{Count: len(articles), Articles: make([]articleOutput, 0, len(articles))}
	for _, article := range articles {
		summary := toArticleOutput(article)
		if runes := []rune(summary.Excerpt); len(runes) > summaryRunes {
			summary.Excerpt = string(runes[:summaryRunes]) + "…"
		}
		out.Articles = append(out.Articles, summary)
	}
	return out
}

func toArticleOutput(article domain.Article) articleOutput {
	return articleOutput{
		ID:          article.ID,
		Title:       article.Title,
		URL:         article.URL,
		Author:      article.Author,
		Tags:        article.Tags,
		PublishedAt: formatTime(article.PublishedAt),
		UpdatedAt:   formatTime(article.UpdatedAt),
		HasFullText: article.Content != "",
		Excerpt:     article.Description,
	}
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}
