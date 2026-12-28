package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
)

// ---- dashboard hit actions ----
const (
	hitDashRange  = 30
	hitDashBarMin = 1000 // 1000 + day index
	dashMaxDays   = 31
)

// ---- dashboard layout (design space) ----
const (
	dashLeft               float32 = 28
	dashRangeX, dashRangeY float32 = 28, 98
	dashRangeW, dashRangeH float32 = 344, 28

	dashTitleY    float32 = 138
	dashSubtitleY float32 = 158

	dashChartX, dashChartY float32 = 28, 178
	dashChartW, dashChartH float32 = 344, 160
	dashPlotLeftPad        float32 = 34
	dashPlotRightPad       float32 = 10
	dashPlotTopPad         float32 = 14
	dashPlotBottomPad      float32 = 30
	dashDotPitch           float32 = 6

	dashQuotaX, dashQuotaY float32 = 28, 346
	dashQuotaW, dashQuotaH float32 = 344, 142
)

// dashRangeNames are cycled by clicking the date-range pill. Only the two
// requested presets remain; index 1 (last 30 days) is the default.
var dashRangeNames = [2]string{"近 7 天", "近 30 天"}

// The stacked bars are split by service so each day's three contributions are
// directly visible. Model-family details move to the click tooltip.
var dashServiceOrder = []string{"TeamoRouter", "Codex", "Antigravity"}

var dashServiceColors = map[string]graphics.Color{
	"TeamoRouter": graphics.RGB(217, 104, 66), // Claude Crab coral
	"Codex":       graphics.RGB(74, 118, 188), // GPT Dragon steel-blue
	"Antigravity": graphics.RGB(136, 86, 214), // Gemini Cat lavender-violet
}

// Model-family colours are only used inside the click tooltip now.
var dashModelColors = map[string]graphics.Color{
	"Claude":   graphics.RGB(172, 72, 42),
	"GPT":      graphics.RGB(38, 46, 64),
	"Gemini":   graphics.RGB(20, 82, 204),
	"Kimi":     graphics.RGB(94, 56, 178),
	"DeepSeek": graphics.RGB(12, 114, 118),
	"Other":    graphics.RGB(78, 92, 116),
}

// modelFamily collapses the many concrete model names into the legend groups.
func modelFamily(name string) string {
	m := strings.ToLower(name)
	switch {
	case strings.Contains(m, "claude"):
		return "Claude"
	case strings.Contains(m, "gpt"), strings.Contains(m, "openai"), strings.Contains(m, "codex"):
		return "GPT"
	case strings.Contains(m, "gemini"):
		return "Gemini"
	case strings.Contains(m, "kimi"), strings.Contains(m, "moonshot"):
		return "Kimi"
	case strings.Contains(m, "deepseek"):
		return "DeepSeek"
	default:
		return "Other"
	}
}

// dashNiceMax picks a readable ceiling. A 10M floor keeps bars visible on
// quiet days; the scale grows through 100M and beyond when usage spikes.
func dashNiceMax(v int64) int64 {
	steps := []int64{
		10_000_000, 25_000_000, 50_000_000, 100_000_000,
		200_000_000, 500_000_000, 1_000_000_000,
	}
	for _, s := range steps {
		if v <= s {
			return s
		}
	}
	return ((v + 499_999_999) / 500_000_000) * 500_000_000
}

type dashService struct {
	Name  string
	Color graphics.Color
	Total int64
}

type dashDay struct {
	Key                            string
	Label                          string
	In, Out, CacheRead, CacheWrite int64
	Total                          int64
	Services                       map[string]ServiceUsage
}

type dashData struct {
	Days                           []dashDay
	From, To                       string
	In, Out, CacheRead, CacheWrite int64
	MaxDaily                       int64
	YMax                           int64
	Services                       []dashService
	PeakDate                       string
	AvgDaily                       int64
}

func dashStart(today time.Time, idx int) time.Time {
	if idx <= 0 {
		return today.AddDate(0, 0, -6)
	}
	return today.AddDate(0, 0, -29)
}

// buildDashData flattens the monthly aggregates into the contiguous date
// range selected by the user. Days with no TeamoRouter traffic are kept as
// zero columns so the X axis stays evenly spaced.
func buildDashData(d *AppData, idx int) dashData {
	today := time.Now().In(time.Local)
	out := dashData{From: dashStart(today, idx).Format("2006-01-02"), To: today.Format("2006-01-02")}
	if d == nil {
		out.YMax = dashNiceMax(0)
		return out
	}

	byKey := map[string]*DayData{}
	for i := range d.Months {
		for j := range d.Months[i].Days {
			dd := &d.Months[i].Days[j]
			byKey[dd.Key] = dd
		}
	}

	serviceTotals := map[string]int64{}
	var dailySum int64
	for day := dashStart(today, idx); !day.After(today); day = day.AddDate(0, 0, 1) {
		key := day.Format("2006-01-02")
		row := dashDay{Key: key, Label: day.Format("01-02"), Services: map[string]ServiceUsage{}}
		if sd := d.ServiceDays[key]; sd != nil {
			perService := []struct {
				name string
				u    ServiceUsage
			}{
				{"TeamoRouter", sd.Teamo},
				{"Codex", sd.Codex},
				{"Antigravity", sd.Anti},
			}
			for _, svc := range perService {
				if svc.u.Total() <= 0 {
					continue
				}
				row.Services[svc.name] = svc.u
				row.In += svc.u.In
				row.Out += svc.u.Out
				row.CacheRead += svc.u.CacheRead
				row.CacheWrite += svc.u.CacheWrite
				row.Total += svc.u.Total()
				serviceTotals[svc.name] += svc.u.Total()
			}
		} else if dd := byKey[key]; dd != nil {
			// Fallback for callers that only supply monthly aggregates.
			u := ServiceUsage{
				In: dd.In, Out: dd.Out, CacheRead: dd.CacheRead,
				CacheWrite: dd.CacheWrite, Reasoning: dd.ReasoningTotal(), Models: dd.Models,
			}
			if u.Total() > 0 {
				row.Services["TeamoRouter"] = u
				row.In, row.Out = u.In, u.Out
				row.CacheRead, row.CacheWrite = u.CacheRead, u.CacheWrite
				row.Total = u.Total()
				serviceTotals["TeamoRouter"] += u.Total()
			}
		}
		out.Days = append(out.Days, row)
		out.In += row.In
		out.Out += row.Out
		out.CacheRead += row.CacheRead
		out.CacheWrite += row.CacheWrite
		dailySum += row.Total
		if row.Total > out.MaxDaily {
			out.MaxDaily = row.Total
			out.PeakDate = row.Label
		}
	}

	out.YMax = dashNiceMax(out.MaxDaily)
	if n := len(out.Days); n > 0 {
		out.AvgDaily = dailySum / int64(n)
	}
	for _, name := range dashServiceOrder {
		if v := serviceTotals[name]; v > 0 {
			out.Services = append(out.Services, dashService{Name: name, Color: dashServiceColors[name], Total: v})
		}
	}
	if len(out.Services) == 0 {
		for _, name := range dashServiceOrder {
			out.Services = append(out.Services, dashService{Name: name, Color: dashServiceColors[name]})
		}
	}
	return out
}

// ReasoningTotal sums the reasoning component of a day's models, which is not
// stored directly on DayData. It is included in the stacked-bar height but not
// in the four headline cards (the spec asks for exactly those four fields).
func (d DayData) ReasoningTotal() int64 {
	var n int64
	for _, mo := range d.Models {
		n += mo.Reasoning
	}
	return n
}

func dashFormatLabel(idx int) string {
	return fmt.Sprintf("%s 至 %s · %s", dashShortDate(dashStart(time.Now(), idx)), time.Now().Format("2006-01-02"), dashRangeNames[idx])
}

func dashShortDate(t time.Time) string { return t.Format("2006-01-02") }

func dashAxisLabel(v int64) string {
	if v == 0 {
		return "0"
	}
	m := float64(v) / 1e6
	if m >= 10 {
		return fmt.Sprintf("%.0fM", m)
	}
	return fmt.Sprintf("%.1fM", m)
}

func dashHitTest(w *calendarWidget, dp geometry.Point) int {
	if pointInRect(dp, dashRangeX, dashRangeY, dashRangeW, dashRangeH) {
		return hitDashRange
	}
	for i, r := range w.dashBars {
		if pointInRect(dp, r.X, r.Y, r.Width, r.Height) {
			return hitDashBarMin + i
		}
	}
	return hitNone
}

func (w *calendarWidget) paintDashHeader(p gui.Painter) {
	m := w.model
	p.FillEllipse(geometry.Point{X: contentX + 1, Y: 30}, 2.8, 2.8, graphics.RGB(37, 112, 232))
	text(p, "AGENTCALENDAR", contentX+8, 20, 86, 20, 7.5,
		typography.FontWeightSemibold, graphics.RGB(74, 96, 134), typography.TextAlignBegin)
	w.paintTabs(p)
	text(p, "TOKEN ANALYTICS", contentX, 52, 230, 28, 16,
		typography.FontWeightSemibold, graphics.RGB(20, 34, 62), typography.TextAlignBegin)
	if m.refreshing {
		text(p, "刷新中...", 250, 52, 122, 28, 8.5,
			typography.FontWeightMedium, graphics.RGB(37, 112, 232), typography.TextAlignEnd)
	} else if !m.lastRefresh.IsZero() {
		text(p, "更新 "+m.lastRefresh.Format("15:04:05"), 250, 52, 122, 28, 8.5,
			typography.FontWeightRegular, graphics.RGB(116, 134, 164), typography.TextAlignEnd)
	}
	w.paintLabButton(p)
	w.paintMiniButton(p)
	w.paintRefresh(p)
	w.paintLock(p)
	w.paintZoomControls(p)
	p.DrawLine(geometry.Point{X: contentX, Y: 90}, geometry.Point{X: 372, Y: 90}, 1, graphics.RGBA(210, 224, 244, 255))
}

func (w *calendarWidget) paintDashboard(p gui.Painter) {
	m := w.model
	d := buildDashData(m.data, m.dashRange)
	w.dashBars = w.dashBars[:0]

	// Clickable date range is the only filter left in the top bar.
	rangeBg := graphics.RGBA(234, 242, 254, 220)
	if w.hover == hitDashRange {
		rangeBg = graphics.RGBA(214, 230, 252, 240)
	}
	p.FillRoundRect(geometry.Rect(dashRangeX, dashRangeY, dashRangeW, dashRangeH), 8, rangeBg)
	p.DrawRoundRect(geometry.Rect(dashRangeX, dashRangeY, dashRangeW, dashRangeH), 8, 1, graphics.RGBA(198, 216, 242, 220))
	text(p, dashFormatLabel(m.dashRange), dashRangeX+10, dashRangeY, dashRangeW-20, dashRangeH, 10,
		typography.FontWeightMedium, graphics.RGB(32, 52, 86), typography.TextAlignBegin)
	text(p, "‹  ›", dashRangeX+dashRangeW-40, dashRangeY, 30, dashRangeH, 12,
		typography.FontWeightSemibold, graphics.RGB(37, 112, 232), typography.TextAlignCenter)

	// Chart heading and legend. Bars are split by service; model families are
	// available in the click tooltip.
	text(p, "TOKEN 用量", dashLeft, dashTitleY, 170, 18, 13,
		typography.FontWeightBold, graphics.RGB(20, 34, 62), typography.TextAlignBegin)
	text(p, "按服务拆分的每日 token 用量", dashLeft, dashSubtitleY, 180, 14, 8,
		typography.FontWeightRegular, graphics.RGB(108, 126, 156), typography.TextAlignBegin)
	w.paintDashLegend(p, d)

	w.paintDashChart(p, d)
	w.paintDashQuota(p)
}

func (w *calendarWidget) paintDashLegend(p gui.Painter, d dashData) {
	for i, s := range d.Services {
		if i >= 3 {
			break
		}
		x := 204 + float32(i%2)*88
		y := dashTitleY + float32(i/2)*18
		p.FillRect(geometry.Rect(x, y+5, 7, 7), s.Color)
		text(p, s.Name, x+11, y, 69, 16, 8,
			typography.FontWeightMedium, graphics.RGB(68, 86, 118), typography.TextAlignBegin)
	}
}

func (w *calendarWidget) paintDashChart(p gui.Painter, d dashData) {
	px, py, pw, ph := dashChartX, dashChartY, dashChartW, dashChartH
	p.FillRoundRect(geometry.Rect(px, py, pw, ph), 10, graphics.RGBA(244, 248, 255, 162))
	p.DrawRoundRect(geometry.Rect(px, py, pw, ph), 10, 1, graphics.RGBA(198, 216, 242, 230))

	left := px + dashPlotLeftPad
	right := px + pw - dashPlotRightPad
	top := py + dashPlotTopPad
	bottom := py + ph - dashPlotBottomPad
	plotW := right - left
	plotH := bottom - top

	// Subtle dot grid and guide lines tuned for the white-blue surface.
	for gy := top; gy <= bottom; gy += 10 {
		for gx := left; gx <= right; gx += 10 {
			p.FillRect(geometry.Rect(gx, gy, 1.2, 1.2), graphics.RGB(198, 214, 238))
		}
	}

	// Y ticks: 0, 25%, 50%, 75%, 100% of the chosen ceiling.
	for i := 0; i <= 4; i++ {
		y := bottom - plotH*float32(i)/4
		p.DrawLine(geometry.Point{X: left, Y: y}, geometry.Point{X: right, Y: y}, 1, graphics.RGB(214, 226, 244))
		label := dashAxisLabel(int64(float64(d.YMax) * float64(i) / 4))
		text(p, label, px+2, y-6, dashPlotLeftPad-5, 12, 7.5,
			typography.FontWeightRegular, graphics.RGB(98, 118, 150), typography.TextAlignEnd)
	}

	n := len(d.Days)
	if n == 0 {
		return
	}
	colW := plotW / float32(n)
	dot := 5
	if colW < 12 {
		dot = 3
	}
	rows := int(plotH / dashDotPitch)
	if rows < 1 {
		rows = 1
	}

	for i, day := range d.Days {
		cx := left + colW*(float32(i)+0.5)
		colX := float32(math.Round(float64(left + colW*float32(i))))
		colRight := float32(math.Round(float64(left + colW*float32(i+1))))
		colWpx := colRight - colX
		dotX := float32(int(math.Round(float64(cx))) - dot/2)
		w.dashBars = append(w.dashBars, geometry.Rectangle{X: colX, Y: top, Width: colWpx, Height: plotH})

		if w.hover == hitDashBarMin+i {
			p.FillRect(geometry.Rect(colX, top, colWpx, plotH),
				graphics.RGBA(212, 229, 252, 180))
		}
		if day.Total <= 0 || d.YMax <= 0 {
			continue
		}
		dots := int(math.Ceil(float64(day.Total) / float64(d.YMax) * float64(rows)))
		if dots > rows {
			dots = rows
		}
		if dots < 1 {
			dots = 1
		}

		// Allocate dots per service from the bottom up. Every service with a
		// nonzero token count gets at least one dot, so a small TeamoRouter
		// contribution stays visible next to much larger Codex/Antigravity
		// totals instead of disappearing through rounding.
		counts := make(map[string]int, len(dashServiceOrder))
		allocated := 0
		for _, name := range dashServiceOrder {
			u, ok := day.Services[name]
			if !ok || u.Total() <= 0 {
				continue
			}
			c := int(math.Round(float64(u.Total()) / float64(day.Total) * float64(dots)))
			if c < 1 {
				c = 1
			}
			counts[name] = c
			allocated += c
		}
		if len(counts) == 0 {
			continue
		}
		for allocated > dots {
			pick := ""
			for _, name := range dashServiceOrder {
				if counts[name] > 1 && (pick == "" || counts[name] > counts[pick]) {
					pick = name
				}
			}
			if pick == "" {
				break
			}
			counts[pick]--
			allocated--
		}
		for allocated < dots {
			pick := ""
			best := int64(-1)
			for _, name := range dashServiceOrder {
				if v := day.Services[name].Total(); counts[name] > 0 && v > best {
					pick, best = name, v
				}
			}
			if pick == "" {
				break
			}
			counts[pick]++
			allocated++
		}
		r := 0
		for _, name := range dashServiceOrder {
			for i := 0; i < counts[name] && r < dots; i++ {
				y := bottom - float32(r+1)*dashDotPitch + 1
				p.FillRect(geometry.Rect(dotX, y, float32(dot), float32(dot)), dashServiceColors[name])
				r++
			}
		}
	}

	// X labels: every day for short ranges, every third day for 30 days.
	labelStep := 1
	if n > 18 {
		labelStep = 3
	}
	for i, day := range d.Days {
		if i%labelStep != 0 && i != n-1 {
			continue
		}
		label := day.Label[3:] // day-of-month only
		if labelStep == 1 && colW > 18 {
			label = day.Label
		}
		cx := left + colW*(float32(i)+0.5)
		text(p, label, cx-colW/2, bottom+3, colW, 13, 7.5,
			typography.FontWeightRegular, graphics.RGB(98, 118, 150), typography.TextAlignCenter)
	}

	w.paintDashTooltip(p, d)
}

// dashTooltipHeight is the height of the click tooltip for the given number of
// service and detailed model rows. Kept separate so the layout can be range-checked.
func dashTooltipHeight(serviceRows, modelRows int) float32 {
	return 56 + float32(serviceRows+modelRows)*12.5
}

func (w *calendarWidget) paintDashTooltip(p gui.Painter, d dashData) {
	idx := -1
	if w.dashTip >= 0 && w.dashTip < len(d.Days) {
		idx = w.dashTip
	} else if w.hover >= hitDashBarMin && w.hover-hitDashBarMin < len(d.Days) {
		idx = w.hover - hitDashBarMin
	}
	if idx < 0 {
		return
	}
	day := d.Days[idx]

	// Aggregate by exact concrete model name across all services for this day.
	models := map[string]int64{}
	for _, u := range day.Services {
		for _, mo := range u.Models {
			name := strings.TrimSpace(mo.Name)
			if name == "" {
				continue
			}
			models[name] += mo.Tokens
		}
	}
	pairs := make([]dashPair, 0, len(models))
	for name, v := range models {
		if v > 0 {
			pairs = append(pairs, dashPair{name, v})
		}
	}
	sortPairs(pairs)
	if len(pairs) > 4 {
		pairs = pairs[:4]
	}
	serviceRows := 0
	for _, name := range dashServiceOrder {
		if u, ok := day.Services[name]; ok && u.Total() > 0 {
			serviceRows++
		}
	}

	const tw float32 = 212
	th := dashTooltipHeight(serviceRows, len(pairs))
	plotW := dashChartW - dashPlotLeftPad - dashPlotRightPad
	colW := plotW / float32(len(d.Days))
	cx := dashChartX + dashPlotLeftPad + colW*(float32(idx)+0.5)
	px := cx - tw/2
	py := dashChartY + 10
	rightEdge := dashChartX + dashChartW - 6
	leftEdge := dashChartX + 6
	if px+tw > rightEdge {
		px = rightEdge - tw
	}
	if px < leftEdge {
		px = leftEdge
	}
	if py+th > dashChartY+dashChartH-6 {
		py = dashChartY + dashChartH - 6 - th
	}
	if py < dashChartY+4 {
		py = dashChartY + 4
	}

	p.FillRoundRect(geometry.Rect(px, py, tw, th), 7, graphics.RGBA(255, 255, 255, 250))
	p.DrawRoundRect(geometry.Rect(px, py, tw, th), 7, 1, graphics.RGB(72, 140, 240))
	text(p, day.Key, px+9, py+4, tw-18, 12, 8.8,
		typography.FontWeightSemibold, graphics.RGB(42, 64, 102), typography.TextAlignBegin)
	text(p, "总计 "+formatTokens(day.Total), px+9, py+17, tw-18, 12, 9,
		typography.FontWeightBold, graphics.RGB(20, 34, 62), typography.TextAlignBegin)

	// Service split first, then the detailed concrete models behind those tokens.
	row := py + 31
	for _, name := range dashServiceOrder {
		u, ok := day.Services[name]
		if !ok || u.Total() <= 0 {
			continue
		}
		p.FillRect(geometry.Rect(px+10, row+3, 6, 6), dashServiceColors[name])
		text(p, name, px+20, row, 92, 12, 8,
			typography.FontWeightRegular, graphics.RGB(68, 86, 118), typography.TextAlignBegin)
		text(p, formatTokens(u.Total()), px+114, row, tw-123, 12, 8,
			typography.FontWeightMedium, graphics.RGB(20, 34, 62), typography.TextAlignEnd)
		row += 12.5
	}

	row += 4
	p.DrawLine(geometry.Point{X: px + 9, Y: row}, geometry.Point{X: px + tw - 9, Y: row},
		1, graphics.RGB(214, 226, 244))
	row += 3.5
	text(p, "详细模型", px+9, row, tw-18, 12, 7.8,
		typography.FontWeightMedium, graphics.RGB(108, 126, 156), typography.TextAlignBegin)
	row += 13
	for _, pr := range pairs {
		p.FillRect(geometry.Rect(px+10, row+3, 6, 6), dashModelColors[modelFamily(pr.name)])
		text(p, pr.name, px+20, row, 128, 12, 7.8,
			typography.FontWeightRegular, graphics.RGB(68, 86, 118), typography.TextAlignBegin)
		text(p, formatTokens(pr.v), px+150, row, tw-159, 12, 7.8,
			typography.FontWeightMedium, graphics.RGB(20, 34, 62), typography.TextAlignEnd)
		row += 12.5
	}
}

type dashPair struct {
	name string
	v    int64
}

func sortPairs(ps []dashPair) {
	for i := 1; i < len(ps); i++ {
		for j := i; j > 0 && ps[j].v > ps[j-1].v; j-- {
			ps[j], ps[j-1] = ps[j-1], ps[j]
		}
	}
}
