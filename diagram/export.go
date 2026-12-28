package diagram

import (
	"strings"

	"github.com/firede/limu/layout"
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

// SVG returns the diagram as an SVG document to save or share, at its natural size, in v's colors over their background. It follows neither the user's text size nor v.Style. Its labels are set in Arial, or a font as wide, so that they fit where the platform's font is missing. Icons are left out.
func (v View) SVG(cx *core.Scope) (string, error) {
	source, size, theme := v.exported()
	if source == "" {
		return "", errEmpty
	}
	d, err := parseSource(source)
	if err != nil {
		return "", err
	}
	sc, err := d.Layout(&layout.Options{Measurer: text.Arial, FontSize: size, NoLinks: v.NoLinks, NoImages: v.NoImages})
	if err != nil {
		return "", err
	}
	var buf style.Theme
	th := theme.resolveInto(&buf, core.Untracked(cx, cx.Env().Dark))
	out := svg.Render(sc, &svg.Options{Look: style.Look{Theme: th}, Literal: true, FontFamily: svgFamily, MonoFamily: svgMonoFamily})
	// Programs that draw SVG but are no browsers do not know CSS variables, which limu writes for the fonts in any case.
	out = strings.NewReplacer("var(--limu-font,"+svgFamily+")", svgFamily, "var(--limu-font-mono,"+svgMonoFamily+")", svgMonoFamily).Replace(out)
	head, body, _ := strings.Cut(out, ">")
	return head + `><rect width="100%" height="100%" fill="` + th.Bg.String() + `"/>` + body, nil
}

// Drawing returns the diagram as v draws it, at its natural size and over its background, and that size. An app makes a picture of it with Scope.RenderDrawing. It does not follow the user's text size or v.Style. Pictures the diagram loads and fits to their room are left out, as their own size is not known here.
func (v View) Drawing(cx *core.Scope) (*core.Drawing, core.Size, error) {
	source, size, theme := v.exported()
	if source == "" {
		return nil, core.Size{}, errEmpty
	}
	m := newMeasurer(cx)
	icons, key := snapshotIcons(v.Icons)
	l := v.lay(source, size, 0, m, icons, key)
	if l.err != nil {
		return nil, core.Size{}, l.err
	}
	dark := core.Untracked(cx, cx.Env().Dark)
	var buf style.Theme
	full := core.Size{Width: core.Points(l.scene.Width), Height: core.Points(l.scene.Height)}
	d := cx.NewDrawing()
	d.SetFillColor(color(theme.resolveInto(&buf, dark).Bg, 1)).FillRect(0, 0, float32(full.Width), float32(full.Height))
	paint(d, l.scene, l.compiled, theme, dark, m, icons, nil)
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
