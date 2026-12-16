package main

import (
	"fmt"
	"io/fs"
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
	activeRunningWindow   = 90 * time.Second
	mascotRunStepMs       = 150 // ~6.7 steps/s smooth chibi run cycle
)

var agentCycleOrder = []string{"", agentCodex, agentAnti, agentTeamo}

// ---- weather visual mood ----

type weatherKind int

const (
	weatherNone weatherKind = iota
	weatherClear
	weatherCloudy
	weatherFog
	weatherRain
	weatherSnow
	weatherStorm
)

func classifyWeather(wt weatherData) weatherKind {
	if !wt.Available {
		return weatherNone
	}
	c := wt.Code
	switch {
	case c == 0:
		return weatherClear
	case c == 1, c == 2, c == 3:
		return weatherCloudy
	case c == 45, c == 48:
		return weatherFog
	case (c >= 71 && c <= 77) || c == 85 || c == 86:
		return weatherSnow
	case c >= 95:
		return weatherStorm
	case (c >= 51 && c <= 67) || (c >= 80 && c <= 82):
		return weatherRain
	default:
		return weatherCloudy
	}
}

// ---- active agent auto-detection (cached every 5s) ----

type agentActivity struct {
	Latest string
	At     map[string]time.Time
}

func (a agentActivity) isRunning(agent string, now time.Time) bool {
	if a.At == nil {
		return false
	}
	t := a.At[agent]
	return !t.IsZero() && now.Sub(t) <= activeRunningWindow
}

var (
	activeAgentMu        sync.Mutex
	activeAgentCache     agentActivity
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

func latestModTimeWalk(root, suffix string) time.Time {
	var best time.Time
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if suffix != "" && !strings.HasSuffix(d.Name(), suffix) {
			return nil
		}
		if info, err := d.Info(); err == nil && info.ModTime().After(best) {
			best = info.ModTime()
		}
		return nil
	})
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

// detectAgentActivity inspects the latest local write timestamps of Codex,
// Antigravity, and TeamoRouter (cached for 5 seconds) so each agent's running
// state is tracked independently while auto mode shows the most recent one.
func detectAgentActivity(now time.Time) agentActivity {
	activeAgentMu.Lock()
	if activeAgentCache.Latest != "" && now.Sub(activeAgentCheckedAt) < activeDetectCacheTTL {
		res := activeAgentCache
		activeAgentMu.Unlock()
		return res
	}
	activeAgentMu.Unlock()

	// Codex appends to the original session date folder when resuming an old
	// thread, so walk all session JSONL files. Avoid state_*.sqlite-wal which
	// the desktop app touches in the background even when no task is running.
	codexAt := latestModTimeWalk(codexSessionsRoot, ".jsonl")

	// Only watch real Antigravity conversation writes (skip noisy background telemetry).
	antiAt := latestModTimeInDir(antiConversationsRoot)

	// OpenCode / TeamoRouter writes directly to opencode.db / opencode.db-wal.
	teamoAt := latestFileModTime(dbPath, dbPath+"-wal")

	picked, _ := pickMostRecentAgent(codexAt, antiAt, teamoAt)
	act := agentActivity{
		Latest: picked,
		At: map[string]time.Time{
			agentCodex: codexAt,
			agentAnti:  antiAt,
			agentTeamo: teamoAt,
		},
	}
	activeAgentMu.Lock()
	activeAgentCache = act
	activeAgentCheckedAt = now
	activeAgentMu.Unlock()
	return act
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
// Today's weather adds a matching seasonal accessory (e.g. fluffy winter hat on
// snow days, mini umbrella on rain days, cool shades on sunny days).
func paintAgentMascot(p gui.Painter, agent string, cx, cy, sz float32, running bool, runStep int, wk weatherKind) {
	bobY := float32(0)
	if running {
		// Vertical bounce on stride frames.
		bob := [4]float32{-1.2, 0.3, -1.2, 0.5}
		bobY = bob[runStep&3] * (sz / 24.0)
	}
	headCY := cy - sz*0.08 + bobY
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

	paintMascotWeatherGear(p, cx, headCY, sz, wk)
}

// paintMascotWeatherGear dresses the mascot according to today's weather.
func paintMascotWeatherGear(p gui.Painter, cx, headCY, sz float32, wk weatherKind) {
	switch wk {
	case weatherSnow:
		// Cozy festive red knitted scarf wrapped around the neck with a fluttering tail.
		sy := headCY + sz*0.21
		red := graphics.RGB(226, 56, 68)
		redDark := graphics.RGB(186, 38, 50)
		stripe := graphics.RGB(255, 214, 132)
		p.FillRoundRect(geometry.Rect(cx-sz*0.27, sy-sz*0.055, sz*0.54, sz*0.11), sz*0.05, red)
		// Fluttering scarf tail on the right side.
		p.FillRoundRect(geometry.Rect(cx+sz*0.08, sy+sz*0.02, sz*0.12, sz*0.19), sz*0.04, redDark)
		p.DrawLine(geometry.Point{X: cx + sz*0.09, Y: sy + sz*0.14}, geometry.Point{X: cx + sz*0.19, Y: sy + sz*0.14}, 1.0, stripe)
		p.DrawLine(geometry.Point{X: cx - sz*0.16, Y: sy}, geometry.Point{X: cx + sz*0.06, Y: sy}, 0.9, stripe)
	case weatherRain, weatherStorm:
		// Mini umbrella held above the mascot.
		umbY := headCY - sz*0.36
		canopyCol := graphics.RGB(94, 174, 255)
		if wk == weatherStorm {
			canopyCol = graphics.RGB(122, 108, 224)
		}
		// Umbrella handle.
		p.DrawLine(geometry.Point{X: cx + sz*0.18, Y: headCY + sz*0.16}, geometry.Point{X: cx + sz*0.18, Y: umbY}, sz*0.055, graphics.RGB(206, 214, 232))
		// Umbrella dome.
		dome := graphics.MoveTo(cx-sz*0.16, umbY+sz*0.04).
			LineTo(cx+sz*0.02, umbY-sz*0.16).
			LineTo(cx+sz*0.18, umbY-sz*0.20).
			LineTo(cx+sz*0.34, umbY-sz*0.16).
			LineTo(cx+sz*0.50, umbY+sz*0.04).Close()
		p.FillPath(dome, canopyCol)
		if wk == weatherStorm {
			// Tiny golden lightning bolt next to the canopy.
			bolt := graphics.MoveTo(cx-sz*0.30, umbY-sz*0.02).
				LineTo(cx-sz*0.38, umbY+sz*0.14).
				LineTo(cx-sz*0.28, umbY+sz*0.14).
				LineTo(cx-sz*0.34, umbY+sz*0.28).Close()
			p.FillPath(bolt, graphics.RGB(255, 214, 84))
		}
	case weatherClear:
		// Cool amber-tinted sunglasses over the eyes.
		ey := headCY + sz*0.01
		lensCol := graphics.RGBA(18, 22, 34, 235)
		rimCol := graphics.RGB(255, 206, 92)
		p.FillRoundRect(geometry.Rect(cx-sz*0.26, ey-sz*0.07, sz*0.22, sz*0.14), sz*0.04, lensCol)
		p.FillRoundRect(geometry.Rect(cx+sz*0.04, ey-sz*0.07, sz*0.22, sz*0.14), sz*0.04, lensCol)
		p.DrawRoundRect(geometry.Rect(cx-sz*0.26, ey-sz*0.07, sz*0.22, sz*0.14), sz*0.04, 0.9, rimCol)
		p.DrawRoundRect(geometry.Rect(cx+sz*0.04, ey-sz*0.07, sz*0.22, sz*0.14), sz*0.04, 0.9, rimCol)
		p.DrawLine(geometry.Point{X: cx - sz*0.04, Y: ey - sz*0.01}, geometry.Point{X: cx + sz*0.04, Y: ey - sz*0.01}, 1.0, rimCol)
	case weatherCloudy:
		// Soft sky-slate cloud floating just above the head (clear on white).
		cy := headCY - sz*0.39
		cCol := graphics.RGBA(116, 152, 206, 235)
		p.FillEllipse(geometry.Point{X: cx - sz*0.12, Y: cy}, sz*0.11, sz*0.08, cCol)
		p.FillEllipse(geometry.Point{X: cx + sz*0.02, Y: cy - sz*0.04}, sz*0.13, sz*0.10, cCol)
		p.FillEllipse(geometry.Point{X: cx + sz*0.15, Y: cy}, sz*0.10, sz*0.08, cCol)
	case weatherFog:
		// Soft steel-blue mist wisps floating near the base.
		fy := headCY + sz*0.20
		mist := graphics.RGBA(112, 140, 184, 210)
		p.DrawLine(geometry.Point{X: cx - sz*0.32, Y: fy}, geometry.Point{X: cx + sz*0.26, Y: fy}, 1.3, mist)
		p.DrawLine(geometry.Point{X: cx - sz*0.22, Y: fy + sz*0.09}, geometry.Point{X: cx + sz*0.32, Y: fy + sz*0.09}, 1.1, graphics.RGBA(112, 140, 184, 155))
	}
}

// paintWeatherBadge draws ambient weather icons (snowflakes, raindrops, sun,
// clouds, fog waves, storm) tuned for crisp contrast on the white-blue bar.
func paintWeatherBadge(p gui.Painter, x, y, w, h float32, wt weatherData, phase float64) {
	wk := classifyWeather(wt)
	if wk == weatherNone {
		return
	}
	scale := h / 36.0
	if scale < 1 {
		scale = 1
	}
	cx := x + w/2
	cy := y + h/2
	drift := float32((phase - 0.5) * 3.2)

	switch wk {
	case weatherSnow:
		paintSnowflake(p, cx, cy+drift*0.6, 8.0*scale, graphics.RGBA(46, 134, 236, 240))
		paintSnowflake(p, cx+11*scale, cy-9*scale-drift*0.5, 4.0*scale, graphics.RGBA(92, 162, 244, 190))
	case weatherRain:
		cCol := graphics.RGBA(114, 148, 198, 235)
		p.FillEllipse(geometry.Point{X: cx - 5*scale, Y: cy - 3.5*scale}, 5.5*scale, 4.5*scale, cCol)
		p.FillEllipse(geometry.Point{X: cx + 2*scale, Y: cy - 6*scale}, 6.8*scale, 5.4*scale, cCol)
		p.FillEllipse(geometry.Point{X: cx + 8*scale, Y: cy - 3.5*scale}, 5*scale, 4.2*scale, cCol)
		dropCol := graphics.RGBA(38, 122, 236, 240)
		for i := 0; i < 3; i++ {
			dx := cx - 5*scale + float32(i)*5.5*scale
			dy := cy + 3*scale + float32(math.Mod(float64(i)*2.5+phase*5, 5))*scale
			p.DrawLine(geometry.Point{X: dx, Y: dy}, geometry.Point{X: dx - 1.8*scale, Y: dy + 4.8*scale}, 1.5, dropCol)
		}
	case weatherStorm:
		cCol := graphics.RGBA(92, 112, 162, 240)
		p.FillEllipse(geometry.Point{X: cx - 5*scale, Y: cy - 3.5*scale}, 5.5*scale, 4.5*scale, cCol)
		p.FillEllipse(geometry.Point{X: cx + 2*scale, Y: cy - 6*scale}, 6.8*scale, 5.4*scale, cCol)
		p.FillEllipse(geometry.Point{X: cx + 8*scale, Y: cy - 3.5*scale}, 5*scale, 4.2*scale, cCol)
		bolt := graphics.MoveTo(cx+2*scale, cy-1*scale).LineTo(cx-2.5*scale, cy+5.5*scale).LineTo(cx+2*scale, cy+5.5*scale).LineTo(cx-1.2*scale, cy+11*scale).Close()
		p.FillPath(bolt, graphics.RGB(238, 168, 24))
	case weatherClear:
		sunCol := graphics.RGB(242, 168, 28)
		p.FillEllipse(geometry.Point{X: cx, Y: cy}, 6.0*scale, 6.0*scale, sunCol)
		rayCol := graphics.RGBA(244, 178, 48, byte(math.Round(165+85*phase)))
		for i := 0; i < 8; i++ {
			ang := float64(i) * math.Pi / 4
			r0, r1 := 8.2*scale, 11.2*scale
			p.DrawLine(
				geometry.Point{X: cx + r0*float32(math.Cos(ang)), Y: cy + r0*float32(math.Sin(ang))},
				geometry.Point{X: cx + r1*float32(math.Cos(ang)), Y: cy + r1*float32(math.Sin(ang))},
				1.5, rayCol,
			)
		}
	case weatherFog:
		fCol := graphics.RGBA(112, 140, 184, 220)
		for i := -1; i <= 1; i++ {
			fy := cy + float32(i)*5.2*scale
			p.DrawLine(geometry.Point{X: cx - 9*scale + drift*0.4, Y: fy}, geometry.Point{X: cx + 9*scale + drift*0.4, Y: fy}, 1.7, fCol)
		}
	default: // weatherCloudy
		cCol := graphics.RGBA(116, 152, 206, 235)
		p.FillEllipse(geometry.Point{X: cx - 6*scale, Y: cy + 1.2*scale}, 6.2*scale, 5.0*scale, cCol)
		p.FillEllipse(geometry.Point{X: cx + 1*scale, Y: cy - 2.4*scale}, 7.6*scale, 6.2*scale, cCol)
		p.FillEllipse(geometry.Point{X: cx + 8*scale, Y: cy + 1.2*scale}, 5.8*scale, 4.8*scale, cCol)
	}
}

func paintSnowflake(p gui.Painter, cx, cy, r float32, col graphics.Color) {
	sw := float32(1.2)
	if r < 4.5 {
		sw = 0.9
	}
	for i := 0; i < 3; i++ {
		ang := float64(i) * math.Pi / 3
		dx := r * float32(math.Cos(ang))
		dy := r * float32(math.Sin(ang))
		p.DrawLine(geometry.Point{X: cx - dx, Y: cy - dy}, geometry.Point{X: cx + dx, Y: cy + dy}, sw, col)
	}
	p.FillEllipse(geometry.Point{X: cx, Y: cy}, 1.3, 1.3, col)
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

	// Tiny trailing sky-blue speed puffs behind the running feet.
	puffCol := graphics.RGBA(62, 142, 246, 175)
	px1 := cx - sz*0.42 - float32(runStep%2)*sz*0.06
	py1 := hipY + legLen*0.65
	p.FillEllipse(geometry.Point{X: px1, Y: py1}, sz*0.055, sz*0.04, puffCol)
	p.FillEllipse(geometry.Point{X: px1 - sz*0.11, Y: py1 - sz*0.05}, sz*0.035, sz*0.03, graphics.RGBA(62, 142, 246, 110))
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
