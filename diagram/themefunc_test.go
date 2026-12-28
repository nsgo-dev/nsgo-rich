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

func TestPaintResolvedThemeCacheUpdatesOnThemeAndDarkSwitch(t *testing.T) {
	var theme *core.Signal[*Theme]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		theme = core.NewSignal[*Theme](cx, nil)
		return View{TestID: "d", Source: "flowchart LR\n A[Box] --> B(Rounded)", ThemeFunc: theme.Get}
	}, nsgotest.Environment(core.Environment{Dark: false}))
	lightFills := fills(app.Find("id:d"))

	app.SetEnvironment(core.Environment{Dark: true})
	darkFills := fills(app.Find("id:d"))
	if slices.Equal(lightFills, darkFills) {
		t.Fatalf("dark switch kept light fills: %v", darkFills)
	}

	customColor := core.RGB(0x663399)
	app.Post(func() { theme.Set(&Theme{Surface: customColor, Radius: 12}) })
	app.Settle()
	if !slices.Contains(fills(app.Find("id:d")), customColor) {
		t.Fatalf("custom theme surface color %#x missing from fills %v", customColor, fills(app.Find("id:d")))
	}

	app.SetEnvironment(core.Environment{Dark: false})
	app.Post(func() { theme.Set(nil) })
	app.Settle()
	if got := fills(app.Find("id:d")); !slices.Equal(got, lightFills) {
		t.Fatalf("restored light fills = %v, want %v", got, lightFills)
	}
}
