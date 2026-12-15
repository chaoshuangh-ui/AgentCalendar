package main

import (
	"math"
	"testing"
	"time"

	"github.com/golang-gui/goui/core/geometry"
)

func TestPickMostRecentAgent(t *testing.T) {
	t0 := time.Date(2026, 12, 15, 18, 0, 0, 0, time.Local)
	if got, at := pickMostRecentAgent(t0.Add(time.Minute), t0, t0); got != agentCodex || !at.Equal(t0.Add(time.Minute)) {
		t.Errorf("got (%q, %v), want %q", got, at, agentCodex)
	}
	if got, at := pickMostRecentAgent(t0, t0.Add(time.Minute), t0); got != agentAnti || !at.Equal(t0.Add(time.Minute)) {
		t.Errorf("got (%q, %v), want %q", got, at, agentAnti)
	}
	if got, at := pickMostRecentAgent(t0, t0, t0.Add(time.Minute)); got != agentTeamo || !at.Equal(t0.Add(time.Minute)) {
		t.Errorf("got (%q, %v), want %q", got, at, agentTeamo)
	}
}

func TestSummarizeAgentQuota(t *testing.T) {
	d := &AppData{
		Balance: "$12.3456",
		Codex: &CodexUsage{
			Available: true,
			Primary:   &CodexWindow{UsedPercent: 11},
			Secondary: &CodexWindow{UsedPercent: 20},
		},
		Anti: &AntiQuota{
			Available: true,
			Groups: []AntiGroup{{
				Buckets: []AntiBucket{{Remaining: 0.90}, {Remaining: 0.8049}},
			}},
		},
	}

	c := summarizeAgentQuota(agentCodex, d)
	if !c.Available || c.ValueText != "80.0%" || math.Abs(c.Remaining-0.80) > 1e-6 {
		t.Errorf("codex summary = %+v, want 80.0%% / 0.80", c)
	}

	a := summarizeAgentQuota(agentAnti, d)
	if !a.Available || a.ValueText != "80.5%" || math.Abs(a.Remaining-0.8049) > 1e-6 {
		t.Errorf("anti summary = %+v, want 80.5%% / 0.8049", a)
	}

	tm := summarizeAgentQuota(agentTeamo, d)
	if !tm.Available || tm.ValueText != "$12.35" {
		t.Errorf("teamo summary = %+v, want $12.35", tm)
	}
}

func TestMascotRunStepCycles(t *testing.T) {
	base := time.UnixMilli(0)
	for i := 0; i < 4; i++ {
		if got := mascotRunStep(base.Add(time.Duration(i*mascotRunStepMs) * time.Millisecond)); got != i {
			t.Errorf("step %d = %d, want %d", i, got, i)
		}
	}
}

func TestMiniAgentHitTest(t *testing.T) {
	m := &appModel{mini: true}
	w := &calendarWidget{model: m, scaleK: 1}
	m.widget = w
	if got := m.hitTest(geometry.Point{X: miniAgentX + 20, Y: miniAgentY + 16}, false); got != hitMiniAgent {
		t.Errorf("mini agent pill hit = %d, want %d", got, hitMiniAgent)
	}
}
