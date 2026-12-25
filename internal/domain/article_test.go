package domain

import (
	"errors"
	"testing"
)

func TestArticleValidate(t *testing.T) {
	valid := Article{ID: "abc", Title: "Go", URL: "https://medium.com/p/abc"}
	tests := map[string]struct {
		change func(*Article)
		field  string
	}{
		"valid":        {change: func(*Article) {}},
		"no id":        {change: func(a *Article) { a.ID = " " }, field: "article id"},
		"no title":     {change: func(a *Article) { a.Title = "" }, field: "article title"},
		"relative url": {change: func(a *Article) { a.URL = "/p/abc" }, field: "article url"},
		"script url":   {change: func(a *Article) { a.URL = "javascript:alert(1)" }, field: "article url"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			article := valid
			tt.change(&article)
			wantField(t, article.Validate(), tt.field)
		})
	}
}

func TestArticleMatches(t *testing.T) {
	article := Article{Title: "Hexagonal Go", Description: "Ports and adapters", Author: "Ada"}
	tests := map[string]bool{
		"hexagonal":  true,
		"PORTS go":   true,
		"ada":        true,
		"go missing": false,
		"  ":         false,
	}
	for query, want := range tests {
		if got := article.Matches(query); got != want {
			t.Errorf("Matches(%q) = %v, want %v", query, got, want)
		}
	}
}

// wantField checks for a ValidationError on field, or for no error when it is empty.
func wantField(t *testing.T, err error, field string) {
	t.Helper()
	if field == "" {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return
	}
	var validation *ValidationError
	if !errors.As(err, &validation) || validation.Field != field {
		t.Fatalf("error = %v, want a validation error on %q", err, field)
	}
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("errors.Is(%v, ErrInvalid) = false", err)
	}
}
