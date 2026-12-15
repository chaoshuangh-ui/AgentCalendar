package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/platform/graphics"
)

const (
	agentCodex = "Codex"
	agentAnti  = "Antigravity"
	agentTeamo = "TeamoRouter"

	antiConversationsRoot = `C:\Users\32517\.gemini\antigravity\conversations`
	activeDetectCacheTTL  = 5 * time.Second
	activeRunningWindow   = 15 * time.Minute
	mascotRunStepMs       = 150 // ~6.7 steps/s smooth chibi run cycle
)

var agentCycleOrder = []string{"", agentCodex, agentAnti, agentTeamo}

// ---- active agent auto-detection (cached every 5s) ----

var (
	activeAgentMu        sync.Mutex
	activeAgentCache     string
	activeAgentCacheTime time.Time
	activeAgentCheckedAt time.Time
)

func latestModTimeInDir(dir string) time.Time {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return time.Time{}
	}
	var best time.Time
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.ModTime().After(best) {
			best = info.ModTime()
		}
	}
	return best
}

func latestFileModTime(paths ...string) time.Time {
	var best time.Time
	for _, p := range paths {
		if info, err := os.Stat(p); err == nil && info.ModTime().After(best) {
			best = info.ModTime()
		}
	}
	return best
}

func pickMostRecentAgent(codexAt, antiAt, teamoAt time.Time) (string, time.Time) {
	best := agentAnti
	bestAt := antiAt
	if codexAt.After(bestAt) {
		best, bestAt = agentCodex, codexAt
	}
	if teamoAt.After(bestAt) {
		best, bestAt = agentTeamo, teamoAt
	}
	return best, bestAt
}

// detectActiveAgentState inspects the latest local write timestamps of Codex,
// Antigravity, and TeamoRouter (cached for 5 seconds) and returns the most
// recently active agent along with its latest activity timestamp.
func detectActiveAgentState(now time.Time) (string, time.Time) {
	activeAgentMu.Lock()
	if activeAgentCache != "" && now.Sub(activeAgentCheckedAt) < activeDetectCacheTTL {
		a, at := activeAgentCache, activeAgentCacheTime
		activeAgentMu.Unlock()
		return a, at
	}
	activeAgentMu.Unlock()

	todayDir := filepath.Join(codexSessionsRoot,
		fmt.Sprintf("%04d", now.Year()),
		fmt.Sprintf("%02d", int(now.Month())),
		fmt.Sprintf("%02d", now.Day()),
	)
	codexAt := latestModTimeInDir(todayDir)
	if codexAt.IsZero() {
		codexAt = latestFileModTime(codexSessionsRoot)
	}

	antiAt := latestFileModTime(antiUsageCache)
	if t := latestModTimeInDir(antiConversationsRoot); t.After(antiAt) {
		antiAt = t
	}
	if t := latestModTimeInDir(antiTelemetryRoot); t.After(antiAt) {
		antiAt = t
	}

	teamoAt := latestFileModTime(dbPath, dbPath+"-wal")

	picked, pickedAt := pickMostRecentAgent(codexAt, antiAt, teamoAt)
	activeAgentMu.Lock()
	activeAgentCache = picked
	activeAgentCacheTime = pickedAt
	activeAgentCheckedAt = now
	activeAgentMu.Unlock()
	return picked, pickedAt
}

// ---- concrete remaining quota summary for one agent ----

type agentQuotaSummary struct {
	Agent     string
	Remaining float64 // 0..1
	ValueText string  // e.g. "80.0%", "80.5%", "$12.35"
	Available bool
}

func formatPrecisePct(rem float64) string {
	pct := clamp01(rem) * 100.0
	if pct >= 99.95 {
		return "100%"
	}
	return fmt.Sprintf("%.1f%%", pct)
}

func summarizeAgentQuota(agent string, d *AppData) agentQuotaSummary {
	out := agentQuotaSummary{Agent: agent, Remaining: 1, ValueText: "--"}
	if d == nil {
		return out
	}
	switch agent {
	case agentCodex:
		c := d.Codex
		if c == nil || !c.Available || c.Error != "" {
			return out
		}
		used := 0.0
		if c.Primary != nil && c.Primary.UsedPercent > used {
			used = c.Primary.UsedPercent
		}
		if c.Secondary != nil && c.Secondary.UsedPercent > used {
			used = c.Secondary.UsedPercent
		}
		rem := clamp01(1 - used/100.0)
		out.Remaining = rem
		out.ValueText = formatPrecisePct(rem)
		out.Available = true
	case agentAnti:
		a := d.Anti
		if a == nil || !a.Available || a.Error != "" {
			return out
		}
		minRem := 1.0
		found := false
		for _, g := range a.Groups {
			for _, b := range g.Buckets {
				if !found || b.Remaining < minRem {
					minRem = b.Remaining
					found = true
				}
			}
		}
		if !found {
			return out
		}
		rem := clamp01(minRem)
		out.Remaining = rem
		out.ValueText = formatPrecisePct(rem)
		out.Available = true
	case agentTeamo:
		bal := strings.TrimSpace(d.Balance)
		if bal == "" || bal == "N/A" {
			return out
		}
		clean := strings.TrimPrefix(strings.ReplaceAll(bal, ",", ""), "$")
		v, err := strconv.ParseFloat(clean, 64)
		if err != nil {
			out.ValueText = bal
			out.Available = true
			return out
		}
		out.Remaining = clamp01(v / quotaMoneyHigh)
		if v >= 100 {
			out.ValueText = fmt.Sprintf("$%.1f", v)
		} else {
			out.ValueText = fmt.Sprintf("$%.2f", v)
		}
		out.Available = true
	}
	return out
}

func agentAccentColor(agent string) graphics.Color {
	switch agent {
	case agentCodex:
		return graphics.RGB(42, 186, 178)
	case agentAnti:
		return graphics.RGB(68, 146, 255)
	default:
		return graphics.RGB(146, 128, 248)
	}
}

// mascotRunStep returns a 0..3 frame index for the chibi running cycle.
func mascotRunStep(now time.Time) int {
	return int((now.UnixMilli() / mascotRunStepMs) % 4)
}

// ---- vector cartoon AI mascots (standing or running) ----

// paintAgentMascot draws one of the three cute vector AI mascots centered at
// (cx, cy) with bounding size sz. When running is true, the mascot animates a
// bouncy chibi run cycle with swinging legs and trailing speed puffs.
func paintAgentMascot(p gui.Painter, agent string, cx, cy, sz float32, running bool, runStep int) {
	bobY := float32(0)
	if running {
		// Vertical bounce on stride frames.
		bob := [4]float32{-1.2, 0.3, -1.2, 0.5}
		bobY = bob[runStep&3] * (sz / 24.0)
	}
	headCY := cy - sz*0.10 + bobY
	bodyCol := agentAccentColor(agent)

	// Draw animated running legs (or calm standing feet) beneath the head.
	paintMascotLegs(p, cx, headCY+sz*0.24, sz, bodyCol, running, runStep)

	switch agent {
	case agentCodex:
		paintCodexHead(p, cx, headCY, sz)
	case agentAnti:
		paintAntiHead(p, cx, headCY, sz)
	default:
		paintTeamoHead(p, cx, headCY, sz)
	}
}

func paintMascotLegs(p gui.Painter, cx, hipY, sz float32, legCol graphics.Color, running bool, runStep int) {
	sw := sz * 0.11
	if sw < 1.3 {
		sw = 1.3
	}
	legLen := sz * 0.24
	if !running {
		// Standing calmly still.
		p.DrawLine(geometry.Point{X: cx - sz*0.11, Y: hipY}, geometry.Point{X: cx - sz*0.11, Y: hipY + legLen}, sw, legCol)
		p.DrawLine(geometry.Point{X: cx + sz*0.11, Y: hipY}, geometry.Point{X: cx + sz*0.11, Y: hipY + legLen}, sw, legCol)
		return
	}

	// 4-frame stride cycle: legs scissor forward/back while running right.
	angles := [4][2]float64{
		{-0.65, 0.55},
		{-0.15, 0.15},
		{0.55, -0.65},
		{0.15, -0.15},
	}
	a := angles[runStep&3]
	for i, ang := range a {
		ox := cx - sz*0.06
		if i == 1 {
			ox = cx + sz*0.06
		}
		fx := ox + legLen*float32(math.Sin(ang))
		fy := hipY + legLen*float32(math.Cos(ang))
		p.DrawLine(geometry.Point{X: ox, Y: hipY}, geometry.Point{X: fx, Y: fy}, sw, legCol)
	}

	// Tiny trailing speed puffs behind the running feet.
	puffCol := graphics.RGBA(255, 206, 112, 165)
	px1 := cx - sz*0.42 - float32(runStep%2)*sz*0.06
	py1 := hipY + legLen*0.65
	p.FillEllipse(geometry.Point{X: px1, Y: py1}, sz*0.055, sz*0.04, puffCol)
	p.FillEllipse(geometry.Point{X: px1 - sz*0.11, Y: py1 - sz*0.05}, sz*0.035, sz*0.03, graphics.RGBA(255, 206, 112, 105))
}

func paintBrightEyes(p gui.Painter, cx, eyeY, sz float32, eyeCol graphics.Color) {
	ex := sz * 0.14
	er := sz * 0.068
	if er < 1.0 {
		er = 1.0
	}
	p.FillEllipse(geometry.Point{X: cx - ex, Y: eyeY}, er, er, eyeCol)
	p.FillEllipse(geometry.Point{X: cx + ex, Y: eyeY}, er, er, eyeCol)
}

// Codex: cute teal-mint terminal robot with glowing amber antenna & dark visor.
func paintCodexHead(p gui.Painter, cx, cy, sz float32) {
	bodyCol := graphics.RGB(44, 192, 184)
	earCol := graphics.RGB(30, 146, 142)
	visorCol := graphics.RGB(18, 26, 34)
	eyeCol := graphics.RGB(156, 255, 244)
	gold := graphics.RGB(255, 202, 92)

	antY := cy - sz*0.36
	p.DrawLine(geometry.Point{X: cx, Y: cy - sz*0.20}, geometry.Point{X: cx, Y: antY}, sz*0.07, bodyCol)
	p.FillEllipse(geometry.Point{X: cx, Y: antY}, sz*0.08, sz*0.08, gold)

	headW, headH := sz*0.64, sz*0.48
	headY := cy - headH*0.46
	p.FillRoundRect(geometry.Rect(cx-headW/2-sz*0.07, headY+headH*0.25, sz*0.09, headH*0.46), sz*0.04, earCol)
	p.FillRoundRect(geometry.Rect(cx+headW/2-sz*0.02, headY+headH*0.25, sz*0.09, headH*0.46), sz*0.04, earCol)

	p.FillRoundRect(geometry.Rect(cx-headW/2, headY, headW, headH), sz*0.16, bodyCol)
	p.FillRoundRect(geometry.Rect(cx-headW*0.38, headY+headH*0.18, headW*0.76, headH*0.62), sz*0.11, visorCol)

	paintBrightEyes(p, cx, headY+headH*0.49, sz, eyeCol)
}

// Antigravity: cute cosmic-blue floating astro spirit with golden halo ring.
func paintAntiHead(p gui.Painter, cx, cy, sz float32) {
	bodyCol := graphics.RGB(72, 150, 255)
	visorCol := graphics.RGB(16, 22, 40)
	eyeCol := graphics.RGB(238, 246, 255)
	gold := graphics.RGB(255, 206, 98)

	haloY := cy - sz*0.33
	p.DrawEllipse(geometry.Point{X: cx, Y: haloY}, sz*0.23, sz*0.07, sz*0.065, gold)

	headR := sz * 0.29
	p.FillEllipse(geometry.Point{X: cx, Y: cy}, headR, headR*0.92, bodyCol)
	p.FillRoundRect(geometry.Rect(cx-headR*0.76, cy-headR*0.50, headR*1.52, headR*0.98), headR*0.44, visorCol)
	p.FillEllipse(geometry.Point{X: cx - headR*0.44, Y: cy - headR*0.26}, sz*0.036, sz*0.036, graphics.RGBA(255, 255, 255, 195))

	paintBrightEyes(p, cx, cy+sz*0.01, sz, eyeCol)
}

// TeamoRouter: cute indigo-violet cyber cat mascot with pointed ears & whiskers.
func paintTeamoHead(p gui.Painter, cx, cy, sz float32) {
	bodyCol := graphics.RGB(148, 130, 248)
	earInner := graphics.RGB(248, 184, 156)
	eyeCol := graphics.RGB(252, 248, 255)
	gold := graphics.RGB(255, 202, 92)

	rx, ry := sz*0.30, sz*0.25

	leftEar := graphics.MoveTo(cx-rx*0.82, cy-ry*0.30).
		LineTo(cx-rx*0.66, cy-ry*1.42).
		LineTo(cx-rx*0.14, cy-ry*0.74).Close()
	rightEar := graphics.MoveTo(cx+rx*0.82, cy-ry*0.30).
		LineTo(cx+rx*0.66, cy-ry*1.42).
		LineTo(cx+rx*0.14, cy-ry*0.74).Close()
	p.FillPath(leftEar, bodyCol)
	p.FillPath(rightEar, bodyCol)

	leftIn := graphics.MoveTo(cx-rx*0.68, cy-ry*0.48).
		LineTo(cx-rx*0.58, cy-ry*1.16).
		LineTo(cx-rx*0.26, cy-ry*0.74).Close()
	rightIn := graphics.MoveTo(cx+rx*0.68, cy-ry*0.48).
		LineTo(cx+rx*0.58, cy-ry*1.16).
		LineTo(cx+rx*0.26, cy-ry*0.74).Close()
	p.FillPath(leftIn, earInner)
	p.FillPath(rightIn, earInner)

	p.FillEllipse(geometry.Point{X: cx, Y: cy}, rx, ry, bodyCol)
	p.FillEllipse(geometry.Point{X: cx, Y: cy - ry*0.50}, sz*0.044, sz*0.044, gold)

	wCol := graphics.RGBA(230, 224, 255, 175)
	wSw := sz * 0.04
	if wSw < 0.8 {
		wSw = 0.8
	}
	p.DrawLine(geometry.Point{X: cx - rx*0.78, Y: cy + ry*0.15}, geometry.Point{X: cx - rx*1.10, Y: cy + ry*0.05}, wSw, wCol)
	p.DrawLine(geometry.Point{X: cx - rx*0.78, Y: cy + ry*0.34}, geometry.Point{X: cx - rx*1.08, Y: cy + ry*0.42}, wSw, wCol)
	p.DrawLine(geometry.Point{X: cx + rx*0.78, Y: cy + ry*0.15}, geometry.Point{X: cx + rx*1.10, Y: cy + ry*0.05}, wSw, wCol)
	p.DrawLine(geometry.Point{X: cx + rx*0.78, Y: cy + ry*0.34}, geometry.Point{X: cx + rx*1.08, Y: cy + ry*0.42}, wSw, wCol)

	paintBrightEyes(p, cx, cy+sz*0.01, sz, eyeCol)
}
