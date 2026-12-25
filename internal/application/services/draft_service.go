package services

import (
	"context"
	"fmt"
	"time"

	"github.com/vinaycharlie01/mediumpilot/internal/application/ports"
	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

// DraftService manages local drafts.
type DraftService struct {
	repository ports.DraftRepository
	now        func() time.Time
	newSuffix  func() string
}

// NewDraftService returns a service that stores drafts in repository. now and
// newSuffix are the two sources of non-determinism, passed in so tests can fix
// them; newSuffix must return lower-case letters and digits.
func NewDraftService(repository ports.DraftRepository, now func() time.Time, newSuffix func() string) *DraftService {
	return &DraftService{repository: repository, now: now, newSuffix: newSuffix}
}

// CreateDraft stores a new draft. It never replaces an existing one.
func (s *DraftService) CreateDraft(ctx context.Context, title, content string, tags []string) (domain.Draft, error) {
	at := s.now()
	draft, err := domain.NewDraft(domain.NewDraftID(title, at, s.newSuffix()), title, content, tags, at)
	if err != nil {
		return domain.Draft{}, err
	}
	if err := s.repository.Create(ctx, draft); err != nil {
		return domain.Draft{}, fmt.Errorf("create draft: %w", err)
	}
	return draft, nil
}

// GetDraft returns the draft with the given ID.
func (s *DraftService) GetDraft(ctx context.Context, id string) (domain.Draft, error) {
	return loadDraft(ctx, s.repository, id)
}

// ListDrafts returns every draft, most recently updated first.
func (s *DraftService) ListDrafts(ctx context.Context) ([]domain.Draft, error) {
	drafts, err := s.repository.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list drafts: %w", err)
	}
	return drafts, nil
}

// UpdateDraft applies change to a stored draft and returns the result.
func (s *DraftService) UpdateDraft(ctx context.Context, id string, change domain.DraftChange) (domain.Draft, error) {
	draft, err := loadDraft(ctx, s.repository, id)
	if err != nil {
		return domain.Draft{}, err
	}
	revised, err := draft.Revise(change, s.now())
	if err != nil {
		return domain.Draft{}, err
	}
	if err := s.repository.Update(ctx, revised); err != nil {
		return domain.Draft{}, fmt.Errorf("update draft: %w", err)
	}
	return revised, nil
}

// DeleteDraft removes a draft. The repository keeps it recoverable by hand.
func (s *DraftService) DeleteDraft(ctx context.Context, id string) error {
	if err := domain.ValidateDraftID(id); err != nil {
		return err
	}
	if err := s.repository.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete draft: %w", err)
	}
	return nil
}

func loadDraft(ctx context.Context, repository ports.DraftRepository, id string) (domain.Draft, error) {
	if err := domain.ValidateDraftID(id); err != nil {
		return domain.Draft{}, err
	}
	draft, err := repository.Get(ctx, id)
	if err != nil {
		return domain.Draft{}, fmt.Errorf("get draft: %w", err)
	}
	return *draft, nil
}
