package excalidraw

import (
	"math"
	"math/rand/v2"
	"slices"
)

// The hand-drawn look: like Excalidraw, every line is drawn twice, each time
// with slightly different small deviations. The random source is seeded per
// element, so the same scene always gives the same picture.

const (
	sampleStep = 4.0  // distance between points of a sketched line
	knotStep   = 45.0 // distance between independent deviations
	deviation  = 1.1  // largest deviation at roughness 1
)

// sketch returns the strokes for a path.
func sketch(path []point, roughness float64, passes int, random *rand.Rand) [][]point {
	if roughness <= 0 {
		return [][]point{path}
	}
	length := pathLength(path)
	amount := min(deviation*roughness, length/12) // keep short lines straight
	samples := resample(path, sampleStep)
	strokes := make([][]point, 0, passes)
	for range passes {
		knots := make([]point, int(length/knotStep)+2)
		for i := range knots {
			knots[i] = point{(2*random.Float64() - 1) * amount, (2*random.Float64() - 1) * amount}
		}
		stroke := make([]point, len(samples))
		for i, p := range samples {
			position := float64(i) / float64(max(len(samples)-1, 1)) * float64(len(knots)-1)
			knot := min(int(position), len(knots)-2)
			t := position - float64(knot)
			t = t * t * (3 - 2*t) // ease, so that the line bends and has no corners
			stroke[i] = p.add(lerp(knots[knot], knots[knot+1], t))
		}
		strokes = append(strokes, stroke)
	}
	return strokes
}

func pathLength(path []point) float64 {
	length := 0.0
	for i := 1; i < len(path); i++ {
		length += path[i].sub(path[i-1]).length()
	}
	return length
}

// resample adds points so that neighbours are at most step apart. It keeps the
// original ones, and with them the corners.
func resample(path []point, step float64) []point {
	if len(path) == 0 {
		return nil
	}
	out := []point{path[0]}
	for i := 1; i < len(path); i++ {
		parts := int(math.Ceil(path[i].sub(path[i-1]).length() / step))
		for part := 1; part <= parts; part++ {
			out = append(out, lerp(path[i-1], path[i], float64(part)/float64(parts)))
		}
	}
	return out
}

// dashes cuts a path into pieces of length on with gaps of length off.
func dashes(path []point, on, off float64) [][]point {
	var pieces [][]point
	var piece []point
	drawing, left := true, on
	for i, p := range path {
		if i == 0 {
			piece = []point{p}
			continue
		}
		from := path[i-1]
		for {
			distance := p.sub(from).length()
			if distance < left {
				left -= distance
				break
			}
			cut := lerp(from, p, left/max(distance, 1e-9))
			if drawing {
				pieces = append(pieces, append(piece, cut))
			}
			drawing = !drawing
			left, from, piece = off, cut, []point{cut}
			if drawing {
				left = on
			}
		}
		if drawing {
			piece = append(piece, p)
		}
	}
	if drawing && len(piece) > 1 {
		pieces = append(pieces, piece)
	}
	return pieces
}

// outside returns the parts of the lines that are not in the gap.
func outside(lines [][]point, gap box) [][]point {
	var parts [][]point
	for _, line := range lines {
		var part []point
		for _, p := range resample(line, sampleStep) {
			if !gap.contains(p) {
				part = append(part, p)
				continue
			}
			if len(part) > 1 {
				parts = append(parts, part)
			}
			part = nil
		}
		if len(part) > 1 {
			parts = append(parts, part)
		}
	}
	return parts
}

// hatch fills a closed outline with parallel lines at the given angle.
func hatch(outline []point, angle, gap float64) [][]point {
	turned := make([]point, len(outline))
	area := emptyBox()
	for i, p := range outline {
		turned[i] = p.turn(-angle)
	}
	area.include(turned...)
	var lines [][]point
	for y := area.min.y + gap/2; y < area.max.y; y += gap {
		var crossings []float64
		for i, a := range turned {
			b := turned[(i+1)%len(turned)]
			if (a.y <= y) != (b.y <= y) {
				crossings = append(crossings, a.x+(y-a.y)/(b.y-a.y)*(b.x-a.x))
			}
		}
		slices.Sort(crossings)
		for i := 0; i+1 < len(crossings); i += 2 {
			lines = append(lines, []point{point{crossings[i], y}.turn(angle), point{crossings[i+1], y}.turn(angle)})
		}
	}
	return lines
}

// The outlines below are closed: the last point equals the first.

func rectangle(w, h, radius float64) []point {
	if radius <= 0 {
		return []point{{0, 0}, {w, 0}, {w, h}, {0, h}, {0, 0}}
	}
	var path []point
	for _, corner := range []struct{ from, at, to point }{
		{point{w - radius, 0}, point{w, 0}, point{w, radius}},
		{point{w, h - radius}, point{w, h}, point{w - radius, h}},
		{point{radius, h}, point{0, h}, point{0, h - radius}},
		{point{0, radius}, point{0, 0}, point{radius, 0}},
	} {
		path = append(path, bend(corner.from, corner.at, corner.to)...)
	}
	return append(path, path[0])
}

func diamond(w, h float64, rounded bool) []point {
	corners := []point{{w / 2, 0}, {w, h / 2}, {w / 2, h}, {0, h / 2}}
	if !rounded {
		return append(corners, corners[0])
	}
	var path []point
	for i, corner := range corners {
		before, after := corners[(i+3)%4], corners[(i+1)%4]
		path = append(path, bend(lerp(corner, before, 0.15), corner, lerp(corner, after, 0.15))...)
	}
	return append(path, path[0])
}

func ellipse(w, h float64) []point {
	const steps = 72
	path := make([]point, steps+1)
	for i := range path {
		sin, cos := math.Sincos(2 * math.Pi * float64(i%steps) / steps)
		path[i] = point{w / 2 * (1 + cos), h / 2 * (1 + sin)}
	}
	return path
}

// bend is a quadratic curve that rounds the corner at.
func bend(from, at, to point) []point {
	const steps = 8
	path := make([]point, steps+1)
	for i := range path {
		t := float64(i) / steps
		path[i] = lerp(lerp(from, at, t), lerp(at, to, t), t)
	}
	return path
}

// smooth draws a curve through all points (Catmull-Rom).
func smooth(points []point) []point {
	const steps = 16
	if len(points) < 3 {
		return points
	}
	at := func(i int) point { return points[min(max(i, 0), len(points)-1)] }
	path := []point{points[0]}
	for i := range len(points) - 1 {
		a, b, c, d := at(i-1), at(i), at(i+1), at(i+2)
		for step := 1; step <= steps; step++ {
			t := float64(step) / steps
			path = append(path, b.times(2).
				add(c.sub(a).times(t)).
				add(a.times(2).sub(b.times(5)).add(c.times(4)).sub(d).times(t*t)).
				add(b.times(3).sub(a).sub(c.times(3)).add(d).times(t*t*t)).
				times(0.5))
		}
	}
	return path
}
