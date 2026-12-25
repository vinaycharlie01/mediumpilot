package excalidraw

import (
	_ "embed" // for the font
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Excalifont is Excalidraw's handwriting font, under the SIL Open Font License
// in font/OFL.txt.
//
//go:embed font/Excalifont-Regular.ttf
var excalifont []byte

const (
	lineHeight = 1.25 // of the font size, as in Excalidraw
	// Glyphs are loaded at this size and scaled, so one outline fits all sizes.
	unitsPerEm = 1000
)

type fonts struct{ hand, sans, mono *sfnt.Font }

func loadFonts() (fonts, error) {
	var f fonts
	for _, item := range []struct {
		data   []byte
		target **sfnt.Font
	}{{excalifont, &f.hand}, {goregular.TTF, &f.sans}, {gomono.TTF, &f.mono}} {
		parsed, err := sfnt.Parse(item.data)
		if err != nil {
			return fonts{}, fmt.Errorf("parse font: %w", err)
		}
		*item.target = parsed
	}
	return f, nil
}

// typesetter lays out text for one rendering; its buffer is not safe to share.
type typesetter struct {
	fonts   fonts
	buffer  sfnt.Buffer
	missing bool // a character had no glyph in any font
}

// family maps Excalidraw's font numbers to the fonts at hand: handwriting by
// default, a sans-serif for Helvetica, Nunito and Liberation Sans, and a
// monospaced one for Cascadia and Comic Shanns.
func (t *typesetter) family(raw json.RawMessage) *sfnt.Font {
	switch strings.TrimSpace(string(raw)) {
	case "2", "6", "9":
		return t.fonts.sans
	case "3", "8":
		return t.fonts.mono
	default:
		return t.fonts.hand
	}
}

// glyph finds a character in the wanted font or, if it is not there, in the
// sans-serif one, which has arrows and other symbols.
func (t *typesetter) glyph(family *sfnt.Font, r rune) (*sfnt.Font, sfnt.GlyphIndex) {
	for _, candidate := range []*sfnt.Font{family, t.fonts.sans} {
		if index, err := candidate.GlyphIndex(&t.buffer, r); err == nil && index != 0 {
			return candidate, index
		}
	}
	t.missing = true
	return family, 0 // drawn as the font's empty box
}

func (t *typesetter) width(family *sfnt.Font, text string, size float64) float64 {
	total := 0.0
	for _, r := range text {
		source, index := t.glyph(family, r)
		if advance, err := source.GlyphAdvance(&t.buffer, index, fixed.I(unitsPerEm), font.HintingNone); err == nil {
			total += fromFixed(advance)
		}
	}
	return total * size / unitsPerEm
}

func fromFixed(v fixed.Int26_6) float64 { return float64(v) / 64 }

// outlines returns the glyphs of one line whose baseline starts at the origin.
func (t *typesetter) outlines(family *sfnt.Font, text string, size float64) [][]point {
	var out [][]point
	x := 0.0
	for _, r := range text {
		source, index := t.glyph(family, r)
		segments, err := source.LoadGlyph(&t.buffer, index, fixed.I(unitsPerEm), nil)
		if err == nil {
			out = append(out, flatten(segments, x, size/unitsPerEm)...)
		}
		if advance, err := source.GlyphAdvance(&t.buffer, index, fixed.I(unitsPerEm), font.HintingNone); err == nil {
			x += fromFixed(advance) * size / unitsPerEm
		}
	}
	return out
}

func flatten(segments sfnt.Segments, x, scale float64) [][]point {
	const steps = 6
	var outlines [][]point
	var current []point
	convert := func(p fixed.Point26_6) point {
		return point{x + fromFixed(p.X)*scale, fromFixed(p.Y) * scale}
	}
	for _, segment := range segments {
		if segment.Op == sfnt.SegmentOpMoveTo {
			if len(current) > 0 {
				outlines = append(outlines, current)
			}
			current = []point{convert(segment.Args[0])}
			continue
		}
		from := current[len(current)-1]
		a, b, c := convert(segment.Args[0]), convert(segment.Args[1]), convert(segment.Args[2])
		switch segment.Op {
		case sfnt.SegmentOpLineTo:
			current = append(current, a)
		case sfnt.SegmentOpQuadTo:
			for i := 1; i <= steps; i++ {
				s := float64(i) / steps
				current = append(current, lerp(lerp(from, a, s), lerp(a, b, s), s))
			}
		case sfnt.SegmentOpCubeTo:
			for i := 1; i <= steps; i++ {
				s := float64(i) / steps
				ab, bc := lerp(from, a, s), lerp(a, b, s)
				cd := lerp(b, c, s)
				current = append(current, lerp(lerp(ab, bc, s), lerp(bc, cd, s), s))
			}
		}
	}
	if len(current) > 0 {
		outlines = append(outlines, current)
	}
	return outlines
}

// textBlock is text broken into lines at one font size.
type textBlock struct {
	lines  []string
	widths []float64
	family *sfnt.Font
	size   float64
}

func (b textBlock) width() float64 {
	widest := 0.0
	for _, w := range b.widths {
		widest = max(widest, w)
	}
	return widest
}

func (b textBlock) height() float64 { return float64(len(b.lines)) * b.size * lineHeight }

// layout breaks text at its line breaks and, unless maxWidth is infinite,
// between words so that lines fit.
func (t *typesetter) layout(text string, family *sfnt.Font, size, maxWidth float64) textBlock {
	block := textBlock{family: family, size: size}
	add := func(line string) {
		block.lines = append(block.lines, line)
		block.widths = append(block.widths, t.width(family, line, size))
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\t", "    ")
	for paragraph := range strings.SplitSeq(text, "\n") {
		if math.IsInf(maxWidth, 1) {
			add(paragraph)
			continue
		}
		line := ""
		for _, word := range strings.Fields(paragraph) {
			longer := strings.TrimSpace(line + " " + word)
			if line != "" && t.width(family, longer, size) > maxWidth {
				add(line)
				longer = word
			}
			line = longer
		}
		add(line)
	}
	return block
}

// fit lays out a label in the given space, with a smaller font if it needs one.
func (t *typesetter) fit(text string, family *sfnt.Font, size, width, height float64) textBlock {
	const smallest = 8
	for {
		block := t.layout(text, family, size, width)
		if size <= smallest || (block.width() <= width && block.height() <= height) {
			return block
		}
		size = max(size*0.92, smallest)
	}
}
