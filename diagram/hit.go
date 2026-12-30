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
	items := sc.Items
	px, py := p.X, p.Y
	for i := len(items) - 1; i >= 0; i-- {
		it := &items[i]
		if it.Label != nil && len(it.Label.Lines) > 0 && labelHolds(it, p) {
			return it
		}
		if it.Kind == scene.Edge || (len(it.Parts) > 0 && it.Parts[0].Paint == scene.StrokeOnly && linesOnly(it)) {
			if hitsEdge(it, p, slop) {
				return it
			}
			continue
		}
		if it.Box.W > 0 || it.Box.H > 0 {
			if px >= it.Box.X && px <= it.Box.X+it.Box.W && py >= it.Box.Y && py <= it.Box.Y+it.Box.H {
				return it
			}
			continue
		}
		if hitsParts(it, p) {
			return it
		}
	}
	return nil
}

func hits(it *scene.Item, p scene.Point, slop float64) bool {
	if it.Label != nil && len(it.Label.Lines) > 0 && labelHolds(it, p) {
		return true
	}
	if it.Kind == scene.Edge || (len(it.Parts) > 0 && it.Parts[0].Paint == scene.StrokeOnly && linesOnly(it)) {
		return hitsEdge(it, p, slop)
	}
	if it.Box.W > 0 || it.Box.H > 0 {
		return p.X >= it.Box.X && p.X <= it.Box.X+it.Box.W && p.Y >= it.Box.Y && p.Y <= it.Box.Y+it.Box.H
	}
	return hitsParts(it, p)
}

func hitsParts(it *scene.Item, p scene.Point) bool {
	px, py := p.X, p.Y
	for i := range it.Parts {
		part := &it.Parts[i]
		if part.Path != nil {
			if pathBoundsNear(part.Path, p, 0) {
				return true
			}
			continue
		}
		b := part.Box
		if px >= b.X && px <= b.X+b.W && py >= b.Y && py <= b.Y+b.H {
			return true
		}
	}
	return false
}

func hitsEdge(it *scene.Item, p scene.Point, slop float64) bool {
	px, py := p.X, p.Y
	pxLo, pxHi := px-slop, px+slop
	pyLo, pyHi := py-slop, py+slop
	slopSq := slop * slop
	for i := range it.Parts {
		part := &it.Parts[i]
		sp := part.Path
		if sp == nil {
			b := part.Box
			if pxHi >= b.X && pxLo <= b.X+b.W && pyHi >= b.Y && pyLo <= b.Y+b.H {
				return true
			}
			continue
		}
		if len(sp.Ops) == 2 && sp.Ops[0] == scene.MoveTo && sp.Ops[1] == scene.LineTo {
			args := sp.Args
			ax, ay, bx, by := args[0], args[1], args[2], args[3]
			if pxHi >= min(ax, bx) && pxLo <= max(ax, bx) &&
				pyHi >= min(ay, by) && pyLo <= max(ay, by) &&
				slop >= 0 && segmentNearSq(ax, ay, bx, by, px, py, slopSq) {
				return true
			}
			continue
		}
		if !pathBoundsNear(sp, p, slop) {
			continue
		}
		if pathNear(sp, p, slop) {
			return true
		}
	}
	if it.Ends[0].Type != "" || it.Ends[1].Type != "" {
		markerSlop := maxMarkerReach + slop
		if m := &it.Ends[0]; m.Type != "" && math.Abs(px-m.At.X) <= markerSlop && math.Abs(py-m.At.Y) <= markerSlop && markerNear(*m, p, slop) {
			return true
		}
		if m := &it.Ends[1]; m.Type != "" && math.Abs(px-m.At.X) <= markerSlop && math.Abs(py-m.At.Y) <= markerSlop && markerNear(*m, p, slop) {
			return true
		}
	}
	if len(it.Parts) == 0 && slop >= 0 {
		for i := 1; i < len(it.Route); i++ {
			a, b := it.Route[i-1], it.Route[i]
			if pxHi >= min(a.X, b.X) && pxLo <= max(a.X, b.X) &&
				pyHi >= min(a.Y, b.Y) && pyLo <= max(a.Y, b.Y) &&
				segmentNearSq(a.X, a.Y, b.X, b.Y, px, py, slopSq) {
				return true
			}
		}
	}
	return false
}

// pathBoundsNear reports whether p lies within slop of sp's control-point
// bounding box.
func pathBoundsNear(sp *scene.Path, p scene.Point, slop float64) bool {
	args := sp.Args
	n := len(args)
	if n < 2 {
		return p.X >= -slop && p.X <= slop && p.Y >= -slop && p.Y <= slop
	}
	x0, y0 := args[0], args[1]
	x1, y1 := x0, y0
	for i := 2; i+1 < n; i += 2 {
		x, y := args[i], args[i+1]
		if x < x0 {
			x0 = x
		} else if x > x1 {
			x1 = x
		}
		if y < y0 {
			y0 = y
		} else if y > y1 {
			y1 = y
		}
	}
	return p.X+slop >= x0 && p.X-slop <= x1 && p.Y+slop >= y0 && p.Y-slop <= y1
}

// markerNear reports whether p lies within slop of any part's bounding box in
// marker.Outline(), avoiding allocations for the common flowchart and sequence
// marker types.
func markerNear(m scene.Marker, p scene.Point, slop float64) bool {
	x, y, dx, dy := m.At.X, m.At.Y, m.DX, m.DY
	nx, ny := -dy, dx
	switch m.Type {
	case "arrow_point":
		bx, by := x-dx*scene.MarkerSize, y-dy*scene.MarkerSize
		const half = scene.MarkerSize * 0.42
		lx, ly := nx*half, ny*half
		x0 := min(x, bx+lx, bx-lx)
		x1 := max(x, bx+lx, bx-lx)
		y0 := min(y, by+ly, by-ly)
		y1 := max(y, by+ly, by-ly)
		return p.X >= x0-slop && p.X <= x1+slop && p.Y >= y0-slop && p.Y <= y1+slop
	case "arrow_circle":
		cx, cy := x-dx*4, y-dy*4
		const r = 3.5
		return p.X >= cx-r-slop && p.X <= cx+r+slop && p.Y >= cy-r-slop && p.Y <= cy+r+slop
	case "arrow_cross":
		cx, cy := x-dx*4, y-dy*4
		const a = 3.5
		ux, uy := (dx+nx)*a, (dy+ny)*a
		vx, vy := (dx-nx)*a, (dy-ny)*a
		x0 := min(cx-ux, cx+ux, cx-vx, cx+vx)
		x1 := max(cx-ux, cx+ux, cx-vx, cx+vx)
		y0 := min(cy-uy, cy+uy, cy-vy, cy+vy)
		y1 := max(cy-uy, cy+uy, cy-vy, cy+vy)
		return p.X >= x0-slop && p.X <= x1+slop && p.Y >= y0-slop && p.Y <= y1+slop
	case "sequence.open":
		bx, by := x-dx*scene.MarkerSize, y-dy*scene.MarkerSize
		const spread = 4.5
		sx, sy := nx*dx*spread, ny*dx*spread
		x0 := min(bx-sx, x, bx+sx)
		x1 := max(bx-sx, x, bx+sx)
		y0 := min(by-sy, y, by+sy)
		y1 := max(by-sy, y, by+sy)
		return p.X >= x0-slop && p.X <= x1+slop && p.Y >= y0-slop && p.Y <= y1+slop
	case "sequence.half_left", "sequence.half_right":
		side := 1.0
		if m.Type == "sequence.half_right" {
			side = -1.0
		}
		bx, by := x-dx*scene.MarkerSize, y-dy*scene.MarkerSize
		px2, py2 := bx+nx*side*4.5, by+ny*side*4.5
		x0 := min(x, px2, bx)
		x1 := max(x, px2, bx)
		y0 := min(y, py2, by)
		y1 := max(y, py2, by)
		return p.X >= x0-slop && p.X <= x1+slop && p.Y >= y0-slop && p.Y <= y1+slop
	case "sequence.stick_left", "sequence.stick_right":
		side := 1.0
		if m.Type == "sequence.stick_right" {
			side = -1.0
		}
		bx, by := x-dx*scene.MarkerSize, y-dy*scene.MarkerSize
		px2, py2 := bx+nx*side*5, by+ny*side*5
		x0 := min(x, px2)
		x1 := max(x, px2)
		y0 := min(y, py2)
		y1 := max(y, py2)
		return p.X >= x0-slop && p.X <= x1+slop && p.Y >= y0-slop && p.Y <= y1+slop
	}
	for _, part := range m.Outline() {
		if part.Path != nil {
			if pathBoundsNear(part.Path, p, slop) {
				return true
			}
			continue
		}
		if near(part.Box, p, slop) {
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
	for i := 1; i < len(it.Parts); i++ {
		if it.Parts[i].Paint != scene.StrokeOnly {
			return false
		}
	}
	return true
}

func labelHolds(it *scene.Item, p scene.Point) bool {
	label := it.Label
	if it.Rotate != 0 {
		return labelHoldsRotated(it, p)
	}
	halfH := label.Height * 0.5
	if p.Y < it.At.Y-halfH || p.Y > it.At.Y+halfH {
		return false
	}
	x := it.At.X
	switch it.Align {
	case scene.Start:
	case scene.End:
		x -= label.Width
	default:
		x -= label.Width * 0.5
	}
	return p.X >= x && p.X <= x+label.Width
}

func labelHoldsRotated(it *scene.Item, p scene.Point) bool {
	label := it.Label
	sin, cos := math.Sincos(-it.Rotate * math.Pi / 180)
	dx, dy := p.X-it.At.X, p.Y-it.At.Y
	rx := it.At.X + dx*cos - dy*sin
	ry := it.At.Y + dx*sin + dy*cos
	halfH := label.Height * 0.5
	if ry < it.At.Y-halfH || ry > it.At.Y+halfH {
		return false
	}
	x := it.At.X
	switch it.Align {
	case scene.Start:
	case scene.End:
		x -= label.Width
	default:
		x -= label.Width * 0.5
	}
	return rx >= x && rx <= x+label.Width
}

func near(b scene.Rect, p scene.Point, slop float64) bool {
	return p.X >= b.X-slop && p.X <= b.X+b.W+slop && p.Y >= b.Y-slop && p.Y <= b.Y+b.H+slop
}

func segmentNearSq(ax, ay, bx, by, px, py, slopSq float64) bool {
	dx, dy := bx-ax, by-ay
	t := 0.0
	if length := dx*dx + dy*dy; length > 0 {
		t = max(0, min(1, ((px-ax)*dx+(py-ay)*dy)/length))
	}
	rx, ry := ax+dx*t-px, ay+dy*t-py
	return rx*rx+ry*ry <= slopSq
}

func segmentNear(a, b, p scene.Point, slop float64) bool {
	if !(slop >= 0) {
		return false
	}
	if p.X < min(a.X, b.X)-slop || p.X > max(a.X, b.X)+slop ||
		p.Y < min(a.Y, b.Y)-slop || p.Y > max(a.Y, b.Y)+slop {
		return false
	}
	return segmentNearSq(a.X, a.Y, b.X, b.Y, p.X, p.Y, slop*slop)
}
