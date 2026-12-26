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
			if hit, straight := straightPathNear(part.Path, p, slop); straight {
				if hit {
					return true
				}
				continue
			}
			for _, line := range part.Path.Flatten(0.5) {
				if lineNear(line, p, slop) {
					return true
				}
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

// straightPathNear tests paths made solely of MoveTo, LineTo and Close without
// allocating flattened polylines. It returns straight=false if any curve op is present.
func straightPathNear(sp *scene.Path, p scene.Point, slop float64) (hit, straight bool) {
	for _, op := range sp.Ops {
		if op == scene.QuadTo || op == scene.CubeTo {
			return false, false
		}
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
				return true, true
			}
			at = next
		case scene.Close:
			if hasStart && at != start {
				if segmentNear(at, start, p, slop) {
					return true, true
				}
				at = start
			}
			hasStart = false
		}
	}
	return false, true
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
	if label == nil || label.Empty() {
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
	return scene.Rect{X: x, Y: it.At.Y - label.Height/2, W: label.Width, H: label.Height}.Contains(p)
}

func near(b scene.Rect, p scene.Point, slop float64) bool {
	return p.X >= b.X-slop && p.X <= b.X+b.W+slop && p.Y >= b.Y-slop && p.Y <= b.Y+b.H+slop
}

func lineNear(line scene.Polyline, p scene.Point, slop float64) bool {
	for i := 1; i < len(line.Points); i++ {
		if segmentNear(line.Points[i-1], line.Points[i], p, slop) {
			return true
		}
	}
	return line.Closed && len(line.Points) > 1 && segmentNear(line.Points[len(line.Points)-1], line.Points[0], p, slop)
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
