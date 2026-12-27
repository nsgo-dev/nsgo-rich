package rich_test

import (
	"slices"
	"testing"
	"time"

	_ "github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	rich "github.com/nsgo-dev/nsgo-rich"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func drawnText(v *nsgotest.View) []string {
	var texts []string
	for i := range v.Ops {
		if v.Ops[i].Kind == core.DrawFillText {
			texts = append(texts, v.Drawing.OpText(&v.Ops[i]))
		}
	}
	return texts
}

func TestPlugins(t *testing.T) {
	plugins := rich.Plugins()
	if len(plugins) != 2 {
		t.Fatalf("len(Plugins()) = %d; want 2", len(plugins))
	}
	var hasMath, hasMermaid bool
	for _, p := range plugins {
		if p.RenderMath != nil {
			hasMath = true
		}
		if p.CodeLanguage == "mermaid" && p.RenderCode != nil {
			hasMermaid = true
		}
	}
	if !hasMath {
		t.Error("Plugins() missing math renderer plugin")
	}
	if !hasMermaid {
		t.Error("Plugins() missing mermaid diagram plugin")
	}
}

func TestTextViewRendersFormulaAndDiagram(t *testing.T) {
	const markdown = "Energy $E=mc^2$.\n\n```mermaid\nflowchart LR\n  A[Start] --> B[Done]\n```"
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return textview.TextView{
			Markdown: markdown,
			Plugins:  rich.Plugins(),
		}
	}, nsgotest.Environment(core.Environment{Locale: "en-US"}))

	app.WaitUntil(10*time.Second, func() bool {
		formulas := app.QueryMounted("label:E equals m c squared")
		diagrams := app.QueryMounted("label:Diagram")
		if len(formulas) != 1 || formulas[0].Kind != nsgotest.KindCanvas || len(formulas[0].Ops) == 0 {
			return false
		}
		if len(diagrams) != 1 || diagrams[0].Kind != nsgotest.KindCanvas || len(diagrams[0].Ops) == 0 {
			return false
		}
		t := drawnText(diagrams[0])
		return slices.Contains(t, "Start") && slices.Contains(t, "Done")
	})
}
