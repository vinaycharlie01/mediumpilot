// Package medium reads articles from a Medium RSS feed. RSS is read-only and
// returns recent posts only, often as excerpts. No Medium API is involved.
package medium

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/mmcdole/gofeed"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

const (
	maxFeedBytes        = 10 << 20 // far above a normal feed; bounds memory
	maxRedirects        = 5
	maxDescriptionRunes = 4000
	maxFieldRunes       = 500
	userAgent           = "mediumpilot"
)

// Medium's item GUIDs look like https://medium.com/p/0123456789ab.
var postIDPattern = regexp.MustCompile(`^[0-9a-f]{8,16}$`)

// RSSRepository reads one feed. Every call fetches the feed again.
type RSSRepository struct {
	feedURL string
	client  *http.Client
	logger  *slog.Logger
}

// NewRSSRepository returns a repository for feedURL, which comes from one of the
// *FeedURL functions. With an empty feedURL every call returns
// domain.ErrFeedNotConfigured, so that drafts work without a feed.
func NewRSSRepository(feedURL string, timeout time.Duration, logger *slog.Logger) *RSSRepository {
	return &RSSRepository{
		feedURL: feedURL,
		client:  &http.Client{Timeout: timeout, CheckRedirect: checkRedirect},
		logger:  logger,
	}
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("too many redirects")
	}
	if req.URL.Scheme != "https" {
		return errors.New("redirect to a URL that is not https")
	}
	return nil
}

// List returns at most limit articles in feed order.
func (r *RSSRepository) List(ctx context.Context, limit int) ([]domain.Article, error) {
	articles, err := r.fetch(ctx)
	if err != nil {
		return nil, err
	}
	return articles[:min(limit, len(articles))], nil
}

// Get returns the article with the given ID if the feed still contains it.
func (r *RSSRepository) Get(ctx context.Context, id string) (*domain.Article, error) {
	articles, err := r.fetch(ctx)
	if err != nil {
		return nil, err
	}
	for _, article := range articles {
		if article.ID == id {
			return &article, nil
		}
	}
	return nil, domain.ErrArticleNotFound
}

// Search returns at most limit articles of the feed that match query.
func (r *RSSRepository) Search(ctx context.Context, query string, limit int) ([]domain.Article, error) {
	articles, err := r.fetch(ctx)
	if err != nil {
		return nil, err
	}
	var found []domain.Article
	for _, article := range articles {
		if len(found) == limit {
			break
		}
		if article.Matches(query) {
			found = append(found, article)
		}
	}
	return found, nil
}

func (r *RSSRepository) fetch(ctx context.Context) ([]domain.Article, error) {
	if r.feedURL == "" {
		return nil, domain.ErrFeedNotConfigured
	}
	// A parser per call: gofeed does not document Parser as safe for concurrent use.
	parser := gofeed.NewParser()
	parser.Client = r.client
	parser.MaxByteSize = maxFeedBytes
	parser.UserAgent = userAgent

	feed, err := parser.ParseURLWithContext(r.feedURL, ctx)
	if err != nil {
		r.logger.WarnContext(ctx, "rss fetch failed", "error", err)
		return nil, fmt.Errorf("%w: %w", domain.ErrFeedUnavailable, err)
	}
	return r.articles(ctx, feed), nil
}

// articles skips entries that are not usable, so one bad item does not hide the rest.
func (r *RSSRepository) articles(ctx context.Context, feed *gofeed.Feed) []domain.Article {
	articles := make([]domain.Article, 0, len(feed.Items))
	for _, item := range feed.Items {
		article := toArticle(item)
		if err := article.Validate(); err != nil {
			r.logger.WarnContext(ctx, "rss item skipped", "error", err)
			continue
		}
		articles = append(articles, article)
	}
	return articles
}

func toArticle(item *gofeed.Item) domain.Article {
	body := item.Content
	if body == "" {
		body = item.Description
	}
	article := domain.Article{
		ID:          articleID(item),
		Title:       plainText(item.Title, maxFieldRunes),
		URL:         withoutTracking(item.Link),
		Description: plainText(body, maxDescriptionRunes),
	}
	if item.PublishedParsed != nil {
		article.PublishedAt = item.PublishedParsed.UTC()
	}
	if len(item.Authors) > 0 && item.Authors[0] != nil {
		article.Author = plainText(item.Authors[0].Name, maxFieldRunes)
	}
	return article
}

// articleID prefers Medium's own post ID and falls back to a stable hash.
func articleID(item *gofeed.Item) string {
	if id := path.Base(item.GUID); postIDPattern.MatchString(id) {
		return id
	}
	key := item.GUID
	if key == "" {
		key = withoutTracking(item.Link)
	}
	if key == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:8])
}

// withoutTracking removes the "source" parameter Medium adds to feed links.
func withoutTracking(link string) string {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return link
	}
	query := u.Query()
	query.Del("source")
	u.RawQuery = query.Encode()
	return u.String()
}
