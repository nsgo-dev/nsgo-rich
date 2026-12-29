// Package formula typesets math, written in TeX or Typst, with Untie (github.com/caelyreth/untie), and draws it in the font size and the text color it inherits: inline, on its text's baseline, or as a display formula of its own. Its font is New Computer Modern Math Book, embedded and loaded off the engine's goroutine as a formula first shows, or the app's through NewRenderer. textview.TextView draws its formulas so with Plugin.
package formula

import (
	"bytes"
	"context"
	"math"
	"slices"

	"github.com/caelyreth/untie"
	"github.com/caelyreth/untie/display"

	"github.com/nsgo-dev/nsgo-rich/formula/locales"
	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
)

// Dialect is the language a formula is written in.
type Dialect uint8

const (
	// TeX is LaTeX's math, as $…$ holds it; the zero value.
	TeX Dialect = iota
	// Typst is Typst's math mode.
	Typst
)

// HitPhase identifies the pointer interaction reported by HitEvent.
type HitPhase uint8

const (
	// HitHover reports pointer movement over the formula.
	HitHover HitPhase = iota
	// HitPress reports the primary press that starts a click.
	HitPress
	// HitClick reports the completed primary click at its press point.
	HitClick
)

// HitEvent carries the Untie source part and nearest caret under a formula's pointer. Diagnostics contains supplied diagnostics whose ranges cover that part, so an editor can route presses, caret placement and diagnostics without reproducing Untie's geometry.
type HitEvent struct {
	Source      string
	Dialect     Dialect
	Phase       HitPhase
	Hit         untie.Hit
	Found       bool
	Point       untie.Point
	Caret       untie.CaretStop
	HasCaret    bool
	Diagnostics []untie.Diagnostic
	Position    core.Point
	Clicks      int
	Modifiers   core.Modifiers
}

// View draws a formula. It sizes itself in ems of the font size it inherits, following the user's text size as text does, and paints in the text color it inherits, keeping the colors the formula names (\color{red}). As a core.Span's attachment it sits on the line's baseline. With Display it is a formula on a line of its own: larger operators, and limits above and below. Display formulas wrap at safe relations and operators when wider than the available width; an unbreakable part keeps its overflow. What failed to parse is marked in ErrorStyle's color, the text color without one; a formula past Untie's limits shows its source as text in ErrorClass and ErrorStyle. It keeps its size in a container that stretches its children, standing at the start of the cross axis unless its style sets AlignSelf. Until its renderer's font has loaded, it is an empty em square. Assistive technology reads it as an image labelled with what the formula says, in the language the app shows.
type View struct {
	// Source is the formula without its delimiters ($…$); SourceFunc follows what it reads.
	Source     string
	SourceFunc func() string
	Dialect    Dialect
	Display    bool
	// Streaming hides recoverable error and placeholder ink while Source is still arriving. SourceFunc continues to lay out each update. Set it false when the source is complete to show remaining errors; StreamingFunc follows what it reads.
	Streaming     bool
	StreamingFunc func() bool
	// Renderer lays it out; nil is Default().
	Renderer *Renderer
	// Label is what assistive technology reads in place of what the formula says.
	Label     string
	Class     string
	Style     core.Style
	StyleFunc func() core.Style
	// ErrorStyle's color marks what failed to parse; ErrorClass and ErrorStyle style the source a formula past Untie's limits, or whose fonts did not load, shows instead.
	ErrorClass string
	ErrorStyle core.Style
	// Diagnostics are source ranges an editor wants associated with the formula; HitEvent reports the entries whose ranges cover the hit part. DiagnosticsFunc follows what it reads.
	Diagnostics     []untie.Diagnostic
	DiagnosticsFunc func() []untie.Diagnostic
	// OnHit receives hover, press and click events resolved through Untie's Box. It runs on the engine goroutine.
	OnHit  func(HitEvent)
	TestID string
}

// placeholder is a formula's size until its renderer's font has loaded: an em square, on the baseline as text's descent puts it.
var placeholder = core.EmBox{Width: 1, Ascent: 0.8, Descent: 0.2}

// Render implements core.Node.
func (v View) Render(cx *core.Scope) core.Node {
	r := v.Renderer
	if r == nil {
		r = Default()
	}
	// AlignSelf keeps a container's stretch from widening it, which its em box would follow in height too.
	base := core.Style{Fill: core.PaintCurrentColor, AlignSelf: core.AlignStart}.Merge(v.Style)

	// Fast path: static source with an already-loaded font and no system-text
	// fallback. Avoids Show, Memo, EmFunc, and CopyItemFunc reactive overhead.
	if v.SourceFunc == nil && r.loaded.Load() {
		key := layoutKey{source: v.Source, dialect: v.Dialect, display: v.Display}
		l := r.parsed(key, true)
		if l.textExpr == nil {
			if l.failed {
				return core.Text{Content: v.Source, Class: v.ErrorClass, Style: v.ErrorStyle, TestID: v.TestID}
			}
			var labelFunc func() string
			if v.Label == "" {
				labelFunc = func() string {
					return l.speak(locales.For(cx))
				}
			}
			streaming := v.Streaming
			streamingFunc := v.StreamingFunc
			errorColor := v.ErrorStyle.Color
			if !v.Display && v.OnHit == nil {
				return core.Canvas{
					Class:     v.Class,
					Style:     base,
					StyleFunc: v.StyleFunc,
					TestID:    v.TestID,
					Em:        l.em,
					Label:     v.Label,
					LabelFunc: labelFunc,
					CopyItem:  l.clipboard(),
					Draw: func(d *core.Drawing, size core.Size) {
						if !l.drawn || len(l.runs) == 0 {
							return
						}
						paintRuns(d, cx, l, size, streaming, streamingFunc, errorColor)
					},
				}
			}
			var constrained map[layoutKey]*layout
			var measure func(core.Points, core.Points) core.EmBox
			if v.Display {
				viewport := textview.BlockWidth(cx)
				measure = func(width, fontSize core.Points) core.EmBox {
					current := l
					if !current.drawn {
						return placeholder
					}
					if viewport != nil {
						if limit := viewport(); limit > 0 {
							if width.IsAuto() || width > limit {
								width = limit
							}
						} else {
							width = core.Auto
						}
					}
					if !width.IsAuto() && float32(width) < current.em.Width*float32(fontSize) {
						wkey := current.key
						wkey.maxWidth = max(float32(width/fontSize)*referenceSize, .01)
						if constrained == nil || len(constrained) >= 16 {
							constrained = map[layoutKey]*layout{}
						}
						wrapped, ok := constrained[wkey]
						if !ok {
							wrapped = r.parsed(wkey, true)
							if wrapped.textExpr != nil {
								wrapped = r.withSystemText(wrapped, cx.MeasureText, cx.Env().Language())
							}
							constrained[wkey] = wrapped
						}
						if !wrapped.failed {
							current = wrapped
						}
					}
					return current.em
				}
			}
			if v.OnHit == nil {
				return core.Canvas{
					Class:     v.Class,
					Style:     base,
					StyleFunc: v.StyleFunc,
					TestID:    v.TestID,
					MeasureEm: measure,
					Em:        l.em,
					Label:     v.Label,
					LabelFunc: labelFunc,
					CopyItem:  l.clipboard(),
					Draw: func(d *core.Drawing, size core.Size) {
						cur := l
						if len(constrained) > 0 {
							cur = fitting(size, cur, constrained)
						}
						if !cur.drawn || len(cur.runs) == 0 {
							return
						}
						paintRuns(d, cx, cur, size, streaming, streamingFunc, errorColor)
					},
				}
			}
			var drawn *layout
			canvas := core.Canvas{
				Class:     v.Class,
				Style:     base,
				StyleFunc: v.StyleFunc,
				TestID:    v.TestID,
				MeasureEm: measure,
				Em:        l.em,
				Label:     v.Label,
				LabelFunc: labelFunc,
				CopyItem:  l.clipboard(),
				Draw: func(d *core.Drawing, size core.Size) {
					cur := l
					if len(constrained) > 0 {
						cur = fitting(size, cur, constrained)
					}
					if !cur.drawn || len(cur.runs) == 0 {
						return
					}
					drawn = cur
					paintRuns(d, cx, cur, size, streaming, streamingFunc, errorColor)
				},
			}
			return v.wrapHit(cx, canvas, func() string { return v.Source }, func() *layout {
				if drawn != nil {
					return drawn
				}
				return l
			})
		}
	}

	source := func() string { return v.Source }
	if v.SourceFunc != nil {
		source = core.NewMemo(cx, v.SourceFunc).Get
	}
	// The font loads on another goroutine: parsing a large one takes long enough to drop frames.
	ready := func() (ok, failed bool) { return true, false }
	if !r.loaded.Load() {
		font := core.NewResource(cx, nil, func(context.Context, struct{}, core.ResourceInfo) (bool, error) {
			_, err := r.engine()
			return true, err
		})
		ready = func() (bool, bool) {
			_, ok := font.Get()
			return ok, font.Err() != nil
		}
	}
	lay := core.NewMemoFunc(cx, func() *layout {
		key := layoutKey{source: source(), dialect: v.Dialect, display: v.Display}
		ok, failed := ready()
		if failed {
			return &layout{key: key, failed: true}
		}
		l := r.parsed(key, ok)
		if l.textExpr != nil {
			return r.withSystemText(l, cx.MeasureText, cx.Env().Language())
		}
		return l
	}, func(a, b *layout) bool { return a == b })
	failed := core.NewMemo(cx, func() bool { return lay.Get().failed })
	copyItem := core.NewMemoFunc(cx, func() *core.ClipboardItem {
		return lay.Get().clipboard()
	}, func(a, b *core.ClipboardItem) bool {
		if a == b {
			return true
		}
		if a == nil || b == nil || len(a.Representations) != len(b.Representations) {
			return false
		}
		for i := range a.Representations {
			if a.Representations[i].Type != b.Representations[i].Type || !bytes.Equal(a.Representations[i].Data, b.Representations[i].Data) {
				return false
			}
		}
		return true
	})
	var labelFunc func() string
	if v.Label == "" {
		labelFunc = core.NewMemo(cx, func() string {
			return lay.Get().speak(locales.For(cx))
		}).Get
	}
	return core.Show{
		When: failed.Get,
		Then: func(cx *core.Scope) core.Node {
			return core.Text{ContentFunc: source, Class: v.ErrorClass, Style: v.ErrorStyle, TestID: v.TestID}
		},
		Else: func(cx *core.Scope) core.Node {
			// constrained keeps this view's last wrapped layouts with their system text, made again when lay changes, as after a font or language change.
			var constrainedFrom *layout
			var constrained map[layoutKey]*layout
			var measure func(core.Points, core.Points) core.EmBox
			if v.Display {
				viewport := textview.BlockWidth(cx)
				measure = func(width, fontSize core.Points) core.EmBox {
					current := lay.Get()
					if !current.drawn {
						return placeholder
					}
					// A text attachment is measured in unbounded space. Its block supplies the actual scroll viewport separately.
					if viewport != nil {
						if limit := viewport(); limit > 0 {
							if width.IsAuto() || width > limit {
								width = limit
							}
						} else {
							width = core.Auto
						}
					}
					if !width.IsAuto() && float32(width) < current.em.Width*float32(fontSize) {
						key := current.key
						// Zero is Untie's unbounded sentinel, not min-content.
						key.maxWidth = max(float32(width/fontSize)*referenceSize, .01)
						if constrainedFrom != current || len(constrained) >= 16 {
							constrainedFrom, constrained = current, map[layoutKey]*layout{}
						}
						wrapped, ok := constrained[key]
						if !ok {
							wrapped = r.parsed(key, true)
							if wrapped.textExpr != nil {
								wrapped = r.withSystemText(wrapped, cx.MeasureText, cx.Env().Language())
							}
							constrained[key] = wrapped
						}
						if !wrapped.failed {
							current = wrapped
						}
					}
					return current.em
				}
			}
			// drawn is the layout Draw last painted, which a wrapped display formula picks by its width; hits map through the same geometry.
			var drawn *layout
			streaming := v.Streaming
			streamingFunc := v.StreamingFunc
			errorColor := v.ErrorStyle.Color
			canvas := core.Canvas{
				Class:     v.Class,
				Style:     base,
				StyleFunc: v.StyleFunc,
				TestID:    v.TestID,
				MeasureEm: measure,
				EmFunc: func() core.EmBox {
					if l := lay.Get(); l.drawn {
						return l.em
					}
					return placeholder
				},
				Label:        v.Label,
				LabelFunc:    labelFunc,
				CopyItemFunc: copyItem.Get,
				Draw: func(d *core.Drawing, size core.Size) {
					l := lay.Get()
					if constrainedFrom == l {
						l = fitting(size, l, constrained)
					}
					if !l.drawn || len(l.runs) == 0 {
						return
					}
					drawn = l
					paintRuns(d, cx, l, size, streaming, streamingFunc, errorColor)
				},
			}
			if v.OnHit == nil {
				return canvas
			}
			return v.wrapHit(cx, canvas, source, func() *layout {
				if drawn != nil {
					return drawn
				}
				return lay.Get()
			})
		},
	}
}

func paintRuns(d *core.Drawing, cx *core.Scope, l *layout, size core.Size, streaming bool, streamingFunc func() bool, errorColor core.Color) {
	if l.estOps > 0 && cap(d.Ops)-len(d.Ops) < l.estOps {
		d.Ops = slices.Grow(d.Ops, l.estOps)
	}
	scale := float32(size.Height) / (l.em.Ascent + l.em.Descent)
	var grid display.PixelGrid
	if l.hasRules {
		grid = display.PixelGrid{Scale: scale, PixelRatio: cx.Env().PixelRatio()}
	}
	d.Scale(scale, scale)
	hideErrors := streaming
	if streamingFunc != nil {
		hideErrors = streamingFunc()
	}
	var prevPaint display.Paint
	hasPaint := false
	for i := range l.runs {
		run := &l.runs[i]
		if hideErrors && (run.paint.Role == display.RoleError || run.paint.Role == display.RolePlaceholder) {
			continue
		}
		if !hasPaint || run.paint != prevPaint {
			fill(d, run.paint, errorColor)
			prevPaint = run.paint
			hasPaint = true
		}
		run.draw(d, grid)
	}
}

func (v View) wrapHit(cx *core.Scope, canvas core.Canvas, source func() string, currentLayout func() *layout) core.Node {
	canvasSize := core.NewSignal(cx, core.Size{})
	canvas.OnLayout = func(b core.Bounds) { canvasSize.Set(b.Size) }
	var pressed core.Point
	pressedValid := false
	emit := func(phase HitPhase, point core.Point, clicks int, mods core.Modifiers) {
		l := currentLayout()
		p, ok := formulaPoint(l.box, canvasSize.GetUntracked(), point)
		if !ok {
			return
		}
		hit, found := l.box.At(p)
		caret, hasCaret := nearestCaret(l.box, p)
		diags := v.Diagnostics
		if v.DiagnosticsFunc != nil {
			diags = v.DiagnosticsFunc()
		}
		v.OnHit(HitEvent{Source: source(), Dialect: v.Dialect, Phase: phase, Hit: hit, Found: found,
			Point: p, Caret: caret, HasCaret: hasCaret, Diagnostics: diagnosticsAt(hit, found, diags),
			Position: point, Clicks: clicks, Modifiers: mods})
	}
	return core.View{
		OnMouseMove: func(e core.MouseEvent) { emit(HitHover, e.Position, 0, e.Modifiers) },
		OnPressDown: func(e core.PressEvent) {
			pressed, pressedValid = e.Position, true
			emit(HitPress, e.Position, e.Clicks, e.Modifiers)
		},
		OnPress: func(e core.PressEvent) {
			point := e.Position
			if pressedValid {
				point = pressed
			}
			pressedValid = false
			emit(HitClick, point, e.Clicks, e.Modifiers)
		},
		Children: []core.Node{canvas},
	}
}

// fitting returns the layout a display formula's canvas of size was laid out for: natural, or the wrapped layout of the width it was measured at. Layout measures the canvas at more than one width, at its least as well as at the width it then takes, so the last layout measured need not be the canvas's; the em box whose shape is the canvas's is.
func fitting(size core.Size, natural *layout, wrapped map[layoutKey]*layout) *layout {
	if size.Width <= 0 || size.Height <= 0 || len(wrapped) == 0 {
		return natural
	}
	invAspect := float64(size.Height) / float64(size.Width)
	aspectDiff := func(l *layout) float64 {
		h := float64(l.em.Ascent + l.em.Descent)
		if !(l.em.Width > 0 && h > 0) {
			return math.Inf(1)
		}
		ratio := float64(l.em.Width) * invAspect / h
		if ratio < 1 {
			return 1 / ratio
		}
		return ratio
	}
	best := natural
	bestOff := aspectDiff(best)
	for _, l := range wrapped {
		if !l.failed && l.drawn && l.em.Width > 0 && l.em.Ascent+l.em.Descent > 0 {
			if d := aspectDiff(l); d < bestOff {
				best, bestOff = l, d
			}
		}
	}
	return best
}

// fill sets the fill of what paint paints: an explicit color as it is, an error in errorColor, and the rest in the text color.
func fill(d *core.Drawing, paint display.Paint, errorColor core.Color) {
	switch {
	case paint.HasExplicit:
		c := paint.Explicit
		d.SetFillColor(core.RGBA(uint32(c.R)<<16|uint32(c.G)<<8|uint32(c.B), float32(c.A)/255))
	case paint.Role == display.RoleError && errorColor != 0:
		d.SetFillColor(errorColor)
	default:
		d.FillFromView(core.PaintCurrentColor)
	}
}
