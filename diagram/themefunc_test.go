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

func TestThemeResolvesSemanticColors(t *testing.T) {
	palette := core.DefaultTheme()
	palette.Light.Surface, palette.Dark.Surface = core.RGB(0x123456), core.RGB(0x654321)
	palette.Light.Accent, palette.Dark.Accent = core.RGB(0xaa5500), core.RGB(0x0055aa)
	theme := &Theme{Surface: core.ColorSurface, Accent: core.ColorAccent, Series: [8]core.Color{core.ColorAccent}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		cx.SetTheme(palette)
		return core.View{Children: []core.Node{
			View{TestID: "flow", Source: "flowchart LR\n A[Example]", Theme: theme},
			View{TestID: "pie", Source: "pie\n \"A\" : 1\n \"B\" : 2", ThemeFunc: func() *Theme { return theme }},
			View{TestID: "selectable", Source: "flowchart LR\n A[Example]", Theme: theme, Selectable: true},
		}}
	}, nsgotest.Environment(core.Environment{Dark: false}))
	check := func(surface, accent core.Color) {
		t.Helper()
		if got := fills(app.Find("id:flow")); !slices.Contains(got, surface) {
			t.Errorf("surface %#x missing from fills %#x", surface, got)
		}
		if got := fills(app.Find("id:pie")); !slices.Contains(got, accent) {
			t.Errorf("series %#x missing from fills %#x", accent, got)
		}
		if got, want := app.Find("id:selectable >> text:Example").Props.SelectionColor, accent.WithAlpha(defaultSelectionAlpha); got != want {
			t.Errorf("selection = %#x, want %#x", got, want)
		}
	}
	check(palette.Light.Surface, palette.Light.Accent)
	app.SetEnvironment(core.Environment{Dark: true})
	check(palette.Dark.Surface, palette.Dark.Accent)
}
