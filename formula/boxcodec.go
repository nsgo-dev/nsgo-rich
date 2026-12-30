package formula

import (
	"errors"
	"slices"
	"sync"

	"github.com/caelyreth/untie"
	"github.com/caelyreth/untie/display"
	"github.com/caelyreth/untie/geometry"
	"github.com/caelyreth/untie/identity"
	"github.com/caelyreth/untie/source"
	"github.com/segmentio/encoding/json"
)

// textMeasure is one measured system text run's geometry without importing core.
type textMeasure struct {
	width   float32
	ascent  float32
	descent float32
}

type layoutRequest struct {
	source  string
	dialect untie.Dialect
	mode    untie.Mode
	style   untie.Style
	opts    untie.LayoutOptions
}

type layoutRequestWire struct {
	Source  string              `json:"s"`
	Dialect untie.Dialect       `json:"d"`
	Mode    untie.Mode          `json:"m"`
	Style   untie.Style         `json:"st"`
	Opts    untie.LayoutOptions `json:"o"`
}

func encodeLayoutRequest(req layoutRequest) []byte {
	w := layoutRequestWire{
		Source:  req.source,
		Dialect: req.dialect,
		Mode:    req.mode,
		Style:   req.style,
		Opts:    req.opts,
	}
	b, err := json.Append(make([]byte, 0, len(req.source)+128), &w, 0)
	if err != nil {
		return nil
	}
	return b
}

func decodeLayoutRequest(data []byte) (layoutRequest, error) {
	var w layoutRequestWire
	if err := json.Unmarshal(data, &w); err != nil {
		return layoutRequest{}, err
	}
	return layoutRequest{
		source:  w.Source,
		dialect: w.Dialect,
		mode:    w.Mode,
		style:   w.Style,
		opts:    w.Opts,
	}, nil
}

type systemTextRequest struct {
	key      layoutKey
	language string
	missing  []untie.MissingFallback
	measured []textMeasure
}

type layoutKeyWire struct {
	Source   string  `json:"s"`
	Dialect  Dialect `json:"d"`
	Display  bool    `json:"dp"`
	MaxWidth float32 `json:"w"`
}

type textMeasureWire struct {
	Width   float32 `json:"w"`
	Ascent  float32 `json:"a"`
	Descent float32 `json:"d"`
}

type systemTextRequestWire struct {
	Key      layoutKeyWire           `json:"k"`
	Language string                  `json:"l"`
	Missing  []untie.MissingFallback `json:"m"`
	Measured []textMeasureWire       `json:"ms"`
}

func encodeSystemTextRequest(req systemTextRequest) []byte {
	var measured []textMeasureWire
	if req.measured != nil {
		measured = make([]textMeasureWire, len(req.measured))
		for i, m := range req.measured {
			measured[i] = textMeasureWire{Width: m.width, Ascent: m.ascent, Descent: m.descent}
		}
	}
	w := systemTextRequestWire{
		Key: layoutKeyWire{
			Source:   req.key.source,
			Dialect:  req.key.dialect,
			Display:  req.key.display,
			MaxWidth: req.key.maxWidth,
		},
		Language: req.language,
		Missing:  req.missing,
		Measured: measured,
	}
	b, err := json.Append(make([]byte, 0, len(req.key.source)+len(req.measured)*32+128), &w, 0)
	if err != nil {
		return nil
	}
	return b
}

func decodeSystemTextRequest(data []byte) (systemTextRequest, error) {
	var w systemTextRequestWire
	if err := json.Unmarshal(data, &w); err != nil {
		return systemTextRequest{}, err
	}
	var measured []textMeasure
	if w.Measured != nil {
		measured = make([]textMeasure, len(w.Measured))
		for i, m := range w.Measured {
			measured[i] = textMeasure{width: m.Width, ascent: m.Ascent, descent: m.Descent}
		}
	}
	return systemTextRequest{
		key: layoutKey{
			source:   w.Key.Source,
			dialect:  w.Key.Dialect,
			display:  w.Key.Display,
			maxWidth: w.Key.MaxWidth,
		},
		language: w.Language,
		missing:  w.Missing,
		measured: measured,
	}, nil
}

var errInvalidBoxWire = errors.New("formula: invalid encoded box")

type itemRuleWire struct {
	Idx  int              `json:"i"`
	X    float32          `json:"x,omitempty"`
	Y    float32          `json:"y,omitempty"`
	W    float32          `json:"w,omitempty"`
	H    float32          `json:"h,omitempty"`
	Snap display.SnapAxis `json:"s,omitempty"`
}

type itemPaintWire struct {
	Idx  int          `json:"i"`
	Role display.Role `json:"r,omitempty"`
	RGBA uint32       `json:"c,omitempty"`
	Exp  bool         `json:"e,omitempty"`
}

// boxWire carries the Untie display.Box fields needed across the browser Web
// Worker boundary in flat JSON arrays so github.com/segmentio/encoding/json
// avoids per-segment/per-item object key overhead and decodes into flat slabs.
type boxWire struct {
	Width      float32 `json:"w,omitempty"`
	Ascent     float32 `json:"a,omitempty"`
	Descent    float32 `json:"d,omitempty"`
	Italic     float32 `json:"i,omitempty"`
	AxisHeight float32 `json:"ax,omitempty"`
	Overflow   float32 `json:"ov,omitempty"`

	ItemCount   int               `json:"ic,omitempty"`
	ItemKinds   []byte            `json:"ik,omitempty"`
	ItemPathIdx []int             `json:"ip,omitempty"`
	ItemFloats  []float32         `json:"if,omitempty"`
	ItemRules   []itemRuleWire    `json:"ir,omitempty"`
	ItemPaints  []itemPaintWire   `json:"ia,omitempty"`
	ItemNodes   []identity.NodeID `json:"in,omitempty"`
	FontIDs     []string          `json:"fi,omitempty"`
	ItemFontIdx []int             `json:"ifn,omitempty"`
	ItemGlyphs  []uint16          `json:"igl,omitempty"`

	PathSegLens []int     `json:"pl,omitempty"`
	PathBounds  []float32 `json:"pb,omitempty"`
	PathOps     []byte    `json:"po,omitempty"`
	PathPts     []float32 `json:"pp,omitempty"`

	HitInts  []int             `json:"hi,omitempty"`
	HitArea  []float32         `json:"ha,omitempty"`
	HitKinds []byte            `json:"hk,omitempty"`
	HitNodes []identity.NodeID `json:"hn,omitempty"`

	CaretSrc   []int             `json:"cs,omitempty"`
	CaretPos   []float32         `json:"cp,omitempty"`
	CaretNodes []identity.NodeID `json:"cn,omitempty"`

	FontUsage display.FontUsage `json:"fu"`
}

func segPointCount(op geometry.SegOp) (int, bool) {
	switch op {
	case untie.SegMoveTo, untie.SegLineTo:
		return 1, true
	case untie.SegQuadTo:
		return 2, true
	case untie.SegCubeTo:
		return 3, true
	case untie.SegClose:
		return 0, true
	default:
		return 0, false
	}
}

var boxWirePool = sync.Pool{
	New: func() any { return new(boxWire) },
}

// maxPooledWireElems bounds retained slice capacity in boxWirePool so an
// unusually large formula does not pin oversized scratch buffers.
const maxPooledWireElems = 32768

func getBoxWire() *boxWire {
	w := boxWirePool.Get().(*boxWire)
	w.reset()
	return w
}

func putBoxWire(w *boxWire) {
	if cap(w.PathPts) > maxPooledWireElems || cap(w.ItemFloats) > maxPooledWireElems {
		return
	}
	w.reset()
	boxWirePool.Put(w)
}

func (w *boxWire) reset() {
	w.Width = 0
	w.Ascent = 0
	w.Descent = 0
	w.Italic = 0
	w.AxisHeight = 0
	w.Overflow = 0
	w.ItemCount = 0
	w.ItemKinds = w.ItemKinds[:0]
	w.ItemPathIdx = w.ItemPathIdx[:0]
	w.ItemFloats = w.ItemFloats[:0]
	w.ItemRules = w.ItemRules[:0]
	w.ItemPaints = w.ItemPaints[:0]
	w.ItemNodes = w.ItemNodes[:0]
	clear(w.FontIDs)
	w.FontIDs = w.FontIDs[:0]
	w.ItemFontIdx = w.ItemFontIdx[:0]
	w.ItemGlyphs = w.ItemGlyphs[:0]
	w.PathSegLens = w.PathSegLens[:0]
	w.PathBounds = w.PathBounds[:0]
	w.PathOps = w.PathOps[:0]
	w.PathPts = w.PathPts[:0]
	w.HitInts = w.HitInts[:0]
	w.HitArea = w.HitArea[:0]
	w.HitKinds = w.HitKinds[:0]
	w.HitNodes = w.HitNodes[:0]
	w.CaretSrc = w.CaretSrc[:0]
	w.CaretPos = w.CaretPos[:0]
	w.CaretNodes = w.CaretNodes[:0]
	w.FontUsage = display.FontUsage{}
}

func encodeBox(box *untie.Box) []byte {
	if box == nil {
		return nil
	}
	w := getBoxWire()
	defer putBoxWire(w)
	w.Width = box.Width
	w.Ascent = box.Ascent
	w.Descent = box.Descent
	w.Italic = box.Italic
	w.AxisHeight = box.AxisHeight
	w.Overflow = box.Overflow
	w.FontUsage = box.FontUsage
	if n := len(box.Items); n > 0 {
		w.ItemCount = n
		w.ItemKinds = slices.Grow(w.ItemKinds, n)[:n]
		w.ItemPathIdx = slices.Grow(w.ItemPathIdx, n)[:n]
		w.ItemFloats = slices.Grow(w.ItemFloats, n*7)[:n*7]
		hasNodes := false
		hasFonts := false
		hasGlyphs := false
		for i := range box.Items {
			it := &box.Items[i]
			w.ItemKinds[i] = byte(it.Kind)
			w.ItemPathIdx[i] = it.PathIndex
			f := w.ItemFloats[i*7 : i*7+7]
			f[0], f[1], f[2], f[3] = it.Bound.X, it.Bound.Y, it.Bound.Width, it.Bound.Height
			f[4], f[5], f[6] = it.At.X, it.At.Y, it.Em
			if it.Rect != (geometry.Rect{}) || it.Snap != 0 {
				w.ItemRules = append(w.ItemRules, itemRuleWire{
					Idx: i, X: it.Rect.X, Y: it.Rect.Y, W: it.Rect.Width, H: it.Rect.Height, Snap: it.Snap,
				})
			}
			if it.Paint != (display.Paint{}) {
				c := it.Paint.Explicit
				w.ItemPaints = append(w.ItemPaints, itemPaintWire{
					Idx:  i,
					Role: it.Paint.Role,
					RGBA: uint32(c.R)<<24 | uint32(c.G)<<16 | uint32(c.B)<<8 | uint32(c.A),
					Exp:  it.Paint.HasExplicit,
				})
			}
			if it.NodeID != 0 {
				hasNodes = true
			}
			if it.FontID != "" {
				hasFonts = true
			}
			if it.Glyph != 0 {
				hasGlyphs = true
			}
		}
		if hasNodes {
			w.ItemNodes = slices.Grow(w.ItemNodes, n)[:n]
			for i := range box.Items {
				w.ItemNodes[i] = box.Items[i].NodeID
			}
		}
		if hasFonts {
			w.ItemFontIdx = slices.Grow(w.ItemFontIdx, n)[:n]
			for i := range box.Items {
				fid := box.Items[i].FontID
				if fid == "" {
					w.ItemFontIdx[i] = 0
					continue
				}
				idx := 0
				for j, existing := range w.FontIDs {
					if existing == fid {
						idx = j + 1
						break
					}
				}
				if idx == 0 {
					w.FontIDs = append(w.FontIDs, fid)
					idx = len(w.FontIDs)
				}
				w.ItemFontIdx[i] = idx
			}
		}
		if hasGlyphs {
			w.ItemGlyphs = slices.Grow(w.ItemGlyphs, n)[:n]
			for i := range box.Items {
				w.ItemGlyphs[i] = box.Items[i].Glyph
			}
		}
	}
	if np := len(box.Paths); np > 0 {
		segCount, ptCount := 0, 0
		for i := range box.Paths {
			segs := box.Paths[i].Segments
			segCount += len(segs)
			for j := range segs {
				if pc, ok := segPointCount(segs[j].Op); ok {
					ptCount += pc * 2
				}
			}
		}
		w.PathSegLens = slices.Grow(w.PathSegLens, np)[:np]
		w.PathBounds = slices.Grow(w.PathBounds, np*4)[:np*4]
		if segCount > 0 {
			w.PathOps = slices.Grow(w.PathOps, segCount)
		}
		if ptCount > 0 {
			w.PathPts = slices.Grow(w.PathPts, ptCount)
		}
		for i := range box.Paths {
			p := &box.Paths[i]
			w.PathSegLens[i] = len(p.Segments)
			pb := w.PathBounds[i*4 : i*4+4]
			pb[0], pb[1], pb[2], pb[3] = p.Bound.X, p.Bound.Y, p.Bound.Width, p.Bound.Height
			for j := range p.Segments {
				seg := &p.Segments[j]
				w.PathOps = append(w.PathOps, byte(seg.Op))
				if pc, ok := segPointCount(seg.Op); ok {
					for k := range pc {
						w.PathPts = append(w.PathPts, seg.Points[k].X, seg.Points[k].Y)
					}
				}
			}
		}
	}
	if nh := len(box.Hits); nh > 0 {
		w.HitInts = slices.Grow(w.HitInts, nh*3)[:nh*3]
		w.HitArea = slices.Grow(w.HitArea, nh*4)[:nh*4]
		w.HitKinds = slices.Grow(w.HitKinds, nh)[:nh]
		hasNodes := false
		for i := range box.Hits {
			h := &box.Hits[i]
			hi := w.HitInts[i*3 : i*3+3]
			hi[0], hi[1], hi[2] = h.Source.Start, h.Source.End, h.Depth
			ha := w.HitArea[i*4 : i*4+4]
			ha[0], ha[1], ha[2], ha[3] = h.Area.X, h.Area.Y, h.Area.Width, h.Area.Height
			w.HitKinds[i] = byte(h.Kind)
			if h.NodeID != 0 {
				hasNodes = true
			}
		}
		if hasNodes {
			w.HitNodes = slices.Grow(w.HitNodes, nh)[:nh]
			for i := range box.Hits {
				w.HitNodes[i] = box.Hits[i].NodeID
			}
		}
	}
	if nc := len(box.CaretStops); nc > 0 {
		w.CaretSrc = slices.Grow(w.CaretSrc, nc)[:nc]
		w.CaretPos = slices.Grow(w.CaretPos, nc*3)[:nc*3]
		hasNodes := false
		for i := range box.CaretStops {
			c := &box.CaretStops[i]
			w.CaretSrc[i] = c.Source
			cp := w.CaretPos[i*3 : i*3+3]
			cp[0], cp[1], cp[2] = c.X, c.Top, c.Bottom
			if c.NodeID != 0 {
				hasNodes = true
			}
		}
		if hasNodes {
			w.CaretNodes = slices.Grow(w.CaretNodes, nc)[:nc]
			for i := range box.CaretStops {
				w.CaretNodes[i] = box.CaretStops[i].NodeID
			}
		}
	}
	capHint := 512 + len(w.ItemFloats)*14 + len(w.PathPts)*14 + len(w.PathOps)*2 + len(w.HitArea)*12 + len(w.CaretPos)*12 + len(w.ItemPathIdx)*4 + len(w.HitInts)*6 + len(w.CaretSrc)*6
	b, err := json.Append(make([]byte, 0, capHint), w, 0)
	if err != nil {
		return nil
	}
	return b
}

func decodeBox(data []byte) (*untie.Box, error) {
	if len(data) == 0 {
		return nil, nil
	}
	w := getBoxWire()
	defer putBoxWire(w)
	if err := json.Unmarshal(data, w); err != nil {
		return nil, err
	}
	box := &untie.Box{
		Width:      w.Width,
		Ascent:     w.Ascent,
		Descent:    w.Descent,
		Italic:     w.Italic,
		AxisHeight: w.AxisHeight,
		Overflow:   w.Overflow,
		FontUsage:  w.FontUsage,
	}
	if w.ItemCount < 0 {
		return nil, errInvalidBoxWire
	}
	if n := w.ItemCount; n > 0 {
		if len(w.ItemKinds) != n || len(w.ItemPathIdx) != n || len(w.ItemFloats) != n*7 ||
			(len(w.ItemNodes) != 0 && len(w.ItemNodes) != n) ||
			(len(w.ItemFontIdx) != 0 && len(w.ItemFontIdx) != n) ||
			(len(w.ItemGlyphs) != 0 && len(w.ItemGlyphs) != n) {
			return nil, errInvalidBoxWire
		}
		items := make([]display.Item, n)
		hasNodes := len(w.ItemNodes) > 0
		hasFonts := len(w.ItemFontIdx) > 0
		hasGlyphs := len(w.ItemGlyphs) > 0
		fontIDs := w.FontIDs
		for i := range n {
			f := w.ItemFloats[i*7 : i*7+7]
			it := &items[i]
			it.Kind = display.ItemKind(w.ItemKinds[i])
			it.PathIndex = w.ItemPathIdx[i]
			it.Bound = geometry.Rect{X: f[0], Y: f[1], Width: f[2], Height: f[3]}
			it.At = geometry.Point{X: f[4], Y: f[5]}
			it.Em = f[6]
			if hasNodes {
				it.NodeID = w.ItemNodes[i]
			}
			if hasFonts {
				fi := w.ItemFontIdx[i]
				if fi < 0 || fi > len(fontIDs) {
					return nil, errInvalidBoxWire
				}
				if fi > 0 {
					it.FontID = fontIDs[fi-1]
				}
			}
			if hasGlyphs {
				it.Glyph = w.ItemGlyphs[i]
			}
		}
		for _, r := range w.ItemRules {
			if r.Idx < 0 || r.Idx >= n {
				return nil, errInvalidBoxWire
			}
			items[r.Idx].Rect = geometry.Rect{X: r.X, Y: r.Y, Width: r.W, Height: r.H}
			items[r.Idx].Snap = r.Snap
		}
		for _, p := range w.ItemPaints {
			if p.Idx < 0 || p.Idx >= n {
				return nil, errInvalidBoxWire
			}
			items[p.Idx].Paint = display.Paint{
				Role:        p.Role,
				HasExplicit: p.Exp,
				Explicit: display.RGBA{
					R: uint8(p.RGBA >> 24),
					G: uint8(p.RGBA >> 16),
					B: uint8(p.RGBA >> 8),
					A: uint8(p.RGBA),
				},
			}
		}
		box.Items = items
	}
	if np := len(w.PathSegLens); np > 0 {
		if len(w.PathBounds) != np*4 {
			return nil, errInvalidBoxWire
		}
		totalSegs := 0
		for _, sl := range w.PathSegLens {
			if sl < 0 {
				return nil, errInvalidBoxWire
			}
			totalSegs += sl
		}
		if len(w.PathOps) != totalSegs {
			return nil, errInvalidBoxWire
		}
		paths := make([]display.PathTemplate, np)
		var segSlab []geometry.Segment
		if totalSegs > 0 {
			segSlab = make([]geometry.Segment, totalSegs)
		}
		opIdx, ptIdx := 0, 0
		pts := w.PathPts
		for i := range np {
			pb := w.PathBounds[i*4 : i*4+4]
			paths[i].Bound = geometry.Rect{X: pb[0], Y: pb[1], Width: pb[2], Height: pb[3]}
			sl := w.PathSegLens[i]
			if sl == 0 {
				continue
			}
			segs := segSlab[opIdx : opIdx+sl : opIdx+sl]
			for j := range sl {
				op := geometry.SegOp(w.PathOps[opIdx])
				opIdx++
				pc, ok := segPointCount(op)
				if !ok || ptIdx+pc*2 > len(pts) {
					return nil, errInvalidBoxWire
				}
				segs[j].Op = op
				for k := range pc {
					segs[j].Points[k] = geometry.Point{X: pts[ptIdx], Y: pts[ptIdx+1]}
					ptIdx += 2
				}
			}
			paths[i].Segments = segs
		}
		if ptIdx != len(pts) {
			return nil, errInvalidBoxWire
		}
		box.Paths = paths
	}
	if nh := len(w.HitKinds); nh > 0 {
		if len(w.HitInts) != nh*3 || len(w.HitArea) != nh*4 || (len(w.HitNodes) != 0 && len(w.HitNodes) != nh) {
			return nil, errInvalidBoxWire
		}
		hits := make([]display.Hit, nh)
		for i := range nh {
			hi := w.HitInts[i*3 : i*3+3]
			ha := w.HitArea[i*4 : i*4+4]
			hits[i] = display.Hit{
				Source: source.Range{Start: hi[0], End: hi[1]},
				Area:   geometry.Rect{X: ha[0], Y: ha[1], Width: ha[2], Height: ha[3]},
				Depth:  hi[2],
				Kind:   display.HitKind(w.HitKinds[i]),
			}
			if len(w.HitNodes) > 0 {
				hits[i].NodeID = w.HitNodes[i]
			}
		}
		box.Hits = hits
	}
	if nc := len(w.CaretSrc); nc > 0 {
		if len(w.CaretPos) != nc*3 || (len(w.CaretNodes) != 0 && len(w.CaretNodes) != nc) {
			return nil, errInvalidBoxWire
		}
		carets := make([]display.CaretStop, nc)
		for i := range nc {
			cp := w.CaretPos[i*3 : i*3+3]
			carets[i] = display.CaretStop{
				Source: w.CaretSrc[i],
				X:      cp[0],
				Top:    cp[1],
				Bottom: cp[2],
			}
			if len(w.CaretNodes) > 0 {
				carets[i].NodeID = w.CaretNodes[i]
			}
		}
		box.CaretStops = carets
	}
	return box, nil
}
