package formula

import (
	"container/list"
	"context"
	_ "embed"
	"errors"
	"sync"
	"sync/atomic"

	"github.com/caelyreth/untie"
	"github.com/caelyreth/untie/display"
	"github.com/caelyreth/untie/identity"

	"github.com/nsgo-dev/nsgo-rich/formula/locales"
	"github.com/nsgo-dev/nsgo/core"
)

// newCMMath is New Computer Modern Math Book, unmodified (fonts/LICENSE).
//
//go:embed fonts/NewCMMath-Book.otf
var newCMMath []byte

// Fonts are a renderer's fonts, OpenType files: Math, with a MATH table, lays the formulas out; Text, else Math, sets \text and \operatorname; and Fallbacks are tried in order for characters the others lack. Text runs these fonts cannot cover use the platform's system fonts. The app is responsible for its fonts' licenses.
type Fonts struct {
	Math      []byte
	Text      []byte
	Fallbacks [][]byte
}

// mathEngine is Untie's layout engine: localEngine in-process on native targets
// (and as a fallback on the web), or workerEngine backed by a browser Web Worker
// so parsing New Computer Modern Math never stalls the page's thread.
type mathEngine interface {
	LayoutContext(ctx context.Context, expr *untie.Expr, style untie.Style) (*untie.Box, error)
	LayoutContextWithOptions(ctx context.Context, expr *untie.Expr, style untie.Style, opts untie.LayoutOptions) (*untie.Box, error)
	layoutSystemText(root *untie.Formula, key layoutKey, missing []untie.MissingFallback, language string, measured []textMeasure) (*untie.Box, error)
}

type localEngine struct {
	*untie.Engine
}

func (e localEngine) layoutSystemText(root *untie.Formula, key layoutKey, _ []untie.MissingFallback, _ string, _ []textMeasure) (*untie.Box, error) {
	mode := untie.Inline
	if key.display {
		mode = untie.Display
	}
	return e.LayoutFormulaContextWithOptions(context.Background(), root, mode, key.style(), untie.LayoutOptions{Recovery: untie.RecoveryVisible})
}

func loadUntieEngine(fonts Fonts) (*untie.Engine, error) {
	if len(fonts.Math) == 0 {
		return nil, errors.New("formula: no math font")
	}
	config := untie.FontSetConfig{Math: untie.FontFace{Bytes: fonts.Math}}
	if len(fonts.Text) > 0 {
		config.Text = &untie.FontFace{Bytes: fonts.Text}
	}
	for _, f := range fonts.Fallbacks {
		config.Fallbacks = append(config.Fallbacks, untie.FontFace{Bytes: f})
	}
	set, err := untie.LoadFontSet(config)
	if err != nil {
		return nil, err
	}
	return untie.NewEngine(set, untie.Limits{})
}

func loadLocalEngine(fonts Fonts) (mathEngine, error) {
	engine, err := loadUntieEngine(fonts)
	if err != nil {
		return nil, err
	}
	return localEngine{engine}, nil
}

// Renderer lays formulas out in one set of fonts and keeps the last layouts it made, as shapes ready to draw. Missing text runs are measured and drawn by each View with its platform text engine. It is safe for concurrent use, so the engines of a process share one.
type Renderer struct {
	fonts  Fonts
	engine func() (mathEngine, error)
	// loaded is set once engine has returned.
	loaded atomic.Bool

	mu      sync.Mutex
	entries map[layoutKey]*list.Element
	order   list.List // of *layout, the most recent first
}

// cacheSize is how many layouts a renderer keeps.
const cacheSize = 256

// referenceSize is the font size formulas are laid out at, which drawing scales to the font size a formula inherits: layout is linear in the size.
const referenceSize = 100

// NewRenderer prepares a renderer for fonts, parsing and validating them, which takes a while for a large font: about 120 ms for New Computer Modern Math on an M-series Mac, and runs in a Web Worker in browsers so the page's thread stays responsive. It fails when Math has no usable MATH table.
func NewRenderer(fonts Fonts) (*Renderer, error) {
	r := newRenderer(fonts)
	if _, err := r.engine(); err != nil {
		return nil, err
	}
	return r, nil
}

func newRenderer(fonts Fonts) *Renderer {
	r := &Renderer{fonts: fonts, entries: map[layoutKey]*list.Element{}}
	r.engine = sync.OnceValues(func() (mathEngine, error) {
		defer r.loaded.Store(true)
		return loadMathEngine(fonts)
	})
	return r
}

var defaultRenderer = sync.OnceValue(func() *Renderer { return newRenderer(Fonts{Math: newCMMath}) })

// Default returns the renderer of the embedded New Computer Modern Math Book, whose font loads on first use: a View waits for it off the engine's goroutine.
func Default() *Renderer { return defaultRenderer() }

// layoutKey is what a layout is made from.
type layoutKey struct {
	source  string
	dialect Dialect
	display bool
	// maxWidth is the display frame at referenceSize, zero when unbounded.
	maxWidth float32
}

func (key layoutKey) style() untie.Style {
	return untie.Style{Size: referenceSize, MaxWidth: key.maxWidth, Align: untie.AlignCenter}
}

// cachedMeta lazily builds and caches a formula's AltDescription and
// ClipboardItem (including Presentation MathML) once per cached layout,
// sharing the already-parsed *untie.Expr between both and releasing it once
// both have completed so no duplicate parse is needed.
type cachedMeta struct {
	expr      atomic.Pointer[untie.Expr]
	remaining atomic.Int32

	altOnce sync.Once
	desc    *display.AltDescription

	copyOnce sync.Once
	item     core.ClipboardItem
}

func newCachedMeta(expr *untie.Expr, eagerDesc *display.AltDescription) *cachedMeta {
	m := &cachedMeta{desc: eagerDesc}
	m.expr.Store(expr)
	if eagerDesc != nil {
		m.remaining.Store(1)
	} else {
		m.remaining.Store(2)
	}
	return m
}

func (m *cachedMeta) releaseExpr() {
	if m.remaining.Add(-1) == 0 {
		m.expr.Store(nil)
	}
}

func (m *cachedMeta) description() *display.AltDescription {
	if m == nil {
		return nil
	}
	if m.desc != nil {
		return m.desc
	}
	m.altOnce.Do(func() {
		if expr := m.expr.Load(); expr != nil {
			m.desc = expr.Alt().Description
		}
		m.releaseExpr()
	})
	return m.desc
}

func (m *cachedMeta) clipboard(key layoutKey) *core.ClipboardItem {
	m.copyOnce.Do(func() {
		if expr := m.expr.Load(); expr != nil {
			m.item = clipboardItemFromExpr(expr, key.source, key.dialect, key.display)
		} else {
			m.item = ClipboardItem(key.source, key.dialect, key.display)
		}
		m.releaseExpr()
	})
	return &m.item
}

type cachedSpeech struct {
	msgs locales.Messages
	text string
}

// layout is a formula laid out: its size in ems and its shapes, in ems from its top left corner, in runs of one paint.
type layout struct {
	key layoutKey
	em  core.EmBox
	box *untie.Box
	// description is populated eagerly for unloaded (!drawn) layouts; drawn layouts compute it lazily via meta.
	description *display.AltDescription
	// speech caches the spoken description for the most recently queried locale.
	speech   atomic.Pointer[cachedSpeech]
	runs     []paintRun
	estOps   int
	hasRules bool
	// meta lazily caches the formula's AltDescription and clipboard representations across mounts and font-load upgrades.
	meta *cachedMeta
	// textExpr is retained only when a platform must supply missing text runs.
	textExpr *untie.Expr
	missing  []untie.MissingFallback
	// failed is set when the formula could not be laid out at all, past its limits, or its renderer's fonts did not load: it shows its source.
	failed bool
	// drawn is set once runs and em are made, with the renderer's fonts.
	drawn bool
}

func (l *layout) speak(msgs locales.Messages) string {
	if l == nil {
		return msgs.Formula()
	}
	if c := l.speech.Load(); c != nil && c.msgs == msgs {
		return c.text
	}
	desc := l.description
	if desc == nil {
		desc = l.meta.description()
	}
	text := speak(msgs, desc)
	l.speech.Store(&cachedSpeech{msgs: msgs, text: text})
	return text
}

func (l *layout) clipboard() *core.ClipboardItem {
	if l == nil || l.key.source == "" {
		return nil
	}
	if l.meta == nil {
		item := ClipboardItem(l.key.source, l.key.dialect, l.key.display)
		return &item
	}
	return l.meta.clipboard(l.key)
}

// paintRun is a glyph path, a rule or one system text run, filled in one paint. Rules keep their snapping axis until drawing knows the final font size and display density.
type paintRun struct {
	paint  display.Paint
	ops    []core.DrawOp
	rect   untie.Rect
	snap   display.SnapAxis
	isRule bool
	text   *systemRun
}

func (r *paintRun) draw(d *core.Drawing, grid display.PixelGrid) {
	if t := r.text; t != nil {
		// Shape at the measured reference size too: browser fonts round advances differently at a one-point size.
		d.Save()
		d.Translate(t.x, t.y)
		d.Scale(t.scale/referenceSize, t.scale/referenceSize)
		d.FillText(t.text, 0, 0, t.font)
		d.Restore()
		return
	}
	if !r.isRule {
		if len(r.ops) == 0 {
			return
		}
		d.BeginPath()
		d.Ops = append(d.Ops, r.ops...)
		d.Fill()
		return
	}
	b := grid.SnapRect(r.rect, r.snap)
	d.BeginPath().Rect(b.X, b.Y, b.Width, b.Height).Fill()
}

// parsed returns the layout of key with its description, its shapes made once the renderer's fonts have loaded and draw is set.
func (r *Renderer) parsed(key layoutKey, draw bool) *layout {
	r.mu.Lock()
	el, ok := r.entries[key]
	if ok && el != r.order.Front() {
		r.order.MoveToFront(el)
	}
	var l *layout
	if ok {
		l = el.Value.(*layout)
	}
	r.mu.Unlock()
	if ok && (l.drawn || !draw) {
		return l
	}
	// Made outside the lock: another goroutine may make the same, and the last stays.
	var prevMeta *cachedMeta
	if l != nil {
		prevMeta = l.meta
	}
	l = r.make(key, draw)
	r.mu.Lock()
	defer r.mu.Unlock()
	if el, ok := r.entries[key]; ok {
		if prev := el.Value.(*layout); prev != nil && prev.meta != nil {
			l.meta = prev.meta
		} else if prevMeta != nil {
			l.meta = prevMeta
		}
		el.Value = l
		r.order.MoveToFront(el)
	} else {
		if prevMeta != nil {
			l.meta = prevMeta
		}
		r.entries[key] = r.order.PushFront(l)
		for r.order.Len() > cacheSize {
			last := r.order.Back()
			delete(r.entries, last.Value.(*layout).key)
			r.order.Remove(last)
		}
	}
	return l
}

// make parses key's formula and, with draw, lays it out.
func (r *Renderer) make(key layoutKey, draw bool) *layout {
	dialect, mode := untie.TeX, untie.Inline
	if key.dialect == Typst {
		dialect = untie.Typst
	}
	if key.display {
		mode = untie.Display
	}
	expr := untie.Parse(key.source, dialect, mode, untie.ParseOptions{})
	l := &layout{key: key}
	// Wrapped display layouts (maxWidth > 0) inherit their label and clipboard
	// data from the natural layout, so skip building AltDescription and metadata cache.
	if key.maxWidth == 0 {
		if !draw {
			l.description = expr.Alt().Description
			l.meta = newCachedMeta(expr, l.description)
		} else {
			l.meta = newCachedMeta(expr, nil)
		}
	}
	if !draw {
		return l
	}
	l.drawn = true
	engine, err := r.engine()
	if err != nil {
		l.failed = true
		return l
	}
	box, err := engine.LayoutContextWithOptions(context.Background(), expr, key.style(),
		untie.LayoutOptions{Recovery: untie.RecoveryVisible})
	if err != nil || box == nil {
		l.failed = true
		return l
	}
	if box.FontUsage.NeedsFallback() {
		l.textExpr, l.missing = expr, box.FontUsage.Missing
	}
	l.drawBox(box, nil)
	return l
}

// drawBox makes l's runs from box, keeping native text in the same order as Untie's shapes. A filled IR box in texts is only a positioning marker; it never reaches the canvas as a rectangle.
func (l *layout) drawBox(box *untie.Box, texts map[identity.NodeID]systemRun) {
	if box == nil {
		l.failed = true
		return
	}
	l.box = box
	// The canvas holds the ink that reaches past the box (Box.Overflow) too: canvases clip on the web and Linux, so a narrower canvas would cut it.
	b := box.Bounds()
	bx, by := b.X, b.Y
	const invRef = float32(1) / referenceSize
	l.em = core.EmBox{Width: b.Width * invRef, Ascent: -by * invRef, Descent: (b.Height + by) * invRef}
	if len(box.Items) == 0 {
		return
	}
	hasTexts := len(texts) > 0
	var textSlab []systemRun
	if hasTexts {
		textSlab = make([]systemRun, 0, len(texts))
	}
	paths := box.Paths
	runCount := 0
	totalSegs := 0
	var prevPaint display.Paint
	inGlyphRun := false
	for i := range box.Items {
		item := &box.Items[i]
		switch item.Kind {
		case display.ItemGlyphPath:
			if item.PathIndex >= 0 && item.PathIndex < len(paths) {
				totalSegs += len(paths[item.PathIndex].Segments)
			}
			if !inGlyphRun || prevPaint != item.Paint {
				runCount++
				prevPaint = item.Paint
				inGlyphRun = true
			}
		case display.ItemRule:
			runCount++
			inGlyphRun = false
		}
	}
	l.runs = make([]paintRun, 0, runCount)
	l.hasRules = false
	var opsSlab []core.DrawOp
	if totalSegs > 0 {
		opsSlab = make([]core.DrawOp, totalSegs)
	}
	opIdx := 0
	runOpStart := 0
	var run *paintRun
	finishRun := func() {
		if run != nil {
			run.ops = opsSlab[runOpStart:opIdx:opIdx]
			run = nil
		}
	}
	for i := range box.Items {
		item := &box.Items[i]
		switch item.Kind {
		case display.ItemGlyphPath:
			if item.PathIndex < 0 || item.PathIndex >= len(paths) {
				l.failed = true
				return
			}
			if run == nil || run.paint != item.Paint {
				finishRun()
				runOpStart = opIdx
				l.runs = append(l.runs, paintRun{paint: item.Paint})
				run = &l.runs[len(l.runs)-1]
			}
			ox := (item.At.X - bx) * invRef
			oy := (item.At.Y - by) * invRef
			s := item.Em * invRef
			segs := paths[item.PathIndex].Segments
			if len(segs) > 0 {
				// opsSlab is zero-initialized by make; write only the active
				// fields per segment instead of overwriting 72 bytes per op.
				dst := opsSlab[opIdx : opIdx+len(segs)]
				for j := range segs {
					seg := &segs[j]
					op := &dst[j]
					switch seg.Op {
					case untie.SegMoveTo:
						op.Kind = core.DrawMoveTo
						op.X = ox + seg.Points[0].X*s
						op.Y = oy + seg.Points[0].Y*s
					case untie.SegLineTo:
						op.Kind = core.DrawLineTo
						op.X = ox + seg.Points[0].X*s
						op.Y = oy + seg.Points[0].Y*s
					case untie.SegQuadTo:
						op.Kind = core.DrawQuadTo
						op.X1 = ox + seg.Points[0].X*s
						op.Y1 = oy + seg.Points[0].Y*s
						op.X = ox + seg.Points[1].X*s
						op.Y = oy + seg.Points[1].Y*s
					case untie.SegCubeTo:
						op.Kind = core.DrawCubicTo
						op.X1 = ox + seg.Points[0].X*s
						op.Y1 = oy + seg.Points[0].Y*s
						op.X2 = ox + seg.Points[1].X*s
						op.Y2 = oy + seg.Points[1].Y*s
						op.X = ox + seg.Points[2].X*s
						op.Y = oy + seg.Points[2].Y*s
					case untie.SegClose:
						op.Kind = core.DrawClosePath
					}
				}
				opIdx += len(segs)
			}
		case display.ItemRule:
			finishRun()
			if hasTexts {
				if text, ok := texts[item.NodeID]; ok {
					x, y := (item.Rect.X-bx)*invRef, (item.Rect.Y-by)*invRef
					text.scale = item.Rect.Height / (text.metrics.Ascent + text.metrics.Descent)
					text.x, text.y = x, y+text.metrics.Ascent*text.scale*invRef
					textSlab = append(textSlab, text)
					l.runs = append(l.runs, paintRun{paint: item.Paint, text: &textSlab[len(textSlab)-1]})
					continue
				}
			}
			l.hasRules = true
			l.runs = append(l.runs, paintRun{
				paint: item.Paint,
				rect: untie.Rect{
					X:      (item.Rect.X - bx) * invRef,
					Y:      (item.Rect.Y - by) * invRef,
					Width:  item.Rect.Width * invRef,
					Height: item.Rect.Height * invRef,
				},
				snap:   item.Snap,
				isRule: true,
			})
		case display.ItemGlyphRef:
			continue
		default:
			l.failed = true
			return
		}
	}
	finishRun()
	l.estOps = opIdx + len(l.runs)*4 + 2
}
