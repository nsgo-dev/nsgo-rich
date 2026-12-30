package diagram

import (
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/firede/limu/layout"
	"github.com/firede/limu/scene"
	"github.com/firede/limu/style"
	"github.com/firede/limu/svg"
	"github.com/firede/limu/text"

	"github.com/nsgo-dev/nsgo/core"
)

// The fonts of a document, whose reader may lack the platform's. limu knows Arial's widths, and the others are as wide.
const (
	svgFamily     = "Arial, Helvetica, Liberation Sans, sans-serif"
	svgMonoFamily = "monospace"
)

// Programs that draw SVG but are no browsers do not know CSS variables, which limu writes for the fonts in any case.
var svgFontReplacer = strings.NewReplacer(
	"var(--limu-font,"+svgFamily+")", svgFamily,
	"var(--limu-font-mono,"+svgMonoFamily+")", svgMonoFamily,
)

type svgLayoutKey struct {
	source            string
	size              float64
	noLinks, noImages bool
}

type cachedSVG struct {
	theme style.Theme
	out   string
}

type svgLayoutEntry struct {
	scene    *scene.Scene
	err      error
	rendered [2]atomic.Pointer[cachedSVG]
}

var svgLayouts = struct {
	sync.RWMutex
	m map[svgLayoutKey]*svgLayoutEntry
}{m: map[svgLayoutKey]*svgLayoutEntry{}}

func layoutSVGScene(source string, size float64, noLinks, noImages bool) *svgLayoutEntry {
	key := svgLayoutKey{source: source, size: size, noLinks: noLinks, noImages: noImages}
	svgLayouts.RLock()
	e, ok := svgLayouts.m[key]
	svgLayouts.RUnlock()
	if ok {
		return e
	}
	d, err := parseSource(source)
	var sc *scene.Scene
	if err == nil {
		sc, err = d.Layout(&layout.Options{Measurer: text.Arial, FontSize: size, NoLinks: noLinks, NoImages: noImages})
	}
	e = &svgLayoutEntry{scene: sc, err: err}
	svgLayouts.Lock()
	if len(svgLayouts.m) >= maxLayouts {
		clear(svgLayouts.m)
	}
	svgLayouts.m[key] = e
	svgLayouts.Unlock()
	return e
}

// SVG returns the diagram as an SVG document to save or share, at its natural size, in v's colors over their background. It follows neither the user's text size nor v.Style. Its labels are set in Arial, or a font as wide, so that they fit where the platform's font is missing. Icons are left out.
func (v View) SVG(cx *core.Scope) (string, error) {
	source, size, theme := v.exported()
	if source == "" {
		return "", errEmpty
	}
	e := layoutSVGScene(source, size, v.NoLinks, v.NoImages)
	if e.err != nil {
		return "", e.err
	}
	dark := core.Untracked(cx, cx.Env().Dark)
	var th *style.Theme
	if theme == nil {
		if dark {
			th = &defaultDarkTheme
		} else {
			th = &defaultLightTheme
		}
	} else {
		var buf style.Theme
		th = theme.resolveUntracked(cx, &buf, dark)
	}
	slot := 0
	if dark {
		slot = 1
	}
	if cur := e.rendered[slot].Load(); cur != nil && cur.theme == *th {
		return cur.out, nil
	}
	out := svg.Render(e.scene, &svg.Options{Look: style.Look{Theme: th}, Literal: true, FontFamily: svgFamily, MonoFamily: svgMonoFamily})
	head, body, _ := strings.Cut(out, ">")
	var b strings.Builder
	b.Grow(len(out) + 64)
	_, _ = svgFontReplacer.WriteString(&b, head)
	b.WriteString(`><rect width="100%" height="100%" fill="`)
	b.WriteString(th.Bg.String())
	b.WriteString(`"/>`)
	_, _ = svgFontReplacer.WriteString(&b, body)
	res := b.String()
	e.rendered[slot].Store(&cachedSVG{theme: *th, out: res})
	return res, nil
}

// Drawing returns the diagram as v draws it, at its natural size and over its background, and that size. An app makes a picture of it with Scope.RenderDrawing. It does not follow the user's text size or v.Style. Pictures the diagram loads and fits to their room are left out, as their own size is not known here.
func (v View) Drawing(cx *core.Scope) (*core.Drawing, core.Size, error) {
	source, size, theme := v.exported()
	if source == "" {
		return nil, core.Size{}, errEmpty
	}
	icons, key := snapshotIcons(v.Icons)
	l, m := v.layLazy(cx, source, size, 0, nil, icons, key)
	if l.err != nil {
		return nil, core.Size{}, l.err
	}
	dark := core.Untracked(cx, cx.Env().Dark)
	var th *style.Theme
	if theme == nil {
		if dark {
			th = &defaultDarkTheme
		} else {
			th = &defaultLightTheme
		}
	} else {
		var buf style.Theme
		th = theme.resolveUntracked(cx, &buf, dark)
	}
	full := core.Size{Width: core.Points(l.scene.Width), Height: core.Points(l.scene.Height)}
	d := cx.NewDrawing()
	bg := color(th.Bg, 1)
	if l.compiled != nil {
		if rec, _ := l.compiled.cachedDrawingFor(l.scene, th, dark); rec != nil {
			d.Ops = slices.Grow(d.Ops, len(rec.Ops)+4)
			d.SetFillColor(bg).BeginPath().Rect(0, 0, float32(full.Width), float32(full.Height)).Fill()
			d.AppendDrawing(rec)
			return d, full, nil
		}
		need := l.compiled.opsCapacity()
		if need <= 0 {
			need = len(l.scene.Items)*12 + 16
		}
		d.Ops = slices.Grow(d.Ops, need+4)
	}
	d.SetFillColor(bg).BeginPath().Rect(0, 0, float32(full.Width), float32(full.Height)).Fill()
	// Avoid double-incrementing paints[slot] since cachedDrawingFor already ran above.
	paintTheme(cx, d, l.scene, nil, th, dark, m, icons, nil, bg, true)
	if l.compiled != nil {
		if wrote := int32(len(d.Ops) - 4); wrote > l.compiled.lastOps.Load() {
			l.compiled.lastOps.Store(wrote)
		}
	}
	return d, full, nil
}

// exported is what a file is made of: the source, the size of its labels and the colors.
func (v View) exported() (string, float64, *Theme) {
	source, size, theme := v.Source, float64(v.FontSize), v.Theme
	if v.SourceFunc != nil {
		source = v.SourceFunc()
	}
	if size <= 0 {
		size = defaultFontSize
	}
	if v.ThemeFunc != nil {
		theme = v.ThemeFunc()
	}
	return source, size, theme
}

// resolveUntracked is resolveInto for a file, which holds the colors shown now: the caller does not run again when the palette changes.
func (t *Theme) resolveUntracked(cx *core.Scope, dst *style.Theme, dark bool) (th *style.Theme) {
	if t == nil {
		if dark {
			return &defaultDarkTheme
		}
		return &defaultLightTheme
	}
	cx.Untrack(func() { th = t.resolveInto(cx, dst, dark) })
	return th
}
