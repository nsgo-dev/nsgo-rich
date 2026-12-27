package tsx_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-tsx/pkg/bundler"
	"github.com/nsgo-dev/nsgo-tsx/pkg/compiler"
	_ "github.com/nsgo-dev/nsgo-tsx/pkg/textview"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	diagramtsx "github.com/nsgo-dev/nsgo-rich/diagram/tsx"
)

func start(t *testing.T, source string) *nsgotest.App {
	t.Helper()
	return nsgotest.Start(t, compiler.App(fstest.MapFS{"App.tsx": {Data: []byte(source)}}, "App.tsx"))
}

func drawnText(v *nsgotest.View) []string {
	var texts []string
	for i := range v.Ops {
		if v.Ops[i].Kind == core.DrawFillText {
			texts = append(texts, v.Drawing.OpText(&v.Ops[i]))
		}
	}
	return texts
}

func TestDiagramSourceFollowsProps(t *testing.T) {
	app := start(t, `import { mount, signal, View } from "nsgo";
import { Diagram } from "nsgo-rich";
function App() {
  const source = signal("flowchart LR\n  A[Start] --> B[Done]");
  return <View>
    <View testID="change" class="w-24 h-10" onPress={() => source.set("flowchart LR\n  A[Changed] --> B[Done]")} />
    <View testID="fail" class="w-24 h-10" onPress={() => source.set("not a diagram")} />
    <Diagram testID="diagram" source={source()} accessibilityLabel="Process" theme={{ surface: "#663399" }} errorClass="font-mono" />
  </View>;
}
mount(App);`)
	check := func(want string) {
		t.Helper()
		v := app.Find("id:diagram")
		if v.Kind != nsgotest.KindCanvas || v.Frame.Size.Width <= 0 || v.Frame.Size.Height <= 0 || !slices.Contains(drawnText(v), want) {
			t.Fatalf("diagram is %v at %+v, drawing %q; want %q", v.Kind, v.Frame.Size, drawnText(v), want)
		}
		if v.Props.Label != "Process" {
			t.Errorf("diagram label = %q", v.Props.Label)
		}
		if !slices.ContainsFunc(v.Ops, func(op core.DrawOp) bool { return op.Kind == core.DrawFillColor && op.Color == core.RGB(0x663399) }) {
			t.Error("diagram does not use the partial theme's surface color")
		}
	}
	check("Start")
	app.Press("id:change")
	check("Changed")
	app.Press("id:fail")
	if v := app.Find("id:diagram"); v.Kind != nsgotest.KindText || v.Text != "not a diagram" {
		t.Fatalf("invalid source shows %+v", v)
	}
	app.Press("id:change")
	check("Changed")
}

func TestTextViewPluginDrawsTheCodeBlock(t *testing.T) {
	const markdown = "Before.\n\n```mermaid\nflowchart LR\n  A[Start] --> B[Done]\n```\n\n```go\nplain code\n```"
	app := start(t, `import { mount } from "nsgo";
import { TextView } from "nsgo/base";
import { Diagram } from "nsgo-rich";
mount(() => <TextView markdown={`+strconv.Quote(markdown)+`}
  plugins={[{ codeLanguage: "mermaid", renderCode: (code) => <Diagram testID="attachment" source={code.code} /> }]} />);`)
	v := app.Find("id:attachment")
	if v.Kind != nsgotest.KindCanvas || !slices.Contains(drawnText(v), "Start") || !slices.Contains(drawnText(v), "Done") {
		t.Fatalf("mermaid attachment shows %v with %q", v.Kind, drawnText(v))
	}
	if !app.Exists("text:Before.") || !app.Exists("text:plain code") {
		t.Fatalf("ordinary content changed: %q", app.Texts())
	}
}

func TestDiagramDeclarations(t *testing.T) {
	if diagramtsx.Module != "nsgo-rich" {
		t.Fatalf("Module = %q; want %q", diagramtsx.Module, "nsgo-rich")
	}
	d := tsx.Declarations()["types/"+diagramtsx.Module+".d.ts"]
	for _, want := range []string{"export declare const Diagram:", "export interface DiagramTheme", "theme?: DiagramTheme", "radius?: number", "strokeWidth?: number", "links?: boolean", "images?: boolean", "selectable?: boolean"} {
		if !strings.Contains(d, want) {
			t.Errorf("diagram declarations lack %q", want)
		}
	}
}

func TestSandboxCanDrawADiagram(t *testing.T) {
	code, err := bundler.Compile(fstest.MapFS{"App.tsx": {Data: []byte(`import { mount } from "nsgo";
import { Diagram } from "nsgo-rich";
mount(() => <Diagram testID="sandbox-diagram" source={"flowchart LR\n  A[Safe] --> B[Drawing]"} />);`)}}, "App.tsx")
	if err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, tsx.Sandboxed("diagram", code, tsx.Sandbox{Modules: []string{diagramtsx.Module}, WebUnisolated: true}))
	if v := app.Find("id:sandbox-diagram"); v.Kind != nsgotest.KindCanvas || !slices.Contains(drawnText(v), "Safe") {
		t.Fatalf("sandbox diagram shows %v with %q", v.Kind, drawnText(v))
	}
}

func TestDiagramDisablesLinksAndImages(t *testing.T) {
	app := start(t, `import { mount } from "nsgo";
import { Diagram } from "nsgo-rich";
const source = 'flowchart LR\n A[Guide] --> B@{ img: "asset:logo.png", w: 48, h: 48 }\n click A "https://example.org/help"';
mount(() => <Diagram testID="guide" source={source} images={false} links={false} />);`)
	v := app.Find("id:guide")
	if !slices.Contains(drawnText(v), "Guide") {
		t.Fatal("missing diagram label")
	}
	for _, op := range v.Ops {
		if op.Kind == core.DrawImage {
			t.Fatal("diagram still draws an image")
		}
	}
	app.PressAt("id:guide", core.Point{X: 20, Y: core.Points(v.Frame.Size.Height / 2)})
	if len(app.OpenedURLs) != 0 {
		t.Fatalf("opened %v", app.OpenedURLs)
	}
}

func TestDiagramSelectable(t *testing.T) {
	app := start(t, `import { mount } from "nsgo";
import { Diagram } from "nsgo-rich";
mount(() => <Diagram testID="sel" source={"flowchart LR\n  A[Start] --> B[Done]"} selectable={true} />);`)
	d := app.Find("id:sel")
	if !d.Props.SelectionArea {
		t.Fatal("TSX Diagram selectable={true} is not a SelectionArea")
	}
	app.SelectTextRange("id:sel", "text:Start", 0, "text:Done", 4)
	app.Key("mod+c")
	if !strings.Contains(app.Clipboard, "Start") || !strings.Contains(app.Clipboard, "Done") {
		t.Fatalf("copied %q, want diagram labels", app.Clipboard)
	}
}
