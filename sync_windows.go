//go:build windows

package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const (
	idSync       = 134
	idSyncSave   = 135
	idSyncNow    = 136
	idSyncToggle = 137
	idSyncUID    = 235
	idSyncKey    = 236
	idSyncReview = 138
	wmSyncResult = 0x8003
)

var syncKey string
var syncBusy bool
var syncNext time.Time
var syncStatus = "Enter your player UID. Leave the key blank for free history review."
var publicQueue []Match
var syncResults = make(chan syncResult, 1)

type syncResult struct {
	UID      string
	Page     syncPage
	Err      error
	Public   *publicReport
	Fallback string
}

func initSync() {
	key, e := readSyncKey(state.SyncUID)
	syncKey = key
	if state.SyncAuto && validUID(state.SyncUID) {
		syncNext = nextSyncTime(state.SyncLastAttempt)
		syncStatus = "Automatic sync enabled (hourly while open)."
	} else if state.SyncAuto {
		syncStatus = "Automatic sync paused: enter your UID."
	}
	if e != nil {
		syncStatus = e.Error() + " Enter your API key again."
	}
	setTimer.Call(hwnd, 2, 5000, 0)
}
func syncControls() {
	edit(idSyncUID, state.SyncUID, false)
	control(idSyncKey, "EDIT", syncKey, wsBorder|0x80|0x20)
	button(idSyncSave, "Save settings")
	button(idSyncNow, "Sync now")
	text := "Enable hourly sync"
	if state.SyncAuto {
		text = "Disable hourly sync"
	}
	button(idSyncToggle, text)
	button(idSyncReview, fmt.Sprintf("Review free matches (%d)", len(publicQueue)))
}
func syncLayout() {
	place(idSyncUID, 24, 192, 270, 29)
	place(idSyncKey, 24, 258, width-48, 29)
	place(idSyncSave, 24, 310, 150, 32)
	place(idSyncNow, 184, 310, 130, 32)
	place(idSyncToggle, 324, 310, 200, 32)
	place(idSyncReview, 534, 310, 240, 32)
}
func syncPaint(dc uintptr) {
	label(dc, "Account match sync / free review or optional paid API", 24, 132, width-48, 28, "section", white)
	label(dc, "Your Marvel Rivals numeric player UID", 24, 165, width-48, 23, "small", muted)
	label(dc, "Optional RivalsIsland API key (leave blank for free mode)", 24, 231, width-48, 23, "small", muted)
	txt(dc, syncStatus, 24, 363, width-48, 82, "body", cyan, 0x10)
	txt(dc, "Free mode: RivalsTracker public history (experimental, no key). Fetches up to five recent match details for review. Final hits, accuracy, award and rank need confirmation. If no key is saved, hourly sync retries free requests while open. Paid RivalsIsland requests remain opt-in; failed requests can fall back to free review.", 24, 455, width-48, 100, "body", white, 0x10)
	txt(dc, "No game login or memory access. Free provider may be unavailable or stale; no refresh mutation. Screenshot/manual logging remain available. Never buy credits just to test this beta.", 24, 568, width-48, 90, "small", muted, 0x10)
}
func saveSyncSettings() bool {
	if syncBusy {
		msg("A sync is in progress.")
		return false
	}
	uid := strings.TrimSpace(value(idSyncUID))
	key := strings.TrimSpace(value(idSyncKey))
	if uid != "" && !validUID(uid) {
		msg("Enter the numeric player UID, not your nickname.")
		return false
	}
	if len(key) > 512 || strings.ContainsAny(key, "\r\n") {
		msg("Invalid API key format.")
		return false
	}
	s := state
	for _, g := range state.Games {
		if uid != "" && g.RemoteUID != "" && g.RemoteUID != uid {
			msg("This history is linked to a different player UID. Use a separate tracker data folder for another account.")
			return false
		}
	}
	if s.SyncUID != uid {
		s.SyncCursor = ""
		s.SyncLastAttempt = ""
	}
	if s.SyncUID != uid || key != syncKey || key == "" || uid == "" {
		s.SyncAuto = false
	}
	s.SyncUID = uid
	if uid == "" {
		key = ""
	}
	if key != syncKey || uid != state.SyncUID {
		if e := writeSyncKey(uid, key); e != nil {
			msg("Could not save encrypted API key. Sync not started.")
			return false
		}
	}
	oldUID := state.SyncUID
	if !change(s) {
		return false
	}
	if oldUID != uid {
		publicQueue = nil
	}
	syncKey = key
	if state.SyncAuto {
		syncNext = nextSyncTime(state.SyncLastAttempt)
	}
	syncStatus = "Settings saved. Use Sync now or enable hourly sync."
	return true
}
func syncCommand(id int) {
	switch id {
	case idSyncReview:
		if len(publicQueue) == 0 {
			msg("No free matches are ready to review.")
			return
		}
		g := publicQueue[0]
		if publicSeen(state, g.RemoteUID, g.RemoteID) {
			publicQueue = publicQueue[1:]
			rebuild()
			return
		}
		if !ask("Review this free-provider match? Confirm the rank, result, award and all fields. Fill in missing final hits and accuracy from the scoreboard.") {
			return
		}
		editing = -1
		imported = true
		draft = g
		tab = 1
		rebuild()
	case idSyncSave:
		if saveSyncSettings() {
			rebuild()
		}
	case idSyncNow:
		if !saveSyncSettings() {
			return
		}
		if state.SyncUID == "" {
			msg("Enter your UID first.")
			return
		}
		if syncKey != "" && !ask("Request up to 20 competitive matches from RivalsIsland? This uses API credits. If it fails, try free RivalsTracker review. Continue?") {
			return
		}
		startSync()
	case idSyncToggle:
		if syncBusy {
			msg("Wait for the current request to finish.")
			return
		}
		if state.SyncAuto {
			s := state
			s.SyncAuto = false
			if change(s) {
				syncStatus = "Hourly sync disabled."
				rebuild()
			}
			return
		}
		if !saveSyncSettings() {
			return
		}
		if state.SyncUID == "" {
			msg("Enter your UID first.")
			return
		}
		prompt := "Enable free public history review every hour while the tracker is open? Your UID is sent to RivalsTracker. No API credits. Continue?"
		if syncKey != "" {
			prompt = "Enable hourly paid RivalsIsland requests? Each can consume API credits. On failure try free RivalsTracker review, then pause paid syncing. Continue?"
		}
		if !ask(prompt) {
			return
		}
		s := state
		s.SyncAuto = true
		if change(s) {
			syncNext = nextSyncTime(state.SyncLastAttempt)
			syncStatus = "Hourly sync enabled."
			rebuild()
			syncTick()
		}
	}
}
func startSync() {
	if syncBusy || state.SyncUID == "" || tab == 1 {
		return
	}
	s := state
	s.SyncLastAttempt = time.Now().UTC().Format(time.RFC3339)
	if !change(s) {
		syncNext = time.Time{}
		return
	}
	uid, key, h, cursor := state.SyncUID, syncKey, hwnd, state.SyncCursor
	snapshot := state
	syncBusy = true
	syncNext = time.Now().Add(syncInterval)
	syncStatus = "Fetching recent competitive matches..."
	redraw()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		result := syncResult{UID: uid}
		if key != "" {
			result.Page, result.Err = fetchSync(ctx, syncClient(), syncBase, uid, key, cursor)
		}
		if key == "" || result.Err != nil {
			if result.Err != nil {
				result.Fallback = result.Err.Error()
			}
			r, e := fetchPublic(ctx, syncClient(), publicSyncBase, uid, snapshot)
			result.Public = &r
			result.Err = e
		}
		syncResults <- result
		postMessage.Call(h, wmSyncResult, 0, 0)
	}()
}
func syncTick() {
	if tab == 1 {
		return
	}
	finishSync()
	if state.SyncAuto && !syncBusy && !syncNext.IsZero() && !time.Now().Before(syncNext) {
		startSync()
	}
}
func finishSync() {
	if tab == 1 {
		return
	}
	select {
	case r := <-syncResults:
		syncBusy = false
		if r.UID != state.SyncUID {
			return
		}
		if r.Public != nil {
			if r.Fallback != "" {
				s := state
				s.SyncAuto = false
				change(s)
				syncNext = time.Time{}
			}
			if r.Err != nil {
				syncStatus = r.Err.Error() + " Free mode will retry at the next hourly check if enabled."
			} else {
				publicQueue = r.Public.Candidates
				syncStatus = publicSummary(*r.Public)
			}
			if r.Fallback != "" {
				syncStatus = r.Fallback + " Paid sync paused. " + syncStatus
			}
			if tab == 8 {
				rebuild()
			} else {
				redraw()
			}
			return
		}
		if r.Err != nil {
			syncStatus = r.Err.Error() + " Automatic sync paused."
			s := state
			s.SyncAuto = false
			syncNext = time.Time{}
			change(s)
			if tab == 8 {
				rebuild()
			} else {
				redraw()
			}
			return
		}
		s, report := mergeSync(state, r.Page, r.UID)
		if len(s.SyncSeen) != len(state.SyncSeen) || report.Added > 0 || s.SyncCursor != state.SyncCursor {
			if report.Added > 0 {
				if _, e := backupData(dataFile); e != nil {
					syncStatus = "Backup failed; no matches saved."
					syncNext = time.Time{}
					redraw()
					return
				}
			}
			if !change(s) {
				syncStatus = "Could not save imported matches."
				syncNext = time.Time{}
				redraw()
				return
			}
		}
		syncStatus = fmt.Sprintf("Last sync %s — %d added, %d duplicates, %d unsupported/incomplete, %d older skipped.", time.Now().Format("15:04"), report.Added, report.Duplicates, report.Skipped, report.Older)
		if report.More {
			syncStatus += " More matches exist; only newest 20 checked."
		}
		if tab == 8 || report.Added > 0 {
			rebuild()
		} else {
			redraw()
		}
	default:
	}
}

func nextSyncTime(last string) time.Time {
	t, e := time.Parse(time.RFC3339, last)
	if e != nil {
		return time.Now()
	}
	return t.Add(syncInterval)
}
