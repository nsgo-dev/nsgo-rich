package diagram

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestSelectableOptInDefaultCreatesNoTextOverlays(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return View{TestID: "d", Source: flowchart}
	}, nsgotest.Size(800, 600))
	d := app.Find("id:d")
	if d.Kind != nsgotest.KindCanvas {
		t.Fatalf("default View TestID kind = %v, want canvas", d.Kind)
	}
	if app.Exists("text:Start") || app.Exists("text:Choice") {
		t.Fatalf("non-selectable diagram unexpectedly mounted text overlays:\n%s", app.Dump())
	}
}

func TestSelectableFlowchartSingleAndMultiLabelSelectionAndCopy(t *testing.T) {
	const src = `flowchart LR
  subgraph API[API Gateway]
    A[Start] --> B{Choice}
    B -->|yes| C[Done]
  end`
	var sel core.TextSelection
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return View{
			TestID:          "d",
			Source:          src,
			Selectable:      true,
			OnTextSelection: func(s core.TextSelection) { sel = s },
		}
	}, nsgotest.Size(800, 600))

	d := app.Find("id:d")
	if !d.Props.SelectionArea {
		t.Fatal("selectable diagram root is not a SelectionArea")
	}

	// Single node label partial selection and copy via Cmd/Ctrl+C.
	app.SelectTextRange("id:d", "text:Choice", 1, "text:Choice", 5)
	if sel.Text != "hoic" {
		t.Fatalf("partial selection = %q, want %q", sel.Text, "hoic")
	}
	app.Key("mod+c")
	if app.Clipboard != "hoic" {
		t.Fatalf("copied clipboard = %q, want %q", app.Clipboard, "hoic")
	}

	// Multi-label selection across subgraph title, node labels and edge label in reading order.
	app.SelectTextRange("id:d", "text:API Gateway", 0, "text:Done", 4)
	for _, want := range []string{"API Gateway", "Start", "Choice", "yes", "Done"} {
		if !strings.Contains(sel.Text, want) {
			t.Errorf("multi-label selection %q missing %q", sel.Text, want)
		}
	}
	// Subgraph title appears before the row of nodes/edge labels, which run left to right.
	if iTitle, iStart, iYes, iDone := strings.Index(sel.Text, "API Gateway"),
		strings.Index(sel.Text, "Start"),
		strings.Index(sel.Text, "yes"),
		strings.Index(sel.Text, "Done"); !(iTitle < iStart && iStart < iYes && iYes < iDone) {
		t.Errorf("multi-label reading order wrong in %q", sel.Text)
	}
	app.Key("mod+c")
	if app.Clipboard != sel.Text {
		t.Fatalf("clipboard = %q, want %q", app.Clipboard, sel.Text)
	}

	// Select All selects every label, and Escape clears the selection.
	app.Key("mod+a")
	for _, want := range []string{"API Gateway", "Start", "Choice", "yes", "Done"} {
		if !strings.Contains(sel.Text, want) {
			t.Errorf("Select All %q missing %q", sel.Text, want)
		}
	}
	app.Key("Escape")
	if sel.Text != "" {
		t.Fatalf("after Escape selection = %q, want empty", sel.Text)
	}
}

func TestSelectableAcrossDiagramTypes(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want []string
	}{
		{
			name: "sequence",
			src:  "sequenceDiagram\n  Alice->>Bob: Hello world\n  Bob-->>Alice: Reply",
			want: []string{"Alice", "Bob", "Hello world", "Reply"},
		},
		{
			name: "class",
			src:  "classDiagram\n  Animal <|-- Duck\n  Animal : +int age",
			want: []string{"Animal", "Duck", "+int age"},
		},
		{
			name: "state",
			src:  "stateDiagram-v2\n  [*] --> Idle\n  Idle --> Running : start",
			want: []string{"Idle", "Running", "start"},
		},
		{
			name: "er",
			src:  "erDiagram\n  CUSTOMER ||--o{ ORDER : places",
			want: []string{"CUSTOMER", "ORDER", "places"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var sel core.TextSelection
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				return View{
					TestID:          "d",
					Source:          tc.src,
					Selectable:      true,
					OnTextSelection: func(s core.TextSelection) { sel = s },
				}
			}, nsgotest.Size(800, 600))
			d := app.Find("id:d")
			app.SelectText("id:d", core.Bounds{Size: d.Frame.Size})
			for _, w := range tc.want {
				if !strings.Contains(sel.Text, w) {
					t.Errorf("%s selection %q missing %q", tc.name, sel.Text, w)
				}
			}
			app.Key("mod+c")
			if app.Clipboard != sel.Text {
				t.Errorf("%s clipboard = %q, want %q", tc.name, app.Clipboard, sel.Text)
			}
		})
	}
}

func TestSelectableIntegratesWithSurroundingSelectionArea(t *testing.T) {
	var sel core.TextSelection
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{
			TestID:          "area",
			Selectable:      true,
			OnTextSelection: func(s core.TextSelection) { sel = s },
			Children: []core.Node{
				core.Text{Content: "Before diagram"},
				View{Source: flowchart, Selectable: true},
				core.Text{Content: "After diagram"},
			},
		}
	}, nsgotest.Size(800, 600))

	app.SelectTextRange("id:area", "text:Before diagram", 0, "text:After diagram", len("After diagram"))
	for _, want := range []string{"Before diagram", "Start", "Choice", "yes", "Done", "After diagram"} {
		if !strings.Contains(sel.Text, want) {
			t.Errorf("enclosing selection %q missing %q", sel.Text, want)
		}
	}
	app.Key("mod+c")
	if app.Clipboard != sel.Text {
		t.Fatalf("enclosing copy = %q, want %q", app.Clipboard, sel.Text)
	}

	// Partial selection spanning from surrounding prose into a diagram node label.
	app.SelectTextRange("id:area", "text:Before diagram", 7, "text:Start", 5)
	if !strings.Contains(sel.Text, "diagram") || !strings.Contains(sel.Text, "Start") {
		t.Errorf("cross-boundary selection = %q", sel.Text)
	}
}

func TestSelectablePreservesLinksAndTooltips(t *testing.T) {
	source := "flowchart LR\n  A[Open] --> B[Plain]\n  click A \"https://example.com/help\" \"Open help\""
	var sel core.TextSelection
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{
			Style: core.Style{Padding: core.Edges{Top: 40}},
			Children: []core.Node{View{
				TestID:          "d",
				Source:          source,
				Selectable:      true,
				OnTextSelection: func(s core.TextSelection) { sel = s },
			}},
		}
	}, nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, OS: core.OSMacOS}), nsgotest.Size(800, 600))

	d := app.Find("id:d")
	h := core.Points(d.Frame.Size.Height / 2)
	open, plain := core.Point{X: 20, Y: h}, core.Point{X: core.Points(d.Frame.Size.Width) - 20, Y: h}

	// Hover tooltip still follows items under the pointer.
	app.HoverAt("id:d", plain)
	app.Advance(600 * time.Millisecond)
	if app.Exists("text:Open help") {
		t.Fatal("an item without a tooltip shows one")
	}
	app.HoverAt("id:d", open)
	app.Advance(600 * time.Millisecond)
	if !app.Exists("text:Open help") {
		t.Fatalf("selectable diagram lost hover tooltip:\n%s", app.Dump())
	}
	app.HoverAt("id:d", plain)
	if app.Exists("text:Open help") {
		t.Fatal("tooltip stayed after pointer left linked item")
	}

	// Pressing the linked node box and pressing the linked label text both open its link.
	app.PressAt("id:d", open)
	app.Press("id:d >> text:Open")
	if got := app.OpenedURLs; len(got) != 2 || got[0] != "https://example.com/help" || got[1] != "https://example.com/help" {
		t.Fatalf("opened URLs = %v, want link opened from both box and label", got)
	}

	// The linked label itself remains selectable and copyable.
	app.SelectTextRange("id:d", "text:Open", 0, "text:Open", 4)
	if sel.Text != "Open" {
		t.Fatalf("selected linked label = %q, want %q", sel.Text, "Open")
	}
	app.Key("mod+c")
	if app.Clipboard != "Open" {
		t.Fatalf("copied linked label = %q, want %q", app.Clipboard, "Open")
	}
}

func TestSelectableRespectsNoLinks(t *testing.T) {
	source := "flowchart LR\n  A[Open] --> B[Plain]\n  click A \"https://example.com/help\" \"Open help\""
	var sel core.TextSelection
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return View{
			TestID:          "d",
			Source:          source,
			NoLinks:         true,
			Selectable:      true,
			OnTextSelection: func(s core.TextSelection) { sel = s },
		}
	}, nsgotest.Size(800, 600))

	lbl := app.Find("id:d >> text:Open")
	for _, sp := range lbl.Spans {
		if sp.Link {
			t.Fatal("NoLinks still marked label span as a link")
		}
	}
	app.SelectTextRange("id:d", "text:Open", 0, "text:Plain", 5)
	if !strings.Contains(sel.Text, "Open") || !strings.Contains(sel.Text, "Plain") {
		t.Fatalf("NoLinks selection = %q", sel.Text)
	}
}

func TestSelectableOverlayUsesTransparentTextAndTranslucentHighlight(t *testing.T) {
	customHighlight := core.RGBA(0xff8800, 0.4)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{
			View{TestID: "def", Source: flowchart, Selectable: true},
			View{TestID: "custom", Source: flowchart, Selectable: true, Style: core.Style{SelectionColor: customHighlight}},
		}}
	}, nsgotest.Size(800, 600))

	defLabel := app.Find("id:def >> text:Start")
	if defLabel.TextStyle.Color != core.Transparent {
		t.Errorf("overlay text color = %#x, want core.Transparent", defLabel.TextStyle.Color)
	}
	if alpha := uint8(defLabel.Props.SelectionColor); alpha == 0 || alpha == 0xff {
		t.Errorf("default selection highlight %#x should be translucent so canvas text remains visible", defLabel.Props.SelectionColor)
	}
	if defLabel.Props.Selectable != core.SelectableOn {
		t.Errorf("overlay Selectable = %v, want SelectableOn", defLabel.Props.Selectable)
	}

	customLabel := app.Find("id:custom >> text:Start")
	if customLabel.Props.SelectionColor != customHighlight {
		t.Errorf("custom SelectionColor = %#x, want %#x", customLabel.Props.SelectionColor, customHighlight)
	}
}

func TestSelectableFollowsDynamicSourceAndErrorFallback(t *testing.T) {
	var src *core.Signal[string]
	var sel core.TextSelection
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		src = core.NewSignal(cx, "flowchart LR\n  A[Alpha] --> B[Beta]")
		return View{
			TestID:          "d",
			SourceFunc:      src.Get,
			Selectable:      true,
			OnTextSelection: func(s core.TextSelection) { sel = s },
		}
	}, nsgotest.Size(800, 600))

	app.SelectTextRange("id:d", "text:Alpha", 0, "text:Alpha", 5)
	if sel.Text != "Alpha" {
		t.Fatalf("initial selection = %q, want Alpha", sel.Text)
	}

	app.Post(func() { src.Set("flowchart LR\n  A[Gamma] --> B[Delta]") })
	app.Settle()
	if app.Exists("id:d >> text:Alpha") {
		t.Fatal("stale label remained after source update")
	}
	app.SelectTextRange("id:d", "text:Gamma", 0, "text:Delta", 5)
	if !strings.Contains(sel.Text, "Gamma") || !strings.Contains(sel.Text, "Delta") {
		t.Fatalf("updated selection = %q", sel.Text)
	}

	// Parse error fallback text is also selectable when View.Selectable is true.
	app.Post(func() { src.Set("not a diagram") })
	app.Settle()
	errText := app.Find("id:d")
	if errText.Kind != nsgotest.KindText || errText.Props.Selectable != core.SelectableOn {
		t.Fatalf("error fallback = %+v, want selectable text", errText)
	}
}

func TestSelectableFormattedAndMultilineLabels(t *testing.T) {
	src := "flowchart LR\n  A[\"<b>bold</b> and <i>italic</i><br/>second line\"] --> B[<code>cmd --flag</code>]"
	var sel core.TextSelection
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return View{
			TestID:          "d",
			Source:          src,
			Selectable:      true,
			OnTextSelection: func(s core.TextSelection) { sel = s },
		}
	}, nsgotest.Size(800, 600))

	d := app.Find("id:d")
	app.SelectText("id:d", core.Bounds{Size: d.Frame.Size})
	for _, want := range []string{"bold", "italic", "second line", "cmd --flag"} {
		if !strings.Contains(sel.Text, want) {
			t.Errorf("formatted selection %q missing %q", sel.Text, want)
		}
	}
}

func TestSortSelectableLabelsReadingOrder(t *testing.T) {
	labels := []selectableLabel{
		{plain: "Done", lineHeight: 24},
		{plain: "Start", lineHeight: 24},
		{plain: "Title", lineHeight: 24},
		{plain: "yes", lineHeight: 20},
		{plain: "Footer", lineHeight: 24},
	}
	keys := []sortLabelKey{
		{top: 50, bottom: 74, left: 200, centerY: 62, lineH: 24, index: 0, labelIdx: 0},
		{top: 50, bottom: 74, left: 20, centerY: 62, lineH: 24, index: 1, labelIdx: 1},
		{top: 8, bottom: 32, left: 90, centerY: 20, lineH: 24, index: 2, labelIdx: 2},
		{top: 52, bottom: 72, left: 110, centerY: 62, lineH: 20, index: 3, labelIdx: 3},
		{top: 120, bottom: 144, left: 10, centerY: 132, lineH: 24, index: 4, labelIdx: 4},
	}
	sortSelectableLabels(labels, keys)
	got := make([]string, len(labels))
	for i, l := range labels {
		got[i] = l.plain
	}
	want := []string{"Title", "Start", "yes", "Done", "Footer"}
	if !slices.Equal(got, want) {
		t.Fatalf("reading order = %v, want %v", got, want)
	}
}

func TestBuildSelectableScenePlainMultilineLinkedAndStyled(t *testing.T) {
	m := &measurer{}
	v := View{}
	src := "flowchart LR\n  A[Single] --> B[\"Line 1<br/>Line 2\"]\n  B --> C[\"<b>Bold</b> and <i>Italic</i>\"]\n  click A \"https://example.com/a\""
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		m = newMeasurer(cx)
		return core.View{}
	})
	_ = app
	l := v.lay(src, 16, 800, m, nil, "")
	if l.err != nil {
		t.Fatal(l.err)
	}
	sel := buildSelectableScene(l.scene)
	if len(sel.links) != 1 || sel.links[0].link != "https://example.com/a" {
		t.Fatalf("links = %+v, want 1 link", sel.links)
	}
	found := map[string]selectableLabel{}
	for _, lbl := range sel.labels {
		if lbl.spans == nil {
			found[lbl.plain] = lbl
		} else {
			var b strings.Builder
			for _, sp := range lbl.spans {
				b.WriteString(sp.text)
			}
			found[b.String()] = lbl
		}
	}
	if lbl, ok := found["Single"]; !ok || lbl.spans != nil || lbl.link != "https://example.com/a" {
		t.Fatalf("plain linked label = %+v, want plain with link and nil spans", lbl)
	}
	if lbl, ok := found["Line 1\nLine 2"]; !ok || lbl.spans != nil {
		t.Fatalf("plain multiline label = %+v, want plain with nil spans", lbl)
	}
	if lbl, ok := found["Bold and Italic"]; !ok || len(lbl.spans) == 0 {
		t.Fatalf("styled label = %+v, want non-empty spans", lbl)
	}
}
