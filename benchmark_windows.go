//go:build windows

package main

import (
	"bytes"
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

const (
	idBenchmark         = 130
	idBenchmarkImport   = 131
	idBenchmarkReset    = 132
	idBenchmarkTemplate = 133
	idBenchmarkCohort   = 232
	idBenchmarkWindow   = 233
	idBenchmarkRows     = 234
)

var benchmarkCohort = eliteSources[0]
var benchmarkWindow = eliteWindows[1]

func currentBenchmark() BenchmarkSet {
	if state.Benchmark != nil {
		return *state.Benchmark
	}
	return defaultBenchmark()
}
func benchmarkControls() {
	combo(idBenchmarkCohort, eliteSources, benchmarkCohort)
	combo(idBenchmarkWindow, eliteWindows, benchmarkWindow)
	button(idBenchmarkImport, "Import reference CSV")
	button(idBenchmarkReset, "Restore built-in")
	button(idBenchmarkTemplate, "Save CSV template")
	control(idBenchmarkRows, "LISTBOX", "", wsBorder|wsVScroll|0x100|0x10|0x40)
	populateBenchmark()
}
func populateBenchmark() {
	defer redraw()
	h := controls[idBenchmarkRows]
	send.Call(h, 0x184, 0, 0)
	b:=eliteSnapshot(benchmarkCohort,state.Benchmark)
	ms:=eliteCompare(eliteGames(state,benchmarkWindow),b)
	rows:=[]string{"Source: "+b.Source+" | "+b.AsOf+" | Platform: "+b.Platform,
		"Third-party leaderboard order; not an official worldwide ranking. Ranks and game samples vary.",
		"Reference rates may use hero play time rather than full match time. Accuracy and final hits may be unavailable.",
	}
	if !b.PerGameDeaths && benchmarkCohort==eliteSources[0] {rows=append(rows,"Reference deaths/10 estimated from rounded deaths and hours.")}
	if benchmarkCohort==eliteSources[2] {rows=append(rows,"Custom #1 means first CSV row; order is user supplied, not verified.")}
	for i,p:=range b.Players {
		rows=append(rows,fmt.Sprintf("#%d  %s  |  %s  |  %d games  |  %s win rate",i+1,p.Name,p.Rank,p.Matches,eliteValue(p.V[0],0)))
	}
	for _,m:=range ms{rows=append(rows,fmt.Sprintf("%s: %d personal matches / %d reference players with data",m.Name,m.OwnN,m.RefN))}
	for _,r:=range rows {send.Call(h,lbAdd,0,ptr(u(r)))}
}
func benchmarkLayout() {
	place(idBenchmarkCohort, 24, 184, 210, 220)
	place(idBenchmarkWindow, 244, 184, 240, 200)
	place(idBenchmarkImport, 494, 184, 158, 30)
	place(idBenchmarkReset, 662, 184, 135, 30)
	place(idBenchmarkTemplate, 807, 184, 150, 30)
	place(idBenchmarkRows, 24, 650, width-48, height-693)
}
func benchmarkPaint(dc uintptr) {
	label(dc, "You vs the top 10 Ultron players", 24, 132, width-48, 28, "section", white)
	label(dc, "Choose a leaderboard snapshot and your match window. Missing reference metrics stay blank.", 24, 158, width-48, 21, "small", muted)
	elitePaint(dc)
}
func pickBenchmark() string {
	b := make([]uint16, 32768)
	f := syscall.StringToUTF16("Reference CSV (*.csv)")
	f = append(f, syscall.StringToUTF16("*.csv")...)
	f = append(f, 0)
	o := openFileName{Owner: hwnd, Filter: &f[0], File: &b[0], MaxFile: uint32(len(b)), Title: u("Choose an Ultron reference CSV"), Flags: 0x80000 | 0x1000 | 0x800 | 0x8, FilterIndex: 1}
	o.Size = uint32(unsafe.Sizeof(o))
	r, _, _ := openFile.Call(uintptr(unsafe.Pointer(&o)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(b)
}
func benchmarkCommand(id, notification int) {
	switch id {
	case idBenchmarkCohort, idBenchmarkWindow:
		if notification != 1 {
			return
		}
		benchmarkCohort = comboValue(idBenchmarkCohort, eliteSources)
		benchmarkWindow = comboValue(idBenchmarkWindow, eliteWindows)
		populateBenchmark()
	case idBenchmarkImport:
		p := pickBenchmark()
		if p == "" {
			return
		}
		f, e := os.Open(p)
		if e != nil {
			msg(e.Error())
			return
		}
		data, e := limited(f, 2*1024*1024)
		f.Close()
		if e != nil {
			msg(e.Error())
			return
		}
		b, e := parseBenchmark(bytes.NewReader(data))
		if e != nil {
			msg(e.Error())
			return
		}
		if !ask(fmt.Sprintf("Use %d reference players from season %s (%s)? This replaces the custom reference only, not your matches.", len(b.Rows), b.Season, b.Platform)) {
			return
		}
		s := state
		s.Benchmark = &b
		if change(s) {
			benchmarkCohort=eliteSources[2]
			rebuild()
		}
	case idBenchmarkReset:
		if state.Benchmark == nil {
			return
		}
		if !ask("Restore the bundled reference snapshot? Your match history is unchanged.") {
			return
		}
		s := state
		s.Benchmark = nil
		if change(s) {
			benchmarkCohort=eliteSources[0]
			rebuild()
		}
	case idBenchmarkTemplate:
		p := dataFile + ".benchmark-template.csv"
		f, e := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if os.IsExist(e) {
			msg("Template already exists:\n" + p)
			return
		}
		if e != nil {
			msg(e.Error())
			return
		}
		_, e = f.WriteString(benchmarkHeader + "\n")
		ce := f.Close()
		if e != nil {
			msg(e.Error())
			return
		}
		if ce != nil {
			msg(ce.Error())
			return
		}
		msg("CSV template saved:\n" + p + "\nAdd reference player rows, then import it here. See README for column definitions.")
	}
}
