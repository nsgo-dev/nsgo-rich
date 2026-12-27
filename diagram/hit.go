package diagram

import (
	"math"

	"github.com/firede/limu/scene"
)

// maxMarkerReach bounds every marker outline's distance from Marker.At across
// all limu diagram types (at most 18 in ER and 16 in class diagrams).
const maxMarkerReach = 24

// itemAt is limumygo's scene hit test, kept here because the native canvas needs the item rather than only the scene's bounds. Items drawn later are on top, and edge lines remain targetable with a small pointer slop.
func itemAt(sc *scene.Scene, p scene.Point, slop float64) *scene.Item {
	for i := len(sc.Items) - 1; i >= 0; i-- {
		if hits(&sc.Items[i], p, slop) {
			return &sc.Items[i]
		}
	}
	return nil
}

func hits(it *scene.Item, p scene.Point, slop float64) bool {
	if labelHolds(it, p) {
		return true
	}
	if it.Kind == scene.Edge || linesOnly(it) {
		for _, part := range it.Parts {
			if part.Path == nil {
				if near(part.Box, p, slop) {
					return true
				}
				continue
			}
			if !near(part.Path.Bounds(), p, slop) {
				continue
			}
			if pathNear(part.Path, p, slop) {
				return true
			}
		}
		markerSlop := maxMarkerReach + slop
		for _, marker := range it.Ends {
			if marker.Type == "" {
				continue
			}
			if math.Abs(p.X-marker.At.X) > markerSlop || math.Abs(p.Y-marker.At.Y) > markerSlop {
				continue
			}
			for _, part := range marker.Outline() {
				b := part.Box
				if part.Path != nil {
					b = part.Path.Bounds()
				}
				if near(b, p, slop) {
					return true
				}
			}
		}
		if len(it.Parts) == 0 {
			for i := 1; i < len(it.Route); i++ {
				if segmentNear(it.Route[i-1], it.Route[i], p, slop) {
					return true
				}
			}
		}
		return false
	}
	if it.Box.W > 0 || it.Box.H > 0 {
		return it.Box.Contains(p)
	}
	for _, part := range it.Parts {
		b := part.Box
		if part.Path != nil {
			b = part.Path.Bounds()
		}
		if b.Contains(p) {
			return true
		}
	}
	return false
}

// pathNear tests whether p lies within slop of any segment or Bézier curve in
// sp without allocating flattened polylines. Curves are pruned by their
// control-point bounding box and subdivided recursively on the stack when near.
func pathNear(sp *scene.Path, p scene.Point, slop float64) bool {
	if !(slop >= 0) {
		return false
	}
	var start, at scene.Point
	hasStart := false
	arg := 0
	args := sp.Args
	for _, op := range sp.Ops {
		switch op {
		case scene.MoveTo:
			at = scene.Point{X: args[arg], Y: args[arg+1]}
			start = at
			hasStart = true
			arg += 2
		case scene.LineTo:
			next := scene.Point{X: args[arg], Y: args[arg+1]}
			arg += 2
			if !hasStart {
				start = at
				hasStart = true
			}
			if segmentNear(at, next, p, slop) {
				return true
			}
			at = next
		case scene.QuadTo:
			c := scene.Point{X: args[arg], Y: args[arg+1]}
			next := scene.Point{X: args[arg+2], Y: args[arg+3]}
			arg += 4
			if !hasStart {
				start = at
				hasStart = true
			}
			if quadNear(at, c, next, p, slop, 0) {
				return true
			}
			at = next
		case scene.CubeTo:
			c1 := scene.Point{X: args[arg], Y: args[arg+1]}
			c2 := scene.Point{X: args[arg+2], Y: args[arg+3]}
			next := scene.Point{X: args[arg+4], Y: args[arg+5]}
			arg += 6
			if !hasStart {
				start = at
				hasStart = true
			}
			if cubeNear(at, c1, c2, next, p, slop, 0) {
				return true
			}
			at = next
		case scene.Close:
			if hasStart && at != start {
				if segmentNear(at, start, p, slop) {
					return true
				}
				at = start
			}
			hasStart = false
		}
	}
	return false
}

func midpoint(a, b scene.Point) scene.Point {
	return scene.Point{X: (a.X + b.X) * 0.5, Y: (a.Y + b.Y) * 0.5}
}

func quadNear(p0, p1, p2, p scene.Point, slop float64, depth int) bool {
	minX := min(p0.X, p1.X, p2.X)
	maxX := max(p0.X, p1.X, p2.X)
	if p.X < minX-slop || p.X > maxX+slop {
		return false
	}
	minY := min(p0.Y, p1.Y, p2.Y)
	maxY := max(p0.Y, p1.Y, p2.Y)
	if p.Y < minY-slop || p.Y > maxY+slop {
		return false
	}
	// Max deviation from chord p0..p2 is 0.25 * |p0 - 2*p1 + p2|; flatness <= 0.05 -> |...|^2 <= 0.04.
	dx := p0.X - 2*p1.X + p2.X
	dy := p0.Y - 2*p1.Y + p2.Y
	if depth >= 10 || dx*dx+dy*dy <= 0.04 {
		return segmentNear(p0, p2, p, slop)
	}
	m01 := midpoint(p0, p1)
	m12 := midpoint(p1, p2)
	m := midpoint(m01, m12)
	return quadNear(p0, m01, m, p, slop, depth+1) || quadNear(m, m12, p2, p, slop, depth+1)
}

func cubeNear(p0, p1, p2, p3, p scene.Point, slop float64, depth int) bool {
	minX := min(p0.X, p1.X, p2.X, p3.X)
	maxX := max(p0.X, p1.X, p2.X, p3.X)
	if p.X < minX-slop || p.X > maxX+slop {
		return false
	}
	minY := min(p0.Y, p1.Y, p2.Y, p3.Y)
	maxY := max(p0.Y, p1.Y, p2.Y, p3.Y)
	if p.Y < minY-slop || p.Y > maxY+slop {
		return false
	}
	// Classical cubic Bézier flatness bound: max deviation <= 0.25 * sqrt(max(ux^2, vx^2) + max(uy^2, vy^2)); flatness <= 0.05 -> <= 0.04.
	ux := 3*p1.X - 2*p0.X - p3.X
	uy := 3*p1.Y - 2*p0.Y - p3.Y
	vx := 3*p2.X - p0.X - 2*p3.X
	vy := 3*p2.Y - p0.Y - 2*p3.Y
	if depth >= 10 || max(ux*ux, vx*vx)+max(uy*uy, vy*vy) <= 0.04 {
		return segmentNear(p0, p3, p, slop)
	}
	m01 := midpoint(p0, p1)
	m12 := midpoint(p1, p2)
	m23 := midpoint(p2, p3)
	m012 := midpoint(m01, m12)
	m123 := midpoint(m12, m23)
	m := midpoint(m012, m123)
	return cubeNear(p0, m01, m012, m, p, slop, depth+1) || cubeNear(m, m123, m23, p3, p, slop, depth+1)
}

func linesOnly(it *scene.Item) bool {
	for _, part := range it.Parts {
		if part.Paint != scene.StrokeOnly {
			return false
		}
	}
	return len(it.Parts) > 0
}

func labelHolds(it *scene.Item, p scene.Point) bool {
	label := it.Label
	if label == nil || len(label.Lines) == 0 {
		return false
	}
	if it.Rotate != 0 {
		sin, cos := math.Sincos(-it.Rotate * math.Pi / 180)
		dx, dy := p.X-it.At.X, p.Y-it.At.Y
		p = scene.Point{X: it.At.X + dx*cos - dy*sin, Y: it.At.Y + dx*sin + dy*cos}
	}
	x := it.At.X - label.Width/2
	switch it.Align {
	case scene.Start:
		x = it.At.X
	case scene.End:
		x = it.At.X - label.Width
	}
	r := scene.Rect{X: x, Y: it.At.Y - label.Height/2, W: label.Width, H: label.Height}
	if !r.Contains(p) {
		return false
	}
	return !label.Empty()
}

func near(b scene.Rect, p scene.Point, slop float64) bool {
	return p.X >= b.X-slop && p.X <= b.X+b.W+slop && p.Y >= b.Y-slop && p.Y <= b.Y+b.H+slop
}

func segmentNear(a, b, p scene.Point, slop float64) bool {
	if !(slop >= 0) {
		return false
	}
	dx, dy := b.X-a.X, b.Y-a.Y
	t := 0.0
	if length := dx*dx + dy*dy; length > 0 {
		t = max(0, min(1, ((p.X-a.X)*dx+(p.Y-a.Y)*dy)/length))
	}
	rx, ry := a.X+dx*t-p.X, a.Y+dy*t-p.Y
	return rx*rx+ry*ry <= slop*slop
}
