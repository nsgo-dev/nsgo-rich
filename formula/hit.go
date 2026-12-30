package formula

import (
	"github.com/caelyreth/untie"

	"github.com/nsgo-dev/nsgo/core"
)

// formulaPoint converts a canvas-local point back into Untie's reference box. View draws the reference box uniformly from its em height, while Box.Hits and Box.CaretStops remain in the reference coordinates.
func formulaPoint(box *untie.Box, size core.Size, p core.Point) (untie.Point, bool) {
	if box == nil || size.Height <= 0 {
		return untie.Point{}, false
	}
	bounds := box.Bounds()
	scale := float32(size.Height) / bounds.Height
	if !(scale > 0) {
		return untie.Point{}, false
	}
	return untie.Point{X: bounds.X + float32(p.X)/scale, Y: bounds.Y + float32(p.Y)/scale}, true
}

func diagnosticsAt(hit untie.Hit, found bool, diagnostics []untie.Diagnostic) []untie.Diagnostic {
	if !found {
		return nil
	}
	var out []untie.Diagnostic
	for _, diagnostic := range diagnostics {
		if diagnostic.Range.IsDetached() || !diagnostic.Range.IsValid() {
			continue
		}
		if diagnostic.Range.End <= hit.Source.Start || diagnostic.Range.Start >= hit.Source.End {
			continue
		}
		out = append(out, diagnostic)
	}
	return out
}

// nearestCaret returns the caret stop in box geometrically nearest to p without
// cloning or sorting box.CaretStops, matching box.NearestCaret identically.
func nearestCaret(box *untie.Box, p untie.Point) (untie.CaretStop, bool) {
	if box == nil || len(box.CaretStops) == 0 {
		return untie.CaretStop{}, false
	}
	carets := box.CaretStops
	px, py := p.X, p.Y
	bestIdx := 0
	best := &carets[0]
	var bestV float32
	if py < best.Top {
		bestV = best.Top - py
	} else if py > best.Bottom {
		bestV = py - best.Bottom
	}
	bestH := px - best.X
	if bestH < 0 {
		bestH = -bestH
	}
	i := 1
	if bestV > 0 {
		loY, hiY := py-bestV, py+bestV
		for ; i < len(carets); i++ {
			c := &carets[i]
			if c.Top > hiY || c.Bottom < loY {
				continue
			}
			var v float32
			if py < c.Top {
				v = c.Top - py
			} else if py > c.Bottom {
				v = py - c.Bottom
			}
			if v > bestV {
				continue
			}
			h := px - c.X
			if h < 0 {
				h = -h
			}
			if v < bestV || h < bestH || (h == bestH && betterCaret(c, best)) {
				bestIdx = i
				best = c
				bestV = v
				bestH = h
				if bestV == 0 {
					i++
					break
				}
				loY, hiY = py-bestV, py+bestV
			}
		}
	}
	if bestV == 0 {
		loX, hiX := px-bestH, px+bestH
		for ; i < len(carets); i++ {
			c := &carets[i]
			if py < c.Top || py > c.Bottom || c.X < loX || c.X > hiX {
				continue
			}
			h := px - c.X
			if h < 0 {
				h = -h
			}
			if h < bestH || (h == bestH && betterCaret(c, best)) {
				bestIdx = i
				best = c
				bestH = h
				loX, hiX = px-bestH, px+bestH
			}
		}
	}
	return carets[bestIdx], true
}

func betterCaret(a, b *untie.CaretStop) bool {
	if a.Source != b.Source {
		return a.Source < b.Source
	}
	if a.Top != b.Top {
		return a.Top < b.Top
	}
	if a.X != b.X {
		return a.X < b.X
	}
	if a.Bottom != b.Bottom {
		return a.Bottom < b.Bottom
	}
	return a.NodeID < b.NodeID
}
