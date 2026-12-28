---
title: Diagrams
description: Show Mermaid diagrams, color them, add icons and links, and name them for assistive technology.
group: Guides
order: 22
---

`diagram.View` shows a Mermaid diagram anywhere in an app:

```go
import "github.com/nsgo-dev/nsgo-rich/diagram"

diagram.View{Source: "flowchart LR\n  A[Draft] --> B{Review}\n  B -->|yes| C[Publish]"}
```

- It fits the width of its container. A wide flowchart turns to run down when there is little room.
- `SourceFunc` follows signals, and `FontSize` sets the size of the labels, 16 by default.
- For diagrams in Markdown, use the plugin in a [text view](text-views.md).

## Diagram types

[limu](https://limu.firede.com/) reads and lays out the diagrams:

- **Flows**: flowchart, swimlane, sequence, state, user journey, event modeling
- **Structure**: class, entity relationship, C4, architecture, block, requirement, use case
- **Plans**: Gantt, timeline, kanban, Git graph
- **Charts**: pie, XY chart, quadrant, radar, Sankey, treemap, Venn
- **Ideas**: mind map, tree view, Ishikawa, Cynefin, Wardley map
- **Formats**: packet, railroad

Its site has examples of each.

## Follow your app's colors

Diagrams are light or dark as the app shows. `diagram` does not read `ui`'s palette, so map its colors with `ThemeFunc`:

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

- A change of palette or appearance recolors the diagram in place.
- Fields left zero keep the default look, so a theme may set one color.
- For fixed colors, or semantic ones such as `core.ColorAccent`, set `Theme` instead. Set only one of the two.

The diagram leaves the canvas clear. Set `Theme.Background` to `core.Transparent` to keep the patches behind edge labels clear too. Labels and lines on fills then use the appearance's default background where they would use the theme's, so they stay visible.

## Add icons and pictures

`Icons` gives SVGs to the icon names a diagram uses:

```go
diagram.View{
	Source: "flowchart LR\n  A[fa:fa-car Drive] --> B[Arrive]",
	Icons:  map[string]*core.SVG{"fa:fa-car": car},
}
```

- `car` comes from `core.ParseSVG`, or from an icon package such as `lucide`.
- No icon is built in. A name without an SVG is left out.
- Mermaid's `img` shapes load `http`, `https`, `asset`, `file` and `blob` addresses.

## Save a diagram as a file

`SVG` writes a diagram as a document, and `Drawing` records it for `RenderDrawing` to make a picture of:

```go
v := diagram.View{Source: source}
document, err := v.SVG(cx)

drawing, size, err := v.Drawing(cx)
cx.RenderDrawing(drawing, size, 2, func(img image.Image, err error) { /* encode img as PNG */ })
```

- Both have the diagram's natural size and its colors, over the theme's background.
- The labels of the document are set in Arial or a font as wide, so it looks the same on another computer. It has no icons.
- `Drawing` uses the platform's font and draws icons. It leaves out pictures the diagram loads and fits to their room.

## Add links and tooltips

Mermaid's `click` makes a node a link, with an optional tooltip:

```text
flowchart LR
  A[Guide] --> B[Reference]
  click A "https://nsgo.dev/" "Open the guide"
```

Pressing the node opens the address with the system. On desktops, the tooltip shows when the pointer rests on it.

For a read-only preview, set either or both options on the view, including one returned by a text view plugin.

```go
diagram.View{Source: source, NoLinks: true, NoImages: true}
```

`NoLinks` keeps a press from opening an address. `NoImages` skips measuring and drawing images from the source, including relative paths. The app's `Icons` still draw.

## Select and copy labels

Set `Selectable` on `diagram.View` to let users drag-select and copy text from node labels, edge labels, titles and other diagram text through NSGo's native selection, keyboard shortcuts and context menus:

```go
diagram.View{Source: source, Selectable: true}
```

When placed inside an enclosing selectable `core.View`, selections flow across surrounding text and diagram labels together. Links and hover tooltips stay active.

## Set what assistive technology reads

A diagram reads its Mermaid title and description:

```text
flowchart LR
  accTitle: Sign in
  accDescr: How a user signs in
  A[Form] --> B[Home]
```

`Label` reads something else in their place. With neither, it reads "Diagram".

## Handle errors

A diagram that does not parse shows its source as text. `ErrorClass` and `ErrorStyle` style that text; the plugin uses the monospaced font.
