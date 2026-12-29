//go:build darwin

package formula

import (
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"testing"

	"github.com/caelyreth/untie/display"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Replay the actual formula rules through the native canvas player, which nsgotest.Render plays on macOS. At a
// column inside a rule, its minor edges must leave no antialiased rows.
func TestFormulaRuleNativePixels(t *testing.T) {
	blurredControls := 0
	for _, source := range []string{`\frac{123}{456}`, `\sqrt{x+1}`} {
		l := Default().parsed(layoutKey{source: source}, true)
		for _, fontSize := range []float32{11, 13, 17, 23.8} {
			for _, ratio := range []float32{1, 1.5, 2, 3} {
				t.Run(fmt.Sprintf("%s/%gpt/%gx", source, fontSize, ratio), func(t *testing.T) {
					for _, run := range l.runs {
						if !run.isRule {
							continue
						}
						var control *image.RGBA
						for _, snap := range []bool{false, true} {
							d := core.NewDrawing(nil)
							d.SetFillColor(core.RGB(0x000000)).Translate(4, 4).Scale(fontSize, fontSize)
							grid := display.PixelGrid{}
							if snap {
								grid = display.PixelGrid{Scale: fontSize, PixelRatio: ratio}
							}
							run.draw(d, grid)
							img := ruleBitmap(t, d, ratio)
							if !snap {
								control = img
							}
							if snap && run.rect.Height*fontSize*ratio > 3 {
								if !slices.Equal(img.Pix, control.Pix) {
									t.Error("a thick rule changed pixels")
								}
								continue
							}
							x := int((4 + (run.rect.X+run.rect.Width/2)*fontSize) * ratio)
							black, partial := 0, 0
							for y := range img.Bounds().Dy() {
								v := img.RGBAAt(x, y).R
								if v < 2 {
									black++
								} else if v < 253 {
									partial++
								}
							}
							if snap {
								want := max(1, int(math.Round(float64(run.rect.Height*fontSize*ratio))))
								if black != want || partial != 0 {
									t.Errorf("snapped rule: %d black and %d partial rows, want %d black and no partial rows", black, partial, want)
								}
							} else if partial > 0 {
								blurredControls++
							}
						}
					}
				})
			}
		}
	}
	if blurredControls == 0 {
		t.Fatal("unsnapped controls did not reproduce blurred rule edges")
	}
	t.Logf("unsnapped controls had partial rows in %d cases; snapped rules had none", blurredControls)
}

// ruleBitmap plays d on white through nsgotest.Render, the same Core Graphics
// player as AppKit, into an independent bitmap at the requested density; it
// does not resample through the display.
func ruleBitmap(t *testing.T, d *core.Drawing, ratio float32) *image.RGBA {
	t.Helper()
	const size = 128
	page := core.NewDrawing(nil)
	page.SetFillColor(core.RGB(0xffffff)).FillRect(0, 0, size, size)
	page.Ops = append(page.Ops, d.Ops...)
	img, err := nsgotest.Render(page, core.Size{Width: size, Height: size}, float64(ratio))
	if errors.Is(err, nsgotest.ErrNoPlayer) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	return img
}
