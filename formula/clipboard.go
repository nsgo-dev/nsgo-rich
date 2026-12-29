package formula

import (
	"context"

	"github.com/caelyreth/untie"
	"github.com/caelyreth/untie/mathml"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	// MIMETeX is the media type of a TeX formula's source on the clipboard.
	MIMETeX = "text/x-tex"
	// MIMETypst is the media type of a Typst formula's source on the clipboard.
	MIMETypst = "text/x-typst"
	// MIMEMathML is the media type of Presentation MathML on the clipboard.
	MIMEMathML = "application/mathml+xml"
)

func untieDialectMode(dialect Dialect, display bool) (untie.Dialect, untie.Mode) {
	d, mode := untie.TeX, untie.Inline
	if dialect == Typst {
		d = untie.Typst
	}
	if display {
		mode = untie.Display
	}
	return d, mode
}

func dialectMIME(dialect Dialect) string {
	if dialect == Typst {
		return MIMETypst
	}
	return MIMETeX
}

func mathMLBytesFromExpr(expr *untie.Expr, display bool) ([]byte, error) {
	mode := untie.Inline
	if display {
		mode = untie.Display
	}
	root, err := expr.RootSnapshot()
	if err != nil {
		return nil, err
	}
	return mathml.Marshal(context.Background(), root, mode, mathml.Options{})
}

func mathMLBytes(source string, dialect Dialect, display bool) ([]byte, error) {
	d, mode := untieDialectMode(dialect, display)
	expr := untie.Parse(source, d, mode, untie.ParseOptions{})
	return mathMLBytesFromExpr(expr, display)
}

// MathML returns deterministic Presentation MathML for source in dialect and
// display mode, produced through Untie's canonical IR and mathml.Marshal.
func MathML(source string, dialect Dialect, display bool) (string, error) {
	data, err := mathMLBytes(source, dialect, display)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func clipboardItemFromExpr(expr *untie.Expr, source string, dialect Dialect, display bool) core.ClipboardItem {
	srcBytes := []byte(source)
	reps := make([]core.ClipboardRepresentation, 0, 3)
	reps = append(reps, core.ClipboardRepresentation{Type: "text/plain", Data: srcBytes})
	if ml, err := mathMLBytesFromExpr(expr, display); err == nil && len(ml) > 0 {
		reps = append(reps, core.ClipboardRepresentation{Type: MIMEMathML, Data: ml})
	}
	reps = append(reps, core.ClipboardRepresentation{Type: dialectMIME(dialect), Data: srcBytes})
	return core.ClipboardItem{Representations: reps}
}

// ClipboardItem builds one clipboard item carrying source as plain text,
// Presentation MathML (application/mathml+xml) when serialization succeeds,
// and the formula's dialect source (text/x-tex for TeX, text/x-typst for Typst).
func ClipboardItem(source string, dialect Dialect, display bool) core.ClipboardItem {
	d, mode := untieDialectMode(dialect, display)
	return clipboardItemFromExpr(untie.Parse(source, d, mode, untie.ParseOptions{}), source, dialect, display)
}

// Copy puts a formula on the system clipboard with its plain text, Presentation
// MathML (application/mathml+xml) and dialect source (text/x-tex or text/x-typst)
// through WriteClipboardItems, falling back to plain text via SetClipboard on
// platforms without representation access.
func Copy(cx *core.Scope, source string, dialect Dialect, display bool) {
	item := ClipboardItem(source, dialect, display)
	cx.WriteClipboardItems([]core.ClipboardItem{item}, func(err error) {
		if err != nil {
			cx.SetClipboard(source)
		}
	})
}
