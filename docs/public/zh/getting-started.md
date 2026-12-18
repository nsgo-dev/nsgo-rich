---
title: 快速开始
description: 把 NSGo Rich 加进应用，画出公式和图表，并为它们写测试。
group: 入门
order: 10
---

你需要一个 NSGo 应用。没有的话，先按 [NSGo 的环境准备](https://nsgo.dev/zh/docs/getting-started/)操作，再运行：

```sh
nsgo init -module example.com/notes notes
cd notes
```

## 添加模块

```sh
go get github.com/nsgo-dev/nsgo-rich
```

NSGo Rich 需要 NSGo 0.7.0 或更高版本，所以 `go.mod` 里的 NSGo 版本可能随之升高。

## 画一篇文档

把 `app.go` 换成：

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

运行它：

```sh
nsgo dev
```

`$…$` 留在所在的行里，`$$…$$` 单独成行，`mermaid` 代码块变成流程图。选中一个公式并复制，就能得到它的 TeX 和 MathML。

## 写测试

公式和图表都是带标签的画布，测试可以按读出的内容找到它们。把 `app_test.go` 换成：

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

数学字体在后台加载，所以检查公式的尺寸或截图之前，要先等它画出来（`Ops` 不为空）。

## 看示例

存储库里有两个应用，可以在检出目录里运行：

```sh
go tool nsgo dev examples/formulas
go tool nsgo dev examples/diagrams
```

- [`examples/formulas`](../../../examples/formulas)：TeX 和 Typst 公式、复制，以及一条流式回复。
- [`examples/diagrams`](../../../examples/diagrams)：使用应用调色板的图表，以及一条流式回复。
