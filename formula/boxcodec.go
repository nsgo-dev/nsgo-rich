package formula

import (
	"github.com/caelyreth/untie"
	"github.com/caelyreth/untie/display"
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

// boxWire carries the Untie display.Box fields needed across the browser Web
// Worker boundary without reflection-heavy custom binary codecs.
type boxWire struct {
	Width      float32                `json:"w"`
	Ascent     float32                `json:"a"`
	Descent    float32                `json:"d"`
	Italic     float32                `json:"i"`
	AxisHeight float32                `json:"ax"`
	Overflow   float32                `json:"ov"`
	Items      []display.Item         `json:"it"`
	Paths      []display.PathTemplate `json:"p"`
	Hits       []display.Hit          `json:"h"`
	CaretStops []display.CaretStop    `json:"c"`
	FontUsage  display.FontUsage      `json:"fu"`
}

func encodeBox(box *untie.Box) []byte {
	if box == nil {
		return nil
	}
	w := boxWire{
		Width:      box.Width,
		Ascent:     box.Ascent,
		Descent:    box.Descent,
		Italic:     box.Italic,
		AxisHeight: box.AxisHeight,
		Overflow:   box.Overflow,
		Items:      box.Items,
		Paths:      box.Paths,
		Hits:       box.Hits,
		CaretStops: box.CaretStops,
		FontUsage:  box.FontUsage,
	}
	segCount := 0
	for i := range box.Paths {
		segCount += len(box.Paths[i].Segments)
	}
	capHint := 256 + len(box.Items)*220 + len(box.Paths)*96 + segCount*140 + len(box.Hits)*140 + len(box.CaretStops)*96
	b, err := json.Append(make([]byte, 0, capHint), &w, 0)
	if err != nil {
		return nil
	}
	return b
}

func decodeBox(data []byte) (*untie.Box, error) {
	if len(data) == 0 {
		return nil, nil
	}
	var w boxWire
	if err := json.Unmarshal(data, &w); err != nil {
		return nil, err
	}
	return &untie.Box{
		Width:      w.Width,
		Ascent:     w.Ascent,
		Descent:    w.Descent,
		Italic:     w.Italic,
		AxisHeight: w.AxisHeight,
		Overflow:   w.Overflow,
		Items:      w.Items,
		Paths:      w.Paths,
		Hits:       w.Hits,
		CaretStops: w.CaretStops,
		FontUsage:  w.FontUsage,
	}, nil
}
