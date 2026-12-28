---
title: 图表
description: 显示 Mermaid 图表，设置颜色，添加图标和链接，以及设置辅助技术读出的名称。
group: 指南
order: 22
---

`diagram.View` 可以在应用的任意位置显示 Mermaid 图表：

```go
import "github.com/nsgo-dev/nsgo-rich/diagram"

diagram.View{Source: "flowchart LR\n  A[Draft] --> B{Review}\n  B -->|yes| C[Publish]"}
```

- 图表适应容器的宽度，空间较窄时宽流程图改为纵向排列。
- `SourceFunc` 跟随 signal，`FontSize` 设置标签的字号，默认是 16。
- Markdown 里的图表用[文本视图](text-views.md)的插件。

## 图表类型

图表由 [limu](https://limu.firede.com/) 读取和排版：

- **流程**：流程图、泳道图、时序图、状态图、用户旅程图、事件建模
- **结构**：类图、实体关系图、C4、架构图、块图、需求图、用例图
- **计划**：甘特图、时间线、看板、Git 图
- **数据**：饼图、XY 图、象限图、雷达图、桑基图、矩形树图、韦恩图
- **思路**：思维导图、树形视图、石川图、Cynefin、Wardley 地图
- **格式**：数据包图、铁路图

它的网站有每种类型的示例。

## 跟随应用的颜色

图表随应用切换浅色或深色。`diagram` 不读取 `ui` 的调色板，所以要用 `ThemeFunc` 对应颜色：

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

- 调色板或外观变化时，图表就地换色。
- 留空（零值）的字段保持默认外观，所以主题可以只设置一种颜色。
- 颜色固定，或使用 `core.ColorAccent` 这样的语义颜色时，改用 `Theme`。两者只能设置一个。

图表的画布保持透明。将 `Theme.Background` 设为 `core.Transparent`，连线标签的底色也会透明。这时，填充色上的标签和线条原本取主题背景色的地方会改用当前外观的默认背景色，因此仍然可见。

## 添加图标和图片

`Icons` 为图表里用到的图标名称提供 SVG：

```go
diagram.View{
	Source: "flowchart LR\n  A[fa:fa-car Drive] --> B[Arrive]",
	Icons:  map[string]*core.SVG{"fa:fa-car": car},
}
```

- `car` 来自 `core.ParseSVG`，或 `lucide` 这样的图标包。
- 没有内置图标。名称没有对应的 SVG 时，不显示图标。
- Mermaid 的 `img` 形状可以加载 `http`、`https`、`asset`、`file` 和 `blob` 地址。

## 将图表保存为文件

`SVG` 将图表写成文档，`Drawing` 则记录图表，由 `RenderDrawing` 生成图片：

```go
v := diagram.View{Source: source}
document, err := v.SVG(cx)

drawing, size, err := v.Drawing(cx)
cx.RenderDrawing(drawing, size, 2, func(img image.Image, err error) { /* 将 img 编码为 PNG */ })
```

- 两者都使用图表的自然尺寸和颜色，并带有主题的背景色。
- 文档里的标签使用 Arial 或同样宽度的字体，因此在其他电脑上看起来一样。文档不含图标。
- `Drawing` 使用平台字体并绘制图标。图表加载并按空间缩放的图片不会画出。

## 添加链接和提示

Mermaid 的 `click` 把节点变成链接，还可以带一段提示：

```text
flowchart LR
  A[Guide] --> B[Reference]
  click A "https://nsgo.dev/" "Open the guide"
```

按下节点会由系统打开地址。在桌面上，指针停留在节点上时显示提示。

只读预览可以在视图上单独或同时设置这两个选项。文本视图插件返回的视图也适用。

```go
diagram.View{Source: source, NoLinks: true, NoImages: true}
```

`NoLinks` 禁止点击打开链接。`NoImages` 跳过图表源码中指定图片的测量和绘制，包括相对路径。应用提供的 `Icons` 仍会显示。

## 选择和复制标签文本

在 `diagram.View` 上设置 `Selectable` 后，用户可以通过 NSGo 的原生文本选择、快捷键和右键菜单，拖选并复制节点标签、连线标签、标题等图表文本：

```go
diagram.View{Source: source, Selectable: true}
```

当图表位于外层可选择的 `core.View` 中时，选区会与周围文本连成一体，同时保留链接点击和悬停提示。

## 设置辅助技术读出的内容

图表会读出 Mermaid 里的标题和描述：

```text
flowchart LR
  accTitle: Sign in
  accDescr: How a user signs in
  A[Form] --> B[Home]
```

设置 `Label` 可以换成别的内容。两者都没有时，中文界面读作“图表”。

## 处理错误

无法解析的图表以文本显示源码，样式由 `ErrorClass` 和 `ErrorStyle` 决定；插件使用等宽字体。
