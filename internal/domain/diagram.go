package domain

import (
	"regexp"
	"strings"
)

// DiagramExtension ends every diagram file, so that it is clear where the
// picture came from.
const DiagramExtension = ".excalidraw.png"

const maxDiagramNameBytes = 80

// Diagram is a drawn picture.
type Diagram struct {
	PNG      []byte
	Width    int // pixels
	Height   int
	Warnings []string // what could not be drawn as asked
}

// A diagram's base name follows the rules of a draft ID, because it is a
// filename too.
var diagramMarker = regexp.MustCompile(`<<\s*([a-z0-9]+(?:-[a-z0-9]+)*\.excalidraw\.png)\s*>>`)

// DiagramFile returns the filename for a diagram, given "name" or
// "name.excalidraw.png".
func DiagramFile(name string) (string, error) {
	base := strings.TrimSuffix(strings.TrimSpace(name), DiagramExtension)
	if len(base) > maxDiagramNameBytes || !draftIDPattern.MatchString(base) {
		return "", invalid("diagram name", "must be lower-case letters, digits and single hyphens, such as request-flow")
	}
	return base + DiagramExtension, nil
}

// DiagramMarker is the text that stands for a diagram in a draft.
func DiagramMarker(file string) string { return "<<" + file + ">>" }

// DiagramFiles lists the diagrams the draft mentions, each once, in order.
func (d Draft) DiagramFiles() []string {
	var files []string
	seen := map[string]bool{}
	for _, match := range diagramMarker.FindAllStringSubmatch(d.Content, -1) {
		if file := match[1]; !seen[file] {
			seen[file] = true
			files = append(files, file)
		}
	}
	return files
}
