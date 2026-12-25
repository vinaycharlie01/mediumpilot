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
	raw, err := os.ReadFile(filepath.Join(dir, "tagged.md"))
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
	wantMode(t, filepath.Join(dir, "a.md"), fileMode)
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
	info, err := os.Stat(filepath.Join(dir, "update-me.md"))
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
	if _, err := os.Stat(filepath.Join(dir, trashDir, "remove.md")); err != nil {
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
