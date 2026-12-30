package diagram

// paint follows limumygo, limu's drawing on MyGo (github.com/firede/limu/limumygo, MIT): each item's parts, the markers at its ends and its label, in the colors and measures the look settles for its style. NSGo's canvas strokes, caps, joins and dashes paths as SVG does and strokes text, so a box is a rounded rectangle path, a line is stroked whole and a label's halo is its text stroked, where MyGo needs ways around them.

import (
	"math"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/firede/limu/scene"
	"github.com/firede/limu/style"
	"github.com/firede/limu/text"

	"github.com/nsgo-dev/nsgo/core"
)

// miterLimit is SVG's initial stroke-miterlimit, which limu's scenes leave as it is.
const miterLimit = 4

// compiledScene caches immutable marker outlines, precompiled path ops,
// precomputed label runs, selectable label metadata, resolved theme colors,
// and pre-recorded theme drawings for a scene across paints.
type compiledScene struct {
	once             sync.Once
	items            []compiledItem
	partSlab         []compiledPart
	endSlab          []compiledEnd
	pathOpSlab       []core.DrawOp
	labelSlab        []compiledLabelRun
	estOps           int
	lastOps          atomic.Int32
	hasIconsOrImages bool
	hasDynamicLabels bool

	resolved [2]atomic.Pointer[resolvedScene]
	drawings [2]atomic.Pointer[cachedDrawing]
	paints   [2]atomic.Int32

	selOnce sync.Once
	sel     selectableScene
}

type cachedDrawing struct {
	theme style.Theme
	d     *core.Drawing
}

type compiledItem struct {
	partStart  uint32
	partLen    uint32
	endStart   uint32
	endLen     uint32
	labelStart uint32
	labelLen   uint32
	// labelDynamic is set when a label had an unmeasured span (Width == 0)
	// that must be measured at paint time.
	labelDynamic bool
}

type compiledPart struct {
	paint     scene.Painting
	isPath    bool
	rounded   bool
	validBox  bool
	opStart   uint32
	opEnd     uint32
	x, y      float32
	w, h      float32
	maxRadius float64
}

type compiledEnd struct {
	paint   scene.Painting
	join    style.Join
	isPath  bool
	opStart uint32
	opEnd   uint32
	x, y    float32
	w, h    float32
}

func (c *compiledScene) opsCapacity() int {
	if n := int(c.lastOps.Load()); n > 0 {
		return n
	}
	return c.estOps
}

func appendScenePathOps(dst []core.DrawOp, sp *scene.Path) []core.DrawOp {
	at := 0
	args := sp.Args
	for _, op := range sp.Ops {
		switch op {
		case scene.MoveTo:
			dst = append(dst, core.DrawOp{Kind: core.DrawMoveTo, X: float32(args[at]), Y: float32(args[at+1])})
			at += 2
		case scene.LineTo:
			dst = append(dst, core.DrawOp{Kind: core.DrawLineTo, X: float32(args[at]), Y: float32(args[at+1])})
			at += 2
		case scene.QuadTo:
			dst = append(dst, core.DrawOp{
				Kind: core.DrawQuadTo,
				X1:   float32(args[at]), Y1: float32(args[at+1]),
				X: float32(args[at+2]), Y: float32(args[at+3]),
			})
			at += 4
		case scene.CubeTo:
			dst = append(dst, core.DrawOp{
				Kind: core.DrawCubicTo,
				X1:   float32(args[at]), Y1: float32(args[at+1]),
				X2: float32(args[at+2]), Y2: float32(args[at+3]),
				X: float32(args[at+4]), Y: float32(args[at+5]),
			})
			at += 6
		case scene.Close:
			dst = append(dst, core.DrawOp{Kind: core.DrawClosePath})
		}
	}
	return dst
}

type compiledLabelRun struct {
	text       string
	icon       string
	font       core.Font
	x, y, w    float32
	iconY      float32
	side       float32
	underlined bool
}

type resolvedScene struct {
	theme style.Theme
	dark  bool
	items []resolvedItem
}

type resolvedItem struct {
	fill        core.Color
	stroke      core.Color
	line        core.Color
	hollow      core.Color
	shade       core.Color
	marker      core.Color
	text        core.Color
	textOpaque  core.Color
	halo        core.Color
	strokeWidth float32
	haloWidth   float32
	opacity     float32
	radius      float64
	lineCap     core.LineCap
	lineJoin    core.LineJoin
	dash        []float32
}

func (c *compiledScene) init(sc *scene.Scene) {
	c.once.Do(func() {
		items := make([]compiledItem, len(sc.Items))
		partCount := 0
		endCount := 0
		pathOpCount := 0
		labelCount := 0
		for i := range sc.Items {
			it := &sc.Items[i]
			partCount += len(it.Parts)
			for j := range it.Parts {
				if p := it.Parts[j].Path; p != nil {
					pathOpCount += len(p.Ops)
				}
			}
			if it.Ends[0].Type != "" {
				endCount++
			}
			if it.Ends[1].Type != "" {
				endCount++
			}
			if l := it.Label; l != nil && len(l.Lines) > 0 {
				for _, line := range l.Lines {
					labelCount += len(line)
				}
			}
		}
		var partSlab []compiledPart
		if partCount > 0 {
			partSlab = make([]compiledPart, 0, partCount)
		}
		var endSlab []compiledEnd
		if endCount > 0 {
			endSlab = make([]compiledEnd, 0, endCount)
		}
		var pathOpSlab []core.DrawOp
		if pathOpCount > 0 || endCount > 0 {
			pathOpSlab = make([]core.DrawOp, 0, pathOpCount+endCount*4)
		}
		var labelSlab []compiledLabelRun
		if labelCount > 0 {
			labelSlab = make([]compiledLabelRun, 0, labelCount)
		}
		estOps := 16
		hasIconsOrImages := false
		hasDynamicLabels := false
		for i := range sc.Items {
			it := &sc.Items[i]
			if it.Picture != nil {
				hasIconsOrImages = true
			}
			if len(it.Parts) > 0 {
				pStart := uint32(len(partSlab))
				for j := range it.Parts {
					part := &it.Parts[j]
					if p := part.Path; p != nil {
						opStart := uint32(len(pathOpSlab))
						pathOpSlab = appendScenePathOps(pathOpSlab, p)
						opEnd := uint32(len(pathOpSlab))
						partSlab = append(partSlab, compiledPart{
							paint:   part.Paint,
							isPath:  true,
							opStart: opStart,
							opEnd:   opEnd,
						})
						estOps += int(opEnd-opStart) + 6
					} else {
						partSlab = append(partSlab, compiledPart{
							paint:     part.Paint,
							rounded:   part.Rounded,
							validBox:  part.Box.W >= 0 && part.Box.H >= 0,
							x:         float32(part.Box.X),
							y:         float32(part.Box.Y),
							w:         float32(part.Box.W),
							h:         float32(part.Box.H),
							maxRadius: min(part.Box.W/2, part.Box.H/2),
						})
						estOps += 7
					}
				}
				items[i].partStart = pStart
				items[i].partLen = uint32(len(partSlab)) - pStart
			}
			if it.Ends[0].Type != "" || it.Ends[1].Type != "" {
				start := uint32(len(endSlab))
				for _, m := range it.Ends {
					if m.Type == "" {
						continue
					}
					join := m.Type.Join()
					for _, part := range m.Outline() {
						if part.Path != nil {
							opStart := uint32(len(pathOpSlab))
							pathOpSlab = appendScenePathOps(pathOpSlab, part.Path)
							opEnd := uint32(len(pathOpSlab))
							estOps += int(opEnd-opStart) + 6
							endSlab = append(endSlab, compiledEnd{
								paint:   part.Paint,
								join:    join,
								isPath:  true,
								opStart: opStart,
								opEnd:   opEnd,
							})
						} else {
							estOps += 7
							endSlab = append(endSlab, compiledEnd{
								paint: part.Paint,
								join:  join,
								x:     float32(part.Box.X),
								y:     float32(part.Box.Y),
								w:     float32(part.Box.W),
								h:     float32(part.Box.H),
							})
						}
					}
				}
				items[i].endStart = start
				items[i].endLen = uint32(len(endSlab)) - start
			}
			if l := it.Label; l != nil && len(l.Lines) > 0 {
				start := uint32(len(labelSlab))
				top := it.At.Y - l.Height/2
				side := float32(l.Size * 1.1)
				dynamic := false
				for _, line := range l.Lines {
					y := top + l.LineHeight/2 + l.Size*0.35
					iconY := float32(top + l.LineHeight/2 - float64(side)/2)
					lineStart := len(labelSlab)
					width := 0.0
					for _, sp := range line {
						if sp.Text == "" && sp.Icon == "" {
							continue
						}
						if sp.Icon != "" {
							hasIconsOrImages = true
							labelSlab = append(labelSlab, compiledLabelRun{
								icon:  sp.Icon,
								x:     float32(width),
								iconY: iconY,
								side:  side,
								w:     float32(sp.Width),
							})
							width += sp.Width
							continue
						}
						if sp.Width == 0 {
							dynamic = true
							break
						}
						size, dy := l.Size, 0.0
						if sp.Face&(text.Sub|text.Sup) != 0 {
							dy = size / 5
							if sp.Face&text.Sup != 0 {
								dy = -size / 3
							}
							size /= 1.2
						}
						labelSlab = append(labelSlab, compiledLabelRun{
							text:       sp.Text,
							font:       font(size, sp.Face),
							x:          float32(width),
							y:          float32(y + dy),
							w:          float32(sp.Width),
							underlined: sp.Face&text.Underline != 0,
						})
						width += sp.Width
					}
					if dynamic {
						labelSlab = labelSlab[:start]
						break
					}
					x := it.At.X
					switch it.Align {
					case scene.Start:
					case scene.End:
						x -= width
					default:
						x -= width / 2
					}
					x32 := float32(x)
					for k := lineStart; k < len(labelSlab); k++ {
						labelSlab[k].x += x32
					}
					top += l.LineHeight
				}
				items[i].labelDynamic = dynamic
				if !dynamic {
					items[i].labelStart = start
					items[i].labelLen = uint32(len(labelSlab)) - start
					estOps += int(items[i].labelLen)*2 + 1
				} else {
					hasDynamicLabels = true
					estOps += len(l.Lines)*3 + 2
				}
			}
		}
		c.items = items
		c.partSlab = partSlab
		c.endSlab = endSlab
		c.pathOpSlab = pathOpSlab
		c.labelSlab = labelSlab
		c.estOps = estOps
		c.hasIconsOrImages = hasIconsOrImages
		c.hasDynamicLabels = hasDynamicLabels
	})
}

func makeInkLook(th *style.Theme, dark bool, inkLook *style.Look, inkTheme *style.Theme) *style.Look {
	if th.Bg.A >= 255 {
		return nil
	}
	*inkTheme = *th
	base := &defaultLightTheme
	if dark {
		base = &defaultDarkTheme
	}
	inkTheme.Bg = style.Of(inkTheme.Bg).Over(style.Bg).Color(base)
	*inkLook = style.Look{Theme: inkTheme}
	return inkLook
}

func resolveItemStyle(look, ink *style.Look, it *scene.Item, dashBuf []float32, out *resolvedItem) {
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
	var dash []float32
	if len(s.Dash) > 0 {
		_, dash = appendDashes(dashBuf[:0], s.Dash)
	}
	*out = resolvedItem{
		fill:        color(s.Fill, s.Opacity),
		stroke:      color(s.Stroke, s.Opacity),
		line:        color(s.Line, s.Opacity),
		hollow:      color(s.Hollow, s.Opacity),
		shade:       color(shade(s.Shade, it.Author.Fill.Set()), s.Opacity),
		marker:      color(s.Marker, s.Opacity),
		text:        color(s.Text, s.Opacity),
		textOpaque:  color(s.Text, 1),
		halo:        color(s.Halo, s.Opacity),
		strokeWidth: float32(s.StrokeWidth),
		haloWidth:   float32(s.HaloWidth),
		opacity:     float32(s.Opacity),
		radius:      s.Radius,
		lineCap:     lineCap(s.Cap),
		lineJoin:    lineJoin(s.Join),
		dash:        dash,
	}
}

// sceneIsStatic reports whether sc can be recorded into an immutable per-theme
// drawing (no pictures/icons and no unmeasured dynamic label spans).
func sceneIsStatic(sc *scene.Scene) bool {
	for i := range sc.Items {
		it := &sc.Items[i]
		if it.Picture != nil {
			return false
		}
		if l := it.Label; l != nil && len(l.Lines) > 0 {
			for _, line := range l.Lines {
				for _, sp := range line {
					if sp.Icon != "" {
						return false
					}
					if sp.Text != "" && sp.Width == 0 {
						return false
					}
				}
			}
		}
	}
	return true
}

func resolveSceneItems(sc *scene.Scene, th *style.Theme, dark bool) []resolvedItem {
	look := style.Look{Theme: th}
	// limu picks ink between Fg and Bg by contrast, ignoring alpha, so a background that is not opaque would draw labels and lines that barely show, or none. ink picks and draws them with the background laid over the appearance's instead; look keeps the actual one for patches, hollow markers and separators.
	var inkLook style.Look
	var inkTheme style.Theme
	ink := makeInkLook(th, dark, &inkLook, &inkTheme)
	out := make([]resolvedItem, len(sc.Items))
	var dashSlab []float32
	for i := range sc.Items {
		it := &sc.Items[i]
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
		var dash []float32
		if len(s.Dash) > 0 {
			dashSlab, dash = appendDashes(dashSlab, s.Dash)
		}
		out[i] = resolvedItem{
			fill:        color(s.Fill, s.Opacity),
			stroke:      color(s.Stroke, s.Opacity),
			line:        color(s.Line, s.Opacity),
			hollow:      color(s.Hollow, s.Opacity),
			shade:       color(shade(s.Shade, it.Author.Fill.Set()), s.Opacity),
			marker:      color(s.Marker, s.Opacity),
			text:        color(s.Text, s.Opacity),
			textOpaque:  color(s.Text, 1),
			halo:        color(s.Halo, s.Opacity),
			strokeWidth: float32(s.StrokeWidth),
			haloWidth:   float32(s.HaloWidth),
			opacity:     float32(s.Opacity),
			radius:      s.Radius,
			lineCap:     lineCap(s.Cap),
			lineJoin:    lineJoin(s.Join),
			dash:        dash,
		}
	}
	return out
}

func (c *compiledScene) resolvedFor(sc *scene.Scene, th *style.Theme, dark bool) []resolvedItem {
	slot := 0
	if dark {
		slot = 1
	}
	if cur := c.resolved[slot].Load(); cur != nil && cur.dark == dark && cur.theme == *th {
		return cur.items
	}
	items := resolveSceneItems(sc, th, dark)
	c.resolved[slot].Store(&resolvedScene{theme: *th, dark: dark, items: items})
	return items
}

// recordDrawing records sc painted with th into an immutable cached drawing
// for slot (0 = light, 1 = dark) so repeated paints replay via AppendDrawing
// without re-running the painter or allocating slabs.
func (c *compiledScene) recordDrawing(sc *scene.Scene, th *style.Theme, dark bool, slot int) *core.Drawing {
	rec := core.NewDrawing(nil)
	need := c.opsCapacity()
	if need <= 0 {
		need = len(sc.Items)*12 + 16
	}
	rec.Ops = slices.Grow(rec.Ops, need)
	look := style.Look{Theme: th}
	var inkLook style.Look
	var inkTheme style.Theme
	ink := makeInkLook(th, dark, &inkLook, &inkTheme)
	var rs resolvedItem
	var dashStack [8]float32
	p := painter{d: rec}
	for i := range sc.Items {
		it := &sc.Items[i]
		resolveItemStyle(&look, ink, it, dashStack[:0], &rs)
		p.parts(it, nil, nil, nil, &rs)
		p.ends(it, nil, nil, nil, &rs)
		p.label(it, nil, nil, &rs)
	}
	if wrote := int32(len(rec.Ops)); wrote > c.lastOps.Load() {
		c.lastOps.Store(wrote)
	}
	c.drawings[slot].Store(&cachedDrawing{theme: *th, d: rec})
	return rec
}

// cachedDrawingFor returns a cached recording for (th, dark) once this scene
// has been painted at least three times, so one-shot and streaming diagrams
// (which typically paint once or twice across a resize) never pay an extra
// recording or slab compilation allocation.
func (c *compiledScene) cachedDrawingFor(sc *scene.Scene, th *style.Theme, dark bool) (*core.Drawing, int32) {
	slot := 0
	if dark {
		slot = 1
	}
	if cur := c.drawings[slot].Load(); cur != nil && cur.theme == *th {
		return cur.d, 3
	}
	n := c.paints[slot].Add(1)
	if n >= 3 && sceneIsStatic(sc) {
		return c.recordDrawing(sc, th, dark, slot), n
	}
	return nil, n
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
	cx     *core.Scope
	d      *core.Drawing
	m      *measurer
	icons  map[string]*core.SVG
	images map[string]core.Size
	runs   []labelRun

	fillInit        bool
	fillColor       core.Color
	miterSet        bool
	strokeColorInit bool
	strokeColor     core.Color
	lineWidthInit   bool
	lineWidth       float32
	lineCapInit     bool
	lineCap         core.LineCap
	lineJoinInit    bool
	lineJoin        core.LineJoin
	dashBuf         [8]float32
	dashLen         int
	dashSlice       []float32
	textAligned     bool
}

// paint draws sc on d, in the order of its items, resolving theme's colors in cx and measuring its labels' spans with m when needed.
func paint(cx *core.Scope, d *core.Drawing, sc *scene.Scene, compiled *compiledScene, theme *Theme, dark bool, m *measurer, icons map[string]*core.SVG, images map[string]core.Size) {
	var thBuf style.Theme
	th := theme.resolveInto(cx, &thBuf, dark)
	paintTheme(cx, d, sc, compiled, th, dark, m, icons, images, 0, false)
}

func paintTheme(cx *core.Scope, d *core.Drawing, sc *scene.Scene, compiled *compiledScene, th *style.Theme, dark bool, m *measurer, icons map[string]*core.SVG, images map[string]core.Size, initFill core.Color, hasInitFill bool) {
	var paintCount int32
	if compiled != nil {
		var rec *core.Drawing
		rec, paintCount = compiled.cachedDrawingFor(sc, th, dark)
		if rec != nil {
			d.AppendDrawing(rec)
			return
		}
	}
	opsBefore := len(d.Ops)
	// On one-shot and first-two paints (streaming diagrams, initial mounts) or
	// when compiled is nil, paint directly from sc resolving styles on the stack
	// to avoid allocating compiledScene slabs and resolvedScene slices.
	if compiled == nil || paintCount < 3 {
		need := len(sc.Items)*12 + 16
		if compiled != nil {
			if capHint := compiled.opsCapacity(); capHint > 0 {
				need = capHint
			}
		}
		if cap(d.Ops)-opsBefore < need {
			d.Ops = slices.Grow(d.Ops, need)
		}
		look := style.Look{Theme: th}
		var inkLook style.Look
		var inkTheme style.Theme
		ink := makeInkLook(th, dark, &inkLook, &inkTheme)
		var rs resolvedItem
		var dashStack [8]float32
		p := painter{
			cx:        cx,
			d:         d,
			m:         m,
			icons:     icons,
			images:    images,
			fillColor: initFill,
			fillInit:  hasInitFill,
		}
		for i := range sc.Items {
			it := &sc.Items[i]
			resolveItemStyle(&look, ink, it, dashStack[:0], &rs)
			p.parts(it, nil, nil, nil, &rs)
			p.ends(it, nil, nil, nil, &rs)
			p.picture(it, &rs)
			p.label(it, nil, nil, &rs)
		}
		if compiled != nil {
			if wrote := int32(len(d.Ops) - opsBefore); wrote > compiled.lastOps.Load() {
				compiled.lastOps.Store(wrote)
			}
		}
		return
	}
	// Repeated paints of scenes with icons/images or dynamic labels use
	// precompiled slabs and cached theme styles.
	compiled.init(sc)
	if need := compiled.opsCapacity(); need > 0 && cap(d.Ops)-opsBefore < need {
		d.Ops = slices.Grow(d.Ops, need)
	}
	cItems := compiled.items
	partSlab := compiled.partSlab
	endSlab := compiled.endSlab
	pathOpSlab := compiled.pathOpSlab
	labelSlab := compiled.labelSlab
	rItems := compiled.resolvedFor(sc, th, dark)
	p := painter{
		cx:        cx,
		d:         d,
		m:         m,
		icons:     icons,
		images:    images,
		fillColor: initFill,
		fillInit:  hasInitFill,
	}
	for i := range sc.Items {
		it := &sc.Items[i]
		rs := &rItems[i]
		var ci *compiledItem
		if i < len(cItems) {
			ci = &cItems[i]
		}
		p.parts(it, ci, partSlab, pathOpSlab, rs)
		p.ends(it, ci, endSlab, pathOpSlab, rs)
		p.picture(it, rs)
		p.label(it, ci, labelSlab, rs)
	}
	if wrote := int32(len(d.Ops) - opsBefore); wrote > compiled.lastOps.Load() {
		compiled.lastOps.Store(wrote)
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

// limuColor is c, a concrete color packed as 0xRRGGBBAA, as limu takes it.
func limuColor(c core.Color) style.Color {
	return style.Color{R: uint8(c >> 24), G: uint8(c >> 16), B: uint8(c >> 8), A: uint8(c)}
}

// emitPath writes sp's operations directly onto d's current path.
func emitPath(d *core.Drawing, sp *scene.Path) {
	at := 0
	args := sp.Args
	for _, op := range sp.Ops {
		switch op {
		case scene.MoveTo:
			d.MoveTo(float32(args[at]), float32(args[at+1]))
			at += 2
		case scene.LineTo:
			d.LineTo(float32(args[at]), float32(args[at+1]))
			at += 2
		case scene.QuadTo:
			d.QuadTo(float32(args[at]), float32(args[at+1]), float32(args[at+2]), float32(args[at+3]))
			at += 4
		case scene.CubeTo:
			d.CubicTo(float32(args[at]), float32(args[at+1]), float32(args[at+2]), float32(args[at+3]), float32(args[at+4]), float32(args[at+5]))
			at += 6
		case scene.Close:
			d.ClosePath()
		}
	}
}

func emitBox(d *core.Drawing, r scene.Rect, radius float64) {
	if radius > 0 {
		d.RoundRect(float32(r.X), float32(r.Y), float32(r.W), float32(r.H), float32(radius))
	} else {
		d.Rect(float32(r.X), float32(r.Y), float32(r.W), float32(r.H))
	}
}

func (p *painter) setFill(c core.Color) {
	if !p.fillInit || p.fillColor != c {
		p.d.SetFillColor(c)
		p.fillColor = c
		p.fillInit = true
	}
}

func (p *painter) clearDash() {
	if p.dashLen > 0 || len(p.dashSlice) > 0 {
		p.d.SetLineDash()
		p.dashLen = 0
		p.dashSlice = nil
	}
}

func (p *painter) setDash(ds []float32) {
	if len(ds) == 0 {
		p.clearDash()
		return
	}
	if len(ds) <= len(p.dashBuf) {
		if len(p.dashSlice) == 0 && p.dashLen == len(ds) {
			same := true
			for i, v := range ds {
				if p.dashBuf[i] != v {
					same = false
					break
				}
			}
			if same {
				return
			}
		}
		p.d.SetLineDash(ds...)
		p.dashLen = copy(p.dashBuf[:], ds)
		p.dashSlice = nil
		return
	}
	if len(p.dashSlice) == len(ds) {
		same := true
		for i, v := range ds {
			if p.dashSlice[i] != v {
				same = false
				break
			}
		}
		if same {
			return
		}
	}
	p.d.SetLineDash(ds...)
	p.dashLen = 0
	p.dashSlice = ds
}

// parts draws the parts of an item's outline, paths and boxes, a box's corners rounded by the style's radius when it is Rounded, each filled and stroked as its Paint says.
func (p *painter) parts(it *scene.Item, ci *compiledItem, partSlab []compiledPart, pathOpSlab []core.DrawOp, rs *resolvedItem) {
	if ci != nil {
		parts := partSlab[ci.partStart : ci.partStart+ci.partLen]
		for j := range parts {
			cp := &parts[j]
			fill, stroke := rs.fill, rs.stroke
			switch cp.paint {
			case scene.StrokeOnly:
				fill = 0
			case scene.FillOnly:
				stroke = 0
			case scene.Solid:
				fill = rs.line
			case scene.Hollow:
				fill = rs.hollow
			case scene.Shade:
				stroke = 0
				fill = rs.shade
			case scene.Dot:
				stroke = 0
				fill = rs.marker
			}
			doFill := visible(fill)
			doStroke := visible(stroke) && rs.strokeWidth > 0
			if !doFill && !doStroke {
				continue
			}
			if cp.isPath {
				p.d.BeginPath()
				p.d.Ops = append(p.d.Ops, pathOpSlab[cp.opStart:cp.opEnd]...)
			} else {
				if !cp.validBox {
					continue
				}
				p.d.BeginPath()
				if cp.rounded && rs.radius > 0 {
					p.d.RoundRect(cp.x, cp.y, cp.w, cp.h, float32(min(rs.radius, cp.maxRadius)))
				} else {
					p.d.Rect(cp.x, cp.y, cp.w, cp.h)
				}
			}
			if doFill {
				p.setFill(fill)
				p.d.Fill()
			}
			if doStroke {
				p.strokeCurrent(stroke, rs.strokeWidth, rs.lineCap, rs.lineJoin, rs.dash)
			}
		}
		return
	}
	for j := range it.Parts {
		part := &it.Parts[j]
		fill, stroke := rs.fill, rs.stroke
		switch part.Paint {
		case scene.StrokeOnly:
			fill = 0
		case scene.FillOnly:
			stroke = 0
		case scene.Solid:
			fill = rs.line
		case scene.Hollow:
			fill = rs.hollow
		case scene.Shade:
			stroke = 0
			fill = rs.shade
		case scene.Dot:
			stroke = 0
			fill = rs.marker
		}
		doFill := visible(fill)
		doStroke := visible(stroke) && rs.strokeWidth > 0
		if !doFill && !doStroke {
			continue
		}
		if part.Path != nil {
			p.d.BeginPath()
			emitPath(p.d, part.Path)
		} else {
			if part.Box.W < 0 || part.Box.H < 0 {
				continue
			}
			radius := 0.0
			if part.Rounded {
				radius = min(max(rs.radius, 0), part.Box.W/2, part.Box.H/2)
			}
			p.d.BeginPath()
			emitBox(p.d, part.Box, radius)
		}
		if doFill {
			p.setFill(fill)
			p.d.Fill()
		}
		if doStroke {
			p.strokeCurrent(stroke, rs.strokeWidth, rs.lineCap, rs.lineJoin, rs.dash)
		}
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

// strokeCurrent strokes the drawing's current path with the given color, width, cap, join and dash.
func (p *painter) strokeCurrent(c core.Color, lw float32, lc core.LineCap, lj core.LineJoin, dash []float32) {
	if !p.miterSet {
		p.d.SetMiterLimit(miterLimit)
		p.miterSet = true
	}
	if !p.strokeColorInit || p.strokeColor != c {
		p.d.SetStrokeColor(c)
		p.strokeColor = c
		p.strokeColorInit = true
	}
	if !p.lineWidthInit || p.lineWidth != lw {
		p.d.SetLineWidth(lw)
		p.lineWidth = lw
		p.lineWidthInit = true
	}
	if !p.lineCapInit || p.lineCap != lc {
		p.d.SetLineCap(lc)
		p.lineCap = lc
		p.lineCapInit = true
	}
	if !p.lineJoinInit || p.lineJoin != lj {
		p.d.SetLineJoin(lj)
		p.lineJoin = lj
		p.lineJoinInit = true
	}
	p.setDash(dash)
	p.d.Stroke()
}

func (p *painter) setHaloStroke(c core.Color, lw float32) {
	if !p.strokeColorInit || p.strokeColor != c {
		p.d.SetStrokeColor(c)
		p.strokeColor = c
		p.strokeColorInit = true
	}
	if !p.lineWidthInit || p.lineWidth != lw {
		p.d.SetLineWidth(lw)
		p.lineWidth = lw
		p.lineWidthInit = true
	}
	if !p.lineJoinInit || p.lineJoin != core.JoinRound {
		p.d.SetLineJoin(core.JoinRound)
		p.lineJoin = core.JoinRound
		p.lineJoinInit = true
	}
}

// appendDashes appends a valid dash pattern to slab and returns the updated slab and subslice,
// or nil for a pattern SVG draws solid.
func appendDashes(slab []float32, dash []float64) ([]float32, []float32) {
	total := 0.0
	for _, l := range dash {
		if !(l >= 0) || l > math.MaxFloat32 {
			return slab, nil
		}
		total += l
	}
	if !(total > 0) || total > math.MaxFloat32 {
		return slab, nil
	}
	start := len(slab)
	for _, l := range dash {
		slab = append(slab, float32(l))
	}
	return slab, slab[start:len(slab):len(slab)]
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
func (p *painter) ends(it *scene.Item, ci *compiledItem, endSlab []compiledEnd, pathOpSlab []core.DrawOp, rs *resolvedItem) {
	if it.Ends[0].Type == "" && it.Ends[1].Type == "" {
		return
	}
	fill, line := rs.marker, rs.stroke
	if !visible(fill) && !visible(line) {
		return
	}
	if ci != nil {
		ends := endSlab[ci.endStart : ci.endStart+ci.endLen]
		for i := range ends {
			p.drawCompiledEnd(&ends[i], pathOpSlab, fill, line, rs)
		}
		return
	}
	for _, m := range it.Ends {
		if m.Type == "" {
			continue
		}
		join := m.Type.Join()
		for _, part := range m.Outline() {
			p.drawEnd(&part, fill, line, rs, join)
		}
	}
}

func (p *painter) drawCompiledEnd(ce *compiledEnd, pathOpSlab []core.DrawOp, fill, line core.Color, rs *resolvedItem) {
	var fillColor core.Color
	doFill := false
	doStroke := false
	switch ce.paint {
	case scene.FillOnly, scene.Solid:
		fillColor = fill
		doFill = visible(fillColor)
	case scene.FillAndStroke:
		fillColor = fill
		doFill = visible(fillColor)
		doStroke = visible(line) && rs.strokeWidth > 0
	case scene.StrokeOnly:
		doStroke = visible(line) && rs.strokeWidth > 0
	case scene.Hollow:
		fillColor = rs.hollow
		doFill = visible(fillColor)
		doStroke = visible(line) && rs.strokeWidth > 0
	}
	if !doFill && !doStroke {
		return
	}
	p.d.BeginPath()
	if ce.isPath {
		p.d.Ops = append(p.d.Ops, pathOpSlab[ce.opStart:ce.opEnd]...)
	} else {
		p.d.Rect(ce.x, ce.y, ce.w, ce.h)
	}
	if doFill {
		p.setFill(fillColor)
		p.d.Fill()
	}
	if doStroke {
		lj := rs.lineJoin
		if ce.join.Set() {
			lj = lineJoin(ce.join)
		}
		p.strokeCurrent(line, rs.strokeWidth, rs.lineCap, lj, nil)
	}
}

func (p *painter) drawEnd(part *scene.Part, fill, line core.Color, rs *resolvedItem, join style.Join) {
	var fillColor core.Color
	doFill := false
	doStroke := false
	switch part.Paint {
	case scene.FillOnly, scene.Solid:
		fillColor = fill
		doFill = visible(fillColor)
	case scene.FillAndStroke:
		fillColor = fill
		doFill = visible(fillColor)
		doStroke = visible(line) && rs.strokeWidth > 0
	case scene.StrokeOnly:
		doStroke = visible(line) && rs.strokeWidth > 0
	case scene.Hollow:
		fillColor = rs.hollow
		doFill = visible(fillColor)
		doStroke = visible(line) && rs.strokeWidth > 0
	}
	if !doFill && !doStroke {
		return
	}
	p.d.BeginPath()
	if part.Path != nil {
		emitPath(p.d, part.Path)
	} else {
		emitBox(p.d, part.Box, 0)
	}
	if doFill {
		p.setFill(fillColor)
		p.d.Fill()
	}
	if doStroke {
		lj := rs.lineJoin
		if join.Set() {
			lj = lineJoin(join)
		}
		p.strokeCurrent(line, rs.strokeWidth, rs.lineCap, lj, nil)
	}
}

// label draws an item's label about its At as limu's SVG places it: each line centered on it, or starting or ending there as its Align says, its baseline 0.35 of the label's size below the middle of its line, and the whole turned by Rotate degrees. A span is set in its face, a Sub or Sup span 1.2 times smaller and lowered a fifth or raised a third of the size, and an Underline span underlined. A label's halo, which keeps it clear of the lines under it, is its text stroked first.
func (p *painter) label(it *scene.Item, ci *compiledItem, labelSlab []compiledLabelRun, rs *resolvedItem) {
	l := it.Label
	if l == nil || len(l.Lines) == 0 {
		return
	}
	c := rs.text
	if !visible(c) {
		return
	}
	halo := rs.halo
	haloed := visible(halo) && rs.haloWidth > 0
	d := p.d
	if ci != nil && !ci.labelDynamic {
		runs := labelSlab[ci.labelStart : ci.labelStart+ci.labelLen]
		if len(runs) == 0 {
			return
		}
		if !p.textAligned {
			d.SetTextAlign(core.TextAlignLeft).SetTextBaseline(core.BaselineAlphabetic)
			p.textAligned = true
		}
		if haloed {
			p.clearDash()
		}
		rotated := it.Rotate != 0
		if rotated {
			d.Save()
			d.Translate(float32(it.At.X), float32(it.At.Y)).Rotate(float32(it.Rotate*math.Pi/180)).Translate(float32(-it.At.X), float32(-it.At.Y))
			if haloed {
				d.SetStrokeColor(halo).SetLineWidth(rs.haloWidth).SetLineJoin(core.JoinRound)
				p.strokeColorInit = false
				p.lineWidthInit = false
				p.lineJoinInit = false
			}
		} else if haloed {
			p.setHaloStroke(halo, rs.haloWidth)
		}
		if haloed {
			for i := range runs {
				r := &runs[i]
				if r.icon == "" {
					d.StrokeText(r.text, r.x, r.y, r.font)
				}
			}
		}
		for i := range runs {
			r := &runs[i]
			if r.icon != "" {
				p.icon(r.icon, scene.Rect{X: float64(r.x), Y: float64(r.iconY), W: float64(r.side), H: float64(r.side)}, rs)
			} else {
				p.setFill(c)
				d.FillText(r.text, r.x, r.y, r.font)
			}
			if r.underlined {
				p.setFill(c)
				// A fifteenth of the size thick and a tenth of it below the baseline.
				fs := float64(r.font.Size)
				d.BeginPath().Rect(r.x, r.y+float32(fs/10), r.w, float32(max(1, fs/15))).Fill()
			}
		}
		if rotated {
			d.Restore()
			p.fillInit = false
		}
		return
	}
	if !p.textAligned {
		d.SetTextAlign(core.TextAlignLeft).SetTextBaseline(core.BaselineAlphabetic)
		p.textAligned = true
	}
	if haloed {
		p.clearDash()
	}
	rotated := it.Rotate != 0
	if rotated {
		d.Save()
		d.Translate(float32(it.At.X), float32(it.At.Y)).Rotate(float32(it.Rotate*math.Pi/180)).Translate(float32(-it.At.X), float32(-it.At.Y))
		if haloed {
			d.SetStrokeColor(halo).SetLineWidth(rs.haloWidth).SetLineJoin(core.JoinRound)
			p.strokeColorInit = false
			p.lineWidthInit = false
			p.lineJoinInit = false
		}
	} else if haloed {
		p.setHaloStroke(halo, rs.haloWidth)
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
				if w == 0 {
					if p.m == nil && p.cx != nil {
						p.m = newMeasurer(p.cx)
					}
					if p.m != nil {
						w = p.m.Width(sp.Text, size, sp.Face&(text.Bold|text.Italic|text.Mono))
					}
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
		for _, r := range p.runs {
			if r.icon != "" {
				side := l.Size * 1.1
				p.icon(r.icon, scene.Rect{X: x + r.x, Y: top + l.LineHeight/2 - side/2, W: side, H: side}, rs)
			} else {
				p.setFill(c)
				d.FillText(r.text, float32(x+r.x), float32(r.y), r.font)
			}
			if r.underlined {
				p.setFill(c)
				// A fifteenth of the size thick and a tenth of it below the baseline.
				d.BeginPath().Rect(float32(x+r.x), float32(r.y+float64(r.font.Size)/10), float32(r.w), float32(max(1, float64(r.font.Size)/15))).Fill()
			}
		}
		top += l.LineHeight
	}
	if rotated {
		d.Restore()
		p.fillInit = false
	}
}
