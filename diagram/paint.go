package diagram

// paint follows limumygo, limu's drawing on MyGo (github.com/firede/limu/limumygo, MIT): each item's parts, the markers at its ends and its label, in the colors and measures the look settles for its style. NSGo's canvas strokes, caps, joins and dashes paths as SVG does and strokes text, so a box is a rounded rectangle path, a line is stroked whole and a label's halo is its text stroked, where MyGo needs ways around them.

import (
	"math"
	"sync"

	"github.com/firede/limu/scene"
	"github.com/firede/limu/style"
	"github.com/firede/limu/text"

	"github.com/nsgo-dev/nsgo/core"
)

// miterLimit is SVG's initial stroke-miterlimit, which limu's scenes leave as it is.
const miterLimit = 4

// defaultBoxRadius matches defaultLightTheme.Radius and defaultDarkTheme.Radius
// so rounded boxes hit their precompiled path under default themes.
const defaultBoxRadius = 4.0

// compiledScene caches immutable core.Path geometry and selectable label metadata
// for a scene across paints.
type compiledScene struct {
	once  sync.Once
	items []compiledItem

	selOnce sync.Once
	sel     selectableScene
}

type compiledItem struct {
	parts []*core.Path
	ends  []compiledEnd
}

type compiledEnd struct {
	path  *core.Path
	paint scene.Painting
	join  style.Join
}

func (c *compiledScene) init(sc *scene.Scene) []compiledItem {
	c.once.Do(func() {
		items := make([]compiledItem, len(sc.Items))
		for i := range sc.Items {
			it := &sc.Items[i]
			if len(it.Parts) > 0 {
				parts := make([]*core.Path, len(it.Parts))
				for j, part := range it.Parts {
					if part.Path != nil {
						parts[j] = path(part.Path)
					} else if part.Box.W >= 0 && part.Box.H >= 0 {
						radius := 0.0
						if part.Rounded {
							radius = min(defaultBoxRadius, part.Box.W/2, part.Box.H/2)
						}
						parts[j] = boxPath(part.Box, radius)
					}
				}
				items[i].parts = parts
			}
			if it.Ends[0].Type != "" || it.Ends[1].Type != "" {
				ends := make([]compiledEnd, 0, 2)
				for _, m := range it.Ends {
					if m.Type == "" {
						continue
					}
					join := m.Type.Join()
					for _, part := range m.Outline() {
						var cp *core.Path
						if part.Path != nil {
							cp = path(part.Path)
						} else {
							cp = boxPath(part.Box, 0)
						}
						ends = append(ends, compiledEnd{path: cp, paint: part.Paint, join: join})
					}
				}
				items[i].ends = ends
			}
		}
		c.items = items
	})
	return c.items
}

type labelRun struct {
	text       string
	icon       string
	font       core.Font
	x, y, w    float64
	underlined bool
}

// painter draws a scene's items on a canvas, in the scene's units.
type painter struct {
	d       *core.Drawing
	look    *style.Look
	m       *measurer
	icons   map[string]*core.SVG
	images  map[string]core.Size
	runs    []labelRun
	scratch core.Path

	miterSet    bool
	strokeInit  bool
	strokeColor core.Color
	lineWidth   float32
	lineCap     core.LineCap
	lineJoin    core.LineJoin
	textAligned bool
}

// paint draws sc on d, in the order of its items, measuring its labels' spans with m when needed.
func paint(d *core.Drawing, sc *scene.Scene, compiled *compiledScene, theme *Theme, dark bool, m *measurer, icons map[string]*core.SVG, images map[string]core.Size) {
	look := theme.look(dark)
	// limu picks ink between Fg and Bg by contrast, ignoring alpha, so a background that is not opaque would draw labels and lines that barely show, or none. ink picks and draws them with the background laid over the appearance's instead; look keeps the actual one for patches, hollow markers and separators.
	var ink *style.Look
	var inkLook style.Look
	var inkTheme style.Theme
	if look.Theme.Bg.A < 255 {
		inkTheme = *look.Theme
		base := &defaultLightTheme
		if dark {
			base = &defaultDarkTheme
		}
		inkTheme.Bg = style.Of(inkTheme.Bg).Over(style.Bg).Color(base)
		inkLook = style.Look{Theme: &inkTheme}
		ink = &inkLook
	}
	var cItems []compiledItem
	if compiled != nil {
		cItems = compiled.init(sc)
	}
	var runsBuf [8]labelRun
	p := painter{d: d, look: look, m: m, icons: icons, images: images, runs: runsBuf[:0]}
	for i := range sc.Items {
		it := &sc.Items[i]
		if !look.Draws(string(it.Role)) {
			continue
		}
		s := look.Resolve(string(it.Role), it.Style, it.Author)
		if ink != nil {
			picked := ink.Resolve(string(it.Role), it.Style, it.Author)
			s.Text = picked.Text
			if it.Style.Ground.Visible() {
				s.Stroke, s.Marker = picked.Stroke, picked.Marker
			}
			// Stripes on a fill the author sets are picked to stand out less than the ink on it.
			if _, ok := ink.Shade(it.Author); ok {
				s.Shade = picked.Shade
			}
			// A halo laid over the background is opaque, so a clear one would mix in as black.
			if it.Style.Halo.Base() != 0 {
				s.Halo = picked.Halo
			}
		}
		var ci *compiledItem
		if i < len(cItems) {
			ci = &cItems[i]
		}
		p.parts(it, ci, s)
		p.ends(it, ci, s)
		p.picture(it, s)
		p.label(it, s)
	}
}

// color is c at opacity, as the canvas takes it: limu draws an item's colors at the item's opacity, where SVG draws the item as a group at it.
func color(c style.Color, opacity float64) core.Color {
	a := float64(c.A) / 255
	if opacity < 1 {
		a *= max(opacity, 0)
	}
	return core.RGBA(uint32(c.R)<<16|uint32(c.G)<<8|uint32(c.B), float32(a))
}

// limuColor is c, packed as 0xRRGGBBAA, as limu takes it.
func limuColor(c core.Color) style.Color {
	return style.Color{R: uint8(c >> 24), G: uint8(c >> 16), B: uint8(c >> 8), A: uint8(c)}
}

// fillPath writes sp's operations into out, pre-growing out's slice capacity.
func fillPath(out *core.Path, sp *scene.Path) *core.Path {
	out.Grow(len(sp.Ops))
	at := 0
	args := sp.Args
	for _, op := range sp.Ops {
		switch op {
		case scene.MoveTo:
			out.MoveTo(float32(args[at]), float32(args[at+1]))
			at += 2
		case scene.LineTo:
			out.LineTo(float32(args[at]), float32(args[at+1]))
			at += 2
		case scene.QuadTo:
			out.QuadTo(float32(args[at]), float32(args[at+1]), float32(args[at+2]), float32(args[at+3]))
			at += 4
		case scene.CubeTo:
			out.CubicTo(float32(args[at]), float32(args[at+1]), float32(args[at+2]), float32(args[at+3]), float32(args[at+4]), float32(args[at+5]))
			at += 6
		case scene.Close:
			out.ClosePath()
		}
	}
	return out
}

// path is a path of the scene on the canvas.
func path(sp *scene.Path) *core.Path {
	return fillPath(&core.Path{}, sp)
}

func boxPath(r scene.Rect, radius float64) *core.Path {
	if radius > 0 {
		return new(core.Path).RoundRect(float32(r.X), float32(r.Y), float32(r.W), float32(r.H), float32(radius))
	}
	return new(core.Path).Rect(float32(r.X), float32(r.Y), float32(r.W), float32(r.H))
}

func (p *painter) pathScratch(sp *scene.Path) *core.Path {
	return fillPath(p.scratch.Reset(), sp)
}

func (p *painter) boxScratch(r scene.Rect, radius float64) *core.Path {
	p.scratch.Reset()
	if radius > 0 {
		return p.scratch.RoundRect(float32(r.X), float32(r.Y), float32(r.W), float32(r.H), float32(radius))
	}
	return p.scratch.Rect(float32(r.X), float32(r.Y), float32(r.W), float32(r.H))
}

// parts draws the parts of an item's outline, paths and boxes, a box's corners rounded by the style's radius when it is Rounded, each filled and stroked as its Paint says.
func (p *painter) parts(it *scene.Item, ci *compiledItem, s style.Resolved) {
	for j, part := range it.Parts {
		fill, stroke := color(s.Fill, s.Opacity), color(s.Stroke, s.Opacity)
		switch part.Paint {
		case scene.StrokeOnly:
			fill = 0
		case scene.FillOnly:
			stroke = 0
		case scene.Solid:
			fill = color(s.Line, s.Opacity)
		case scene.Hollow:
			fill = color(s.Hollow, s.Opacity)
		case scene.Shade:
			stroke = 0
			fill = color(shade(s.Shade, !p.look.ThemeOnly && it.Author.Fill.Set()), s.Opacity)
		case scene.Dot:
			stroke = 0
			fill = color(s.Marker, s.Opacity)
		}
		var cp *core.Path
		if ci != nil && j < len(ci.parts) && (!part.Rounded || part.Path != nil || s.Radius == defaultBoxRadius) {
			cp = ci.parts[j]
			if cp == nil {
				continue
			}
		} else if part.Path != nil {
			cp = p.pathScratch(part.Path)
		} else {
			if part.Box.W < 0 || part.Box.H < 0 {
				continue
			}
			radius := 0.0
			if part.Rounded {
				radius = min(max(s.Radius, 0), part.Box.W/2, part.Box.H/2)
			}
			cp = p.boxScratch(part.Box, radius)
		}
		if visible(fill) {
			p.d.SetFillColor(fill).FillPath(cp, core.NonZero)
		}
		p.stroke(cp, stroke, s, s.Dash, 0)
	}
}

// shade is the color of a part painted Shade: the background limu's look picks, and, when its item's author set a fill, that background at 60% opacity over the parts below, as Pele draws an entity's stripes.
func shade(bg style.Color, author bool) style.Color {
	if author {
		bg.A = uint8(float64(bg.A)*0.6 + 0.5)
	}
	return bg
}

// visible reports whether c paints anything.
func visible(c core.Color) bool { return c&0xff > 0 }

// stroke strokes cp in c with the style's width, caps and dashes, and its joins, or join when it is set.
func (p *painter) stroke(cp *core.Path, c core.Color, s style.Resolved, dash []float64, join style.Join) {
	if !visible(c) || !(s.StrokeWidth > 0) {
		return
	}
	if !join.Set() {
		join = s.Join
	}
	lw := float32(s.StrokeWidth)
	lc := lineCap(s.Cap)
	lj := lineJoin(join)
	if !p.miterSet {
		p.d.SetMiterLimit(miterLimit)
		p.miterSet = true
	}
	if !p.strokeInit || p.strokeColor != c {
		p.d.SetStrokeColor(c)
		p.strokeColor = c
	}
	if !p.strokeInit || p.lineWidth != lw {
		p.d.SetLineWidth(lw)
		p.lineWidth = lw
	}
	if !p.strokeInit || p.lineCap != lc {
		p.d.SetLineCap(lc)
		p.lineCap = lc
	}
	if !p.strokeInit || p.lineJoin != lj {
		p.d.SetLineJoin(lj)
		p.lineJoin = lj
	}
	p.strokeInit = true
	if len(dash) > 0 {
		var buf [8]float32
		if ds := dashes(dash, buf[:0]); ds != nil {
			p.d.Save()
			p.d.SetLineDash(ds...)
			p.d.StrokePath(cp)
			p.d.Restore()
			return
		}
	}
	p.d.StrokePath(cp)
}

// dashes is a dash pattern as the canvas takes it, or nil for one SVG draws solid: none, one with a length below zero or not finite, or one with no length above zero.
func dashes(dash []float64, dst []float32) []float32 {
	total := 0.0
	for _, l := range dash {
		if !(l >= 0) || l > math.MaxFloat32 {
			return nil
		}
		total += l
	}
	if !(total > 0) || total > math.MaxFloat32 {
		return nil
	}
	out := dst
	if cap(out) < len(dash) {
		out = make([]float32, 0, len(dash))
	}
	for _, l := range dash {
		out = append(out, float32(l))
	}
	return out
}

func lineCap(c style.Cap) core.LineCap {
	switch c {
	case style.CapRound:
		return core.CapRound
	case style.CapSquare:
		return core.CapSquare
	}
	return core.CapButt
}

func lineJoin(j style.Join) core.LineJoin {
	switch j {
	case style.JoinRound:
		return core.JoinRound
	case style.JoinBevel:
		return core.JoinBevel
	}
	return core.JoinMiter
}

// ends draws the markers at the ends of an edge: filled in the stroke's color without its opacity and stroked at it, as Pele draws them, with the corners its type turns, or else the edge's.
func (p *painter) ends(it *scene.Item, ci *compiledItem, s style.Resolved) {
	if it.Ends[0].Type == "" && it.Ends[1].Type == "" {
		return
	}
	fill, line := color(s.Marker, s.Opacity), color(s.Stroke, s.Opacity)
	if !visible(fill) && !visible(line) {
		return
	}
	if ci != nil {
		for _, end := range ci.ends {
			p.drawEnd(end.path, end.paint, fill, line, s, end.join)
		}
		return
	}
	for _, m := range it.Ends {
		if m.Type == "" {
			continue
		}
		join := m.Type.Join()
		for _, part := range m.Outline() {
			var cp *core.Path
			if part.Path != nil {
				cp = p.pathScratch(part.Path)
			} else {
				cp = p.boxScratch(part.Box, 0)
			}
			p.drawEnd(cp, part.Paint, fill, line, s, join)
		}
	}
}

func (p *painter) drawEnd(cp *core.Path, pt scene.Painting, fill, line core.Color, s style.Resolved, join style.Join) {
	switch pt {
	case scene.FillOnly, scene.Solid:
		p.d.SetFillColor(fill).FillPath(cp, core.NonZero)
	case scene.FillAndStroke:
		p.d.SetFillColor(fill).FillPath(cp, core.NonZero)
		p.stroke(cp, line, s, nil, join)
	case scene.StrokeOnly:
		p.stroke(cp, line, s, nil, join)
	case scene.Hollow:
		p.d.SetFillColor(color(s.Hollow, s.Opacity)).FillPath(cp, core.NonZero)
		p.stroke(cp, line, s, nil, join)
	}
}

// label draws an item's label about its At as limu's SVG places it: each line centered on it, or starting or ending there as its Align says, its baseline 0.35 of the label's size below the middle of its line, and the whole turned by Rotate degrees. A span is set in its face, a Sub or Sup span 1.2 times smaller and lowered a fifth or raised a third of the size, and an Underline span underlined. A label's halo, which keeps it clear of the lines under it, is its text stroked first.
func (p *painter) label(it *scene.Item, s style.Resolved) {
	l := it.Label
	if l == nil || l.Empty() {
		return
	}
	c := color(s.Text, s.Opacity)
	if !visible(c) {
		return
	}
	halo := color(s.Halo, s.Opacity)
	haloed := visible(halo) && s.HaloWidth > 0
	d := p.d
	if !p.textAligned {
		d.SetTextAlign(core.TextAlignLeft).SetTextBaseline(core.BaselineAlphabetic)
		p.textAligned = true
	}
	needSave := it.Rotate != 0 || haloed
	if needSave {
		d.Save()
		defer d.Restore()
		if it.Rotate != 0 {
			d.Translate(float32(it.At.X), float32(it.At.Y)).Rotate(float32(it.Rotate*math.Pi/180)).Translate(float32(-it.At.X), float32(-it.At.Y))
		}
		if haloed {
			d.SetStrokeColor(halo).SetLineWidth(float32(s.HaloWidth)).SetLineJoin(core.JoinRound)
			// Invalidate cached strokeColor so the next stroke re-emits DrawStrokeColor
			// for linear op consumers even though Restore resets canvas stroke state.
			p.strokeColor = 0
		}
	}
	top := it.At.Y - l.Height/2
	for _, line := range l.Lines {
		y := top + l.LineHeight/2 + l.Size*0.35
		p.runs = p.runs[:0]
		width := 0.0
		for _, sp := range line {
			if sp.Text == "" && sp.Icon == "" {
				continue
			}
			var r labelRun
			if sp.Icon != "" {
				r = labelRun{icon: sp.Icon, w: sp.Width}
			} else {
				size, dy := l.Size, 0.0
				if sp.Face&(text.Sub|text.Sup) != 0 {
					dy = size / 5
					if sp.Face&text.Sup != 0 {
						dy = -size / 3
					}
					size /= 1.2
				}
				w := sp.Width
				if w == 0 && p.m != nil {
					w = p.m.Width(sp.Text, size, sp.Face&(text.Bold|text.Italic|text.Mono))
				}
				r = labelRun{text: sp.Text, font: font(size, sp.Face), y: dy, w: w, underlined: sp.Face&text.Underline != 0}
			}
			r.x, r.y = width, y+r.y
			p.runs = append(p.runs, r)
			width += r.w
		}
		x := it.At.X
		switch it.Align {
		case scene.Start:
		case scene.End:
			x -= width
		default:
			x -= width / 2
		}
		if haloed {
			for _, r := range p.runs {
				if r.icon == "" {
					d.StrokeText(r.text, float32(x+r.x), float32(r.y), r.font)
				}
			}
		}
		d.SetFillColor(c)
		for _, r := range p.runs {
			if r.icon != "" {
				side := l.Size * 1.1
				p.icon(r.icon, scene.Rect{X: x + r.x, Y: top + l.LineHeight/2 - side/2, W: side, H: side}, s)
			} else {
				d.FillText(r.text, float32(x+r.x), float32(r.y), r.font)
			}
			if r.underlined {
				// A fifteenth of the size thick and a tenth of it below the baseline.
				d.FillRect(float32(x+r.x), float32(r.y+float64(r.font.Size)/10), float32(r.w), float32(max(1, float64(r.font.Size)/15)))
			}
		}
		top += l.LineHeight
	}
}
