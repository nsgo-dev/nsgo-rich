package diagram

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/firede/limu/style"

	_ "github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const flowchart = "flowchart LR\n  A[Start] --> B{Choice}\n  B -->|yes| C[Done]"

// texts are what a canvas's drawing writes, in order.
func texts(v *nsgotest.View) []string {
	var out []string
	for i := range v.Ops {
		if v.Ops[i].Kind == core.DrawFillText {
			out = append(out, v.Drawing.OpText(&v.Ops[i]))
		}
	}
	return out
}

// colors are the colors a canvas's drawing sets, as fills and strokes.
func colors(v *nsgotest.View) map[core.Color]bool {
	out := map[core.Color]bool{}
	for _, op := range v.Ops {
		if op.Kind == core.DrawFillColor || op.Kind == core.DrawStrokeColor {
			out[op.Color] = true
		}
	}
	return out
}

func TestViewLaysOutAndPaints(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{AlignItems: core.AlignStretch}, Children: []core.Node{View{TestID: "d", Source: flowchart}}}
	}, nsgotest.Size(800, 600))
	d := app.Find("id:d")
	if d.Kind != nsgotest.KindCanvas {
		t.Fatalf("the diagram shows as %v", d.Kind)
	}
	size := d.Frame.Size
	if size.Width <= size.Height || size.Height <= 0 {
		t.Errorf("a left-to-right flowchart is %v: wider than tall, and not stretched by its column", size)
	}
	if got := texts(d); !slices.Contains(got, "Start") || !slices.Contains(got, "Choice") || !slices.Contains(got, "Done") || !slices.Contains(got, "yes") {
		t.Errorf("the drawing writes %q, want every node's and edge's label", got)
	}
	strokes := 0
	for _, op := range d.Ops {
		if op.Kind == core.DrawStroke {
			strokes++
		}
	}
	if strokes < 5 {
		t.Errorf("%d strokes, want the nodes' outlines and the edges", strokes)
	}
	if got := d.Props.Label; got != "Diagram" {
		t.Errorf("label %q, want what a diagram is called without a title", got)
	}
	app.Screenshot("diagram-flowchart")
}

// A press on a linked item opens its link, and resting on an item shows its tooltip, also when the pointer reaches the item after entering the diagram elsewhere. The window is a desktop's width, which the web needs to count as a desktop.
func TestDiagramLinksOpenAndTooltipsFollowItems(t *testing.T) {
	source := "flowchart LR\n  A[Open] --> B[Plain]\n  click A \"https://example.com/help\" \"Open help\""
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		// Room above keeps the tooltip inside the window: desktops show it past the edge, where selectors do not match it.
		return core.View{Style: core.Style{Padding: core.Edges{Top: 40}}, Children: []core.Node{View{TestID: "d", Source: source}}}
	}, nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, OS: core.OSMacOS}), nsgotest.Size(800, 600))
	d := app.Find("id:d")
	h := core.Points(d.Frame.Size.Height / 2)
	open, plain := core.Point{X: 20, Y: h}, core.Point{X: core.Points(d.Frame.Size.Width) - 20, Y: h}
	app.HoverAt("id:d", plain)
	app.Advance(600 * time.Millisecond)
	if app.Exists("text:Open help") {
		t.Fatal("an item without a tooltip shows one")
	}
	app.HoverAt("id:d", open)
	if app.Exists("text:Open help") {
		t.Fatal("the tooltip showed before the pointer rested")
	}
	app.Advance(600 * time.Millisecond)
	if !app.Exists("text:Open help") {
		t.Fatalf("the item the pointer rests on shows no tooltip:\n%s", app.Dump())
	}
	app.HoverAt("id:d", plain)
	if app.Exists("text:Open help") {
		t.Fatal("the tooltip stayed after the pointer left its item")
	}
	app.PressAt("id:d", open)
	if got := app.OpenedURLs; len(got) != 1 || got[0] != "https://example.com/help" {
		t.Fatalf("opened URLs = %v, want the diagram link", got)
	}
}

// A press on a diagram without links is one on what it stands in; a linked item keeps its own.
func TestPressWithoutLinksReachesTheViewAround(t *testing.T) {
	for source, want := range map[string]int{"flowchart LR\n  A --> B": 1, "flowchart LR\n  A --> B\n  click A \"https://example.com/help\"": 0} {
		pressed := 0
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return core.View{TestID: "around", OnPress: func(core.PressEvent) { pressed++ }, Children: []core.Node{View{TestID: "d", Source: source}}}
		})
		app.PressAt("id:d", core.Point{X: 20, Y: core.Points(app.Find("id:d").Frame.Size.Height / 2)})
		if pressed != want || len(app.OpenedURLs) != 1-want {
			t.Errorf("a press on %q reached the view around it %d times and opened %v, want %d times", source, pressed, app.OpenedURLs, want)
		}
	}
}

// A label's spans are drawn in their faces: a bold span in bold, as it was measured.
func TestLabelsDrawInTheirFaces(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return View{TestID: "d", Source: "flowchart LR\n  A[\"<b>bold</b> and <i>italic</i>\"]"}
	})
	var bold, italic bool
	d := app.Find("id:d")
	for i := range d.Ops {
		op := &d.Ops[i]
		if op.Kind == core.DrawFillText {
			txt := strings.TrimSpace(d.Drawing.OpText(op))
			ft := d.Drawing.OpFont(op)
			bold = bold || txt == "bold" && ft.Weight == core.FontWeightBold
			italic = italic || txt == "italic" && ft.Italic
		}
	}
	if !bold || !italic {
		t.Errorf("bold drawn bold %v, italic drawn italic %v: %q", bold, italic, texts(app.Find("id:d")))
	}
}

func TestViewReadsItsTitleInTheAppsLanguage(t *testing.T) {
	i18n.SetApp(i18n.NewCatalog("en", "zh-Hans"))
	defer i18n.SetApp(nil)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{
			View{TestID: "plain", Source: flowchart},
			View{TestID: "titled", Source: "flowchart LR\n  accTitle: Sign in\n  accDescr: How a user signs in\n  A --> B"},
			View{TestID: "labelled", Source: flowchart, Label: "Choices"},
		}}
	}, nsgotest.Environment(core.Environment{Locale: "en-US"}))
	if got := app.Find("id:titled").Props.Label; got != "Sign in: How a user signs in" {
		t.Errorf("a titled diagram reads %q", got)
	}
	if got := app.Find("id:labelled").Props.Label; got != "Choices" {
		t.Errorf("a labelled diagram reads %q", got)
	}
	app.SetEnvironment(core.Environment{Locale: "zh-CN"})
	if got := app.Find("id:plain").Props.Label; got != "图表" {
		t.Errorf("an untitled diagram reads %q in Chinese", got)
	}
	if got := app.Find("id:titled").Props.Label; got != "Sign in：How a user signs in" {
		t.Errorf("a titled diagram reads %q in Chinese", got)
	}
}

// The diagram colors itself as the app shows, light or dark, or with the Theme it is given.
func TestViewFollowsTheAppearanceAndItsTheme(t *testing.T) {
	border := core.RGB(0x12ab34)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{
			View{TestID: "d", Source: flowchart},
			View{TestID: "themed", Source: flowchart, Theme: &Theme{Background: core.RGB(0xffffff), Text: core.RGB(0x000000), Muted: core.RGB(0x666666),
				Line: core.RGB(0x333333), Surface: core.RGB(0xeeeeee), SurfaceAlt: core.RGB(0xdddddd), Border: border,
				Accent: core.RGB(0x0000ff), Critical: core.RGB(0xff0000), Radius: 4, StrokeWidth: 1}},
		}}
	}, nsgotest.Environment(core.Environment{Dark: false}))
	light := colors(app.Find("id:d"))
	if !colors(app.Find("id:themed"))[border] {
		t.Error("a themed diagram does not stroke its shapes in the theme's border color")
	}
	app.SetEnvironment(core.Environment{Dark: true})
	dark := colors(app.Find("id:d"))
	same := true
	for c := range dark {
		same = same && light[c]
	}
	if same {
		t.Error("the diagram draws the same colors in dark as in light")
	}
}

func TestTransparentBackgroundKeepsLabelContrast(t *testing.T) {
	const source = `flowchart LR
  A[Light] ---|edge| B[Dark] --- C[Custom]
  style A fill:#fee2e2,stroke:#dc2626
  style B fill:#1f2937
  style C fill:#dbeafe,color:#123456`
	opaque := &Theme{Background: core.RGB(0xfff4dc), Text: core.RGB(0x112233)}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{
			View{TestID: "clear", Source: source, Theme: &Theme{Background: core.Transparent}},
			View{TestID: "opaque", Source: source, Theme: opaque},
		}}
	}, nsgotest.Size(800, 300))
	check := func(id string, onLight, onDark, edge core.Color) {
		t.Helper()
		labels := map[string]core.Color{}
		var fill core.Color
		v := app.Find(id)
		for i := range v.Ops {
			op := &v.Ops[i]
			switch op.Kind {
			case core.DrawFillColor:
				fill = op.Color
			case core.DrawFillText:
				labels[v.Drawing.OpText(op)] = fill
			}
		}
		for text, want := range map[string]core.Color{"Light": onLight, "Dark": onDark, "Custom": core.RGB(0x123456), "edge": edge} {
			if got := labels[text]; got != want {
				t.Errorf("%s: %q drawn in %#x, want %#x", id, text, got, want)
			}
		}
	}
	app.SetEnvironment(core.Environment{Dark: false})
	light := defaultTheme(false)
	check("id:clear", color(light.Fg, 1), color(light.Bg, 1), color(light.Fg, 1))
	check("id:opaque", opaque.Text, opaque.Background, opaque.Text)
	if slices.Contains(fills(app.Find("id:clear")), color(light.Bg, 1)) || !slices.Contains(fills(app.Find("id:opaque")), opaque.Background) {
		t.Error("the edge label background did not follow the theme")
	}
	app.Screenshot("diagram-label-contrast")
	app.SetEnvironment(core.Environment{Dark: true})
	dark := defaultTheme(true)
	check("id:clear", color(dark.Bg, 1), color(dark.Fg, 1), color(dark.Fg, 1))
}

// What is drawn on a fill matches the default look when the background is clear or translucent; only what paints the background itself differs.
func TestTranslucentBackgroundKeepsInkOnFills(t *testing.T) {
	sources := map[string]string{
		"edge in a filled group": "flowchart LR\n subgraph G[Group]\n  A --> B\n end\n style G fill:#fee2e2",
		"title over an edge":     "flowchart TB\n subgraph G[A long group title here]\n  A --> B\n end\n X --> A",
		"entity stripes":         "erDiagram\n U {\n  string name\n  int age\n }\n style U fill:#fee2e2",
		"pie":                    "pie\n \"Cats\" : 60\n \"Dogs\" : 40",
		"timeline":               "timeline\n section S\n 2020 : one",
		"branches":               "gitGraph\n commit\n branch dev\n commit",
		"sequence numbers":       "sequenceDiagram\n autonumber\n A->>B: hi",
	}
	backgrounds := map[string]core.Color{"default": 0, "clear": core.Transparent, "translucent": core.RGBA(0xffffff, 0.1)}
	var source *core.Signal[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		source = core.NewSignal(cx, flowchart)
		var views []core.Node
		for id, bg := range backgrounds {
			views = append(views, View{TestID: id, SourceFunc: source.Get, Theme: &Theme{Background: bg}})
		}
		return core.View{Children: views}
	}, nsgotest.Size(800, 1200))
	app.SetEnvironment(core.Environment{Dark: false})
	light := color(defaultTheme(false).Bg, 1)
	drawn := func(id string, bg core.Color) []string {
		var out []string
		var fill, stroke core.Color
		v := app.Find("id:" + id)
		for i := range v.Ops {
			op := &v.Ops[i]
			c := fill
			switch op.Kind {
			case core.DrawFillColor:
				fill = op.Color
				continue
			case core.DrawStrokeColor:
				stroke = op.Color
				continue
			case core.DrawStroke, core.DrawStrokeText:
				c = stroke
			case core.DrawFill, core.DrawFillText:
			default:
				continue
			}
			txt := v.Drawing.OpText(op)
			if txt == "" && (c == light || c == bg) {
				continue
			}
			out = append(out, fmt.Sprintf("%v %q %08x", op.Kind, txt, uint32(c)))
		}
		return out
	}
	for name, text := range sources {
		app.Post(func() { source.Set(text) })
		app.Settle()
		want := drawn("default", light)
		for _, kind := range []string{"clear", "translucent"} {
			if got := drawn(kind, backgrounds[kind]); !slices.Equal(got, want) {
				t.Errorf("%s on a %s background draws\n%q, want\n%q", name, kind, got, want)
			}
		}
	}
}

func TestViewFallsBackToItsSource(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{
			View{TestID: "bad", Source: "not a diagram", ErrorStyle: core.Style{Color: core.RGB(0xff0000)}},
			View{TestID: "empty"},
		}}
	})
	v := app.Find("text:not a diagram")
	if v.TextStyle.Color != core.RGB(0xff0000) {
		t.Errorf("the source shows in %v, want ErrorStyle's color", v.TextStyle.Color)
	}
	if app.Find("id:empty").Kind != nsgotest.KindText {
		t.Error("an empty diagram draws a canvas")
	}
}

// Each kind of diagram limu reads lays out and draws: the painter is the same for all of them.
func TestEveryKindDraws(t *testing.T) {
	sources := map[string]string{
		"sequence": "sequenceDiagram\n  Alice->>Bob: Hello\n  Bob-->>Alice: Hi",
		"class":    "classDiagram\n  Animal <|-- Duck\n  Animal : +int age",
		"state":    "stateDiagram-v2\n  [*] --> Still\n  Still --> [*]",
		"er":       "erDiagram\n  CUSTOMER ||--o{ ORDER : places",
		"gantt":    "gantt\n  title Plan\n  dateFormat YYYY-MM-DD\n  section A\n  Task :a1, 2026-01-01, 3d",
		"pie":      "pie title Pets\n  \"Dogs\" : 386\n  \"Cats\" : 85",
		"mindmap":  "mindmap\n  root((NSGo))\n    Go\n    TSX",
		"timeline": "timeline\n  2025 : NSH\n  2026 : NSGo",
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		var kids []core.Node
		for id, src := range sources {
			kids = append(kids, View{TestID: id, Source: src})
		}
		return core.Scroll{Children: kids}
	}, nsgotest.Size(800, 600))
	for id := range sources {
		v := app.Find("id:" + id)
		if v.Kind != nsgotest.KindCanvas || len(v.Ops) == 0 || v.Frame.Size.Width <= 0 {
			t.Errorf("the %s diagram shows as %v with %d operations, %v", id, v.Kind, len(v.Ops), v.Frame.Size)
		}
	}
}

// Plugin draws a text view's mermaid code blocks, which TextView centers in a sideways scroll and copies as their fenced source; other code blocks, and a mermaid block still streaming in, show as code.
func TestPlugin(t *testing.T) {
	md := "Steps:\n\n```mermaid\n" + flowchart + "\n```\n\n```go\nx := 1\n```"
	var streaming *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		streaming = core.NewSignal(cx, false)
		return core.Show{When: streaming.Get,
			Then: func(cx *core.Scope) core.Node {
				return textview.TextView{TestID: "doc", Plugins: []textview.Plugin{Plugin()}, Markdown: "```mermaid\n" + flowchart, StreamingCaret: core.Text{Content: "|"}}
			},
			Else: func(cx *core.Scope) core.Node {
				return textview.TextView{TestID: "doc", Plugins: []textview.Plugin{Plugin()}, Markdown: md}
			}}
	}, nsgotest.Size(400, 600))
	app.Screenshot("diagram-textview")
	label := app.Find("label:Diagram")
	text := label
	for text.Kind != nsgotest.KindText {
		text = text.Parent
	}
	if want := "```mermaid\n" + flowchart + "\n```"; text.Spans[0].Copy != want {
		t.Errorf("the diagram copies as %q, want %q", text.Spans[0].Copy, want)
	}
	if text.TextStyle.Align != core.TextAlignCenter || text.Parent.Kind != nsgotest.KindScroll || !text.Parent.Scroll.Horizontal {
		t.Errorf("the diagram's text aligns %v in a %v: it centers in a sideways scroll", text.TextStyle.Align, text.Parent.Kind)
	}
	if !app.Exists("text:x := 1") {
		t.Error("a go code block does not show its code")
	}
	app.Post(func() { streaming.Set(true) })
	app.Settle()
	if app.Exists("label:Diagram") {
		t.Error("a mermaid block streaming in draws before it is complete")
	}
	if !app.Exists("text:" + strings.SplitN(flowchart, "\n", 2)[0]) {
		t.Errorf("a mermaid block streaming in does not show its code:\n%s", app.Dump())
	}
}

// fills are the colors a canvas's drawing fills its paths with, opaque or not.
func fills(v *nsgotest.View) []core.Color {
	var out []core.Color
	var fill core.Color
	for _, op := range v.Ops {
		switch op.Kind {
		case core.DrawFillColor:
			fill = op.Color
		case core.DrawFill:
			out = append(out, fill)
		}
	}
	return out
}

// A Theme that sets some colors keeps the appearance's theme for the rest, its chart series among them: a pie under a theme that only changes the border fills its slices as the default does.
func TestAThemeKeepsTheDefaultsItLeavesUnset(t *testing.T) {
	pie := "pie\n  \"Dogs\" : 386\n  \"Cats\" : 85\n  \"Rats\" : 15"
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{
			View{TestID: "plain", Source: pie},
			View{TestID: "border", Source: pie, Theme: &Theme{Border: core.RGB(0x12ab34)}},
		}}
	})
	plain, border := fills(app.Find("id:plain")), fills(app.Find("id:border"))
	if !slices.Equal(plain, border) {
		t.Errorf("a theme that sets only the border fills %v, the default %v", border, plain)
	}
	for _, c := range border {
		if c&0xff == 0 {
			t.Errorf("a slice is filled transparent under a theme that sets only the border: %v", border)
			break
		}
	}
}

// The dark theme is the light one's family, gray with a blue accent as NSGo's own look, not another palette.
func TestTheDarkThemeIsTheLightOnesFamily(t *testing.T) {
	gray := func(c style.Color) bool { return c.R == c.G && c.G == c.B }
	light, dark := defaultTheme(false), defaultTheme(true)
	for _, c := range []style.Color{dark.Bg, dark.Fg, dark.Muted, dark.Line, dark.Surface, dark.SurfaceAlt, dark.Border} {
		if !gray(c) {
			t.Errorf("the dark theme's neutral %v is tinted, where the light one's are gray", c)
		}
	}
	if dark.Accent.B <= dark.Accent.R || light.Accent.B <= light.Accent.R {
		t.Errorf("accents %v and %v: both blue", light.Accent, dark.Accent)
	}
	lum := func(c style.Color) int { return int(c.R) + int(c.G) + int(c.B) }
	if lum(dark.Bg) >= lum(dark.Fg) || lum(light.Bg) <= lum(light.Fg) {
		t.Error("the dark theme's text is not lighter than its background")
	}
}
