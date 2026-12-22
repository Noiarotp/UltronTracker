//go:build windows

package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const (
	idSettings      = 150
	idAnalyticsPage = 151
	idHistoryPage   = 152
)

type navAction struct {
	id, w int
	text  string
}

var primaryNav = []struct{ id, group int }{{idDash, 0}, {idHistory, 1}, {idCoach, 2}, {idSettings, 4}}

func pageGroup(t int) int {
	switch t {
	case 1, 2:
		return 1
	case 3, 5, 6, 7:
		return 2
	case 4, 8:
		return 4
	}
	return 0
}
func pageTitle(t int) string {
	switch t {
	case 1:
		return "Match entry"
	case 2:
		return "Match history"
	case 3:
		return "Performance"
	case 4:
		return "Updates"
	case 5:
		return "Insights"
	case 6:
		return "Ultron coaching"
	case 7:
		return "Top Ultron comparisons"
	case 8:
		return "Account sync"
	}
	return "Overview"
}
func pageActions(t int) []navAction {
	switch pageGroup(t) {
	case 1:
		return []navAction{{idHistoryPage, 105, "History"}, {idLog, 105, "Log match"}, {idImport, 150, "Import screenshot"}}
	case 2:
		return []navAction{{idBenchmark, 125, "Top players"}, {idAnalyticsPage, 105, "My trends"}, {idInsights, 105, "Insights"}}
	case 4:
		return []navAction{{idSync, 125, "Account sync"}, {idUpdates, 105, "Updates"}}
	}
	return nil
}
func activeAction(id int) bool {
	switch id {
	case idHistoryPage:
		return tab == 2
	case idLog:
		return tab == 1
	case idAnalyticsPage:
		return tab == 3
	case idInsights:
		return tab == 5
	case idBenchmark:
		return tab == 7
	case idSync:
		return tab == 8
	case idUpdates:
		return tab == 4
	}
	return false
}

var setBkColor = gdi.NewProc("SetBkColor")
var drawFocus = user.NewProc("DrawFocusRect")
var controlBrush uintptr

// DRAWITEMSTRUCT and MEASUREITEMSTRUCT use native pointer alignment.
type ownerItem struct {
	Kind, ID, Item, Action, State uint32
	H, DC                         uintptr
	Bounds                        Rect
	Data                          uintptr
}
type measureItem struct {
	Kind, ID, Item, W, H uint32
	Data                 uintptr
}

func measureOwnerItem(l uintptr) bool {
	m := (*measureItem)(unsafe.Pointer(l))
	if m.Kind == 2 && (m.ID == idList || isReportList(int(m.ID))) {
		m.H = 30
		return true
	}
	return false
}
func paintOwnerItem(l uintptr) bool {
	d := (*ownerItem)(unsafe.Pointer(l))
	x, y, w, h := int(d.Bounds.L), int(d.Bounds.T), int(d.Bounds.R-d.Bounds.L), int(d.Bounds.B-d.Bounds.T)
	if d.Kind == 4 { // owner-drawn native button: keyboard and click semantics unchanged
		c, tc := panel2, white
		active := activeAction(int(d.ID))
		for _, n := range primaryNav {
			if n.id == int(d.ID) && n.group == pageGroup(tab) {
				active = true
			}
		}
		if active {
			c = rgb(110, 39, 51)
			tc = white
		}
		if d.State&1 != 0 {
			c = rgb(135, 48, 62)
		}
		if d.State&4 != 0 {
			tc = muted
		}
		rect(d.DC, x, y, w, h, c)
		if active {
			rect(d.DC, x, y, w, 2, cyan)
		}
		var b [512]uint16
		getText.Call(d.H, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
		txt(d.DC, syscall.UTF16ToString(b[:]), x+4, y, w-8, h, "body", tc, 0x20|0x4|0x1|0x8000)
		if d.State&0x10 != 0 {
			r := Rect{int32(x + 3), int32(y + 3), int32(x + w - 3), int32(y + h - 3)}
			drawFocus.Call(d.DC, uintptr(unsafe.Pointer(&r)))
		}
		return true
	}
	if d.Kind == 2 && d.ID == idList {
		c := panel
		if d.Item%2 == 1 {
			c = panel2
		}
		if d.State&1 != 0 {
			c = rgb(65, 53, 69)
		}
		rect(d.DC, x, y, w, h, c)
		i := len(state.Games) - 1 - int(d.Item)
		if i >= 0 && i < len(state.Games) {
			g := state.Games[i]
			cc := red
			if g.Win {
				cc = green
			}
			rect(d.DC, x, y+3, 4, h-6, cc)
			cells := historyCells(g,i+1)
			for j,col := range historyColumns(w) {
				tc := white
				if j == 2 { tc = cc }
				drawHistoryCell(d.DC,cells[j],x+col.X,y,col.W,h,col.Right,tc)
			}
			if d.State&0x10 != 0 {
				bounds := Rect{int32(x+4),int32(y+1),int32(x+w-1),int32(y+h-1)}
				drawFocus.Call(d.DC,uintptr(unsafe.Pointer(&bounds)))
			}
		}
		return true
	}
	if d.Kind == 2 && isReportList(int(d.ID)) {
		c := panel
		tc := muted
		if d.Item%2 == 1 {
			c = panel2
		}
		if d.State&1 != 0 {
			c = rgb(65, 53, 69)
			tc = white
		}
		rect(d.DC, x, y, w, h, c)
		if d.Item == 0xffffffff {
			return true
		}
		size, _, _ := send.Call(d.H, 0x18a, uintptr(d.Item), 0)
		if size > 4096 {
			return true
		}
		b := make([]uint16, size+1)
		send.Call(d.H, 0x189, uintptr(d.Item), uintptr(unsafe.Pointer(&b[0])))
		str := syscall.UTF16ToString(b)
		heading := str != "" && str == strings.ToUpper(str) && strings.ContainsAny(str, "ABCDEFGHIJKLMNOPQRSTUVWXYZ")
		f := "small"
		if heading {
			tc = white
			f = "body"
			rect(d.DC, x, y+4, 3, h-8, cyan)
		}
		label(d.DC, str, x+12, y, w-24, h, f, tc)
		return true
	}

	return false
}
func displayMetric(ok bool, v float64, format string) string {
	if !ok {
		return "—"
	}
	return fmt.Sprintf(format, v)
}
func dashboard(dc uintptr) {
	gs := state.Games
	s := stats(gs)
	n := s.N
	cw := (width - 84) / 4
	var minutes, damage, healing float64
	timed := 0
	for _, g := range lastGames(gs,20) {
		if g.Minutes > 0 && g.Damage >= 0 && g.Healing >= 0 {
			minutes += g.Minutes
			damage += float64(g.Damage)
			healing += float64(g.Healing)
			timed++
		}
	}
	rateSub := fmt.Sprintf("%d timed games of last %d",timed,min(n,20))
	damageRate, healingRate := "—","—"
	if minutes > 0 {
		damageRate = num(int(math.Round(damage*10/minutes)))
		healingRate = num(int(math.Round(healing*10/minutes)))
	}
	p, err := strconv.Atoi(state.RankProgress)
	rankSub := "Division points not set"
	if err == nil && p >= 0 && p <= 99 {
		rankSub = fmt.Sprintf("%d / 100 division points", p)
	}
	rank := state.Rank
	rankName := rank
	if len(rankName) > 17 {
		rankName = rankTier(rank)
	}
	card(dc, 24, 140, cw, 96, "CURRENT RANK", rankName, rankSub, gold)
	card(dc, 36+cw, 140, cw, 96, "WIN RATE", displayMetric(n > 0, s.wr(), "%.1f%%"), fmt.Sprintf("%d W  /  %d L", s.W, n-s.W), green)
	card(dc, 48+2*cw, 140, cw, 96, "DAMAGE / 10 MIN", damageRate, rateSub, cyan)
	card(dc, 60+3*cw, 140, cw, 96, "HEALING / 10 MIN", healingRate, rateSub, white)
	if err == nil && p >= 0 && p <= 99 {
		rect(dc, 38, 230, cw-28, 3, panel2)
		rect(dc, 38, 230, (cw-28)*p/100, 3, gold)
	}
	y := 250
	ch := height - 520
	if ch < 166 {
		ch = 166
	}
	half := (width - 60) / 2
	pointsGraph(dc, 24, y, half, ch, gs)
	graph(dc, 36+half, y, width-60-half, ch, "DEATHS  /  LAST 15 MATCHES", true)
	y += ch + 12
	bottom := height - 83
	rect(dc, 24, y, width-48, bottom-y, panel)
	label(dc, "RECENT COMPETITIVE MATCHES", 38, y+6, width-76, 26, "section", white)
	if n == 0 {
		label(dc, "No matches yet. Use Matches or Settings → Account sync to begin.", 38, y+41, width-76, 26, "body", muted)
	}
	for j := 0; j < n && j < 3; j++ {
		yy := y + 38 + j*39
		if yy+34 > bottom {
			break
		}
		g := gs[n-1-j]
		c := red
		result := "LOSS"
		if g.Win {
			c = green
			result = "WIN"
		}
		rect(dc, 38, yy, width-76, 33, panel2)
		rect(dc, 38, yy, 4, 33, c)
		label(dc, result, 50, yy, 65, 33, "body", c)
		m := g.Map
		if m == "" {
			m = g.Rank
		}
		label(dc, m, 124, yy, (width-76)/3-75, 33, "body", white)
		label(dc, fmt.Sprintf("%d / %d / %d", g.K, g.D, g.A), width/2-65, yy, 130, 33, "body", white)
		label(dc, g.Date, width-310, yy, 120, 33, "small", muted)
		rp := g.Points
		if rp == "" {
			rp = "—"
		} else {
			if v, e := strconv.Atoi(rp); e == nil {
				rp = fmt.Sprintf("%+d RP", v)
			}
		}
		label(dc, rp, width-152, yy, 110, 33, "body", c)
	}
	label(dc, "In-game name for OCR", 38, height-72, 140, 28, "small", muted)
}
func pointsGraph(dc uintptr, x, y, w, h int, gs []Match) {
	rect(dc, x, y, w, h, panel)
	label(dc, "RECORDED RANK POINTS", x+14, y+6, w-28, 24, "small", muted)
	var vals []float64
	sum := 0.
	for _, g := range lastGames(gs, 20) {
		if g.Points != "" {
			if p, e := strconv.Atoi(g.Points); e == nil {
				sum += float64(p)
				vals = append(vals, sum)
			}
		}
	}
	if len(vals) == 0 {
		label(dc, "Record rank-point changes to see your trend.", x+14, y+42, w-28, 30, "body", muted)
		return
	}
	lo, hi := 0., 0.
	for _, v := range vals {
		lo = math.Min(lo, v)
		hi = math.Max(hi, v)
	}
	if hi == lo {
		hi = lo + 1
	}
	left, right := x+49, x+w-22
	top, bot := y+39, y+h-27
	for i := 0; i < 3; i++ {
		yy := bot - (bot-top)*i/2
		rule(dc, left, yy, right, yy, line, 1)
		label(dc, fmt.Sprintf("%.0f", lo+(hi-lo)*float64(i)/2), x+5, yy-9, 42, 18, "small", muted)
	}
	px, py := left, bot
	for i, v := range vals {
		xx := left
		if len(vals) > 1 {
			xx = left + i*(right-left)/(len(vals)-1)
		}
		yy := bot - int((v-lo)/(hi-lo)*float64(bot-top))
		if i > 0 {
			rule(dc, px, py, xx, yy, cyan, 2)
		}
		dot(dc, xx, yy, 4, cyan)
		px, py = xx, yy
	}
	label(dc, fmt.Sprintf("%+0.f RP • %d recorded of last %d games", sum, len(vals), min(20, len(gs))), x+14, y+h-25, w-28, 20, "small", muted)
}
func benchmarkVisual(dc uintptr) {
	b := currentBenchmark()
	rows := benchmarkRows(state, b, benchmarkCohort, benchmarkWindow)
	label(dc, "YOU", 24, 222, 70, 23, "small", cyan)
	label(dc, "REFERENCE MEDIAN", 100, 222, 180, 23, "small", gold)
	refCount := 0
	for _,p := range b.Rows { if p.Matches >= 10 && p.Wins>=0 && p.Wins<=p.Matches && cohortOK(p.Rank,benchmarkCohort) { refCount++ } }
	sample := fmt.Sprintf("%d reference players • Season %s • %s",refCount,b.Season,b.AsOf)
	if refCount<5 { sample = "SMALL SAMPLE • "+sample }
	label(dc, sample, 300, 222, width-324, 23, "small", muted)
	i := 0
	for _, r := range rows {
		parts := strings.Split(r, " | ")
		if len(parts) != 5 || !strings.Contains(parts[4], " / ") {
			continue
		}
		if parts[0] == "METRIC" {
			continue
		}
		if i >= 6 {
			break
		}
		yy := 248 + i*37
		rect(dc, 24, yy, width-48, 33, panel)
		metric := parts[0]
		if metric == "Deaths / 10m (lower is better)" { metric = "Deaths / 10m ↓" }
		label(dc, metric, 34, yy, 206, 33, "small", white)
		a, e := strconv.ParseFloat(parts[1], 64)
		z, f := strconv.ParseFloat(parts[2], 64)
		mx := math.Max(a, z)
		bx := 242
		barW := width - bx - 350
		if barW>0 {
			rect(dc,bx,yy+5,barW,8,panel2)
			rect(dc,bx,yy+20,barW,8,panel2)
			if mx>0 && e==nil && a>=0 { rect(dc,bx,yy+5,int(float64(barW)*a/mx),8,cyan) }
			if mx>0 && f==nil && z>=0 { rect(dc,bx,yy+20,int(float64(barW)*z/mx),8,gold) }
		}
		label(dc, parts[1]+" / "+parts[2], width-337, yy, 170, 33, "small", white)
		label(dc, "Δ "+parts[3], width-162, yy, 78, 33, "small", muted)
		label(dc, "n "+parts[4], width-83, yy, 59, 33, "small", muted)
		i++
	}
}
func challengeVisual(dc uintptr) {
	rect(dc, 24, 350, width-48, 92, panel)
	c := state.Challenge
	if c == nil {
		label(dc, "NO ACTIVE CHALLENGE", 38, 356, width-76, 26, "section", white)
		label(dc, "Choose a focus above to start a five-match block.", 38, 387, width-76, 25, "body", muted)
		return
	}
	if c.Start < 0 || c.Start > len(state.Games) || c.Prefix != prefixHash(state.Games[:c.Start]) {
		label(dc, "CHALLENGE INVALIDATED", 38, 356, width-76, 26, "section", red)
		label(dc, "Start a new block after changes to your baseline.", 38, 387, width-76, 25, "body", muted)
		return
	}
	gs := state.Games[c.Start:]
	if len(gs) > challengeLength {
		gs = gs[:challengeLength]
	}
	v, n := trainingMean(c.Focus, gs)
	label(dc, fmt.Sprintf("%s  •  %d / 5 games", c.Focus, len(gs)), 38, 356, width-76, 28, "section", white)
	cw := (width - 76 - 4*6) / 5
	for i := 0; i < 5; i++ {
		cc := panel2
		if i < len(gs) {
			cc = cyan
		}
		rect(dc, 38+i*(cw+6), 390, cw, 8, cc)
	}
	current := "—"
	if n > 0 {
		current = fmt.Sprintf("%.1f", v)
	}
	label(dc, fmt.Sprintf("Baseline %.1f  •  Target %.1f  •  Current %s  •  %s (%d eligible)", c.Baseline, c.Target, current, metricLabel(c.Focus), n), 38, 407, width-76, 25, "body", muted)
}
func insightsVisual(dc uintptr) {
	gs := state.Games
	cw := (width - 72) / 3
	v := "—"
	sub := "Need 8 prior timed matches"
	if len(gs) > 0 {
		if p, n, ok := performance(gs[len(gs)-1], gs[:len(gs)-1]); ok {
			v = fmt.Sprintf("%.0f / 100", p)
			sub = fmt.Sprintf("Compared with %d prior matches", n)
		}
	}
	card(dc, 24, 321, cw, 96, "LAST MATCH PERFORMANCE", v, sub, cyan)
	s := stats(lastGames(gs, 20))
	card(dc, 36+cw, 321, cw, 96, "RECENT WIN RATE", displayMetric(s.N > 0, s.wr(), "%.1f%%"), fmt.Sprintf("%d / %d wins", s.W, s.N), green)
	card(dc, 48+2*cw, 321, cw, 96, "REVIEW QUEUE", fmt.Sprint(len(watchQueue)+len(publicQueue)), "Screenshots + free matches", gold)
}

func isReportList(id int) bool {
	return id == idBenchmarkRows || id == idInsightsList || id == idTrainingRows
}
func pairBars(dc uintptr, x, y, w int, name string, a, b float64, ha, hb bool) {
	label(dc, name, x, y, 123, 22, "small", muted)
	mx := math.Max(a, b)
	bw := w - 225
	if bw > 0 && mx > 0 {
		if ha {
			rect(dc, x+125, y+4, int(a/mx*float64(bw)), 6, green)
		}
		if hb {
			rect(dc, x+125, y+13, int(b/mx*float64(bw)), 6, red)
		}
	}
	label(dc, displayMetric(ha, a, "%.1f")+" / "+displayMetric(hb, b, "%.1f"), x+w-95, y, 95, 22, "small", white)
}

var mapHistoryPoints = user.NewProc("MapWindowPoints")

func drawHistoryCell(dc uintptr, s string, x,y,w,h int, right bool,c uintptr) {
	flags := uintptr(0x20|0x4|0x8000)
	if right { flags |= 0x2 }
	txt(dc,s,x+5,y,w-10,h,"small",c,flags)
}
func historyHeader(dc uintptr) {
	x,w := 25,width-50
	h := controls[idList]
	if h != 0 {
		var r Rect
		if ok,_,_ := client.Call(h,uintptr(unsafe.Pointer(&r))); ok != 0 && r.R > 0 {
			w = int(r.R-r.L)
			var p Point
			mapHistoryPoints.Call(h,hwnd,uintptr(unsafe.Pointer(&p)),1)
			x = int(p.X)
		}
	}
	rect(dc,x,157,w,21,panel2)
	for _,col := range historyColumns(w) {
		drawHistoryCell(dc,col.Title,x+col.X,157,col.W,21,col.Right,muted)
	}
}
