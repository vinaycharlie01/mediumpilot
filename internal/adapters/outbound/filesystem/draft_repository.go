// Package filesystem stores each draft as a Markdown file with frontmatter.
package filesystem

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"strings"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

const (
	extension = ".md"
	trashDir  = ".trash" // deleted drafts; List reads only the top level

	// Drafts are private writing, so only the owner gets access.
	dirMode  fs.FileMode = 0o700
	fileMode fs.FileMode = 0o600

	maxFileBytes = domain.MaxContentBytes + 64<<10 // content plus frontmatter
)

// DraftRepository stores drafts in one directory. All access goes through an
// os.Root, so neither an ID nor a symbolic link can lead outside it.
type DraftRepository struct {
	root   *os.Root
	logger *slog.Logger
}

// NewDraftRepository creates dir if needed and opens it. The caller closes the
// repository.
func NewDraftRepository(dir string, logger *slog.Logger) (*DraftRepository, error) {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return nil, fmt.Errorf("create drafts directory: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open drafts directory: %w", err)
	}
	return &DraftRepository{root: root, logger: logger}, nil
}

// Close releases the directory.
func (r *DraftRepository) Close() error { return r.root.Close() }

// Create writes a new draft file, or returns domain.ErrDraftExists.
func (r *DraftRepository) Create(ctx context.Context, draft domain.Draft) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := draft.Validate(); err != nil {
		return err
	}
	data, err := encode(draft)
	if err != nil {
		return err
	}
	if err := r.writeNew(filename(draft.ID), data); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return domain.ErrDraftExists
		}
		return fmt.Errorf("write draft: %w", err)
	}
	r.logger.InfoContext(ctx, "draft created", "id", draft.ID, "bytes", len(data))
	return nil
}

// Get reads one draft.
func (r *DraftRepository) Get(ctx context.Context, id string) (*domain.Draft, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := domain.ValidateDraftID(id); err != nil {
		return nil, err
	}
	draft, err := r.read(id)
	if err != nil {
		return nil, err
	}
	r.logger.InfoContext(ctx, "draft read", "id", id)
	return &draft, nil
}

// List reads every draft. It logs and skips a file it cannot read, so one bad
// file does not hide the others.
func (r *DraftRepository) List(ctx context.Context) ([]domain.Draft, error) {
	entries, err := fs.ReadDir(r.root.FS(), ".")
	if err != nil {
		return nil, fmt.Errorf("read drafts directory: %w", err)
	}
	drafts := make([]domain.Draft, 0, len(entries))
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id, ok := strings.CutSuffix(entry.Name(), extension)
		if !ok || domain.ValidateDraftID(id) != nil {
			continue
		}
		draft, err := r.read(id)
		if err != nil {
			r.logger.WarnContext(ctx, "draft skipped", "id", id, "error", err)
			continue
		}
		drafts = append(drafts, draft)
	}
	slices.SortStableFunc(drafts, func(a, b domain.Draft) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	return drafts, nil
}

// Update replaces the file of an existing draft. Readers see the old file or
// the new one, never a partial write.
func (r *DraftRepository) Update(ctx context.Context, draft domain.Draft) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := draft.Validate(); err != nil {
		return err
	}
	if err := r.exists(draft.ID); err != nil {
		return err
	}
	data, err := encode(draft)
	if err != nil {
		return err
	}
	temporary := ".tmp-" + rand.Text()
	if err := r.writeExclusive(temporary, data); err != nil {
		return fmt.Errorf("write draft: %w", err)
	}
	if err := r.root.Rename(temporary, filename(draft.ID)); err != nil {
		return errors.Join(fmt.Errorf("replace draft: %w", err), r.root.Remove(temporary))
	}
	r.logger.InfoContext(ctx, "draft updated", "id", draft.ID, "bytes", len(data))
	return nil
}

// Delete moves the draft file into the trash folder inside the drafts
// directory, from where a person can move it back.
func (r *DraftRepository) Delete(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := domain.ValidateDraftID(id); err != nil {
		return err
	}
	if err := r.exists(id); err != nil {
		return err
	}
	if err := r.root.Mkdir(trashDir, dirMode); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("create trash folder: %w", err)
	}
	if err := r.root.Rename(filename(id), trashDir+"/"+filename(id)); err != nil {
		return fmt.Errorf("move draft to trash: %w", err)
	}
	r.logger.InfoContext(ctx, "draft deleted", "id", id, "trash", trashDir)
	return nil
}

// exists reports domain.ErrDraftNotFound unless id names a regular file.
func (r *DraftRepository) exists(id string) error {
	info, err := r.root.Lstat(filename(id))
	if errors.Is(err, fs.ErrNotExist) {
		return domain.ErrDraftNotFound
	}
	if err != nil {
		return fmt.Errorf("stat draft: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: not a regular file", domain.ErrDraftCorrupt)
	}
	return nil
}

func (r *DraftRepository) read(id string) (domain.Draft, error) {
	// Checked before opening: opening a named pipe would block forever.
	info, err := r.root.Stat(filename(id))
	if errors.Is(err, fs.ErrNotExist) {
		return domain.Draft{}, domain.ErrDraftNotFound
	}
	if err != nil {
		return domain.Draft{}, fmt.Errorf("stat draft: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() > maxFileBytes {
		return domain.Draft{}, fmt.Errorf("%w: not a regular file of an acceptable size", domain.ErrDraftCorrupt)
	}
	file, err := r.root.Open(filename(id))
	if err != nil {
		return domain.Draft{}, fmt.Errorf("open draft: %w", err)
	}
	defer func() { _ = file.Close() }() // nothing to lose on a read-only file

	// The limit holds even if the file grew after Stat.
	data, err := io.ReadAll(io.LimitReader(file, maxFileBytes))
	if err != nil {
		return domain.Draft{}, fmt.Errorf("read draft: %w", err)
	}
	draft, err := decode(id, data)
	if err != nil {
		// %v on purpose: a broken file is not the caller's invalid input.
		return domain.Draft{}, fmt.Errorf("%w: %v", domain.ErrDraftCorrupt, err)
	}
	return draft, nil
}

// writeNew makes the file appear complete or not at all. It links a finished
// temporary file into place, because a rename would replace an existing draft.
func (r *DraftRepository) writeNew(name string, data []byte) error {
	temporary := ".tmp-" + rand.Text()
	if err := r.writeExclusive(temporary, data); err != nil {
		return err
	}
	defer func() {
		if err := r.root.Remove(temporary); err != nil {
			r.logger.Warn("temporary file not removed", "error", err)
		}
	}()
	err := r.root.Link(temporary, name)
	if err == nil || errors.Is(err, fs.ErrExist) {
		return err
	}
	// Some filesystems have no hard links. This still never overwrites, but a
	// crash in the middle can leave a partial file.
	return r.writeExclusive(name, data)
}

// writeExclusive fails if name exists and removes the file after a failed write.
func (r *DraftRepository) writeExclusive(name string, data []byte) error {
	file, err := r.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return errors.Join(err, r.root.Remove(name))
	}
	return nil
}

func filename(id string) string { return id + extension }
