package diagram

import (
	"math"
	"slices"
	"strings"

	"github.com/firede/limu/scene"
	"github.com/firede/limu/style"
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
}

// sortLabelKey holds the temporary layout coordinates used only while ordering
// labels into reading order, keeping selectableLabel compact on the heap.
type sortLabelKey struct {
	top      float64
	bottom   float64
	left     float64
	centerY  float64
	lineH    float64
	index    int
	labelIdx int
}

const (
	itemFlagHasLabel uint8 = 1 << iota
	itemFlagSinglePlain
	itemFlagStyled
)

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
	nItems := len(sc.Items)
	var itemFlagsBuf [128]uint8
	var itemFlags []uint8
	if nItems <= len(itemFlagsBuf) {
		itemFlags = itemFlagsBuf[:nItems]
	} else {
		itemFlags = make([]uint8, nItems)
	}
	labelCount, linkCount, styledSpanCount, multiPlainBytes := 0, 0, 0, 0
	for i := range sc.Items {
		it := &sc.Items[i]
		if it.Link != "" && it.Kind != scene.Edge && it.Box.W > 0 && it.Box.H > 0 {
			linkCount++
		}
		l := it.Label
		if l == nil || len(l.Lines) == 0 {
			continue
		}
		// Fast path: single line, single plain text span (most Mermaid labels).
		if len(l.Lines) == 1 && len(l.Lines[0]) == 1 {
			sp := &l.Lines[0][0]
			if sp.Icon == "" && sp.Text != "" {
				labelCount++
				if sp.Face != 0 {
					styledSpanCount++
					itemFlags[i] = itemFlagHasLabel | itemFlagStyled
				} else {
					itemFlags[i] = itemFlagHasLabel | itemFlagSinglePlain
				}
				continue
			}
		}
		itemSpans := 0
		itemBytes := 0
		styled := false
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
				if li > 0 && prevHasText && !lineHasText {
					itemBytes++
				}
				itemSpans++
				itemBytes += len(sp.Text)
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
		if itemSpans == 0 {
			continue
		}
		labelCount++
		if styled {
			styledSpanCount += itemSpans + max(len(l.Lines)-1, 0)
			itemFlags[i] = itemFlagHasLabel | itemFlagStyled
		} else {
			if itemSpans == 1 && len(l.Lines) == 1 {
				itemFlags[i] = itemFlagHasLabel | itemFlagSinglePlain
			} else {
				multiPlainBytes += itemBytes
				itemFlags[i] = itemFlagHasLabel
			}
		}
	}
	var out selectableScene
	if linkCount > 0 {
		out.links = make([]linkedBox, 0, linkCount)
	}
	if labelCount > 0 {
		out.labels = make([]selectableLabel, 0, labelCount)
	}
	var keysBuf [64]sortLabelKey
	var keys []sortLabelKey
	if labelCount <= len(keysBuf) {
		keys = keysBuf[:0]
	} else {
		keys = make([]sortLabelKey, 0, labelCount)
	}
	var spanSlab []selectableSpan
	if styledSpanCount > 0 {
		spanSlab = make([]selectableSpan, 0, styledSpanCount)
	}
	type plainRange struct {
		idx, start, end int
	}
	var plainBuf strings.Builder
	var plainRangeStack [16]plainRange
	plainRanges := plainRangeStack[:0]
	if multiPlainBytes > 0 {
		plainBuf.Grow(multiPlainBytes)
	}
	for i := range sc.Items {
		it := &sc.Items[i]
		if it.Link != "" && it.Kind != scene.Edge && it.Box.W > 0 && it.Box.H > 0 {
			out.links = append(out.links, linkedBox{box: it.Box, link: it.Link})
		}
		flags := itemFlags[i]
		if flags == 0 {
			continue
		}
		l := it.Label
		w := l.Width + labelHorizontalSlack
		h := l.Height
		align := core.TextAlignCenter
		left := it.At.X - w/2
		rawLeft := it.At.X - l.Width/2
		switch it.Align {
		case scene.Start:
			align = core.TextAlignLeft
			left = it.At.X
			rawLeft = it.At.X
		case scene.End:
			align = core.TextAlignRight
			left = it.At.X - w
			rawLeft = it.At.X - l.Width
		}
		top := it.At.Y - h/2
		lb := scene.Rect{X: rawLeft, Y: top, W: l.Width, H: h}
		if it.Rotate != 0 {
			// Shift the box so rotating around its own center matches paint's
			// rotation around it.At, and compute the rotated LabelBox in one Sincos.
			sin, cos := math.Sincos(it.Rotate * math.Pi / 180)
			cx, cy := left+w/2, top+h/2
			rx, ry := cx-it.At.X, cy-it.At.Y
			newCX := it.At.X + rx*cos - ry*sin
			newCY := it.At.Y + rx*sin + ry*cos
			left = newCX - w/2
			top = newCY - h/2

			x0, y0 := math.Inf(1), math.Inf(1)
			x1, y1 := math.Inf(-1), math.Inf(-1)
			for _, c := range [4][2]float64{{lb.X, lb.Y}, {lb.X + lb.W, lb.Y}, {lb.X, lb.Y + lb.H}, {lb.X + lb.W, lb.Y + lb.H}} {
				dx, dy := c[0]-it.At.X, c[1]-it.At.Y
				px := it.At.X + dx*cos - dy*sin
				py := it.At.Y + dx*sin + dy*cos
				x0, y0, x1, y1 = min(x0, px), min(y0, py), max(x1, px), max(y1, py)
			}
			lb = scene.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
		}

		lbl := selectableLabel{
			x:          left,
			y:          top,
			w:          w,
			h:          h,
			size:       l.Size,
			lineHeight: l.LineHeight,
			align:      align,
			rotate:     it.Rotate,
			link:       it.Link,
		}
		if flags&itemFlagSinglePlain != 0 {
			if len(l.Lines[0]) == 1 {
				lbl.plain = l.Lines[0][0].Text
			} else {
				for _, sp := range l.Lines[0] {
					if sp.Icon == "" && sp.Text != "" {
						lbl.plain = sp.Text
						break
					}
				}
			}
		} else if flags&itemFlagStyled == 0 {
			start := plainBuf.Len()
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
			plainRanges = append(plainRanges, plainRange{idx: len(out.labels), start: start, end: plainBuf.Len()})
		} else {
			start := len(spanSlab)
			for li, line := range l.Lines {
				if li > 0 && len(spanSlab) > start {
					spanSlab = append(spanSlab, selectableSpan{text: "\n", size: l.Size})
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
					spanSlab = append(spanSlab, selectableSpan{
						text:    sp.Text,
						size:    size,
						face:    sp.Face,
						padLeft: pendingIconPad,
					})
					pendingIconPad = 0
				}
			}
			lbl.spans = spanSlab[start:len(spanSlab):len(spanSlab)]
		}
		labelIdx := len(out.labels)
		out.labels = append(out.labels, lbl)
		keys = append(keys, sortLabelKey{
			top:      lb.Y,
			bottom:   lb.Y + lb.H,
			left:     lb.X,
			centerY:  lb.Y + lb.H*0.5,
			lineH:    l.LineHeight,
			index:    i,
			labelIdx: labelIdx,
		})
	}
	if len(plainRanges) > 0 {
		allPlain := plainBuf.String()
		for _, r := range plainRanges {
			out.labels[r.idx].plain = allPlain[r.start:r.end]
		}
	}
	sortSelectableLabels(out.labels, keys)
	return out
}

func keyBeforeTop(a, b *sortLabelKey) bool {
	if a.top != b.top {
		return a.top < b.top
	}
	if a.left != b.left {
		return a.left < b.left
	}
	return a.index < b.index
}

func keyBeforeLeft(a, b *sortLabelKey) bool {
	if a.left != b.left {
		return a.left < b.left
	}
	if a.top != b.top {
		return a.top < b.top
	}
	return a.index < b.index
}

func sortKeysRow(row []sortLabelKey) {
	if len(row) <= 1 {
		return
	}
	if len(row) <= 24 {
		for i := 1; i < len(row); i++ {
			k := row[i]
			j := i
			for j > 0 && keyBeforeLeft(&k, &row[j-1]) {
				row[j] = row[j-1]
				j--
			}
			row[j] = k
		}
		return
	}
	slices.SortFunc(row, func(a, b sortLabelKey) int {
		if a.left < b.left {
			return -1
		}
		if a.left > b.left {
			return 1
		}
		if a.top < b.top {
			return -1
		}
		if a.top > b.top {
			return 1
		}
		return a.index - b.index
	})
}

// sortSelectableLabels orders labels in visual reading order (top to bottom by
// visual row, left to right within a row) so dragging across nodes, edges and
// titles follows the diagram's layout rather than its paint z-order.
func sortSelectableLabels(labels []selectableLabel, keys []sortLabelKey) {
	n := len(labels)
	if n <= 1 {
		return
	}
	if n <= 128 {
		for _, gap := range [4]int{23, 10, 4, 1} {
			for i := gap; i < n; i++ {
				k := keys[i]
				j := i
				for j >= gap && keyBeforeTop(&k, &keys[j-gap]) {
					keys[j] = keys[j-gap]
					j -= gap
				}
				keys[j] = k
			}
		}
	} else {
		slices.SortFunc(keys, func(a, b sortLabelKey) int {
			if a.top < b.top {
				return -1
			}
			if a.top > b.top {
				return 1
			}
			if a.left < b.left {
				return -1
			}
			if a.left > b.left {
				return 1
			}
			return a.index - b.index
		})
	}
	rowStart := 0
	rowTop := keys[0].top
	rowBottom := keys[0].bottom
	rowCenterY := keys[0].centerY
	rowLineH := keys[0].lineH
	for i := 1; i < n; i++ {
		k := &keys[i]
		overlap := min(rowBottom, k.bottom) - max(rowTop, k.top)
		band := max(rowLineH, k.lineH) * 0.75
		if overlap > 0 && math.Abs(k.centerY-rowCenterY) <= band {
			rowBottom = max(rowBottom, k.bottom)
			continue
		}
		sortKeysRow(keys[rowStart:i])
		rowStart = i
		rowTop = k.top
		rowBottom = k.bottom
		rowCenterY = k.centerY
		rowLineH = k.lineH
	}
	sortKeysRow(keys[rowStart:])

	// Permute labels in-place following keys[i].labelIdx (each element moved at most once).
	for i := range n {
		if keys[i].labelIdx == i || keys[i].labelIdx < 0 {
			continue
		}
		tmp := labels[i]
		cur := i
		for {
			next := keys[cur].labelIdx
			keys[cur].labelIdx = -1
			if next == i {
				labels[cur] = tmp
				break
			}
			labels[cur] = labels[next]
			cur = next
		}
	}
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
		var thBuf style.Theme
		return color(theme.resolveInto(cx, &thBuf, dark()).Accent, defaultSelectionAlpha)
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
