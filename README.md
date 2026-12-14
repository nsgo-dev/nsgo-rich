<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/banner/en-dark.webp">
    <source media="(prefers-color-scheme: light)" srcset=".github/banner/en-light.webp">
    <img alt="NSGo Rich" src=".github/banner/en-light.webp" width="100%">
  </picture>
</p>

<p align="center">
  <strong>English</strong> |
  <a href="docs/readme/README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="https://pkg.go.dev/github.com/nsgo-dev/nsgo-rich"><img alt="Go Reference" src="https://pkg.go.dev/badge/github.com/nsgo-dev/nsgo-rich.svg"></a>
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
</p>

<p align="center">
  <a href="https://github.com/oneo-me"><img alt="GitHub" src="https://img.shields.io/badge/GitHub-oneo--me-181717?logo=github&logoColor=white"></a>
  <a href="https://oneo.me"><img alt="Blog" src="https://img.shields.io/badge/Blog-oneo.me-0969da"></a>
  <a href="https://x.com/oneo666"><img alt="X" src="https://img.shields.io/badge/X-%40oneo666-000000?logo=x&logoColor=white"></a>
  <a href="https://github.com/sponsors/oneo-me"><img alt="GitHub Sponsors" src="https://img.shields.io/badge/GitHub%20Sponsors-ea4aaa?logo=githubsponsors&logoColor=white"></a>
</p>

<p align="center">
  Native math formula and Mermaid diagram plugins for <a href="https://github.com/nsgo-dev/nsgo">NSGo</a> apps, each linked only when you import it.
</p>

## Features

- **Math formulas (`formula`)**: TeX and Typst, laid out by [Untie](https://github.com/caelyreth/untie) and drawn in New Computer Modern Math.
  - Formulas sit inline on the text's baseline or on a line of their own, follow the text's size and color, and wrap at relations when too wide.
  - They read to assistive technology in English or Chinese and copy as TeX and Presentation MathML.
- **Mermaid diagrams (`diagram`)**: every diagram type Pele draws, laid out by [limu](https://github.com/firede/limu) in the platform's font.
  - Flowcharts, sequence, class, state and ER diagrams, Gantt charts, pies, mind maps, timelines and more, light or dark as the app shows.
  - Linked items open when pressed, tooltips show on hover, and a wide flowchart turns to run down in a narrow container.

The [guides](docs/public/en/index.md) cover each in depth.

## Install

```sh
go get github.com/nsgo-dev/nsgo-rich
```

### Link isolation

`formula` and `diagram` do not import each other, so your app links only the renderer you import:

- Import `github.com/nsgo-dev/nsgo-rich` (the root `rich` package) when you want **both** plugins.
- Import `github.com/nsgo-dev/nsgo-rich/formula` alone to link Untie and the embedded 1.4 MB math font without `limu`.
- Import `github.com/nsgo-dev/nsgo-rich/diagram` alone to link `limu` without Untie or the math font.

## Use in a TextView

Pass `rich.Plugins()` to enable both math formulas (`$…$`, `$$…$$`, `\(…\)`, `\[…\]`) and `mermaid` code blocks:

```go
import (
	"github.com/nsgo-dev/nsgo/base/textview"

	rich "github.com/nsgo-dev/nsgo-rich"
)

textview.TextView{Markdown: source, Plugins: rich.Plugins()}
```

Or import only the renderer you need:

```go
import (
	"github.com/nsgo-dev/nsgo/base/textview"

	"github.com/nsgo-dev/nsgo-rich/diagram"
	"github.com/nsgo-dev/nsgo-rich/formula"
)

textview.TextView{Markdown: source, Plugins: []textview.Plugin{formula.Plugin()}}
textview.TextView{Markdown: source, Plugins: []textview.Plugin{diagram.Plugin()}}
```

The same `Plugins` field works on `ui.TextView`, and `textview.Provide` gives plugins to every text view below a scope. With a `StreamingCaret`, a mermaid block still streaming in shows as code until it is complete; a copy takes its fenced source, and a diagram that fails to parse shows its source.

`formula.Plugin()` uses the default renderer; `formula.NewRenderer(formula.Fonts{…})` creates one with your own math, text and fallback fonts, and its `Plugin()` method typesets with them.

## Standalone views

- **`formula.View`** shows a formula anywhere: `Source` in `Dialect` (`formula.TeX` or `formula.Typst`), and `Display` for a formula on a line of its own.
- **`diagram.View`** shows a diagram anywhere, laid out to its container's width. Its `Icons` maps Mermaid names such as `"fa:fa-car"` to `*core.SVG` documents, and `Label` overrides what assistive technology reads. Set `NoLinks` and `NoImages` for a preview that opens no links and loads no diagram images.

## Follow the ui palette

The `diagram` package reads no `ui` colors itself. To draw diagrams in your palette, return a `diagram.View` with `ThemeFunc` from a plugin of your own. The function is read as the canvas draws, so a palette or appearance change recolors the diagram in place; colors left zero keep the defaults.

```go
var themedDiagram = textview.Plugin{CodeLanguage: "mermaid", RenderCode: func(cx *core.Scope, code textview.CodeBlock) core.Node {
	colors := ui.ColorsOf(cx)
	return diagram.View{Source: code.Code, ErrorStyle: core.Style{FontFamily: core.FontMonospace}, ThemeFunc: func() *diagram.Theme {
		c := colors.Now()
		return &diagram.Theme{
			Background: c.Inset, Text: c.Text, Muted: c.Muted, Line: c.Border,
			Surface: c.Surface, SurfaceAlt: c.Raised, Border: c.Border,
			Accent: c.Accent, Critical: c.Danger,
			Series: [8]core.Color{c.Accent, c.Up, c.Warn, c.Danger, c.Info, c.Muted, c.AccentFill, c.Down},
			Radius: float32(ui.RadiusControl), StrokeWidth: 1,
		}
	}}
}}

ui.TextView{Markdown: source, Plugins: []textview.Plugin{themedDiagram}}
```

## Streaming replies

While a reply streams in, a formula's source is often incomplete. Give `formula.View` a `StreamingFunc` and it shows what parses so far without marking what has yet to arrive as errors; once the function reports false, any error left shows, without rebuilding the view:

```go
streamingMath := textview.Plugin{RenderMath: func(cx *core.Scope, m textview.Math) core.Node {
	return formula.View{Source: m.TeX, Display: m.Display, StreamingFunc: streaming.Get}
}}

ui.TextView{MarkdownFunc: reply.Get, Options: textview.Options{Streaming: true}, Plugins: []textview.Plugin{streamingMath}}
```

## Copy formulas as MathML and TeX

Selecting a formula in a selectable text view and copying it writes its TeX between `$` or `$$` as plain text, Presentation MathML (`application/mathml+xml`) and its source (`text/x-tex`). Copy one yourself with `formula.Copy(cx, source, dialect, display)`, which writes `text/x-typst` for Typst; `formula.MathML` and `formula.ClipboardItem` give the same representations without the clipboard. Where the platform writes only plain text, the copy is the source.

## TSX

Import a `tsx` package for its effect in the Go host, next to [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx)'s `pkg/textview` or `pkg/ui`. Both components register into the unified TSX module `"nsgo-rich"`, and `go tool nsgo check` writes `.nsgo/types/nsgo-rich.d.ts` with only the components your host registered:

```go
// Register both Formula and Diagram:
import _ "github.com/nsgo-dev/nsgo-rich/tsx"

// Or register only what your app uses:
// import _ "github.com/nsgo-dev/nsgo-rich/formula/tsx"
// import _ "github.com/nsgo-dev/nsgo-rich/diagram/tsx"
```

```tsx
import { TextView } from "nsgo/base";
import { Diagram, Formula } from "nsgo-rich";

<TextView
  markdown={source}
  plugins={[
    { renderMath: (math) => <Formula source={math.tex} display={math.display} /> },
    { codeLanguage: "mermaid", renderCode: (code) => <Diagram source={code.code} errorClass="font-mono" /> },
  ]}
/>
```

- `Formula` takes `source`, `dialect` (`"tex"` or `"typst"`, `FormulaDialect`), `display`, `streaming`, `accessibilityLabel` and the usual styling props; it uses the default renderer.
- `Diagram` takes `source`, `fontSize`, a partial `theme` (`DiagramTheme`), `icons`, `links`, `images`, `accessibilityLabel` and the usual styling props.
- A sandboxed bundle imports from `"nsgo-rich"` only when its `tsx.Sandbox` lists `"nsgo-rich"` in `Modules`.

## Platforms

| Platform | How formulas & diagrams run | Checked by CI |
| --- | --- | --- |
| macOS, Windows, Linux | In the app; formula font parsed off the main thread | Tests on macOS, headless and native |
| iOS, iPadOS, Android | In the app, as on desktops | Vetted |
| watchOS | In the app, drawn through the SwiftUI and Core Graphics canvas host | Vetted |
| Web | Diagrams in-page; formulas in a dedicated Web Worker (`nsgo-worker.js`, written next to the app by the nsgo tool), or in-page where the browser has no `Worker` | Tests in Chrome |
| HarmonyOS, WeChat mini programs | In the app's own WebAssembly instance | Vetted |

On the web the formula worker reuses the page's compiled Wasm module, so it fetches and compiles nothing again; a page that loads the app from another origin starts it from a `Blob` instead. Until the font has loaded, a formula is an empty em square.

## Examples

- [`examples/formulas`](examples/formulas): inline and display formulas, a Typst formula copied as MathML, and a chat reply that streams formulas in.
- [`examples/diagrams`](examples/diagrams): a document whose diagrams follow the `ui` palette, and a chat reply that streams a diagram in.

```sh
go tool nsgo dev examples/formulas
go tool nsgo dev examples/diagrams
```

## Development

Run from the repository root; see [ARCHITECTURE.md](ARCHITECTURE.md) for the package boundaries.

```sh
go tool nsgo check
go tool nsgo test
go tool nsgo test -target macos
go tool nsgo test -target web
go tool nsgo check -target all
```

## License

Apache License 2.0; see [LICENSE](LICENSE) and [NOTICE](NOTICE), which credits Untie (MIT or Apache 2.0) and its MyGo adapter, limu (MIT) and Pele (MIT), and New Computer Modern Math under the GUST Font License ([formula/fonts/LICENSE](formula/fonts/LICENSE)).
