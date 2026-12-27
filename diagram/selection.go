package diagram

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/firede/limu/scene"
	"github.com/firede/limu/text"

	"github.com/nsgo-dev/nsgo/core"
)

// labelHorizontalSlack gives each overlay core.Text a small amount of horizontal
// breathing room beyond limu's measured line width so subpixel rounding never
// causes unexpected wrapping while keeping Start, Middle and End alignment exact.
const labelHorizontalSlack = 4.0

// defaultSelectionAlpha keeps the selection highlight translucent over the
// canvas's rendered text so crisp halos, icons and strokes stay readable beneath.
const defaultSelectionAlpha = 0.32

type selectableSpan struct {
	text    string
	size    float64
	face    text.Face
	padLeft float64
}

type selectableLabel struct {
	x, y, w, h float64
	size       float64
	lineHeight float64
	align      core.TextAlign
	rotate     float64
	plain      string
	spans      []selectableSpan
	link       string

	sortTop     float64
	sortBottom  float64
	sortLeft    float64
	sortCenterY float64
	index       int
}

type linkedBox struct {
	box  scene.Rect
	link string
}

type selectableScene struct {
	labels []selectableLabel
	links  []linkedBox
}

func (c *compiledScene) selectable(sc *scene.Scene) *selectableScene {
	c.selOnce.Do(func() {
		c.sel = buildSelectableScene(sc)
	})
	return &c.sel
}

func buildSelectableScene(sc *scene.Scene) selectableScene {
	if sc == nil || len(sc.Items) == 0 {
		return selectableScene{}
	}
	labelCount, linkCount := 0, 0
	for i := range sc.Items {
		it := &sc.Items[i]
		if it.Link != "" && it.Kind != scene.Edge && it.Box.W > 0 && it.Box.H > 0 {
			linkCount++
		}
		if it.Label != nil && len(it.Label.Lines) > 0 {
			labelCount++
		}
	}
	var out selectableScene
	if linkCount > 0 {
		out.links = make([]linkedBox, 0, linkCount)
	}
	if labelCount > 0 {
		out.labels = make([]selectableLabel, 0, labelCount)
	}
	for i := range sc.Items {
		it := &sc.Items[i]
		if it.Link != "" && it.Kind != scene.Edge && it.Box.W > 0 && it.Box.H > 0 {
			out.links = append(out.links, linkedBox{box: it.Box, link: it.Link})
		}
		l := it.Label
		if l == nil || len(l.Lines) == 0 {
			continue
		}
		textSpans := 0
		totalBytes := 0
		styled := false
		var firstText string
		prevHasText := false
		for li, line := range l.Lines {
			lineHasText := false
			pendingIconPad := 0.0
			for _, sp := range line {
				if sp.Icon != "" {
					pendingIconPad += sp.Width
					continue
				}
				if sp.Text == "" {
					continue
				}
				if textSpans == 0 {
					firstText = sp.Text
				}
				if li > 0 && prevHasText && !lineHasText {
					totalBytes++
				}
				textSpans++
				totalBytes += len(sp.Text)
				lineHasText = true
				if sp.Face != 0 || pendingIconPad > 0 {
					styled = true
				}
				pendingIconPad = 0
			}
			if lineHasText {
				prevHasText = true
			}
		}
		if textSpans == 0 {
			continue
		}

		w := l.Width + labelHorizontalSlack
		h := l.Height
		align := core.TextAlignCenter
		left := it.At.X - w/2
		switch it.Align {
		case scene.Start:
			align = core.TextAlignLeft
			left = it.At.X
		case scene.End:
			align = core.TextAlignRight
			left = it.At.X - w
		}
		top := it.At.Y - h/2
		if it.Rotate != 0 {
			// Shift the box so rotating around its own center matches paint's
			// rotation around it.At.
			cx, cy := left+w/2, top+h/2
			rx, ry := cx-it.At.X, cy-it.At.Y
			sin, cos := math.Sincos(it.Rotate * math.Pi / 180)
			newCX := it.At.X + rx*cos - ry*sin
			newCY := it.At.Y + rx*sin + ry*cos
			left = newCX - w/2
			top = newCY - h/2
		}

		lb := it.LabelBox()
		lbl := selectableLabel{
			x:           left,
			y:           top,
			w:           w,
			h:           h,
			size:        l.Size,
			lineHeight:  l.LineHeight,
			align:       align,
			rotate:      it.Rotate,
			link:        it.Link,
			sortTop:     lb.Y,
			sortBottom:  lb.Y + lb.H,
			sortLeft:    lb.X,
			sortCenterY: lb.Y + lb.H/2,
			index:       i,
		}
		if !styled {
			if textSpans == 1 && len(l.Lines) == 1 {
				lbl.plain = firstText
			} else {
				var plainBuf strings.Builder
				plainBuf.Grow(totalBytes)
				wrote := false
				for li, line := range l.Lines {
					if li > 0 && wrote {
						plainBuf.WriteByte('\n')
					}
					for _, sp := range line {
						if sp.Icon != "" || sp.Text == "" {
							continue
						}
						plainBuf.WriteString(sp.Text)
						wrote = true
					}
				}
				lbl.plain = plainBuf.String()
			}
		} else {
			spans := make([]selectableSpan, 0, textSpans+max(len(l.Lines)-1, 0))
			for li, line := range l.Lines {
				if li > 0 && len(spans) > 0 {
					spans = append(spans, selectableSpan{text: "\n", size: l.Size})
				}
				pendingIconPad := 0.0
				for _, sp := range line {
					if sp.Icon != "" {
						pendingIconPad += sp.Width
						continue
					}
					if sp.Text == "" {
						continue
					}
					size := l.Size
					if sp.Face&(text.Sub|text.Sup) != 0 {
						size /= 1.2
					}
					spans = append(spans, selectableSpan{
						text:    sp.Text,
						size:    size,
						face:    sp.Face,
						padLeft: pendingIconPad,
					})
					pendingIconPad = 0
				}
			}
			lbl.spans = spans
		}
		out.labels = append(out.labels, lbl)
	}
	sortSelectableLabels(out.labels)
	return out
}

// sortSelectableLabels orders labels in visual reading order (top to bottom by
// visual row, left to right within a row) so dragging across nodes, edges and
// titles follows the diagram's layout rather than its paint z-order.
func sortSelectableLabels(labels []selectableLabel) {
	if len(labels) <= 1 {
		return
	}
	slices.SortFunc(labels, func(a, b selectableLabel) int {
		if c := cmp.Compare(a.sortTop, b.sortTop); c != 0 {
			return c
		}
		if c := cmp.Compare(a.sortLeft, b.sortLeft); c != 0 {
			return c
		}
		return cmp.Compare(a.index, b.index)
	})
	sortRow := func(row []selectableLabel) {
		if len(row) <= 1 {
			return
		}
		slices.SortFunc(row, func(a, b selectableLabel) int {
			if c := cmp.Compare(a.sortLeft, b.sortLeft); c != 0 {
				return c
			}
			if c := cmp.Compare(a.sortTop, b.sortTop); c != 0 {
				return c
			}
			return cmp.Compare(a.index, b.index)
		})
	}
	rowStart := 0
	rowTop := labels[0].sortTop
	rowBottom := labels[0].sortBottom
	rowCenterY := labels[0].sortCenterY
	rowLineH := labels[0].lineHeight
	for i := 1; i < len(labels); i++ {
		lbl := &labels[i]
		overlap := min(rowBottom, lbl.sortBottom) - max(rowTop, lbl.sortTop)
		band := max(rowLineH, lbl.lineHeight) * 0.75
		if overlap > 0 && math.Abs(lbl.sortCenterY-rowCenterY) <= band {
			rowBottom = max(rowBottom, lbl.sortBottom)
			continue
		}
		sortRow(labels[rowStart:i])
		rowStart = i
		rowTop = lbl.sortTop
		rowBottom = lbl.sortBottom
		rowCenterY = lbl.sortCenterY
		rowLineH = lbl.lineHeight
	}
	sortRow(labels[rowStart:])
}

func (lbl *selectableLabel) node(cx *core.Scope, selStyle func() core.Style, openLinks bool) core.Node {
	cursor := core.CursorText
	link := ""
	if openLinks && lbl.link != "" {
		link = lbl.link
		cursor = core.CursorPointer
	}
	baseStyle := core.Style{
		Position:   core.Absolute,
		Left:       core.Pt(core.Points(lbl.x)),
		Top:        core.Pt(core.Points(lbl.y)),
		Width:      core.Pt(core.Points(lbl.w)),
		Height:     core.Pt(core.Points(lbl.h)),
		Color:      core.Transparent,
		FontSize:   core.Points(lbl.size),
		LineHeight: core.Points(lbl.lineHeight),
		TextAlign:  lbl.align,
		Cursor:     cursor,
	}
	if lbl.rotate != 0 {
		baseStyle.Transform = core.Transform{Rotate: float32(lbl.rotate)}
	}
	t := core.Text{
		Selectable:    core.SelectableOn,
		NoFontScaling: true,
		Style:         baseStyle,
		StyleFunc:     selStyle,
	}
	if lbl.spans == nil && link == "" {
		t.Content = lbl.plain
		return t
	}
	var onPress func(core.PressEvent)
	if link != "" {
		onPress = func(core.PressEvent) { cx.OpenURL(link, nil) }
	}
	spans := make([]core.Span, 0, max(len(lbl.spans), 1))
	if lbl.spans == nil {
		spans = append(spans, core.Span{Content: lbl.plain, OnPress: onPress})
	} else {
		for _, sp := range lbl.spans {
			var s core.Style
			if sp.size != lbl.size {
				s.FontSize = core.Points(sp.size)
			}
			if sp.face&text.Mono != 0 {
				s.FontFamily = core.FontMonospace
			}
			if sp.face&text.Bold != 0 {
				s.FontWeight = core.FontWeightBold
			}
			if sp.face&text.Italic != 0 {
				s.FontStyle = core.FontStyleItalic
			}
			if sp.face&text.Sub != 0 {
				s.VerticalAlign = core.VerticalAlignSub
			} else if sp.face&text.Sup != 0 {
				s.VerticalAlign = core.VerticalAlignSuper
			}
			if sp.padLeft > 0 {
				s.Padding.Left = core.Points(sp.padLeft)
			}
			span := core.Span{Content: sp.text, Style: s}
			if onPress != nil && sp.text != "\n" {
				span.OnPress = onPress
			}
			spans = append(spans, span)
		}
	}
	t.Spans = spans
	return t
}

func (v View) selectableOverlay(cx *core.Scope, laid *core.Memo[laidOut], canvasBounds *core.Signal[core.Bounds], styles func() core.Style, dark func() bool) core.Node {
	selColor := core.NewMemo(cx, func() core.Color {
		if c := styles().SelectionColor; c != 0 {
			return c
		}
		theme := v.Theme
		if v.ThemeFunc != nil {
			theme = v.ThemeFunc()
		}
		return color(theme.look(dark()).Theme.Accent, defaultSelectionAlpha)
	}).Get
	selStyle := func() core.Style {
		return core.Style{SelectionColor: selColor()}
	}

	return core.View{
		ImportantForAccessibility: core.ImportantNoHideDescendants,
		StyleFunc: func() core.Style {
			sc := laid.Get().scene
			if sc == nil || sc.Width <= 0 || sc.Height <= 0 {
				return core.Style{Display: core.DisplayNone}
			}
			b := canvasBounds.Get()
			dx := 0.0
			if b.Size.Width > 0 {
				dx = max(0, (float64(b.Size.Width)-sc.Width)/2)
			}
			st := core.Style{
				Position: core.Absolute,
				Left:     core.Pt(b.Origin.X + core.Points(dx)),
				Top:      core.Pt(b.Origin.Y),
				Width:    core.Pt(core.Points(sc.Width)),
				Height:   core.Pt(core.Points(sc.Height)),
			}
			if b.Size.Height > 0 {
				scaleY := float32(float64(b.Size.Height) / sc.Height)
				if math.Abs(float64(scaleY-1)) > 0.001 {
					st.Transform = core.Transform{
						TranslateY: core.Points((float64(b.Size.Height) - sc.Height) / 2),
						ScaleX:     1,
						ScaleY:     scaleY,
					}
				}
			}
			return st
		},
		Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			l := laid.Get()
			if l.scene == nil || l.compiled == nil {
				return nil
			}
			sel := l.compiled.selectable(l.scene)
			linkCount := 0
			if !v.NoLinks {
				linkCount = len(sel.links)
			}
			if linkCount == 0 && len(sel.labels) == 0 {
				return nil
			}
			children := make([]core.Node, 0, linkCount+len(sel.labels))
			if !v.NoLinks {
				for _, lb := range sel.links {
					url := lb.link
					children = append(children, core.View{
						Style: core.Style{
							Position: core.Absolute,
							Left:     core.Pt(core.Points(lb.box.X)),
							Top:      core.Pt(core.Points(lb.box.Y)),
							Width:    core.Pt(core.Points(lb.box.W)),
							Height:   core.Pt(core.Points(lb.box.H)),
							Cursor:   core.CursorPointer,
						},
						OnPress: func(core.PressEvent) { cx.OpenURL(url, nil) },
					})
				}
			}
			for i := range sel.labels {
				children = append(children, sel.labels[i].node(cx, selStyle, !v.NoLinks))
			}
			return core.Group(children)
		})},
	}
}
