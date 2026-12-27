package tsx_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	_ "github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo-tsx/pkg/bundler"
	"github.com/nsgo-dev/nsgo-tsx/pkg/compiler"
	_ "github.com/nsgo-dev/nsgo-tsx/pkg/textview"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	richtsx "github.com/nsgo-dev/nsgo-rich/tsx"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func start(t *testing.T, source string) *nsgotest.App {
	t.Helper()
	view := compiler.App(fstest.MapFS{"App.tsx": {Data: []byte(source)}}, "App.tsx")
	return nsgotest.Start(t, view, nsgotest.Environment(core.Environment{Locale: "en-US"}))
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

func waitForCanvas(t *testing.T, app *nsgotest.App, selector string) *nsgotest.View {
	t.Helper()
	app.WaitUntil(10*time.Second, func() bool {
		views := app.QueryMounted(selector)
		return len(views) == 1 && views[0].Kind == nsgotest.KindCanvas && len(views[0].Ops) > 0
	})
	return app.FindMounted(selector)
}

func TestDeclarationsIncludeFormulaAndDiagram(t *testing.T) {
	if richtsx.Module != "nsgo-rich" {
		t.Fatalf("Module = %q; want %q", richtsx.Module, "nsgo-rich")
	}
	d := tsx.Declarations()["types/"+richtsx.Module+".d.ts"]
	for _, want := range []string{
		"export declare const Formula:",
		"export type FormulaDialect =",
		"export declare const Diagram:",
		"export interface DiagramTheme",
		"theme?: DiagramTheme",
		"dialect?: FormulaDialect",
	} {
		if !strings.Contains(d, want) {
			t.Errorf("nsgo-rich.d.ts lacks %q", want)
		}
	}
	if n := strings.Count(d, "export declare const Formula:"); n != 1 {
		t.Errorf("Formula exported %d times; want 1", n)
	}
	if n := strings.Count(d, "export declare const Diagram:"); n != 1 {
		t.Errorf("Diagram exported %d times; want 1", n)
	}
	if strings.Contains(d, "FormulaRenderer") {
		t.Error("formula renderer configuration leaked into TSX props")
	}
}

func TestFormulaAndDiagramTogetherInTSX(t *testing.T) {
	const markdown = "Energy $E=mc^2$.\n\n```mermaid\nflowchart LR\n  A[Start] --> B[Done]\n```"
	app := start(t, `import { mount } from "nsgo";
import { TextView } from "nsgo/base";
import { Formula, Diagram } from "nsgo-rich";
mount(() => <TextView markdown={`+strconv.Quote(markdown)+`}
  plugins={[
    { renderMath: (math) => <Formula testID="formula" source={math.tex} display={math.display} /> },
    { codeLanguage: "mermaid", renderCode: (code) => <Diagram testID="diagram" source={code.code} /> },
  ]} />);`)

	formulaView := waitForCanvas(t, app, "id:formula")
	if formulaView.Props.Label != "E equals m c squared" {
		t.Fatalf("formula label = %q; want %q", formulaView.Props.Label, "E equals m c squared")
	}
	diagramView := waitForCanvas(t, app, "id:diagram")
	if texts := drawnText(diagramView); !slices.Contains(texts, "Start") || !slices.Contains(texts, "Done") {
		t.Fatalf("diagram drew %q; want Start and Done", texts)
	}
}

func TestSandboxCanUseFormulaAndDiagram(t *testing.T) {
	code, err := bundler.Compile(fstest.MapFS{"App.tsx": {Data: []byte(`import { mount, View } from "nsgo";
import { Formula, Diagram } from "nsgo-rich";
mount(() => <View>
  <Formula testID="sandbox-formula" source="x^2" />
  <Diagram testID="sandbox-diagram" source={"flowchart LR\n  A[Safe] --> B[Drawing]"} />
</View>);`)}}, "App.tsx")
	if err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, tsx.Sandboxed("rich", code, tsx.Sandbox{Modules: []string{richtsx.Module}, WebUnisolated: true}),
		nsgotest.Environment(core.Environment{Locale: "en-US"}))
	if label := waitForCanvas(t, app, "id:sandbox-formula").Props.Label; label != "x squared" {
		t.Fatalf("sandbox formula label = %q; want %q", label, "x squared")
	}
	if texts := drawnText(waitForCanvas(t, app, "id:sandbox-diagram")); !slices.Contains(texts, "Safe") {
		t.Fatalf("sandbox diagram drew %q; want Safe", texts)
	}
}
