package main

import (
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/platform/typography"
)

const (
	// Header toggle button placed left of the mini-collapse button.
	labX, labY, labR float32 = 234, 30, 9

	// Expanded lab-sleep playground bounds (inside 400x520 card).
	labStageX, labStageY float32 = 28, 204
	labStageW, labStageH float32 = 344, 240

	// Bottom buttons in expanded lab-sleep mode: wake + reset timer.
	labWakeX, labWakeY   float32 = 76, 464
	labWakeW, labWakeH   float32 = 160, 32
	labResetX, labResetY float32 = 246, 464
	labResetW, labResetH float32 = 78, 32

	// Mini-bar lab-sleep exit button (placed left of lock & expand).
	miniLabExitX, miniLabExitY float32 = 328, 39

	// Win32 SetThreadExecutionState flags to keep the system awake (screen may
	// still turn off) while experimental timing is active.
	esContinuous     uint32 = 0x80000000
	esSystemRequired uint32 = 0x00000001
)

// ---- persisted continuous lab timer ----

func labElapsedFromData(ld labData, now time.Time) time.Duration {
	total := ld.ElapsedSec
	if ld.Active && ld.StartedAt > 0 {
		diff := now.Unix() - ld.StartedAt
		if diff > 0 {
			total += diff
		}
	}
	if total < 0 {
		total = 0
	}
	return time.Duration(total) * time.Second
}

func (s *panelState) labState() labData {
	if s == nil {
		return labData{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Lab
}

func (s *panelState) setLabActive(active bool, now time.Time) labData {
	if s == nil {
		return labData{}
	}
	s.mu.Lock()
	ld := s.data.Lab
	if active {
		if !ld.Active {
			ld.Active = true
			ld.StartedAt = now.Unix()
		}
	} else {
		if ld.Active && ld.StartedAt > 0 {
			if diff := now.Unix() - ld.StartedAt; diff > 0 {
				ld.ElapsedSec += diff
			}
		}
		ld.Active = false
		ld.StartedAt = 0
	}
	s.data.Lab = ld
	s.mu.Unlock()
	s.save()
	return ld
}

func (s *panelState) resetLabElapsed(now time.Time) labData {
	if s == nil {
		return labData{}
	}
	s.mu.Lock()
	ld := s.data.Lab
	ld.ElapsedSec = 0
	if ld.Active {
		ld.StartedAt = now.Unix()
	} else {
		ld.StartedAt = 0
	}
	s.data.Lab = ld
	s.mu.Unlock()
	s.save()
	return ld
}

func (m *appModel) currentLabElapsed(now time.Time) time.Duration {
	if m.panel != nil {
		return labElapsedFromData(m.panel.labState(), now)
	}
	if !m.labSince.IsZero() {
		return now.Sub(m.labSince)
	}
	return 0
}

func (m *appModel) setLabModeState(active bool, now time.Time) {
	m.labMode = active
	if m.panel != nil {
		ld := m.panel.setLabActive(active, now)
		if active && ld.StartedAt > 0 {
			m.labSince = time.Unix(ld.StartedAt, 0)
		} else {
			m.labSince = time.Time{}
		}
	} else if active {
		m.labSince = now
	}
	if active {
		m.labPlay.ensureInit(now)
		m.selected = -1
	}
	m.keepAwake.Set(active)
}

func (m *appModel) resetLabTimer(now time.Time) {
	if m.panel != nil {
		ld := m.panel.resetLabElapsed(now)
		if ld.StartedAt > 0 {
			m.labSince = time.Unix(ld.StartedAt, 0)
		} else {
			m.labSince = time.Time{}
		}
	} else if m.labMode {
		m.labSince = now
	}
}

// ---- Windows keep-awake controller (dedicated locked OS thread) ----

// keepAwakeController holds ES_CONTINUOUS | ES_SYSTEM_REQUIRED on a single
// locked OS thread so Windows won't auto-sleep while an experiment is running.
// Display power-off still works normally because ES_DISPLAY_REQUIRED is omitted.
type keepAwakeController struct {
	once sync.Once
	ch   chan bool
	stop chan struct{}
	done chan struct{}
}

func (k *keepAwakeController) ensureStarted() {
	k.once.Do(func() {
		k.ch = make(chan bool, 4)
		k.stop = make(chan struct{})
		k.done = make(chan struct{})
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			defer close(k.done)

			proc := syscall.NewLazyDLL("kernel32.dll").NewProc("SetThreadExecutionState")
			apply := func(on bool) {
				flags := esContinuous
				if on {
					flags |= esSystemRequired
				}
				_, _, _ = proc.Call(uintptr(flags))
			}
			defer apply(false)

			for {
				select {
				case <-k.stop:
					return
				case on := <-k.ch:
					apply(on)
				}
			}
		}()
	})
}

func (k *keepAwakeController) Set(on bool) {
	if k == nil {
		return
	}
	k.ensureStarted()
	select {
	case k.ch <- on:
	default:
		// Replace any queued stale transition with the latest state.
		select {
		case <-k.ch:
		default:
		}
		select {
		case k.ch <- on:
		default:
		}
	}
}

func (k *keepAwakeController) Close() {
	if k == nil || k.stop == nil {
		return
	}
	select {
	case <-k.stop:
		return
	default:
		close(k.stop)
	}
	select {
	case <-k.done:
	case <-time.After(time.Second):
	}
}

type labPetAction int

const (
	labActIdle labPetAction = iota
	labActWalk
	labActRun
	labActHop
)

type labPet struct {
	Agent       string
	Name        string
	X           float32 // normalized 0..1 along the stage width
	Lane        int     // 0..2 vertical depth lane in expanded mode
	VX          float32 // normalized units per second
	FacingLeft  bool
	Action      labPetAction
	NextChange  time.Time
	HopUntil    time.Time
	Bubble      string
	BubbleUntil time.Time
}

type labPlayground struct {
	initialized bool
	pets        [3]labPet
	lastTick    time.Time
	rng         *rand.Rand
}

func (lp *labPlayground) ensureInit(now time.Time) {
	if lp.initialized {
		return
	}
	lp.initialized = true
	lp.rng = rand.New(rand.NewSource(now.UnixNano()))
	lp.lastTick = now
	lp.pets = [3]labPet{
		{
			Agent:      agentAnti,
			Name:       "Gemini 猫",
			X:          0.22,
			Lane:       0,
			VX:         0.085,
			Action:     labActWalk,
			NextChange: now.Add(3 * time.Second),
		},
		{
			Agent:      agentCodex,
			Name:       "GPT 白龙",
			X:          0.52,
			Lane:       1,
			VX:         -0.075,
			FacingLeft: true,
			Action:     labActWalk,
			NextChange: now.Add(4 * time.Second),
		},
		{
			Agent:      agentTeamo,
			Name:       "Claude 蟹",
			X:          0.78,
			Lane:       2,
			VX:         0.095,
			Action:     labActRun,
			NextChange: now.Add(2500 * time.Millisecond),
		},
	}
}

// step advances the three pixel pets' autonomous wandering, hopping, and
// cute ambient thought bubbles.
func (lp *labPlayground) step(now time.Time) {
	lp.ensureInit(now)
	dt := float32(now.Sub(lp.lastTick).Seconds())
	lp.lastTick = now
	if dt < 0 {
		dt = 0
	}
	if dt > 0.35 {
		dt = 0.35
	}

	bubbles := []string{"♪", "✦", "♡", "zZ"}
	for i := range lp.pets {
		p := &lp.pets[i]
		if !p.HopUntil.IsZero() && now.After(p.HopUntil) {
			p.HopUntil = time.Time{}
			if p.Action == labActHop {
				p.Action = labActWalk
			}
		}
		if now.After(p.NextChange) {
			roll := lp.rng.Intn(100)
			switch {
			case roll < 26:
				p.Action = labActIdle
				p.VX = 0
				if lp.rng.Intn(3) == 0 {
					p.Bubble = "zZ"
					p.BubbleUntil = now.Add(2200 * time.Millisecond)
				}
				p.NextChange = now.Add(time.Duration(1800+lp.rng.Intn(2200)) * time.Millisecond)
			case roll < 76:
				p.Action = labActWalk
				speed := float32(0.065 + lp.rng.Float64()*0.045)
				if lp.rng.Intn(2) == 0 {
					speed = -speed
				}
				p.VX = speed
				p.FacingLeft = speed < 0
				if lp.rng.Intn(4) == 0 {
					p.Bubble = bubbles[lp.rng.Intn(3)]
					p.BubbleUntil = now.Add(1800 * time.Millisecond)
				}
				p.NextChange = now.Add(time.Duration(2200+lp.rng.Intn(2600)) * time.Millisecond)
			default:
				p.Action = labActRun
				speed := float32(0.13 + lp.rng.Float64()*0.06)
				if lp.rng.Intn(2) == 0 {
					speed = -speed
				}
				p.VX = speed
				p.FacingLeft = speed < 0
				p.Bubble = "♪"
				p.BubbleUntil = now.Add(1600 * time.Millisecond)
				p.NextChange = now.Add(time.Duration(1400+lp.rng.Intn(1800)) * time.Millisecond)
			}
		}

		if p.Action == labActWalk || p.Action == labActRun {
			p.X += p.VX * dt
			if p.X < 0.08 {
				p.X = 0.08
				p.VX = float32(math.Abs(float64(p.VX)))
				p.FacingLeft = false
			} else if p.X > 0.92 {
				p.X = 0.92
				p.VX = -float32(math.Abs(float64(p.VX)))
				p.FacingLeft = true
			}
		}
	}
}

// poke makes a clicked pet happily hop and emit a heart bubble.
func (lp *labPlayground) poke(idx int, now time.Time) {
	lp.ensureInit(now)
	if idx < 0 || idx >= len(lp.pets) {
		return
	}
	p := &lp.pets[idx]
	p.Action = labActHop
	p.HopUntil = now.Add(900 * time.Millisecond)
	p.NextChange = now.Add(1200 * time.Millisecond)
	p.Bubble = "♡"
	p.BubbleUntil = now.Add(1800 * time.Millisecond)
}

func labPetExpandedPos(p labPet) (cx, cy float32) {
	laneY := [3]float32{labStageY + 72, labStageY + 132, labStageY + 192}
	cx = labStageX + 26 + p.X*(labStageW-52)
	cy = laneY[p.Lane%3]
	return
}

func labPetMiniPos(p labPet) (cx, cy float32) {
	cx = 130 + p.X*164
	cy = 43
	return
}

// paintLabFlaskIcon draws a crisp minimalist Erlenmeyer flask icon centered at (cx, cy).
func paintLabFlaskIcon(p gui.Painter, cx, cy, s float32, col graphics.Color) {
	// Flask neck & rim
	p.DrawLine(geometry.Point{X: cx - 2.2*s, Y: cy - 4.6*s}, geometry.Point{X: cx + 2.2*s, Y: cy - 4.6*s}, 1.3*s, col)
	p.DrawLine(geometry.Point{X: cx - 1.3*s, Y: cy - 4.4*s}, geometry.Point{X: cx - 1.3*s, Y: cy - 1.5*s}, 1.2*s, col)
	p.DrawLine(geometry.Point{X: cx + 1.3*s, Y: cy - 4.4*s}, geometry.Point{X: cx + 1.3*s, Y: cy - 1.5*s}, 1.2*s, col)
	// Conical body outline
	body := graphics.MoveTo(cx-1.3*s, cy-1.5*s).
		LineTo(cx-4.5*s, cy+4.2*s).
		LineTo(cx+4.5*s, cy+4.2*s).
		LineTo(cx+1.3*s, cy-1.5*s).Close()
	p.DrawPath(body, 1.2*s, col)
	// Liquid fill inside bottom half
	liquid := graphics.MoveTo(cx-2.6*s, cy+1.4*s).
		LineTo(cx-4.0*s, cy+3.9*s).
		LineTo(cx+4.0*s, cy+3.9*s).
		LineTo(cx+2.6*s, cy+1.4*s).Close()
	p.FillPath(liquid, col)
}

// paintLabButton draws the header toggle to enter/exit "实验中" sleep mode.
func (w *calendarWidget) paintLabButton(p gui.Painter) {
	bg := graphics.RGBA(230, 239, 252, 255)
	fg := graphics.RGB(58, 86, 134)
	if w.hover == hitLabMode {
		bg = graphics.RGBA(204, 222, 250, 255)
		fg = graphics.RGB(28, 86, 198)
	}
	if w.model.labMode {
		bg = graphics.RGBA(37, 112, 232, 255)
		fg = graphics.RGB(255, 255, 255)
	}
	p.FillEllipse(geometry.Point{X: labX, Y: labY}, labR, labR, bg)
	paintLabFlaskIcon(p, labX, labY, 0.92, fg)
}

func formatLabElapsed(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	sec := int64(d.Seconds())
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%dh %02dm", h, m)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

// paintLabSleepExpanded renders the 400x520 sleep playground with all three
// pixel pets wandering freely and an "实验中" status badge.
func (w *calendarWidget) paintLabSleepExpanded(p gui.Painter, phase float64) {
	m := w.model
	now := time.Now()
	m.labPlay.step(now)

	var wt weatherData
	if m.tracker != nil {
		wt, _, _, _, _, _ = m.tracker.snapshot()
	}
	wk := classifyWeather(wt)

	// Minimal header: brand + lab toggle + mini collapse + lock.
	p.FillEllipse(geometry.Point{X: contentX + 1, Y: 30}, 2.8, 2.8, graphics.RGB(37, 112, 232))
	text(p, "AGENTCALENDAR", contentX+8, 20, 86, 20, 7.5,
		typography.FontWeightSemibold, graphics.RGB(74, 96, 134), typography.TextAlignBegin)
	w.paintLabButton(p)
	w.paintMiniButton(p)
	w.paintLock(p)

	// Live clock + prominent "实验中" status pill (icon + label centered as one unit).
	text(p, now.Format("15:04"), 28, 66, 344, 36, 26,
		typography.FontWeightSemibold, graphics.RGB(20, 34, 62), typography.TextAlignCenter)

	elapsed := formatLabElapsed(m.currentLabElapsed(now))
	pillText := "实验中 · " + elapsed
	tw := textWidth(pillText, 12, typography.FontWeightSemibold)
	if tw < 80 {
		tw = 88
	}
	pillW := float32(162)
	if tw+44 > pillW {
		pillW = tw + 44
	}
	pillX := (winW - pillW) / 2
	pillY := float32(114)
	p.FillRoundRect(geometry.Rect(pillX, pillY, pillW, 30), 15, graphics.RGBA(232, 243, 255, 235))
	p.DrawRoundRect(geometry.Rect(pillX, pillY, pillW, 30), 15, 1.2, breathBorderColor(phase))
	contentW := float32(14) + 6 + tw
	startX := pillX + (pillW-contentW)/2
	paintLabFlaskIcon(p, startX+6, pillY+15, 1.1, graphics.RGB(32, 98, 214))
	text(p, pillText, startX+18, pillY, tw+6, 30, 12,
		typography.FontWeightSemibold, graphics.RGB(28, 86, 198), typography.TextAlignBegin)

	text(p, "实验防休眠运行中 · 像素伙伴留守（点击互动）", 28, 156, 344, 18, 10,
		typography.FontWeightRegular, graphics.RGB(94, 114, 146), typography.TextAlignCenter)

	// Pixel pet playground stage (translucent frosted white-blue card).
	p.FillRoundRect(geometry.Rect(labStageX, labStageY, labStageW, labStageH), 18, graphics.RGBA(255, 255, 255, 152))
	p.DrawRoundRect(geometry.Rect(labStageX, labStageY, labStageW, labStageH), 18, 1, graphics.RGBA(198, 216, 242, 230))

	// Subtle layered horizon lines for the 3 depth lanes.
	for i := 0; i < 3; i++ {
		ly := labStageY + 95 + float32(i)*60
		p.DrawLine(geometry.Point{X: labStageX + 18, Y: ly}, geometry.Point{X: labStageX + labStageW - 18, Y: ly},
			1, graphics.RGBA(206, 222, 246, 150))
	}

	step := mascotRunStep(now)
	for _, pet := range m.labPlay.pets {
		cx, cy := labPetExpandedPos(pet)
		moving := pet.Action == labActWalk || pet.Action == labActRun
		hopOffset := float32(0)
		if pet.Action == labActHop && now.Before(pet.HopUntil) {
			frac := float64(pet.HopUntil.Sub(now)) / float64(900*time.Millisecond)
			hopOffset = -float32(math.Sin(frac*math.Pi*2)) * 10
			if hopOffset > 0 {
				hopOffset = -hopOffset
			}
		}
		petStep := step
		if pet.Action == labActWalk {
			petStep = int((now.UnixMilli() / 240) % 4)
		}
		paintAgentMascotFacing(p, pet.Agent, cx, cy+hopOffset, 46, moving, petStep, wk, pet.FacingLeft)

		// Ambient or poke reaction bubble above the pet.
		if pet.Bubble != "" && now.Before(pet.BubbleUntil) {
			bCol := agentQuotaColor(pet.Agent)
			if pet.Bubble == "♡" {
				bCol = graphics.RGB(232, 68, 96)
			}
			text(p, pet.Bubble, cx-14, cy+hopOffset-38, 28, 16, 12,
				typography.FontWeightBold, bCol, typography.TextAlignCenter)
		}
	}

	// Wake-up and reset-timer buttons at the bottom.
	wakeBg := graphics.RGBA(37, 112, 232, 240)
	if w.hover == hitLabMode {
		wakeBg = graphics.RGBA(26, 94, 212, 255)
	}
	p.FillRoundRect(geometry.Rect(labWakeX, labWakeY, labWakeW, labWakeH), 16, wakeBg)
	text(p, "结束实验 · 唤醒窗口", labWakeX, labWakeY, labWakeW, labWakeH, 11,
		typography.FontWeightSemibold, graphics.RGB(255, 255, 255), typography.TextAlignCenter)

	resetBg := graphics.RGBA(230, 239, 252, 245)
	resetFg := graphics.RGB(64, 88, 132)
	if w.hover == hitLabReset {
		resetBg = graphics.RGBA(212, 228, 252, 255)
		resetFg = graphics.RGB(28, 86, 198)
	}
	p.FillRoundRect(geometry.Rect(labResetX, labResetY, labResetW, labResetH), 16, resetBg)
	text(p, "重置计时", labResetX, labResetY, labResetW, labResetH, 10.5,
		typography.FontWeightSemibold, resetFg, typography.TextAlignCenter)
}

// paintLabSleepMini renders the 400x78 mini pill bar in "实验中" sleep mode:
// left status badge, middle 3 pixel pets strolling together, right wake/lock/expand.
func (w *calendarWidget) paintLabSleepMini(p gui.Painter, phase float64) {
	m := w.model
	now := time.Now()
	m.labPlay.step(now)

	pill := geometry.Rect(0, 0, miniW, miniH)
	p.FillRoundRect(pill, 30, graphics.RGBA(248, 251, 255, 255))
	pillBorder := geometry.Rect(1, 1, miniW-2, miniH-2)
	p.DrawRoundRect(pillBorder, 29, 1.5, breathBorderColor(phase))

	var wt weatherData
	if m.tracker != nil {
		wt, _, _, _, _, _ = m.tracker.snapshot()
	}
	wk := classifyWeather(wt)

	// Left "实验中" badge with breathing dot and flask icon.
	auraR := float32(6.5 + 3.5*phase)
	auraA := byte(math.Round(30 + 62*phase))
	p.FillEllipse(geometry.Point{X: 16, Y: miniH / 2}, auraR, auraR, graphics.RGBA(56, 138, 246, auraA))
	p.FillEllipse(geometry.Point{X: 16, Y: miniH / 2}, 4, 4, graphics.RGB(37, 112, 232))

	p.FillRoundRect(geometry.Rect(27, 15, 82, 48), 14, graphics.RGBA(230, 241, 255, 245))
	miniTw := textWidth("实验中", 11, typography.FontWeightBold)
	if miniTw < 28 {
		miniTw = 34
	}
	miniStartX := 27 + (82-(12+5+miniTw))/2
	paintLabFlaskIcon(p, miniStartX+5, 30, 0.95, graphics.RGB(32, 98, 214))
	text(p, "实验中", miniStartX+15, 21, miniTw+4, 18, 11,
		typography.FontWeightBold, graphics.RGB(28, 86, 198), typography.TextAlignBegin)
	text(p, formatLabElapsed(m.currentLabElapsed(now)), 27, 41, 82, 16, 10,
		typography.FontWeightSemibold, graphics.RGB(72, 102, 152), typography.TextAlignCenter)

	// Middle playground: all three pixel pets roaming together.
	step := mascotRunStep(now)
	for _, pet := range m.labPlay.pets {
		cx, cy := labPetMiniPos(pet)
		moving := pet.Action == labActWalk || pet.Action == labActRun
		hopOffset := float32(0)
		if pet.Action == labActHop && now.Before(pet.HopUntil) {
			frac := float64(pet.HopUntil.Sub(now)) / float64(900*time.Millisecond)
			hopOffset = -float32(math.Sin(frac*math.Pi*2)) * 6
			if hopOffset > 0 {
				hopOffset = -hopOffset
			}
		}
		petStep := step
		if pet.Action == labActWalk {
			petStep = int((now.UnixMilli() / 240) % 4)
		}
		paintAgentMascotFacing(p, pet.Agent, cx, cy+hopOffset, 34, moving, petStep, wk, pet.FacingLeft)
		if pet.Bubble != "" && now.Before(pet.BubbleUntil) {
			bCol := agentQuotaColor(pet.Agent)
			if pet.Bubble == "♡" {
				bCol = graphics.RGB(232, 68, 96)
			}
			text(p, pet.Bubble, cx-10, cy+hopOffset-28, 20, 14, 10,
				typography.FontWeightBold, bCol, typography.TextAlignCenter)
		}
	}

	// Right controls: exit lab sleep (flask), lock, expand (radius 10, evenly spaced).
	exitBg := graphics.RGBA(37, 112, 232, 240)
	if w.hover == hitLabMode {
		exitBg = graphics.RGBA(24, 92, 210, 255)
	}
	p.FillEllipse(geometry.Point{X: miniLabExitX, Y: miniLabExitY}, 10, 10, exitBg)
	paintLabFlaskIcon(p, miniLabExitX, miniLabExitY, 0.9, graphics.RGB(255, 255, 255))

	// Lock button.
	lockBg := graphics.RGBA(230, 239, 252, 255)
	if w.hover == hitLock {
		lockBg = graphics.RGBA(206, 224, 250, 255)
	}
	if m.locked {
		lockBg = graphics.RGBA(37, 112, 232, 255)
	}
	p.FillEllipse(geometry.Point{X: miniLockX, Y: miniLockY}, 10, 10, lockBg)
	lockCol := graphics.RGB(64, 88, 132)
	if m.locked {
		lockCol = graphics.RGB(255, 255, 255)
	}
	p.FillRoundRect(geometry.Rect(miniLockX-4.2, miniLockY-0.8, 8.4, 6.4), 1.8, lockCol)
	p.DrawLine(geometry.Point{X: miniLockX - 2.5, Y: miniLockY - 0.8}, geometry.Point{X: miniLockX - 2.5, Y: miniLockY - 4.6}, 1.5, lockCol)
	p.DrawLine(geometry.Point{X: miniLockX - 2.5, Y: miniLockY - 4.6}, geometry.Point{X: miniLockX + 2.5, Y: miniLockY - 4.6}, 1.5, lockCol)
	if m.locked {
		p.DrawLine(geometry.Point{X: miniLockX + 2.5, Y: miniLockY - 4.6}, geometry.Point{X: miniLockX + 2.5, Y: miniLockY - 0.8}, 1.5, lockCol)
	}

	// Expand button.
	expBg := graphics.RGBA(218, 233, 254, 255)
	expFg := graphics.RGB(32, 98, 214)
	if w.hover == hitMini {
		expBg = graphics.RGBA(37, 112, 232, 255)
		expFg = graphics.RGB(255, 255, 255)
	}
	p.FillEllipse(geometry.Point{X: miniExpandX, Y: miniExpandY}, 10, 10, expBg)
	p.DrawLine(geometry.Point{X: miniExpandX - 4.0, Y: miniExpandY - 1.5}, geometry.Point{X: miniExpandX, Y: miniExpandY + 2.5}, 1.8, expFg)
	p.DrawLine(geometry.Point{X: miniExpandX, Y: miniExpandY + 2.5}, geometry.Point{X: miniExpandX + 4.0, Y: miniExpandY - 1.5}, 1.8, expFg)
}

func (m *appModel) labHitTest(dp geometry.Point) int {
	if m.mini {
		if pointInCircle(dp, miniExpandX, miniExpandY, 13) {
			return hitMini
		}
		if pointInCircle(dp, miniLockX, miniLockY, 13) {
			return hitLock
		}
		if pointInCircle(dp, miniLabExitX, miniLabExitY, 13) {
			return hitLabMode
		}
		for i, pet := range m.labPlay.pets {
			cx, cy := labPetMiniPos(pet)
			if pointInCircle(dp, cx, cy, 20) {
				return hitLabPetMin + i
			}
		}
		return hitNone
	}
	if pointInCircle(dp, labX, labY, labR+3) || pointInRect(dp, labWakeX, labWakeY, labWakeW, labWakeH) {
		return hitLabMode
	}
	if pointInRect(dp, labResetX, labResetY, labResetW, labResetH) {
		return hitLabReset
	}
	if pointInCircle(dp, miniX, miniY, miniR+3) {
		return hitMini
	}
	if pointInCircle(dp, lockX, lockY, lockR+3) {
		return hitLock
	}
	for i, pet := range m.labPlay.pets {
		cx, cy := labPetExpandedPos(pet)
		if pointInCircle(dp, cx, cy, 26) {
			return hitLabPetMin + i
		}
	}
	return hitNone
}
