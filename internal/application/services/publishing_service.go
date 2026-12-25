package services

import (
	"context"
	"fmt"
	"slices"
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
	Tags      []string // for Medium's publish dialog; not part of the text
	WordCount int
	NextSteps []string

	Diagrams        []string // image files in the draft's folder that the text mentions
	MissingDiagrams []string // mentioned, but not drawn yet
}

// PublishingService hands drafts over to the user for manual publishing.
type PublishingService struct {
	drafts    ports.DraftRepository
	images    ports.ImageRepository
	browser   ports.Browser
	clipboard ports.Clipboard
}

// NewPublishingService returns a service that reads drafts with their images and
// uses the user's browser and clipboard.
func NewPublishingService(drafts ports.DraftRepository, images ports.ImageRepository, browser ports.Browser, clipboard ports.Clipboard) *PublishingService {
	return &PublishingService{drafts: drafts, images: images, browser: browser, clipboard: clipboard}
}

// PrepareDraft returns the text to paste and the steps left to the user. It
// changes nothing.
func (s *PublishingService) PrepareDraft(ctx context.Context, id string) (PreparedDraft, error) {
	draft, err := loadDraft(ctx, s.drafts, id)
	if err != nil {
		return PreparedDraft{}, err
	}
	diagrams, missing, err := s.diagrams(ctx, draft)
	if err != nil {
		return PreparedDraft{}, err
	}
	var steps []string
	if len(missing) > 0 {
		steps = append(steps, "First draw and save the missing diagrams: "+strings.Join(missing, ", ")+".")
	}
	steps = append(steps,
		"Copy the prepared draft to the clipboard.",
		"Open the Medium editor and sign in if asked.",
		"Paste into the story body: the draft is copied as formatted text. Check headings, links, images and code blocks; "+
			"to embed a video, put the cursor at the end of its link on its own line and press Enter.",
	)
	if len(diagrams) > 0 {
		steps = append(steps, "Replace each <<name.excalidraw.png>> line with the image of that name: open the folder "+draft.ID+
			" in the drafts directory and drag the file into the story, then delete the line.")
	}
	if len(draft.Tags) > 0 {
		steps = append(steps, "In Medium's publish dialog, add the tags: "+strings.Join(draft.Tags, ", ")+".")
	}
	steps = append(steps, "Review the story and publish it yourself on Medium.")
	return PreparedDraft{
		DraftID:   draft.ID,
		Title:     draft.Title,
		Markdown:  withTitle(draft),
		Tags:      draft.Tags,
		WordCount: len(strings.Fields(draft.Content)),
		NextSteps: steps,

		Diagrams:        diagrams,
		MissingDiagrams: missing,
	}, nil
}

// diagrams splits the diagrams that the draft mentions into drawn and missing ones.
func (s *PublishingService) diagrams(ctx context.Context, draft domain.Draft) (drawn, missing []string, err error) {
	mentioned := draft.DiagramFiles()
	if len(mentioned) == 0 {
		return nil, nil, nil
	}
	images, err := s.images.ListImages(ctx, draft.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("list images: %w", err)
	}
	for _, file := range mentioned {
		if slices.Contains(images, file) {
			drawn = append(drawn, file)
		} else {
			missing = append(missing, file)
		}
	}
	return drawn, missing, nil
}

// CopyDraftToClipboard prepares a draft and puts it on the clipboard. The
// clipboard adapter chooses the formats, such as rich text for Medium.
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
