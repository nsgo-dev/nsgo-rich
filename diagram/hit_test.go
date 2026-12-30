package diagram

import (
	"testing"

	"github.com/firede/limu/scene"
	"github.com/firede/limu/text"
)

func TestItemAtHitsTopmostLabelsAndEdges(t *testing.T) {
	edge := scene.Item{Kind: scene.Edge, Link: "https://example.com/edge", Parts: []scene.Part{{
		Path: new(scene.Path).MoveTo(0, 0).LineTo(40, 0), Paint: scene.StrokeOnly,
	}}}
	node := scene.Item{Kind: scene.Node, Link: "https://example.com/node", Box: scene.Rect{X: 10, Y: -10, W: 20, H: 20}}
	sc := &scene.Scene{Items: []scene.Item{edge, node}}
	if got := itemAt(sc, scene.Point{X: 20, Y: 0}, 4); got != &sc.Items[1] {
		t.Fatalf("overlap hit = %#v, want the topmost node", got)
	}
	if got := itemAt(sc, scene.Point{X: 35, Y: 2}, 4); got != &sc.Items[0] {
		t.Fatalf("edge hit = %#v, want the edge", got)
	}
	if got := itemAt(sc, scene.Point{X: 60, Y: 20}, 4); got != nil {
		t.Fatalf("empty hit = %#v, want nil", got)
	}
}

func TestItemAtHitsCurvedEdgesAndMarkers(t *testing.T) {
	curved := scene.Item{
		Kind: scene.Edge,
		Link: "https://example.com/curve",
		Parts: []scene.Part{{
			Path:  new(scene.Path).MoveTo(0, 0).CubeTo(0, 40, 40, 40, 40, 0),
			Paint: scene.StrokeOnly,
		}},
		Ends: [2]scene.Marker{{
			Type: "arrow_point",
			At:   scene.Point{X: 40, Y: 0},
			DX:   0, DY: -1,
		}},
	}
	sc := &scene.Scene{Items: []scene.Item{curved}}
	// Near curve apex (20, 30)
	if got := itemAt(sc, scene.Point{X: 20, Y: 30}, 4); got != &sc.Items[0] {
		t.Fatalf("curved edge apex hit = %#v, want curved edge", got)
	}
	// Far outside bounding box
	if got := itemAt(sc, scene.Point{X: 200, Y: 200}, 4); got != nil {
		t.Fatalf("far miss = %#v, want nil", got)
	}
	// Near marker base at (40, 4)
	if got := itemAt(sc, scene.Point{X: 40, Y: 4}, 4); got != &sc.Items[0] {
		t.Fatalf("marker hit = %#v, want curved edge", got)
	}
}

func TestPathNearMatchesFlattenedCurves(t *testing.T) {
	paths := []*scene.Path{
		new(scene.Path).MoveTo(0, 0).QuadTo(20, 40, 40, 0),
		new(scene.Path).MoveTo(0, 0).CubeTo(0, 40, 40, 40, 40, 0),
		new(scene.Path).MoveTo(0, 0).LineTo(20, 0).QuadTo(30, 0, 30, 10).LineTo(30, 30).Close(),
	}
	flattenNear := func(sp *scene.Path, p scene.Point, slop float64) bool {
		for _, line := range sp.Flatten(0.05) {
			for i := 1; i < len(line.Points); i++ {
				if segmentNear(line.Points[i-1], line.Points[i], p, slop) {
					return true
				}
			}
			if line.Closed && len(line.Points) > 1 && segmentNear(line.Points[len(line.Points)-1], line.Points[0], p, slop) {
				return true
			}
		}
		return false
	}
	const eps = 0.06
	for idx, sp := range paths {
		for x := -6.0; x <= 46.0; x += 2.0 {
			for y := -6.0; y <= 46.0; y += 2.0 {
				p := scene.Point{X: x, Y: y}
				got := pathNear(sp, p, 4)
				if got && !flattenNear(sp, p, 4+eps) {
					t.Errorf("path %d at (%.1f, %.1f): false positive pathNear=true outside 4+%.2f", idx, x, y, eps)
				}
				if !got && flattenNear(sp, p, 4-eps) {
					t.Errorf("path %d at (%.1f, %.1f): false negative pathNear=false inside 4-%.2f", idx, x, y, eps)
				}
			}
		}
	}
}

func TestMarkerNearMatchesMarkerOutline(t *testing.T) {
	types := []scene.MarkerType{
		"arrow_point",
		"arrow_circle",
		"arrow_cross",
		"sequence.open",
		"sequence.half_left",
		"sequence.half_right",
		"sequence.stick_left",
		"sequence.stick_right",
	}
	dirs := [][2]float64{{1, 0}, {-1, 0}, {0, 1}, {0.6, 0.8}}
	refMarkerNear := func(m scene.Marker, p scene.Point, slop float64) bool {
		for _, part := range m.Outline() {
			b := part.Box
			if part.Path != nil {
				b = part.Path.Bounds()
			}
			if near(b, p, slop) {
				return true
			}
		}
		return false
	}
	for _, mt := range types {
		for _, dir := range dirs {
			m := scene.Marker{Type: mt, At: scene.Point{X: 20, Y: 20}, DX: dir[0], DY: dir[1]}
			for x := 0.0; x <= 40.0; x += 2.0 {
				for y := 0.0; y <= 40.0; y += 2.0 {
					p := scene.Point{X: x, Y: y}
					got := markerNear(m, p, 4)
					want := refMarkerNear(m, p, 4)
					if got != want {
						t.Fatalf("marker %s dir %v at (%.1f,%.1f): markerNear=%v, want %v", mt, dir, x, y, got, want)
					}
				}
			}
		}
	}
}

func TestItemAtRotatedLabelAndRouteFallback(t *testing.T) {
	rotated := scene.Item{
		Kind:   scene.Node,
		At:     scene.Point{X: 50, Y: 50},
		Rotate: 90,
		Align:  scene.Middle,
		Label: &text.Label{
			Width:  40,
			Height: 10,
			Lines:  [][]text.Span{{{Text: "Vert", Width: 40}}},
		},
	}
	routed := scene.Item{
		Kind:  scene.Edge,
		Route: []scene.Point{{X: 10, Y: 10}, {X: 10, Y: 90}},
	}
	sc := &scene.Scene{Items: []scene.Item{routed, rotated}}
	// Vertical rotated label spans X in [45,55], Y in [30,70].
	if got := itemAt(sc, scene.Point{X: 50, Y: 68}, 4); got != &sc.Items[1] {
		t.Fatalf("rotated label hit = %#v, want rotated node", got)
	}
	if got := itemAt(sc, scene.Point{X: 68, Y: 50}, 4); got != nil {
		t.Fatalf("outside rotated label = %#v, want nil", got)
	}
	// Route-only edge fallback.
	if got := itemAt(sc, scene.Point{X: 12, Y: 50}, 4); got != &sc.Items[0] {
		t.Fatalf("route hit = %#v, want routed edge", got)
	}
	if got := itemAt(sc, scene.Point{X: 25, Y: 50}, 4); got != nil {
		t.Fatalf("route miss = %#v, want nil", got)
	}
}
