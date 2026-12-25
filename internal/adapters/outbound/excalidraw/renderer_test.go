package excalidraw

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

func render(t *testing.T, elements string) (domain.Diagram, image.Image) {
	t.Helper()
	renderer, err := NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	diagram, err := renderer.Render(t.Context(), elements)
	if err != nil {
		t.Fatal(err)
	}
	picture, err := png.Decode(bytes.NewReader(diagram.PNG))
	if err != nil {
		t.Fatal(err)
	}
	if size := picture.Bounds().Size(); size != image.Pt(diagram.Width, diagram.Height) {
		t.Errorf("picture is %v, reported %dx%d", size, diagram.Width, diagram.Height)
	}
	return diagram, picture
}

func hex(c color.Color) [3]uint8 {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	return [3]uint8{n.R, n.G, n.B}
}

// The sample uses every element type and style; set DIAGRAM_OUT to look at it.
func TestRenderSample(t *testing.T) {
	source, err := os.ReadFile("testdata/flow.json")
	if err != nil {
		t.Fatal(err)
	}
	first, _ := render(t, string(source))
	if first.Width != 2001 && first.Width != 2000 || len(first.Warnings) != 0 {
		t.Errorf("width = %d, warnings = %q", first.Width, first.Warnings)
	}
	second, _ := render(t, `{"type":"excalidraw","elements":`+string(source)+`}`)
	if !bytes.Equal(first.PNG, second.PNG) {
		t.Error("the same scene gave two different pictures")
	}
	if out := os.Getenv("DIAGRAM_OUT"); out != "" {
		if err := os.WriteFile(out, first.PNG, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRenderPaintsWhereExpected(t *testing.T) {
	// 100x50 plus padding on each side, drawn at 4x: the top edge is around y = 100.
	_, picture := render(t, `[{"type":"rectangle","width":100,"height":50,"backgroundColor":"#a5d8ff","roughness":0}]`)
	size := picture.Bounds().Size()
	if got := hex(picture.At(2, 2)); got != [3]uint8{255, 255, 255} {
		t.Errorf("corner = %v, want the white background", got)
	}
	if got := hex(picture.At(size.X/2, size.Y/2)); got != [3]uint8{0xa5, 0xd8, 0xff} {
		t.Errorf("middle = %v, want the fill", got)
	}
	if got := hex(picture.At(size.X/2, 100)); got != [3]uint8{0x1e, 0x1e, 0x1e} {
		t.Errorf("top edge = %v, want the stroke", got)
	}
}

func TestDeletedElementsAreNotDrawn(t *testing.T) {
	with, _ := render(t, `[{"type":"ellipse","id":"a","width":50,"height":50}]`)
	without, _ := render(t, `[{"type":"ellipse","id":"a","width":50,"height":50},
		{"type":"text","id":"b","x":900,"text":"gone"},{"type":"delete","ids":"b"},
		{"type":"text","id":"c","x":900,"text":"gone","isDeleted":true}]`)
	if !bytes.Equal(with.PNG, without.PNG) {
		t.Error("deleted elements changed the picture")
	}
}

func TestRenderWarns(t *testing.T) {
	tests := map[string]string{
		`{"type":"image","width":10,"height":10}`:    "left out",
		`{"type":"text","text":"rocket 🚀"}`:          "emoji",
		`{"type":"line","strokeColor":"rgb(1,2,3)"}`: "colors",
	}
	for element, want := range tests {
		diagram, _ := render(t, `[{"type":"rectangle","width":10,"height":10},`+element+`]`)
		if len(diagram.Warnings) != 1 || !strings.Contains(diagram.Warnings[0], want) {
			t.Errorf("%s gave warnings %q, want one about %q", element, diagram.Warnings, want)
		}
	}
	if diagram, _ := render(t, `[{"type":"text","text":"é → Ж"}]`); len(diagram.Warnings) != 0 {
		t.Errorf("warnings = %q", diagram.Warnings)
	}
}

func TestRenderRejectsBadScenes(t *testing.T) {
	renderer, err := NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	for name, source := range map[string]string{
		"empty":          "",
		"not json":       "draw a box",
		"no elements":    "[]",
		"nothing shown":  `[{"type":"cameraUpdate"}]`,
		"invisible":      `[{"type":"rectangle","width":9,"height":9,"strokeColor":"transparent"}]`,
		"checkpoint":     `[{"type":"restoreCheckpoint","id":"x"},{"type":"text","text":"a"}]`,
		"huge position":  `[{"type":"text","text":"a","x":1e300}]`,
		"huge font":      `[{"type":"text","text":"a","fontSize":1e6}]`,
		"broken point":   `[{"type":"line","points":[[1]]}]`,
		"long text":      `[{"type":"text","text":"` + strings.Repeat("a", maxTextBytes+1) + `"}]`,
		"many elements":  "[" + strings.Repeat(`{"type":"line"},`, maxElements) + `{"type":"line"}]`,
		"oversized json": strings.Repeat(" ", maxSceneBytes+1),
	} {
		if _, err := renderer.Render(t.Context(), source); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := renderer.Render(ctx, `[{"type":"text","text":"a"}]`); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

// Sizes and numbers at their limits must neither crash nor take long.
func TestRenderExtremes(t *testing.T) {
	for name, source := range map[string]string{
		"zero size":     `[{"type":"rectangle"},{"type":"ellipse"},{"type":"diamond"},{"type":"arrow"},{"type":"text","text":"x"}]`,
		"negative size": `[{"type":"rectangle","width":-50,"height":-20,"roundness":{"type":3},"label":{"text":"x"},"backgroundColor":"#fff"}]`,
		"very large":    `[{"type":"rectangle","width":20000,"height":3000,"fillStyle":"cross-hatch","backgroundColor":"red","strokeWidth":0.01,"strokeStyle":"dotted"}]`,
		"very thin":     `[{"type":"line","points":[[0,0],[20000,0]]}]`,
		"long label":    `[{"type":"rectangle","width":60,"height":30,"label":{"text":"` + strings.Repeat("word ", 900) + `"}}]`,
	} {
		t.Run(name, func(t *testing.T) { render(t, source) })
	}
}
