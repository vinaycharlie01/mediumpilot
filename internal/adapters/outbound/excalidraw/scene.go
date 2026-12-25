package excalidraw

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

// Limits on a scene. It comes from a model, so they bound time and memory; all
// are far above a readable diagram.
const (
	maxSceneBytes = 1 << 20
	maxElements   = 2000
	maxPoints     = 20000
	maxTextBytes  = 5000
	maxExtent     = 20000.0
)

// element holds the Excalidraw properties that matter for drawing. Both forms
// are accepted: finished elements of a .excalidraw file, and the short form
// that models write for the Excalidraw MCP server, where a shape carries its
// text in label and most properties are left out.
type element struct {
	Type            string          `json:"type"`
	ID              string          `json:"id"`
	X               float64         `json:"x"`
	Y               float64         `json:"y"`
	Width           float64         `json:"width"`
	Height          float64         `json:"height"`
	Angle           float64         `json:"angle"` // radians, clockwise
	StrokeColor     string          `json:"strokeColor"`
	BackgroundColor string          `json:"backgroundColor"`
	FillStyle       string          `json:"fillStyle"`
	StrokeStyle     string          `json:"strokeStyle"`
	StrokeWidth     float64         `json:"strokeWidth"`
	Roughness       *float64        `json:"roughness"`
	Opacity         *float64        `json:"opacity"`
	Roundness       json.RawMessage `json:"roundness"`
	Points          [][]float64     `json:"points"`
	StartArrowhead  json.RawMessage `json:"startArrowhead"`
	EndArrowhead    json.RawMessage `json:"endArrowhead"`
	Text            string          `json:"text"`
	FontSize        float64         `json:"fontSize"`
	FontFamily      json.RawMessage `json:"fontFamily"`
	TextAlign       string          `json:"textAlign"`
	Label           *label          `json:"label"`
	IsDeleted       bool            `json:"isDeleted"`
	IDs             string          `json:"ids"` // of the "delete" pseudo-element
}

type label struct {
	Text        string          `json:"text"`
	FontSize    float64         `json:"fontSize"`
	FontFamily  json.RawMessage `json:"fontFamily"`
	StrokeColor string          `json:"strokeColor"`
}

type scene struct {
	elements   []element
	background string
	warnings   []string
}

func invalid(reason string) error {
	return &domain.ValidationError{Field: "diagram elements", Reason: reason}
}

// parseScene reads a JSON list of elements, or an .excalidraw file.
func parseScene(source string) (scene, error) {
	if len(source) > maxSceneBytes {
		return scene{}, invalid(fmt.Sprintf("must be at most %d bytes of JSON", maxSceneBytes))
	}
	var file struct {
		Elements []element `json:"elements"`
		AppState struct {
			Background string `json:"viewBackgroundColor"`
		} `json:"appState"`
	}
	data := []byte(strings.TrimSpace(source))
	var err error
	if bytes.HasPrefix(data, []byte("[")) {
		err = json.Unmarshal(data, &file.Elements)
	} else {
		err = json.Unmarshal(data, &file)
	}
	if err != nil {
		return scene{}, invalid("must be a JSON list of Excalidraw elements, or the content of an .excalidraw file")
	}
	if len(file.Elements) > maxElements {
		return scene{}, invalid(fmt.Sprintf("must be at most %d", maxElements))
	}
	s := scene{background: file.AppState.Background}
	for _, e := range file.Elements {
		if err := s.add(e); err != nil {
			return scene{}, err
		}
	}
	if err := s.check(); err != nil {
		return scene{}, err
	}
	return s, nil
}

func (s *scene) add(e element) error {
	switch e.Type {
	case "rectangle", "ellipse", "diamond", "line", "arrow", "freedraw", "text":
		if !e.IsDeleted {
			s.elements = append(s.elements, e)
		}
	case "delete":
		ids := strings.FieldsFunc(e.IDs, func(r rune) bool { return r == ',' || r == ' ' })
		s.elements = slices.DeleteFunc(s.elements, func(e element) bool { return e.ID != "" && slices.Contains(ids, e.ID) })
	case "cameraUpdate":
		// Moves the view while the diagram is drawn; the picture shows everything.
	case "restoreCheckpoint":
		return invalid("must list every element; a checkpoint is known only to the Excalidraw server")
	default:
		s.warn("some elements were left out: only shapes, lines, arrows, freehand drawing and text are supported")
	}
	return nil
}

func (s *scene) warn(text string) {
	if !slices.Contains(s.warnings, text) {
		s.warnings = append(s.warnings, text)
	}
}

func (s *scene) check() error {
	if len(s.elements) == 0 {
		return invalid("must contain at least one shape, line, arrow or text")
	}
	points := 0
	for i := range s.elements {
		e := &s.elements[i]
		points += len(e.Points)
		for _, p := range e.Points {
			if len(p) < 2 || !inRange(p[0], p[1]) {
				return invalid("must have points of two numbers in a sensible range")
			}
		}
		if !inRange(e.X, e.Y, e.Width, e.Height, e.Angle) {
			return invalid("must have positions and sizes in a sensible range")
		}
		if e.StrokeWidth < 0 || e.StrokeWidth > 100 || !fontSizeOK(e.FontSize) || (e.Label != nil && !fontSizeOK(e.Label.FontSize)) {
			return invalid("must have line widths up to 100 and font sizes up to 500")
		}
		if len(e.Text) > maxTextBytes || (e.Label != nil && len(e.Label.Text) > maxTextBytes) {
			return invalid(fmt.Sprintf("must have texts of at most %d bytes", maxTextBytes))
		}
	}
	if points > maxPoints {
		return invalid(fmt.Sprintf("must have at most %d points", maxPoints))
	}
	return nil
}

func inRange(values ...float64) bool {
	for _, v := range values {
		if math.Abs(v) > maxExtent {
			return false
		}
	}
	return true
}

func fontSizeOK(size float64) bool { return size >= 0 && size <= 500 }

// arrowhead returns the name of an arrowhead: fallback if the property is
// missing, and "" if it is null, which means none.
func arrowhead(raw json.RawMessage, fallback string) string {
	if len(raw) == 0 {
		return fallback
	}
	var name string
	if json.Unmarshal(raw, &name) != nil {
		return ""
	}
	return name
}

func (e *element) rounded() bool { return len(e.Roundness) > 0 && string(e.Roundness) != "null" }
