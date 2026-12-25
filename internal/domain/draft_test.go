package domain

import (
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
			draft, err := NewDraft(tt.id, tt.title, tt.content, testTime)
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
