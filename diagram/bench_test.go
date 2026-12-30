package diagram

import (
	"testing"

	"github.com/firede/limu/scene"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const benchFlowchart = `flowchart LR
  subgraph API[API Gateway]
    A[Receive HTTP Request] --> B{Auth Valid?}
    B -->|yes| C[Rate Limiter]
    B -->|no| D[Return 401]
  end
  subgraph Core[Processing Pipeline]
    C --> E[Validate Payload]
    E --> F[Enrich Context]
    F --> G{Cache Hit?}
    G -->|hit| H[Read Cache]
    G -->|miss| I[Query Primary DB]
    I -.-> J[Populate Cache]
    J --> H
  end
  H --> K[Serialize JSON]
  K --> L[Send Response]
  style A fill:#dbeafe,stroke:#2563eb
  style D fill:#fee2e2,stroke:#dc2626
  click A "https://example.com/api" "Inspect gateway"`

const benchSequence = `sequenceDiagram
  autonumber
  participant C as Client
  participant G as Gateway
  participant A as AuthService
  participant W as Worker
  participant D as Database
  C->>G: POST /v1/chat/completions
  G->>A: Verify JWT Token
  A-->>G: Claims OK
  G->>W: Enqueue Streaming Job
  loop Stream Tokens
    W->>D: Load Context Window
    D-->>W: Messages
    W-->>G: SSE Chunk
    G-->>C: data: delta
  end
  alt Success
    W->>D: Persist Final Reply
    G-->>C: data: [DONE]
  else Timeout
    G-->>C: 504 Gateway Timeout
  end`

const benchClass = `classDiagram
  class Renderer {
    +FontSize float32
    +Theme *Theme
    +Render(cx *Scope) Node
    +Layout(width float64) Scene
  }
  class Cache {
    -mu Mutex
    -entries map
    +Get(key) Value
    +Put(key, val)
  }
  class Painter {
    -drawing *Drawing
    -look *Look
    +Paint(scene)
  }
  class HitTester {
    +ItemAt(point, slop) Item
  }
  Renderer --> Cache : uses
  Renderer --> Painter : paints with
  Renderer --> HitTester : queries`

const benchState = `stateDiagram-v2
  [*] --> Idle
  Idle --> Streaming : receive_chunk
  state Streaming {
    [*] --> Parsing
    Parsing --> Layout : ast_ready
    Layout --> Painting : scene_ready
    Painting --> Parsing : next_chunk
  }
  Streaming --> Complete : stream_end
  Streaming --> Error : parse_fail
  Error --> Idle : reset
  Complete --> [*]`

func benchMeasurer(b *testing.B) *measurer {
	b.Helper()
	var m *measurer
	nsgotest.Start(b, func(cx *core.Scope) core.Node {
		m = newMeasurer(cx)
		return core.View{}
	})
	return m
}

func BenchmarkLayCold(b *testing.B) {
	cases := []struct {
		name string
		src  string
	}{
		{"Flowchart", benchFlowchart},
		{"Sequence", benchSequence},
		{"Class", benchClass},
		{"State", benchState},
	}
	v := View{}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			m := benchMeasurer(b)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				layouts.Lock()
				clear(layouts.m)
				layouts.Unlock()
				parsedDiagrams.Lock()
				clear(parsedDiagrams.m)
				parsedDiagrams.Unlock()
				l := v.lay(tc.src, 16, 640, m, nil, "")
				if l.err != nil {
					b.Fatal(l.err)
				}
			}
		})
	}
}

func BenchmarkLayReflow(b *testing.B) {
	m := benchMeasurer(b)
	v := View{}
	widths := []float64{280, 480, 640, 960}
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		layouts.Lock()
		clear(layouts.m)
		layouts.Unlock()
		w := widths[i%len(widths)]
		i++
		l := v.lay(benchFlowchart, 16, w, m, nil, "")
		if l.err != nil {
			b.Fatal(l.err)
		}
	}
}

func BenchmarkPaint(b *testing.B) {
	cases := []struct {
		name  string
		src   string
		dark  bool
		theme *Theme
	}{
		{"FlowchartLight", benchFlowchart, false, nil},
		{"FlowchartDark", benchFlowchart, true, nil},
		{"FlowchartTranslucent", benchFlowchart, false, &Theme{Background: core.Transparent}},
		{"SequenceLight", benchSequence, false, nil},
		{"ClassLight", benchClass, false, nil},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			var tick *core.Signal[int]
			app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
				tick = core.NewSignal(cx, 0)
				return View{
					TestID: "d",
					Source: tc.src,
					ThemeFunc: func() *Theme {
						_ = tick.Get()
						return tc.theme
					},
				}
			}, nsgotest.Size(800, 600), nsgotest.Environment(core.Environment{Dark: tc.dark}))
			if v := app.Find("id:d"); v.Kind != nsgotest.KindCanvas || len(v.Ops) == 0 {
				b.Fatalf("diagram did not draw: %+v", v)
			}
			b.ReportAllocs()
			b.ResetTimer()
			n := 0
			for b.Loop() {
				n++
				app.Post(func() { tick.Set(n) })
				app.Settle()
			}
		})
	}
}

func BenchmarkHitTest(b *testing.B) {
	v := View{}
	cases := []struct {
		name string
		src  string
	}{
		{"Flowchart", benchFlowchart},
		{"Sequence", benchSequence},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			m := benchMeasurer(b)
			l := v.lay(tc.src, 16, 640, m, nil, "")
			if l.err != nil {
				b.Fatal(l.err)
			}
			sc := l.scene
			pts := make([]scene.Point, 0, 25)
			for gx := range 5 {
				for gy := range 5 {
					pts = append(pts, scene.Point{
						X: sc.Width * float64(gx+1) / 6,
						Y: sc.Height * float64(gy+1) / 6,
					})
				}
			}
			b.ReportAllocs()
			b.ResetTimer()
			i := 0
			for b.Loop() {
				_ = itemAt(sc, pts[i%len(pts)], 4)
				i++
			}
		})
	}
}

func BenchmarkTextViewFreshMount(b *testing.B) {
	var show *core.Signal[bool]
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		show = core.NewSignal(cx, true)
		return core.Show{
			When: show.Get,
			Then: func(cx *core.Scope) core.Node {
				return textview.TextView{
					TestID:   "doc",
					Markdown: "```mermaid\n" + benchFlowchart + "\n```",
					Plugins:  []textview.Plugin{Plugin()},
				}
			},
			Else: func(cx *core.Scope) core.Node { return core.View{} },
		}
	}, nsgotest.Size(640, 800))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		app.Post(func() { show.Set(false) })
		app.Settle()
		layouts.Lock()
		clear(layouts.m)
		layouts.Unlock()
		app.Post(func() { show.Set(true) })
		app.Settle()
	}
}

func BenchmarkBuildSelectableScene(b *testing.B) {
	v := View{}
	cases := []struct {
		name string
		src  string
	}{
		{"Flowchart", benchFlowchart},
		{"Sequence", benchSequence},
		{"Class", benchClass},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			m := benchMeasurer(b)
			l := v.lay(tc.src, 16, 640, m, nil, "")
			if l.err != nil {
				b.Fatal(l.err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				sel := buildSelectableScene(l.scene)
				if len(sel.labels) == 0 {
					b.Fatal("empty selectable scene")
				}
			}
		})
	}
}

func BenchmarkPaintCustomRadius(b *testing.B) {
	var tick *core.Signal[int]
	theme := &Theme{Radius: 12}
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		tick = core.NewSignal(cx, 0)
		return View{
			TestID: "d",
			Source: benchFlowchart,
			ThemeFunc: func() *Theme {
				_ = tick.Get()
				return theme
			},
		}
	}, nsgotest.Size(800, 600))
	if v := app.Find("id:d"); v.Kind != nsgotest.KindCanvas || len(v.Ops) == 0 {
		b.Fatalf("diagram did not draw: %+v", v)
	}
	b.ReportAllocs()
	b.ResetTimer()
	n := 0
	for b.Loop() {
		n++
		app.Post(func() { tick.Set(n) })
		app.Settle()
	}
}

func BenchmarkExportSVG(b *testing.B) {
	cases := []struct {
		name string
		src  string
		cold bool
	}{
		{"FlowchartWarm", benchFlowchart, false},
		{"FlowchartCold", benchFlowchart, true},
		{"SequenceWarm", benchSequence, false},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			var cx *core.Scope
			nsgotest.Start(b, func(s *core.Scope) core.Node {
				cx = s
				return core.View{}
			})
			v := View{Source: tc.src}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if tc.cold {
					parsedDiagrams.Lock()
					clear(parsedDiagrams.m)
					parsedDiagrams.Unlock()
					svgLayouts.Lock()
					clear(svgLayouts.m)
					svgLayouts.Unlock()
				}
				out, err := v.SVG(cx)
				if err != nil || len(out) == 0 {
					b.Fatalf("SVG failed: %v", err)
				}
			}
		})
	}
}

func BenchmarkExportDrawing(b *testing.B) {
	cases := []struct {
		name string
		src  string
	}{
		{"Flowchart", benchFlowchart},
		{"Sequence", benchSequence},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			var cx *core.Scope
			nsgotest.Start(b, func(s *core.Scope) core.Node {
				cx = s
				return core.View{}
			})
			v := View{Source: tc.src}
			// Warm layout cache so we measure steady-state Drawing export.
			if _, _, err := v.Drawing(cx); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				d, sz, err := v.Drawing(cx)
				if err != nil || d == nil || sz.Width <= 0 {
					b.Fatalf("Drawing failed: %v", err)
				}
			}
		})
	}
}

func BenchmarkStreamingDiagram(b *testing.B) {
	steps := []string{
		"flowchart LR\n  A[Start]",
		"flowchart LR\n  A[Start] --> B{Check}",
		"flowchart LR\n  A[Start] --> B{Check}\n  B -->|ok| C[Run]",
		"flowchart LR\n  A[Start] --> B{Check}\n  B -->|ok| C[Run]\n  B -->|err| D[Retry]",
		"flowchart LR\n  A[Start] --> B{Check}\n  B -->|ok| C[Run]\n  B -->|err| D[Retry]\n  C --> E[Done]",
	}
	var src *core.Signal[string]
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		src = core.NewSignal(cx, steps[0])
		return View{TestID: "stream-d", SourceFunc: src.Get}
	}, nsgotest.Size(800, 600))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		layouts.Lock()
		clear(layouts.m)
		layouts.Unlock()
		parsedDiagrams.Lock()
		clear(parsedDiagrams.m)
		parsedDiagrams.Unlock()
		for _, s := range steps {
			app.Post(func() { src.Set(s) })
			app.Settle()
		}
	}
}
