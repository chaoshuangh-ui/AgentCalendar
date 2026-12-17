package main

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
	"github.com/golang-gui/goui/platform/windows/sdk/winapi"
	"github.com/golang-gui/goui/ui"
)

const (
	memoModeTodo     = "todo"
	memoModeDeadline = "deadline"

	memoTodoW, memoTodoH         = 320, 150
	memoDeadlineW, memoDeadlineH = 320, 420

	dpWidth  float32 = 292
	dpHeight float32 = 236
)

// newMemoInputView builds the small, activatable window used to type a task
// or a deadline. Chinese IME works here because this window is a normal
// top-level window.
func newMemoInputView(m *appModel) ui.View {
	// Keep the state source outside the build callback: a View can be rebuilt,
	// which would otherwise drop in-progress text and strand the callbacks.
	text := ui.MakeState("")
	mode := ui.MakeState(memoModeTodo)
	hint := ui.MakeState("")
	picker := &datePickerState{
		selected: tomorrowDate(time.Now()),
	}
	picker.viewYear, picker.viewMonth = picker.selected.Year(), picker.selected.Month()

	m.setMemoMode = func(next string) {
		mode.Set(next)
		hint.Set("")
		text.Set("")
		if next == memoModeDeadline {
			picker.reset(tomorrowDate(time.Now()))
		}
	}
	return ui.Build(func() ui.View {
		curMode := mode.Get()
		commit := func() {
			raw := strings.TrimSpace(text.Get())
			if curMode == memoModeDeadline {
				if raw == "" {
					hint.Set("请输入倒计时项目名称")
					return
				}
				// Still accept inline dates like "论文 12-30" if typed, otherwise
				// use the date selected in the calendar picker below.
				title, date, ok := parseDeadlineInput(raw, time.Now())
				if !ok {
					title = raw
					date = picker.selected.Format("2006-01-02")
				}
				m.panel.addDeadline(title, date)
			} else {
				m.panel.addTodo(raw, time.Now().Format("2006-01-02"))
			}
			text.Set("")
			hint.Set("")
			m.hideMemoInput()
		}

		titleLabel := "新任务"
		placeholder := "输入任务，回车添加（支持中文）"
		if curMode == memoModeDeadline {
			titleLabel = "新倒计时 (DDL)"
			placeholder = "输入项目名称，下方日历选择日期"
		}

		field := ui.TextInput().
			ID("memo-text").
			BindText(&text).
			Placeholder(placeholder).
			OnSubmit(commit)

		confirm := ui.Button("添加").
			ID("memo-add").
			OnClick(commit)

		cancel := ui.Button("取消").
			ID("memo-cancel").
			OnClick(func() {
				text.Set("")
				hint.Set("")
				m.hideMemoInput()
			})

		children := []ui.View{
			ui.Label(titleLabel).Style("memo-title"),
			field,
		}
		if curMode == memoModeDeadline {
			children = append(children, newDatePickerView(picker))
		}
		if msg := hint.Get(); msg != "" {
			children = append(children, ui.Label(msg))
		}
		children = append(children, ui.HBox(cancel, confirm).Spacing(10).MainAlign(layout.MainEnd))
		return ui.VBox(children...).Spacing(10).CrossAlign(layout.CrossStretch).Padding(14)
	})
}

// ---- interactive calendar date picker for deadline entry ----

type datePickerState struct {
	viewYear  int
	viewMonth time.Month
	selected  time.Time
	widget    *datePickerWidget
}

func (s *datePickerState) reset(d time.Time) {
	s.selected = time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.Local)
	s.viewYear = s.selected.Year()
	s.viewMonth = s.selected.Month()
	if s.widget != nil {
		s.widget.RequestPaint()
	}
}

func (s *datePickerState) selectDate(d time.Time) {
	s.selected = time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.Local)
	s.viewYear = s.selected.Year()
	s.viewMonth = s.selected.Month()
	if s.widget != nil {
		s.widget.RequestPaint()
	}
}

func (s *datePickerState) stepMonth(delta int) {
	t := time.Date(s.viewYear, s.viewMonth+time.Month(delta), 1, 0, 0, 0, 0, time.Local)
	s.viewYear, s.viewMonth = t.Year(), t.Month()
	if s.widget != nil {
		s.widget.RequestPaint()
	}
}

func tomorrowDate(now time.Time) time.Time {
	return time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.Local)
}

type datePickerCell struct {
	Date      time.Time
	InMonth   bool
	DayNumber int
}

// buildDatePickerGrid returns 42 calendar cells (6 Monday-first weeks) covering
// the requested year and month.
func buildDatePickerGrid(year int, month time.Month) [42]datePickerCell {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.Local)
	// Convert Sunday=0..Saturday=6 into Monday=0..Sunday=6.
	lead := (int(first.Weekday()) + 6) % 7
	start := first.AddDate(0, 0, -lead)
	var cells [42]datePickerCell
	for i := 0; i < 42; i++ {
		d := start.AddDate(0, 0, i)
		cells[i] = datePickerCell{
			Date:      d,
			InMonth:   d.Year() == year && d.Month() == month,
			DayNumber: d.Day(),
		}
	}
	return cells
}

type datePickerView struct {
	ui.ViewBase[datePickerView]
	state *datePickerState
}

func newDatePickerView(state *datePickerState) *datePickerView {
	v := &datePickerView{state: state}
	v.Self = v
	return v
}

func (v *datePickerView) Mount(ui.BuildContext) gui.Widget {
	w := &datePickerWidget{
		state:    v.state,
		hoverHit: dpHitNone,
	}
	w.click = gui.NewClickEventController()
	w.click.ConnectClicked(func(_ gui.EventContext, info gui.ClickInfo) {
		w.handleClick(info.Position)
	})
	w.AddEventController(w.click)

	w.motion = gui.NewMotionEventController()
	w.motion.ConnectMotion(func(_ gui.EventContext, info gui.MotionInfo) {
		if h := w.hitTest(info.Position); h != w.hoverHit {
			w.hoverHit = h
			w.RequestPaint()
		}
	})
	w.AddEventController(w.motion)

	v.state.widget = w
	return w
}

func (v *datePickerView) Update(ui.BuildContext, gui.Widget)  {}
func (v *datePickerView) Unmount(ui.BuildContext, gui.Widget) {}

const (
	dpHitNone    = 0
	dpHitPrev    = 1
	dpHitNext    = 2
	dpHitCellMin = 100 // 100..141
	dpHitQuick   = 200 // 200..203
)

var dpQuickPresets = [4]struct {
	Label string
	Days  int
}{
	{"今天", 0},
	{"明天", 1},
	{"+3天", 3},
	{"+7天", 7},
}

var dpWeekdays = [7]string{"一", "二", "三", "四", "五", "六", "日"}

type datePickerWidget struct {
	gui.WidgetBase
	state    *datePickerState
	click    *gui.ClickEventController
	motion   *gui.MotionEventController
	hoverHit int
}

func (w *datePickerWidget) Measure(c layout.Constraint) layout.Measurement {
	if !w.Visible() {
		return layout.Measurement{}
	}
	return layout.Measured(c.Clamp(geometry.Size{Width: dpWidth, Height: dpHeight}))
}

func (w *datePickerWidget) Snapshot() gui.WidgetInfo {
	info := w.WidgetBase.Snapshot()
	info.Role = gui.RoleBox
	info.Text = "DeadlineDatePicker"
	return info
}

func (w *datePickerWidget) gridMetrics() (x0, colW, gridY, rowH float32) {
	x0 = 6
	colW = (dpWidth - 12) / 7
	gridY = 56
	rowH = 23
	return
}

func (w *datePickerWidget) hitTest(pos geometry.Point) int {
	if pointInCircle(pos, 22, 19, 12) {
		return dpHitPrev
	}
	if pointInCircle(pos, 140, 19, 12) {
		return dpHitNext
	}
	x0, colW, gridY, rowH := w.gridMetrics()
	if pos.X >= x0 && pos.X < x0+7*colW && pos.Y >= gridY && pos.Y < gridY+6*rowH {
		col := int((pos.X - x0) / colW)
		row := int((pos.Y - gridY) / rowH)
		if col >= 0 && col < 7 && row >= 0 && row < 6 {
			return dpHitCellMin + row*7 + col
		}
	}
	btnW := (dpWidth - 12 - 3*6) / 4
	for i := 0; i < 4; i++ {
		bx := 6 + float32(i)*(btnW+6)
		if pointInRect(pos, bx, 202, btnW, 24) {
			return dpHitQuick + i
		}
	}
	return dpHitNone
}

func (w *datePickerWidget) handleClick(pos geometry.Point) {
	h := w.hitTest(pos)
	switch {
	case h == dpHitPrev:
		w.state.stepMonth(-1)
	case h == dpHitNext:
		w.state.stepMonth(1)
	case h >= dpHitCellMin && h < dpHitCellMin+42:
		cells := buildDatePickerGrid(w.state.viewYear, w.state.viewMonth)
		w.state.selectDate(cells[h-dpHitCellMin].Date)
	case h >= dpHitQuick && h < dpHitQuick+4:
		now := time.Now()
		days := dpQuickPresets[h-dpHitQuick].Days
		w.state.selectDate(time.Date(now.Year(), now.Month(), now.Day()+days, 0, 0, 0, 0, time.Local))
	}
}

func (w *datePickerWidget) Paint(p gui.Painter) {
	width := dpWidth
	height := dpHeight

	// Clean white-blue calendar card matching AgentCalendar's light theme.
	p.FillRoundRect(geometry.Rect(0, 0, width, height), 12, graphics.RGB(246, 250, 255))
	p.DrawRoundRect(geometry.Rect(0, 0, width, height), 12, 1, graphics.RGB(198, 216, 242))

	// Month navigation buttons.
	for _, nav := range []struct {
		cx   float32
		hit  int
		left bool
	}{
		{22, dpHitPrev, true},
		{140, dpHitNext, false},
	} {
		bg := graphics.RGB(230, 239, 252)
		fg := graphics.RGB(52, 82, 134)
		if w.hoverHit == nav.hit {
			bg = graphics.RGB(37, 112, 232)
			fg = graphics.RGB(255, 255, 255)
		}
		p.FillEllipse(geometry.Point{X: nav.cx, Y: 19}, 10, 10, bg)
		if nav.left {
			p.DrawLine(geometry.Point{X: nav.cx + 2, Y: 15}, geometry.Point{X: nav.cx - 2.5, Y: 19}, 1.7, fg)
			p.DrawLine(geometry.Point{X: nav.cx - 2.5, Y: 19}, geometry.Point{X: nav.cx + 2, Y: 23}, 1.7, fg)
		} else {
			p.DrawLine(geometry.Point{X: nav.cx - 2, Y: 15}, geometry.Point{X: nav.cx + 2.5, Y: 19}, 1.7, fg)
			p.DrawLine(geometry.Point{X: nav.cx + 2.5, Y: 19}, geometry.Point{X: nav.cx - 2, Y: 23}, 1.7, fg)
		}
	}

	monthLabel := fmt.Sprintf("%d年 %d月", w.state.viewYear, int(w.state.viewMonth))
	text(p, monthLabel, 34, 9, 94, 20, 11.5,
		typography.FontWeightSemibold, graphics.RGB(20, 34, 62), typography.TextAlignCenter)

	// Selected date + countdown preview pill on the right of the header.
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	sel := w.state.selected
	diffDays := int(sel.Sub(today).Hours() / 24)
	badge := sel.Format("01-02")
	switch {
	case diffDays == 0:
		badge += " · 今天"
	case diffDays > 0:
		badge += fmt.Sprintf(" · %d天后", diffDays)
	default:
		badge += fmt.Sprintf(" · %d天前", -diffDays)
	}
	pillW := width - 162
	if pillW < 96 {
		pillW = 96
	}
	p.FillRoundRect(geometry.Rect(width-pillW-8, 9, pillW, 20), 10, graphics.RGB(226, 238, 255))
	text(p, badge, width-pillW-8, 9, pillW, 20, 9.5,
		typography.FontWeightSemibold, graphics.RGB(32, 98, 214), typography.TextAlignCenter)

	// Weekday header row.
	x0, colW, gridY, rowH := w.gridMetrics()
	for i, wd := range dpWeekdays {
		col := graphics.RGB(108, 126, 158)
		if i >= 5 {
			col = graphics.RGB(72, 118, 204)
		}
		text(p, wd, x0+float32(i)*colW, 36, colW, 18, 9,
			typography.FontWeightMedium, col, typography.TextAlignCenter)
	}

	// 6x7 day cells.
	cells := buildDatePickerGrid(w.state.viewYear, w.state.viewMonth)
	for i, c := range cells {
		row := i / 7
		col := i % 7
		cx := x0 + (float32(col)+0.5)*colW
		cy := gridY + (float32(row)+0.5)*rowH

		isSel := c.Date.Year() == sel.Year() && c.Date.Month() == sel.Month() && c.Date.Day() == sel.Day()
		isToday := c.Date.Year() == today.Year() && c.Date.Month() == today.Month() && c.Date.Day() == today.Day()
		isHover := w.hoverHit == dpHitCellMin+i

		if isSel {
			p.FillEllipse(geometry.Point{X: cx, Y: cy}, 10.5, 10.5, graphics.RGB(37, 112, 232))
		} else if isHover {
			p.FillEllipse(geometry.Point{X: cx, Y: cy}, 10.5, 10.5, graphics.RGB(218, 233, 254))
		} else if isToday {
			p.DrawEllipse(geometry.Point{X: cx, Y: cy}, 10, 10, 1.2, graphics.RGB(84, 146, 240))
		}

		fg := graphics.RGB(30, 48, 82)
		weight := typography.FontWeightRegular
		if !c.InMonth {
			fg = graphics.RGB(174, 188, 212)
		}
		if isToday && !isSel {
			fg = graphics.RGB(32, 98, 214)
			weight = typography.FontWeightSemibold
		}
		if isSel {
			fg = graphics.RGB(255, 255, 255)
			weight = typography.FontWeightBold
		}
		text(p, itoa(c.DayNumber), cx-12, cy-9, 24, 18, 10, weight, fg, typography.TextAlignCenter)
	}

	// Quick date preset buttons at the bottom.
	btnW := (width - 12 - 3*6) / 4
	for i, q := range dpQuickPresets {
		bx := 6 + float32(i)*(btnW+6)
		target := time.Date(today.Year(), today.Month(), today.Day()+q.Days, 0, 0, 0, 0, time.Local)
		active := target.Equal(sel)
		bg := graphics.RGB(234, 242, 255)
		fg := graphics.RGB(48, 78, 128)
		if w.hoverHit == dpHitQuick+i {
			bg = graphics.RGB(214, 230, 254)
		}
		if active {
			bg = graphics.RGB(37, 112, 232)
			fg = graphics.RGB(255, 255, 255)
		}
		p.FillRoundRect(geometry.Rect(bx, 202, btnW, 24), 8, bg)
		text(p, q.Label, bx, 202, btnW, 24, 9.5, typography.FontWeightSemibold, fg, typography.TextAlignCenter)
	}
}

// resizeMemoWindow adjusts the native memo-input window height for Todo vs
// Deadline (calendar picker) mode while keeping it centered on the screen.
func resizeMemoWindow(hwnd winapi.HWND, w, h int) {
	if hwnd == 0 {
		return
	}
	dpi, err := winapi.GetDpiForWindow(hwnd)
	if err != nil || dpi == 0 {
		dpi = 96
	}
	pw := int(float32(w) * float32(dpi) / 96.0)
	ph := int(float32(h) * float32(dpi) / 96.0)
	sw, _ := winapi.GetSystemMetricsForDpi(0, dpi)
	sh, _ := winapi.GetSystemMetricsForDpi(1, dpi)
	x := (sw - pw) / 2
	y := (sh - ph) / 2
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	_ = winapi.SetWindowPos(hwnd, winapi.HWND(0), x, y, pw, ph, winapi.SWP_NOZORDER|winapi.SWP_NOACTIVATE)
}

// forceForeground makes the memo input window the OS foreground window so the
// IME delivers keystrokes to it. The desktop calendar is WS_EX_NOACTIVATE, so
// clicking it does not change the foreground process; plain SetForegroundWindow
// can be rejected by the Windows foreground lock. Attaching to the foreground
// thread first is the standard reliable workaround.
func forceForeground(hwnd winapi.HWND) {
	user32 := syscall.NewLazyDLL("user32.dll")
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	procGetFG := user32.NewProc("GetForegroundWindow")
	procGetWTP := user32.NewProc("GetWindowThreadProcessId")
	procAttach := user32.NewProc("AttachThreadInput")
	procBring := user32.NewProc("BringWindowToTop")
	procSetFG := user32.NewProc("SetForegroundWindow")
	procGetCT := kernel32.NewProc("GetCurrentThreadId")

	fg, _, _ := procGetFG.Call()
	var pid uint32
	fgTid, _, _ := procGetWTP.Call(fg, uintptr(unsafe.Pointer(&pid)))
	myTid, _, _ := procGetCT.Call()
	targetTid, _, _ := procGetWTP.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&pid)))

	if fgTid != 0 && myTid != fgTid {
		procAttach.Call(myTid, fgTid, 1)
		defer procAttach.Call(myTid, fgTid, 0)
	}
	if targetTid != 0 && myTid != targetTid {
		procAttach.Call(myTid, targetTid, 1)
		defer procAttach.Call(myTid, targetTid, 0)
	}
	procBring.Call(uintptr(hwnd))
	procSetFG.Call(uintptr(hwnd))
}

func (m *appModel) hideMemoInput() {
	m.app.Post(func() {
		if win := m.app.FindWindow("memo-input"); win != nil {
			win.RequestState(gui.WindowStateHidden)
		}
		// The input bar belongs to the main window: clear its "typing" state
		// on both commit and cancel, not only when switching tabs.
		if w := m.widget; w != nil {
			w.todoInputActive = false
			w.todoInputText = ""
			w.RequestPaint()
		}
	})
}
