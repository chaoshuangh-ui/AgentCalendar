package main

import (
	"fmt"
	"image/color"
	"math"
	"sort"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/platform/events"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/platform/windows/sdk/winapi"
)

// ---- panel hit actions (kept separate from calendar's hit* constants) ----
const (
	hitTabCal      = 20
	hitTabPanel    = 21
	hitTodoInput   = 22
	hitWorkGoal    = 23
	hitWorkPill    = 24
	hitDeadlineAdd = 25
	hitWorkPoint   = 600 // 600..606 = the seven chart points
	hitTodoToggle  = 700 // 700+i
	hitDeadlineDel = 800 // 800+i
	hitTodoDel     = 900 // 900+i
	workPointCount = 7
)

// ---- panel layout constants (design space) ----
const (
	// Compact two-tab switcher leaving room for the mini-collapse and right controls.
	tabCalX, tabPanelX float32 = 132, 176
	tabY, tabW, tabH   float32 = 20, 40, 20

	// The scrollable content region sits between the fixed header and the
	// Panel scrollable viewport fills the space below the header down to the card margin.
	panelContentTop    float32 = 94
	panelContentBottom float32 = 504
	panelViewH         float32 = panelContentBottom - panelContentTop
	panelScrollStep    float32 = 40

	weatherCardX, weatherCardY float32 = 28, 112
	weatherCardW, weatherCardH float32 = 344, 68

	workCardX, workCardY float32 = 28, 206
	workCardW, workCardH float32 = 344, 152

	deadlineSectionY float32 = workCardY + workCardH + 8
	deadlineCardX    float32 = 28
	deadlineCardY    float32 = deadlineSectionY + 18
	deadlineCardW    float32 = 344
	deadlineRowH     float32 = 24
	deadlineLineH    float32 = 17
	deadlineTextSize float32 = 11
	deadlineTextW    float32 = 222
	deadlineMinCardH float32 = 34
	deadlineDelX     float32 = 356

	todoCardX    float32 = 28
	todoCardW    float32 = 344
	todoMinCardH float32 = 100

	todoRowH     float32 = 20
	todoCheckX   float32 = 46
	todoDelX     float32 = 356
	todoTextSize float32 = 11
	todoTextW            = todoDelX - todoCheckX - 40 // width available to memo text

	// A slim scrollbar in the right margin is a passive position indicator;
	// scrolling itself is done with the mouse wheel.
	scrollBarX      float32 = 383 // thumb centre
	scrollTrackW    float32 = 3
	scrollThumbW    float32 = 8
	scrollThumbMinH float32 = 28
)

func deadlineTextLineCount(s string) int {
	if s == "" || gui.App == nil || gui.App.Typography() == nil {
		return 1
	}
	tl, err := gui.App.Typography().NewTextLayout(s, typography.TextFormat{
		Font:      typography.FontInfo{Family: "Segoe UI", Size: deadlineTextSize, Weight: typography.FontWeightRegular},
		WrapMode:  typography.WrapWordChar,
		TextAlign: typography.TextAlignBegin,
	}, deadlineTextW, 1e4)
	if err != nil {
		return 1
	}
	defer tl.Destroy()
	lines, _ := tl.MeasureMetrics()
	if len(lines) == 0 {
		return 1
	}
	return len(lines)
}

func deadlineRowHeight(s string) float32 {
	n := deadlineTextLineCount(s)
	if n <= 1 {
		return deadlineRowH
	}
	return float32(n)*deadlineLineH + 10
}

func computeDeadlineRows(items []deadlineItem) todoRowLayout {
	r := todoRowLayout{
		tops:    make([]float32, len(items)),
		heights: make([]float32, len(items)),
	}
	rowStart := deadlineCardY + 6
	y := rowStart
	for i, it := range items {
		h := deadlineRowHeight(it.Title)
		r.tops[i] = y
		r.heights[i] = h
		y += h
	}
	r.total = y - rowStart
	return r
}

func deadlineCardHeight(items []deadlineItem) float32 {
	if len(items) == 0 {
		return deadlineMinCardH
	}
	return computeDeadlineRows(items).total + 12
}

func todoSectionY(deadlines []deadlineItem) float32 {
	return deadlineCardY + deadlineCardHeight(deadlines) + 8
}

func todoCardTop(deadlines []deadlineItem) float32 {
	return todoSectionY(deadlines) + 18
}

// todoTextLineCount measures how many wrapped lines a memo needs in the todo
// text column. WrapWordChar breaks CJK text (which has no spaces) as well as
// long Latin words, so no content can run past the column edge.
func todoTextLineCount(s string) int {
	if s == "" || gui.App == nil || gui.App.Typography() == nil {
		return 1
	}
	tl, err := gui.App.Typography().NewTextLayout(s, typography.TextFormat{
		Font:      typography.FontInfo{Family: "Segoe UI", Size: todoTextSize, Weight: typography.FontWeightRegular},
		WrapMode:  typography.WrapWordChar,
		TextAlign: typography.TextAlignBegin,
	}, todoTextW, 1e4)
	if err != nil {
		return 1
	}
	defer tl.Destroy()
	lines, _ := tl.MeasureMetrics()
	if len(lines) == 0 {
		return 1
	}
	return len(lines)
}

// todoRowHeight is the height of one memo row: one line per wrapped line.
func todoRowHeight(s string) float32 {
	return float32(todoTextLineCount(s)) * todoRowH
}

// todoRowLayout caches the vertical geometry of every memo row so that card
// height, hit-testing and painting all agree on the same wrapped positions.
type todoRowLayout struct {
	tops    []float32
	heights []float32
	total   float32
}

func computeTodoRows(items []todoItem, cardTop float32) todoRowLayout {
	r := todoRowLayout{
		tops:    make([]float32, len(items)),
		heights: make([]float32, len(items)),
	}
	rowStart := cardTop + 6
	y := rowStart
	for i, it := range items {
		h := todoRowHeight(it.Text)
		r.tops[i] = y
		r.heights[i] = h
		y += h
	}
	r.total = y - rowStart
	return r
}

func todoRowCenterY(rows todoRowLayout, i int) float32 {
	return rows.tops[i] + rows.heights[i]/2
}

// todoCardHeightFromRows grows the card to fit every wrapped memo line so the
// whole list can be revealed by scrolling instead of overflowing the card.
func todoCardHeightFromRows(rows todoRowLayout) float32 {
	h := float32(22) + rows.total
	if h < todoMinCardH {
		h = todoMinCardH
	}
	return h
}

func todoCardHeight(items []todoItem, cardTop float32) float32 {
	return todoCardHeightFromRows(computeTodoRows(items, cardTop))
}

// clampPanelScroll keeps the scroll offset inside the content that currently
// exists. Deleting tasks shrinks the content and can otherwise leave the panel
// translated far past its real bottom.
func (w *calendarWidget) clampPanelScroll() {
	max := w.maxPanelScroll()
	if w.panelScroll < 0 {
		w.panelScroll = 0
	} else if w.panelScroll > max {
		w.panelScroll = max
	}
}

// panelHitTest resolves clicks on the daily panel page. Content coordinates
// are shifted back by the current scroll offset before hit-testing.
func (w *calendarWidget) panelHitTest(p geometry.Point) int {
	w.clampPanelScroll()
	cp := geometry.Point{X: p.X, Y: p.Y + w.panelScroll}
	m := w.model

	// Work goal cycle button (right side of WORK TIME section header).
	if pointInRect(cp, 210, 184, 166, 20) {
		return hitWorkGoal
	}
	// Work status / sedentary reminder pill.
	if pointInRect(cp, workCardX+workCardW-104, workCardY+20, 88, 24) {
		return hitWorkPill
	}

	// Chart points: a small hover/click target around each plotted value.
	for i := 0; i < workPointCount; i++ {
		if pointInCircle(cp, w.workPoints[i].X, w.workPoints[i].Y, 9) {
			return hitWorkPoint + i
		}
	}

	// Deadlines add button and per-row delete circles.
	if pointInRect(cp, 316, deadlineSectionY-2, 58, 18) {
		return hitDeadlineAdd
	}
	dls := m.panel.deadlines()
	dlRows := computeDeadlineRows(dls)
	for i := range dls {
		cy := todoRowCenterY(dlRows, i)
		if pointInCircle(cp, deadlineDelX, cy, 9) {
			return hitDeadlineDel + i
		}
	}

	if pointInRect(cp, 316, todoSectionY(dls)-2, 58, 18) {
		return hitTodoInput
	}
	today := time.Now().Format("2006-01-02")
	items := m.panel.todayTodos(today)
	rows := computeTodoRows(items, todoCardTop(dls))
	for i := range items {
		cy := todoRowCenterY(rows, i)
		if pointInCircle(cp, todoCheckX, cy, 9) {
			return hitTodoToggle + i
		}
		if pointInCircle(cp, todoDelX, cy, 9) {
			return hitTodoDel + i
		}
	}
	return hitNone
}

// maxPanelScroll is the distance needed to reveal the bottom of the content.
func (w *calendarWidget) maxPanelScroll() float32 {
	today := time.Now().Format("2006-01-02")
	dls := w.model.panel.deadlines()
	items := w.model.panel.todayTodos(today)
	cardTop := todoCardTop(dls)
	max := cardTop + todoCardHeight(items, cardTop) - panelContentBottom
	if max < 0 {
		return 0
	}
	return max
}

// panelContentHeight is the full height of the scrollable content surface.
func (w *calendarWidget) panelContentHeight() float32 {
	today := time.Now().Format("2006-01-02")
	dls := w.model.panel.deadlines()
	items := w.model.panel.todayTodos(today)
	cardTop := todoCardTop(dls)
	h := cardTop + todoCardHeight(items, cardTop) - panelContentTop
	if h < panelViewH {
		return panelViewH
	}
	return h
}

// scrollThumbRect returns the thumb in design space. A zero-width rectangle
// means there is nothing to scroll, so the scrollbar is hidden entirely.
func (w *calendarWidget) scrollThumbRect() geometry.Rectangle {
	w.clampPanelScroll()
	max := w.maxPanelScroll()
	if max <= 0 {
		return geometry.Rectangle{}
	}
	thumbH := panelViewH * panelViewH / w.panelContentHeight()
	if thumbH < scrollThumbMinH {
		thumbH = scrollThumbMinH
	}
	travel := panelViewH - thumbH
	y := panelContentTop
	if travel > 0 {
		y += w.panelScroll / max * travel
	}
	return geometry.Rect(scrollBarX-scrollThumbW/2, y, scrollThumbW, thumbH)
}

// paintPanel draws the whole daily panel page. The header and input bar are
// fixed inside the scaled canvas; everything in between scrolls vertically.
func (w *calendarWidget) paintPanel(p gui.Painter) {
	m := w.model
	w.clampPanelScroll()
	w.paintPanelHeader(p)

	weather, sec, hist, buckets, _, idle := m.tracker.snapshot()
	w.workBuckets = buckets

	// SetClipRect works in widget-local DIP, while painting uses the design
	// space. The widget is resized with zoom, so scaleK already includes it.
	p.Save()
	p.SetClipRect(geometry.Rect(0, panelContentTop*w.scaleK, winW*w.scaleK, panelViewH*w.scaleK))
	p.SetTransform(geometry.Scale(w.scaleK, w.scaleK).Translate(0, -w.panelScroll))
	w.paintWeather(p, weather)
	w.paintWork(p, sec, hist, idle)
	w.paintDeadlines(p)
	w.paintTodos(p)
	p.Restore()

	// Fixed layers drawn after the clipped content.
	w.paintScrollControls(p)
	w.paintWorkTooltip(p)
}

func (w *calendarWidget) paintPanelHeader(p gui.Painter) {
	p.FillEllipse(geometry.Point{X: contentX + 3, Y: 30}, 3, 3, graphics.RGB(37, 112, 232))
	text(p, "DESK", contentX+12, 20, 80, 20, 8,
		typography.FontWeightSemibold, graphics.RGB(74, 96, 134), typography.TextAlignBegin)

	now := time.Now()
	dateLabel := itoa(int(now.Month())) + "月" + itoa(now.Day()) + "日  周" + shortWeekday(now)
	text(p, dateLabel, contentX, 52, 280, 28, 16,
		typography.FontWeightSemibold, graphics.RGB(20, 34, 62), typography.TextAlignBegin)

	w.paintTabs(p)
	w.paintLabButton(p)
	w.paintMiniButton(p)
	w.paintRefresh(p)
	w.paintLock(p)
	w.paintZoomControls(p)
	p.DrawLine(geometry.Point{X: contentX, Y: 90}, geometry.Point{X: 372, Y: 90}, 1, graphics.RGBA(210, 224, 244, 255))
}

// paintTabs draws the page switcher.
func (w *calendarWidget) paintTabs(p gui.Painter) {
	m := w.model
	for _, b := range []struct {
		x     float32
		label string
		page  int
	}{
		{tabCalX, "API", 0},
		{tabPanelX, "PNL", 1},
	} {
		active := m.page == b.page
		bg := graphics.RGBA(230, 239, 252, 255)
		fg := graphics.RGB(64, 86, 126)
		if active {
			bg = graphics.RGBA(37, 112, 232, 255)
			fg = graphics.RGB(255, 255, 255)
		} else if (b.page == 0 && w.hover == hitTabCal) || (b.page == 1 && w.hover == hitTabPanel) {
			bg = graphics.RGBA(206, 224, 250, 255)
		}
		p.FillRoundRect(geometry.Rect(b.x, tabY, tabW, tabH), 8, bg)
		text(p, b.label, b.x, tabY, tabW, tabH, 10,
			typography.FontWeightSemibold, fg, typography.TextAlignCenter)
	}
}

// paintLock is the shared lock toggle, also used by the calendar header.
func (w *calendarWidget) paintLock(p gui.Painter) {
	m := w.model
	lockBg := graphics.RGBA(230, 239, 252, 255)
	if w.hover == hitLock {
		lockBg = graphics.RGBA(206, 224, 250, 255)
	}
	if m.locked {
		lockBg = graphics.RGBA(37, 112, 232, 255)
	}
	p.FillEllipse(geometry.Point{X: lockX, Y: lockY}, lockR, lockR, lockBg)
	lockCol := graphics.RGB(64, 88, 132)
	if m.locked {
		lockCol = graphics.RGB(255, 255, 255)
	}
	sw := float32(1.6)
	if m.locked {
		p.DrawLine(geometry.Point{X: lockX - 3, Y: lockY - 2}, geometry.Point{X: lockX - 3, Y: lockY - 6}, sw, lockCol)
		p.DrawLine(geometry.Point{X: lockX - 3, Y: lockY - 6}, geometry.Point{X: lockX + 3, Y: lockY - 6}, sw, lockCol)
		p.DrawLine(geometry.Point{X: lockX + 3, Y: lockY - 6}, geometry.Point{X: lockX + 3, Y: lockY - 2}, sw, lockCol)
	} else {
		p.DrawLine(geometry.Point{X: lockX - 3, Y: lockY - 2}, geometry.Point{X: lockX - 3, Y: lockY - 6}, sw, lockCol)
		p.DrawLine(geometry.Point{X: lockX - 3, Y: lockY - 6}, geometry.Point{X: lockX + 2, Y: lockY - 6}, sw, lockCol)
	}
	p.FillRoundRect(geometry.Rect(lockX-5, lockY-2, 10, 8), 2, lockCol)
}

// paintRefresh draws the shared manual-refresh button.
func (w *calendarWidget) paintRefresh(p gui.Painter) {
	m := w.model
	active := w.hover == hitRefresh || m.refreshing
	bg := graphics.RGBA(230, 239, 252, 255)
	if active {
		bg = graphics.RGBA(206, 224, 250, 255)
	}
	p.FillEllipse(geometry.Point{X: refreshX, Y: refreshY}, refreshR, refreshR, bg)

	col := graphics.RGB(64, 88, 132)
	if active {
		col = graphics.RGB(28, 92, 212)
	}
	if m.refreshing {
		col = graphics.RGB(37, 112, 232)
	}

	// Circular arrow drawn as short strokes (280° arc with a top gap) plus an
	// arrowhead, so it does not depend on a glyph being present in the font.
	const (
		start = 300.0 // upper-right
		end   = 580.0 // 580-360 = 220°, upper-left
		step  = 20.0
		r     = float32(4.6)
	)
	pt := func(deg float64) geometry.Point {
		rad := deg * math.Pi / 180
		return geometry.Point{
			X: refreshX + r*float32(math.Cos(rad)),
			Y: refreshY + r*float32(math.Sin(rad)),
		}
	}
	var prev geometry.Point
	for a := start; a <= end; a += step {
		cur := pt(a)
		if a > start {
			p.DrawLine(prev, cur, 1.7, col)
		}
		prev = cur
	}
	rad := end * math.Pi / 180
	tip := pt(end)
	tx, ty := float32(-math.Sin(rad)), float32(math.Cos(rad)) // travel direction
	nx, ny := float32(math.Cos(rad)), float32(math.Sin(rad))  // radial
	back := func(sign float32) geometry.Point {
		return geometry.Point{
			X: tip.X - 3.4*(0.82*tx+sign*0.57*nx),
			Y: tip.Y - 3.4*(0.82*ty+sign*0.57*ny),
		}
	}
	p.DrawLine(tip, back(1), 1.7, col)
	p.DrawLine(tip, back(-1), 1.7, col)
}

func panelSection(p gui.Painter, label string, y float32, right string) {
	text(p, label, contentX, y, 200, 14, 9,
		typography.FontWeightSemibold, graphics.RGB(37, 112, 232), typography.TextAlignBegin)
	if right != "" {
		text(p, right, 200, y, 172, 14, 9,
			typography.FontWeightRegular, graphics.RGB(88, 108, 142), typography.TextAlignEnd)
	}
}

func (w *calendarWidget) paintWeather(p gui.Painter, wt weatherData) {
	panelSection(p, "WEATHER", 94, wt.City)
	p.FillRoundRect(geometry.Rect(weatherCardX, weatherCardY, weatherCardW, weatherCardH), 16, graphics.RGBA(255, 255, 255, 164))
	p.DrawRoundRect(geometry.Rect(weatherCardX, weatherCardY, weatherCardW, weatherCardH), 16, 1, graphics.RGBA(198, 216, 242, 230))

	if !wt.Available {
		text(p, "天气获取中...", weatherCardX+16, weatherCardY, weatherCardW-32, weatherCardH, 13,
			typography.FontWeightRegular, graphics.RGB(108, 126, 156), typography.TextAlignCenter)
		return
	}

	// Show the live clock, not the time the HTTP request happened.
	text(p, time.Now().Format("15:04"), weatherCardX+16, weatherCardY+14, 150, 40, 24,
		typography.FontWeightSemibold, graphics.RGB(20, 34, 62), typography.TextAlignBegin)

	cond := wt.Desc
	if wt.Temp != 0 {
		cond += "  " + fmtFloat1(wt.Temp) + "°C"
	}
	text(p, cond, weatherCardX+168, weatherCardY+12, weatherCardW-184, 22, 14,
		typography.FontWeightSemibold, graphics.RGB(32, 56, 94), typography.TextAlignEnd)
	text(p, "湿度 "+itoa(wt.Humidity)+"%", weatherCardX+168, weatherCardY+38, weatherCardW-184, 18, 11,
		typography.FontWeightRegular, graphics.RGB(94, 114, 146), typography.TextAlignEnd)
}

// paintWork shows today's total, goal progress bar, sedentary reminder pill,
// and a 7-day line chart.
func (w *calendarWidget) paintWork(p gui.Painter, sec int64, hist map[string]int64, idle bool) {
	goalSec := w.model.panel.workGoalSec()
	goalH := float64(goalSec) / 3600.0
	pct := 0
	if goalSec > 0 {
		pct = int(math.Round(float64(sec) / float64(goalSec) * 100))
	}
	streak := workGoalStreak(time.Now(), sec, hist, goalSec)
	goalLabel := fmt.Sprintf("目标 %gh · %d%%", goalH, pct)
	if streak > 0 {
		goalLabel = fmt.Sprintf("连续%d天 · 目标 %gh", streak, goalH)
	}
	if w.hover == hitWorkGoal {
		goalLabel += " ↻"
	}
	panelSection(p, "WORK TIME", 188, goalLabel)

	p.FillRoundRect(geometry.Rect(workCardX, workCardY, workCardW, workCardH), 16, graphics.RGBA(255, 255, 255, 164))
	p.DrawRoundRect(geometry.Rect(workCardX, workCardY, workCardW, workCardH), 16, 1, graphics.RGBA(198, 216, 242, 230))

	text(p, "今日工作", workCardX+16, workCardY+8, 120, 14, 9,
		typography.FontWeightRegular, graphics.RGB(98, 118, 150), typography.TextAlignBegin)
	text(p, formatDuration(sec), workCardX+16, workCardY+23, 200, 28, 20,
		typography.FontWeightSemibold, graphics.RGB(20, 34, 62), typography.TextAlignBegin)

	sedSec := int64(0)
	if w.model.tracker != nil {
		sedSec = w.model.tracker.sedentarySec()
	}
	running := !idle
	sedentary := running && sedSec >= sedentaryWarnSec
	pillBg := graphics.RGBA(224, 246, 236, 255)
	pillFg := graphics.RGB(22, 132, 86)
	pillLabel := "计时中"
	if !running {
		pillBg = graphics.RGBA(252, 240, 222, 255)
		pillFg = graphics.RGB(184, 112, 26)
		pillLabel = "已暂停"
	} else if sedentary {
		pillBg = graphics.RGBA(254, 234, 222, 255)
		if w.hover == hitWorkPill {
			pillBg = graphics.RGBA(252, 220, 202, 255)
		}
		pillFg = graphics.RGB(206, 86, 32)
		pillLabel = fmt.Sprintf("久坐 %dm", sedSec/60)
	}
	p.FillRoundRect(geometry.Rect(workCardX+workCardW-104, workCardY+20, 88, 24), 12, pillBg)
	text(p, pillLabel, workCardX+workCardW-104, workCardY+20, 88, 24, 10,
		typography.FontWeightSemibold, pillFg, typography.TextAlignCenter)

	// Daily goal progress bar.
	barX, barY, barW, barH := workCardX+16, workCardY+56, workCardW-32, float32(4)
	p.FillRoundRect(geometry.Rect(barX, barY, barW, barH), 2, graphics.RGBA(218, 230, 248, 255))
	frac := float32(0)
	if goalSec > 0 {
		frac = float32(sec) / float32(goalSec)
		if frac > 1 {
			frac = 1
		}
	}
	if frac > 0 {
		fillW := barW * frac
		if fillW < 4 {
			fillW = 4
		}
		barCol := graphics.RGB(37, 112, 232)
		if sec >= goalSec {
			barCol = graphics.RGB(28, 166, 112)
		}
		p.FillRoundRect(geometry.Rect(barX, barY, fillW, barH), 2, barCol)
	}

	text(p, "近 7 天 · 小时", workCardX+16, workCardY+68, 200, 14, 9,
		typography.FontWeightRegular, graphics.RGB(98, 118, 150), typography.TextAlignBegin)

	chartLeft := workCardX + 22
	chartRight := workCardX + workCardW - 22
	chartTop := workCardY + 88
	chartBottom := workCardY + workCardH - 20

	for gi := 0; gi < 3; gi++ {
		gy := chartTop + float32(gi)*(chartBottom-chartTop)/2
		p.DrawLine(geometry.Point{X: chartLeft, Y: gy}, geometry.Point{X: chartRight, Y: gy}, 1, graphics.RGBA(214, 226, 244, 255))
	}

	now := time.Now()
	todayKey := now.Format("2006-01-02")
	maxSec := int64(1)
	for i := 0; i < workPointCount; i++ {
		key := now.AddDate(0, 0, i-6).Format("2006-01-02")
		if key == todayKey {
			w.workDays[i] = sec
		} else {
			w.workDays[i] = hist[key]
		}
		if w.workDays[i] > maxSec {
			maxSec = w.workDays[i]
		}
	}

	span := chartRight - chartLeft
	for i := 0; i < workPointCount; i++ {
		x := chartLeft + span*float32(i)/6
		y := chartBottom - float32(w.workDays[i])/float32(maxSec)*(chartBottom-chartTop)
		if w.workDays[i] <= 0 {
			y = chartBottom
		}
		w.workPoints[i] = geometry.Point{X: x, Y: y}
	}

	lineCol := graphics.RGB(37, 112, 232)
	for i := 0; i < workPointCount-1; i++ {
		p.DrawLine(w.workPoints[i], w.workPoints[i+1], 2, lineCol)
	}
	for i := 0; i < workPointCount; i++ {
		r := float32(3)
		dotCol := graphics.RGB(37, 112, 232)
		if i == workPointCount-1 {
			r = 4
			dotCol = graphics.RGB(18, 82, 202)
		}
		if w.hover == hitWorkPoint+i {
			r += 2
			dotCol = graphics.RGB(16, 42, 98)
		}
		p.FillEllipse(w.workPoints[i], r, r, dotCol)
	}

	for i := 0; i < workPointCount; i++ {
		d := now.AddDate(0, 0, i-6)
		x := chartLeft + span*float32(i)/6 - 10
		text(p, shortWeekday(d), x, chartBottom+1, 20, 14, 9,
			typography.FontWeightRegular, colorRGB(i == workPointCount-1, 37, 112, 232, 108, 126, 156), typography.TextAlignCenter)
	}
}

// paintWorkTooltip floats above the hovered chart point. It shows the day's
// date and total, then breaks the total into fixed two-hour clock buckets.
// Old days without bucket data only show the stored total.
func (w *calendarWidget) paintWorkTooltip(p gui.Painter) {
	idx := w.workTipIdx
	if idx < 0 {
		for i := 0; i < workPointCount; i++ {
			if w.hover == hitWorkPoint+i {
				idx = i
				break
			}
		}
	}
	if idx < 0 || idx >= workPointCount {
		return
	}

	d := time.Now().AddDate(0, 0, idx-6)
	key := d.Format("2006-01-02")
	dateLabel := itoa(int(d.Month())) + "月" + itoa(d.Day()) + "日  周" + shortWeekday(d)
	totalLabel := "总计  " + formatDuration(w.workDays[idx])
	buckets := w.workBuckets[key]

	const (
		tipW      float32 = 250
		tipPad    float32 = 10
		titleH    float32 = 18
		totalH    float32 = 20
		rowH      float32 = 16
		tipCorner float32 = 8
	)
	type bucketRow struct {
		idx int
		sec int64
	}
	var rowsData []bucketRow
	for i, sec := range buckets {
		if sec > 0 {
			rowsData = append(rowsData, bucketRow{idx: i, sec: sec})
		}
	}
	// Map iteration is random; keep the fixed clock buckets in time order.
	sort.Slice(rowsData, func(i, j int) bool { return rowsData[i].idx < rowsData[j].idx })
	rows := len(rowsData)
	if rows == 0 {
		rows = 1
	}
	bh := 2*tipPad + titleH + totalH + float32(rows)*rowH

	pt := w.workPoints[idx]
	bx := pt.X - tipW/2
	by := pt.Y - w.panelScroll - bh - 12
	if bx < 4 {
		bx = 4
	}
	if bx+tipW > winW-4 {
		bx = winW - 4 - tipW
	}
	if by < panelContentTop+4 {
		by = pt.Y - w.panelScroll + 14
	}
	if by < panelContentTop+4 {
		by = panelContentTop + 4
	}
	if by+bh > panelContentBottom-4 {
		by = panelContentBottom - 4 - bh
	}

	box := geometry.Rect(bx, by, tipW, bh)
	p.FillRoundRect(box, tipCorner, graphics.RGBA(255, 255, 255, 248))
	p.DrawRoundRect(box, tipCorner, 1, graphics.RGB(64, 140, 242))

	text(p, dateLabel, bx+tipPad, by+tipPad, tipW-2*tipPad, titleH, 9,
		typography.FontWeightRegular, graphics.RGB(98, 118, 150), typography.TextAlignBegin)
	text(p, totalLabel, bx+tipPad, by+tipPad+titleH, tipW-2*tipPad, totalH, 12,
		typography.FontWeightSemibold, graphics.RGB(20, 34, 62), typography.TextAlignBegin)

	rowY := by + tipPad + titleH + totalH
	if len(rowsData) == 0 {
		text(p, "暂无工作时长", bx+tipPad, rowY, tipW-2*tipPad, rowH, 9,
			typography.FontWeightRegular, graphics.RGB(116, 134, 164), typography.TextAlignBegin)
		return
	}
	for _, r := range rowsData {
		label := fmt.Sprintf("%02d:00-%02d:00", r.idx*bucketHours, (r.idx+1)*bucketHours)
		text(p, label, bx+tipPad, rowY, 110, rowH, 9,
			typography.FontWeightRegular, graphics.RGB(88, 108, 142), typography.TextAlignBegin)
		text(p, formatDuration(r.sec), bx+122, rowY, tipW-132, rowH, 10,
			typography.FontWeightSemibold, graphics.RGB(28, 92, 212), typography.TextAlignEnd)
		rowY += rowH
	}
}

// paintScrollControls draws a slim right-edge rail and thumb.
func (w *calendarWidget) paintScrollControls(p gui.Painter) {
	rail := w.scrollThumbRect()
	if rail.Width <= 0 {
		return
	}
	p.FillRoundRect(geometry.Rect(scrollBarX-scrollTrackW/2, panelContentTop, scrollTrackW, panelViewH), 2,
		graphics.RGBA(218, 230, 248, 255))
	p.FillRoundRect(rail, 4, graphics.RGB(112, 156, 230))
}

// deadlineBadgeColors maps remaining days to a clear urgency ramp shared by
// the PNL deadlines card and the mini pill bar:
//   - <=0d: deepest crimson
//   - 1-3d: red ramp (deepening as days decrease: 3d light -> 2d mid -> 1d deep)
//   - 4-7d: orange ramp (6-7d warm amber -> 4-5d deeper orange)
//   - >7d:  calm cobalt blue
func deadlineBadgeColors(days int, ok bool) (bg, fg graphics.Color) {
	if !ok {
		return graphics.RGBA(230, 241, 255, 255), graphics.RGB(32, 98, 214)
	}
	switch {
	case days <= 0:
		return graphics.RGBA(252, 210, 216, 255), graphics.RGB(160, 20, 38)
	case days == 1:
		return graphics.RGBA(254, 218, 224, 255), graphics.RGB(184, 28, 46)
	case days == 2:
		return graphics.RGBA(254, 228, 232, 255), graphics.RGB(210, 48, 66)
	case days == 3:
		return graphics.RGBA(255, 238, 240, 255), graphics.RGB(228, 78, 92)
	case days <= 5:
		return graphics.RGBA(255, 236, 214, 255), graphics.RGB(204, 92, 18)
	case days <= 7:
		return graphics.RGBA(255, 244, 224, 255), graphics.RGB(218, 126, 24)
	default:
		return graphics.RGBA(230, 241, 255, 255), graphics.RGB(32, 98, 214)
	}
}

func deadlineTagText(days int, ok bool, fallback string) string {
	if !ok {
		return fallback
	}
	switch {
	case days < 0:
		return fmt.Sprintf("超%dd", -days)
	case days == 0:
		return "今天"
	default:
		return fmt.Sprintf("%dd", days)
	}
}

func (w *calendarWidget) paintDeadlines(p gui.Painter) {
	addCol := graphics.RGB(82, 112, 164)
	if w.hover == hitDeadlineAdd {
		addCol = graphics.RGB(28, 92, 212)
	}
	panelSection(p, "DEADLINES", deadlineSectionY, "")
	text(p, "+ 添加", 316, deadlineSectionY, 56, 14, 9,
		typography.FontWeightSemibold, addCol, typography.TextAlignEnd)

	items := w.model.panel.deadlines()
	h := deadlineCardHeight(items)
	p.FillRoundRect(geometry.Rect(deadlineCardX, deadlineCardY, deadlineCardW, h), 14, graphics.RGBA(255, 255, 255, 164))
	p.DrawRoundRect(geometry.Rect(deadlineCardX, deadlineCardY, deadlineCardW, h), 14, 1, graphics.RGBA(198, 216, 242, 230))

	if len(items) == 0 {
		text(p, "暂无倒计时 · 点击右上角 + 添加", deadlineCardX+14, deadlineCardY, deadlineCardW-28, h, 10.5,
			typography.FontWeightRegular, graphics.RGB(116, 134, 164), typography.TextAlignCenter)
		return
	}

	now := time.Now()
	rows := computeDeadlineRows(items)
	for i, it := range items {
		rowY := rows.tops[i]
		rowH := rows.heights[i]
		cy := rowY + rowH/2

		days, ok := deadlineDaysLeft(it.Date, now)
		badgeText := deadlineTagText(days, ok, it.Date)
		badgeBg, badgeFg := deadlineBadgeColors(days, ok)

		// Accent dot + full wrapped title
		p.FillEllipse(geometry.Point{X: deadlineCardX + 16, Y: cy}, 3, 3, badgeFg)
		textWrapped(p, it.Title, deadlineCardX+26, rowY+3, deadlineTextW, rowH-6, deadlineTextSize,
			typography.FontWeightRegular, graphics.RGB(26, 42, 74), typography.TextAlignBegin)

		// Countdown pill
		p.FillRoundRect(geometry.Rect(284, cy-9, 54, 18), 9, badgeBg)
		text(p, badgeText, 284, cy-9, 54, 18, 9.5,
			typography.FontWeightSemibold, badgeFg, typography.TextAlignCenter)

		// Delete circle
		delBg := graphics.RGBA(232, 240, 252, 255)
		delFg := graphics.RGB(94, 114, 146)
		if w.hover == hitDeadlineDel+i {
			delBg = graphics.RGBA(248, 214, 218, 255)
			delFg = graphics.RGB(196, 52, 66)
		}
		p.FillEllipse(geometry.Point{X: deadlineDelX, Y: cy}, 8, 8, delBg)
		p.DrawLine(geometry.Point{X: deadlineDelX - 2.8, Y: cy - 2.8}, geometry.Point{X: deadlineDelX + 2.8, Y: cy + 2.8}, 1.4, delFg)
		p.DrawLine(geometry.Point{X: deadlineDelX + 2.8, Y: cy - 2.8}, geometry.Point{X: deadlineDelX - 2.8, Y: cy + 2.8}, 1.4, delFg)
	}
}

func (w *calendarWidget) paintTodos(p gui.Painter) {
	dls := w.model.panel.deadlines()
	secY := todoSectionY(dls)
	cardTop := todoCardTop(dls)
	addCol := graphics.RGB(82, 112, 164)
	if w.hover == hitTodoInput {
		addCol = graphics.RGB(28, 92, 212)
	}
	panelSection(p, "TODO", secY, "")
	text(p, "+ 添加", 316, secY, 56, 14, 9,
		typography.FontWeightSemibold, addCol, typography.TextAlignEnd)

	today := time.Now().Format("2006-01-02")
	items := w.model.panel.todayTodos(today)
	rows := computeTodoRows(items, cardTop)
	h := todoCardHeightFromRows(rows)
	p.FillRoundRect(geometry.Rect(todoCardX, cardTop, todoCardW, h), 16, graphics.RGBA(255, 255, 255, 164))
	p.DrawRoundRect(geometry.Rect(todoCardX, cardTop, todoCardW, h), 16, 1, graphics.RGBA(198, 216, 242, 230))

	if len(items) == 0 {
		text(p, "暂无待办 · 点击右上角 + 添加", todoCardX+16, cardTop+24, todoCardW-32, h-48, 10.5,
			typography.FontWeightRegular, graphics.RGB(116, 134, 164), typography.TextAlignCenter)
	}

	for i, it := range items {
		cy := todoRowCenterY(rows, i)
		rowTop := rows.tops[i]
		rowH := rows.heights[i]

		boxBg := graphics.RGBA(240, 246, 255, 255)
		boxEdge := graphics.RGB(132, 162, 208)
		if it.Done {
			boxBg = graphics.RGBA(37, 112, 232, 255)
			boxEdge = graphics.RGB(37, 112, 232)
		} else if w.hover == hitTodoToggle+i {
			boxBg = graphics.RGBA(218, 233, 254, 255)
		}
		p.FillEllipse(geometry.Point{X: todoCheckX, Y: cy}, 8, 8, boxBg)
		p.DrawEllipse(geometry.Point{X: todoCheckX, Y: cy}, 8, 8, 1, boxEdge)
		if it.Done {
			p.DrawLine(geometry.Point{X: todoCheckX - 3, Y: cy}, geometry.Point{X: todoCheckX - 1, Y: cy + 3}, 1.8, graphics.RGB(255, 255, 255))
			p.DrawLine(geometry.Point{X: todoCheckX - 1, Y: cy + 3}, geometry.Point{X: todoCheckX + 4, Y: cy - 3}, 1.8, graphics.RGB(255, 255, 255))
		}

		fg := graphics.RGB(26, 42, 74)
		if it.Done {
			fg = graphics.RGB(134, 150, 178)
		}
		textWrapped(p, it.Text, todoCheckX+18, rowTop, todoTextW, rowH, todoTextSize,
			typography.FontWeightRegular, fg, typography.TextAlignBegin)

		delBg := graphics.RGBA(232, 240, 252, 255)
		delFg := graphics.RGB(94, 114, 146)
		if w.hover == hitTodoDel+i {
			delBg = graphics.RGBA(248, 214, 218, 255)
			delFg = graphics.RGB(196, 52, 66)
		}
		p.FillEllipse(geometry.Point{X: todoDelX, Y: cy}, 9, 9, delBg)
		p.DrawLine(geometry.Point{X: todoDelX - 3.0, Y: cy - 3.0}, geometry.Point{X: todoDelX + 3.0, Y: cy + 3.0}, 1.5, delFg)
		p.DrawLine(geometry.Point{X: todoDelX + 3.0, Y: cy - 3.0}, geometry.Point{X: todoDelX - 3.0, Y: cy + 3.0}, 1.5, delFg)
	}
}

// beginTodoInput opens the standalone, activatable input window. A separate
// window is required because the desktop widget is WS_EX_NOACTIVATE and cannot
// receive IME keyboard messages for Chinese text.
func (w *calendarWidget) beginTodoInput() {
	w.openMemoWindow(memoModeTodo)
}

func (w *calendarWidget) beginDeadlineInput() {
	w.openMemoWindow(memoModeDeadline)
}

func (w *calendarWidget) openMemoWindow(mode string) {
	m := w.model
	if mode == memoModeTodo {
		w.todoInputActive = true
		w.todoInputText = ""
	}
	m.app.Post(func() {
		if m.setMemoMode != nil {
			m.setMemoMode(mode)
		}
		if win := m.app.FindWindow("memo-input"); win != nil {
			hwnd := winapi.HWND(win.PlatformWindow().NativeHandle())
			if mode == memoModeDeadline {
				resizeMemoWindow(hwnd, memoDeadlineW, memoDeadlineH)
			} else {
				resizeMemoWindow(hwnd, memoTodoW, memoTodoH)
			}
			forceForeground(hwnd)
			_ = win.Show()
			forceForeground(hwnd)
			if input := m.app.FindWidget("memo-input", "memo-text"); input != nil {
				win.SetFocusedWidget(input)
			}
		}
	})
}

func colorRGB(cond bool, r1, g1, b1, r2, g2, b2 byte) color.Color {
	if cond {
		return graphics.RGB(r1, g1, b1)
	}
	return graphics.RGB(r2, g2, b2)
}

// todoWheelController lets the mouse wheel scroll the whole panel content.
type todoWheelController struct {
	gui.EventControllerBase
	w *calendarWidget
}

func newTodoWheelController(w *calendarWidget) *todoWheelController {
	return &todoWheelController{
		EventControllerBase: gui.NewEventControllerBase(gui.PhaseBubble),
		w:                   w,
	}
}

func (c *todoWheelController) HandleEvent(ctx gui.EventContext) {
	e, ok := ctx.Event().(events.WheelEvent)
	if !ok {
		return
	}
	w := c.w
	// Ctrl + wheel zooms the whole canvas on either page; plain wheel keeps
	// scrolling the panel on the daily page.
	if e.Modifiers&events.ModifierControl != 0 {
		if e.DeltaY > 0 {
			w.setZoom(w.model.zoom - 0.1)
		} else if e.DeltaY < 0 {
			w.setZoom(w.model.zoom + 0.1)
		}
		ctx.StopPropagation()
		return
	}
	if w.model.page != 1 || w.model.selected >= 0 {
		return
	}
	pos, ok := ctx.Position()
	if !ok {
		return
	}
	dp := w.designPos(pos)
	if !pointInRect(dp, 0, panelContentTop, winW, panelViewH) {
		return
	}
	// GOUI reports wheel motion in lines (one notch is 1). Honour the real
	// delta so a fast wheel or trackpad does not need many events.
	steps := e.DeltaY
	if steps > 5 {
		steps = 5
	} else if steps < -5 {
		steps = -5
	}
	if steps == 0 {
		return
	}
	next := w.panelScroll + steps*panelScrollStep
	max := w.maxPanelScroll()
	if next < 0 {
		next = 0
	}
	if next > max {
		next = max
	}
	if next == w.panelScroll {
		return // at an edge: do not swallow the event
	}
	w.panelScroll = next
	w.hover = hitNone
	w.RequestPaint()
	ctx.StopPropagation()
}
