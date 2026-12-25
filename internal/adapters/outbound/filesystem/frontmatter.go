package filesystem

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

// The header is YAML frontmatter restricted to "key: value" lines. Strings are
// written as JSON strings, which are valid YAML, so a title cannot break out of
// its line and no YAML library is needed.
const delimiter = "---\n"

func encode(draft domain.Draft) ([]byte, error) {
	title, err := quote(draft.Title)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString(delimiter)
	fmt.Fprintf(&b, "id: %s\n", draft.ID)
	fmt.Fprintf(&b, "title: %s\n", title)
	if len(draft.Tags) > 0 {
		tags, err := quote(draft.Tags)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, "tags: %s\n", tags)
	}
	fmt.Fprintf(&b, "created_at: %s\n", draft.CreatedAt.Format(time.RFC3339Nano))
	fmt.Fprintf(&b, "updated_at: %s\n", draft.UpdatedAt.Format(time.RFC3339Nano))
	b.WriteString(delimiter + "\n")
	b.WriteString(draft.Content)
	return b.Bytes(), nil
}

// decode reads a file written by encode, possibly edited by hand since. The ID
// comes from the filename, so an edited header cannot make a draft pose as another.
func decode(id string, data []byte) (domain.Draft, error) {
	draft := domain.Draft{ID: id}
	rest, first := cutLine(string(data))
	if !first.is("---") {
		return draft, errors.New("no frontmatter")
	}
	for {
		var current line
		rest, current = cutLine(rest)
		if !current.found {
			return draft, errors.New("frontmatter is not closed")
		}
		if current.is("---") {
			break
		}
		if err := setField(&draft, current.text); err != nil {
			return draft, err
		}
	}
	// Remove only the blank line that encode adds; the rest is the user's text.
	if after, blank := cutLine(rest); blank.found && blank.text == "" {
		rest = after
	}
	draft.Content = rest
	return draft, draft.Validate()
}

type line struct {
	text  string
	found bool
}

func (l line) is(text string) bool { return l.found && l.text == text }

// cutLine returns the text after the first line, and that line without its ending.
func cutLine(text string) (string, line) {
	first, rest, found := strings.Cut(text, "\n")
	return rest, line{text: strings.TrimSuffix(first, "\r"), found: found}
}

func setField(draft *domain.Draft, text string) error {
	key, value, _ := strings.Cut(text, ":")
	value = strings.TrimSpace(value)
	var err error
	switch strings.TrimSpace(key) {
	case "title":
		draft.Title, err = unquote(value)
	case "tags":
		draft.Tags, err = unquoteList(value)
	case "created_at":
		draft.CreatedAt, err = time.Parse(time.RFC3339Nano, value)
	case "updated_at":
		draft.UpdatedAt, err = time.Parse(time.RFC3339Nano, value)
	}
	if err != nil {
		return fmt.Errorf("frontmatter field %s: %w", strings.TrimSpace(key), err)
	}
	return nil // other keys belong to the user's own tools
}

// quote writes a string or a list of strings as JSON on one line.
func quote(value any) (string, error) {
	var b strings.Builder
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false) // keep "&" readable in the file
	if err := encoder.Encode(value); err != nil {
		return "", fmt.Errorf("encode frontmatter value: %w", err)
	}
	return strings.TrimSpace(b.String()), nil
}

// unquoteList reads a JSON list, as encode writes, or what a person types by
// hand: a YAML list such as [go, "system design"] or a plain comma-separated
// list.
func unquoteList(value string) ([]string, error) {
	var list []string
	if json.Unmarshal([]byte(value), &list) == nil {
		return domain.NormalizeTags(list), nil
	}
	if strings.HasPrefix(value, "[") {
		if !strings.HasSuffix(value, "]") {
			return nil, errors.New("list is not closed")
		}
		value = value[1 : len(value)-1]
	}
	for item := range strings.SplitSeq(value, ",") {
		item = strings.TrimSpace(item)
		if len(item) >= 2 && (item[0] == '"' || item[0] == '\'') && item[len(item)-1] == item[0] {
			item = item[1 : len(item)-1]
		}
		list = append(list, item)
	}
	return domain.NormalizeTags(list), nil
}

func unquote(value string) (string, error) {
	if !strings.HasPrefix(value, `"`) {
		return value, nil // typed by hand without quotes
	}
	var text string
	err := json.Unmarshal([]byte(value), &text)
	return text, err
}
