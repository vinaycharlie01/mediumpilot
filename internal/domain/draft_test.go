package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var testTime = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func TestNewDraft(t *testing.T) {
	tests := map[string]struct{ id, title, content, field string }{
		"valid":             {"a-1", " Title ", "# Body\n", ""},
		"traversal id":      {"../etc/passwd", "T", "c", "draft id"},
		"empty id":          {"", "T", "c", "draft id"},
		"upper id":          {"ABC", "T", "c", "draft id"},
		"trailing newline":  {"abc\n", "T", "c", "draft id"},
		"long id":           {strings.Repeat("a", 101), "T", "c", "draft id"},
		"empty title":       {"a", " ", "c", "draft title"},
		"multi-line title":  {"a", "one\ntwo", "c", "draft title"},
		"long title":        {"a", strings.Repeat("é", 201), "c", "draft title"},
		"longest title":     {"a", strings.Repeat("é", 200), "c", ""},
		"empty content":     {"a", "T", "\n", "draft content"},
		"oversized content": {"a", "T", strings.Repeat("a", MaxContentBytes+1), "draft content"},
		"binary content":    {"a", "T", "\xff\xfe", "draft content"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			draft, err := NewDraft(tt.id, tt.title, tt.content, nil, testTime)
			wantField(t, err, tt.field)
			if err != nil {
				return
			}
			if draft.Title != strings.TrimSpace(tt.title) || draft.Content != tt.content {
				t.Errorf("draft = %+v", draft)
			}
		})
	}
}

func TestDraftTags(t *testing.T) {
	if got := NormalizeTags([]string{" Go ", "go", "", "System   Design", "GO"}); len(got) != 2 || got[0] != "Go" || got[1] != "System Design" {
		t.Errorf("NormalizeTags = %q", got)
	}
	if got := NormalizeTags(nil); got != nil {
		t.Errorf("NormalizeTags(nil) = %q, want nil", got)
	}
	tests := map[string]struct {
		tags  []string
		valid bool
	}{
		"none":     {nil, true},
		"five":     {[]string{"a", "b", "c", "d", "e"}, true},
		"six":      {[]string{"a", "b", "c", "d", "e", "f"}, false},
		"25 runes": {[]string{strings.Repeat("é", MaxTagRunes)}, true},
		"26 runes": {[]string{strings.Repeat("é", MaxTagRunes+1)}, false},
		"comma":    {[]string{"a,b"}, false},
		"quote":    {[]string{`a"b`}, false},
		"control":  {[]string{"a\tb\x00"}, false},
		// Seven tags, but five once repeats are dropped.
		"repeats": {[]string{"go", "Go", "GO", "a", "b", "c", "d"}, true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := NewDraft("d", "T", "Body", tt.tags, testTime)
			if (err == nil) != tt.valid {
				t.Errorf("tags %q: err = %v, want valid = %v", tt.tags, err, tt.valid)
			}
		})
	}
}

func TestDraftValidateTimes(t *testing.T) {
	draft := Draft{ID: "a", Title: "T", Content: "c"}
	wantField(t, draft.Validate(), "draft created time")
	draft.CreatedAt, draft.UpdatedAt = testTime, testTime.Add(-time.Second)
	wantField(t, draft.Validate(), "draft updated time")
}

func TestNewDraftID(t *testing.T) {
	tests := map[string]string{
		"Hello, World!":                  "20260102-hello-world-x1",
		"../../etc/passwd":               "20260102-etc-passwd-x1",
		"日本語":                            "20260102-draft-x1",
		strings.Repeat("a", 80):          "20260102-" + strings.Repeat("a", 50) + "-x1",
		strings.Repeat("a", 49) + " b c": "20260102-" + strings.Repeat("a", 49) + "-x1",
	}
	for title, want := range tests {
		got := NewDraftID(title, testTime, "x1")
		if got != want {
			t.Errorf("NewDraftID(%q) = %q, want %q", title, got, want)
		}
		if err := ValidateDraftID(got); err != nil {
			t.Errorf("generated ID %q is invalid: %v", got, err)
		}
	}
}

func TestRevise(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	draft, err := NewDraft("20260102-title-abc123", "Title", "Body", []string{"go"}, created)
	if err != nil {
		t.Fatal(err)
	}
	title, content, noTags := "  New title ", "New body", []string{}
	later := created.Add(time.Hour)

	revised, err := draft.Revise(DraftChange{Title: &title}, later)
	if err != nil {
		t.Fatal(err)
	}
	if revised.Title != "New title" || revised.Content != "Body" || len(revised.Tags) != 1 ||
		revised.ID != draft.ID || !revised.CreatedAt.Equal(created) || !revised.UpdatedAt.Equal(later) {
		t.Errorf("title change = %+v", revised)
	}

	revised, err = draft.Revise(DraftChange{Content: &content, Tags: &noTags}, later)
	if err != nil {
		t.Fatal(err)
	}
	if revised.Title != "Title" || revised.Content != "New body" || revised.Tags != nil {
		t.Errorf("content and tags change = %+v", revised)
	}

	revised, err = draft.Revise(DraftChange{Title: &title}, created.Add(-time.Hour))
	if err != nil || !revised.UpdatedAt.Equal(created) {
		t.Errorf("clock went back: %+v, %v", revised, err)
	}

	empty, tooMany := "", []string{"a", "b", "c", "d", "e", "f"}
	for name, change := range map[string]DraftChange{"nothing": {}, "empty title": {Title: &empty}, "six tags": {Tags: &tooMany}} {
		if _, err := draft.Revise(change, later); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: error = %v, want ErrInvalid", name, err)
		}
	}
	if draft.Title != "Title" || len(draft.Tags) != 1 {
		t.Errorf("Revise changed the original: %+v", draft)
	}
}
