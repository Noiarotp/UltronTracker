//go:build windows

package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

//go:embed ocr.ps1
var ocrScript string
var dialogDLL = syscall.NewLazyDLL("comdlg32.dll")
var openFile = dialogDLL.NewProc("GetOpenFileNameW")

type openFileName struct {
	Size                         uint32
	Owner, Instance              uintptr
	Filter, CustomFilter         *uint16
	MaxCustomFilter, FilterIndex uint32
	File                         *uint16
	MaxFile                      uint32
	FileTitle                    *uint16
	MaxFileTitle                 uint32
	InitialDir, Title            *uint16
	Flags                        uint32
	FileOffset, FileExtension    uint16
	DefExt                       *uint16
	CustData, Hook               uintptr
	Template                     *uint16
	Reserved                     uintptr
	Reserved2, FlagsEx           uint32
}

func pickImage() string {
	b := make([]uint16, 32768)
	f := syscall.StringToUTF16("Screenshots (*.png;*.jpg;*.jpeg;*.bmp;*.webp)")
	f = append(f, syscall.StringToUTF16("*.png;*.jpg;*.jpeg;*.bmp;*.webp")...)
	f = append(f, 0)
	o := openFileName{Owner: hwnd, Filter: &f[0], File: &b[0], MaxFile: uint32(len(b)), Title: u("Choose your end-of-match scoreboard"), Flags: 0x80000 | 0x1000 | 0x800 | 0x8, FilterIndex: 1}
	o.Size = uint32(unsafe.Sizeof(o))
	r, _, _ := openFile.Call(uintptr(unsafe.Pointer(&o)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(b)
}
func screenshot(path, player string) (Match, error) {
	base := fresh()
	known := map[string]bool{}
	for _, g := range state.Games {
		known[g.ImageHash] = true
	}
	return screenshotWith(path, player, base, known)
}
func screenshotWith(path, player string, base Match, known map[string]bool) (Match, error) {
	base.ImportSource = filepath.Base(path)
	f, e := os.Open(path)
	if e != nil {
		return base, e
	}
	defer f.Close()
	b, e := limited(f, 40*1024*1024)
	if e != nil {
		return base, e
	}
	if len(b) > 40*1024*1024 {
		return base, fmt.Errorf("Image exceeds 40 MB")
	}
	base.ImageHash = fmt.Sprintf("%x", sha256.Sum256(b))
	if known[base.ImageHash] {
		return base, fmt.Errorf("This exact screenshot was already imported")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.CommandContext(ctx, ps, "-NoProfile", "-NonInteractive", "-Command", ocrScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Env = append(os.Environ(), "ULTRON_OCR_IMAGE="+path)
	out, e := cmd.Output()
	if ctx.Err() != nil {
		return base, fmt.Errorf("Windows OCR timed out")
	}
	if e != nil {
		if ex, ok := e.(*exec.ExitError); ok {
			return base, fmt.Errorf("Windows OCR failed: %s", strings.TrimSpace(string(ex.Stderr)))
		}
		return base, e
	}
	var words []Word
	if e = json.Unmarshal(out, &words); e != nil {
		return base, fmt.Errorf("Windows OCR returned unreadable data: %w", e)
	}
	return parseScoreboard(words, player, base)
}
