//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var user = syscall.NewLazyDLL("user32.dll")
var gdi = syscall.NewLazyDLL("gdi32.dll")
var kernel = syscall.NewLazyDLL("kernel32.dll")
var shell = syscall.NewLazyDLL("shell32.dll")
var (
	register   = user.NewProc("RegisterClassExW")
	create     = user.NewProc("CreateWindowExW")
	def        = user.NewProc("DefWindowProcW")
	show       = user.NewProc("ShowWindow")
	update     = user.NewProc("UpdateWindow")
	getmsg     = user.NewProc("GetMessageW")
	translate  = user.NewProc("TranslateMessage")
	dispatch   = user.NewProc("DispatchMessageW")
	postquit   = user.NewProc("PostQuitMessage")
	destroy    = user.NewProc("DestroyWindow")
	move       = user.NewProc("MoveWindow")
	client     = user.NewProc("GetClientRect")
	invalidate = user.NewProc("InvalidateRect")
	begin      = user.NewProc("BeginPaint")
	end        = user.NewProc("EndPaint")
	send       = user.NewProc("SendMessageW")
	getText    = user.NewProc("GetWindowTextW")
	getLen     = user.NewProc("GetWindowTextLengthW")
	setText    = user.NewProc("SetWindowTextW")
	message    = user.NewProc("MessageBoxW")
	loadCursor = user.NewProc("LoadCursorW")
	loadIcon   = user.NewProc("LoadIconW")
	fill       = user.NewProc("FillRect")
	drawText   = user.NewProc("DrawTextW")
	getDC      = user.NewProc("GetDC")
	releaseDC  = user.NewProc("ReleaseDC")
	isDialog   = user.NewProc("IsDialogMessageW")
	brush      = gdi.NewProc("CreateSolidBrush")
	del        = gdi.NewProc("DeleteObject")
	selectObj  = gdi.NewProc("SelectObject")
	color      = gdi.NewProc("SetTextColor")
	bkMode     = gdi.NewProc("SetBkMode")
	font       = gdi.NewProc("CreateFontW")
	pen        = gdi.NewProc("CreatePen")
	moveTo     = gdi.NewProc("MoveToEx")
	lineTo     = gdi.NewProc("LineTo")
	ellipse    = gdi.NewProc("Ellipse")
	memDC      = gdi.NewProc("CreateCompatibleDC")
	bitmap     = gdi.NewProc("CreateCompatibleBitmap")
	bitblt     = gdi.NewProc("BitBlt")
	delDC      = gdi.NewProc("DeleteDC")
	getModule  = kernel.NewProc("GetModuleHandleW")
	shellOpen  = shell.NewProc("ShellExecuteW")
)

type Rect struct{ L, T, R, B int32 }
type Point struct{ X, Y int32 }
type Paint struct {
	DC                 uintptr
	Erase              int32
	R                  Rect
	Restore, IncUpdate int32
	Reserved           [32]byte
}
type Msg struct {
	H       uintptr
	Message uint32
	W, L    uintptr
	Time    uint32
	Pt      Point
	Private uint32
}
type WClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	SmallIcon                          uintptr
}

const (
	wmDestroy    = 2
	wmSize       = 5
	wmPaint      = 15
	wmErase      = 20
	wmCommand    = 0x111
	wmMinMax     = 0x24
	wmClose      = 0x10
	wmSetFont    = 0x30
	wsChild      = 0x40000000
	wsVisible    = 0x10000000
	wsTab        = 0x10000
	wsBorder     = 0x800000
	wsVScroll    = 0x200000
	wsOverlapped = 0xcf0000
	cbAdd        = 0x143
	cbSet        = 0x14e
	cbGet        = 0x147
	lbAdd        = 0x180
	lbGet        = 0x188
	lbSet        = 0x186
)
const (
	idDash     = 101
	idLog      = 102
	idHistory  = 103
	idRank     = 104
	idRankSave = 105
	idSave     = 106
	idCancel   = 107
	idList     = 108
	idEdit     = 109
	idDelete   = 110
	idExport   = 111
	idFolder   = 112
	idReset    = 113
	idImport   = 114
	idCoach    = 115
)

var state State
var dataFile string
var hwnd, inst uintptr
var tab = 0
var editing = -1
var selected = -1
var controls = map[int]uintptr{}
var width, height = 1080, 760
var fonts map[string]uintptr
var draft Match
var imported bool

const idPlayerName = 221
const idPlayerSave = 120

var rankChoices = ranks
var fields = []struct {
	id         int
	key, label string
}{{201, "date", "Date (YYYY-MM-DD)"}, {202, "result", "Result"}, {203, "rank", "Rank after match"}, {204, "award", "Award"}, {205, "k", "Eliminations"}, {206, "d", "Deaths"}, {207, "a", "Assists"}, {208, "final", "Final hits"}, {209, "damage", "Damage dealt"}, {210, "healing", "Healing"}, {211, "blocked", "Damage blocked"}, {212, "accuracy", "Accuracy (%)"}, {213, "minutes", "Duration (minutes, optional)"}, {214, "notes", "Notes (optional)"}}

func u(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return p
}
func ptr(p *uint16) uintptr   { return uintptr(unsafe.Pointer(p)) }
func rgb(r, g, b int) uintptr { return uintptr(r | g<<8 | b<<16) }

var bg = rgb(16, 21, 30)
var panel = rgb(26, 34, 46)
var panel2 = rgb(34, 44, 58)
var line = rgb(49, 62, 79)
var white = rgb(235, 241, 249)
var muted = rgb(157, 173, 194)
var cyan = rgb(93, 210, 229)
var gold = rgb(246, 190, 102)
var green = rgb(92, 215, 157)
var red = rgb(244, 124, 129)

func rect(dc uintptr, x, y, w, h int, c uintptr) {
	if w <= 0 || h <= 0 {
		return
	}
	r := Rect{int32(x), int32(y), int32(x + w), int32(y + h)}
	b, _, _ := brush.Call(c)
	fill.Call(dc, uintptr(unsafe.Pointer(&r)), b)
	del.Call(b)
}
func txt(dc uintptr, s string, x, y, w, h int, f string, c uintptr, flags uintptr) {
	if w <= 0 || h <= 0 {
		return
	}
	r := Rect{int32(x), int32(y), int32(x + w), int32(y + h)}
	old, _, _ := selectObj.Call(dc, fonts[f])
	color.Call(dc, c)
	bkMode.Call(dc, 1)
	drawText.Call(dc, ptr(u(s)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags|0x800)
	selectObj.Call(dc, old)
}
func label(dc uintptr, s string, x, y, w, h int, f string, c uintptr) {
	txt(dc, s, x, y, w, h, f, c, 0x20|0x4|0x8000)
}
func rule(dc uintptr, x1, y1, x2, y2 int, c uintptr, th int) {
	p, _, _ := pen.Call(0, uintptr(th), c)
	o, _, _ := selectObj.Call(dc, p)
	moveTo.Call(dc, uintptr(x1), uintptr(y1), 0)
	lineTo.Call(dc, uintptr(x2), uintptr(y2))
	selectObj.Call(dc, o)
	del.Call(p)
}
func dot(dc uintptr, x, y, r int, c uintptr) {
	b, _, _ := brush.Call(c)
	p, _, _ := pen.Call(0, 1, c)
	ob, _, _ := selectObj.Call(dc, b)
	op, _, _ := selectObj.Call(dc, p)
	ellipse.Call(dc, uintptr(x-r), uintptr(y-r), uintptr(x+r), uintptr(y+r))
	selectObj.Call(dc, ob)
	selectObj.Call(dc, op)
	del.Call(b)
	del.Call(p)
}
func redraw() {
	if hwnd != 0 {
		invalidate.Call(hwnd, 0, 0)
	}
}
func msg(s string) { message.Call(hwnd, ptr(u(s)), ptr(u("Ultron Tracker")), 0x40) }
func ask(s string) bool {
	r, _, _ := message.Call(hwnd, ptr(u(s)), ptr(u("Ultron Tracker")), 0x24|0x100)
	return r == 6
}
func change(s State) bool {
	if e := save(dataFile, s); e != nil {
		msg("Could not save changes:\n" + e.Error())
		return false
	}
	state = s
	return true
}
func control(id int, kind, s string, style uintptr) {
	h, _, _ := create.Call(0, ptr(u(kind)), ptr(u(s)), wsChild|wsVisible|wsTab|style, 0, 0, 1, 1, hwnd, uintptr(id), inst, 0)
	controls[id] = h
	f := fonts["body"]
	if id == idList {
		f = fonts["mono"]
	}
	send.Call(h, wmSetFont, f, 1)
}
func button(id int, s string) { control(id, "BUTTON", s, 0) }
func combo(id int, choices []string, current string) {
	control(id, "COMBOBOX", "", 3|wsVScroll)
	h := controls[id]
	i := 0
	for j, v := range choices {
		send.Call(h, cbAdd, 0, ptr(u(v)))
		if v == current {
			i = j
		}
	}
	send.Call(h, cbSet, uintptr(i), 0)
}
func edit(id int, s string, multi bool) {
	style := uintptr(wsBorder | 0x80)
	if multi {
		style = wsBorder | 4 | 0x40 | wsVScroll
	}
	control(id, "EDIT", s, style)
}
func value(id int) string {
	h := controls[id]
	n, _, _ := getLen.Call(h)
	b := make([]uint16, n+1)
	getText.Call(h, uintptr(unsafe.Pointer(&b[0])), n+1)
	return syscall.UTF16ToString(b)
}
func comboValue(id int, choices []string) string {
	i, _, _ := send.Call(controls[id], cbGet, 0, 0)
	if i >= uintptr(len(choices)) {
		return ""
	}
	return choices[i]
}
func place(id, x, y, w, h int) {
	if c := controls[id]; c != 0 {
		move.Call(c, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 1)
	}
}
func fresh() Match {
	return Match{Date: time.Now().Format("2006-01-02"), Win: true, Rank: state.Rank, Award: "None"}
}
func rebuild() {
	for _, h := range controls {
		destroy.Call(h)
	}
	controls = map[int]uintptr{}
	button(idDash, "Dashboard")
	button(idLog, "Log match")
	button(idHistory, "History / export")
	button(idImport, "Import screenshot")
	button(idCoach, "Analytics")
	button(idTraining, "Ultron coach")
	button(idUpdates, "Updates")
	button(idInsights, "Insights")
	button(idBenchmark, "Benchmarks")
	button(idSync, "Account sync")
	switch tab {
	case 0:
		combo(idRank, rankChoices, state.Rank)
		button(idRankSave, "Update rank")
		edit(idPlayerName, state.Player, false)
		button(idPlayerSave, "Save name")
	case 1:
		g := draft
		result := "Loss"
		if g.Win {
			result = "Win"
		}
		edit(201, g.Date, false)
		combo(202, []string{"Win", "Loss"}, result)
		combo(203, rankChoices, g.Rank)
		combo(204, []string{"None", "MVP", "SVP"}, g.Award)
		vals := []int{g.K, g.D, g.A, g.Final, g.Damage, g.Healing, g.Blocked, g.Accuracy}
		for i, v := range vals {
			s := strconv.Itoa(v)
			if i == 6 && g.BlockedUnknown {
				s = ""
			}
			if (editing < 0 && !imported) || v < 0 {
				s = ""
			}
			edit(205+i, s, false)
		}
		m := ""
		if g.Minutes > 0 {
			m = strconv.FormatFloat(g.Minutes, 'f', -1, 64)
		}
		edit(213, m, false)
		edit(214, g.Notes, true)
		edit(215, g.Map, false)
		combo(216, []string{"Unknown", "Iron Man", "Peni Parker", "Other", "None"}, g.Teamup)
		combo(217, []string{"Unknown", "1 Strategist", "2 Strategists", "3 Strategists", "4+ Strategists"}, g.Composition)
		edit(218, g.Replay, false)
		edit(219, g.Points, false)
		edit(225, g.Allies, false)
		edit(226, g.Enemies, false)
		button(idSave, "Save match")
		button(idCancel, "Cancel")
	case 2:
		control(idList, "LISTBOX", "", wsBorder|wsVScroll|1|0x100)
		for i := len(state.Games) - 1; i >= 0; i-- {
			g := state.Games[i]
			r := "LOSS"
			if g.Win {
				r = "WIN"
			}
			s := fmt.Sprintf("%03d  %-10s  %-4s  %3d/%-3d/%-3d  %8s  %8s  %3d%%  %-4s", i+1, g.Date, r, g.K, g.D, g.A, num(g.Damage), num(g.Healing), g.Accuracy, g.Award)
			send.Call(controls[idList], lbAdd, 0, ptr(u(s)))
		}
		if len(state.Games) > 0 {
			if selected < 0 || selected >= len(state.Games) {
				selected = len(state.Games) - 1
			}
			send.Call(controls[idList], lbSet, uintptr(len(state.Games)-1-selected), 0)
		} else {
			selected = -1
		}
		button(idEdit, "Edit match")
		button(idDelete, "Delete match")
		button(idExport, "Export CSV")
		button(idFolder, "Open data folder")
	case 8:
		syncControls()
	case 7:
		benchmarkControls()
	case 6:
		trainingControls()
	case 5:
		insightsControls()
	case 4:
		button(idInstallUpdate, "Install release ZIP")
		button(idUpdateBackups, "Open backups")
		edit(idFeedURL, storedFeed(), false)
		button(idCheckUpdate, "Check for updates")
	}
	layout()
	redraw()
}

var navItems = []struct{ id, tab, x, w int }{
	{idDash, 0, 24, 91}, {idLog, 1, 119, 76}, {idHistory, 2, 199, 110}, {idImport, -1, 313, 115}, {idCoach, 3, 432, 75}, {idTraining, 6, 511, 95}, {idInsights, 5, 610, 66}, {idBenchmark, 7, 680, 98}, {idSync, 8, 782, 103}, {idUpdates, 4, 889, 76},
}

func layout() {
	for _, n := range navItems {
		place(n.id, n.x, 83, n.w, 31)
	}
	switch tab {
	case 0:
		place(idRank, width-345, 28, 205, 250)
		place(idRankSave, width-132, 28, 108, 30)
		place(idPlayerName, 180, height-72, 220, 28)
		place(idPlayerSave, 410, height-72, 110, 28)
	case 1:
		gap := 18
		cw := (width - 48 - 3*gap) / 4
		for i, f := range fields {
			if i >= 13 {
				break
			}
			x := 24 + (i%4)*(cw+gap)
			y := 178 + (i/4)*61
			h := 29
			if i == 1 || i == 2 || i == 3 {
				h = 250
			}
			place(f.id, x, y, cw, h)
		}
		place(215, 24+(cw+gap), 361, cw, 29)
		place(216, 24+2*(cw+gap), 361, cw, 200)
		place(217, 24+3*(cw+gap), 361, cw, 200)
		place(218, 24, 422, cw, 29)
		place(219, 24+(cw+gap), 422, cw, 29)
		place(225, 24+2*(cw+gap), 422, cw, 29)
		place(226, 24+3*(cw+gap), 422, cw, 29)
		place(214, 24, 483, width-48, 80)
		place(idSave, width-164, 580, 140, 35)
		place(idCancel, width-275, 580, 103, 35)
	case 2:
		place(idList, 24, 179, width-48, height-405)
		y := height - 214
		place(idEdit, 24, y, 120, 32)
		place(idDelete, 152, y, 120, 32)
		place(idExport, width-268, y, 120, 32)
		place(idFolder, width-140, y, 116, 32)
	case 8:
		syncLayout()
	case 7:
		benchmarkLayout()
	case 6:
		trainingLayout()
	case 5:
		insightsLayout()
	case 4:
		place(idInstallUpdate, 24, 372, 185, 34)
		place(idUpdateBackups, 221, 372, 160, 34)
		place(idFeedURL, 38, 540, width-76, 30)
		place(idCheckUpdate, 24, 598, 185, 34)
	}
}
func openTab(t int) {
	tab = t
	editing = -1
	imported = false
	if t == 1 {
		draft = fresh()
	}
	rebuild()
}
func paint(dc uintptr) {
	rect(dc, 0, 0, width, height, bg)
	label(dc, "ULTRON  /  COMPETITIVE TRACKER", 24, 18, width-380, 20, "small", cyan)
	label(dc, "Road to Eternity", 24, 39, width-380, 36, "title", white)
	if tab != 0 {
		label(dc, state.Rank, width-345, 26, 320, 35, "section", gold)
	}
	rule(dc, 24, 124, width-24, 124, line, 1)
	for _, n := range navItems {
		if n.tab == tab {
			rect(dc, n.x, 116, n.w, 3, cyan)
			break
		}
	}
	switch tab {
	case 0:
		dashboard(dc)
	case 1:
		formPaint(dc)
	case 2:
		historyPaint(dc)
	case 3:
		analyticsPaint(dc)
	case 4:
		updatePaint(dc)
	case 8:
		syncPaint(dc)
	case 7:
		benchmarkPaint(dc)
	case 6:
		trainingPaint(dc)
	case 5:
		insightsPaint(dc)
	}
	rule(dc, 24, height-35, width-24, height-35, line, 1)
	footer := "LOCAL DATA  /  Optional API sync"
	if len(watchQueue) > 0 {
		footer += fmt.Sprintf("  |  %d screenshot(s) waiting in Insights", len(watchQueue))
	}
	label(dc, footer, 24, height-31, width-48, 24, "small", muted)
}
func card(dc uintptr, x, y, w, h int, heading, val, sub string, c uintptr) {
	rect(dc, x, y, w, h, panel)
	rect(dc, x, y, 3, h, c)
	label(dc, heading, x+15, y+8, w-28, 21, "small", muted)
	label(dc, val, x+15, y+31, w-28, 38, "big", c)
	label(dc, sub, x+15, y+70, w-28, 18, "small", muted)
}
func dashboard(dc uintptr) {
	s := stats(state.Games)
	gap := 12
	cw := (width - 48 - 3*gap) / 4
	v := []struct {
		h, v, sub string
		c         uintptr
	}{{"LOGGED WIN RATE", fmt.Sprintf("%.1f%%", s.wr()), fmt.Sprintf("%d wins / %d losses", s.W, s.N-s.W), green}, {"OVERALL KDA", kda(s.K, s.D, s.A), fmt.Sprintf("%d / %d / %d", s.K, s.D, s.A), cyan}, {"AVG. DEATHS", fmt.Sprintf("%.1f", div(s.D, s.N)), "Per match", gold}, {"AVG. ACCURACY", fmt.Sprintf("%.1f%%", div(s.Accuracy, s.N)), "Unweighted match average", white}}
	for i, m := range v {
		card(dc, 24+i*(cw+gap), 140, cw, 96, m.h, m.v, m.sub, m.c)
	}
	y := 248
	rect(dc, 24, y, width-48, 111, panel)
	label(dc, fmt.Sprintf("MATCH RECORD   /   %d matches logged", s.N), 38, y+5, width-80, 22, "section", white)
	bw := width - 76
	rect(dc, 38, y+34, bw, 10, panel2)
	if s.N > 0 {
		w := int(float64(bw) * s.wr() / 100)
		rect(dc, 38, y+34, w, 10, green)
		rect(dc, 38+w, y+34, bw-w, 10, red)
	}
	label(dc, fmt.Sprintf("%d W    %d L    /    %d MVP or SVP", s.W, s.N-s.W, s.Awards), 38, y+48, width-80, 22, "small", muted)
	// A tier roadmap reflects the manually recorded rank, not an estimated rating.
	tiers := []string{"Bronze", "Silver", "Gold", "Platinum", "Diamond", "Grandmaster", "Celestial", "Eternity", "One Above All"}
	step := (width - 76) / len(tiers)
	for i, t := range tiers {
		xx := 38 + i*step
		c := panel2
		tc := muted
		if strings.HasPrefix(state.Rank, t) {
			c = gold
			tc = bg
		}
		rect(dc, xx, y+76, step-5, 25, c)
		txt(dc, t, xx+2, y+76, step-9, 25, "small", tc, 0x20|0x4|0x1|0x8000)
	}
	y = 371
	ch := height - 371 - 142
	if ch < 130 {
		ch = 130
	}
	half := (width - 60) / 2
	graph(dc, 24, y, half, ch, "KDA  /  LAST 15 MATCHES", false)
	graph(dc, 36+half, y, width-60-half, ch, "DEATHS  /  LAST 15 MATCHES", true)
	y += ch + 10
	rect(dc, 24, y, width-48, 94, panel)
	label(dc, "AVERAGES", 38, y+5, 130, 20, "small", muted)
	metrics := []string{fmt.Sprintf("%s damage", num(int(div(s.Damage, s.N)))), fmt.Sprintf("%s healing", num(int(div(s.Healing, s.N)))), fmt.Sprintf("%.1f final hits", div(s.Final, s.N))}
	if s.Timed > 0 && s.Minutes > 0 {
		metrics[0] = fmt.Sprintf("%s dmg / 10m", num(int(float64(s.TimedDamage)*10/s.Minutes)))
		metrics[1] = fmt.Sprintf("%s heal / 10m", num(int(float64(s.TimedHealing)*10/s.Minutes)))
	}
	mw := (width - 76) / 3
	for i, m := range metrics {
		label(dc, m, 38+i*mw, y+23, mw-6, 28, "section", white)
	}
	label(dc, "In-game name for OCR", 38, height-72, 140, 28, "small", gold)
}
func graph(dc uintptr, x, y, w, h int, title string, deaths bool) {
	rect(dc, x, y, w, h, panel)
	label(dc, title, x+14, y+6, w-28, 24, "small", muted)
	gs := state.Games
	if len(gs) > 15 {
		gs = gs[len(gs)-15:]
	}
	if len(gs) == 0 {
		label(dc, "No matches yet", x+14, y+35, w-28, 30, "body", muted)
		return
	}
	vals := make([]float64, len(gs))
	max := 1.0
	for i, g := range gs {
		if deaths {
			vals[i] = float64(g.D)
		} else if g.D > 0 {
			vals[i] = div(g.K+g.A, g.D)
		} else {
			vals[i] = -1
		}
		if vals[i] > max {
			max = vals[i]
		}
	}
	max *= 1.1
	left := x + 40
	right := x + w - 20
	top := y + 40
	bottom := y + h - 27
	if bottom <= top {
		return
	}
	for i := 0; i <= 2; i++ {
		yy := bottom - (bottom-top)*i/2
		rule(dc, left, yy, right, yy, line, 1)
		label(dc, fmt.Sprintf("%.0f", max*float64(i)/2), x+5, yy-9, 32, 18, "small", muted)
	}
	cc := cyan
	if deaths {
		cc = gold
	}
	prevX, prevY := 0, 0
	prev := false
	for i, v := range vals {
		xx := (left + right) / 2
		if len(vals) > 1 {
			xx = left + i*(right-left)/(len(vals)-1)
		}
		if v < 0 {
			prev = false
			label(dc, "P", xx-7, top-3, 16, 18, "small", gold)
		} else {
			yy := bottom - int(v/max*float64(bottom-top))
			if prev {
				rule(dc, prevX, prevY, xx, yy, cc, 2)
			}
			dot(dc, xx, yy, 4, cc)
			prevX, prevY, prev = xx, yy, true
		}
		if len(vals) <= 8 || i == 0 || i == len(vals)-1 {
			label(dc, fmt.Sprint(len(state.Games)-len(vals)+i+1), xx-6, bottom+4, 24, 18, "small", muted)
		}
	}
}
func formPaint(dc uintptr) {
	title := "Add a competitive match"
	if imported {
		title = "Review imported match — confirm rank, result, award and all numbers"
	}
	if editing >= 0 {
		title = fmt.Sprintf("Edit match %d", editing+1)
	}
	label(dc, title, 24, 132, width-48, 30, "section", white)
	gap := 18
	cw := (width - 48 - 3*gap) / 4
	for i, f := range fields {
		if i >= 13 {
			break
		}
		x := 24 + (i%4)*(cw+gap)
		y := 178 + (i/4)*61
		label(dc, f.label, x, y-22, cw, 20, "small", muted)
	}
	for i, l := range []string{"Map (optional)", "Team-up", "Team composition", "Replay code", "Rank points change (+/-)"} {
		x := 24 + (cw+gap)*(i+1)
		y := 339
		if i >= 3 {
			x = 24 + (cw+gap)*(i-3)
			y = 400
		}
		label(dc, l, x, y, cw, 20, "small", muted)
	}
	label(dc, "Allied heroes (comma-separated)", 24+2*(cw+gap), 400, cw, 20, "small", muted)
	label(dc, "Enemy heroes (comma-separated)", 24+3*(cw+gap), 400, cw, 20, "small", muted)
	label(dc, "Notes (optional): positioning, drone choices", 24, 461, width-48, 20, "small", muted)
	label(dc, "Enter 0 if a statistic is zero. Duration is optional; per-10 stats use only timed games.", 24, 625, width-48, 28, "small", muted)
}
func historyPaint(dc uintptr) {
	label(dc, "Match history", 24, 132, width-48, 26, "section", white)
	label(dc, "#    DATE        RESULT    K / D / A         DAMAGE   HEALING   ACC.  AWARD", 28, 157, width-56, 20, "mono", muted)
	y := height - 170
	rect(dc, 24, y, width-48, 123, panel)
	if selected >= 0 && selected < len(state.Games) {
		g := state.Games[selected]
		r := "LOSS"
		cc := red
		if g.Win {
			r = "WIN"
			cc = green
		}
		label(dc, fmt.Sprintf("MATCH %d   /   %s   /   %s", selected+1, r, g.Rank), 38, y+7, width-76, 25, "section", cc)
		label(dc, fmt.Sprintf("KDA %s   |   %d final hits   |   %s blocked   |   Duration: %s", kda(g.K, g.D, g.A), g.Final, blockedDisplay(g), duration(g.Minutes)), 38, y+36, width-76, 25, "body", white)
		n := strings.TrimSpace(strings.Join([]string{g.Map, g.Teamup, g.Composition, g.Replay, g.Points, g.Allies, g.Enemies, g.Notes}, "  |  "))
		if n == "" {
			n = "No notes recorded."
		}
		txt(dc, n, 38, y+66, width-76, 50, "small", muted, 0x10|0x8000)
	} else {
		label(dc, "No match selected", 38, y+10, width-76, 26, "body", muted)
	}
}
func duration(v float64) string {
	if v <= 0 {
		return "Not recorded"
	}
	return fmt.Sprintf("%.1f min", v)
}
func saveMatch() {
	g := Match{Date: strings.TrimSpace(value(201)), Win: comboValue(202, []string{"Win", "Loss"}) == "Win", Rank: comboValue(203, rankChoices), Award: comboValue(204, []string{"None", "MVP", "SVP"}), Notes: value(214), Map: strings.TrimSpace(value(215)), Teamup: comboValue(216, []string{"Unknown", "Iron Man", "Peni Parker", "Other", "None"}), Composition: comboValue(217, []string{"Unknown", "1 Strategist", "2 Strategists", "3 Strategists", "4+ Strategists"}), Replay: strings.TrimSpace(value(218)), Points: strings.TrimSpace(value(219)), ImportSource: draft.ImportSource, ImageHash: draft.ImageHash, Allies: strings.TrimSpace(value(225)), Enemies: strings.TrimSpace(value(226)), LoggedAt: matchLoggedTime(draft, editing)}
	p := []*int{&g.K, &g.D, &g.A, &g.Final, &g.Damage, &g.Healing, &g.Blocked, &g.Accuracy}
	for i, a := range p {
		raw := strings.TrimSpace(value(205 + i))
		if i == 6 && draft.BlockedUnknown && raw == "" {
			g.BlockedUnknown = true
			continue
		}
		v, e := strconv.Atoi(raw)
		if e != nil {
			msg("Enter a whole number for " + fields[4+i].label + " (0 is allowed).")
			return
		}
		*a = v
	}
	m := strings.TrimSpace(value(213))
	if m != "" {
		v, e := strconv.ParseFloat(m, 64)
		if e != nil {
			msg("Enter a valid duration in minutes.")
			return
		}
		g.Minutes = v
	}
	if e := g.validate(); e != nil {
		msg(e.Error())
		return
	}
	s := state
	s.Games = append([]Match{}, s.Games...)
	if editing >= 0 {
		g.RemoteID = draft.RemoteID
		g.RemoteUID = draft.RemoteUID
		g.ReviewFocus = draft.ReviewFocus
		g.ReviewAction = draft.ReviewAction
		s.Games[editing] = g
	} else {
		if draft.RemoteID != "" && draft.ImportSource == "RivalsTracker review" {
			if publicSeen(state, draft.RemoteUID, draft.RemoteID) {
				msg("Already imported.")
				return
			}
			if !ask("Confirm all stats, rank and award for this match? Missing fields must be checked against your scoreboard.") {
				return
			}
			g.RemoteID = draft.RemoteID
			g.RemoteUID = draft.RemoteUID
			if _, e := backupData(dataFile); e != nil {
				msg("Backup failed; no match saved.")
				return
			}
			s.SyncSeen = append(append([]string(nil), s.SyncSeen...), g.RemoteUID+":"+g.RemoteID)
		}
		for _, old := range state.Games {
			if (old.RemoteID != "" || g.RemoteID != "") && sameScore(old, g) {
				if !ask("This appears to match an API-synced game. Save another copy anyway?") {
					return
				}
				break
			}
		}
		s.Games = append(s.Games, g)
		s.Rank = g.Rank
		s.RankProgress = advanceProgress(state, g)
	}
	if change(s) {
		if g.ImportSource == "RivalsTracker review" && len(publicQueue) > 0 && publicQueue[0].RemoteID == g.RemoteID {
			publicQueue = publicQueue[1:]
		}
		openTab(0)
	}
}
func onCommand(id, notification int) {
	switch id {
	case idSync:
		if tab == 1 && !ask("Discard unsaved match?") {
			return
		}
		openTab(8)
	case idSyncSave, idSyncNow, idSyncToggle, idSyncReview:
		syncCommand(id)
	case idBenchmark:
		if tab == 1 && !ask("Discard unsaved match?") {
			return
		}
		openTab(7)
	case idBenchmarkImport, idBenchmarkReset, idBenchmarkTemplate, idBenchmarkCohort, idBenchmarkWindow:
		benchmarkCommand(id, notification)
	case idTraining:
		if tab == 1 && !ask("Discard unsaved match?") {
			return
		}
		openTab(6)
	case idChallengeStart, idChallengeClear, idReviewSelect, idReviewSave:
		trainingCommand(id, notification)
	case idInsights:
		if tab == 1 && !ask("Discard unsaved match?") {
			return
		}
		openTab(5)
	case idWatchSave, idWatchReview, idWatchDiscard, idProgressSave:
		insightsCommand(id)
	case idImport:
		if tab == 1 && !ask("Discard unsaved match?") {
			return
		}
		if strings.TrimSpace(state.Player) == "" {
			openTab(0)
			msg("Enter your in-game name on the Dashboard and click Save name before importing.")
			return
		}
		p := pickImage()
		if p == "" {
			return
		}
		g, e := screenshot(p, state.Player)
		if e != nil {
			if _, ok := e.(*PartialOCR); ok {
				msg(e.Error())
			} else {
				msg(e.Error())
				return
			}
		}
		reviewScreenshot(g)
	case idUpdates:
		if tab == 1 && !ask("Discard the unsaved match and open Updates?") {
			return
		}
		openTab(4)
	case idInstallUpdate:
		if feedBusy {
			return
		}
		if p := pickUpdate(); p != "" {
			pkg, e := localPackage(p)
			if e != nil {
				msg(e.Error())
			} else {
				confirmUpdate(pkg)
			}
		}
	case idCheckUpdate:
		beginFeedCheck()
	case idUpdateBackups:
		openUpdateBackups()
	case idCoach:
		if tab == 1 && !ask("Discard unsaved match?") {
			return
		}
		openTab(3)
	case idDash:
		if tab == 1 && !ask("Discard unsaved match?") {
			return
		}
		openTab(0)
	case idLog:
		if tab == 1 && !ask("Discard unsaved match?") {
			return
		}
		openTab(1)
	case idHistory:
		if tab == 1 && !ask("Discard unsaved match?") {
			return
		}
		openTab(2)
	case idPlayerSave:
		if watchBusy {
			msg("Finish the current screenshot scan before changing player name.")
			return
		}
		s := state
		s.Player = strings.TrimSpace(value(idPlayerName))
		if change(s) {
			watchQueue = nil
			msg("Player name saved locally.")
		}
	case idRankSave:
		s := state
		s.Rank = comboValue(idRank, rankChoices)
		if s.Rank != state.Rank {
			s.RankProgress = ""
		}
		if change(s) {
			redraw()
		}
	case idSave:
		saveMatch()
	case idCancel:
		openTab(0)
	case idList:
		if notification == 1 || notification == 2 {
			v, _, _ := send.Call(controls[idList], lbGet, 0, 0)
			if v < uintptr(len(state.Games)) {
				selected = len(state.Games) - 1 - int(v)
				redraw()
			}
			if notification == 2 {
				onCommand(idEdit, 0)
			}
		}
	case idEdit:
		if selected >= 0 && selected < len(state.Games) {
			editing = selected
			imported = false
			draft = state.Games[selected]
			tab = 1
			rebuild()
		}
	case idDelete:
		if selected >= 0 && selected < len(state.Games) && ask("Delete this match permanently?") {
			s := state
			s.Games = append([]Match{}, s.Games...)
			s.Games = append(s.Games[:selected], s.Games[selected+1:]...)
			if change(s) {
				selected = -1
				rebuild()
			}
		}
	case idExport:
		p := filepath.Join(filepath.Dir(dataFile), "matches-"+time.Now().Format("20060102-150405")+".csv")
		if e := exportCSV(p, state.Games); e != nil {
			msg(e.Error())
		} else {
			msg("CSV exported to:\n" + p)
			shellOpen.Call(hwnd, ptr(u("open")), ptr(u(filepath.Dir(p))), 0, 0, 1)
		}
	case idFolder:
		shellOpen.Call(hwnd, ptr(u("open")), ptr(u(filepath.Dir(dataFile))), 0, 0, 1)
	}
}
func wndProc(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case wmMinMax:
		type MinMax struct{ Reserved, MaxSize, MaxPos, MinTrack, MaxTrack Point }
		p := (*MinMax)(unsafe.Pointer(l))
		p.MinTrack = Point{1010, 800}
		return 0
	case wmSize:
		var r Rect
		client.Call(h, uintptr(unsafe.Pointer(&r)))
		width, height = int(r.R), int(r.B)
		if width > 0 && height > 0 {
			layout()
			redraw()
		}
		return 0
	case wmErase:
		return 1
	case wmPaint:
		var p Paint
		dc, _, _ := begin.Call(h, uintptr(unsafe.Pointer(&p)))
		if width > 0 && height > 0 {
			buf, _, _ := memDC.Call(dc)
			b, _, _ := bitmap.Call(dc, uintptr(width), uintptr(height))
			if buf != 0 && b != 0 {
				o, _, _ := selectObj.Call(buf, b)
				paint(buf)
				bitblt.Call(dc, 0, 0, uintptr(width), uintptr(height), buf, 0, 0, 0xcc0020)
				selectObj.Call(buf, o)
			} else {
				paint(dc)
			}
			if b != 0 {
				del.Call(b)
			}
			if buf != 0 {
				delDC.Call(buf)
			}
		}
		end.Call(h, uintptr(unsafe.Pointer(&p)))
		return 0
	case wmCommand:
		onCommand(int(w&0xffff), int((w>>16)&0xffff))
		return 0
	case wmTimer:
		if w == 1 {
			watchTick()
		} else if w == 2 {
			syncTick()
		}
		return 0
	case wmSyncResult:
		finishSync()
		return 0
	case wmWatchResult:
		finishWatch()
		return 0
	case wmUpdateResult:
		finishFeed()
		return 0
	case wmClose:
		destroy.Call(h)
		return 0
	case wmDestroy:
		postquit.Call(0)
		return 0
	}
	r, _, _ := def.Call(h, uintptr(m), w, l)
	return r
}
func mkFont(face string, size, weight int) uintptr {
	r, _, _ := font.Call(uintptr(int64(-size)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, ptr(u(face)))
	return r
}
func main() {
	runtime.LockOSThread()
	if updaterMode() {
		return
	}
	var err error
	dataFile, err = dataPath()
	if err != nil {
		msg(err.Error())
		return
	}
	state, err = load(dataFile)
	if os.IsNotExist(err) {
		state = initial()
		if err = save(dataFile, state); err != nil {
			msg("Could not create data file: " + err.Error())
			return
		}
	} else if err != nil {
		msg("Could not read existing data. It has not been overwritten.\n" + dataFile + "\n" + err.Error())
		return
	}
	fonts = map[string]uintptr{"title": mkFont("Segoe UI", 30, 700), "big": mkFont("Segoe UI", 31, 700), "section": mkFont("Segoe UI", 19, 600), "body": mkFont("Segoe UI", 15, 400), "small": mkFont("Segoe UI", 13, 400), "mono": mkFont("Consolas", 15, 400)}
	inst, _, _ = getModule.Call(0)
	cur, _, _ := loadCursor.Call(0, 32512)
	ic, _, _ := loadIcon.Call(0, 32512)
	cl := WClass{Size: uint32(unsafe.Sizeof(WClass{})), Style: 3, Proc: syscall.NewCallback(wndProc), Instance: inst, Cursor: cur, Icon: ic, SmallIcon: ic, Name: u("UltronTrackerWindow")}
	a, _, e := register.Call(uintptr(unsafe.Pointer(&cl)))
	if a == 0 {
		msg(fmt.Sprint(e))
		return
	}
	hwnd, _, e = create.Call(0, ptr(cl.Name), ptr(u("Ultron Tracker "+appVersion+" — Road to Eternity")), wsOverlapped|0x02000000, 0x80000000, 0x80000000, 1090, 820, 0, 0, inst, 0)
	if hwnd == 0 {
		msg(fmt.Sprint(e))
		return
	}
	var r Rect
	client.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	width, height = int(r.R), int(r.B)
	rebuild()
	show.Call(hwnd, 5)
	update.Call(hwnd)
	startFeedCheck(storedFeed(), true)
	initWatch()
	initSync()
	var m Msg
	for {
		v, _, _ := getmsg.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(v) <= 0 {
			break
		}
		if q, _, _ := isDialog.Call(hwnd, uintptr(unsafe.Pointer(&m))); q == 0 {
			translate.Call(uintptr(unsafe.Pointer(&m)))
			dispatch.Call(uintptr(unsafe.Pointer(&m)))
		}
	}
	for _, f := range fonts {
		del.Call(f)
	}
}

func analyticsPaint(dc uintptr) {
	gs := state.Games
	s := stats(gs)
	w, l := split(gs)
	a, b := stats(w), stats(l)
	label(dc, "Performance analysis", 24, 132, width-48, 29, "section", white)
	cw := (width - 72) / 3
	card(dc, 24, 169, cw, 96, "ROLLING 20 WIN RATE", fmt.Sprintf("%.1f%%", stats(lastGames(gs, 20)).wr()), fmt.Sprintf("Last %d logged games", min(20, s.N)), green)
	card(dc, 36+cw, 169, cw, 96, "FINAL HIT SHARE", fmt.Sprintf("%.1f%%", 100*div(s.Final, s.K)), "Final hits / eliminations", cyan)
	card(dc, 48+cw*2, 169, cw, 96, "RANK POINTS", fmt.Sprintf("%d logged", s.N), pointSummary(gs), gold)
	y := 277
	half := (width - 60) / 2
	rect(dc, 24, y, half, 132, panel)
	rect(dc, 36+half, y, width-60-half, 132, panel)
	label(dc, "WINS VS LOSSES", 38, y+5, half-28, 24, "section", white)
	label(dc, fmt.Sprintf("%d wins  /  %d losses", a.N, b.N), 38, y+33, half-28, 22, "small", muted)
	label(dc, fmt.Sprintf("Deaths / game: %.1f  vs  %.1f", div(a.D, a.N), div(b.D, b.N)), 38, y+56, half-28, 22, "body", white)
	label(dc, fmt.Sprintf("Final hits / game: %.1f  vs  %.1f", div(a.Final, a.N), div(b.Final, b.N)), 38, y+79, half-28, 22, "body", white)
	label(dc, fmt.Sprintf("Accuracy: %.1f%%  vs  %.1f%%", div(a.Accuracy, a.N), div(b.Accuracy, b.N)), 38, y+102, half-28, 22, "small", muted)
	x := 50 + half
	label(dc, "PERSONAL COACH", x, y+5, half-28, 24, "section", white)
	txt(dc, strings.Join(coaching(gs), "\n"), x, y+34, half-28, 90, "body", muted, 0x10)
	y = 421
	h := height - y - 75
	if h < 180 {
		h = 180
	}
	groups := []struct {
		name string
		f    func(Match) string
	}{{"TEAM-UP", func(g Match) string { return g.Teamup }}, {"COMPOSITION", func(g Match) string { return g.Composition }}, {"MAP", func(g Match) string { return g.Map }}}
	for i, g := range groups {
		x = 24 + i*(cw+12)
		rect(dc, x, y, cw, h, panel)
		label(dc, g.name, x+12, y+8, cw-24, 24, "section", white)
		rows := breakdown(gs, g.f)
		if len(rows) == 0 {
			rows = []string{"No data yet — log match details."}
		}
		for j, v := range rows {
			if j >= (h-50)/25 {
				break
			}
			label(dc, v, x+12, y+38+25*j, cw-24, 24, "small", muted)
		}
	}
	label(dc, "Small samples and raw match totals are not skill ratings. Tag matches and record duration for better comparisons.", 24, height-66, width-48, 25, "small", muted)
}

func blockedDisplay(g Match) string {
	if g.BlockedUnknown {
		return "Unknown"
	}
	return num(g.Blocked)
}
