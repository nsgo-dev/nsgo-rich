package diagram

import (
	"encoding/base64"
	"math"
	"runtime"
	"testing"
	"time"

	_ "github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func mediaSVG(t *testing.T, fill string) *core.SVG {
	t.Helper()
	svg, err := core.ParseSVG([]byte(`<svg viewBox="0 0 24 24"><path fill="` + fill + `" d="M0 0 H24 V24 H0 Z"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	return svg
}

// Layout caches distinguish icon availability, while each view draws its own documents.
func TestDiagramIconsUseTheAppsSet(t *testing.T) {
	source := `flowchart LR
 A[fa:fa-car Drive] --> B@{ icon: "fa:fa-car", form: "square", label: "Car" }`
	red, blue := core.RGB(0xe13723), core.RGB(0x2347e1)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{
			View{TestID: "missing", Source: source},
			View{TestID: "red", Source: source, NoImages: true, Icons: map[string]*core.SVG{"fa:fa-car": mediaSVG(t, "#e13723")}},
			View{TestID: "blue", Source: source, Icons: map[string]*core.SVG{"fa:fa-car": mediaSVG(t, "#2347e1"), "fa:fa-missing": nil}},
			View{TestID: "current", Source: source, Icons: map[string]*core.SVG{"fa:fa-car": mediaSVG(t, "currentColor")}, Theme: &Theme{Text: red}},
		}}
	}, nsgotest.Size(800, 900))
	for _, id := range []string{"red", "blue", "current"} {
		v := app.Find("id:" + id)
		if v.Kind != nsgotest.KindCanvas {
			t.Fatalf("%s: diagram did not parse", id)
		}
	}
	count := func(id string, c core.Color) int {
		n := 0
		for _, f := range iconFills(app, id) {
			if f == c {
				n++
			}
		}
		return n
	}
	ok := func() bool {
		return count("missing", red) == 0 && count("red", red) == 2 && count("blue", blue) == 2 && count("blue", red) == 0 && count("current", red) == 2
	}
	if runtime.GOOS == "js" {
		// The browser decodes the icons after the first frame.
		app.WaitUntil(10*time.Second, ok)
	} else if !ok() {
		t.Fatalf("inline/node icons missing or documents leaked between cached layouts: missing=%v red=%v blue=%v current=%v", iconFills(app, "missing"), iconFills(app, "red"), iconFills(app, "blue"), iconFills(app, "current"))
	}
	if app.Find("id:red").Frame.Size.Width <= app.Find("id:missing").Frame.Size.Width {
		t.Error("an available inline icon reserves no room")
	}
	app.Screenshot("diagram-icons")
}

// iconFills are the colors the diagram's icons are filled with. The browser draws an SVG whole, as an image with no fills to read, so on the web they are the pixels at the icons' middles.
func iconFills(app *nsgotest.App, id string) []core.Color {
	v := app.Find("id:" + id)
	if runtime.GOOS != "js" {
		return fills(v)
	}
	img := app.Capture()
	at, scale := v.WindowFrame().Origin, float32(img.Bounds().Dx())/800
	var out []core.Color
	for _, op := range v.Ops {
		if op.Kind == core.DrawImage {
			x, y := float32(at.X)+op.X+op.W/2, float32(at.Y)+op.Y+op.H/2
			r, g, b, _ := img.At(int(x*scale), int(y*scale)).RGBA()
			out = append(out, core.RGB(r>>8<<16|g>>8<<8|b>>8))
		}
	}
	return out
}

// Image pictures use the canvas image loader, with the node's fit or stretch geometry.
func TestDiagramImagesLoadAndFit(t *testing.T) {
	data, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAFAAAAAoCAIAAADmAupWAAAASElEQVR4nO3PwRAAAAgAsFyCCCF/hEyyqM/uJrCYyhfZ8yKEhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYVvLal8xmLAbnkGAAAAAElFTkSuQmCC")
	if err != nil {
		t.Fatal(err)
	}
	uri := pictureFixture(t, data)
	var source *core.Signal[string]
	code := func(extra string) string {
		return `flowchart LR
 A@{ img: "` + uri + `", w: 80, h: 80, constraint: "on", label: "Fitted" } --> B@{ img: "` + uri + `", w: 80, h: 80, label: "Stretched" }` + extra
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		source = core.NewSignal(cx, code(""))
		return View{TestID: "images", SourceFunc: source.Get}
	}, nsgotest.Size(800, 600), func(a *nsgotest.App) { a.ImageSizes = map[string]core.Size{uri: {Width: 80, Height: 40}} })
	images := func() []core.DrawOp {
		var out []core.DrawOp
		for _, op := range app.Find("id:images").Ops {
			if op.Kind == core.DrawImage {
				out = append(out, op)
			}
		}
		return out
	}
	app.WaitUntil(5*time.Second, func() bool { return len(images()) == 2 })
	ops := images()
	d := app.Find("id:images").Drawing
	if d.Image(&ops[0]).URI != uri || d.Image(&ops[1]).URI != uri || math.Abs(float64(ops[0].W-80)) > 0.01 || math.Abs(float64(ops[0].H-40)) > 0.01 || math.Abs(float64(ops[1].W-80)) > 0.01 || math.Abs(float64(ops[1].H-80)) > 0.01 {
		t.Fatalf("fit/stretch image operations: %+v", ops)
	}
	app.Screenshot("diagram-images")
	app.Post(func() { source.Set("flowchart LR\n A[No image]") })
	app.Settle()
	if len(images()) != 0 {
		t.Error("replacing source retained the old pictures")
	}
	app.Post(func() { source.Set(code("")) })
	app.Settle()
	app.WaitUntil(5*time.Second, func() bool { return len(images()) == 2 })
}

// A read-only preview and an interactive view can show the same diagram.
// Exercise both orders so a cache hit cannot restore or drop a capability.
func TestDiagramLinkAndImageOptions(t *testing.T) {
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		m := newMeasurer(cx)
		views := []View{{}, {NoLinks: true}, {NoImages: true}, {NoLinks: true, NoImages: true}}
		for i, uri := range []string{"../picture.png", "file:///picture.png", "https://example.org/picture.png"} {
			source := `flowchart LR
 A[Start] --> B@{ img: "` + uri + `", w: 80, h: 80, constraint: "on" }
 B --> C@{ img: "` + uri + `", w: 80, h: 80 }
 click A "https://example.org/help"`
			for j := range views {
				v := views[j]
				if i%2 == 1 {
					v = views[len(views)-1-j]
				}
				for _, width := range []float64{0, 240} {
					l := v.lay(source, 16, width, m, nil, "")
					if l.err != nil {
						t.Error(l.err)
						continue
					}
					var linked, fitted, stretched bool
					for _, it := range l.scene.Items {
						linked = linked || it.Link != ""
						if p := it.Picture; p != nil && p.Image != "" {
							fitted = fitted || p.Fit
							stretched = stretched || !p.Fit
						}
					}
					if linked != !v.NoLinks || fitted != !v.NoImages || stretched != !v.NoImages {
						t.Errorf("%s width %g NoLinks=%t NoImages=%t got link=%t fit=%t stretch=%t", uri, width, v.NoLinks, v.NoImages, linked, fitted, stretched)
					}
				}
			}
		}
		return core.View{}
	})
}
