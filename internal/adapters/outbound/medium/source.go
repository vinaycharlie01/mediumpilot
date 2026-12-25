package medium

import (
	"net/url"
	"regexp"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

const feedBaseURL = "https://medium.com/feed/"

// A name is one path segment, so it cannot add a path, query or host.
var namePattern = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9._-]*[A-Za-z0-9_-])?$`)

// UserFeedURL returns the feed of a user profile, given the name without "@".
func UserFeedURL(username string) (string, error) {
	return feedURL("username", "@", username)
}

// PublicationFeedURL returns the feed of a publication hosted on medium.com.
func PublicationFeedURL(slug string) (string, error) {
	return feedURL("publication", "", slug)
}

// TopicFeedURL returns the feed of a topic (tag).
func TopicFeedURL(tag string) (string, error) {
	return feedURL("topic", "tag/", tag)
}

// CustomFeedURL accepts a complete feed URL, which a publication on its own
// domain needs.
func CustomFeedURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return "", &domain.ValidationError{Field: "feed url", Reason: "must be an absolute https URL without credentials"}
	}
	return u.String(), nil
}

func feedURL(field, prefix, name string) (string, error) {
	if !namePattern.MatchString(name) {
		return "", &domain.ValidationError{Field: field, Reason: "must contain only letters, digits, dots, hyphens and underscores"}
	}
	return feedBaseURL + prefix + name, nil
}
