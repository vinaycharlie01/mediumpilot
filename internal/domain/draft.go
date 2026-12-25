package domain

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Limits on a draft. They bound memory and disk use for input that arrives from
// a model, and are far above any real article.
const (
	MaxTitleRunes   = 200
	MaxContentBytes = 1 << 20
	maxDraftIDBytes = 100
	maxSlugBytes    = 50
)

// An ID doubles as a filename in the filesystem adapter, so it allows no dots,
// separators or upper case (some filesystems ignore case).
var draftIDPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Draft is a Markdown article that is stored locally and not yet published.
type Draft struct {
	ID        string
	Title     string
	Content   string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewDraft builds a valid draft created at the given time.
func NewDraft(id, title, content string, at time.Time) (Draft, error) {
	at = at.UTC()
	draft := Draft{
		ID:        id,
		Title:     strings.TrimSpace(title),
		Content:   content,
		CreatedAt: at,
		UpdatedAt: at,
	}
	if err := draft.Validate(); err != nil {
		return Draft{}, err
	}
	return draft, nil
}

// Validate checks every invariant of a draft.
func (d Draft) Validate() error {
	if err := ValidateDraftID(d.ID); err != nil {
		return err
	}
	if err := validateTitle(d.Title); err != nil {
		return err
	}
	if err := validateContent(d.Content); err != nil {
		return err
	}
	if d.CreatedAt.IsZero() {
		return invalid("draft created time", "must be set")
	}
	if d.UpdatedAt.Before(d.CreatedAt) {
		return invalid("draft updated time", "must not be before the created time")
	}
	return nil
}

// ValidateDraftID checks an ID that came from outside.
func ValidateDraftID(id string) error {
	if len(id) > maxDraftIDBytes || !draftIDPattern.MatchString(id) {
		return invalid("draft id", "must be lower-case letters, digits and single hyphens")
	}
	return nil
}

// NewDraftID builds a readable ID: date, slug of the title, suffix. The suffix
// keeps two drafts with one title apart on the same day.
func NewDraftID(title string, at time.Time, suffix string) string {
	return at.UTC().Format("20060102") + "-" + slug(title) + "-" + suffix
}

func slug(title string) string {
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(title) {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			gap = true
			continue
		}
		if gap && b.Len() > 0 {
			b.WriteByte('-')
		}
		gap = false
		if b.Len() >= maxSlugBytes {
			break
		}
		b.WriteRune(r)
	}
	if s := strings.Trim(b.String(), "-"); s != "" {
		return s
	}
	return "draft" // titles without ASCII letters or digits
}

func validateTitle(title string) error {
	if strings.TrimSpace(title) == "" {
		return invalid("draft title", "must not be empty")
	}
	if !utf8.ValidString(title) {
		return invalid("draft title", "must be valid UTF-8")
	}
	if utf8.RuneCountInString(title) > MaxTitleRunes {
		return invalid("draft title", fmt.Sprintf("must be at most %d characters", MaxTitleRunes))
	}
	if strings.ContainsFunc(title, unicode.IsControl) {
		return invalid("draft title", "must be a single line without control characters")
	}
	return nil
}

func validateContent(content string) error {
	if strings.TrimSpace(content) == "" {
		return invalid("draft content", "must not be empty")
	}
	if len(content) > MaxContentBytes {
		return invalid("draft content", fmt.Sprintf("must be at most %d bytes", MaxContentBytes))
	}
	if !utf8.ValidString(content) {
		return invalid("draft content", "must be valid UTF-8")
	}
	return nil
}
