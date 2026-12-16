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

func TestPerAgentIndependentRunningState(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 41, 0, 0, time.Local)
	act := agentActivity{
		Latest: agentAnti,
		At: map[string]time.Time{
			agentCodex: now.Add(-1 * time.Minute),
			agentAnti:  now.Add(-10 * time.Second),
			agentTeamo: now.Add(-15 * time.Hour),
		},
	}
	if !act.isRunning(agentCodex, now) {
		t.Errorf("Codex active 1m ago should be running")
	}
	if !act.isRunning(agentAnti, now) {
		t.Errorf("Antigravity active 10s ago should be running")
	}
	if act.isRunning(agentTeamo, now) {
		t.Errorf("TeamoRouter active 15h ago should not be running")
	}
	// When TeamoRouter gets a fresh write, it immediately becomes running.
	act.At[agentTeamo] = now.Add(-5 * time.Second)
	if !act.isRunning(agentTeamo, now) {
		t.Errorf("TeamoRouter active 5s ago should be running")
	}
}

func TestLiveDetectAgentActivity(t *testing.T) {
	now := time.Now()
	act := detectAgentActivity(now)
	t.Logf("Latest=%s | Codex=%v (run=%v) | Anti=%v (run=%v) | Teamo=%v (run=%v)",
		act.Latest,
		act.At[agentCodex].Format("2006-01-02 15:04:05"), act.isRunning(agentCodex, now),
		act.At[agentAnti].Format("2006-01-02 15:04:05"), act.isRunning(agentAnti, now),
		act.At[agentTeamo].Format("2006-01-02 15:04:05"), act.isRunning(agentTeamo, now),
	)
}

func TestClassifyWeather(t *testing.T) {
	cases := []struct {
		wt   weatherData
		want weatherKind
	}{
		{weatherData{Available: false, Code: 71}, weatherNone},
		{weatherData{Available: true, Code: 0}, weatherClear},
		{weatherData{Available: true, Code: 2}, weatherCloudy},
		{weatherData{Available: true, Code: 45}, weatherFog},
		{weatherData{Available: true, Code: 61}, weatherRain},
		{weatherData{Available: true, Code: 73}, weatherSnow},
		{weatherData{Available: true, Code: 85}, weatherSnow},
		{weatherData{Available: true, Code: 95}, weatherStorm},
	}
	for _, tc := range cases {
		if got := classifyWeather(tc.wt); got != tc.want {
			t.Errorf("classifyWeather(%+v) = %v, want %v", tc.wt, got, tc.want)
		}
	}
}
