package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	_ "image/png"
	"math"
	"sync"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/platform/graphics"
)

//go:embed assets/rhodes_bg.png
var rhodesLogoPNG []byte

const (
	breathPeriod       = 4800 * time.Millisecond
	breathTickInterval = 120 * time.Millisecond
	breathFrameSteps   = 12
	bgLogoTargetW      = 320
	bgLogoAlphaMin     = 0.09
	bgLogoAlphaMax     = 0.28
)

var (
	bgBaseOnce sync.Once
	bgBaseRGBA *image.NRGBA
)

// breathPhase returns a smooth 0..1 cosine breathing wave.
func breathPhase(now time.Time) float64 {
	ms := float64(now.UnixMilli() % breathPeriod.Milliseconds())
	return 0.5 - 0.5*math.Cos(2*math.Pi*ms/float64(breathPeriod.Milliseconds()))
}

// breathBorderColor gently pulses the outer card outline in crisp sky/cobalt blue.
func breathBorderColor(phase float64) graphics.Color {
	lerp := func(a, b byte) byte {
		return byte(math.Round(float64(a) + (float64(b)-float64(a))*phase))
	}
	return graphics.RGBA(lerp(196, 56), lerp(214, 134), lerp(240, 246), 255)
}

func loadBaseLogo() *image.NRGBA {
	bgBaseOnce.Do(func() {
		src, _, err := image.Decode(bytes.NewReader(rhodesLogoPNG))
		if err != nil {
			return
		}
		sb := src.Bounds()
		sw, sh := sb.Dx(), sb.Dy()
		if sw <= 0 || sh <= 0 {
			return
		}
		dw := bgLogoTargetW
		dh := int(math.Round(float64(sh) * float64(dw) / float64(sw)))
		if dh < 1 {
			dh = 1
		}
		dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
		// Bilinear downscale keeps fine diagonal text and hatch lines crisp.
		for y := 0; y < dh; y++ {
			sy := (float64(y)+0.5)*float64(sh)/float64(dh) - 0.5
			y0 := int(math.Floor(sy))
			fy := sy - float64(y0)
			if y0 < 0 {
				y0, fy = 0, 0
			}
			y1 := y0 + 1
			if y1 >= sh {
				y1 = sh - 1
			}
			for x := 0; x < dw; x++ {
				sx := (float64(x)+0.5)*float64(sw)/float64(dw) - 0.5
				x0 := int(math.Floor(sx))
				fx := sx - float64(x0)
				if x0 < 0 {
					x0, fx = 0, 0
				}
				x1 := x0 + 1
				if x1 >= sw {
					x1 = sw - 1
				}
				sampleAlpha := func(px, py int) float64 {
					_, _, _, a := src.At(sb.Min.X+px, sb.Min.Y+py).RGBA()
					return float64(a) / 65535.0
				}
				a00 := sampleAlpha(x0, y0)
				a10 := sampleAlpha(x1, y0)
				a01 := sampleAlpha(x0, y1)
				a11 := sampleAlpha(x1, y1)
				a := (a00*(1-fx)+a10*fx)*(1-fy) + (a01*(1-fx)+a11*fx)*fy
				if a < 0 {
					a = 0
				} else if a > 1 {
					a = 1
				}
				// Tint the white emblem into luminous Rhodes cobalt blue.
				dst.SetNRGBA(x, y, color.NRGBA{
					R: 38,
					G: 118,
					B: 232,
					A: byte(math.Round(a * 255)),
				})
			}
		}
		bgBaseRGBA = dst
	})
	return bgBaseRGBA
}

// tintedLogoFrame scales the base logo's alpha into a pre-baked frame so
// Paint can animate breathing with zero per-frame pixel work.
func tintedLogoFrame(base *image.NRGBA, opacity float64) *image.NRGBA {
	b := base.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	copy(out.Pix, base.Pix)
	for i := 3; i < len(out.Pix); i += 4 {
		if out.Pix[i] == 0 {
			continue
		}
		a := math.Round(float64(out.Pix[i]) * opacity)
		if a > 255 {
			a = 255
		}
		out.Pix[i] = byte(a)
	}
	return out
}

type bgLogoRenderer struct {
	init   bool
	frames []graphics.Image
	aspect float32
}

func (r *bgLogoRenderer) ensure(p gui.Painter) {
	if r.init {
		return
	}
	r.init = true
	base := loadBaseLogo()
	if base == nil {
		return
	}
	b := base.Bounds()
	r.aspect = float32(b.Dy()) / float32(b.Dx())
	r.frames = make([]graphics.Image, 0, breathFrameSteps)
	for i := 0; i < breathFrameSteps; i++ {
		t := float64(i) / float64(breathFrameSteps-1)
		alpha := bgLogoAlphaMin + (bgLogoAlphaMax-bgLogoAlphaMin)*t
		img, err := p.NewImage(tintedLogoFrame(base, alpha))
		if err != nil {
			continue
		}
		r.frames = append(r.frames, img)
	}
}

func (r *bgLogoRenderer) paint(p gui.Painter, phase float64) {
	r.ensure(p)

	// Soft ice-blue ambient breathing halo behind the blue emblem on white.
	cx, cy := winW/2, float32(292)
	outerA := byte(math.Round(10 + 22*phase))
	innerA := byte(math.Round(14 + 30*phase))
	p.FillEllipse(geometry.Point{X: cx, Y: cy}, 166, 156, graphics.RGBA(86, 158, 250, outerA))
	p.FillEllipse(geometry.Point{X: cx, Y: cy}, 106, 100, graphics.RGBA(46, 128, 246, innerA))

	if len(r.frames) == 0 {
		return
	}
	idx := int(math.Round(phase * float64(len(r.frames)-1)))
	if idx < 0 {
		idx = 0
	} else if idx >= len(r.frames) {
		idx = len(r.frames) - 1
	}

	drawW := float32(316)
	drawH := drawW * r.aspect
	x := (winW - drawW) / 2
	y := float32(118) + (356-drawH)/2
	p.DrawImage(geometry.Rect(x, y, drawW, drawH), r.frames[idx])
}
