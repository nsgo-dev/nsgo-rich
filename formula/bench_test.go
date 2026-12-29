package formula

import (
	"context"
	"fmt"
	"testing"

	"github.com/caelyreth/untie"

	"github.com/nsgo-dev/nsgo-rich/formula/locales"
	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const (
	benchInlineTeX  = `\sum_{i=1}^{n} \frac{x_i^2}{\sqrt{1+x_i}} = \sin(\alpha) + \liminf_{k\to\infty} a_k`
	benchDisplayTeX = `\int_{-\infty}^{\infty} e^{-x^2}\,dx = \sqrt{\pi} + \begin{pmatrix}a_{11}&a_{12}&a_{13}\\a_{21}&a_{22}&a_{23}\\a_{31}&a_{32}&a_{33}\end{pmatrix} + \frac{\partial^2 u}{\partial t^2}`
	benchCJKTeX     = `f(x) = \frac{\text{分子表达式}}{\text{分母表达式}} + x_{\text{下标}} + \text{中文说明}`
	benchTypstSrc   = `sum_(i=1)^n (x_i^2) / sqrt(1 + x_i) = integral_0^oo e^(-t^2) dif t`
)

func BenchmarkRendererMake(b *testing.B) {
	r := Default()
	if _, err := r.engine(); err != nil {
		b.Fatal(err)
	}
	cases := []struct {
		name string
		key  layoutKey
	}{
		{"InlineTeX", layoutKey{source: benchInlineTeX, dialect: TeX, display: false}},
		{"DisplayComplex", layoutKey{source: benchDisplayTeX, dialect: TeX, display: true}},
		{"WrappedDisplay", layoutKey{source: wrappingFormula, dialect: TeX, display: true, maxWidth: 600}},
		{"Typst", layoutKey{source: benchTypstSrc, dialect: Typst, display: true}},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				l := r.make(tc.key, true)
				if l.failed {
					b.Fatal("formula layout failed")
				}
			}
		})
	}
}

func BenchmarkDrawBox(b *testing.B) {
	r := Default()
	eng, err := r.engine()
	if err != nil {
		b.Fatal(err)
	}
	expr := untie.Parse(benchDisplayTeX, untie.TeX, untie.Display, untie.ParseOptions{})
	box, err := eng.LayoutContextWithOptions(context.Background(), expr, untie.Style{Size: referenceSize, Align: untie.AlignCenter}, untie.LayoutOptions{Recovery: untie.RecoveryVisible})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		var l layout
		l.drawBox(box, nil)
		if l.failed || len(l.runs) == 0 {
			b.Fatal("drawBox failed")
		}
	}
}

func BenchmarkSpeak(b *testing.B) {
	en, zh := locales.In("en"), locales.In("zh-Hans")
	descInline := untie.ParseTeX(benchInlineTeX, untie.Inline, untie.ParseOptions{}).Alt().Description
	descDisplay := untie.ParseTeX(benchDisplayTeX, untie.Display, untie.ParseOptions{}).Alt().Description
	b.Run("InlineEN", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if s := speak(en, descInline); s == "" {
				b.Fatal("empty speech")
			}
		}
	})
	b.Run("DisplayEN", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if s := speak(en, descDisplay); s == "" {
				b.Fatal("empty speech")
			}
		}
	})
	b.Run("DisplayZH", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if s := speak(zh, descDisplay); s == "" {
				b.Fatal("empty speech")
			}
		}
	})
}

func BenchmarkBoxCodec(b *testing.B) {
	r := Default()
	eng, err := r.engine()
	if err != nil {
		b.Fatal(err)
	}
	expr := untie.Parse(benchDisplayTeX, untie.TeX, untie.Display, untie.ParseOptions{})
	box, err := eng.LayoutContextWithOptions(context.Background(), expr, untie.Style{Size: referenceSize, Align: untie.AlignCenter}, untie.LayoutOptions{Recovery: untie.RecoveryVisible})
	if err != nil {
		b.Fatal(err)
	}
	raw := encodeBox(box)
	b.Run("Encode", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if len(encodeBox(box)) == 0 {
				b.Fatal("empty encode")
			}
		}
	})
	b.Run("Decode", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			got, err := decodeBox(raw)
			if err != nil || got == nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkClipboardItem(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		item := ClipboardItem(benchDisplayTeX, TeX, true)
		if len(item.Representations) < 3 {
			b.Fatal("missing representations")
		}
	}
}

func BenchmarkRewriteSystemText(b *testing.B) {
	r := Default()
	l := r.parsed(layoutKey{source: benchCJKTeX, dialect: TeX, display: true}, true)
	if l.textExpr == nil {
		b.Fatal("expected missing fallback runs")
	}
	measure := func(string, core.Font) core.TextMetrics {
		return core.TextMetrics{Width: 220, Ascent: 80, Descent: 20}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		root, err := l.textExpr.RootSnapshot()
		if err != nil {
			b.Fatal(err)
		}
		texts := rewriteSystemText(root, l.missing, "zh-Hans", measure)
		if len(texts) == 0 {
			b.Fatal("no system text runs rewritten")
		}
	}
}

func BenchmarkFitting(b *testing.B) {
	r := Default()
	key := layoutKey{source: wrappingFormula, display: true}
	natural := r.parsed(key, true)
	wrapped := map[layoutKey]*layout{}
	for _, mw := range []float32{200, 400, 600, 800, 1000, 1200} {
		k := key
		k.maxWidth = mw
		wrapped[k] = r.parsed(k, true)
	}
	sz := core.Size{Width: 180, Height: 64}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if fitting(sz, natural, wrapped) == nil {
			b.Fatal("nil fitting")
		}
	}
}

func BenchmarkViewFreshMountWarm(b *testing.B) {
	r := Default()
	if _, err := r.engine(); err != nil {
		b.Fatal(err)
	}
	var show *core.Signal[bool]
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		show = core.NewSignal(cx, true)
		return core.Show{
			When: show.Get,
			Then: func(cx *core.Scope) core.Node {
				return core.View{Children: []core.Node{
					View{Source: benchInlineTeX, Renderer: r},
					View{Source: benchDisplayTeX, Display: true, Renderer: r},
				}}
			},
			Else: func(cx *core.Scope) core.Node { return core.View{} },
		}
	}, nsgotest.Size(640, 800))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		app.Post(func() { show.Set(false) })
		app.Settle()
		app.Post(func() { show.Set(true) })
		app.Settle()
	}
}

func BenchmarkTextViewMountWarm(b *testing.B) {
	r := Default()
	if _, err := r.engine(); err != nil {
		b.Fatal(err)
	}
	var seq *core.Signal[int]
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		seq = core.NewSignal(cx, 0)
		return textview.TextView{
			TestID: "doc",
			MarkdownFunc: func() string {
				n := seq.Get()
				return fmt.Sprintf("Message %d: $%s$\n\n$$\n%s\n$$", n, benchInlineTeX, benchDisplayTeX)
			},
			Plugins: []textview.Plugin{r.Plugin()},
		}
	}, nsgotest.Size(640, 800))
	b.ReportAllocs()
	b.ResetTimer()
	n := 0
	for b.Loop() {
		n++
		app.Post(func() { seq.Set(n) })
		app.Settle()
	}
}

func BenchmarkNearestCaret(b *testing.B) {
	r := Default()
	eng, err := r.engine()
	if err != nil {
		b.Fatal(err)
	}
	expr := untie.Parse(benchDisplayTeX, untie.TeX, untie.Display, untie.ParseOptions{})
	box, err := eng.LayoutContextWithOptions(context.Background(), expr, untie.Style{Size: referenceSize, Align: untie.AlignCenter}, untie.LayoutOptions{Recovery: untie.RecoveryVisible})
	if err != nil {
		b.Fatal(err)
	}
	bounds := box.Bounds()
	pts := make([]untie.Point, 0, 25)
	for gx := range 5 {
		for gy := range 5 {
			pts = append(pts, untie.Point{
				X: bounds.X + bounds.Width*float32(gx+1)/6,
				Y: bounds.Y + bounds.Height*float32(gy+1)/6,
			})
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	i := 0
	for b.Loop() {
		if _, ok := nearestCaret(box, pts[i%len(pts)]); !ok {
			b.Fatal("no caret")
		}
		i++
	}
}

func BenchmarkStreamingFormula(b *testing.B) {
	r := Default()
	if _, err := r.engine(); err != nil {
		b.Fatal(err)
	}
	steps := []string{
		`x+`,
		`x+\f`,
		`x+\fr`,
		`x+\frac`,
		`x+\frac{1}`,
		`x+\frac{1}{`,
		`x+\frac{1}{2}`,
		`x+\frac{1}{2}+\sqrt{`,
		`x+\frac{1}{2}+\sqrt{x^2+1}`,
	}
	var source *core.Signal[string]
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		source = core.NewSignal(cx, steps[0])
		return View{
			TestID:     "stream",
			SourceFunc: source.Get,
			Streaming:  true,
			Display:    true,
			Renderer:   r,
		}
	}, nsgotest.Size(640, 200))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		// Clear cache so each streaming step measures real incremental parse+layout+clipboard+paint.
		r.mu.Lock()
		clear(r.entries)
		r.order.Init()
		r.mu.Unlock()
		for _, s := range steps {
			app.Post(func() { source.Set(s) })
			app.Settle()
		}
	}
}
