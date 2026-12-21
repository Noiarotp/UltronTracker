package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionComparison(t *testing.T) {
	for _, c := range []struct {
		v, old     string
		want, fail bool
	}{{"2.10.0", "2.9.9", true, false}, {"2.1.0", "2.1.0", false, false}, {"1.9.9", "2.0.0", false, false}, {"2.1", "2.0.0", false, true}, {"02.1.0", "2.0.0", false, true}, {"2.1.-1", "2.0.0", false, true}} {
		got, e := newer(c.v, c.old)
		if got != c.want || (e != nil) != c.fail {
			t.Errorf("%+v got %v %v", c, got, e)
		}
	}
}
func testZip(t *testing.T, m releaseManifest, exe []byte, extra string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	data, _ := json.Marshal(m)
	for _, p := range []struct {
		name string
		b    []byte
	}{{"release.json", data}, {"UltronTracker.exe", exe}, {extra, []byte("invalid")}} {
		if p.name == "" {
			continue
		}
		w, e := z.Create(p.name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write(p.b); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func TestPackageRejection(t *testing.T) {
	exe := []byte("not an executable")
	m := releaseManifest{Product: "UltronTracker", Version: "99.0.0", SHA256: digest(exe)}
	for _, c := range []struct {
		name, expected, extra string
		m                     releaseManifest
		exe                   []byte
	}{{"non-PE", "Invalid Windows executable", "", m, exe}, {"tamper", "checksum mismatch", "", m, []byte("changed")}, {"traversal", "Unexpected ZIP entry", "../evil.exe", m, exe}, {"duplicate", "Invalid ZIP entry", "UltronTracker.exe", m, exe}, {"downgrade", "not newer", "", releaseManifest{Product: m.Product, Version: "2.0.0", SHA256: m.SHA256}, exe}, {"wrong product", "Not an Ultron Tracker", "", releaseManifest{Product: "Other", Version: m.Version, SHA256: m.SHA256}, exe}} {
		t.Run(c.name, func(t *testing.T) {
			_, e := readPackage(testZip(t, c.m, c.exe, c.extra), appVersion)
			if e == nil || !strings.Contains(e.Error(), c.expected) {
				t.Fatalf("got %v, expected %s", e, c.expected)
			}
		})
	}
}
func TestActualRelease(t *testing.T) {
	p := os.Getenv("ULTRON_TEST_RELEASE")
	if p == "" {
		t.Skip("set ULTRON_TEST_RELEASE to the packaged release")
	}
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	pkg, e := readPackage(b, "2.0.0")
	if e != nil {
		t.Fatal(e)
	}
	if pkg.Manifest.Version != appVersion {
		t.Fatal(pkg.Manifest.Version)
	}
	if _, e = readPackage(b, appVersion); e == nil {
		t.Fatal("same-version install accepted")
	}
}
func TestReplaceAndRollback(t *testing.T) {
	for _, mode := range []string{"success", "launch failure", "missing stage"} {
		t.Run(mode, func(t *testing.T) {
			d := t.TempDir()
			target, stage, backup := filepath.Join(d, "app.exe"), filepath.Join(d, "new.exe"), filepath.Join(d, "backup.exe")
			if e := os.WriteFile(target, []byte("old"), 0600); e != nil {
				t.Fatal(e)
			}
			if mode != "missing stage" {
				if e := os.WriteFile(stage, []byte("new"), 0600); e != nil {
					t.Fatal(e)
				}
			}
			started := false
			e := replaceExecutable(target, stage, backup, func() error {
				started = true
				if mode == "launch failure" {
					return fmt.Errorf("simulated launch failure")
				}
				return nil
			})
			got, _ := os.ReadFile(target)
			if mode == "success" {
				old, _ := os.ReadFile(backup)
				if e != nil || !started || string(got) != "new" || string(old) != "old" {
					t.Fatalf("%v %s %s", e, got, old)
				}
			} else {
				if e == nil || string(got) != "old" {
					t.Fatalf("rollback: %v %s", e, got)
				}
				if _, e = os.Stat(backup); !os.IsNotExist(e) {
					t.Fatal("backup should be restored")
				}
			}
		})
	}
}
func TestBackupData(t *testing.T) {
	p := filepath.Join(t.TempDir(), "matches.json")
	data := []byte(`{"version":1,"matches":[]}`)
	if e := os.WriteFile(p, data, 0600); e != nil {
		t.Fatal(e)
	}
	b, e := backupData(p)
	if e != nil {
		t.Fatal(e)
	}
	got, _ := os.ReadFile(b)
	orig, _ := os.ReadFile(p)
	if !bytes.Equal(data, got) || !bytes.Equal(data, orig) {
		t.Fatal("data changed")
	}
}
func TestHTTPSOnly(t *testing.T) {
	for _, s := range []string{"http://example.com", "https://user:pass@example.com", "file:///tmp/test", "https://", "https://example.com/#a"} {
		if httpsURL(s) == nil {
			t.Fatal(s)
		}
	}
	if e := httpsURL("https://example.com/releases/latest.json"); e != nil {
		t.Fatal(e)
	}
}
