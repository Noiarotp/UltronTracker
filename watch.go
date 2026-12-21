package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type shotStamp struct {
	size     int64
	modified time.Time
}
type shotWatch struct {
	folder        string
	seen, pending map[string]shotStamp
}

func shotFiles(folder string) (map[string]shotStamp, error) {
	entries, e := os.ReadDir(folder)
	if e != nil {
		return nil, e
	}
	out := map[string]shotStamp{}
	for _, v := range entries {
		if v.IsDir() || v.Type()&os.ModeSymlink != 0 {
			continue
		}
		switch strings.ToLower(filepath.Ext(v.Name())) {
		case ".png", ".jpg", ".jpeg", ".bmp", ".webp":
		default:
			continue
		}
		i, e := v.Info()
		if e == nil && i.Mode().IsRegular() && i.Size() > 0 && i.Size() <= 40<<20 {
			out[filepath.Join(folder, v.Name())] = shotStamp{i.Size(), i.ModTime()}
		}
	}
	return out, nil
}
func newShotWatch(folder string) (*shotWatch, error) {
	m, e := shotFiles(folder)
	if e != nil {
		return nil, e
	}
	return &shotWatch{folder: folder, seen: m, pending: map[string]shotStamp{}}, nil
}

// A new file must be unchanged across two scans. Initial files are ignored.
func (w *shotWatch) scan() (string, error) {
	files, e := shotFiles(w.folder)
	if e != nil {
		return "", e
	}
	var ready []string
	for p, v := range files {
		if old, ok := w.seen[p]; ok && old == v {
			delete(w.pending, p)
			continue
		}
		if old, ok := w.pending[p]; ok && old == v {
			ready = append(ready, p)
		} else {
			w.pending[p] = v
		}
	}
	for p := range w.pending {
		if _, ok := files[p]; !ok {
			delete(w.pending, p)
		}
	}
	for p := range w.seen {
		if _, ok := files[p]; !ok {
			delete(w.seen, p)
		}
	}
	sort.Strings(ready)
	if len(ready) == 0 {
		return "", nil
	}
	p := ready[0]
	w.seen[p] = files[p]
	delete(w.pending, p)
	return p, nil
}
