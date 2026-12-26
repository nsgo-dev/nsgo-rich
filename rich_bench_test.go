package rich_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	rich "github.com/nsgo-dev/nsgo-rich"
	"github.com/nsgo-dev/nsgo-rich/formula"
)

func BenchmarkRichTextViewChatMessage(b *testing.B) {
	// Warm the embedded math font before timing steady-state chat renders.
	warm := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		return formula.View{Source: `x^2`}
	})
	warm.WaitUntil(10*time.Second, func() bool {
		vs := warm.QueryMounted("label:x squared")
		return len(vs) == 1 && len(vs[0].Ops) > 0
	})

	const doc = "Compute $\\sum_{i=1}^{n} x_i^2$ and review:\n\n$$\n\\int_0^\\infty e^{-x^2}\\,dx = \\frac{\\sqrt{\\pi}}{2}\n$$\n\n```mermaid\nflowchart LR\n  A[Prompt] --> B{Model}\n  B -->|text| C[Markdown]\n  B -->|diagram| D[Mermaid]\n```"
	var seq *core.Signal[int]
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		seq = core.NewSignal(cx, 0)
		return textview.TextView{
			TestID: "chat",
			MarkdownFunc: func() string {
				return fmt.Sprintf("Turn %d\n\n%s", seq.Get(), doc)
			},
			Plugins: rich.Plugins(),
		}
	}, nsgotest.Size(640, 800), nsgotest.Environment(core.Environment{Locale: "en-US"}))
	b.ReportAllocs()
	b.ResetTimer()
	n := 0
	for b.Loop() {
		n++
		app.Post(func() { seq.Set(n) })
		app.Settle()
	}
}
