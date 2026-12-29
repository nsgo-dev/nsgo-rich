package diagram

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const exported = "flowchart LR\n  Order[Order placed] -->|paid| Ship(Ship it)\n  click Order \"https://example.com/order\""

// scoped runs do in an app.
func scoped(t *testing.T, do func(cx *core.Scope)) {
	t.Helper()
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		do(cx)
		return core.View{}
	})
}

func TestSVGStandsAlone(t *testing.T) {
	scoped(t, func(cx *core.Scope) {
		theme := &Theme{Background: core.RGB(0x102030), Text: core.RGB(0xfafbfc)}
		out, err := View{Source: exported, ThemeFunc: func() *Theme { return theme }}.SVG(cx)
		if err != nil {
			t.Fatal(err)
		}
		dec, words := xml.NewDecoder(strings.NewReader(out)), ""
		var names []string
		for {
			tok, err := dec.Token()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("not XML: %v\n%s", err, out)
			}
			switch tok := tok.(type) {
			case xml.StartElement:
				names = append(names, tok.Name.Local)
			case xml.CharData:
				words += string(tok)
			}
		}
		if len(names) < 2 || names[0] != "svg" || names[1] != "rect" {
			t.Errorf("the background is not first: %v", names)
		}
		for _, want := range []string{"Order placed", "paid", "Ship it"} {
			if !strings.Contains(words, want) {
				t.Errorf("no label %q in %q", want, words)
			}
		}
		for _, want := range []string{`fill="#102030"`, "#fafbfc", "https://example.com/order", "font-family:" + svgFamily} {
			if !strings.Contains(out, want) {
				t.Errorf("no %q in\n%s", want, out)
			}
		}
		if strings.Contains(out, "var(") {
			t.Errorf("a CSS variable is left in\n%s", out)
		}
		if out, err = (View{Source: exported, NoLinks: true}).SVG(cx); err != nil || strings.Contains(out, "https://example.com") {
			t.Errorf("NoLinks: %v\n%s", err, out)
		}
		// Repeated calls with different themes reuse cached SVG layout while recoloring output.
		outA, err := View{Source: exported, Theme: &Theme{Background: core.RGB(0x112233)}}.SVG(cx)
		if err != nil {
			t.Fatal(err)
		}
		outB, err := View{Source: exported, Theme: &Theme{Background: core.RGB(0x445566)}}.SVG(cx)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(outA, `fill="#112233"`) || !strings.Contains(outB, `fill="#445566"`) || outA == outB {
			t.Errorf("themed SVG exports did not preserve distinct backgrounds")
		}
		// Repeated calls with identical theme return identical cached SVG output.
		outB2, err := View{Source: exported, Theme: &Theme{Background: core.RGB(0x445566)}}.SVG(cx)
		if err != nil || outB2 != outB {
			t.Errorf("cached SVG export mismatch: err=%v equal=%v", err, outB2 == outB)
		}
	})
}

func TestDrawingIsTheDiagramOnItsBackground(t *testing.T) {
	scoped(t, func(cx *core.Scope) {
		v := View{Source: exported, FontSize: 14, Theme: &Theme{Background: core.RGB(0x102030)}}
		d, size, err := v.Drawing(cx)
		if err != nil {
			t.Fatal(err)
		}
		if size.Width < 100 || size.Height < 20 || len(d.Ops) == 0 {
			t.Fatalf("size %v with %d operations", size, len(d.Ops))
		}
		var words []string
		covered := false
		for i := range d.Ops {
			switch op := &d.Ops[i]; op.Kind {
			case core.DrawRect:
				covered = covered || len(words) == 0 && op.X == 0 && op.Y == 0 && op.W == float32(size.Width) && op.H == float32(size.Height)
			case core.DrawFillText:
				words = append(words, d.OpText(op))
			}
		}
		if !covered || !strings.Contains(strings.Join(words, " "), "Order placed") {
			t.Errorf("background %v, words %q", covered, words)
		}
		large, bigger, err := View{Source: exported, FontSize: 28}.Drawing(cx)
		if err != nil || large == nil || bigger.Width <= size.Width {
			t.Errorf("twice the font size: %v, %v", bigger, err)
		}
	})
}

func TestExportSaysWhyItFails(t *testing.T) {
	scoped(t, func(cx *core.Scope) {
		for _, source := range []string{"", "flowchart LR\n  A[open"} {
			if out, err := (View{Source: source}).SVG(cx); err == nil || out != "" {
				t.Errorf("SVG of %q: %q, %v", source, out, err)
			}
			if d, _, err := (View{Source: source}).Drawing(cx); err == nil || d != nil {
				t.Errorf("Drawing of %q: %v", source, err)
			}
		}
	})
}

// A file holds literal colors, those the palette gives semantic ones as it is made, and making it subscribes its caller to nothing.
func TestExportResolvesSemanticColors(t *testing.T) {
	palette := core.DefaultTheme()
	palette.Light.Surface, palette.Light.Accent = core.RGB(0x123456), core.RGB(0xaa5500)
	v := View{Source: "flowchart LR\n A[Example]", Theme: &Theme{Background: core.ColorSurface, Surface: core.ColorAccent.WithAlpha(0.5)}}
	runs := 0
	var out string
	var ops []core.DrawOp
	var root *core.Scope
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		root = cx
		cx.SetTheme(palette)
		cx.Effect(func() {
			runs++
			var err error
			if out, err = v.SVG(cx); err != nil {
				t.Error(err)
			}
			d, _, err := v.Drawing(cx)
			if err != nil {
				t.Error(err)
				return
			}
			ops = d.Ops
		})
		return core.View{}
	}, nsgotest.Environment(core.Environment{Dark: false}))
	for _, want := range []string{`fill="#123456"`, `fill="#aa5500" fill-opacity="0.5"`} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	drawn := map[core.Color]bool{}
	for _, op := range ops {
		if op.Kind == core.DrawFillColor || op.Kind == core.DrawStrokeColor {
			drawn[op.Color] = true
			if op.Color.IsDeferred() {
				t.Errorf("the drawing holds the unresolved color %#x", op.Color)
			}
		}
	}
	for _, want := range []core.Color{palette.Light.Surface, palette.Light.Accent.WithAlpha(0.5)} {
		if !drawn[want] {
			t.Errorf("the drawing lacks %#x: %v", want, drawn)
		}
	}
	before := runs
	app.Post(func() { root.SetTheme(core.DefaultTheme()) })
	app.Settle()
	if runs != before {
		t.Errorf("a new palette ran the export's caller again: %d runs, then %d", before, runs)
	}
}

func TestCachedDrawingMatchesDirectPaintAcrossThemes(t *testing.T) {
	scoped(t, func(cx *core.Scope) {
		v := View{Source: exported}
		first, sz1, err := v.Drawing(cx)
		if err != nil {
			t.Fatal(err)
		}
		// Trigger promotion to cached drawing on the 3rd paint and verify replay matches paint #1.
		for i := range 3 {
			got, sz, err := v.Drawing(cx)
			if err != nil {
				t.Fatalf("call %d failed: %v", i+2, err)
			}
			if sz != sz1 {
				t.Fatalf("call %d size = %v, want %v", i+2, sz, sz1)
			}
			if len(got.Ops) != len(first.Ops) {
				t.Fatalf("call %d ops = %d, want %d", i+2, len(got.Ops), len(first.Ops))
			}
			for j := range first.Ops {
				a, b := &first.Ops[j], &got.Ops[j]
				if a.Kind != b.Kind || a.Color != b.Color || a.X != b.X || a.Y != b.Y || a.X1 != b.X1 || a.Y1 != b.Y1 || a.X2 != b.X2 || a.Y2 != b.Y2 || a.W != b.W || a.H != b.H {
					t.Fatalf("call %d op %d differs: got %+v, want %+v", i+2, j, *b, *a)
				}
				if a.Kind == core.DrawFillText || a.Kind == core.DrawStrokeText {
					if first.OpText(a) != got.OpText(b) || !first.OpFont(a).Equal(got.OpFont(b)) {
						t.Fatalf("call %d op %d text differs: got %q/%+v, want %q/%+v", i+2, j, got.OpText(b), got.OpFont(b), first.OpText(a), first.OpFont(a))
					}
				}
			}
		}
		// A different theme must re-record rather than replay stale colors.
		themed := View{Source: exported, Theme: &Theme{Background: core.RGB(0x223344), Border: core.RGB(0x99aabb)}}
		dThemed, _, err := themed.Drawing(cx)
		if err != nil {
			t.Fatal(err)
		}
		foundBorder := false
		for i := range dThemed.Ops {
			if dThemed.Ops[i].Kind == core.DrawStrokeColor && dThemed.Ops[i].Color == core.RGB(0x99aabb) {
				foundBorder = true
				break
			}
		}
		if !foundBorder {
			t.Errorf("themed drawing did not apply updated border color after cached default drawing")
		}
	})
}
