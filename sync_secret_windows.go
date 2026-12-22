//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

// DPAPI default scope binds encrypted data to the current Windows user.
var crypt32 = syscall.NewLazyDLL("crypt32.dll")
var protectData = crypt32.NewProc("CryptProtectData")
var unprotectData = crypt32.NewProc("CryptUnprotectData")
var freeLocal = kernel.NewProc("LocalFree")

type dataBlob struct {
	Size uint32
	Data *byte
}
type syncCredential struct {
	UID string `json:"uid"`
	Key string `json:"key"`
}

func credentialPath() string { return filepath.Join(filepath.Dir(dataFile), "sync-credential.dpapi") }
func cryptCredential(input []byte, encrypt bool) ([]byte, error) {
	if len(input) == 0 || len(input) > 65536 {
		return nil, errors.New("Invalid credential size.")
	}
	in := dataBlob{uint32(len(input)), &input[0]}
	var out dataBlob
	p := unprotectData
	if encrypt {
		p = protectData
	}
	// No user interaction; no machine-wide flag and no optional entropy.
	r, _, _ := p.Call(uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(input)
	if r == 0 || out.Data == nil || out.Size == 0 {
		return nil, errors.New("Windows could not protect or unlock the API credential.")
	}
	defer freeLocal.Call(uintptr(unsafe.Pointer(out.Data)))
	if out.Size > 65536 {
		return nil, errors.New("Invalid protected credential size.")
	}
	raw := unsafe.Slice(out.Data, int(out.Size))
	result := append([]byte(nil), raw...)
	clear(raw)
	return result, nil
}
func readSyncKey(uid string) (string, error) {
	path := credentialPath()
	f, e := os.Open(path)
	if os.IsNotExist(e) {
		return "", nil
	}
	if e != nil {
		return "", errors.New("Could not open saved credential.")
	}
	b, e := limited(f, 65536)
	f.Close()
	if e != nil {
		return "", errors.New("Could not read saved credential.")
	}
	plain, e := cryptCredential(b, false)
	if e != nil {
		return "", e
	}
	defer clear(plain)
	var c syncCredential
	if e = json.Unmarshal(plain, &c); e != nil || c.UID != uid || len(c.Key) > 512 || c.Key == "" {
		return "", errors.New("Saved credential does not match the configured player.")
	}
	return c.Key, nil
}
func writeSyncKey(uid, key string) error {
	p := credentialPath()
	if key == "" || uid == "" {
		e := os.Remove(p)
		if os.IsNotExist(e) {
			return nil
		}
		return e
	}
	plain, e := json.Marshal(syncCredential{uid, key})
	if e != nil {
		return e
	}
	defer clear(plain)
	b, e := cryptCredential(plain, true)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(p), "credential-*.tmp")
	if e != nil {
		return e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(tmp, p)
}
