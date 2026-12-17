package main

import (
	"math"
	"strings"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
)

const (
	// The strip is split into two layers: Codex + TeamoRouter on top, and a
	// full-width Antigravity row below so none of its groups/buckets collide.
	dashQuotaSplitY float32 = 412
	dashQuotaHead0  float32 = 351
	dashQuotaHead1  float32 = 417
	dashQuotaRowTop float32 = 370
	dashQuotaRowBot float32 = 435
	dashQuotaStep   float32 = 17
	dashAntiRows    int     = 3

	// Typography scale for the quota strip. Headers stay compact; values are
	// large enough to read at a glance on the desktop widget.
	dashFontHead   float32 = 9.5
	dashFontLabel  float32 = 8.5
	dashFontBody   float32 = 9
	dashFontValue  float32 = 10
	dashFontPct    float32 = 11
	dashFontAmount float32 = 15
)

// dashQuotaBar draws a slim remaining-quota track tinted with the service's
// pixel-pet theme colour.
func dashQuotaBar(p gui.Painter, x, y, w, h float32, remaining float64, fill graphics.Color) {
	p.FillRoundRect(geometry.Rect(x, y, w, h), h/2, graphics.RGB(218, 230, 248))
	f := clamp01(remaining)
	if f <= 0 {
		return
	}
	p.FillRoundRect(geometry.Rect(x, y, w*float32(f), h), h/2, fill)
}

// paintDashQuota shows live Codex / TeamoRouter / Antigravity quota. It reuses
// the snapshots already fetched by loadData, so no extra network calls.
func (w *calendarWidget) paintDashQuota(p gui.Painter) {
	r := geometry.Rect(dashQuotaX, dashQuotaY, dashQuotaW, dashQuotaH)
	p.FillRoundRect(r, 10, graphics.RGBA(255, 255, 255, 164))
	p.DrawRoundRect(r, 10, 1, graphics.RGBA(198, 216, 242, 230))

	p.DrawLine(geometry.Point{X: dashQuotaX + 12, Y: dashQuotaSplitY},
		geometry.Point{X: dashQuotaX + dashQuotaW - 12, Y: dashQuotaSplitY}, 1, graphics.RGB(214, 226, 244))
	p.DrawLine(geometry.Point{X: dashQuotaX + 180, Y: dashQuotaY + 10},
		geometry.Point{X: dashQuotaX + 180, Y: dashQuotaSplitY - 10}, 1, graphics.RGB(214, 226, 244))

	w.paintDashCodexQuota(p, dashQuotaX+10, 166)
	w.paintDashTeamoQuota(p, dashQuotaX+190, 142)
	w.paintDashAntiQuota(p, dashQuotaX+10, 324)
}

func (w *calendarWidget) dashQuotaHeader(p gui.Painter, agent, textStr string, x, y, width float32) {
	now := time.Now()
	act := detectAgentActivity(now)
	running := act.isRunning(agent, now)
	var wt weatherData
	if w.model.tracker != nil {
		wt, _, _, _, _, _ = w.model.tracker.snapshot()
	}
	paintAgentMascot(p, agent, x+8, y+8, 17, running, mascotRunStep(now), classifyWeather(wt))
	text(p, textStr, x+21, y, width-21, 16, dashFontHead,
		typography.FontWeightSemibold, graphics.RGB(26, 46, 82), typography.TextAlignBegin)
}

func (w *calendarWidget) paintDashCodexQuota(p gui.Painter, x, width float32) {
	c := w.model.data.Codex
	heading := "CODEX"
	if c != nil && c.Plan != "" {
		heading += "  " + strings.ToUpper(c.Plan)
	}
	w.dashQuotaHeader(p, agentCodex, heading, x, dashQuotaHead0, width)

	if c == nil || !c.Available || c.Error != "" {
		msg := "unavailable"
		if c != nil && c.Error != "" {
			msg = c.Error
		}
		text(p, "STATUS", x, dashQuotaRowTop, 44, 16, dashFontLabel,
			typography.FontWeightMedium, graphics.RGB(98, 118, 150), typography.TextAlignBegin)
		text(p, msg, x, dashQuotaRowTop+dashQuotaStep, width, 16, dashFontBody,
			typography.FontWeightRegular, graphics.RGB(64, 84, 118), typography.TextAlignBegin)
		return
	}

	codexCol := agentQuotaColor(agentCodex)
	window := func(label string, win *CodexWindow, row float32) {
		if win == nil {
			return
		}
		remaining := (100 - win.UsedPercent) / 100
		text(p, label, x, row, 44, 16, dashFontLabel,
			typography.FontWeightMedium, graphics.RGB(98, 118, 150), typography.TextAlignBegin)
		dashQuotaBar(p, x+46, row+6, width-88, 5, remaining, codexCol)
		text(p, itoa(int(math.Round(remaining*100)))+"%", x+width-38, row, 38, 16, dashFontValue,
			typography.FontWeightSemibold, codexCol, typography.TextAlignEnd)
	}

	row := dashQuotaRowTop
	if c.Primary != nil {
		window(strings.Trim(windowSpan(c.Primary), "()"), c.Primary, row)
		row += dashQuotaStep
	}
	if c.Secondary != nil {
		window(strings.Trim(windowSpan(c.Secondary), "()"), c.Secondary, row)
		row += dashQuotaStep
	}
	if c.Credits != "" && row+16 <= dashQuotaSplitY {
		text(p, "CREDITS  "+c.Credits, x, row, width, 16, dashFontBody,
			typography.FontWeightSemibold, codexCol, typography.TextAlignBegin)
	}
}

func (w *calendarWidget) paintDashTeamoQuota(p gui.Painter, x, width float32) {
	w.dashQuotaHeader(p, agentTeamo, "TEAMOROUTER", x, dashQuotaHead0, width)
	bal := w.model.data.Balance
	// The amount keeps its emphasised size, but its 22px box ends before the
	// caption box starts, so the two baselines no longer collide.
	teamoCol := agentQuotaColor(agentTeamo)
	text(p, bal, x, dashQuotaRowTop, width-66, 22, dashFontAmount,
		typography.FontWeightBold, teamoCol, typography.TextAlignBegin)
	text(p, "可用余额", x, dashQuotaRowTop+dashQuotaStep+5, width, 16, dashFontBody,
		typography.FontWeightRegular, graphics.RGB(98, 118, 150), typography.TextAlignBegin)

	if q, ok := w.model.data.QuotaDays[w.model.data.TodayKey]; ok {
		text(p, "今日 "+itoa(int(math.Round(q.Usage*100)))+"%", x+width-66, dashQuotaRowTop+1,
			66, 20, dashFontPct, typography.FontWeightSemibold,
			teamoCol, typography.TextAlignEnd)
	}
}

func (w *calendarWidget) paintDashAntiQuota(p gui.Painter, x, width float32) {
	w.dashQuotaHeader(p, agentAnti, "ANTIGRAVITY", x, dashQuotaHead1, width)
	a := w.model.data.Anti
	if a == nil || !a.Available || a.Error != "" {
		msg := "not running"
		if a != nil && a.Error != "" {
			msg = a.Error
		}
		text(p, msg, x, dashQuotaRowBot, width, 16, dashFontBody,
			typography.FontWeightRegular, graphics.RGB(64, 84, 118), typography.TextAlignBegin)
		return
	}
	if len(a.Groups) == 0 {
		text(p, "no groups", x, dashQuotaRowBot, width, 16, 8.5,
			typography.FontWeightRegular, graphics.RGB(64, 84, 118), typography.TextAlignBegin)
		return
	}

	// Full-width rows: group name on the left, each quota window in its own
	// generous slot so "WEEK 100%" never gets clipped.
	antiCol := agentQuotaColor(agentAnti)
	for i, g := range a.Groups {
		if i >= dashAntiRows {
			break
		}
		y := dashQuotaRowBot + float32(i)*dashQuotaStep
		text(p, antiGroupName(g.Name), x, y, 82, 16, dashFontLabel,
			typography.FontWeightMedium, graphics.RGB(74, 96, 132), typography.TextAlignBegin)
		fx := x + 86
		for _, b := range g.Buckets {
			if fx+72 > x+width {
				break
			}
			s := b.Label + " " + itoa(int(math.Round(b.Remaining*100))) + "%"
			text(p, s, fx, y, 72, 16, dashFontValue,
				typography.FontWeightSemibold, antiCol, typography.TextAlignBegin)
			fx += 72
		}
	}
	if len(a.Groups) > dashAntiRows {
		text(p, "+"+itoa(len(a.Groups)-dashAntiRows)+" more", x+width-70, dashQuotaRowBot,
			70, 16, dashFontLabel, typography.FontWeightRegular,
			graphics.RGB(126, 136, 158), typography.TextAlignEnd)
	}
}
