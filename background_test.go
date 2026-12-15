package main

import (
	"math"
	"testing"
	"time"
)

func TestEmbeddedRhodesLogoLoads(t *testing.T) {
	base := loadBaseLogo()
	if base == nil {
		t.Fatal("loadBaseLogo returned nil")
	}
	b := base.Bounds()
	if b.Dx() != bgLogoTargetW || b.Dy() <= 0 {
		t.Fatalf("unexpected logo size: %dx%d", b.Dx(), b.Dy())
	}
	nonZero := 0
	for i := 3; i < len(base.Pix); i += 4 {
		if base.Pix[i] > 0 {
			nonZero++
		}
	}
	if nonZero == 0 {
		t.Fatal("decoded logo has no opaque pixels")
	}

	dim := tintedLogoFrame(base, bgLogoAlphaMin)
	bright := tintedLogoFrame(base, bgLogoAlphaMax)
	var dimSum, brightSum int64
	for i := 3; i < len(dim.Pix); i += 4 {
		dimSum += int64(dim.Pix[i])
		brightSum += int64(bright.Pix[i])
	}
	if brightSum <= dimSum {
		t.Errorf("bright breathing frame (%d) should exceed dim frame (%d)", brightSum, dimSum)
	}
}

func TestBreathPhaseRange(t *testing.T) {
	base := time.UnixMilli(0)
	if got := breathPhase(base); math.Abs(got-0) > 1e-6 {
		t.Errorf("phase at t=0 = %v, want 0", got)
	}
	if got := breathPhase(base.Add(breathPeriod / 2)); math.Abs(got-1) > 1e-6 {
		t.Errorf("phase at t=T/2 = %v, want 1", got)
	}
	if got := breathPhase(base.Add(breathPeriod)); math.Abs(got-0) > 1e-6 {
		t.Errorf("phase at t=T = %v, want 0", got)
	}
}
