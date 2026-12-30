// Package diagram draws Mermaid diagrams natively, with limu (github.com/firede/limu), which reads every diagram type Pele, the Obsidian team's Mermaid renderer, draws and lays it out: flowcharts, sequence, class, state and entity relationship diagrams, Gantt charts, pies, mind maps, timelines and more. It draws the laid-out scene on a canvas in the platform's font, which it measures the labels in too, so text fills the room the layout gave it. textview.TextView draws its mermaid code blocks so with Plugin.
package diagram

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/firede/limu"
	ldiagram "github.com/firede/limu/diagram"
	"github.com/firede/limu/layout"
	"github.com/firede/limu/scene"
	"github.com/firede/limu/style"

	"github.com/nsgo-dev/nsgo-rich/diagram/locales"
	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
)

// View draws a Mermaid diagram laid out to the width its container gives it, turning a wide flowchart to run down where it fits better. Labels use the platform's font at FontSize, scaled by the user's text size setting as text is. It colors itself with the appearance's theme, gray with a blue accent in light and in dark, and with what Theme sets over it. A diagram that does not parse, or cannot be laid out, shows its source as text in ErrorClass and ErrorStyle. Assistive technology reads it as an image, named by Label, else by the diagram's accTitle and accDescr, else as a diagram, in the language the app shows.
type View struct {
	// Source is the diagram's Mermaid text, as a mermaid code block holds it; SourceFunc follows what it reads.
	Source     string
	SourceFunc func() string
	// FontSize is the size of labels with no size of their own; 0 is 16.
	FontSize core.Points
	// Theme colors the diagram over the appearance's theme: Pele's light theme in light, and its gray counterpart in dark, with the same blue accent as NSGo's own look.
	Theme *Theme
	// ThemeFunc follows the colors it reads. Returning nil keeps the appearance's defaults. Theme and ThemeFunc are mutually exclusive.
	ThemeFunc func() *Theme
	// Icons supplies SVG documents by the names used in the source, such as "fa:fa-car". Missing or nil entries leave icons out. Render snapshots the map; SVGs may be shared with core.Icon.
	Icons map[string]*core.SVG
	// NoLinks keeps a press from opening links supplied by the diagram.
	NoLinks bool
	// NoImages omits images supplied by the diagram. Icons from the app still draw.
	NoImages bool
	// Selectable lets the user select and copy text in the diagram's labels, integrating with NSGo's native text selection, keyboard copy (Cmd/Ctrl+C), Select All (Cmd/Ctrl+A), context menus and any enclosing selectable view.
	Selectable bool
	// OnTextSelection, with Selectable, receives the selection as the user moves it, as core.View.OnTextSelection does.
	OnTextSelection func(core.TextSelection)
	// Ref refers to the root view, as core.View.Ref does.
	Ref *core.Ref
	// Label is what assistive technology reads in place of the diagram's title and description.
	Label     string
	Class     string
	Style     core.Style
	StyleFunc func() core.Style
	// ErrorClass and ErrorStyle style the source a diagram that fails shows instead.
	ErrorClass string
	ErrorStyle core.Style
	TestID     string
}

// Theme is a diagram's colors, as limu's themes name them, and its corners' radius and lines' width, in points. What it leaves zero keeps the appearance's theme, so a theme may change only the colors it names. Semantic colors, as core.ColorAccent, follow the palette where the view is; currentColor is the palette's text color.
type Theme struct {
	// Background is behind labels on lines and in hollow markers. Where it is not opaque, as core.Transparent, labels and lines on fills are drawn as if it lay over the appearance's default background, so they stay visible.
	Background core.Color
	Text       core.Color
	Muted      core.Color // secondary text, as the titles of groups
	Line       core.Color // edges and other lines
	Surface    core.Color // the inside of shapes
	SurfaceAlt core.Color // the inside of groups, and of shapes set apart
	Border     core.Color // the outlines of shapes
	Accent     core.Color // what a diagram marks out
	Critical   core.Color // what a diagram marks as critical
	// Series are the colors of a chart's series, as a pie's slices, in turn; a series left zero keeps the appearance's.
	Series      [8]core.Color
	Radius      float32
	StrokeWidth float32
}

// resolveInto fills dst with the appearance's theme overridden by t (or returns the shared default theme when t == nil), its semantic colors resolved in cx, as limu takes only concrete ones.
func (t *Theme) resolveInto(cx *core.Scope, dst *style.Theme, dark bool) *style.Theme {
	if t == nil {
		if dark {
			return &defaultDarkTheme
		}
		return &defaultLightTheme
	}
	if dark {
		*dst = defaultDarkTheme
	} else {
		*dst = defaultLightTheme
	}
	if t.Background != 0 {
		dst.Bg = limuColor(cx.ResolveColor(t.Background))
	}
	if t.Text != 0 {
		dst.Fg = limuColor(cx.ResolveColor(t.Text))
	}
	if t.Muted != 0 {
		dst.Muted = limuColor(cx.ResolveColor(t.Muted))
	}
	if t.Line != 0 {
		dst.Line = limuColor(cx.ResolveColor(t.Line))
	}
	if t.Surface != 0 {
		dst.Surface = limuColor(cx.ResolveColor(t.Surface))
	}
	if t.SurfaceAlt != 0 {
		dst.SurfaceAlt = limuColor(cx.ResolveColor(t.SurfaceAlt))
	}
	if t.Border != 0 {
		dst.Border = limuColor(cx.ResolveColor(t.Border))
	}
	if t.Accent != 0 {
		dst.Accent = limuColor(cx.ResolveColor(t.Accent))
	}
	if t.Critical != 0 {
		dst.Critical = limuColor(cx.ResolveColor(t.Critical))
	}
	for i, c := range t.Series {
		if c != 0 {
			dst.Series[i] = limuColor(cx.ResolveColor(c))
		}
	}
	if t.Radius > 0 {
		dst.Radius = float64(t.Radius)
	}
	if t.StrokeWidth > 0 {
		dst.StrokeWidth = float64(t.StrokeWidth)
	}
	return dst
}

// defaultFontSize is limu's size of labels with no size of their own.
const defaultFontSize = 16

var defaultImageSchemes = []string{"http", "https", "asset", "file", "blob"}

// laidOut is a diagram laid out, or why it could not be.
type laidOut struct {
	scene        *scene.Scene
	compiled     *compiledScene
	hasLinks     bool
	hasTooltips  bool
	hasFitImages bool
	// naturalFits is set on width==0 layouts whose diagram type produces the
	// exact same scene for any MaxWidth >= scene.Width.
	naturalFits bool
	err         error
}

// naturalFitsWidth reports whether limu lays out t identically at MaxWidth == W
// and MaxWidth == 0 whenever the unbounded (MaxWidth == 0) scene has Width <= W.
func naturalFitsWidth(t ldiagram.Type) bool {
	switch t {
	case ldiagram.Flowchart, ldiagram.State, ldiagram.ER, ldiagram.Class:
		return true
	}
	return false
}

// parsedDiagram caches a parsed limu.Diagram so width, font-size and option
// changes reuse the immutable model instead of re-parsing the Mermaid source.
type parsedDiagram struct {
	diagram *limu.Diagram
	err     error
}

// layoutKey is what a diagram's layout depends on.
type layoutKey struct {
	source            string
	size              float64
	width             float64
	icons             string
	noLinks, noImages bool
}

// layouts keeps diagrams laid out by source, font size, available width, available icons and the link and image settings, so a diagram a list shows again, or one each copy of a chat shows, is laid out once at each width. A layout measures with the platform's text engine, which every diagram of the process shares.
var layouts = struct {
	sync.RWMutex
	m map[layoutKey]laidOut
}{m: map[layoutKey]laidOut{}}

var parsedDiagrams = struct {
	sync.RWMutex
	m map[string]parsedDiagram
}{m: map[string]parsedDiagram{}}

// maxLayouts is how many layouts layouts keeps before it lets them all go.
const maxLayouts = 256

func parseSource(source string) (*limu.Diagram, error) {
	parsedDiagrams.RLock()
	p, ok := parsedDiagrams.m[source]
	parsedDiagrams.RUnlock()
	if ok {
		return p.diagram, p.err
	}
	d, err := limu.Parse(source, ldiagram.Options{})
	p = parsedDiagram{diagram: d, err: err}
	parsedDiagrams.Lock()
	if len(parsedDiagrams.m) >= maxLayouts {
		clear(parsedDiagrams.m)
	}
	parsedDiagrams.m[source] = p
	parsedDiagrams.Unlock()
	return d, err
}

func lookupLayout(key layoutKey) (laidOut, bool) {
	layouts.RLock()
	l, ok := layouts.m[key]
	if !ok && key.width > 0 {
		natKey := key
		natKey.width = 0
		if nat, hasNat := layouts.m[natKey]; hasNat && nat.err == nil && nat.naturalFits && nat.scene != nil && nat.scene.Width <= key.width {
			l, ok = nat, true
		}
	}
	layouts.RUnlock()
	return l, ok
}

// lay parses and lays out source at size within width, measuring labels with m and reserving room for the icons available; zero width leaves it unbounded.
func (v View) lay(source string, size, width float64, m *measurer, icons map[string]*core.SVG, iconKey string) laidOut {
	key := layoutKey{source: source, size: size, width: width, icons: iconKey, noLinks: v.NoLinks, noImages: v.NoImages}
	if l, ok := lookupLayout(key); ok {
		return l
	}
	var l laidOut
	d, err := parseSource(source)
	if err == nil {
		var hasIcon func(string) bool
		if len(icons) > 0 {
			hasIcon = func(name string) bool { return icons[name] != nil }
		}
		l.scene, err = d.Layout(&layout.Options{
			Measurer: m, FontSize: size, MaxWidth: width,
			Icons:   hasIcon,
			NoLinks: v.NoLinks, NoImages: v.NoImages,
			ImageSchemes: defaultImageSchemes,
		})
	}
	l.err = err
	if err == nil && l.scene != nil {
		l.compiled = &compiledScene{}
		if width == 0 && naturalFitsWidth(d.Type()) {
			l.naturalFits = true
		}
		for i := range l.scene.Items {
			it := &l.scene.Items[i]
			if it.Link != "" {
				l.hasLinks = true
			}
			if it.Tooltip != "" {
				l.hasTooltips = true
			}
			if pic := it.Picture; pic != nil && pic.Image != "" && pic.Fit {
				l.hasFitImages = true
			}
			if l.hasLinks && l.hasTooltips && l.hasFitImages {
				break
			}
		}
	}
	layouts.Lock()
	if len(layouts.m) >= maxLayouts {
		clear(layouts.m)
	}
	layouts.m[key] = l
	layouts.Unlock()
	return l
}

// layLazy checks the layout cache before allocating a measurer, avoiding heap
// allocations on warm cache hits.
func (v View) layLazy(cx *core.Scope, source string, size, width float64, m *measurer, icons map[string]*core.SVG, iconKey string) (laidOut, *measurer) {
	key := layoutKey{source: source, size: size, width: width, icons: iconKey, noLinks: v.NoLinks, noImages: v.NoImages}
	if l, ok := lookupLayout(key); ok {
		return l, m
	}
	if m == nil {
		m = newMeasurer(cx)
	}
	return v.lay(source, size, width, m, icons, iconKey), m
}

// errEmpty is the error of a diagram with no source.
var errEmpty = errors.New("diagram: no source")

// Render implements core.Node.
func (v View) Render(cx *core.Scope) core.Node {
	if v.SourceFunc == nil && v.Source == "" {
		t := core.Text{Content: "", Class: v.ErrorClass, Style: v.ErrorStyle, TestID: v.TestID}
		if v.Selectable {
			t.Selectable = core.SelectableOn
		}
		return t
	}
	staticSource := v.Source
	sourceFunc := v.SourceFunc
	var source func() string
	if sourceFunc != nil {
		source = core.NewMemo(cx, sourceFunc).Get
	}
	size := v.FontSize
	if size <= 0 {
		size = defaultFontSize
	}
	var m *measurer
	icons, iconKey := snapshotIcons(v.Icons)
	env := cx.Env()
	viewport := textview.BlockWidth(cx)
	var width *core.Signal[core.Points]
	var waitViewport *core.Signal[bool]
	if viewport == nil {
		width = core.NewSignal(cx, core.Points(0))
	} else if core.Untracked(cx, viewport) <= 0 {
		// Inside a textview scroll box, viewport starts at 0 until the scroll
		// container finishes its first layout pass. Deferring layout until
		// viewport > 0 avoids throwing away an unbounded width=0 layout.
		waitViewport = core.NewSignal(cx, true)
	}
	baseStyle := v.Style
	styleFunc := v.StyleFunc
	styles := func() core.Style {
		s := baseStyle
		if styleFunc != nil {
			s = s.Merge(styleFunc())
		}
		return s
	}
	noLinks, noImages := v.NoLinks, v.NoImages
	layoutAt := func(w core.Points) laidOut {
		src := staticSource
		if source != nil {
			src = source()
			if src == "" {
				return laidOut{err: errEmpty}
			}
		}
		var l laidOut
		l, m = (View{NoLinks: noLinks, NoImages: noImages}).layLazy(cx, src, float64(size)*float64(env.FontScale()), float64(w), m, icons, iconKey)
		return l
	}
	equal := func(a, b laidOut) bool { return a.scene == b.scene && a.err == b.err }
	var naturalMemo *core.Memo[laidOut]
	if viewport == nil {
		// Create naturalMemo in View's scope (never lazily inside another
		// computation, where re-running that computation would dispose it).
		naturalMemo = core.NewMemoFunc(cx, func() laidOut { return layoutAt(0) }, equal)
	}
	naturalGet := func() laidOut {
		if naturalMemo != nil {
			return naturalMemo.Get()
		}
		return layoutAt(0)
	}
	// recordCanvasWidth tracks the container's clamped width when viewport == nil.
	// When the canvas was not clamped below the natural scene's width (e.g. a
	// growing streaming diagram inside a wide container), store 0 so the next
	// larger update does not perform a throwaway reflow at the previous scene's
	// smaller width.
	recordCanvasWidth := func(w core.Points) {
		if width == nil {
			return
		}
		if nat := core.Untracked(cx, naturalGet); nat.scene != nil && float64(w) >= nat.scene.Width-0.5 {
			width.Set(0)
			return
		}
		width.Set(w)
	}
	laid := core.NewMemoFunc(cx, func() laidOut {
		if viewport != nil {
			if available := viewport(); available > 0 {
				w := available
				// An attachment's containing block is unbounded, so resolve the app's width constraints against its actual viewport.
				s := styles()
				if !s.MaxWidth.IsAuto() {
					w = s.MaxWidth.Resolve(available)
				}
				if !s.Width.IsAuto() {
					w = min(w, s.Width.Resolve(available))
				}
				if !s.MinWidth.IsAuto() {
					w = max(w, s.MinWidth.Resolve(available))
				}
				return layoutAt(max(0, w))
			}
			if waitViewport != nil && waitViewport.Get() {
				return laidOut{}
			}
			return layoutAt(0)
		}
		w := max(0, width.Get())
		// Without an enclosing viewport, View.StyleFunc and failed already need
		// the natural (width == 0) layout; compute it first and reuse it when
		// the diagram fits w instead of running limu.Layout twice.
		nat := naturalGet()
		if w <= 0 || nat.err != nil || (nat.naturalFits && nat.scene != nil && nat.scene.Width <= float64(w)) {
			return nat
		}
		return layoutAt(w)
	}, equal)
	themeStatic := v.Theme
	themeFunc := v.ThemeFunc
	selectable := v.Selectable
	onTextSelection := v.OnTextSelection
	className := v.Class
	ref := v.Ref
	labelText := v.Label
	errClass := v.ErrorClass
	errStyle := v.ErrorStyle
	testID := v.TestID

	buildView := func(cx *core.Scope, initial laidOut) core.Node {
		dynamicInitial := sourceFunc != nil || initial.scene == nil
		needTooltips := dynamicInitial || initial.hasTooltips
		needLinks := !noLinks && (dynamicInitial || initial.hasLinks)
		needBounds := needTooltips || needLinks || selectable
		needImages := !noImages && (dynamicInitial || initial.hasFitImages)

		var images func() map[string]core.Size
		if needImages {
			images = pictureSizes(cx, laid.Get)
		}

		var canvasBounds *core.Signal[core.Bounds]
		var at func(core.Point) *scene.Item
		if needBounds {
			canvasBounds = core.NewSignal(cx, core.Bounds{})
			// at maps a point in the canvas to the scene as Draw places it: centered across any room left after fitting, and stretched only vertically.
			at = func(p core.Point) *scene.Item {
				sc := laid.Get().scene
				sz := canvasBounds.GetUntracked().Size
				if sc == nil || sc.Width <= 0 || sc.Height <= 0 || sz.Width <= 0 || sz.Height <= 0 {
					return nil
				}
				x := float64(p.X) - max(0, (float64(sz.Width)-sc.Width)/2)
				return itemAt(sc, scene.Point{X: x, Y: float64(p.Y) * sc.Height / float64(sz.Height)}, 4)
			}
		}
		canvasLabel := labelText
		var labelFunc func() string
		if canvasLabel == "" {
			if sourceFunc == nil && initial.scene != nil {
				title, desc := initial.scene.Title, initial.scene.Desc
				switch {
				case title != "" && desc == "":
					canvasLabel = title
				case title == "" && desc != "":
					canvasLabel = desc
				case title == "" && desc == "":
					labelFunc = func() string { return locales.Diagram(cx) }
				default:
					labelFunc = func() string { return locales.For(cx).Described(title, desc) }
				}
			} else {
				labelFunc = func() string {
					return label(locales.For(cx), laid.Get().scene)
				}
			}
		}
		canvas := core.Canvas{
			Style:     core.Style{Width: core.Pct(100), Height: core.Pct(100)},
			Label:     canvasLabel,
			LabelFunc: labelFunc,
			Draw: func(d *core.Drawing, sz core.Size) {
				l := laid.Get()
				sc := l.scene
				if sc == nil || sc.Width <= 0 || sc.Height <= 0 {
					return
				}
				// Reflow keeps labels in their measured font size. Any room left after fitting centers the scene without stretching it.
				d.Translate(max(0, (float32(sz.Width)-float32(sc.Width))/2), 0)
				d.Scale(1, float32(sz.Height)/float32(sc.Height))
				theme := themeStatic
				if themeFunc != nil {
					theme = themeFunc()
				}
				var imgs map[string]core.Size
				if images != nil {
					imgs = images()
				}
				paint(cx, d, sc, l.compiled, theme, env.Dark(), m, icons, imgs)
			},
		}
		if canvasBounds != nil || waitViewport != nil {
			canvas.OnLayout = func(b core.Bounds) {
				if waitViewport != nil && waitViewport.GetUntracked() && core.Untracked(cx, viewport) <= 0 {
					waitViewport.Set(false)
				}
				recordCanvasWidth(b.Size.Width)
				if canvasBounds != nil {
					canvasBounds.Set(b)
				}
			}
		} else if width != nil {
			canvas.OnLayout = func(b core.Bounds) {
				recordCanvasWidth(b.Size.Width)
			}
		}
		var children []core.Node
		var viewTestID string
		if selectable {
			viewTestID = testID
			children = []core.Node{canvas, (View{Theme: themeStatic, ThemeFunc: themeFunc, NoLinks: noLinks}).selectableOverlay(cx, laid, canvasBounds, styles, env.Dark)}
		} else {
			canvas.TestID = testID
			if !needLinks {
				// Without links a press belongs to the view around the diagram, such as a button that opens it large.
				canvas.Style.PointerEvents = core.PointerEventsNone
			} else {
				if dynamicInitial {
					canvas.StyleFunc = func() core.Style {
						if !laid.Get().hasLinks {
							return core.Style{PointerEvents: core.PointerEventsNone}
						}
						return core.Style{}
					}
				}
				canvas.OnPress = func(e core.PressEvent) {
					if it := at(e.Position); it != nil && it.Link != "" {
						cx.OpenURL(it.Link, nil)
					}
				}
			}
			children = []core.Node{canvas}
		}
		view := core.View{
			Class:           className,
			Selectable:      selectable,
			OnTextSelection: onTextSelection,
			Ref:             ref,
			TestID:          viewTestID,
			StyleFunc: func() core.Style {
				s := styles()
				// Keep the unbounded preferred width so widening a container can restore the original direction after a narrow layout.
				sc := laid.Get().scene
				if sc == nil {
					if waitViewport != nil && waitViewport.Get() {
						// Non-zero probe size guarantees OnLayout fires if the
						// enclosing viewport stays zero-width after pass 1.
						return core.Style{Width: core.Pt(1), Height: core.Pt(1)}.Merge(s)
					}
					return s
				}
				most := core.Pct(100)
				var preferred core.Points
				if viewport != nil {
					if avail := viewport(); avail > 0 {
						// An attachment has an independent viewport signal, so its intrinsic width can follow the fitted scene. A scene limu cannot fit still has room to scroll.
						preferred = core.Points(sc.Width)
						most = core.Pt(max(avail, preferred))
						if _, percent := s.Width.Percent(); percent {
							s.Width = core.Pt(s.Width.Resolve(avail))
						}
						if _, percent := s.MinWidth.Percent(); percent {
							s.MinWidth = core.Pt(s.MinWidth.Resolve(avail))
						}
						if _, percent := s.MaxWidth.Percent(); percent {
							s.MaxWidth = core.Pt(s.MaxWidth.Resolve(avail))
						}
					} else if nat := naturalGet().scene; nat != nil {
						preferred = core.Points(nat.Width)
					}
				} else if nat := naturalGet().scene; nat != nil {
					preferred = core.Points(nat.Width)
				}
				return core.Style{Width: core.Pt(preferred), MaxWidth: most,
					Height: core.Pt(core.Points(sc.Height)), AlignSelf: core.AlignStart}.Merge(s)
			},
			Children: children,
		}
		if needTooltips {
			hovered := core.NewSignal[*scene.Item](cx, nil)
			view.OnMouseMove = func(e core.MouseEvent) {
				if !laid.Get().hasTooltips {
					hovered.Set(nil)
					return
				}
				b := canvasBounds.GetUntracked()
				it := at(core.Point{X: e.Position.X - b.Origin.X, Y: e.Position.Y - b.Origin.Y})
				if it == nil || it.Tooltip == "" {
					it = nil
				}
				hovered.Set(it)
			}
			view.OnMouseLeave = func(core.MouseEvent) { hovered.Set(nil) }
			view.Tooltip = diagramTooltip{
				open: func() bool { return hovered.Get() != nil },
				text: func() string {
					if it := hovered.Get(); it != nil {
						return it.Tooltip
					}
					return ""
				},
			}
		}
		// The view around the canvas takes the canvas's size and the pointer's moves for tooltips; the canvas fills it and takes presses for links, so a diagram without links is no focus stop.
		return view
	}

	// Fast path: static source resolves parse/layout validity once without a reactive Show/failed Memo boundary.
	if sourceFunc == nil {
		if waitViewport != nil {
			if _, err := parseSource(staticSource); err != nil {
				t := core.Text{Content: staticSource, Class: errClass, Style: errStyle, TestID: testID}
				if selectable {
					t.Selectable = core.SelectableOn
				}
				return t
			}
			// Wait for the enclosing textview scroll viewport to report its
			// width on pass 1 before running limu.Layout, then mount the lean
			// static view with exact hasLinks/hasTooltips/hasFitImages flags.
			ready := core.NewMemo(cx, func() bool {
				l := laid.Get()
				return l.scene != nil || l.err != nil
			})
			return core.Show{
				When: ready.Get,
				Then: func(cx *core.Scope) core.Node {
					initial := core.Untracked(cx, laid.Get)
					if initial.err != nil {
						t := core.Text{Content: staticSource, Class: errClass, Style: errStyle, TestID: testID}
						if selectable {
							t.Selectable = core.SelectableOn
						}
						return t
					}
					return buildView(cx, initial)
				},
				Else: func(cx *core.Scope) core.Node {
					return core.View{
						Style: core.Style{Width: core.Pt(1), Height: core.Pt(1)},
						OnLayout: func(core.Bounds) {
							if waitViewport.GetUntracked() && core.Untracked(cx, viewport) <= 0 {
								waitViewport.Set(false)
							}
						},
					}
				},
			}
		}
		var initial laidOut
		cx.Untrack(func() { initial = laid.Get() })
		if initial.err != nil {
			t := core.Text{Content: staticSource, Class: errClass, Style: errStyle, TestID: testID}
			if selectable {
				t.Selectable = core.SelectableOn
			}
			return t
		}
		return buildView(cx, initial)
	}

	hasViewport := func() bool { return viewport != nil && (viewport() > 0 || (waitViewport != nil && waitViewport.Get())) }
	failed := core.NewMemo(cx, func() bool {
		if laid.Get().err != nil {
			return true
		}
		return !hasViewport() && naturalGet().err != nil
	})
	return core.Show{
		When: failed.Get,
		Then: func(cx *core.Scope) core.Node {
			t := core.Text{ContentFunc: source, Class: errClass, Style: errStyle, TestID: testID}
			if selectable {
				t.Selectable = core.SelectableOn
			}
			return t
		},
		Else: func(cx *core.Scope) core.Node {
			return buildView(cx, laidOut{})
		},
	}
}

// label is what assistive technology reads for a scene: its accTitle and accDescr, else what a diagram is called.
func label(msgs locales.Messages, sc *scene.Scene) string {
	switch {
	case sc == nil || sc.Title == "" && sc.Desc == "":
		return msgs.Diagram()
	case sc.Desc == "":
		return sc.Title
	case sc.Title == "":
		return sc.Desc
	}
	return msgs.Described(sc.Title, sc.Desc)
}

var (
	defaultLightTheme = *style.Default()
	defaultDarkTheme  = style.Theme{
		Bg:         style.Hex("#1f1f1f"),
		Fg:         style.Hex("#ececec"),
		Muted:      style.Hex("#a0a0a0"),
		Line:       style.Hex("#d6d6d6"),
		Surface:    style.Hex("#2c2c2c"),
		SurfaceAlt: style.Hex("#383838"),
		Border:     style.Hex("#8f8f8f"),
		Accent:     style.Hex("#8aa4ea"),
		Critical:   style.Hex("#f07c7b"),
		Series: [8]style.Color{
			style.Hex("#6f9fd8"), style.Hex("#ffa04a"), style.Hex("#7cc66e"), style.Hex("#f07c7b"),
			style.Hex("#8fd3cd"), style.Hex("#f5d75c"), style.Hex("#cf9ac2"), style.Hex("#c09a83"),
		},
		Radius:      4,
		StrokeWidth: 1,
	}
)

// defaultTheme is the appearance's theme, a new one each call for look to change: Pele's light theme, limu's Default, in light, and in dark its gray counterpart, the same family with the same hues lightened to read on a dark ground, as NSGo's own look is gray with a blue accent. limu's KohuDark is another family, tinted teal with a pink accent.
func defaultTheme(dark bool) *style.Theme {
	if !dark {
		th := defaultLightTheme
		return &th
	}
	th := defaultDarkTheme
	return &th
}

// snapshotIcons keeps an app's map out of cached layouts. Only the available names affect label geometry; documents are drawn from this view, never retained by the layout cache.
func snapshotIcons(in map[string]*core.SVG) (map[string]*core.SVG, string) {
	if len(in) == 0 {
		return nil, ""
	}
	out := make(map[string]*core.SVG, len(in))
	names := make([]string, 0, len(in))
	for name, svg := range in {
		if svg != nil {
			out[name] = svg
			names = append(names, name)
		}
	}
	if len(out) == 0 {
		return nil, ""
	}
	slices.Sort(names)
	var key strings.Builder
	for _, name := range names {
		key.WriteString(strconv.Itoa(len(name)))
		key.WriteByte(':')
		key.WriteString(name)
	}
	return out, key.String()
}
