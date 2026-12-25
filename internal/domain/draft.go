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

// Medium's limits on tags: a story has at most five, and Medium's API ignored
// tags longer than 25 characters.
const (
	MaxTags     = 5
	MaxTagRunes = 25
)

// An ID doubles as a filename in the filesystem adapter, so it allows no dots,
// separators or upper case (some filesystems ignore case).
var draftIDPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Draft is a Markdown article that is stored locally and not yet published.
type Draft struct {
	ID        string
	Title     string
	Content   string
	Tags      []string // entered in Medium's publish dialog, not in the text
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewDraft builds a valid draft created at the given time. Tags are tidied
// with NormalizeTags.
func NewDraft(id, title, content string, tags []string, at time.Time) (Draft, error) {
	at = at.UTC()
	draft := Draft{
		ID:        id,
		Title:     strings.TrimSpace(title),
		Content:   content,
		Tags:      NormalizeTags(tags),
		CreatedAt: at,
		UpdatedAt: at,
	}
	if err := draft.Validate(); err != nil {
		return Draft{}, err
	}
	return draft, nil
}

// DraftChange lists the fields to replace in a draft; a nil field is kept.
// A non-nil empty Tags clears the tags.
type DraftChange struct {
	Title   *string
	Content *string
	Tags    *[]string
}

// Revise returns the draft with change applied. The ID and creation time stay;
// the update time becomes at, or the creation time if the clock went back.
func (d Draft) Revise(change DraftChange, at time.Time) (Draft, error) {
	if change.Title == nil && change.Content == nil && change.Tags == nil {
		return Draft{}, invalid("draft change", "must set the title, the content or the tags")
	}
	revised := d
	if change.Title != nil {
		revised.Title = strings.TrimSpace(*change.Title)
	}
	if change.Content != nil {
		revised.Content = *change.Content
	}
	if change.Tags != nil {
		revised.Tags = NormalizeTags(*change.Tags)
	}
	revised.UpdatedAt = at.UTC()
	if revised.UpdatedAt.Before(d.CreatedAt) {
		revised.UpdatedAt = d.CreatedAt
	}
	if err := revised.Validate(); err != nil {
		return Draft{}, err
	}
	return revised, nil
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
	if err := validateTags(d.Tags); err != nil {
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

// NormalizeTags trims each tag, collapses inner spaces, and drops empty tags
// and repeats, which Medium ignores, keeping the first spelling. It returns nil
// for no tags.
func NormalizeTags(tags []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, tag := range tags {
		tag = strings.Join(strings.Fields(tag), " ")
		key := strings.ToLower(tag)
		if tag == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, tag)
	}
	return out
}

func validateTags(tags []string) error {
	if len(tags) > MaxTags {
		return invalid("draft tags", fmt.Sprintf("must be at most %d, as on Medium", MaxTags))
	}
	for _, tag := range tags {
		if !utf8.ValidString(tag) || strings.ContainsFunc(tag, unicode.IsControl) || strings.ContainsAny(tag, ",\"") {
			return invalid("draft tags", "must be plain text without commas, quotes or control characters")
		}
		if utf8.RuneCountInString(tag) > MaxTagRunes {
			return invalid("draft tags", fmt.Sprintf("must each be at most %d characters", MaxTagRunes))
		}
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
