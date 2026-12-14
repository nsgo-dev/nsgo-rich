---
title: TSX
description: Use Formula and Diagram in an NSGo TSX app.
group: Guides
order: 24
---

Import the `tsx` package for its effect in the Go host, next to [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx)'s `pkg/textview` or `pkg/ui`:

```go
import _ "github.com/nsgo-dev/nsgo-rich/tsx"
```

Then import both components from `"nsgo-rich"`:

```tsx
import { View } from "nsgo";
import { Diagram, Formula } from "nsgo-rich";

<View class="p-6 gap-4">
  <Formula source="E = mc^2" display />
  <Diagram source={"flowchart LR\n  A[Draft] --> B[Publish]"} />
</View>
```

`go tool nsgo check` writes their types to `.nsgo/types/nsgo-rich.d.ts`.

[NSGo TSX](https://nsgo.dev/tsx/) explains how to set up a TSX app.

## Register one component

Import only its package, and the app links only its renderer:

```go
import _ "github.com/nsgo-dev/nsgo-rich/formula/tsx" // Formula
import _ "github.com/nsgo-dev/nsgo-rich/diagram/tsx" // Diagram
```

## Draw them in a text view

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

## Props

Both take the usual styling props, `errorClass` and `accessibilityLabel`. Each prop does what its field does in [Formulas](formulas.md) and [Diagrams](diagrams.md).

| Component | Prop | Value |
| --- | --- | --- |
| `Formula` | `source` | The formula, without its `$` |
| `Formula` | `dialect` | `"tex"`, the default, or `"typst"` |
| `Formula` | `display` | Set it for a formula on a line of its own |
| `Formula` | `streaming` | Set it while the source is [still arriving](streaming.md#formulas) |
| `Formula` | `onHit`, `diagnostics` | [Follow the pointer](formulas.md#follow-the-pointer) |
| `Diagram` | `source` | The Mermaid text |
| `Diagram` | `fontSize` | The size of the labels |
| `Diagram` | `theme` | The colors to change, such as `{ surface: "#663399" }` |
| `Diagram` | `icons` | SVGs by icon name |
| `Diagram` | `links`, `images` | Set either to `false` to disable opening links or loading images from the diagram |

`Formula` always uses the built-in math font.

## Use them in a sandbox

A sandboxed bundle may import `"nsgo-rich"` only when its sandbox lists the module:

```go
tsx.Sandboxed("notes", code, tsx.Sandbox{Modules: []string{"nsgo-rich"}})
```
