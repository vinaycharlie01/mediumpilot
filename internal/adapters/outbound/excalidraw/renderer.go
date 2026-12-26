// Package excalidraw draws Excalidraw scenes as PNG images. It does no I/O and
// needs no browser, so a diagram can be saved next to its draft offline.
//
// The result follows Excalidraw's own look (hand-drawn double lines, hachure
// fills and the Excalifont font) but not every pixel of it.
package excalidraw

import (
	"bytes"
	"context"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	"github.com/vinaycharlie01/mediumpilot/internal/domain"
)

const (
	padding = 24.0 // around the drawing, in scene units

	// Medium shows an image up to about 1400 pixels wide on a sharp screen, so
	// this width stays crisp. Small diagrams are not enlarged beyond maxScale.
	targetWidth  = 2000.0
	maxScale     = 4.0
	maxImageSide = 4000.0

	// Far more than any readable diagram takes; stops a scene of many huge shapes.
	renderTimeout = 20 * time.Second

	defaultStroke     = "#1e1e1e"
	defaultBackground = "#ffffff"
	defaultFontSize   = 20.0
	defaultLineWidth  = 2.0
)

// Renderer draws scenes. It is safe for concurrent use.
type Renderer struct{ fonts fonts }

// NewRenderer loads the built-in fonts.
func NewRenderer() (*Renderer, error) {
	loaded, err := loadFonts()
	if err != nil {
		return nil, err
	}
	return &Renderer{fonts: loaded}, nil
}

// Render draws elements, a JSON list of Excalidraw elements or the content of
// an .excalidraw file.
func (r *Renderer) Render(ctx context.Context, elements string) (domain.Diagram, error) {
	s, err := parseScene(elements)
	if err != nil {
		return domain.Diagram{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, renderTimeout)
	defer cancel()
	p := painter{scene: &s, text: typesetter{fonts: r.fonts}, canvas: canvas{bounds: emptyBox()}}
	background := p.color(s.background, defaultBackground, 100)
	background.A = 0xff // Medium shows images on white and on dark pages
	p.background = background

	if err := p.paint(ctx); err != nil { // measures only
		return domain.Diagram{}, err
	}
	size := p.canvas.bounds.size().add(point{2 * padding, 2 * padding})
	if math.IsInf(size.x, 0) || math.IsNaN(size.x) {
		return domain.Diagram{}, invalid("must contain something visible")
	}
	scale := min(max(targetWidth/size.x, 1), maxScale)
	scale = min(scale, maxImageSide/max(size.x, size.y))
	width, height := int(math.Ceil(size.x*scale)), int(math.Ceil(size.y*scale))

	p.canvas = canvas{
		image:  image.NewRGBA(image.Rect(0, 0, width, height)),
		scale:  scale,
		origin: p.canvas.bounds.min.sub(point{padding, padding}),
		bounds: emptyBox(),
	}
	draw.Draw(p.canvas.image, p.canvas.image.Bounds(), image.NewUniform(background), image.Point{}, draw.Src)
	if err := p.paint(ctx); err != nil {
		return domain.Diagram{}, err
	}
	if p.text.missing {
		s.warn("some characters, such as emoji or check marks, have no glyph in the built-in fonts and appear as boxes; replace them with plain words")
	}
	var out bytes.Buffer
	if err := png.Encode(&out, p.canvas.image); err != nil {
		return domain.Diagram{}, fmt.Errorf("encode png: %w", err)
	}
	return domain.Diagram{PNG: out.Bytes(), Width: width, Height: height, Warnings: s.warnings}, nil
}

// painter draws the elements of one scene.
type painter struct {
	scene      *scene
	text       typesetter
	canvas     canvas
	background color.NRGBA
}

func (p *painter) paint(ctx context.Context) error {
	for i := range p.scene.elements {
		if err := ctx.Err(); err != nil {
			return err
		}
		p.element(i, &p.scene.elements[i])
	}
	return nil
}

// brush holds an element's resolved style and its placement in the scene.
type brush struct {
	stroke, fill color.NRGBA
	width        float64
	roughness    float64
	random       *rand.Rand
	place        func(point) point
}

func (p *painter) element(index int, e *element) {
	opacity := 100.0
	if e.Opacity != nil {
		opacity = min(max(*e.Opacity, 0), 100)
	}
	b := brush{
		stroke:    p.color(e.StrokeColor, defaultStroke, opacity),
		fill:      p.color(e.BackgroundColor, "transparent", opacity),
		width:     defaultLineWidth,
		roughness: 1,
		random:    rand.New(rand.NewPCG(seed(e.ID), uint64(index))), //nolint:gosec // decoration, not security
	}
	if e.StrokeWidth > 0 {
		b.width = max(e.StrokeWidth, 0.5)
	}
	if e.Roughness != nil {
		b.roughness = min(max(*e.Roughness, 0), 3)
	}
	corner := point{e.X, e.Y}
	middle := point{e.Width / 2, e.Height / 2}
	b.place = func(q point) point {
		return corner.add(middle).add(q.sub(middle).turn(e.Angle))
	}

	switch e.Type {
	case "text":
		p.freeText(e, b)
	case "line", "arrow", "freedraw":
		p.line(e, b)
	default:
		p.shape(e, b)
	}
}

func seed(id string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(id)) // never fails
	return h.Sum64()
}

func (p *painter) shape(e *element, b brush) {
	w, h := e.Width, e.Height
	var outline []point
	room := point{w - 10, h - 10} // for the label, as in Excalidraw
	switch e.Type {
	case "ellipse":
		outline = ellipse(w, h)
		room = point{w/math.Sqrt2 - 10, h/math.Sqrt2 - 10}
	case "diamond":
		outline = diamond(w, h, e.rounded())
		room = point{w/2 + 10, h/2 + 10}
	default:
		radius := 0.0
		if e.rounded() {
			radius = min(32, math.Abs(w)/4, math.Abs(h)/4)
		}
		outline = rectangle(w, h, radius)
	}
	p.fillShape(e, b, outline)
	p.outline(e, b, outline, emptyBox())
	if e.Label != nil && strings.TrimSpace(e.Label.Text) != "" {
		block := p.text.fit(e.Label.Text, p.text.family(e.Label.FontFamily), orDefault(e.Label.FontSize, defaultFontSize), max(room.x, 1), max(room.y, 1))
		p.block(block, point{w / 2, h / 2}, "center", p.labelColor(e, b), b.place)
	}
}

func (p *painter) fillShape(e *element, b brush, outline []point) {
	if b.fill.A == 0 {
		return
	}
	if e.FillStyle == "" || e.FillStyle == "solid" {
		p.canvas.fill([][]point{placed(outline, b.place)}, b.fill)
		return
	}
	const slope = -41 * math.Pi / 180 // Excalidraw's hachure angle
	// At most a few hundred lines, however large the shape.
	gap := max(4*b.width, (math.Abs(e.Width)+math.Abs(e.Height))/400)
	lines := hatch(outline, slope, gap)
	if e.FillStyle == "cross-hatch" {
		lines = append(lines, hatch(outline, slope+math.Pi/2, gap)...)
	}
	var strokes [][]point
	for _, line := range lines {
		strokes = append(strokes, sketch(line, b.roughness, 1, b.random)...)
	}
	// All in one go: the cost of a call grows with the area that it covers.
	p.strokes(strokes, b.width/2, b.fill, b.place)
}

// outline draws a path in the element's line style, except inside the gap,
// which leaves room for a label.
func (p *painter) outline(e *element, b brush, path []point, gap box) {
	var on, off float64
	switch e.StrokeStyle {
	case "dashed":
		on, off = 8, 8+b.width
	case "dotted":
		on, off = 1.5, 6+b.width
	default:
		p.strokes(outside(sketch(path, b.roughness, 2, b.random), gap), b.width*0.85, b.stroke, b.place)
		return
	}
	single := sketch(path, b.roughness, 1, b.random)[0]
	p.strokes(outside(dashes(single, on, off), gap), b.width, b.stroke, b.place)
}

func (p *painter) strokes(lines [][]point, width float64, paint color.NRGBA, place func(point) point) {
	moved := make([][]point, len(lines))
	for i, line := range lines {
		moved[i] = placed(line, place)
	}
	p.canvas.stroke(moved, width, paint)
}

func placed(path []point, place func(point) point) []point {
	out := make([]point, len(path))
	for i, q := range path {
		out[i] = place(q)
	}
	return out
}

func (p *painter) line(e *element, b brush) {
	path := make([]point, 0, len(e.Points))
	for _, q := range e.Points {
		path = append(path, point{q[0], q[1]})
	}
	if len(path) < 2 {
		path = []point{{0, 0}, {e.Width, e.Height}}
	}
	closed := len(path) > 3 && path[0] == path[len(path)-1]
	if e.rounded() {
		path = smooth(path)
	}
	if closed && e.Type == "line" {
		p.fillShape(e, b, path)
	}
	if e.Type == "freedraw" {
		p.strokes([][]point{path}, b.width*1.5, b.stroke, b.place)
		return
	}

	gap := emptyBox()
	if e.Label != nil && strings.TrimSpace(e.Label.Text) != "" {
		block := p.text.layout(e.Label.Text, p.text.family(e.Label.FontFamily), orDefault(e.Label.FontSize, defaultFontSize), math.Inf(1))
		center := halfway(path)
		half := point{block.width()/2 + 6, block.height() / 2}
		gap.include(center.sub(half), center.add(half))
		p.block(block, center, "center", p.labelColor(e, b), b.place)
	}
	p.outline(e, b, path, gap)

	end := ""
	if e.Type == "arrow" {
		end = "arrow"
	}
	p.arrowhead(arrowhead(e.EndArrowhead, end), path, b)
	backwards := make([]point, len(path))
	for i, q := range path {
		backwards[len(path)-1-i] = q
	}
	p.arrowhead(arrowhead(e.StartArrowhead, ""), backwards, b)
}

func halfway(path []point) point {
	left := pathLength(path) / 2
	for i := 1; i < len(path); i++ {
		step := path[i].sub(path[i-1]).length()
		if step >= left && step > 0 {
			return lerp(path[i-1], path[i], left/step)
		}
		left -= step
	}
	return path[0]
}

// arrowhead draws the head at the end of path.
func (p *painter) arrowhead(kind string, path []point, b brush) {
	length := pathLength(path)
	if kind == "" || length == 0 {
		return
	}
	tip := path[len(path)-1]
	// Take the direction a little before the tip, where a curve has settled.
	size := min(25, length/2)
	if kind != "arrow" {
		size = min(15, length/2)
	}
	base := tip
	for i := len(path) - 2; i >= 0 && base.sub(tip).length() < size/2; i-- {
		base = path[i]
	}
	back := base.sub(tip)
	back = back.times(size / max(back.length(), 1e-9))
	side := func(degrees float64) point { return tip.add(back.turn(degrees * math.Pi / 180)) }

	switch {
	case strings.HasPrefix(kind, "triangle"):
		head := []point{tip, side(25), side(-25), tip}
		paint := b.stroke
		if strings.HasSuffix(kind, "outline") {
			paint = p.background
		}
		p.canvas.fill([][]point{placed(head, b.place)}, paint)
		p.strokes(sketch(head, b.roughness, 1, b.random), b.width, b.stroke, b.place)
	case kind == "bar":
		p.strokes([][]point{{tip.add(back.turn(math.Pi / 2).times(0.5)), tip.add(back.turn(-math.Pi / 2).times(0.5))}}, b.width, b.stroke, b.place)
	case kind == "dot" || strings.HasPrefix(kind, "circle"):
		circle := ellipse(size*0.7, size*0.7)
		for i := range circle {
			circle[i] = circle[i].add(tip).sub(point{size * 0.35, size * 0.35})
		}
		paint := b.stroke
		if strings.HasSuffix(kind, "outline") {
			paint = p.background
		}
		p.canvas.fill([][]point{placed(circle, b.place)}, paint)
		p.strokes([][]point{circle}, b.width, b.stroke, b.place)
	default:
		for _, wing := range []point{side(20), side(-20)} {
			p.strokes(sketch([]point{tip, wing}, b.roughness, 2, b.random), b.width*0.85, b.stroke, b.place)
		}
	}
}

// freeText draws a text element. Its lines are kept as they are: Excalidraw
// stores wrapped text with the line breaks in it.
func (p *painter) freeText(e *element, b brush) {
	block := p.text.layout(e.Text, p.text.family(e.FontFamily), orDefault(e.FontSize, defaultFontSize), math.Inf(1))
	anchor := point{0, block.height() / 2}
	switch e.TextAlign {
	case "center":
		anchor.x = orDefault(e.Width, block.width()) / 2
	case "right":
		anchor.x = orDefault(e.Width, block.width())
	}
	p.block(block, anchor, e.TextAlign, b.stroke, b.place)
}

// block draws lines of text, centered vertically on anchor and aligned to it.
func (p *painter) block(block textBlock, anchor point, align string, paint color.NRGBA, place func(point) point) {
	top := anchor.y - block.height()/2
	for i, line := range block.lines {
		x := anchor.x
		switch align {
		case "center":
			x -= block.widths[i] / 2
		case "right":
			x -= block.widths[i]
		}
		// The baseline of Excalifont, which suits the other fonts as well.
		baseline := top + (float64(i)*lineHeight+0.88)*block.size
		glyphs := p.text.outlines(block.family, line, block.size)
		for j, outline := range glyphs {
			for k := range outline {
				outline[k] = outline[k].add(point{x, baseline})
			}
			glyphs[j] = placed(outline, place)
		}
		p.canvas.fill(glyphs, paint)
	}
}

func (p *painter) labelColor(e *element, b brush) color.NRGBA {
	if e.Label.StrokeColor == "" {
		return b.stroke
	}
	return p.color(e.Label.StrokeColor, defaultStroke, 100)
}

func orDefault(value, fallback float64) float64 {
	if value == 0 {
		return fallback
	}
	return value
}

var namedColors = map[string]string{
	"black": "#000000", "white": "#ffffff", "red": "#e03131", "green": "#2f9e44", "blue": "#1971c2",
	"yellow": "#ffec99", "orange": "#f08c00", "gray": "#868e96", "grey": "#868e96",
}

// color reads "#rgb", "#rrggbb", "#rrggbbaa", a common name or "transparent".
// opacity is in percent.
func (p *painter) color(value, fallback string, opacity float64) color.NRGBA {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		value = fallback
	}
	if value == "transparent" {
		return color.NRGBA{}
	}
	if hex, ok := namedColors[value]; ok {
		value = hex
	}
	digits, isHex := strings.CutPrefix(value, "#")
	if len(digits) == 3 {
		digits = string([]byte{digits[0], digits[0], digits[1], digits[1], digits[2], digits[2]})
	}
	if len(digits) == 6 {
		digits += "ff"
	}
	number, err := strconv.ParseUint(digits, 16, 32)
	if !isHex || len(digits) != 8 || err != nil {
		p.scene.warn("some colors were not understood and replaced; use #rrggbb")
		number = 0x1e1e1eff
		if fallback != defaultStroke {
			return color.NRGBA{}
		}
	}
	alpha := float64(number&0xff) * opacity / 100
	return color.NRGBA{R: uint8(number >> 24), G: uint8(number >> 16), B: uint8(number >> 8), A: uint8(math.Round(alpha))} //nolint:gosec // each is one byte of number
}
