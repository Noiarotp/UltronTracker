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
	idSyncSkip = 139
	idSyncRestoreSkipped = 140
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
	Refresh string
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
	n:=0
	for _,key:=range state.SyncSkipped {if strings.HasPrefix(key,state.SyncUID+":"){n++}}
	button(idSyncRestoreSkipped,fmt.Sprintf("Reset skipped (%d)",n))
}
func syncLayout() {
	place(idSyncUID, 24, 192, 270, 29)
	place(idSyncKey, 24, 258, width-48, 29)
	place(idSyncSave, 24, 310, 150, 32)
	place(idSyncNow, 184, 310, 130, 32)
	place(idSyncToggle, 324, 310, 200, 32)
	place(idSyncReview, 534, 310, 240, 32)
	place(idSyncRestoreSkipped, 784, 310, width-808, 32)
}
func syncPaint(dc uintptr) {
	label(dc, "Account match sync / free review or optional paid API", 24, 132, width-48, 28, "section", white)
	label(dc, "Your Marvel Rivals numeric player UID", 24, 165, width-48, 23, "small", muted)
	label(dc, "Optional RivalsIsland API key (leave blank for free mode)", 24, 231, width-48, 23, "small", muted)
	txt(dc, syncStatus, 24, 352, width-48, 115, "body", cyan, 0x10)
	txt(dc, "Free mode: RivalsTracker public history (experimental, no key). Checks up to 20 recent matches for review. Final hits, accuracy, award and rank need confirmation. Free hourly sync can request a profile refresh once per hour with your permission. Paid RivalsIsland requests remain opt-in; failed requests can fall back to free review.", 24, 475, width-48, 100, "body", white, 0x10)
	txt(dc, "No game login or memory access. The unofficial refresh request may be queued or rejected; cached reads remain available. Screenshot/manual logging remain available. Never buy credits just to test this beta.", 24, 585, width-48, 90, "small", muted, 0x10)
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
		s.SyncLastRefresh = ""
		s.SyncRefresh = false
	}
	if s.SyncUID != uid || key != syncKey || uid == "" {
		s.SyncAuto = false
		s.SyncRefresh = false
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
func isPublicReview() bool {
	return tab==1 && editing<0 && imported && draft.ImportSource=="RivalsTracker review" && draft.RemoteUID==state.SyncUID && draft.RemoteID!=""
}
func nextPublicReview() {
	for len(publicQueue)>0 {
		g:=publicQueue[0]
		if g.RemoteUID!=state.SyncUID || publicSeen(state,g.RemoteUID,g.RemoteID) || publicSkipped(state,g.RemoteUID,g.RemoteID){
			publicQueue=publicQueue[1:]
			continue
		}
		editing=-1
		imported=true
		draft=g
		tab=1
		rebuild()
		return
	}
	syncStatus="Review queue finished. Sync again to check for new matches."
	openTab(8)
}
func syncCommand(id int) {
	switch id {
	case idSyncSkip:
		if !isPublicReview(){return}
		if !ask("Skip this match? It will not be saved or offered again unless you reset skipped matches. Continue?"){return}
		s:=skipPublic(state,draft.RemoteUID,draft.RemoteID)
		if !publicSkipped(s,draft.RemoteUID,draft.RemoteID) && !publicSeen(s,draft.RemoteUID,draft.RemoteID){msg("Could not identify this match.");return}
		if !change(s){return}
		nextPublicReview()
	case idSyncRestoreSkipped:
		if syncBusy {msg("Finish the current sync first.");return}
		if !ask("Reset skipped matches for this account? Eligible matches may reappear on your next sync. Existing match history will not change. Older matches may still be excluded."){return}
		if change(restorePublicSkipped(state,state.SyncUID)){
			syncStatus="Skipped matches reset. Click Sync now to retrieve eligible matches."
			rebuild()
		}
	case idSyncReview:
		if len(publicQueue)==0 {msg("No free matches are ready to review.");return}
		nextPublicReview()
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
		refresh := false
		if syncKey=="" && publicRefreshDue(state.SyncLastRefresh,time.Now()) {
			refresh = ask("Request a RivalsTracker profile refresh before reading matches? The provider may queue the request. No API credits; at most once per hour.")
		}
		startSync(refresh)
	case idSyncToggle:
		if syncBusy {
			msg("Wait for the current request to finish.")
			return
		}
		if state.SyncAuto {
			s := state
			s.SyncAuto = false
			s.SyncRefresh = false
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
		s.SyncRefresh = false
		if syncKey=="" {
			s.SyncRefresh = ask("Also request a RivalsTracker profile refresh at most once per hour? This is an unofficial provider operation. Choose No for cached reads only.")
		}
		if change(s) {
			syncNext = nextSyncTime(state.SyncLastAttempt)
			syncStatus = "Hourly sync enabled."
			rebuild()
			syncTick()
		}
	}
}
func startSync(wantRefresh bool) {
	if syncBusy || state.SyncUID == "" || tab == 1 {
		return
	}
	s := state
	now:=time.Now()
	s.SyncLastAttempt = now.UTC().Format(time.RFC3339)
	refresh:=wantRefresh && syncKey=="" && publicRefreshDue(s.SyncLastRefresh,now)
	if refresh {s.SyncLastRefresh=s.SyncLastAttempt}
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
		ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
		defer cancel()
		result := syncResult{UID: uid}
		if refresh {
			rc,stop:=context.WithTimeout(ctx,15*time.Second)
			result.Refresh=requestPublicRefresh(rc,syncClient(),publicSyncBase,uid)
			stop()
		}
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
		startSync(state.SyncRefresh)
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
				publicQueue = nil
				for _,g:=range r.Public.Candidates {
					if !publicSeen(state,g.RemoteUID,g.RemoteID) && !publicSkipped(state,g.RemoteUID,g.RemoteID) {
						publicQueue=append(publicQueue,g)
					}
				}
				syncStatus = publicSummary(*r.Public)
			}
			if r.Refresh!="" {syncStatus += " "+r.Refresh}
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
