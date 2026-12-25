// Package filesystem stores each draft in a folder of its own: draft.md, a
// Markdown file with frontmatter, and the images that belong to it.
//
//	drafts/20260102-my-post-x1/draft.md
//	drafts/20260102-my-post-x1/request-flow.excalidraw.png
//
// Earlier versions wrote drafts/<id>.md. Such a draft still works where it is,
// and moves into a folder when it gets its first image.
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
	"path"
	"slices"
	"strings"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

const (
	draftFile     = "draft.md"
	flatExtension = ".md"    // of a draft without a folder
	trashDir      = ".trash" // deleted drafts; List skips it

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

// Create writes a new draft, or returns domain.ErrDraftExists. The folder is
// finished under a temporary name first, so a draft appears complete or not at
// all, and renaming never replaces a folder that has files in it.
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
	if _, err := r.locate(draft.ID); !errors.Is(err, domain.ErrDraftNotFound) {
		if err != nil {
			return err
		}
		return domain.ErrDraftExists
	}
	temporary := temporaryName()
	if err := r.root.Mkdir(temporary, dirMode); err != nil {
		return fmt.Errorf("create draft folder: %w", err)
	}
	err = r.writeExclusive(path.Join(temporary, draftFile), data)
	if err == nil {
		err = r.root.Rename(temporary, draft.ID)
	}
	if err != nil {
		cleanup := r.root.RemoveAll(temporary)
		if errors.Is(err, fs.ErrExist) {
			return domain.ErrDraftExists
		}
		return errors.Join(fmt.Errorf("write draft: %w", err), cleanup)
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
	seen := map[string]bool{}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id, flat := strings.CutSuffix(entry.Name(), flatExtension)
		if flat == entry.IsDir() || domain.ValidateDraftID(id) != nil || seen[id] {
			continue
		}
		seen[id] = true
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

// Update replaces the text of an existing draft and leaves its images alone.
func (r *DraftRepository) Update(ctx context.Context, draft domain.Draft) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := draft.Validate(); err != nil {
		return err
	}
	name, err := r.locate(draft.ID)
	if err != nil {
		return err
	}
	data, err := encode(draft)
	if err != nil {
		return err
	}
	if err := r.writeReplacing(name, data); err != nil {
		return fmt.Errorf("replace draft: %w", err)
	}
	r.logger.InfoContext(ctx, "draft updated", "id", draft.ID, "bytes", len(data))
	return nil
}

// Delete moves the draft with its images into the trash folder inside the
// drafts directory, from where a person can move it back.
func (r *DraftRepository) Delete(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := domain.ValidateDraftID(id); err != nil {
		return err
	}
	name, err := r.locate(id)
	if err != nil {
		return err
	}
	if name == folderPath(id) {
		name = id // the whole folder
	}
	if err := r.root.Mkdir(trashDir, dirMode); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("create trash folder: %w", err)
	}
	err = r.root.Rename(name, path.Join(trashDir, name))
	if errors.Is(err, fs.ErrExist) { // deleted, restored by copying, and deleted again
		err = r.root.Rename(name, path.Join(trashDir, name+"-"+strings.ToLower(rand.Text())))
	}
	if err != nil {
		return fmt.Errorf("move draft to trash: %w", err)
	}
	r.logger.InfoContext(ctx, "draft deleted", "id", id, "trash", trashDir)
	return nil
}

// SaveImage writes an image into the draft's folder, replacing one of the same name.
func (r *DraftRepository) SaveImage(ctx context.Context, draftID, file string, png []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := domain.ValidateDraftID(draftID); err != nil {
		return err
	}
	if name, err := domain.DiagramFile(file); err != nil || name != file {
		return &domain.ValidationError{Field: "image name", Reason: "must be a diagram file name"}
	}
	name, err := r.locate(draftID)
	if err != nil {
		return err
	}
	if name != folderPath(draftID) {
		if err := r.moveIntoFolder(draftID, name); err != nil {
			return fmt.Errorf("move draft into a folder: %w", err)
		}
	}
	if err := r.writeReplacing(path.Join(draftID, file), png); err != nil {
		return fmt.Errorf("write image: %w", err)
	}
	r.logger.InfoContext(ctx, "image saved", "draft", draftID, "file", file, "bytes", len(png))
	return nil
}

// ListImages returns the names of the images in the draft's folder, sorted.
func (r *DraftRepository) ListImages(ctx context.Context, draftID string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := domain.ValidateDraftID(draftID); err != nil {
		return nil, err
	}
	name, err := r.locate(draftID)
	if err != nil {
		return nil, err
	}
	if name != folderPath(draftID) {
		return nil, nil
	}
	entries, err := fs.ReadDir(r.root.FS(), draftID)
	if err != nil {
		return nil, fmt.Errorf("read draft folder: %w", err)
	}
	var files []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), domain.DiagramExtension) {
			files = append(files, entry.Name())
		}
	}
	return files, nil
}

func (r *DraftRepository) moveIntoFolder(id, flat string) error {
	if err := r.root.Mkdir(id, dirMode); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return r.root.Rename(flat, folderPath(id))
}

// locate returns the path of a draft's text, or domain.ErrDraftNotFound.
func (r *DraftRepository) locate(id string) (string, error) {
	for _, name := range []string{folderPath(id), id + flatExtension} {
		info, err := r.root.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("stat draft: %w", err)
		}
		// Also refuses a named pipe, which would block forever when opened.
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("%w: not a regular file", domain.ErrDraftCorrupt)
		}
		return name, nil
	}
	return "", domain.ErrDraftNotFound
}

func (r *DraftRepository) read(id string) (domain.Draft, error) {
	name, err := r.locate(id)
	if err != nil {
		return domain.Draft{}, err
	}
	file, err := r.root.Open(name)
	if err != nil {
		return domain.Draft{}, fmt.Errorf("open draft: %w", err)
	}
	defer func() { _ = file.Close() }() // nothing to lose on a read-only file

	data, err := io.ReadAll(io.LimitReader(file, maxFileBytes+1))
	if err != nil {
		return domain.Draft{}, fmt.Errorf("read draft: %w", err)
	}
	if len(data) > maxFileBytes {
		return domain.Draft{}, fmt.Errorf("%w: too large", domain.ErrDraftCorrupt)
	}
	draft, err := decode(id, data)
	if err != nil {
		// %v on purpose: a broken file is not the caller's invalid input.
		return domain.Draft{}, fmt.Errorf("%w: %v", domain.ErrDraftCorrupt, err)
	}
	return draft, nil
}

// writeReplacing puts a complete file at name, replacing an existing one.
// Readers see the old file or the new one, never a partial write.
func (r *DraftRepository) writeReplacing(name string, data []byte) error {
	temporary := temporaryName()
	if err := r.writeExclusive(temporary, data); err != nil {
		return err
	}
	if err := r.root.Rename(temporary, name); err != nil {
		return errors.Join(err, r.root.Remove(temporary))
	}
	return nil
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

// folderPath is where a draft's text is, unless the draft is a flat file.
func folderPath(id string) string { return path.Join(id, draftFile) }

// temporaryName is no valid draft ID, so List never shows a leftover.
func temporaryName() string { return ".tmp-" + rand.Text() }
