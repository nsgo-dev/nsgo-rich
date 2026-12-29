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
