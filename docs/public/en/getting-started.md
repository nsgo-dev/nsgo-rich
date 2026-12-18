---
title: Get started
description: Add NSGo Rich to an app, draw a formula and a diagram, and test them.
group: Get started
order: 10
---

You need an NSGo app. To create one, follow [NSGo's setup](https://nsgo.dev/docs/getting-started/) and run:

```sh
nsgo init -module example.com/notes notes
cd notes
```

## Add the module

```sh
go get github.com/nsgo-dev/nsgo-rich
```

NSGo Rich needs NSGo 0.7.0 or later, so this can raise the NSGo version in your `go.mod`.

## Draw a document

Replace `app.go` with:

```go
package main

import (
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	rich "github.com/nsgo-dev/nsgo-rich"
)

const document = "# Notes\n\n" +
	"Energy and mass are related by $E = mc^2$.\n\n" +
	"$$\nx = \\frac{-b \\pm \\sqrt{b^2 - 4ac}}{2a}\n$$\n\n" +
	"```mermaid\nflowchart LR\n  Write --> Review --> Publish\n```\n"

func Root(cx *core.Scope) core.Node {
	return core.Scroll{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
		core.View{Style: core.Style{Padding: core.All(24), PaddingEnv: core.EnvAll(core.EnvSafeArea)}, Children: []core.Node{
			ui.TextView{Markdown: document, Selectable: true, Plugins: rich.Plugins()},
		}},
	}}
}

func main() { nsgo.Run(Root) }
```

Run it:

```sh
nsgo dev
```

`$…$` sits in its line, `$$…$$` takes a line of its own, and the `mermaid` block becomes a flowchart. Select a formula and copy it to get its TeX and MathML.

## Test it

Formulas and diagrams are canvases with a label, so a test finds them by what they say. Replace `app_test.go` with:

```go
package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestDocumentDraws(t *testing.T) {
	app := nsgotest.Start(t, Root, nsgotest.Environment(core.Environment{Locale: "en-US"}))
	app.WaitUntil(10*time.Second, func() bool {
		v := app.Query("label:E equals m c squared")
		return len(v) == 1 && len(v[0].Ops) > 0
	})
	app.Find("label:Diagram")
}
```

```sh
nsgo test
```

The math font loads in the background, so wait until a formula has drawn (`Ops`) before checking its size or taking a screenshot.

## See the examples

The repository has two apps to run from a checkout:

```sh
go tool nsgo dev examples/formulas
go tool nsgo dev examples/diagrams
```

- [`examples/formulas`](../../../examples/formulas): TeX and Typst formulas, copying and a streamed reply.
- [`examples/diagrams`](../../../examples/diagrams): diagrams in the app's palette and a streamed reply.
