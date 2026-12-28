package formula

import (
	"encoding/binary"
	"errors"
	"math"

	"github.com/caelyreth/untie"
	"github.com/caelyreth/untie/display"
	"github.com/caelyreth/untie/geometry"
	"github.com/caelyreth/untie/identity"
	"github.com/caelyreth/untie/source"
)

// textMeasure is one measured system text run's geometry without importing core.
type textMeasure struct {
	width   float32
	ascent  float32
	descent float32
}

// Binary codecs for transferring Untie layout requests and display boxes across
// a browser Web Worker boundary without reflection or loss of geometry, hit
// testing, caret stops, or font fallback metadata.

type binWriter struct {
	b []byte
}

func (w *binWriter) u8(v uint8) { w.b = append(w.b, v) }

func (w *binWriter) bool(v bool) {
	if v {
		w.b = append(w.b, 1)
	} else {
		w.b = append(w.b, 0)
	}
}

func (w *binWriter) u16(v uint16) { w.b = binary.LittleEndian.AppendUint16(w.b, v) }
func (w *binWriter) u32(v uint32) { w.b = binary.LittleEndian.AppendUint32(w.b, v) }
func (w *binWriter) i32(v int)    { w.u32(uint32(int32(v))) }
func (w *binWriter) u64(v uint64) { w.b = binary.LittleEndian.AppendUint64(w.b, v) }
func (w *binWriter) f32(v float32) {
	w.u32(math.Float32bits(v))
}

func (w *binWriter) str(s string) {
	w.u32(uint32(len(s)))
	w.b = append(w.b, s...)
}

func (w *binWriter) point(p geometry.Point) {
	w.f32(p.X)
	w.f32(p.Y)
}

func (w *binWriter) rect(r geometry.Rect) {
	w.f32(r.X)
	w.f32(r.Y)
	w.f32(r.Width)
	w.f32(r.Height)
}

func (w *binWriter) srcRange(r source.Range) {
	w.i32(r.Start)
	w.i32(r.End)
}

type binReader struct {
	b   []byte
	pos int
	err error
}

func (r *binReader) need(n int) bool {
	if r.err != nil {
		return false
	}
	if n < 0 || n > len(r.b)-r.pos {
		r.err = errors.New("formula: truncated wire message")
		return false
	}
	return true
}

func (r *binReader) u8() uint8 {
	if !r.need(1) {
		return 0
	}
	v := r.b[r.pos]
	r.pos++
	return v
}

func (r *binReader) bool() bool { return r.u8() != 0 }

func (r *binReader) u16() uint16 {
	if !r.need(2) {
		return 0
	}
	v := binary.LittleEndian.Uint16(r.b[r.pos : r.pos+2])
	r.pos += 2
	return v
}

func (r *binReader) u32() uint32 {
	if !r.need(4) {
		return 0
	}
	v := binary.LittleEndian.Uint32(r.b[r.pos : r.pos+4])
	r.pos += 4
	return v
}

func (r *binReader) i32() int { return int(int32(r.u32())) }

func (r *binReader) u64() uint64 {
	if !r.need(8) {
		return 0
	}
	v := binary.LittleEndian.Uint64(r.b[r.pos : r.pos+8])
	r.pos += 8
	return v
}

func (r *binReader) f32() float32 { return math.Float32frombits(r.u32()) }

func (r *binReader) str() string {
	n := int(r.u32())
	if !r.need(n) {
		return ""
	}
	s := string(r.b[r.pos : r.pos+n])
	r.pos += n
	return s
}

func (r *binReader) strIntern(last *string) string {
	n := int(r.u32())
	if !r.need(n) {
		return ""
	}
	raw := r.b[r.pos : r.pos+n]
	r.pos += n
	if n == 0 {
		return ""
	}
	if len(*last) == n && string(raw) == *last {
		return *last
	}
	s := string(raw)
	*last = s
	return s
}

func (r *binReader) point() geometry.Point {
	if !r.need(8) {
		return geometry.Point{}
	}
	b := r.b[r.pos : r.pos+8]
	r.pos += 8
	return geometry.Point{
		X: math.Float32frombits(binary.LittleEndian.Uint32(b[0:4])),
		Y: math.Float32frombits(binary.LittleEndian.Uint32(b[4:8])),
	}
}

func (r *binReader) rect() geometry.Rect {
	if !r.need(16) {
		return geometry.Rect{}
	}
	b := r.b[r.pos : r.pos+16]
	r.pos += 16
	return geometry.Rect{
		X:      math.Float32frombits(binary.LittleEndian.Uint32(b[0:4])),
		Y:      math.Float32frombits(binary.LittleEndian.Uint32(b[4:8])),
		Width:  math.Float32frombits(binary.LittleEndian.Uint32(b[8:12])),
		Height: math.Float32frombits(binary.LittleEndian.Uint32(b[12:16])),
	}
}

func (r *binReader) srcRange() source.Range {
	if !r.need(8) {
		return source.Range{}
	}
	b := r.b[r.pos : r.pos+8]
	r.pos += 8
	return source.Range{
		Start: int(int32(binary.LittleEndian.Uint32(b[0:4]))),
		End:   int(int32(binary.LittleEndian.Uint32(b[4:8]))),
	}
}

type layoutRequest struct {
	source  string
	dialect untie.Dialect
	mode    untie.Mode
	style   untie.Style
	opts    untie.LayoutOptions
}

func encodeLayoutRequest(req layoutRequest) []byte {
	size := 4 + len(req.source) + 2 + 13 + 4 + 3
	for _, f := range req.style.Features {
		size += 4 + len(f)
	}
	w := binWriter{b: make([]byte, 0, size)}
	w.str(req.source)
	w.u8(uint8(req.dialect))
	w.u8(uint8(req.mode))
	w.f32(req.style.Size)
	w.f32(req.style.MaxWidth)
	w.u8(uint8(req.style.Align))
	w.i32(req.style.ScriptLevel)
	w.u32(uint32(len(req.style.Features)))
	for _, f := range req.style.Features {
		w.str(f)
	}
	w.bool(req.style.GlyphRefs)
	w.bool(req.style.GenerateAlt)
	w.u8(uint8(req.opts.Recovery))
	return w.b
}

func decodeLayoutRequest(data []byte) (layoutRequest, error) {
	r := binReader{b: data}
	req := layoutRequest{
		source:  r.str(),
		dialect: untie.Dialect(r.u8()),
		mode:    untie.Mode(r.u8()),
		style: untie.Style{
			Size:        r.f32(),
			MaxWidth:    r.f32(),
			Align:       untie.Align(r.u8()),
			ScriptLevel: r.i32(),
		},
	}
	if n := int(r.u32()); n > 0 {
		if !r.need(n * 4) {
			return layoutRequest{}, r.err
		}
		req.style.Features = make([]string, n)
		for i := range req.style.Features {
			req.style.Features[i] = r.str()
		}
	}
	req.style.GlyphRefs = r.bool()
	req.style.GenerateAlt = r.bool()
	req.opts.Recovery = untie.RecoveryMode(r.u8())
	return req, r.err
}

type systemTextRequest struct {
	key      layoutKey
	language string
	missing  []untie.MissingFallback
	measured []textMeasure
}

func encodeSystemTextRequest(req systemTextRequest) []byte {
	size := 4 + len(req.key.source) + 6 + 4 + len(req.language) + 8 + len(req.measured)*12
	for _, m := range req.missing {
		size += 16 + len(m.Text)
		for _, f := range m.TriedFaces {
			size += 4 + len(f)
		}
	}
	w := binWriter{b: make([]byte, 0, size)}
	w.str(req.key.source)
	w.u8(uint8(req.key.dialect))
	w.bool(req.key.display)
	w.f32(req.key.maxWidth)
	w.str(req.language)
	w.u32(uint32(len(req.missing)))
	for _, m := range req.missing {
		w.srcRange(m.Source)
		w.str(m.Text)
		w.u32(uint32(len(m.TriedFaces)))
		for _, f := range m.TriedFaces {
			w.str(f)
		}
	}
	w.u32(uint32(len(req.measured)))
	for _, m := range req.measured {
		w.f32(m.width)
		w.f32(m.ascent)
		w.f32(m.descent)
	}
	return w.b
}

func decodeSystemTextRequest(data []byte) (systemTextRequest, error) {
	r := binReader{b: data}
	req := systemTextRequest{
		key: layoutKey{
			source:   r.str(),
			dialect:  Dialect(r.u8()),
			display:  r.bool(),
			maxWidth: r.f32(),
		},
		language: r.str(),
	}
	if n := int(r.u32()); n > 0 {
		if !r.need(n * 12) {
			return systemTextRequest{}, r.err
		}
		req.missing = make([]untie.MissingFallback, n)
		for i := range req.missing {
			req.missing[i].Source = r.srcRange()
			req.missing[i].Text = r.str()
			if k := int(r.u32()); k > 0 {
				if !r.need(k * 4) {
					return systemTextRequest{}, r.err
				}
				tried := make([]string, k)
				for j := range tried {
					tried[j] = r.str()
				}
				req.missing[i].TriedFaces = tried
			}
		}
	}
	if n := int(r.u32()); n > 0 {
		if !r.need(n * 12) {
			return systemTextRequest{}, r.err
		}
		req.measured = make([]textMeasure, n)
		for i := range req.measured {
			req.measured[i] = textMeasure{width: r.f32(), ascent: r.f32(), descent: r.f32()}
		}
	}
	return req, r.err
}

func encodeBox(box *untie.Box) []byte {
	if box == nil {
		return nil
	}
	size := 24 + 24 + len(box.Hits)*37 + len(box.CaretStops)*24
	for i := range box.Items {
		it := &box.Items[i]
		size += 66 + len(it.FontID)
		if it.Paint.HasExplicit {
			size += 4
		}
	}
	for i := range box.Paths {
		segs := box.Paths[i].Segments
		size += 20
		for j := range segs {
			switch segs[j].Op {
			case geometry.SegMoveTo, geometry.SegLineTo:
				size += 9
			case geometry.SegQuadTo:
				size += 17
			case geometry.SegCubeTo:
				size += 25
			default:
				size++
			}
		}
	}
	for i := range box.FontUsage.Faces {
		size += 14 + len(box.FontUsage.Faces[i].FaceID)
	}
	for i := range box.FontUsage.Missing {
		m := &box.FontUsage.Missing[i]
		size += 16 + len(m.Text)
		for _, f := range m.TriedFaces {
			size += 4 + len(f)
		}
	}
	buf := make([]byte, size)
	pos := 0

	// Header (24 bytes) + Items count (4 bytes)
	hdr := buf[pos : pos+28]
	binary.LittleEndian.PutUint32(hdr[0:4], math.Float32bits(box.Width))
	binary.LittleEndian.PutUint32(hdr[4:8], math.Float32bits(box.Ascent))
	binary.LittleEndian.PutUint32(hdr[8:12], math.Float32bits(box.Descent))
	binary.LittleEndian.PutUint32(hdr[12:16], math.Float32bits(box.Italic))
	binary.LittleEndian.PutUint32(hdr[16:20], math.Float32bits(box.AxisHeight))
	binary.LittleEndian.PutUint32(hdr[20:24], math.Float32bits(box.Overflow))
	binary.LittleEndian.PutUint32(hdr[24:28], uint32(len(box.Items)))
	pos += 28

	for i := range box.Items {
		it := &box.Items[i]
		buf[pos] = uint8(it.Kind)
		buf[pos+1] = uint8(it.Paint.Role)
		if it.Paint.HasExplicit {
			buf[pos+2] = 1
			buf[pos+3] = it.Paint.Explicit.R
			buf[pos+4] = it.Paint.Explicit.G
			buf[pos+5] = it.Paint.Explicit.B
			buf[pos+6] = it.Paint.Explicit.A
			pos += 7
		} else {
			buf[pos+2] = 0
			pos += 3
		}
		mid := buf[pos : pos+49]
		binary.LittleEndian.PutUint32(mid[0:4], math.Float32bits(it.Bound.X))
		binary.LittleEndian.PutUint32(mid[4:8], math.Float32bits(it.Bound.Y))
		binary.LittleEndian.PutUint32(mid[8:12], math.Float32bits(it.Bound.Width))
		binary.LittleEndian.PutUint32(mid[12:16], math.Float32bits(it.Bound.Height))
		binary.LittleEndian.PutUint64(mid[16:24], uint64(it.NodeID))
		binary.LittleEndian.PutUint32(mid[24:28], uint32(int32(it.PathIndex)))
		binary.LittleEndian.PutUint32(mid[28:32], math.Float32bits(it.Rect.X))
		binary.LittleEndian.PutUint32(mid[32:36], math.Float32bits(it.Rect.Y))
		binary.LittleEndian.PutUint32(mid[36:40], math.Float32bits(it.Rect.Width))
		binary.LittleEndian.PutUint32(mid[40:44], math.Float32bits(it.Rect.Height))
		mid[44] = uint8(it.Snap)
		binary.LittleEndian.PutUint32(mid[45:49], uint32(len(it.FontID)))
		pos += 49
		if len(it.FontID) > 0 {
			pos += copy(buf[pos:], it.FontID)
		}
		tail := buf[pos : pos+14]
		binary.LittleEndian.PutUint16(tail[0:2], it.Glyph)
		binary.LittleEndian.PutUint32(tail[2:6], math.Float32bits(it.At.X))
		binary.LittleEndian.PutUint32(tail[6:10], math.Float32bits(it.At.Y))
		binary.LittleEndian.PutUint32(tail[10:14], math.Float32bits(it.Em))
		pos += 14
	}

	binary.LittleEndian.PutUint32(buf[pos:pos+4], uint32(len(box.Paths)))
	pos += 4
	for i := range box.Paths {
		path := &box.Paths[i]
		segs := path.Segments
		ph := buf[pos : pos+20]
		binary.LittleEndian.PutUint32(ph[0:4], math.Float32bits(path.Bound.X))
		binary.LittleEndian.PutUint32(ph[4:8], math.Float32bits(path.Bound.Y))
		binary.LittleEndian.PutUint32(ph[8:12], math.Float32bits(path.Bound.Width))
		binary.LittleEndian.PutUint32(ph[12:16], math.Float32bits(path.Bound.Height))
		binary.LittleEndian.PutUint32(ph[16:20], uint32(len(segs)))
		pos += 20
		for j := range segs {
			seg := &segs[j]
			switch seg.Op {
			case geometry.SegMoveTo, geometry.SegLineTo:
				s := buf[pos : pos+9]
				s[0] = uint8(seg.Op)
				binary.LittleEndian.PutUint32(s[1:5], math.Float32bits(seg.Points[0].X))
				binary.LittleEndian.PutUint32(s[5:9], math.Float32bits(seg.Points[0].Y))
				pos += 9
			case geometry.SegQuadTo:
				s := buf[pos : pos+17]
				s[0] = uint8(seg.Op)
				binary.LittleEndian.PutUint32(s[1:5], math.Float32bits(seg.Points[0].X))
				binary.LittleEndian.PutUint32(s[5:9], math.Float32bits(seg.Points[0].Y))
				binary.LittleEndian.PutUint32(s[9:13], math.Float32bits(seg.Points[1].X))
				binary.LittleEndian.PutUint32(s[13:17], math.Float32bits(seg.Points[1].Y))
				pos += 17
			case geometry.SegCubeTo:
				s := buf[pos : pos+25]
				s[0] = uint8(seg.Op)
				binary.LittleEndian.PutUint32(s[1:5], math.Float32bits(seg.Points[0].X))
				binary.LittleEndian.PutUint32(s[5:9], math.Float32bits(seg.Points[0].Y))
				binary.LittleEndian.PutUint32(s[9:13], math.Float32bits(seg.Points[1].X))
				binary.LittleEndian.PutUint32(s[13:17], math.Float32bits(seg.Points[1].Y))
				binary.LittleEndian.PutUint32(s[17:21], math.Float32bits(seg.Points[2].X))
				binary.LittleEndian.PutUint32(s[21:25], math.Float32bits(seg.Points[2].Y))
				pos += 25
			default:
				buf[pos] = uint8(seg.Op)
				pos++
			}
		}
	}

	binary.LittleEndian.PutUint32(buf[pos:pos+4], uint32(len(box.Hits)))
	pos += 4
	for i := range box.Hits {
		hit := &box.Hits[i]
		row := buf[pos : pos+37]
		binary.LittleEndian.PutUint32(row[0:4], uint32(int32(hit.Source.Start)))
		binary.LittleEndian.PutUint32(row[4:8], uint32(int32(hit.Source.End)))
		binary.LittleEndian.PutUint32(row[8:12], math.Float32bits(hit.Area.X))
		binary.LittleEndian.PutUint32(row[12:16], math.Float32bits(hit.Area.Y))
		binary.LittleEndian.PutUint32(row[16:20], math.Float32bits(hit.Area.Width))
		binary.LittleEndian.PutUint32(row[20:24], math.Float32bits(hit.Area.Height))
		binary.LittleEndian.PutUint32(row[24:28], uint32(int32(hit.Depth)))
		row[28] = uint8(hit.Kind)
		binary.LittleEndian.PutUint64(row[29:37], uint64(hit.NodeID))
		pos += 37
	}

	binary.LittleEndian.PutUint32(buf[pos:pos+4], uint32(len(box.CaretStops)))
	pos += 4
	for i := range box.CaretStops {
		c := &box.CaretStops[i]
		row := buf[pos : pos+24]
		binary.LittleEndian.PutUint32(row[0:4], uint32(int32(c.Source)))
		binary.LittleEndian.PutUint32(row[4:8], math.Float32bits(c.X))
		binary.LittleEndian.PutUint32(row[8:12], math.Float32bits(c.Top))
		binary.LittleEndian.PutUint32(row[12:16], math.Float32bits(c.Bottom))
		binary.LittleEndian.PutUint64(row[16:24], uint64(c.NodeID))
		pos += 24
	}

	binary.LittleEndian.PutUint32(buf[pos:pos+4], uint32(len(box.FontUsage.Faces)))
	pos += 4
	for i := range box.FontUsage.Faces {
		f := &box.FontUsage.Faces[i]
		fh := buf[pos : pos+12]
		binary.LittleEndian.PutUint32(fh[0:4], uint32(int32(f.Source.Start)))
		binary.LittleEndian.PutUint32(fh[4:8], uint32(int32(f.Source.End)))
		binary.LittleEndian.PutUint32(fh[8:12], uint32(len(f.FaceID)))
		pos += 12
		if len(f.FaceID) > 0 {
			pos += copy(buf[pos:], f.FaceID)
		}
		if f.Fallback {
			buf[pos] = 1
		}
		if f.Missing {
			buf[pos+1] = 1
		}
		pos += 2
	}

	binary.LittleEndian.PutUint32(buf[pos:pos+4], uint32(len(box.FontUsage.Missing)))
	pos += 4
	for i := range box.FontUsage.Missing {
		m := &box.FontUsage.Missing[i]
		mh := buf[pos : pos+12]
		binary.LittleEndian.PutUint32(mh[0:4], uint32(int32(m.Source.Start)))
		binary.LittleEndian.PutUint32(mh[4:8], uint32(int32(m.Source.End)))
		binary.LittleEndian.PutUint32(mh[8:12], uint32(len(m.Text)))
		pos += 12
		if len(m.Text) > 0 {
			pos += copy(buf[pos:], m.Text)
		}
		binary.LittleEndian.PutUint32(buf[pos:pos+4], uint32(len(m.TriedFaces)))
		pos += 4
		for _, f := range m.TriedFaces {
			binary.LittleEndian.PutUint32(buf[pos:pos+4], uint32(len(f)))
			pos += 4
			if len(f) > 0 {
				pos += copy(buf[pos:], f)
			}
		}
	}

	return buf[:pos]
}

func decodeBox(data []byte) (*untie.Box, error) {
	if len(data) == 0 {
		return nil, nil
	}
	r := binReader{b: data}
	if !r.need(24) {
		return nil, r.err
	}
	hdr := r.b[r.pos : r.pos+24]
	r.pos += 24
	box := &untie.Box{
		Width:      math.Float32frombits(binary.LittleEndian.Uint32(hdr[0:4])),
		Ascent:     math.Float32frombits(binary.LittleEndian.Uint32(hdr[4:8])),
		Descent:    math.Float32frombits(binary.LittleEndian.Uint32(hdr[8:12])),
		Italic:     math.Float32frombits(binary.LittleEndian.Uint32(hdr[12:16])),
		AxisHeight: math.Float32frombits(binary.LittleEndian.Uint32(hdr[16:20])),
		Overflow:   math.Float32frombits(binary.LittleEndian.Uint32(hdr[20:24])),
	}

	var lastFontID string
	if n := int(r.u32()); n > 0 {
		if !r.need(n * 66) {
			return nil, r.err
		}
		box.Items = make([]display.Item, n)
		b := r.b
		pos := r.pos
		end := len(b)
		for i := range box.Items {
			if end-pos < 52 {
				r.pos = pos
				r.err = errors.New("formula: truncated wire message")
				return nil, r.err
			}
			it := &box.Items[i]
			it.Kind = display.ItemKind(b[pos])
			it.Paint.Role = display.Role(b[pos+1])
			hasExplicit := b[pos+2] != 0
			it.Paint.HasExplicit = hasExplicit
			pos += 3
			if hasExplicit {
				if end-pos < 53 {
					r.pos = pos
					r.err = errors.New("formula: truncated wire message")
					return nil, r.err
				}
				it.Paint.Explicit = display.RGBA{R: b[pos], G: b[pos+1], B: b[pos+2], A: b[pos+3]}
				pos += 4
			}
			mid := b[pos : pos+49]
			pos += 49
			it.Bound = geometry.Rect{
				X:      math.Float32frombits(binary.LittleEndian.Uint32(mid[0:4])),
				Y:      math.Float32frombits(binary.LittleEndian.Uint32(mid[4:8])),
				Width:  math.Float32frombits(binary.LittleEndian.Uint32(mid[8:12])),
				Height: math.Float32frombits(binary.LittleEndian.Uint32(mid[12:16])),
			}
			it.NodeID = identity.NodeID(binary.LittleEndian.Uint64(mid[16:24]))
			it.PathIndex = int(int32(binary.LittleEndian.Uint32(mid[24:28])))
			it.Rect = geometry.Rect{
				X:      math.Float32frombits(binary.LittleEndian.Uint32(mid[28:32])),
				Y:      math.Float32frombits(binary.LittleEndian.Uint32(mid[32:36])),
				Width:  math.Float32frombits(binary.LittleEndian.Uint32(mid[36:40])),
				Height: math.Float32frombits(binary.LittleEndian.Uint32(mid[40:44])),
			}
			it.Snap = display.SnapAxis(mid[44])
			fnu := binary.LittleEndian.Uint32(mid[45:49])
			if uint64(fnu)+14 > uint64(end-pos) {
				r.pos = pos
				r.err = errors.New("formula: truncated wire message")
				return nil, r.err
			}
			fn := int(fnu)
			if fn > 0 {
				raw := b[pos : pos+fn]
				pos += fn
				if len(lastFontID) == fn && string(raw) == lastFontID {
					it.FontID = lastFontID
				} else {
					lastFontID = string(raw)
					it.FontID = lastFontID
				}
			}
			tail := b[pos : pos+14]
			pos += 14
			it.Glyph = binary.LittleEndian.Uint16(tail[0:2])
			it.At = geometry.Point{
				X: math.Float32frombits(binary.LittleEndian.Uint32(tail[2:6])),
				Y: math.Float32frombits(binary.LittleEndian.Uint32(tail[6:10])),
			}
			it.Em = math.Float32frombits(binary.LittleEndian.Uint32(tail[10:14]))
		}
		r.pos = pos
	}

	if n := int(r.u32()); n > 0 {
		if !r.need(n * 20) {
			return nil, r.err
		}
		box.Paths = make([]display.PathTemplate, n)
		b := r.b
		pos := r.pos
		end := len(b)
		var segSlab []geometry.Segment
		for i := range box.Paths {
			if end-pos < 20 {
				r.pos = pos
				r.err = errors.New("formula: truncated wire message")
				return nil, r.err
			}
			ph := b[pos : pos+20]
			pos += 20
			box.Paths[i].Bound = geometry.Rect{
				X:      math.Float32frombits(binary.LittleEndian.Uint32(ph[0:4])),
				Y:      math.Float32frombits(binary.LittleEndian.Uint32(ph[4:8])),
				Width:  math.Float32frombits(binary.LittleEndian.Uint32(ph[8:12])),
				Height: math.Float32frombits(binary.LittleEndian.Uint32(ph[12:16])),
			}
			ku := binary.LittleEndian.Uint32(ph[16:20])
			if ku == 0 {
				continue
			}
			if uint64(ku) > uint64(end-pos) {
				r.pos = pos
				r.err = errors.New("formula: truncated wire message")
				return nil, r.err
			}
			k := int(ku)
			var segs []geometry.Segment
			if n == 1 {
				segs = make([]geometry.Segment, k)
			} else {
				if len(segSlab) < k {
					chunk := max(k, min((n-i)*24, 1024))
					segSlab = make([]geometry.Segment, chunk)
				}
				segs = segSlab[:k:k]
				segSlab = segSlab[k:]
			}
			for j := range segs {
				if pos >= end {
					r.pos = pos
					r.err = errors.New("formula: truncated wire message")
					return nil, r.err
				}
				op := geometry.SegOp(b[pos])
				pos++
				segs[j].Op = op
				switch op {
				case geometry.SegMoveTo, geometry.SegLineTo:
					if end-pos < 8 {
						r.pos = pos
						r.err = errors.New("formula: truncated wire message")
						return nil, r.err
					}
					s := b[pos : pos+8]
					pos += 8
					segs[j].Points[0] = geometry.Point{
						X: math.Float32frombits(binary.LittleEndian.Uint32(s[0:4])),
						Y: math.Float32frombits(binary.LittleEndian.Uint32(s[4:8])),
					}
				case geometry.SegQuadTo:
					if end-pos < 16 {
						r.pos = pos
						r.err = errors.New("formula: truncated wire message")
						return nil, r.err
					}
					s := b[pos : pos+16]
					pos += 16
					segs[j].Points[0] = geometry.Point{
						X: math.Float32frombits(binary.LittleEndian.Uint32(s[0:4])),
						Y: math.Float32frombits(binary.LittleEndian.Uint32(s[4:8])),
					}
					segs[j].Points[1] = geometry.Point{
						X: math.Float32frombits(binary.LittleEndian.Uint32(s[8:12])),
						Y: math.Float32frombits(binary.LittleEndian.Uint32(s[12:16])),
					}
				case geometry.SegCubeTo:
					if end-pos < 24 {
						r.pos = pos
						r.err = errors.New("formula: truncated wire message")
						return nil, r.err
					}
					s := b[pos : pos+24]
					pos += 24
					segs[j].Points[0] = geometry.Point{
						X: math.Float32frombits(binary.LittleEndian.Uint32(s[0:4])),
						Y: math.Float32frombits(binary.LittleEndian.Uint32(s[4:8])),
					}
					segs[j].Points[1] = geometry.Point{
						X: math.Float32frombits(binary.LittleEndian.Uint32(s[8:12])),
						Y: math.Float32frombits(binary.LittleEndian.Uint32(s[12:16])),
					}
					segs[j].Points[2] = geometry.Point{
						X: math.Float32frombits(binary.LittleEndian.Uint32(s[16:20])),
						Y: math.Float32frombits(binary.LittleEndian.Uint32(s[20:24])),
					}
				}
			}
			box.Paths[i].Segments = segs
		}
		r.pos = pos
	}

	if n := int(r.u32()); n > 0 {
		if !r.need(n * 37) {
			return nil, r.err
		}
		box.Hits = make([]display.Hit, n)
		b := r.b[r.pos : r.pos+n*37]
		r.pos += n * 37
		for i := range box.Hits {
			row := b[i*37 : i*37+37]
			box.Hits[i] = display.Hit{
				Source: source.Range{
					Start: int(int32(binary.LittleEndian.Uint32(row[0:4]))),
					End:   int(int32(binary.LittleEndian.Uint32(row[4:8]))),
				},
				Area: geometry.Rect{
					X:      math.Float32frombits(binary.LittleEndian.Uint32(row[8:12])),
					Y:      math.Float32frombits(binary.LittleEndian.Uint32(row[12:16])),
					Width:  math.Float32frombits(binary.LittleEndian.Uint32(row[16:20])),
					Height: math.Float32frombits(binary.LittleEndian.Uint32(row[20:24])),
				},
				Depth:  int(int32(binary.LittleEndian.Uint32(row[24:28]))),
				Kind:   display.HitKind(row[28]),
				NodeID: identity.NodeID(binary.LittleEndian.Uint64(row[29:37])),
			}
		}
	}

	if n := int(r.u32()); n > 0 {
		if !r.need(n * 24) {
			return nil, r.err
		}
		box.CaretStops = make([]display.CaretStop, n)
		b := r.b[r.pos : r.pos+n*24]
		r.pos += n * 24
		for i := range box.CaretStops {
			row := b[i*24 : i*24+24]
			box.CaretStops[i] = display.CaretStop{
				Source: int(int32(binary.LittleEndian.Uint32(row[0:4]))),
				X:      math.Float32frombits(binary.LittleEndian.Uint32(row[4:8])),
				Top:    math.Float32frombits(binary.LittleEndian.Uint32(row[8:12])),
				Bottom: math.Float32frombits(binary.LittleEndian.Uint32(row[12:16])),
				NodeID: identity.NodeID(binary.LittleEndian.Uint64(row[16:24])),
			}
		}
	}

	if n := int(r.u32()); n > 0 {
		if !r.need(n * 14) {
			return nil, r.err
		}
		box.FontUsage.Faces = make([]display.FaceUse, n)
		for i := range box.FontUsage.Faces {
			box.FontUsage.Faces[i] = display.FaceUse{
				Source:   r.srcRange(),
				FaceID:   r.strIntern(&lastFontID),
				Fallback: r.bool(),
				Missing:  r.bool(),
			}
		}
	}

	if n := int(r.u32()); n > 0 {
		if !r.need(n * 16) {
			return nil, r.err
		}
		box.FontUsage.Missing = make([]display.MissingFallback, n)
		for i := range box.FontUsage.Missing {
			box.FontUsage.Missing[i].Source = r.srcRange()
			box.FontUsage.Missing[i].Text = r.str()
			if k := int(r.u32()); k > 0 {
				if !r.need(k * 4) {
					return nil, r.err
				}
				tried := make([]string, k)
				for j := range tried {
					tried[j] = r.str()
				}
				box.FontUsage.Missing[i].TriedFaces = tried
			}
		}
	}

	if r.err != nil {
		return nil, r.err
	}
	return box, nil
}
