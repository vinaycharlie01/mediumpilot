package domain

import (
	"slices"
	"strings"
	"testing"
)

func TestDiagramFile(t *testing.T) {
	for name, want := range map[string]string{
		"request-flow":                 "request-flow.excalidraw.png",
		" request-flow.excalidraw.png": "request-flow.excalidraw.png",
		"Flow":                         "",
		"a/b":                          "",
		"..":                           "",
		"":                             "",
		"flow.png":                     "",
		strings.Repeat("a", 81):        "",
	} {
		got, err := DiagramFile(name)
		if got != want {
			t.Errorf("DiagramFile(%q) = %q, want %q", name, got, want)
		}
		if want == "" {
			wantField(t, err, "diagram name")
		}
	}
}

func TestDraftDiagramFiles(t *testing.T) {
	draft := Draft{Content: "a\n\n<<two.excalidraw.png>>\n<< one.excalidraw.png >> <<two.excalidraw.png>>\n<<photo.png>> <<../x.excalidraw.png>>"}
	if got, want := draft.DiagramFiles(), []string{"two.excalidraw.png", "one.excalidraw.png"}; !slices.Equal(got, want) {
		t.Errorf("DiagramFiles() = %q, want %q", got, want)
	}
}
