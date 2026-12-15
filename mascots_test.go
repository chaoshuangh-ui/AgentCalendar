package main

import (
	"math"
	"testing"
	"time"

	"github.com/golang-gui/goui/core/geometry"
)

func TestPickMostRecentAgent(t *testing.T) {
	t0 := time.Date(2026, 12, 15, 18, 0, 0, 0, time.Local)
	if got := pickMostRecentAgent(t0.Add(time.Minute), t0, t0); got != agentCodex {
		t.Errorf("got %q, want %q", got, agentCodex)
	}
	if got := pickMostRecentAgent(t0, t0.Add(time.Minute), t0); got != agentAnti {
		t.Errorf("got %q, want %q", got, agentAnti)
	}
	if got := pickMostRecentAgent(t0, t0, t0.Add(time.Minute)); got != agentTeamo {
		t.Errorf("got %q, want %q", got, agentTeamo)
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
				Buckets: []AntiBucket{{Remaining: 0.90}, {Remaining: 0.35}},
			}},
		},
	}

	c := summarizeAgentQuota(agentCodex, d)
	if !c.Available || c.ValueText != "80%" || math.Abs(c.Remaining-0.80) > 1e-6 {
		t.Errorf("codex summary = %+v, want 80%% / 0.80", c)
	}

	a := summarizeAgentQuota(agentAnti, d)
	if !a.Available || a.ValueText != "35%" || math.Abs(a.Remaining-0.35) > 1e-6 {
		t.Errorf("anti summary = %+v, want 35%% / 0.35", a)
	}

	tm := summarizeAgentQuota(agentTeamo, d)
	if !tm.Available || tm.ValueText != "$12.3" {
		t.Errorf("teamo summary = %+v, want $12.3", tm)
	}
}

func TestMascotMoodThresholds(t *testing.T) {
	if mascotMoodForRemaining(0.80) != moodHappy {
		t.Errorf("0.80 should be moodHappy")
	}
	if mascotMoodForRemaining(0.35) != moodCalm {
		t.Errorf("0.35 should be moodCalm")
	}
	if mascotMoodForRemaining(0.10) != moodLow {
		t.Errorf("0.10 should be moodLow")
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
