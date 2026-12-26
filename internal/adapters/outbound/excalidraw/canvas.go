package excalidraw

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/vector"
)

type point struct{ x, y float64 }

func (p point) add(q point) point      { return point{p.x + q.x, p.y + q.y} }
func (p point) sub(q point) point      { return point{p.x - q.x, p.y - q.y} }
func (p point) times(f float64) point  { return point{p.x * f, p.y * f} }
func (p point) length() float64        { return math.Hypot(p.x, p.y) }
func lerp(a, b point, t float64) point { return a.add(b.sub(a).times(t)) }
func (p point) turn(angle float64) point { // clockwise on screen, where y points down
	sin, cos := math.Sincos(angle)
	return point{p.x*cos - p.y*sin, p.x*sin + p.y*cos}
}

// box is an axis-aligned bounding box.
type box struct{ min, max point }

func emptyBox() box {
	inf := math.Inf(1)
	return box{point{inf, inf}, point{-inf, -inf}}
}

func (b *box) include(points ...point) {
	for _, p := range points {
		b.min = point{min(b.min.x, p.x), min(b.min.y, p.y)}
		b.max = point{max(b.max.x, p.x), max(b.max.y, p.y)}
	}
}

func (b box) contains(p point) bool {
	return p.x >= b.min.x && p.x <= b.max.x && p.y >= b.min.y && p.y <= b.max.y
}

func (b box) size() point { return b.max.sub(b.min) }

// canvas receives filled outlines in scene coordinates. The first pass over a
// scene has no image and only measures; the second one paints.
type canvas struct {
	bounds box
	image  *image.RGBA // nil while measuring
	scale  float64
	origin point // scene position of the image's corner
}

// fill paints the area inside the outlines. Outlines that turn the same way
// add up, and one that turns the other way cuts a hole, as in font glyphs.
func (c *canvas) fill(outlines [][]point, paint color.NRGBA) {
	if paint.A == 0 {
		return
	}
	area := emptyBox()
	for _, outline := range outlines {
		area.include(outline...)
	}
	if area.min.x > area.max.x {
		return
	}
	c.bounds.include(area.min, area.max)
	if c.image == nil {
		return
	}
	// Rasterize only the pixels touched: most shapes are small.
	from, to := c.pixel(area.min), c.pixel(area.max)
	target := image.Rect(int(from.x)-1, int(from.y)-1, int(to.x)+2, int(to.y)+2).Intersect(c.image.Bounds())
	if target.Empty() {
		return
	}
	raster := vector.NewRasterizer(target.Dx(), target.Dy())
	raster.DrawOp = draw.Over
	corner := point{float64(target.Min.X), float64(target.Min.Y)}
	for _, outline := range outlines {
		for i, p := range outline {
			p = c.pixel(p).sub(corner)
			if i == 0 {
				raster.MoveTo(float32(p.x), float32(p.y))
			} else {
				raster.LineTo(float32(p.x), float32(p.y))
			}
		}
		raster.ClosePath()
	}
	raster.Draw(c.image, target, image.NewUniform(paint), image.Point{})
}

func (c *canvas) pixel(p point) point { return p.sub(c.origin).times(c.scale) }

// stroke paints lines of the given width with round ends and joins.
func (c *canvas) stroke(lines [][]point, width float64, paint color.NRGBA) {
	var outlines [][]point
	for _, line := range lines {
		for _, run := range smoothRuns(line) {
			outlines = append(outlines, ribbon(run, width/2))
		}
	}
	c.fill(outlines, paint)
}

// smoothRuns cuts a line at its sharp corners and drops repeated points. The
// round ends of the runs then make a round join.
func smoothRuns(line []point) [][]point {
	const sharp = 0.9 // cosine of about 25 degrees
	var runs [][]point
	var run []point
	for _, p := range line {
		n := len(run)
		if n > 0 && p.sub(run[n-1]).length() < 1e-6 {
			continue
		}
		if n > 1 {
			before, after := run[n-1].sub(run[n-2]), p.sub(run[n-1])
			if before.x*after.x+before.y*after.y < sharp*before.length()*after.length() {
				runs = append(runs, run)
				run = []point{run[n-1]}
			}
		}
		run = append(run, p)
	}
	if len(run) > 1 {
		runs = append(runs, run)
	}
	return runs
}

// ribbon outlines a thick line with round ends as one polygon, always turning
// the same way. A polygon per segment would show the seams between them.
func ribbon(run []point, radius float64) []point {
	const steps = 6 // per half circle; smooth at the widths diagrams use
	last := len(run) - 1
	side := func(i int) point { // offset to the right of the line at point i
		along := run[min(i+1, last)].sub(run[max(i-1, 0)])
		return point{-along.y, along.x}.times(radius / max(along.length(), 1e-9))
	}
	outline := make([]point, 0, 2*(len(run)+steps))
	end := func(center, from point) {
		for i := 1; i < steps; i++ {
			outline = append(outline, center.add(from.turn(math.Pi*float64(i)/steps)))
		}
	}
	for i := last; i >= 0; i-- {
		outline = append(outline, run[i].add(side(i)))
	}
	end(run[0], side(0))
	for i := range run {
		outline = append(outline, run[i].sub(side(i)))
	}
	end(run[last], side(last).times(-1))
	return outline
}
