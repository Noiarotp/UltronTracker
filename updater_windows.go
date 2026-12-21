//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	idUpdates       = 116
	idInstallUpdate = 117
	idCheckUpdate   = 118
	idUpdateBackups = 119
	idFeedURL       = 220
	wmUpdateResult  = 0x8001
)

var postMessage = user.NewProc("PostMessageW")
var feedBusy bool
var feedResult = make(chan updateResult, 1)

type updateResult struct {
	manifest releaseManifest
	pkg      updatePackage
	err      error
	download bool
	silent   bool
}

func feedPath() string { return filepath.Join(filepath.Dir(dataFile), "update-feed.txt") }
func storedFeed() string {
	b, _ := os.ReadFile(feedPath())
	if s := strings.TrimSpace(string(b)); s != "" {
		return s
	}
	return defaultFeed
}
func pickUpdate() string {
	b := make([]uint16, 32768)
	f := syscall.StringToUTF16("Ultron Tracker release ZIP (*.zip)")
	f = append(f, syscall.StringToUTF16("*.zip")...)
	f = append(f, 0)
	o := openFileName{Owner: hwnd, Filter: &f[0], File: &b[0], MaxFile: uint32(len(b)), Title: u("Choose a trusted Ultron Tracker release ZIP"), Flags: 0x80000 | 0x1000 | 0x800 | 0x8, FilterIndex: 1}
	o.Size = uint32(unsafe.Sizeof(o))
	r, _, _ := openFile.Call(uintptr(unsafe.Pointer(&o)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(b)
}
func updatePaint(dc uintptr) {
	label(dc, "Updates", 24, 140, width-48, 30, "section", white)
	label(dc, "Installed version: "+appVersion, 24, 180, width-48, 32, "big", cyan)
	rect(dc, 24, 230, width-48, 130, panel)
	label(dc, "INSTALL FROM ZIP", 38, 240, width-76, 26, "section", white)
	txt(dc, "Download a trusted release ZIP, select it here, and confirm. The tracker backs up your match history and current executable, installs the new version, and restarts.", 38, 274, width-76, 70, "body", muted, 0x10)
	rect(dc, 24, 422, width-48, 163, panel)
	label(dc, "ONLINE RELEASE FEED", 38, 431, width-76, 26, "section", white)
	txt(dc, "The official GitHub feed is configured by default. The app checks on startup. You can also check manually or enter another trusted HTTPS feed. Downloads require confirmation.", 38, 464, width-76, 70, "body", muted, 0x10)
	if feedBusy {
		label(dc, "Checking or downloading update…", 24, 639, width-48, 28, "body", gold)
	}
	label(dc, "Only install updates from a source you trust. Checksums verify integrity, not publisher identity.", 24, 678, width-48, 28, "small", muted)
}
func beginFeedCheck() {
	if feedBusy {
		return
	}
	s := strings.TrimSpace(value(idFeedURL))
	if e := httpsURL(s); e != nil {
		msg(e.Error())
		return
	}
	if e := os.WriteFile(feedPath(), []byte(s), 0600); e != nil {
		msg(e.Error())
		return
	}
	startFeedCheck(s, false)
}
func startFeedCheck(s string, silent bool) {
	if feedBusy {
		return
	}
	feedBusy = true
	redraw()
	h := hwnd
	go func() {
		m, e := checkFeed(s)
		feedResult <- updateResult{manifest: m, err: e, silent: silent}
		postMessage.Call(h, wmUpdateResult, 0, 0)
	}()
}
func finishFeed() {
	var r updateResult
	select {
	case r = <-feedResult:
	default:
		return
	}
	feedBusy = false
	redraw()
	if r.err != nil {
		if !r.silent {
			msg("Update check failed:\n" + r.err.Error())
		}
		return
	}
	if r.download {
		confirmUpdate(r.pkg)
		return
	}
	ok, e := newer(r.manifest.Version, appVersion)
	if e != nil {
		msg(e.Error())
		return
	}
	if !ok {
		if !r.silent {
			msg("No newer version is available.")
		}
		return
	}
	if !ask("Version " + r.manifest.Version + " is available. Download from the configured release feed?\nOnly continue if you trust this source.") {
		return
	}
	feedBusy = true
	redraw()
	h := hwnd
	go func() {
		p, e := downloadRelease(r.manifest)
		feedResult <- updateResult{pkg: p, err: e, download: true}
		postMessage.Call(h, wmUpdateResult, 0, 0)
	}()
}
func confirmUpdate(p updatePackage) {
	if tab == 1 {
		msg("Save or cancel the current match before installing an update.")
		return
	}
	if !ask("Install Ultron Tracker " + p.Manifest.Version + "?\nYour saved matches and existing executable will be backed up. The app will close and restart.\nOnly continue if you trust the publisher of this ZIP.") {
		return
	}
	if e := stageUpdate(p); e != nil {
		msg("Could not prepare update:\n" + e.Error())
		return
	}
	destroy.Call(hwnd)
}
func stageUpdate(p updatePackage) error {
	target, e := os.Executable()
	if e != nil {
		return e
	}
	target, e = filepath.Abs(target)
	if e != nil {
		return e
	}
	dir := filepath.Dir(target)
	stage, e := os.MkdirTemp(dir, ".ultron-update-")
	if e != nil {
		return fmt.Errorf("The app folder must be writable: %w", e)
	}
	started := false
	defer func() {
		if !started {
			os.RemoveAll(stage)
		}
	}()
	if e = os.WriteFile(filepath.Join(stage, "new.exe"), p.Binary, 0600); e != nil {
		return e
	}
	helper := filepath.Join(stage, "helper.exe")
	if e = copyFile(target, helper); e != nil {
		return e
	}
	if _, e = backupData(dataFile); e != nil {
		return fmt.Errorf("Match backup failed: %w", e)
	}
	backups := filepath.Join(dir, "UltronTracker-backups")
	if e = os.MkdirAll(backups, 0700); e != nil {
		return e
	}
	backup := filepath.Join(backups, "UltronTracker-"+appVersion+"-"+time.Now().Format("20060102-150405.000000000")+".exe")
	handle, e := syscall.OpenProcess(syscall.SYNCHRONIZE, true, uint32(os.Getpid()))
	if e != nil {
		return e
	}
	defer syscall.CloseHandle(handle)
	cmd := exec.Command(helper, "--apply-update", strconv.FormatUint(uint64(handle), 10), target, backup, p.Manifest.SHA256)
	cmd.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: []syscall.Handle{handle}, HideWindow: true}
	if e = cmd.Start(); e != nil {
		return e
	}
	started = true
	cmd.Process.Release()
	return nil
}
func updaterMode() bool {
	if len(os.Args) < 2 || os.Args[1] != "--apply-update" {
		return false
	}
	if len(os.Args) != 6 {
		msg("Invalid update helper arguments")
		return true
	}
	h, e := strconv.ParseUint(os.Args[2], 10, 64)
	if e != nil {
		msg(e.Error())
		return true
	}
	handle := syscall.Handle(h)
	defer syscall.CloseHandle(handle)
	target, backup, hash := os.Args[3], os.Args[4], os.Args[5]
	helper, e := os.Executable()
	if e != nil {
		msg(e.Error())
		return true
	}
	stage := filepath.Dir(helper)
	if !strings.HasPrefix(filepath.Base(stage), ".ultron-update-") || !strings.EqualFold(filepath.Dir(stage), filepath.Dir(target)) || !strings.EqualFold(filepath.Dir(backup), filepath.Join(filepath.Dir(target), "UltronTracker-backups")) || !validHash(hash) {
		msg("Unsafe update paths")
		return true
	}
	v, e := syscall.WaitForSingleObject(handle, 60000)
	if e != nil || v != 0 {
		msg("Update cancelled: the original tracker did not exit.")
		return true
	}
	newFile := filepath.Join(stage, "new.exe")
	b, e := os.ReadFile(newFile)
	if e != nil || !strings.EqualFold(digest(b), hash) {
		msg("Staged executable checksum mismatch. The original tracker is unchanged.")
		return true
	}
	launch := func() error {
		c := exec.Command(target)
		c.Dir = filepath.Dir(target)
		if e := c.Start(); e != nil {
			return e
		}
		c.Process.Release()
		return nil
	}
	e = replaceExecutable(target, newFile, backup, launch)
	if e != nil {
		msg(e.Error())
		if _, s := os.Stat(target); s == nil {
			if r := launch(); r != nil {
				msg("Could not restart tracker: " + r.Error())
			}
		}
		return true
	}
	return true
}
func openUpdateBackups() {
	p := filepath.Join(filepath.Dir(dataFile), "backups")
	if e := os.MkdirAll(p, 0700); e != nil {
		msg(e.Error())
		return
	}
	shellOpen.Call(hwnd, ptr(u("open")), ptr(u(p)), 0, 0, 1)
	exe, e := os.Executable()
	if e == nil {
		p = filepath.Join(filepath.Dir(exe), "UltronTracker-backups")
		if _, e = os.Stat(p); e == nil {
			shellOpen.Call(hwnd, ptr(u("open")), ptr(u(p)), 0, 0, 1)
		}
	}
}
