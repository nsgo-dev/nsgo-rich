package tsx_test

import (
	"strconv"
	"testing"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/compiler"
	_ "github.com/nsgo-dev/nsgo-tsx/pkg/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	_ "github.com/nsgo-dev/nsgo-rich/tsx"
)

func BenchmarkTSXRichRender(b *testing.B) {
	const markdown = "Energy $E=mc^2$ and $\\frac{1}{2}$.\n\n```mermaid\nflowchart LR\n  A[Start] --> B{Check}\n  B -->|ok| C[Done]\n```"
	src := `import { mount, signal, View } from "nsgo";
import { TextView } from "nsgo/base";
import { Formula, Diagram } from "nsgo-rich";
function App() {
  const n = signal(0);
  return <View>
    <View testID="bump" class="w-10 h-10" onPress={() => n.set(n() + 1)} />
    <TextView markdown={"Turn " + n() + "\n\n" + ` + strconv.Quote(markdown) + `}
      plugins={[
        { renderMath: (math) => <Formula testID="formula" source={math.tex} display={math.display} /> },
        { codeLanguage: "mermaid", renderCode: (code) => <Diagram testID="diagram" source={code.code} /> },
      ]} />
  </View>;
}
mount(App);`
	app := nsgotest.Start(b, compiler.App(fstest.MapFS{"App.tsx": {Data: []byte(src)}}, "App.tsx"),
		nsgotest.Size(640, 800), nsgotest.Environment(core.Environment{Locale: "en-US"}))
	app.WaitUntil(10*time.Second, func() bool {
		fs := app.QueryMounted("id:formula")
		ds := app.QueryMounted("id:diagram")
		return len(fs) >= 1 && len(fs[0].Ops) > 0 && len(ds) >= 1 && len(ds[0].Ops) > 0
	})
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		app.Press("id:bump")
	}
}
