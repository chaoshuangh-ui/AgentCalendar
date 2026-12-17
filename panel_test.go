package main

import (
	"testing"
	"time"

	"github.com/golang-gui/goui/core/geometry"
)

func TestPanelLayoutFitsInsideCard(t *testing.T) {
	if panelContentBottom > winH-12 {
		t.Errorf("scrollable viewport bottom %.0f exceeds safe card bottom %.0f (winH=%.0f)",
			panelContentBottom, winH-12, winH)
	}
	emptyTop := todoCardTop(nil)
	if emptyTop <= deadlineCardY+deadlineMinCardH {
		t.Errorf("todo card top %.0f overlaps empty deadlines card bottom %.0f",
			emptyTop, deadlineCardY+deadlineMinCardH)
	}
	twoTop := todoCardTop([]deadlineItem{{ID: "1"}, {ID: "2"}})
	if twoTop <= emptyTop {
		t.Errorf("todo card should shift down when deadlines grow: empty=%.0f two=%.0f", emptyTop, twoTop)
	}
	if miniExpandX+12 > miniW || miniLockX >= miniExpandX || miniAgentX+miniAgentW >= miniLockX-10 {
		t.Errorf("mini bar controls out of bounds: agent=%.0f..%.0f lock=%.0f expand=%.0f miniW=%.0f",
			miniAgentX, miniAgentX+miniAgentW, miniLockX, miniExpandX, miniW)
	}
}

func TestParseDeadlineInput(t *testing.T) {
	now := time.Date(2026, 12, 15, 18, 0, 0, 0, time.Local)
	cases := []struct {
		in        string
		wantTitle string
		wantDate  string
		wantOK    bool
	}{
		{"论文截稿 2026-12-30", "论文截稿", "2026-12-30", true},
		{"组会 12-20", "组会", "2026-12-20", true},
		{"答辩 12/31", "答辩", "2026-12-31", true},
		{"春节放假 1月28日", "春节放假", "2027-01-28", true},
		{"2026-12-25 圣诞汇报", "圣诞汇报", "2026-12-25", true},
		{"只有标题没有日期", "", "", false},
		{"坏日期 13-40", "", "", false},
	}
	for _, tc := range cases {
		title, date, ok := parseDeadlineInput(tc.in, now)
		if ok != tc.wantOK || title != tc.wantTitle || date != tc.wantDate {
			t.Errorf("parseDeadlineInput(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.in, title, date, ok, tc.wantTitle, tc.wantDate, tc.wantOK)
		}
	}
}

func TestWorkGoalStreak(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.Local)
	goal := int64(7 * 3600)
	hist := map[string]int64{
		"2026-12-14": 8 * 3600,
		"2026-12-13": 7 * 3600,
		"2026-12-12": 4 * 3600,
	}
	if got := workGoalStreak(now, 2*3600, hist, goal); got != 2 {
		t.Errorf("in-progress morning streak = %d, want 2", got)
	}
	if got := workGoalStreak(now, 7*3600+60, hist, goal); got != 3 {
		t.Errorf("goal-met today streak = %d, want 3", got)
	}
}

func TestSedentaryReset(t *testing.T) {
	tr := &workTracker{activeStreak: sedentaryWarnSec + 120}
	if tr.sedentarySec() < sedentaryWarnSec {
		t.Fatalf("expected sedentary streak >= warn threshold")
	}
	tr.resetSedentary()
	if tr.sedentarySec() != 0 {
		t.Errorf("sedentarySec after reset = %d, want 0", tr.sedentarySec())
	}
}

func TestMiniHitTest(t *testing.T) {
	m := &appModel{mini: true}
	w := &calendarWidget{model: m, scaleK: 1}
	m.widget = w
	if got := m.hitTest(geometry.Point{X: miniExpandX, Y: miniExpandY}, false); got != hitMini {
		t.Errorf("mini expand hit = %d, want %d", got, hitMini)
	}
	if got := m.hitTest(geometry.Point{X: miniLockX, Y: miniLockY}, false); got != hitLock {
		t.Errorf("mini lock hit = %d, want %d", got, hitLock)
	}
	if got := m.hitTest(geometry.Point{X: 120, Y: 26}, false); got != hitNone {
		t.Errorf("mini drag body hit = %d, want %d", got, hitNone)
	}
}

func TestBuildDatePickerGrid(t *testing.T) {
	// 2026-12-01 is Tuesday -> index 1 in a Monday-first 6x7 grid.
	cells := buildDatePickerGrid(2026, time.December)
	if cells[0].Date.Format("2006-01-02") != "2026-11-30" || cells[0].InMonth {
		t.Errorf("cell[0] = %+v, want 2026-11-30 (InMonth=false)", cells[0])
	}
	if cells[1].Date.Format("2006-01-02") != "2026-12-01" || !cells[1].InMonth {
		t.Errorf("cell[1] = %+v, want 2026-12-01 (InMonth=true)", cells[1])
	}
	if cells[31].Date.Format("2006-01-02") != "2026-12-31" || !cells[31].InMonth {
		t.Errorf("cell[31] = %+v, want 2026-12-31 (InMonth=true)", cells[31])
	}
	st := &datePickerState{}
	st.reset(time.Date(2026, 12, 17, 0, 0, 0, 0, time.Local))
	st.stepMonth(1)
	if st.viewYear != 2027 || st.viewMonth != time.January {
		t.Errorf("stepMonth(+1) = %d-%d, want 2027-1", st.viewYear, st.viewMonth)
	}
}

func TestDeadlineBadgeColorRamp(t *testing.T) {
	_, fg1 := deadlineBadgeColors(1, true)
	_, fg2 := deadlineBadgeColors(2, true)
	_, fg3 := deadlineBadgeColors(3, true)
	_, fg5 := deadlineBadgeColors(5, true)
	_, fg10 := deadlineBadgeColors(10, true)

	// 1-3d red ramp should deepen (lower R/G/B brightness) as days decrease.
	r1, _, _, _ := fg1.RGBA()
	r2, _, _, _ := fg2.RGBA()
	r3, _, _, _ := fg3.RGBA()
	if !(r1 < r2 && r2 < r3) {
		t.Errorf("expected 1d..3d red ramp to darken as days decrease: r1=%d r2=%d r3=%d", r1>>8, r2>>8, r3>>8)
	}
	// 4-7d orange vs >7d blue should be distinct hues.
	r5, _, b5, _ := fg5.RGBA()
	r10, _, b10, _ := fg10.RGBA()
	if !(r5 > b5 && b10 > r10) {
		t.Errorf("expected 5d orange (R>B) and 10d blue (B>R), got 5d=(%d,%d) 10d=(%d,%d)", r5>>8, b5>>8, r10>>8, b10>>8)
	}
}
