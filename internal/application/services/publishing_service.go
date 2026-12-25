package services

import (
	"context"
	"fmt"
	"strings"

	"github.com/vinaycharlie01/mediumpilot/internal/application/ports"
	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

// MediumEditorURL is the page where the user writes a new Medium story.
const MediumEditorURL = "https://medium.com/new-story"

// PreparedDraft is a draft in the form the user pastes into Medium. It is not
// published: only the user can do that, on Medium's website.
type PreparedDraft struct {
	DraftID   string
	Title     string
	Markdown  string
	WordCount int
	NextSteps []string
}

// PublishingService hands drafts over to the user for manual publishing.
type PublishingService struct {
	drafts    ports.DraftRepository
	browser   ports.Browser
	clipboard ports.Clipboard
}

// NewPublishingService returns a service that reads drafts and uses the user's
// browser and clipboard.
func NewPublishingService(drafts ports.DraftRepository, browser ports.Browser, clipboard ports.Clipboard) *PublishingService {
	return &PublishingService{drafts: drafts, browser: browser, clipboard: clipboard}
}

// PrepareDraft returns the text to paste and the steps left to the user. It
// changes nothing.
func (s *PublishingService) PrepareDraft(ctx context.Context, id string) (PreparedDraft, error) {
	draft, err := loadDraft(ctx, s.drafts, id)
	if err != nil {
		return PreparedDraft{}, err
	}
	return PreparedDraft{
		DraftID:   draft.ID,
		Title:     draft.Title,
		Markdown:  withTitle(draft),
		WordCount: len(strings.Fields(draft.Content)),
		NextSteps: []string{
			"Copy the prepared draft to the clipboard.",
			"Open the Medium editor and sign in if asked.",
			"Paste the text and check headings, links, images and code blocks: Medium may show Markdown syntax literally.",
			"Review the story and publish it yourself on Medium.",
		},
	}, nil
}

// CopyDraftToClipboard prepares a draft and puts its Markdown on the clipboard.
func (s *PublishingService) CopyDraftToClipboard(ctx context.Context, id string) (PreparedDraft, error) {
	prepared, err := s.PrepareDraft(ctx, id)
	if err != nil {
		return PreparedDraft{}, err
	}
	if err := s.clipboard.Copy(ctx, prepared.Markdown); err != nil {
		return PreparedDraft{}, fmt.Errorf("copy draft: %w", err)
	}
	return prepared, nil
}

// OpenMediumEditor opens the Medium editor in the user's browser.
func (s *PublishingService) OpenMediumEditor(ctx context.Context) error {
	if err := s.browser.Open(ctx, MediumEditorURL); err != nil {
		return fmt.Errorf("open medium editor: %w", err)
	}
	return nil
}

// withTitle puts the title on top, unless the author already did.
func withTitle(draft domain.Draft) string {
	heading := "# " + draft.Title
	content := strings.TrimLeft(draft.Content, "\r\n")
	first, _, _ := strings.Cut(content, "\n")
	if strings.TrimSpace(first) == heading {
		return content
	}
	return heading + "\n\n" + content
}
