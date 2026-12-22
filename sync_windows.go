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
	wmSyncResult = 0x8003
)

var syncKey string
var syncBusy bool
var syncNext time.Time
var syncStatus = "Not configured. Enter your own player UID and provider API key."
var syncResults = make(chan syncResult, 1)

type syncResult struct {
	UID  string
	Page syncPage
	Err  error
}

func initSync() {
	key, e := readSyncKey(state.SyncUID)
	syncKey = key
	if state.SyncAuto && syncKey != "" && validUID(state.SyncUID) {
		syncNext = nextSyncTime(state.SyncLastAttempt)
		syncStatus = "Automatic sync enabled (hourly while open)."
	} else if state.SyncAuto {
		syncStatus = "Automatic sync paused: enter API key."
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
}
func syncLayout() {
	place(idSyncUID, 24, 192, 270, 29)
	place(idSyncKey, 24, 258, width-48, 29)
	place(idSyncSave, 24, 310, 150, 32)
	place(idSyncNow, 184, 310, 130, 32)
	place(idSyncToggle, 324, 310, 200, 32)
}
func syncPaint(dc uintptr) {
	label(dc, "Account match sync / RivalsIsland", 24, 132, width-48, 28, "section", white)
	label(dc, "Your Marvel Rivals numeric player UID", 24, 165, width-48, 23, "small", muted)
	label(dc, "API key (masked; saved encrypted for your Windows user)", 24, 231, width-48, 23, "small", muted)
	txt(dc, syncStatus, 24, 363, width-48, 82, "body", cyan, 0x10)
	txt(dc, "Provider: https://api.rivalsisland.com — sign in via Discord and generate an API key. Your own profile must be accessible. No game login or memory access. Requests consume provider credits: 100 per started 20 results, 10 for empty filtered results, plus possible search charges. Check provider pricing before enabling. Hourly sync is optional and stops on errors.", 24, 455, width-48, 100, "body", white, 0x10)
	txt(dc, "Initial sync checks the latest 20 competitive matches; later requests use a time filter. Only complete single-hero Ultron games are saved. Skips draws, incomplete records, duplicate matches and dates older than your existing history. No blocked-damage data from API. Screenshot/manual logging still works. Keep the app open to sync.", 24, 568, width-48, 90, "small", muted, 0x10)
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
	if !change(s) {
		return false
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
	case idSyncSave:
		if saveSyncSettings() {
			rebuild()
		}
	case idSyncNow:
		if !saveSyncSettings() {
			return
		}
		if syncKey == "" || state.SyncUID == "" {
			msg("Enter UID and API key first.")
			return
		}
		if !ask("Request up to 20 competitive matches? This uses RivalsIsland API credits (typically 100, possible additional charges). Continue?") {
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
		if state.SyncUID == "" || syncKey == "" {
			msg("Enter UID and API key first.")
			return
		}
		if !ask("Enable automatic requests every hour while the tracker is open? Each request consumes provider credits (typically 100, possible additional charges), even when no games are imported. Check your quota/billing. Disable at any time. Continue?") {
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
	if syncBusy || state.SyncUID == "" || syncKey == "" || tab == 1 {
		return
	}
	s := state
	s.SyncLastAttempt = time.Now().UTC().Format(time.RFC3339)
	if !change(s) {
		syncNext = time.Time{}
		return
	}
	uid, key, h, cursor := state.SyncUID, syncKey, hwnd, state.SyncCursor
	syncBusy = true
	syncNext = time.Now().Add(syncInterval)
	syncStatus = "Fetching recent competitive matches..."
	redraw()
	go func() {
		p, e := fetchSync(context.Background(), syncClient(), syncBase, uid, key, cursor)
		syncResults <- syncResult{uid, p, e}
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
