package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const appVersion = "3.0.1"
const defaultFeed = "https://github.com/Noiarotp/UltronTracker/releases/latest/download/update.json"
const maxPackage = 40 << 20

type releaseManifest struct {
	Product string `json:"product"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
	URL     string `json:"url,omitempty"`
}
type updatePackage struct {
	Manifest releaseManifest
	Binary   []byte
}

func versionParts(v string) ([3]int, error) {
	var p [3]int
	s := strings.Split(v, ".")
	if len(s) != 3 {
		return p, fmt.Errorf("Version must be major.minor.patch")
	}
	for i, x := range s {
		n, e := strconv.Atoi(x)
		if e != nil || n < 0 || n > 999999 || strconv.Itoa(n) != x {
			return p, fmt.Errorf("Invalid version: %s", v)
		}
		p[i] = n
	}
	return p, nil
}
func newer(v, current string) (bool, error) {
	a, e := versionParts(v)
	if e != nil {
		return false, e
	}
	b, e := versionParts(current)
	if e != nil {
		return false, e
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i], nil
		}
	}
	return false, nil
}
func digest(b []byte) string  { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func validHash(s string) bool { b, e := hex.DecodeString(s); return e == nil && len(b) == 32 }
func limited(r io.Reader, n int64) ([]byte, error) {
	b, e := io.ReadAll(io.LimitReader(r, n+1))
	if e != nil {
		return nil, e
	}
	if int64(len(b)) > n {
		return nil, fmt.Errorf("File exceeds permitted size")
	}
	return b, nil
}
func validateManifest(m releaseManifest) error {
	if m.Product != "UltronTracker" {
		return fmt.Errorf("Not an Ultron Tracker release")
	}
	if _, e := versionParts(m.Version); e != nil {
		return e
	}
	if !validHash(m.SHA256) {
		return fmt.Errorf("Missing or invalid SHA-256")
	}
	return nil
}
func readPackage(b []byte, current string) (updatePackage, error) {
	var p updatePackage
	if len(b) > maxPackage {
		return p, fmt.Errorf("ZIP exceeds 40 MB")
	}
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		return p, e
	}
	if len(z.File) > 10 {
		return p, fmt.Errorf("Unexpected release contents")
	}
	seen := map[string]bool{}
	for _, f := range z.File {
		if f.Name != "release.json" && f.Name != "UltronTracker.exe" && f.Name != "README.txt" {
			return p, fmt.Errorf("Unexpected ZIP entry: %s", f.Name)
		}
		if seen[f.Name] || !f.Mode().IsRegular() {
			return p, fmt.Errorf("Invalid ZIP entry: %s", f.Name)
		}
		seen[f.Name] = true
		if f.Name == "README.txt" {
			continue
		}
		r, e := f.Open()
		if e != nil {
			return p, e
		}
		var limit int64 = maxPackage
		if f.Name == "release.json" {
			limit = 8192
		}
		v, e := limited(r, limit)
		r.Close()
		if e != nil {
			return p, e
		}
		if f.Name == "release.json" {
			if e = json.Unmarshal(v, &p.Manifest); e != nil {
				return p, e
			}
		} else {
			p.Binary = v
		}
	}
	if !seen["release.json"] || !seen["UltronTracker.exe"] {
		return p, fmt.Errorf("Release ZIP needs release.json and UltronTracker.exe")
	}
	if e = validateManifest(p.Manifest); e != nil {
		return p, e
	}
	ok, e := newer(p.Manifest.Version, current)
	if e != nil {
		return p, e
	}
	if !ok {
		return p, fmt.Errorf("Release %s is not newer than %s", p.Manifest.Version, current)
	}
	if !strings.EqualFold(digest(p.Binary), p.Manifest.SHA256) {
		return p, fmt.Errorf("Executable checksum mismatch")
	}
	exe, e := pe.NewFile(bytes.NewReader(p.Binary))
	if e != nil {
		return p, fmt.Errorf("Invalid Windows executable: %w", e)
	}
	defer exe.Close()
	if exe.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || exe.Characteristics&0x2000 != 0 {
		return p, fmt.Errorf("Expected a 64-bit Windows application")
	}
	if _, ok := exe.OptionalHeader.(*pe.OptionalHeader64); !ok {
		return p, fmt.Errorf("Invalid executable header")
	}
	return p, nil
}
func localPackage(path string) (updatePackage, error) {
	f, e := os.Open(path)
	if e != nil {
		return updatePackage{}, e
	}
	defer f.Close()
	b, e := limited(f, maxPackage)
	if e != nil {
		return updatePackage{}, e
	}
	return readPackage(b, appVersion)
}
func httpsURL(s string) error {
	u, e := url.Parse(s)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return fmt.Errorf("Use a valid HTTPS URL without credentials or a fragment")
	}
	return nil
}
func fetchURL(s string, limit int64) ([]byte, error) {
	if e := httpsURL(s); e != nil {
		return nil, e
	}
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("Too many redirects")
		}
		return httpsURL(r.URL.String())
	}}
	r, e := client.Get(s)
	if e != nil {
		return nil, e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("Server returned %s", r.Status)
	}
	return limited(r.Body, limit)
}
func checkFeed(s string) (releaseManifest, error) {
	var m releaseManifest
	b, e := fetchURL(s, 8192)
	if e != nil {
		return m, e
	}
	if e = json.Unmarshal(b, &m); e != nil {
		return m, e
	}
	if e = validateManifest(m); e != nil {
		return m, e
	}
	return m, httpsURL(m.URL)
}
func downloadRelease(m releaseManifest) (updatePackage, error) {
	b, e := fetchURL(m.URL, maxPackage)
	if e != nil {
		return updatePackage{}, e
	}
	if !strings.EqualFold(digest(b), m.SHA256) {
		return updatePackage{}, fmt.Errorf("Downloaded ZIP checksum mismatch")
	}
	p, e := readPackage(b, appVersion)
	if e == nil && p.Manifest.Version != m.Version {
		return updatePackage{}, fmt.Errorf("Feed and package versions disagree")
	}
	return p, e
}
func copyFile(src, dst string) error {
	f, e := os.Open(src)
	if e != nil {
		return e
	}
	defer f.Close()
	o, e := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	_, e = io.Copy(o, f)
	if e == nil {
		e = o.Sync()
	}
	ce := o.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		os.Remove(dst)
	}
	return e
}

// Install the staged executable, retaining the previous executable. The caller is responsible for ensuring the old process has exited.
func replaceExecutable(target, stage, backup string, start func() error) error {
	if _, e := os.Stat(backup); !os.IsNotExist(e) {
		return fmt.Errorf("Backup path already exists or is inaccessible")
	}
	if e := os.Rename(target, backup); e != nil {
		return fmt.Errorf("Could not back up application: %w", e)
	}
	if e := os.Rename(stage, target); e != nil {
		if r := os.Rename(backup, target); r != nil {
			return fmt.Errorf("Install failed (%v); restore failed (%v); previous executable at %s", e, r, backup)
		}
		return fmt.Errorf("Install failed; previous application restored: %w", e)
	}
	if e := start(); e != nil {
		if r := os.Rename(target, stage); r != nil {
			return fmt.Errorf("Launch failed (%v); could not move failed executable (%v); previous executable at %s", e, r, backup)
		}
		if r := os.Rename(backup, target); r != nil {
			return fmt.Errorf("Launch failed (%v); restore failed (%v); previous executable at %s", e, r, backup)
		}
		return fmt.Errorf("Launch failed; previous application restored: %w", e)
	}
	return nil
}
func backupData(data string) (string, error) {
	d := filepath.Join(filepath.Dir(data), "backups")
	if e := os.MkdirAll(d, 0700); e != nil {
		return "", e
	}
	p := filepath.Join(d, "matches-"+time.Now().Format("20060102-150405.000000000")+".json")
	return p, copyFile(data, p)
}
