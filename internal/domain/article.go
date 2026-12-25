package domain

import (
	"net/url"
	"strings"
	"time"
)

// Article is one entry of a Medium feed. Description is a plain-text excerpt,
// because a feed does not promise the full article.
type Article struct {
	ID          string
	Title       string
	URL         string
	Description string
	PublishedAt time.Time // zero when the feed gives no usable date
	Author      string
}

// Validate reports whether the article has what is needed to identify and open it.
func (a Article) Validate() error {
	if strings.TrimSpace(a.ID) == "" {
		return invalid("article id", "must not be empty")
	}
	if strings.TrimSpace(a.Title) == "" {
		return invalid("article title", "must not be empty")
	}
	u, err := url.Parse(a.URL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return invalid("article url", "must be an absolute http or https URL")
	}
	return nil
}

// Matches reports whether every word of query occurs, ignoring case, in the
// title, description or author. A blank query matches nothing.
func (a Article) Matches(query string) bool {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return false
	}
	text := strings.ToLower(a.Title + "\n" + a.Description + "\n" + a.Author)
	for _, word := range words {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}
