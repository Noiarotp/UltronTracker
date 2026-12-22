//go:build windows

package main

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	idInsights     = 121
	idWatchSave    = 122
	idWatchReview  = 123
	idProgressSave = 124
	idWatchDiscard = 125
	idWatchFolder  = 222
	idRankProgress = 223
	idInsightsList = 224
	wmWatchResult  = 0x8002
	wmTimer        = 0x113
)

var setTimer = user.NewProc("SetTimer")
var watcher *shotWatch
var watchBusy bool
var watchStatus = "Monitoring disabled. Enter your screenshot folder."
var watchQueue []Match
var watchResult = make(chan shotResult, 1)

type shotResult struct {
	folder, path string
	g            Match
	err          error
}

func startWatch() {
	watcher = nil
	if state.WatchFolder == "" {
		watchStatus = "Monitoring disabled."
		return
	}
	w, e := newShotWatch(state.WatchFolder)
	if e != nil {
		watchStatus = "Folder unavailable: " + e.Error()
		return
	}
	watcher = w
	watchStatus = "Watching for new screenshots (while tracker is open)."
}
func watchTick() {
	if watcher == nil || watchBusy || len(watchQueue) >= 10 || state.Player == "" {
		return
	}
	p, e := watcher.scan()
	if e != nil {
		watchStatus = e.Error()
		redraw()
		return
	}
	if p == "" {
		return
	}
	base := fresh()
	base.LoggedAt = time.Now().Format(time.RFC3339)
	known := map[string]bool{}
	for _, g := range state.Games {
		known[g.ImageHash] = true
	}
	for _, g := range watchQueue {
		known[g.ImageHash] = true
	}
	player, folder, h := state.Player, watcher.folder, hwnd
	watchBusy = true
	watchStatus = "Reading " + filepath.Base(p)
	redraw()
	go func() {
		g, e := screenshotWith(p, player, base, known)
		watchResult <- shotResult{folder, p, g, e}
		postMessage.Call(h, wmWatchResult, 0, 0)
	}()
}
func finishWatch() {
	select {
	case r := <-watchResult:
		watchBusy = false
		if watcher == nil || r.folder != watcher.folder {
			return
		}
		if r.err != nil {
			if _, ok := r.err.(*PartialOCR); !ok {
				watchStatus = "Skipped " + filepath.Base(r.path) + ": " + r.err.Error()
				redraw()
				return
			}
		}
		watchQueue = append(watchQueue, r.g)
		watchStatus = "Scoreboard detected; review before saving."
		redraw()
	default:
	}
}
func insightsControls() {
	edit(idWatchFolder, state.WatchFolder, false)
	button(idWatchSave, "Save folder")
	button(idWatchReview, "Review next")
	button(idWatchDiscard, "Discard next")
	edit(idRankProgress, state.RankProgress, false)
	button(idProgressSave, "Save points")
	control(idInsightsList, "LISTBOX", "", wsBorder|wsVScroll|0x100|0x10|0x40)
	for _, r := range insightRows(state) {
		send.Call(controls[idInsightsList], lbAdd, 0, ptr(u(r)))
	}
}
func insightsLayout() {
	place(idWatchFolder, 24, 182, width-180, 29)
	place(idWatchSave, width-144, 182, 120, 29)
	place(idWatchReview, width-268, 222, 116, 30)
	place(idWatchDiscard, width-144, 222, 120, 30)
	place(idRankProgress, 248, 274, 70, 29)
	place(idProgressSave, 328, 274, 110, 29)
	place(idInsightsList, 24, 434, width-48, height-490)
}
func insightsPaint(dc uintptr) {
	label(dc, "Intelligent tracking", 24, 132, width-48, 28, "section", white)
	label(dc, "Screenshot folder (non-recursive; blank disables; new files only)", 24, 158, width-48, 21, "small", muted)
	txt(dc, fmt.Sprintf("%d awaiting review | %s", len(watchQueue), watchStatus), 24, 220, width-300, 48, "small", cyan, 0x10)
	label(dc, "Current rank points (0-99 or blank)", 24, 274, 224, 29, "small", muted)
	label(dc, "Enter current points manually; rank estimates assume 100 per division.", 450, 274, width-474, 29, "small", muted)
	insightsVisual(dc)
}
func insightsCommand(id int) {
	switch id {
	case idWatchSave:
		if watchBusy {
			msg("Wait for the current scan to finish before changing folders.")
			return
		}
		if len(watchQueue) > 0 && !ask("Discard queued screenshots and reset monitoring?") {
			return
		}
		folder := strings.TrimSpace(value(idWatchFolder))
		if folder != "" {
			if !filepath.IsAbs(folder) {
				msg("Enter an absolute screenshot folder path.")
				return
			}
			if _, e := newShotWatch(folder); e != nil {
				msg(e.Error())
				return
			}
		}
		s := state
		s.WatchFolder = folder
		if change(s) {
			watchQueue = nil
			startWatch()
			redraw()
		}
	case idProgressSave:
		p := strings.TrimSpace(value(idRankProgress))
		if p != "" {
			n, e := strconv.Atoi(p)
			if e != nil || n < 0 || n > 99 {
				msg("Enter 0–99 or leave blank.")
				return
			}
		}
		s := state
		s.RankProgress = p
		if change(s) {
			rebuild()
		}
	case idWatchDiscard:
		if len(watchQueue) > 0 {
			watchQueue = watchQueue[1:]
			redraw()
		}
	case idWatchReview:
		if len(watchQueue) == 0 {
			msg("No screenshots awaiting review.")
			return
		}
		g := watchQueue[0]
		for _, old := range state.Games {
			if g.ImageHash == old.ImageHash {
				watchQueue = watchQueue[1:]
				msg("This screenshot was already saved.")
				redraw()
				return
			}
		}
		g.Rank = state.Rank
		if reviewScreenshot(g) {
			watchQueue = watchQueue[1:]
		}
	}
}
func reviewScreenshot(g Match) bool {
	for _, old := range state.Games {
		if old.K == g.K && old.D == g.D && old.A == g.A && old.Final == g.Final && old.Damage == g.Damage && old.Healing == g.Healing && old.Blocked == g.Blocked && old.Accuracy == g.Accuracy {
			if !ask("A logged match has identical scoreboard statistics. Import anyway?") {
				return false
			}
			break
		}
	}
	r, _, _ := message.Call(hwnd, ptr(u("Was this match a victory? Yes = win, No = loss, Cancel = keep pending.")), ptr(u("Confirm match result")), 0x23)
	if r != 6 && r != 7 {
		return false
	}
	g.Win = r == 6
	draft = g
	editing = -1
	imported = true
	tab = 1
	rebuild()
	return true
}
func initWatch() { startWatch(); setTimer.Call(hwnd, 1, 5000, 0) }
func matchLoggedTime(g Match, editing int) string {
	if editing >= 0 {
		return g.LoggedAt
	}
	if g.LoggedAt != "" {
		return g.LoggedAt
	}
	return time.Now().Format(time.RFC3339)
}
