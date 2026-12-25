package filesystem

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

var testTime = time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC)

func newRepository(t *testing.T) (*DraftRepository, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "nested", "drafts")
	repository, err := NewDraftRepository(dir, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repository.Close() })
	return repository, dir
}

func newDraft(t *testing.T, id, title, content string) domain.Draft {
	t.Helper()
	draft, err := domain.NewDraft(id, title, content, nil, testTime)
	if err != nil {
		t.Fatal(err)
	}
	return draft
}

func TestRoundTripPreservesDraft(t *testing.T) {
	repository, _ := newRepository(t)
	contents := map[string]string{
		"plain":       "# Heading\n\nText\n",
		"no-newline":  "Text",
		"blank-lines": "\n\n  Text\n\n",
		"crlf":        "one\r\ntwo\r\n",
		"frontmatter": "---\ntitle: other\n---\nText",
		"rule":        "a\n\n---\n\nb",
		"unicode":     "héllo 日本 🚀",
	}
	for id, content := range contents {
		t.Run(id, func(t *testing.T) {
			want := newDraft(t, id, `A "quoted": title \ & <b> #1`, content)
			if err := repository.Create(t.Context(), want); err != nil {
				t.Fatal(err)
			}
			got, err := repository.Get(t.Context(), id)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(*got, want) {
				t.Errorf("got  %+v\nwant %+v", *got, want)
			}
		})
	}
}

func TestRoundTripPreservesTags(t *testing.T) {
	repository, dir := newRepository(t)
	want, err := domain.NewDraft("tagged", "T", "Body", []string{"golang", "system", "AT&T"}, testTime)
	if err != nil {
		t.Fatal(err)
	}
	if err := repository.Create(t.Context(), want); err != nil {
		t.Fatal(err)
	}
	got, err := repository.Get(t.Context(), "tagged")
	if err != nil || !reflect.DeepEqual(*got, want) {
		t.Errorf("got %+v, %v\nwant %+v", got, err, want)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "tagged", draftFile))
	if err != nil || !strings.Contains(string(raw), "\ntags: [\"golang\",\"system\",\"AT&T\"]\n") {
		t.Errorf("file = %q, %v", raw, err)
	}
}

func TestHandTypedTags(t *testing.T) {
	for _, line := range []string{
		`Go,  System Design , go`,
		`[Go, "System Design", 'go']`,
		`["Go","System Design"]`,
	} {
		draft, err := decode("d", []byte("---\ntitle: T\ntags: "+line+"\ncreated_at: 2026-01-02T03:04:05Z\nupdated_at: 2026-01-02T03:04:05Z\n---\n\nBody"))
		if err != nil || !reflect.DeepEqual(draft.Tags, []string{"Go", "System Design"}) {
			t.Errorf("tags: %s gave %q, err = %v", line, draft.Tags, err)
		}
	}
}

func TestCreateNeverOverwrites(t *testing.T) {
	repository, _ := newRepository(t)
	if err := repository.Create(t.Context(), newDraft(t, "a", "T", "first")); err != nil {
		t.Fatal(err)
	}
	if err := repository.Create(t.Context(), newDraft(t, "a", "T", "second")); !errors.Is(err, domain.ErrDraftExists) {
		t.Errorf("err = %v, want ErrDraftExists", err)
	}
	if got, err := repository.Get(t.Context(), "a"); err != nil || got.Content != "first" {
		t.Errorf("draft = %+v, err = %v", got, err)
	}
}

func TestConcurrentCreateHasOneWinner(t *testing.T) {
	repository, _ := newRepository(t)
	draft := newDraft(t, "a", "T", "c")
	var created atomic.Int32
	var group sync.WaitGroup
	for range 20 {
		group.Go(func() {
			if err := repository.Create(t.Context(), draft); err == nil {
				created.Add(1)
			} else if !errors.Is(err, domain.ErrDraftExists) {
				t.Errorf("err = %v", err)
			}
		})
	}
	group.Wait()
	if created.Load() != 1 {
		t.Errorf("%d creates succeeded, want 1", created.Load())
	}
}

func TestFilesArePrivateAndClean(t *testing.T) {
	repository, dir := newRepository(t)
	if err := repository.Create(t.Context(), newDraft(t, "a", "T", "c")); err != nil {
		t.Fatal(err)
	}
	wantMode(t, dir, dirMode)
	wantMode(t, filepath.Join(dir, "a"), dirMode)
	wantMode(t, filepath.Join(dir, "a", draftFile), fileMode)
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Errorf("directory has %d entries, want only the draft (err = %v)", len(entries), err)
	}
}

func wantMode(t *testing.T, path string, want fs.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("mode of %s = %o, want %o", filepath.Base(path), got, want)
	}
}

func TestGetRejectsUnsafeIDs(t *testing.T) {
	repository, _ := newRepository(t)
	for _, id := range []string{"../a", "/etc/passwd", "a/b", "..", "", `a\b`, "a.md"} {
		if _, err := repository.Get(t.Context(), id); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("Get(%q) err = %v, want ErrInvalid", id, err)
		}
	}
	if _, err := repository.Get(t.Context(), "missing"); !errors.Is(err, domain.ErrDraftNotFound) {
		t.Errorf("err = %v, want ErrDraftNotFound", err)
	}
}

func TestSymlinkCannotLeaveDirectory(t *testing.T) {
	repository, dir := newRepository(t)
	data, err := encode(newDraft(t, "secret", "Secret", "outside"))
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "secret.md")
	if err := os.WriteFile(outside, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link.md")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	if draft, err := repository.Get(t.Context(), "link"); err == nil {
		t.Errorf("read %q through a symlink", draft.Content)
	}
}

func TestListSortsAndSkipsBadFiles(t *testing.T) {
	repository, dir := newRepository(t)
	older, newer := newDraft(t, "older", "T", "c"), newDraft(t, "newer", "T", "c")
	newer.UpdatedAt = newer.UpdatedAt.Add(time.Hour)
	for _, draft := range []domain.Draft{older, newer} {
		if err := repository.Create(t.Context(), draft); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		"broken.md":     "no frontmatter",
		"unclosed.md":   "---\ntitle: x\n",
		"notes.txt":     "ignored",
		"Not An ID.md":  "ignored",
		"oversized.md":  strings.Repeat("a", maxFileBytes+1),
		".tmp-leftover": "ignored",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	drafts, err := repository.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(drafts) != 2 || drafts[0].ID != "newer" || drafts[1].ID != "older" {
		t.Errorf("drafts = %+v", drafts)
	}
	for _, id := range []string{"broken", "unclosed", "oversized"} {
		if _, err := repository.Get(t.Context(), id); !errors.Is(err, domain.ErrDraftCorrupt) || errors.Is(err, domain.ErrInvalid) {
			t.Errorf("Get(%q) err = %v, want only ErrDraftCorrupt", id, err)
		}
	}
}

func TestReadsHandEditedFile(t *testing.T) {
	repository, dir := newRepository(t)
	file := "---\r\ntitle: Plain title\r\ntags: [go]\r\ncreated_at: 2026-01-02T03:04:05Z\r\nupdated_at: 2026-01-02T03:04:05Z\r\n---\r\nBody"
	if err := os.WriteFile(filepath.Join(dir, "edited.md"), []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	draft, err := repository.Get(t.Context(), "edited")
	if err != nil || draft.Title != "Plain title" || draft.Content != "Body" || !reflect.DeepEqual(draft.Tags, []string{"go"}) {
		t.Errorf("draft = %+v, err = %v", draft, err)
	}
}

func TestCancelledContext(t *testing.T) {
	repository, dir := newRepository(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := repository.Create(ctx, newDraft(t, "a", "T", "c")); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("%d files were written", len(entries))
	}
}

func TestUpdateReplacesDraft(t *testing.T) {
	repository, dir := newRepository(t)
	draft := newDraft(t, "update-me", "Title", "old")
	if err := repository.Create(t.Context(), draft); err != nil {
		t.Fatal(err)
	}
	content, tags := "new body", []string{"go"}
	revised, err := draft.Revise(domain.DraftChange{Content: &content, Tags: &tags}, testTime.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := repository.Update(t.Context(), revised); err != nil {
		t.Fatal(err)
	}
	got, err := repository.Get(t.Context(), "update-me")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(*got, revised) {
		t.Errorf("Get() = %+v, want %+v", *got, revised)
	}
	info, err := os.Stat(filepath.Join(dir, "update-me", draftFile))
	if err != nil || info.Mode().Perm() != fileMode {
		t.Errorf("file mode = %v, %v", info, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("directory holds %d entries, want only the draft (no temporary file)", len(entries))
	}
}

func TestUpdateMissingDraft(t *testing.T) {
	repository, dir := newRepository(t)
	if err := repository.Update(t.Context(), newDraft(t, "missing", "Title", "x")); !errors.Is(err, domain.ErrDraftNotFound) {
		t.Fatalf("Update() error = %v, want ErrDraftNotFound", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("Update of a missing draft left %d files", len(entries))
	}
}

func TestDeleteMovesDraftToTrash(t *testing.T) {
	repository, dir := newRepository(t)
	for _, id := range []string{"keep", "remove"} {
		if err := repository.Create(t.Context(), newDraft(t, id, "Title", "body")); err != nil {
			t.Fatal(err)
		}
	}
	if err := repository.Delete(t.Context(), "remove"); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.Get(t.Context(), "remove"); !errors.Is(err, domain.ErrDraftNotFound) {
		t.Errorf("Get() after Delete error = %v, want ErrDraftNotFound", err)
	}
	drafts, err := repository.List(t.Context())
	if err != nil || len(drafts) != 1 || drafts[0].ID != "keep" {
		t.Errorf("List() = %+v, %v; want only keep", drafts, err)
	}
	if _, err := os.Stat(filepath.Join(dir, trashDir, "remove", draftFile)); err != nil {
		t.Errorf("deleted draft not in trash: %v", err)
	}
	if err := repository.Delete(t.Context(), "remove"); !errors.Is(err, domain.ErrDraftNotFound) {
		t.Errorf("second Delete() error = %v, want ErrDraftNotFound", err)
	}
	if err := repository.Delete(t.Context(), "../keep"); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("Delete(../keep) error = %v, want ErrInvalid", err)
	}
}

func TestDeleteRefusesSymlink(t *testing.T) {
	repository, dir := newRepository(t)
	outside := filepath.Join(t.TempDir(), "outside.md")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link.md")); err != nil {
		t.Fatal(err)
	}
	if err := repository.Delete(t.Context(), "link"); !errors.Is(err, domain.ErrDraftCorrupt) {
		t.Errorf("Delete(link) error = %v, want ErrDraftCorrupt", err)
	}
}

// writeFlat stores a draft the way earlier versions did.
func writeFlat(t *testing.T, dir string, draft domain.Draft) {
	t.Helper()
	data, err := encode(draft)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, draft.ID+flatExtension), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

const testImage = "flow.excalidraw.png"

func TestImagesLiveNextToTheDraft(t *testing.T) {
	repository, dir := newRepository(t)
	if err := repository.Create(t.Context(), newDraft(t, "a", "T", "c")); err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"first", "second"} { // the second replaces the first
		if err := repository.SaveImage(t.Context(), "a", testImage, []byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "a", testImage))
	if err != nil || string(data) != "second" {
		t.Errorf("image = %q, %v", data, err)
	}
	wantMode(t, filepath.Join(dir, "a", testImage), fileMode)
	if images, err := repository.ListImages(t.Context(), "a"); err != nil || !reflect.DeepEqual(images, []string{testImage}) {
		t.Errorf("images = %q, %v", images, err)
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "a")); len(entries) != 2 {
		t.Errorf("folder holds %d entries, want the draft and one image", len(entries))
	}
	if err := repository.Delete(t.Context(), "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, trashDir, "a", testImage)); err != nil {
		t.Errorf("image did not go to the trash with its draft: %v", err)
	}
}

func TestSaveImageRejectsBadInput(t *testing.T) {
	repository, _ := newRepository(t)
	if err := repository.Create(t.Context(), newDraft(t, "a", "T", "c")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", "x.png", "draft.md", "../x.excalidraw.png", "b/x.excalidraw.png", "x"} {
		if err := repository.SaveImage(t.Context(), "a", name, nil); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("SaveImage(%q) err = %v, want ErrInvalid", name, err)
		}
	}
	if err := repository.SaveImage(t.Context(), "missing", testImage, nil); !errors.Is(err, domain.ErrDraftNotFound) {
		t.Errorf("err = %v, want ErrDraftNotFound", err)
	}
}

func TestFlatDraftStillWorks(t *testing.T) {
	for _, id := range []string{"old", "draft"} { // "draft" could be confused with draft.md
		t.Run(id, func(t *testing.T) {
			repository, dir := newRepository(t)
			want := newDraft(t, id, "T", "first")
			writeFlat(t, dir, want)

			if err := repository.Create(t.Context(), want); !errors.Is(err, domain.ErrDraftExists) {
				t.Errorf("Create err = %v, want ErrDraftExists", err)
			}
			if images, err := repository.ListImages(t.Context(), id); err != nil || len(images) != 0 {
				t.Errorf("images = %q, %v", images, err)
			}
			want.Content = "second"
			if err := repository.Update(t.Context(), want); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(dir, id+flatExtension)); err != nil {
				t.Errorf("update moved the file: %v", err)
			}

			// The first image moves the draft into a folder.
			if err := repository.SaveImage(t.Context(), id, testImage, []byte("png")); err != nil {
				t.Fatal(err)
			}
			if got, err := repository.Get(t.Context(), id); err != nil || !reflect.DeepEqual(*got, want) {
				t.Errorf("draft = %+v, %v", got, err)
			}
			if drafts, err := repository.List(t.Context()); err != nil || len(drafts) != 1 {
				t.Errorf("List = %+v, %v; want one draft", drafts, err)
			}
			if _, err := os.Stat(filepath.Join(dir, id, draftFile)); err != nil {
				t.Errorf("draft is not in its folder: %v", err)
			}
		})
	}
}

func TestDeleteFlatDraftTwice(t *testing.T) {
	repository, dir := newRepository(t)
	for range 2 { // deleted, restored by copying, and deleted again
		writeFlat(t, dir, newDraft(t, "old", "T", "c"))
		if err := repository.Delete(t.Context(), "old"); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := repository.Create(t.Context(), newDraft(t, "new", "T", "c")); err != nil {
			t.Fatal(err)
		}
		if err := repository.Delete(t.Context(), "new"); err != nil {
			t.Fatal(err)
		}
	}
	if entries, _ := filepath.Glob(filepath.Join(dir, trashDir, "new*")); len(entries) != 2 {
		t.Errorf("trash holds %q, want both versions", entries)
	}
}

func TestSymlinkedFolderCannotLeaveDirectory(t *testing.T) {
	repository, dir := newRepository(t)
	outside := t.TempDir()
	writeFlat(t, outside, newDraft(t, "draft", "Secret", "outside")) // outside/draft.md
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	if draft, err := repository.Get(t.Context(), "link"); err == nil {
		t.Errorf("read %q through a symlink", draft.Content)
	}
	if err := repository.SaveImage(t.Context(), "link", testImage, []byte("x")); err == nil {
		t.Error("wrote an image through a symlink")
	}
}
