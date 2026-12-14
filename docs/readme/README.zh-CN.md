<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../../.github/banner/zh-dark.webp">
    <source media="(prefers-color-scheme: light)" srcset="../../.github/banner/zh-light.webp">
    <img alt="NSGo Rich" src="../../.github/banner/zh-light.webp" width="100%">
  </picture>
</p>

<p align="center">
  <a href="../../README.md">English</a> |
  <strong>简体中文</strong>
</p>

<p align="center">
  <a href="https://pkg.go.dev/github.com/nsgo-dev/nsgo-rich"><img alt="Go 参考文档" src="https://pkg.go.dev/badge/github.com/nsgo-dev/nsgo-rich.svg"></a>
  <a href="../../LICENSE"><img alt="许可证" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
</p>

<p align="center">
  <a href="https://github.com/oneo-me"><img alt="GitHub" src="https://img.shields.io/badge/GitHub-oneo--me-181717?logo=github&logoColor=white"></a>
  <a href="https://oneo.me"><img alt="博客" src="https://img.shields.io/badge/%E5%8D%9A%E5%AE%A2-oneo.me-0969da"></a>
  <a href="https://x.com/oneo666"><img alt="X" src="https://img.shields.io/badge/X-%40oneo666-000000?logo=x&logoColor=white"></a>
  <a href="https://github.com/sponsors/oneo-me"><img alt="GitHub 赞助" src="https://img.shields.io/badge/GitHub%20%E8%B5%9E%E5%8A%A9-ea4aaa?logo=githubsponsors&logoColor=white"></a>
</p>

<p align="center">
  为 <a href="https://github.com/nsgo-dev/nsgo">NSGo</a> 应用提供原生数学公式和 Mermaid 图表插件，应用只链接实际导入的那一个。
</p>

## 功能

- **数学公式（`formula`）**：支持 TeX 和 Typst，由 [Untie](https://github.com/caelyreth/untie) 排版，用 New Computer Modern Math 字体绘制。
  - 行内公式落在文本基线上，行间公式单独成行；公式跟随文本字号和颜色，过宽时在关系符处换行。
  - 辅助技术用英文或中文读出公式，复制时得到 TeX 和 Presentation MathML。
- **Mermaid 图表（`diagram`）**：支持 Pele 能画的所有图表类型，由 [limu](https://github.com/firede/limu) 用平台字体排版。
  - 流程图、时序图、类图、状态图、实体关系图、甘特图、饼图、思维导图、时间线等，随应用切换浅色或深色。
  - 按下带链接的元素会打开链接，指针停留时显示提示，容器较窄时宽流程图改为纵向排列。

各项功能的详细用法见[指南](../public/zh/index.md)。

## 安装

```sh
go get github.com/nsgo-dev/nsgo-rich
```

### 链接隔离

`formula` 与 `diagram` 互不导入，应用只会链接实际导入的渲染器：

- 需要**同时使用**两种插件时，导入根包 `github.com/nsgo-dev/nsgo-rich`（`rich`）。
- 仅需公式时，单独导入 `github.com/nsgo-dev/nsgo-rich/formula`，只链接 Untie 和内嵌的 1.4 MB 数学字体，不会链接 `limu`。
- 仅需图表时，单独导入 `github.com/nsgo-dev/nsgo-rich/diagram`，只链接 `limu`，不会链接 Untie 或数学字体。

## 在 TextView 中使用

传入 `rich.Plugins()`，即可同时渲染数学公式（`$…$`、`$$…$$`、`\(…\)`、`\[…\]`）和 `mermaid` 代码块：

```go
import (
	"github.com/nsgo-dev/nsgo/base/textview"

	rich "github.com/nsgo-dev/nsgo-rich"
)

textview.TextView{Markdown: source, Plugins: rich.Plugins()}
```

或者按需只导入其中之一：

```go
import (
	"github.com/nsgo-dev/nsgo/base/textview"

	"github.com/nsgo-dev/nsgo-rich/diagram"
	"github.com/nsgo-dev/nsgo-rich/formula"
)

textview.TextView{Markdown: source, Plugins: []textview.Plugin{formula.Plugin()}}
textview.TextView{Markdown: source, Plugins: []textview.Plugin{diagram.Plugin()}}
```

`ui.TextView` 也有同样的 `Plugins` 字段，`textview.Provide` 可以把插件提供给某个作用域下的所有文本视图。设置 `StreamingCaret` 后，仍在流式输出的 `mermaid` 代码块在完整之前显示为代码。复制时得到带围栏的源码，解析失败的图表显示其源码。

`formula.Plugin()` 使用默认渲染器；`formula.NewRenderer(formula.Fonts{…})` 用你自己的数学字体、文本字体和后备字体创建渲染器，它的 `Plugin()` 方法用这些字体排版。

## 独立视图

- **`formula.View`**：在任意位置显示公式——`Source` 是 `Dialect`（`formula.TeX` 或 `formula.Typst`）写的公式，`Display` 表示单独成行的行间公式。
- **`diagram.View`**：在任意位置显示图表，按容器宽度排版。`Icons` 把 `"fa:fa-car"` 这样的 Mermaid 名称映射到 `*core.SVG` 文档，`Label` 覆盖辅助技术读出的内容。静态预览可设置 `NoLinks` 和 `NoImages`，这样不会打开链接或加载图中指定的图片。

## 跟随 ui 调色板

`diagram` 包本身不读取 `ui` 的颜色。要用你的调色板绘制图表，就在自己的插件里返回带 `ThemeFunc` 的 `diagram.View`。画布绘制时才读取这个函数，所以调色板或外观变化时图表会就地换色；留空（零值）的颜色保持默认。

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

## 流式输出

回复流式输出时，公式的源码常常还不完整。给 `formula.View` 设置 `StreamingFunc`，它会显示目前能解析的部分，而不把尚未到达的部分标成错误；函数返回 false 后，剩下的错误才显示出来，视图不会重建：

```go
streamingMath := textview.Plugin{RenderMath: func(cx *core.Scope, m textview.Math) core.Node {
	return formula.View{Source: m.TeX, Display: m.Display, StreamingFunc: streaming.Get}
}}

ui.TextView{MarkdownFunc: reply.Get, Options: textview.Options{Streaming: true}, Plugins: []textview.Plugin{streamingMath}}
```

## 将公式复制为 MathML 和 TeX

在可选择的文本视图里选中并复制一个公式，剪贴板会得到纯文本（用 `$` 或 `$$` 包住的 TeX）、Presentation MathML（`application/mathml+xml`）和源码（`text/x-tex`）。用 `formula.Copy(cx, source, dialect, display)` 可以自己复制公式，Typst 公式写入 `text/x-typst`；`formula.MathML` 和 `formula.ClipboardItem` 不经过剪贴板，直接给出同样的内容。平台只能写纯文本时，复制得到源码。

## TSX

在 Go 宿主中以副作用方式导入 `tsx` 包，与 [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx) 的 `pkg/textview` 或 `pkg/ui` 并列。两个组件统一注册到 TSX 模块 `"nsgo-rich"`，`go tool nsgo check` 会把宿主实际注册的组件类型写入 `.nsgo/types/nsgo-rich.d.ts`：

```go
// 同时注册 Formula 和 Diagram：
import _ "github.com/nsgo-dev/nsgo-rich/tsx"

// 或按需单独注册：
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

- `Formula` 接受 `source`、`dialect`（`"tex"` 或 `"typst"`，类型为 `FormulaDialect`）、`display`、`streaming`、`accessibilityLabel` 和常用的样式属性，使用默认渲染器。
- `Diagram` 接受 `source`、`fontSize`、部分 `theme`（`DiagramTheme`）、`icons`、`links`、`images`、`accessibilityLabel` 和常用的样式属性。
- 沙箱中的代码包只有在其 `tsx.Sandbox` 的 `Modules` 列出 `"nsgo-rich"` 时才能导入该模块。

## 平台

| 平台 | 公式与图表的运行方式 | CI 检查 |
| --- | --- | --- |
| macOS、Windows、Linux | 在应用中运行；公式字体在主线程之外解析 | 在 macOS 上运行无头测试和原生测试 |
| iOS、iPadOS、Android | 在应用中运行，与桌面相同 | vet 检查 |
| watchOS | 在应用中运行，经 SwiftUI 和 Core Graphics 的画布宿主绘制 | vet 检查 |
| Web | 图表在页面中绘制；公式在专用的 Web Worker（`nsgo-worker.js`，由 nsgo 工具写在应用旁边）中排版，浏览器没有 `Worker` 时回退到页面中 | 在 Chrome 中测试 |
| 鸿蒙、微信小程序 | 在应用自己的 WebAssembly 实例中 | vet 检查 |

在 Web 上，公式 Worker 复用页面已编译的 Wasm 模块，不会重新下载或编译；页面从其他源加载应用时，改从 `Blob` 启动 Worker。字体加载完成前，公式显示为一个空的 em 方块。

## 示例

- [`examples/formulas`](../../examples/formulas)：展示含行内和行间公式的文档、一个复制为 MathML 的 Typst 公式，以及一条流式输出公式的聊天回复。
- [`examples/diagrams`](../../examples/diagrams)：展示一份图表跟随 `ui` 调色板的文档，以及一条流式输出图表的聊天回复。

```sh
go tool nsgo dev examples/formulas
go tool nsgo dev examples/diagrams
```

## 开发

在存储库根目录运行；包之间的边界见 [ARCHITECTURE.md](../../ARCHITECTURE.md)。

```sh
go tool nsgo check
go tool nsgo test
go tool nsgo test -target macos
go tool nsgo test -target web
go tool nsgo check -target all
```

## 许可证

Apache License 2.0；见 [LICENSE](../../LICENSE) 和 [NOTICE](../../NOTICE)，后者注明了 Untie（MIT 或 Apache 2.0）及其 MyGo 适配、limu（MIT）与 Pele（MIT），以及采用 GUST Font License 的 New Computer Modern Math（[formula/fonts/LICENSE](../../formula/fonts/LICENSE)）。
