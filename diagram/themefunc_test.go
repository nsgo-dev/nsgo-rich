package diagram

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestThemeFuncNilKeepsDefaults(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{
			View{TestID: "plain", Source: "flowchart LR\n A[Example]"},
			View{TestID: "dynamic", Source: "flowchart LR\n A[Example]", ThemeFunc: func() *Theme { return nil }},
		}}
	})
	if !slices.Equal(fills(app.Find("id:plain")), fills(app.Find("id:dynamic"))) {
		t.Fatal("a nil dynamic theme did not keep the appearance's defaults")
	}
}

func TestCustomThemeRadiusOverridesCompiledDefault(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{
			View{TestID: "default", Source: "flowchart LR\n A[Box] --> B(Rounded)"},
			View{TestID: "custom", Source: "flowchart LR\n A[Box] --> B(Rounded)", Theme: &Theme{Radius: 12}},
		}}
	})
	radii := func(id string) []float32 {
		var out []float32
		for _, op := range app.Find("id:" + id).Ops {
			if op.Kind == core.DrawRoundRect {
				out = append(out, op.R())
			}
		}
		return out
	}
	defR, custR := radii("default"), radii("custom")
	if len(defR) == 0 || len(custR) == 0 {
		t.Fatalf("expected rounded rectangles: default=%v custom=%v", defR, custR)
	}
	if slices.Equal(defR, custR) {
		t.Fatalf("custom theme radius did not override default compiled path: default=%v custom=%v", defR, custR)
	}
}
