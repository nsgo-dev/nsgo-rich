---
title: TSX
description: 在 NSGo TSX 应用里使用 Formula 和 Diagram。
group: 指南
order: 24
---

在 Go 宿主中以副作用方式导入 `tsx` 包，与 [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx) 的 `pkg/textview` 或 `pkg/ui` 并列：

```go
import _ "github.com/nsgo-dev/nsgo-rich/tsx"
```

然后从 `"nsgo-rich"` 导入两个组件：

```tsx
import { View } from "nsgo";
import { Diagram, Formula } from "nsgo-rich";

<View class="p-6 gap-4">
  <Formula source="E = mc^2" display />
  <Diagram source={"flowchart LR\n  A[Draft] --> B[Publish]"} />
</View>
```

`go tool nsgo check` 把它们的类型写入 `.nsgo/types/nsgo-rich.d.ts`。

怎样搭建 TSX 应用，见 [NSGo TSX](https://nsgo.dev/zh/tsx/)。

## 只注册一个组件

只导入它的包，应用就只链接它的渲染器：

```go
import _ "github.com/nsgo-dev/nsgo-rich/formula/tsx" // Formula
import _ "github.com/nsgo-dev/nsgo-rich/diagram/tsx" // Diagram
```

## 在文本视图里绘制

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

## 属性

两者都接受常用的样式属性、`errorClass` 和 `accessibilityLabel`。每个属性的作用与[公式](formulas.md)和[图表](diagrams.md)中的对应字段相同。

| 组件 | 属性 | 值 |
| --- | --- | --- |
| `Formula` | `source` | 不带 `$` 的公式 |
| `Formula` | `dialect` | `"tex"`（默认）或 `"typst"` |
| `Formula` | `display` | 公式单独成行时设置 |
| `Formula` | `streaming` | 源码[还在接收](streaming.md#公式)时设置 |
| `Formula` | `onHit`、`diagnostics` | [响应指针](formulas.md#响应指针) |
| `Diagram` | `source` | Mermaid 文本 |
| `Diagram` | `fontSize` | 标签的字号 |
| `Diagram` | `theme` | 要更改的颜色，如 `{ surface: "#663399" }` |
| `Diagram` | `icons` | 各图标名称对应的 SVG |
| `Diagram` | `links`、`images` | 设为 `false` 可分别禁止打开图中链接、加载图中图片 |

`Formula` 始终使用内置的数学字体。

## 在沙箱中使用

沙箱中的代码包只有在沙箱列出 `"nsgo-rich"` 时才能导入它：

```go
tsx.Sandboxed("notes", code, tsx.Sandbox{Modules: []string{"nsgo-rich"}})
```
