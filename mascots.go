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
	antiAnnotationsRoot   = `C:\Users\32517\.gemini\antigravity\annotations`
	activeDetectCacheTTL  = 5 * time.Second
	activeRunningWindow   = 90 * time.Second
	mascotRunStepMs       = 140 // ~7.1 steps/s lively pixel run cycle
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

	// Watch real Antigravity conversation + annotation writes (skip noisy telemetry).
	antiAt := latestModTimeInDir(antiConversationsRoot)
	if annAt := latestModTimeInDir(antiAnnotationsRoot); annAt.After(antiAt) {
		antiAt = annAt
	}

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
		return graphics.RGB(116, 134, 188) // GPT Dragon silver-indigo
	case agentAnti:
		return graphics.RGB(148, 127, 214) // Gemini Cat lavender
	default:
		return graphics.RGB(217, 119, 87) // Claude Crab coral
	}
}

// agentQuotaColor returns the pet-matched quota colour for text and progress
// bars, tuned for crisp legibility on the light white-blue surface.
func agentQuotaColor(agent string) graphics.Color {
	switch agent {
	case agentCodex:
		return graphics.RGB(74, 118, 188) // GPT Dragon steel-blue
	case agentAnti:
		return graphics.RGB(136, 86, 214) // Gemini Cat lavender-violet
	default:
		return graphics.RGB(217, 104, 66) // Claude Crab coral
	}
}

// mascotRunStep returns a 0..3 frame index for the pixel pet running cycle.
func mascotRunStep(now time.Time) int {
	return int((now.UnixMilli() / mascotRunStepMs) % 4)
}

// ---- pixel pet mascots (ported from obsidian-prism dual-mascot-rig) ----
// Mapping:
//   - Antigravity -> Gemini Cat   (#947fd6 lavender pixel cat)
//   - Codex       -> GPT Dragon   (silver-blue pixel white dragon with wings & horns)
//   - TeamoRouter -> Claude Crab  (#d97757 coral Clawd pixel crab)

type pixelLayer struct {
	ox, oy int
	rows   []string
}

type pixelPalette map[byte]graphics.Color

var (
	palClawd = pixelPalette{
		'#': graphics.RGB(217, 119, 87),
		's': graphics.RGB(191, 104, 76),
		'o': graphics.RGB(20, 20, 19),
		'h': graphics.RGBA(20, 20, 19, 44),
	}
	palCat = pixelPalette{
		'#': graphics.RGB(148, 127, 214),
		's': graphics.RGB(115, 94, 181),
		'o': graphics.RGB(20, 20, 19),
		'h': graphics.RGBA(20, 20, 19, 44),
	}
	// Tuned slightly deeper than raw #d7dfef so the silver-white dragon stays
	// crisp and legible on the light white-blue pill surface.
	palDragon = pixelPalette{
		'#': graphics.RGB(186, 198, 224),
		's': graphics.RGB(122, 136, 174),
		'U': graphics.RGB(224, 232, 248),
		'q': graphics.RGB(164, 166, 212),
		'T': graphics.RGB(132, 138, 196),
		'X': graphics.RGB(102, 114, 158),
		'o': graphics.RGB(30, 25, 54),
		'h': graphics.RGBA(20, 20, 19, 44),
	}
)

var (
	pixShadow = pixelLayer{ox: 2, oy: 10, rows: []string{"hhhhhhhhhhhh"}}

	// Claude Crab (TeamoRouter)
	clawdBody = pixelLayer{ox: 2, oy: 0, rows: []string{
		"############", "############", "############", "############",
		"############", "############", "############", "############",
	}}
	clawdClawLStub = pixelLayer{ox: 0, oy: 5, rows: []string{"##", "##"}}
	clawdClawLOpen = pixelLayer{ox: 0, oy: 4, rows: []string{"##", ".#", "##"}}
	clawdClawRStub = pixelLayer{ox: 14, oy: 5, rows: []string{"##", "##"}}
	clawdClawROpen = pixelLayer{ox: 14, oy: 4, rows: []string{"##", "#.", "##"}}
	clawdLegsStand = pixelLayer{ox: 2, oy: 8, rows: []string{".#.#....#.#.", ".#.#....#.#."}}
	clawdLegsWalkA = pixelLayer{ox: 2, oy: 8, rows: []string{".#.s....#.s.", ".#......#..."}}
	clawdLegsWalkB = pixelLayer{ox: 2, oy: 8, rows: []string{".s.#....s.#.", "...#......#."}}
	clawdEyesOpen  = pixelLayer{ox: 4, oy: 2, rows: []string{"o......o", "o......o"}}
	clawdEyesRun   = pixelLayer{ox: 5, oy: 2, rows: []string{"o......o", "o......o"}}

	// Gemini Cat (Antigravity)
	catEarsStand = pixelLayer{ox: 2, oy: -1, rows: []string{"#..........#", "##........##"}}
	catBodyStand = pixelLayer{ox: 2, oy: 1, rows: []string{
		"############", "############", "############", "############",
		"############", "############", "############",
	}}
	catTailUp   = pixelLayer{ox: 14, oy: 3, rows: []string{".s", ".#", ".#", "##"}}
	catTailSway = pixelLayer{ox: 14, oy: 3, rows: []string{".#", ".#", "s#", "#."}}
	catEyesOpen = pixelLayer{ox: 4, oy: 3, rows: []string{"o......o", "o......o"}}
	catEyesRun  = pixelLayer{ox: 5, oy: 3, rows: []string{"o......o", "o......o"}}

	// GPT White Dragon (Codex)
	dragonHorns = pixelLayer{ox: 1, oy: -1, rows: []string{
		".T............T.",
		"..XT........TX..",
	}}
	dragonBody = pixelLayer{ox: 2, oy: 1, rows: []string{
		"############",
		"############",
		"############",
		"############",
		"###UUUUUU###",
		"###qqqqqq###",
		"###UUUUUU###",
	}}
	dragonWingsRest = pixelLayer{ox: 0, oy: 2, rows: []string{
		"X..............X",
		"Xq............qX",
		".X............X.",
	}}
	dragonWingsFlap = pixelLayer{ox: 0, oy: 0, rows: []string{
		"X..............X",
		"Xq............qX",
		".XX..........XX.",
	}}
	dragonTailUp   = pixelLayer{ox: 14, oy: 4, rows: []string{"...T", "..XT", ".##.", "##s."}}
	dragonTailSway = pixelLayer{ox: 14, oy: 5, rows: []string{"...T", ".##T", "##s."}}
	dragonLegsStd  = pixelLayer{ox: 2, oy: 8, rows: []string{".##......##.", ".##......##."}}
	dragonLegsWlkA = pixelLayer{ox: 2, oy: 8, rows: []string{".##......ss.", ".##........."}}
	dragonLegsWlkB = pixelLayer{ox: 2, oy: 8, rows: []string{".ss......##.", ".........##."}}
)

func paintPixelLayer(p gui.Painter, x0, y0, px float32, layer pixelLayer, pal pixelPalette) {
	paintPixelLayerFacing(p, x0, y0, px, layer, pal, false)
}

func paintPixelLayerFacing(p gui.Painter, x0, y0, px float32, layer pixelLayer, pal pixelPalette, flipX bool) {
	// Slight overlap avoids subpixel hairline seams under fractional DPI scaling.
	pad := float32(0.25)
	for r, row := range layer.rows {
		py := y0 + float32(layer.oy+r)*px
		for c := 0; c < len(row); c++ {
			ch := row[c]
			if ch == '.' || ch == ' ' {
				continue
			}
			col, ok := pal[ch]
			if !ok {
				continue
			}
			colIdx := layer.ox + c
			if flipX {
				colIdx = 15 - colIdx
			}
			p.FillRect(geometry.Rect(x0+float32(colIdx)*px, py, px+pad, px+pad), col)
		}
	}
}

// paintAgentMascot draws one of the three obsidian-prism pixel pets centered at
// (cx, cy) within bounding size sz, animating a stride cycle when running and
// wearing a seasonal weather accessory.
func paintAgentMascot(p gui.Painter, agent string, cx, cy, sz float32, running bool, runStep int, wk weatherKind) {
	paintAgentMascotFacing(p, agent, cx, cy, sz, running, runStep, wk, false)
}

func paintAgentMascotFacing(p gui.Painter, agent string, cx, cy, sz float32, running bool, runStep int, wk weatherKind, flipX bool) {
	px := sz / 18.0
	bobY := float32(0)
	strideX := float32(0)
	step := runStep & 3
	if running {
		bob := [4]float32{-1.35, 0.25, -1.15, 0.35}
		sx := [4]float32{-0.65, 0.35, 0.65, -0.25}
		bobY = bob[step] * px
		strideX = sx[step] * px
		if flipX {
			strideX = -strideX
		}
	}

	// Origin of the 16x10 pixel sprite grid centered on (cx, cy).
	x0 := cx - 8.2*px + strideX
	y0 := cy - 4.6*px + bobY
	altPose := running && (step%2 == 0)

	// Ground shadow stays anchored beneath the pet while it hops.
	shadowY0 := cy - 4.6*px
	switch agent {
	case agentCodex: // GPT White Dragon
		paintPixelLayerFacing(p, x0, shadowY0, px, pixShadow, palDragon, flipX)
		if altPose {
			paintPixelLayerFacing(p, x0, y0, px, dragonWingsFlap, palDragon, flipX)
			paintPixelLayerFacing(p, x0, y0, px, dragonTailSway, palDragon, flipX)
		} else {
			paintPixelLayerFacing(p, x0, y0, px, dragonWingsRest, palDragon, flipX)
			paintPixelLayerFacing(p, x0, y0, px, dragonTailUp, palDragon, flipX)
		}
		paintPixelLayerFacing(p, x0, y0, px, dragonHorns, palDragon, flipX)
		paintPixelLayerFacing(p, x0, y0, px, dragonBody, palDragon, flipX)
		if !running {
			paintPixelLayerFacing(p, x0, y0, px, dragonLegsStd, palDragon, flipX)
			paintPixelLayerFacing(p, x0, y0, px, catEyesOpen, palDragon, flipX)
		} else {
			if step%2 == 0 {
				paintPixelLayerFacing(p, x0, y0, px, dragonLegsWlkA, palDragon, flipX)
			} else {
				paintPixelLayerFacing(p, x0, y0, px, dragonLegsWlkB, palDragon, flipX)
			}
			paintPixelLayerFacing(p, x0, y0, px, catEyesRun, palDragon, flipX)
		}

	case agentAnti: // Gemini Cat
		paintPixelLayerFacing(p, x0, shadowY0, px, pixShadow, palCat, flipX)
		if altPose {
			paintPixelLayerFacing(p, x0, y0, px, catTailSway, palCat, flipX)
		} else {
			paintPixelLayerFacing(p, x0, y0, px, catTailUp, palCat, flipX)
		}
		paintPixelLayerFacing(p, x0, y0, px, catEarsStand, palCat, flipX)
		paintPixelLayerFacing(p, x0, y0, px, catBodyStand, palCat, flipX)
		if !running {
			paintPixelLayerFacing(p, x0, y0, px, clawdLegsStand, palCat, flipX)
			paintPixelLayerFacing(p, x0, y0, px, catEyesOpen, palCat, flipX)
		} else {
			if step%2 == 0 {
				paintPixelLayerFacing(p, x0, y0, px, clawdLegsWalkA, palCat, flipX)
			} else {
				paintPixelLayerFacing(p, x0, y0, px, clawdLegsWalkB, palCat, flipX)
			}
			paintPixelLayerFacing(p, x0, y0, px, catEyesRun, palCat, flipX)
		}

	default: // Claude Crab (TeamoRouter)
		paintPixelLayerFacing(p, x0, shadowY0, px, pixShadow, palClawd, flipX)
		paintPixelLayerFacing(p, x0, y0, px, clawdBody, palClawd, flipX)
		if altPose {
			paintPixelLayerFacing(p, x0, y0, px, clawdClawLOpen, palClawd, flipX)
			paintPixelLayerFacing(p, x0, y0, px, clawdClawROpen, palClawd, flipX)
		} else {
			paintPixelLayerFacing(p, x0, y0, px, clawdClawLStub, palClawd, flipX)
			paintPixelLayerFacing(p, x0, y0, px, clawdClawRStub, palClawd, flipX)
		}
		if !running {
			paintPixelLayerFacing(p, x0, y0, px, clawdLegsStand, palClawd, flipX)
			paintPixelLayerFacing(p, x0, y0, px, clawdEyesOpen, palClawd, flipX)
		} else {
			if step%2 == 0 {
				paintPixelLayerFacing(p, x0, y0, px, clawdLegsWalkA, palClawd, flipX)
			} else {
				paintPixelLayerFacing(p, x0, y0, px, clawdLegsWalkB, palClawd, flipX)
			}
			paintPixelLayerFacing(p, x0, y0, px, clawdEyesRun, palClawd, flipX)
		}
	}

	if running {
		// Lively trailing pixel dust puffs + speed dash behind the running pet.
		puffCol := graphics.RGBA(46, 132, 246, 215)
		px1 := x0 - 1.5*px - float32(step%2)*1.1*px
		if flipX {
			px1 = x0 + 16.2*px + float32(step%2)*1.1*px
		}
		py1 := shadowY0 + 8.1*px
		p.FillRect(geometry.Rect(px1, py1, 1.5*px, 1.5*px), puffCol)
		off := float32(-1.9) * px
		if flipX {
			off = 1.9 * px
		}
		p.FillRect(geometry.Rect(px1+off, py1-1.1*px, 1.1*px, 1.1*px), graphics.RGBA(46, 132, 246, 145))
		// Short pixel speed line near mid-body height.
		lineX := x0 - 2.6*px - float32((step+1)%2)*0.9*px
		if flipX {
			lineX = x0 + 16.6*px + float32((step+1)%2)*0.9*px
		}
		p.FillRect(geometry.Rect(lineX, y0+4.2*px, 1.8*px, 0.75*px), graphics.RGBA(46, 132, 246, 165))
	}

	paintMascotWeatherGear(p, x0, y0, px, agent, running, wk)
}

// paintMascotWeatherGear dresses the pixel pet according to today's weather.
func paintMascotWeatherGear(p gui.Painter, x0, y0, px float32, agent string, running bool, wk weatherKind) {
	pad := float32(0.25)
	eyeRow := float32(3)
	if agent == agentTeamo {
		eyeRow = 2
	}
	eyeCol := float32(4)
	if running {
		eyeCol = 5
	}

	switch wk {
	case weatherSnow:
		// Pixel-art festive red knitted scarf wrapped along row 6-7 with a fluttering tail.
		red := graphics.RGB(226, 54, 66)
		redDark := graphics.RGB(184, 36, 48)
		stripe := graphics.RGB(255, 214, 130)
		p.FillRect(geometry.Rect(x0+2*px, y0+6.6*px, 12*px+pad, 1.4*px+pad), red)
		p.FillRect(geometry.Rect(x0+4*px, y0+7.1*px, 3*px, 0.55*px), stripe)
		p.FillRect(geometry.Rect(x0+10.5*px, y0+7.6*px, 2.2*px+pad, 2.3*px+pad), redDark)
		p.FillRect(geometry.Rect(x0+10.5*px, y0+9.0*px, 2.2*px+pad, 0.55*px), stripe)

	case weatherRain, weatherStorm:
		// Pixel mini umbrella held above the pet.
		canopyCol := graphics.RGB(64, 152, 246)
		if wk == weatherStorm {
			canopyCol = graphics.RGB(116, 98, 220)
		}
		handleCol := graphics.RGB(130, 148, 178)
		// Handle stick
		p.FillRect(geometry.Rect(x0+12.2*px, y0-2.0*px, 0.8*px+pad, 7.2*px), handleCol)
		// Stepped pixel dome
		p.FillRect(geometry.Rect(x0+6*px, y0-3.2*px, 11*px+pad, 1.2*px+pad), canopyCol)
		p.FillRect(geometry.Rect(x0+7.5*px, y0-4.3*px, 8*px+pad, 1.2*px+pad), canopyCol)
		p.FillRect(geometry.Rect(x0+9.5*px, y0-5.2*px, 4*px+pad, 1.0*px+pad), canopyCol)
		if wk == weatherStorm {
			bolt := graphics.MoveTo(x0+3.2*px, y0-3.8*px).
				LineTo(x0+1.8*px, y0-1.4*px).
				LineTo(x0+3.4*px, y0-1.4*px).
				LineTo(x0+2.2*px, y0+0.8*px).Close()
			p.FillPath(bolt, graphics.RGB(246, 194, 42))
		}

	case weatherClear:
		// Pixel shades aligned straight over the pet's 1x2 eyes.
		lens := graphics.RGB(20, 22, 30)
		glint := graphics.RGB(246, 206, 92)
		p.FillRect(geometry.Rect(x0+(eyeCol-1)*px, y0+eyeRow*px, 3.2*px+pad, 1.9*px+pad), lens)
		p.FillRect(geometry.Rect(x0+(eyeCol+5.8)*px, y0+eyeRow*px, 3.2*px+pad, 1.9*px+pad), lens)
		p.FillRect(geometry.Rect(x0+(eyeCol+2.1)*px, y0+(eyeRow+0.3)*px, 3.8*px, 0.7*px), glint)
		p.FillRect(geometry.Rect(x0+(eyeCol-0.5)*px, y0+(eyeRow+0.3)*px, 0.9*px, 0.6*px), glint)
		p.FillRect(geometry.Rect(x0+(eyeCol+6.3)*px, y0+(eyeRow+0.3)*px, 0.9*px, 0.6*px), glint)

	case weatherCloudy:
		// Stepped pixel cloud floating above the pet's head.
		cCol := graphics.RGBA(116, 152, 206, 235)
		p.FillRect(geometry.Rect(x0+4.5*px, y0-3.2*px, 7.5*px+pad, 1.3*px+pad), cCol)
		p.FillRect(geometry.Rect(x0+6.0*px, y0-4.3*px, 4.5*px+pad, 1.2*px+pad), cCol)

	case weatherFog:
		// Soft steel-blue pixel mist wisps near the feet.
		mist := graphics.RGBA(112, 140, 184, 210)
		p.FillRect(geometry.Rect(x0+1.5*px, y0+8.8*px, 11*px, 0.85*px), mist)
		p.FillRect(geometry.Rect(x0+4.0*px, y0+10.0*px, 10*px, 0.8*px), graphics.RGBA(112, 140, 184, 150))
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
