package main

import (
	"testing"
	"time"

	"github.com/golang-gui/goui/core/geometry"
)

func TestLabPlaygroundStepAndPoke(t *testing.T) {
	t0 := time.Date(2026, 12, 17, 14, 20, 0, 0, time.Local)
	var lp labPlayground
	lp.ensureInit(t0)

	// Step several ticks and verify all three pets remain strictly within bounds.
	for i := 1; i <= 40; i++ {
		lp.step(t0.Add(time.Duration(i*200) * time.Millisecond))
		for idx, pet := range lp.pets {
			if pet.X < 0.08 || pet.X > 0.92 {
				t.Fatalf("pet %d X=%.3f out of stage bounds [0.08, 0.92]", idx, pet.X)
			}
		}
	}

	// Poking a pet should trigger a hop and a heart bubble.
	tPoke := t0.Add(10 * time.Second)
	lp.poke(1, tPoke)
	if lp.pets[1].Action != labActHop || lp.pets[1].Bubble != "♡" {
		t.Errorf("poked pet = (%v, %q), want (labActHop, ♡)", lp.pets[1].Action, lp.pets[1].Bubble)
	}
}

func TestLabHitTest(t *testing.T) {
	m := &appModel{labMode: true}
	m.labPlay.ensureInit(time.Now())
	w := &calendarWidget{model: m, scaleK: 1}
	m.widget = w

	if got := m.hitTest(geometry.Point{X: labWakeX + 30, Y: labWakeY + 12}, false); got != hitLabMode {
		t.Errorf("wake button hit = %d, want %d", got, hitLabMode)
	}
	cx, cy := labPetExpandedPos(m.labPlay.pets[0])
	if got := m.hitTest(geometry.Point{X: cx, Y: cy}, false); got != hitLabPetMin {
		t.Errorf("pet 0 hit = %d, want %d", got, hitLabPetMin)
	}

	m.mini = true
	if got := m.hitTest(geometry.Point{X: miniLabExitX, Y: miniLabExitY}, false); got != hitLabMode {
		t.Errorf("mini lab exit hit = %d, want %d", got, hitLabMode)
	}

	m.mini = false
	if got := m.hitTest(geometry.Point{X: labResetX + 20, Y: labResetY + 12}, false); got != hitLabReset {
		t.Errorf("reset button hit = %d, want %d", got, hitLabReset)
	}
}

func TestLabContinuousElapsedAndReset(t *testing.T) {
	t0 := time.Date(2026, 12, 19, 13, 30, 0, 0, time.Local)
	ld := labData{}

	// First session: run 10 minutes then exit.
	ld.Active = true
	ld.StartedAt = t0.Unix()
	if got := labElapsedFromData(ld, t0.Add(10*time.Minute)); got != 10*time.Minute {
		t.Fatalf("after 10m running = %v, want 10m", got)
	}

	// Simulate pausing after 10 minutes and waiting 30 minutes idle.
	ld.ElapsedSec += int64((10 * time.Minute).Seconds())
	ld.Active = false
	ld.StartedAt = 0
	if got := labElapsedFromData(ld, t0.Add(40*time.Minute)); got != 10*time.Minute {
		t.Fatalf("while paused = %v, want 10m", got)
	}

	// Second session resumes from 10m and runs another 25m (including simulated PC sleep).
	ld.Active = true
	ld.StartedAt = t0.Add(40 * time.Minute).Unix()
	if got := labElapsedFromData(ld, t0.Add(65*time.Minute)); got != 35*time.Minute {
		t.Fatalf("after resumed 25m = %v, want 35m", got)
	}
}
