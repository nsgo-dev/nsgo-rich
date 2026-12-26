package diagram

import (
	"testing"

	"github.com/firede/limu/scene"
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
