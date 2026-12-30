package diagram

import (
	"reflect"
	"strings"
	"testing"

	"github.com/firede/limu"
	ldiagram "github.com/firede/limu/diagram"
	"github.com/firede/limu/layout"

	_ "github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const wideFlowchart = "flowchart LR\n A[Receive request] --> B[Review details] --> C[Prepare response] --> D[Approve response] --> E[Send response]"

func TestViewFitsItsContainerAndRestoresDirection(t *testing.T) {
	var width *core.Signal[core.Points]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		width = core.NewSignal(cx, core.Points(280))
		return core.View{Style: core.Style{Padding: core.All(20)}, Children: []core.Node{
			core.View{TestID: "container", StyleFunc: func() core.Style {
				return core.Style{Width: core.Pt(width.Get()), Padding: core.All(12)}
			}, Children: []core.Node{View{TestID: "fit", Source: wideFlowchart}}},
		}}
	}, nsgotest.Size(1400, 1000))
	narrow := app.Find("id:fit").Frame.Size
	if narrow.Width > 256 || narrow.Height <= narrow.Width {
		t.Fatalf("a flowchart in a narrow padded container did not run down: %+v", narrow)
	}
	for _, op := range app.Find("id:fit").Ops {
		if op.Kind == core.DrawScale && op.X != 1 {
			t.Fatalf("fitting stretched the labels horizontally by %v", op.X)
		}
	}
	app.Post(func() { width.Set(1200) })
	app.Settle()
	wide := app.Find("id:fit").Frame.Size
	if wide.Width <= wide.Height || wide.Height >= narrow.Height {
		t.Fatalf("widening the container kept the narrow layout: narrow %+v, wide %+v", narrow, wide)
	}
	app.Post(func() { width.Set(280) })
	app.Settle()
	if got := app.Find("id:fit").Frame.Size; got != narrow {
		t.Fatalf("narrowing again changed the layout: %+v, want %+v", got, narrow)
	}
	app.Screenshot("diagram-fit-container")
}

func TestTextViewDiagramFitsItsViewport(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{
			textview.TextView{TestID: "doc", Markdown: "```mermaid\n" + wideFlowchart + "\n```", Plugins: []textview.Plugin{Plugin()}},
		}}
	}, nsgotest.Size(320, 1000))
	narrow := app.Find("label:Diagram").Frame.Size
	if narrow.Width > 288 || narrow.Height <= narrow.Width {
		t.Fatalf("the diagram ignored its text viewport: %+v", narrow)
	}
	app.Resize(1400, 1000)
	wide := app.Find("label:Diagram").Frame.Size
	if wide.Width <= wide.Height || wide.Height >= narrow.Height {
		t.Fatalf("the diagram kept its narrow text viewport: narrow %+v, wide %+v", narrow, wide)
	}
	app.Screenshot("diagram-fit-textview")
}

func TestTextViewDiagramWidthsStayIndependent(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		doc := func(id string, width core.Points) core.Node {
			return core.View{Style: core.Style{Width: core.Pt(width)}, Children: []core.Node{
				textview.TextView{TestID: id, Markdown: "```mermaid\n" + wideFlowchart + "\n```", Plugins: []textview.Plugin{Plugin()}},
			}}
		}
		return core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{doc("narrow", 280), doc("wide", 1100)}}
	}, nsgotest.Size(1400, 1000))
	narrow, wide := app.Find("id:narrow >> label:Diagram").Frame.Size, app.Find("id:wide >> label:Diagram").Frame.Size
	if narrow.Width > 280 || narrow.Height <= narrow.Width || wide.Width <= wide.Height {
		t.Fatalf("two copies shared a viewport or layout: narrow %+v, wide %+v", narrow, wide)
	}
}

func TestTextViewDiagramHonorsItsOwnWidth(t *testing.T) {
	var width *core.Signal[core.Points]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		width = core.NewSignal(cx, core.Points(240))
		return textview.TextView{Markdown: "```mermaid\n" + wideFlowchart + "\n```", Plugins: []textview.Plugin{{CodeLanguage: "mermaid", RenderCode: func(cx *core.Scope, block textview.CodeBlock) core.Node {
			return View{Source: block.Code, TestID: "styled", StyleFunc: func() core.Style { return core.Style{Width: core.Pt(width.Get())} }}
		}}}}
	}, nsgotest.Size(1400, 1000))
	narrow := app.Find("id:styled").Frame.Size
	if narrow.Width != 240 || narrow.Height <= narrow.Width {
		t.Fatalf("the styled diagram used its viewport instead of its own width: %+v", narrow)
	}
	app.Post(func() { width.Set(1100) })
	app.Settle()
	wide := app.Find("id:styled").Frame.Size
	if wide.Width != 1100 || wide.Width <= wide.Height {
		t.Fatalf("the styled diagram did not follow its new width: %+v", wide)
	}
}

func TestTextViewKeepsAnUnfittableDiagramScrollable(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return textview.TextView{Markdown: "```mermaid\nflowchart LR\n A[" + strings.Repeat("W", 80) + "]\n```", Plugins: []textview.Plugin{Plugin()}}
	}, nsgotest.Size(320, 600))
	diagram := app.Find("label:Diagram")
	scroll := diagram.Parent
	for scroll != nil && scroll.Kind != nsgotest.KindScroll {
		scroll = scroll.Parent
	}
	if scroll == nil || diagram.Frame.Size.Width <= scroll.Frame.Size.Width || scroll.Content.Width < diagram.Frame.Size.Width {
		t.Fatalf("an unbreakable label lost its horizontal scroll: diagram %+v, scroll %+v", diagram.Frame, scroll)
	}
}

func TestNaturalLayoutReuseMatchesBoundedLayout(t *testing.T) {
	var m *measurer
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		m = newMeasurer(cx)
		return core.View{}
	})
	sources := []struct {
		name string
		src  string
	}{
		{"flowchart", flowchart},
		{"state", "stateDiagram-v2\n  [*] --> Idle\n  Idle --> Active\n  Active --> [*]"},
		{"er", "erDiagram\n  USER ||--o{ ORDER : places"},
		{"class", "classDiagram\n  Animal <|-- Duck\n  Animal : +int age"},
	}
	v := View{}
	for _, tc := range sources {
		t.Run(tc.name, func(t *testing.T) {
			layouts.Lock()
			clear(layouts.m)
			layouts.Unlock()
			nat := v.lay(tc.src, 16, 0, m, nil, "")
			if nat.err != nil || nat.scene == nil || !nat.naturalFits {
				t.Fatalf("natural layout = %+v, want naturalFits=true", nat)
			}
			// Requesting a width >= nat.scene.Width must reuse the natural layout
			// and match a direct limu.Layout(MaxWidth: w) call identically.
			w := nat.scene.Width + 200
			reused := v.lay(tc.src, 16, w, m, nil, "")
			if reused.scene != nat.scene {
				t.Fatalf("expected natural scene reuse at width %.1f (natural %.1f)", w, nat.scene.Width)
			}
			d, err := limu.Parse(tc.src, ldiagram.Options{})
			if err != nil {
				t.Fatal(err)
			}
			direct, err := d.Layout(&layout.Options{Measurer: m, FontSize: 16, MaxWidth: w, ImageSchemes: defaultImageSchemes})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(reused.scene, direct) {
				t.Fatalf("reused natural scene differs from direct bounded layout at width %.1f", w)
			}
		})
	}
}

func TestStreamingDiagramGrowsAndReflowsWhenClamped(t *testing.T) {
	steps := []string{
		"flowchart LR\n  A[Start]",
		"flowchart LR\n  A[Start] --> B[Check] --> C[Run]",
		wideFlowchart,
	}
	var src *core.Signal[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		src = core.NewSignal(cx, steps[0])
		return core.View{Style: core.Style{Width: core.Pt(400)}, Children: []core.Node{
			View{TestID: "stream", SourceFunc: src.Get},
		}}
	}, nsgotest.Size(800, 1000))
	s0 := app.Find("id:stream").Frame.Size
	app.Post(func() { src.Set(steps[1]) })
	app.Settle()
	s1 := app.Find("id:stream").Frame.Size
	if s1.Width <= s0.Width || s1.Width > 400 || s1.Width <= s1.Height {
		t.Fatalf("growing streaming diagram did not expand horizontally: s0=%+v s1=%+v", s0, s1)
	}
	// Exceeding the 400pt container must still reflow vertically.
	app.Post(func() { src.Set(steps[2]) })
	app.Settle()
	s2 := app.Find("id:stream").Frame.Size
	if s2.Width > 400 || s2.Height <= s2.Width {
		t.Fatalf("wide streaming diagram did not reflow inside 400pt container: %+v", s2)
	}
}
