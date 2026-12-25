package mcp

import (
	"context"
	"errors"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

// messages holds what a client may read about each known condition.
var messages = []struct {
	err  error
	text string
}{
	// Timeouts come first: they arrive wrapped in the feed error.
	{context.DeadlineExceeded, "the operation timed out; try again"},
	{context.Canceled, "the operation was cancelled"},
	{domain.ErrArticleNotFound, "article not found; the feed holds recent posts only, so list the articles to see valid ids"},
	{domain.ErrArticleNoContent, "the feed carries only an excerpt of this article, as for member-only stories, so it cannot be imported; copy the text from Medium instead"},
	{domain.ErrDraftNotFound, "draft not found; list the drafts to see valid ids"},
	{domain.ErrDraftExists, "a draft with this id already exists and was not changed; try again"},
	{domain.ErrDraftCorrupt, "the draft file is damaged or too large to read"},
	{domain.ErrFeedNotConfigured, "no Medium feed is configured; set MEDIUMPILOT_USERNAME, MEDIUMPILOT_PUBLICATION, MEDIUMPILOT_TOPIC or MEDIUMPILOT_FEED_URL and restart the server"},
	{domain.ErrFeedUnavailable, "the Medium feed could not be read; check the configured name or try again later"},
	{domain.ErrURLNotAllowed, "this URL is not allowed"},
	{domain.ErrUnsupportedPlatform, "this action is not supported on this operating system; do it by hand"},
}

var errInternal = errors.New("internal error; see the server log")

// clientError replaces err with a message that is safe to show. The SDK sends
// the error text to the client, and a wrapped error can hold filesystem paths.
func clientError(err error) error {
	var validation *domain.ValidationError
	if errors.As(err, &validation) {
		return validation
	}
	for _, message := range messages {
		if errors.Is(err, message.err) {
			return errors.New(message.text)
		}
	}
	return errInternal
}
