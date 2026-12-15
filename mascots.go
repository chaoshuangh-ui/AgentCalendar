package main

import (
	"fmt"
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
)

var agentCycleOrder = []string{"", agentCodex, agentAnti, agentTeamo}

type mascotMood int

const (
	moodHappy mascotMood = iota
	moodCalm
	moodLow
)

func mascotMoodForRemaining(rem float64) mascotMood {
	switch {
	case rem < 0.20:
		return moodLow
	case rem < 0.50:
		return moodCalm
	default:
		return moodHappy
	}
}

// ---- active agent auto-detection (cached every 5s) ----

var (
	activeAgentMu    sync.Mutex
	activeAgentCache string
	activeAgentAt    time.Time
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

func pickMostRecentAgent(codexAt, antiAt, teamoAt time.Time) string {
	best := agentAnti
	bestAt := antiAt
	if codexAt.After(bestAt) {
		best, bestAt = agentCodex, codexAt
	}
	if teamoAt.After(bestAt) {
		best, bestAt = agentTeamo, teamoAt
	}
	return best
}

// detectActiveAgent inspects the latest local write timestamps of Codex,
// Antigravity, and TeamoRouter (cached for 5 seconds) to identify which AI
// agent the user is currently working with.
func detectActiveAgent(now time.Time) string {
	activeAgentMu.Lock()
	if activeAgentCache != "" && now.Sub(activeAgentAt) < activeDetectCacheTTL {
		res := activeAgentCache
		activeAgentMu.Unlock()
		return res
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

	picked := pickMostRecentAgent(codexAt, antiAt, teamoAt)
	activeAgentMu.Lock()
	activeAgentCache = picked
	activeAgentAt = now
	activeAgentMu.Unlock()
	return picked
}

// ---- concrete remaining quota summary for one agent ----

type agentQuotaSummary struct {
	Agent     string
	Remaining float64 // 0..1
	ValueText string  // e.g. "80%", "90%", "$12.4"
	Available bool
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
		out.ValueText = fmt.Sprintf("%.0f%%", rem*100)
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
		out.ValueText = fmt.Sprintf("%.0f%%", rem*100)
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
			out.ValueText = fmt.Sprintf("$%.0f", v)
		} else {
			out.ValueText = fmt.Sprintf("$%.1f", v)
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

// ---- vector cartoon AI mascots ----

// paintAgentMascot draws one of the three cute vector AI mascots centered at
// (cx, cy) with bounding size sz. Their facial expression adapts to mood.
func paintAgentMascot(p gui.Painter, agent string, cx, cy, sz float32, mood mascotMood) {
	switch agent {
	case agentCodex:
		paintCodexMascot(p, cx, cy, sz, mood)
	case agentAnti:
		paintAntiMascot(p, cx, cy, sz, mood)
	default:
		paintTeamoMascot(p, cx, cy, sz, mood)
	}
}

func paintMascotFace(p gui.Painter, cx, eyeY, sz float32, eyeCol graphics.Color, mood mascotMood) {
	ex := sz * 0.16
	sw := sz * 0.085
	if sw < 1.1 {
		sw = 1.1
	}
	switch mood {
	case moodHappy:
		// Cheerful ^ ^ smiling eyes + rosy cheeks.
		r := sz * 0.075
		for _, sx := range []float32{-ex, ex} {
			p.DrawLine(geometry.Point{X: cx + sx - r, Y: eyeY + r*0.4}, geometry.Point{X: cx + sx, Y: eyeY - r*0.6}, sw, eyeCol)
			p.DrawLine(geometry.Point{X: cx + sx, Y: eyeY - r*0.6}, geometry.Point{X: cx + sx + r, Y: eyeY + r*0.4}, sw, eyeCol)
		}
		cheek := graphics.RGBA(255, 136, 168, 165)
		p.FillEllipse(geometry.Point{X: cx - ex*1.35, Y: eyeY + sz*0.11}, sz*0.06, sz*0.038, cheek)
		p.FillEllipse(geometry.Point{X: cx + ex*1.35, Y: eyeY + sz*0.11}, sz*0.06, sz*0.038, cheek)
	case moodLow:
		// Worried > < eyes + tiny blue sweat drop.
		r := sz * 0.07
		p.DrawLine(geometry.Point{X: cx - ex - r, Y: eyeY - r*0.7}, geometry.Point{X: cx - ex + r*0.6, Y: eyeY}, sw, eyeCol)
		p.DrawLine(geometry.Point{X: cx - ex + r*0.6, Y: eyeY}, geometry.Point{X: cx - ex - r, Y: eyeY + r*0.7}, sw, eyeCol)
		p.DrawLine(geometry.Point{X: cx + ex + r, Y: eyeY - r*0.7}, geometry.Point{X: cx + ex - r*0.6, Y: eyeY}, sw, eyeCol)
		p.DrawLine(geometry.Point{X: cx + ex - r*0.6, Y: eyeY}, geometry.Point{X: cx + ex + r, Y: eyeY + r*0.7}, sw, eyeCol)
		p.FillEllipse(geometry.Point{X: cx + sz*0.33, Y: eyeY - sz*0.14}, sz*0.045, sz*0.07, graphics.RGB(110, 210, 255))
	default:
		// Calm bright round eyes.
		er := sz * 0.068
		p.FillEllipse(geometry.Point{X: cx - ex, Y: eyeY}, er, er, eyeCol)
		p.FillEllipse(geometry.Point{X: cx + ex, Y: eyeY}, er, er, eyeCol)
	}
}

// Codex: cute teal-mint terminal robot with glowing amber antenna & dark visor.
func paintCodexMascot(p gui.Painter, cx, cy, sz float32, mood mascotMood) {
	bodyCol := graphics.RGB(44, 192, 184)
	earCol := graphics.RGB(30, 146, 142)
	visorCol := graphics.RGB(18, 26, 34)
	eyeCol := graphics.RGB(156, 255, 244)
	gold := graphics.RGB(255, 202, 92)

	// Antenna stem + glowing amber bulb.
	antY := cy - sz*0.44
	p.DrawLine(geometry.Point{X: cx, Y: cy - sz*0.26}, geometry.Point{X: cx, Y: antY}, sz*0.07, bodyCol)
	p.FillEllipse(geometry.Point{X: cx, Y: antY}, sz*0.09, sz*0.09, gold)

	// Side ear pods.
	headW, headH := sz*0.74, sz*0.58
	headY := cy - headH*0.38
	p.FillRoundRect(geometry.Rect(cx-headW/2-sz*0.08, headY+headH*0.26, sz*0.10, headH*0.46), sz*0.04, earCol)
	p.FillRoundRect(geometry.Rect(cx+headW/2-sz*0.02, headY+headH*0.26, sz*0.10, headH*0.46), sz*0.04, earCol)

	// Rounded robot head + visor.
	p.FillRoundRect(geometry.Rect(cx-headW/2, headY, headW, headH), sz*0.18, bodyCol)
	p.FillRoundRect(geometry.Rect(cx-headW*0.38, headY+headH*0.18, headW*0.76, headH*0.62), sz*0.12, visorCol)

	paintMascotFace(p, cx, headY+headH*0.49, sz, eyeCol, mood)
}

// Antigravity: cute cosmic-blue floating astro spirit with golden halo ring.
func paintAntiMascot(p gui.Painter, cx, cy, sz float32, mood mascotMood) {
	bodyCol := graphics.RGB(72, 150, 255)
	visorCol := graphics.RGB(16, 22, 40)
	eyeCol := graphics.RGB(238, 246, 255)
	gold := graphics.RGB(255, 206, 98)

	// Floating golden halo above head.
	haloY := cy - sz*0.39
	p.DrawEllipse(geometry.Point{X: cx, Y: haloY}, sz*0.26, sz*0.08, sz*0.07, gold)

	// Round astronaut helmet + starry visor.
	headR := sz * 0.34
	headCY := cy + sz*0.05
	p.FillEllipse(geometry.Point{X: cx, Y: headCY}, headR, headR*0.94, bodyCol)
	p.FillRoundRect(geometry.Rect(cx-headR*0.76, headCY-headR*0.52, headR*1.52, headR*1.02), headR*0.46, visorCol)

	// Tiny starlight glint on visor corner.
	p.FillEllipse(geometry.Point{X: cx - headR*0.46, Y: headCY - headR*0.28}, sz*0.04, sz*0.04, graphics.RGBA(255, 255, 255, 190))

	paintMascotFace(p, cx, headCY+sz*0.02, sz, eyeCol, mood)
}

// TeamoRouter: cute indigo-violet cyber cat mascot with pointed ears & whiskers.
func paintTeamoMascot(p gui.Painter, cx, cy, sz float32, mood mascotMood) {
	bodyCol := graphics.RGB(148, 130, 248)
	earInner := graphics.RGB(248, 184, 156)
	eyeCol := graphics.RGB(252, 248, 255)
	gold := graphics.RGB(255, 202, 92)

	headCY := cy + sz*0.06
	rx, ry := sz*0.35, sz*0.30

	// Pointed cat ears.
	leftEar := graphics.MoveTo(cx-rx*0.82, headCY-ry*0.35).
		LineTo(cx-rx*0.68, headCY-ry*1.48).
		LineTo(cx-rx*0.14, headCY-ry*0.78).Close()
	rightEar := graphics.MoveTo(cx+rx*0.82, headCY-ry*0.35).
		LineTo(cx+rx*0.68, headCY-ry*1.48).
		LineTo(cx+rx*0.14, headCY-ry*0.78).Close()
	p.FillPath(leftEar, bodyCol)
	p.FillPath(rightEar, bodyCol)

	leftIn := graphics.MoveTo(cx-rx*0.68, headCY-ry*0.52).
		LineTo(cx-rx*0.60, headCY-ry*1.20).
		LineTo(cx-rx*0.26, headCY-ry*0.78).Close()
	rightIn := graphics.MoveTo(cx+rx*0.68, headCY-ry*0.52).
		LineTo(cx+rx*0.60, headCY-ry*1.20).
		LineTo(cx+rx*0.26, headCY-ry*0.78).Close()
	p.FillPath(leftIn, earInner)
	p.FillPath(rightIn, earInner)

	// Cat head.
	p.FillEllipse(geometry.Point{X: cx, Y: headCY}, rx, ry, bodyCol)

	// Tiny golden forehead gem.
	p.FillEllipse(geometry.Point{X: cx, Y: headCY - ry*0.52}, sz*0.048, sz*0.048, gold)

	// Tiny whiskers.
	wCol := graphics.RGBA(230, 224, 255, 175)
	wSw := sz * 0.045
	if wSw < 0.8 {
		wSw = 0.8
	}
	p.DrawLine(geometry.Point{X: cx - rx*0.78, Y: headCY + ry*0.15}, geometry.Point{X: cx - rx*1.12, Y: headCY + ry*0.05}, wSw, wCol)
	p.DrawLine(geometry.Point{X: cx - rx*0.78, Y: headCY + ry*0.34}, geometry.Point{X: cx - rx*1.10, Y: headCY + ry*0.42}, wSw, wCol)
	p.DrawLine(geometry.Point{X: cx + rx*0.78, Y: headCY + ry*0.15}, geometry.Point{X: cx + rx*1.12, Y: headCY + ry*0.05}, wSw, wCol)
	p.DrawLine(geometry.Point{X: cx + rx*0.78, Y: headCY + ry*0.34}, geometry.Point{X: cx + rx*1.10, Y: headCY + ry*0.42}, wSw, wCol)

	paintMascotFace(p, cx, headCY+sz*0.02, sz, eyeCol, mood)
}
