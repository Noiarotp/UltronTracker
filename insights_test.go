package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHeroRows(t *testing.T) {
	gs := []Match{{Win: true, Allies: "Iron Man, iron man; Peni Parker", Enemies: "Hela"}, {Allies: "IRON MAN", Enemies: "Hela, Hela"}}
	a := strings.Join(heroRows(gs, true), "\n")
	if !strings.Contains(a, "Iron Man: 1W-1L") || !strings.Contains(a, "Peni Parker: 1W-0L") {
		t.Fatal(a)
	}
	if !strings.Contains(strings.Join(heroRows(gs, false), ""), "Hela: 1W-1L") {
		t.Fatal("enemy count")
	}
}
func TestPerformance(t *testing.T) {
	g := Match{Minutes: 10, D: 4, Final: 5, Damage: 10000, Healing: 12000, Accuracy: 50}
	gs := make([]Match, 8)
	for i := range gs {
		gs[i] = g
	}
	if _, _, ok := performance(g, gs[:7]); ok {
		t.Fatal("small sample")
	}
	if v, n, ok := performance(g, gs); !ok || v != 50 || n != 8 {
		t.Fatal(v, n, ok)
	}
	g.Win = true
	if v, _, _ := performance(g, gs); v != 50 {
		t.Fatal("result affected score")
	}
	g.D = 0
	g.Final = 6
	g.Damage++
	g.Healing++
	g.Accuracy++
	if v, _, _ := performance(g, gs); v != 100 {
		t.Fatal(v)
	}
	g.Minutes = 0
	if _, _, ok := performance(g, gs); ok {
		t.Fatal("untimed")
	}
}
func TestProjection(t *testing.T) {
	if d, ok := rankDistance("Celestial I", 80); !ok || d != 20 {
		t.Fatal(d, ok)
	}
	if d, ok := rankDistance("Eternity", 0); !ok || d != 0 {
		t.Fatal(d, ok)
	}
	if _, ok := rankDistance("Gold (division unknown)", 0); ok {
		t.Fatal("unknown")
	}
	s := State{Rank: "Celestial I", RankProgress: "50", Games: make([]Match, 5)}
	for i := range s.Games {
		s.Games[i].Points = "10"
	}
	if !strings.Contains(strings.Join(projection(s), "\n"), "about 5 games") {
		t.Fatal(projection(s))
	}
	if advanceProgress(s, Match{Rank: s.Rank, Points: "-10"}) != "40" {
		t.Fatal("advance")
	}
	if advanceProgress(s, Match{Rank: "Eternity", Points: "10"}) != "" {
		t.Fatal("rank changed")
	}
	for i := range s.Games {
		s.Games[i].Points = "-10"
	}
	if !strings.Contains(strings.Join(projection(s), "\n"), "No positive") {
		t.Fatal(projection(s))
	}
}
func TestSession(t *testing.T) {
	gs := []Match{{Date: "2026-01-01", LoggedAt: "2026-01-01T10:00:00Z"}, {Date: "2026-01-01", LoggedAt: "2026-01-01T12:00:00Z"}, {Date: "2026-01-01", LoggedAt: "2026-01-01T12:30:00Z"}}
	if len(session(gs)) != 2 {
		t.Fatal("gap")
	}
	gs[2].Date = "2026-01-02"
	if len(session(gs)) != 1 {
		t.Fatal("date")
	}
	gs[1].LoggedAt = ""
	gs[2].Date = gs[1].Date
	if len(session(gs)) != 3 {
		t.Fatal("old data fallback")
	}
}
func TestWatcher(t *testing.T) {
	p := t.TempDir()
	write := func(n, s string) {
		if e := os.WriteFile(filepath.Join(p, n), []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write("old.png", "old")
	w, e := newShotWatch(p)
	if e != nil {
		t.Fatal(e)
	}
	write("new.png", "a")
	write("ignore.txt", "a")
	if got, _ := w.scan(); got != "" {
		t.Fatal("unstable", got)
	}
	write("new.png", "ab")
	if got, _ := w.scan(); got != "" {
		t.Fatal("changed", got)
	}
	if got, _ := w.scan(); got != filepath.Join(p, "new.png") {
		t.Fatal("not detected", got)
	}
	if got, _ := w.scan(); got != "" {
		t.Fatal("duplicate", got)
	}
	write("another.JPG", "a")
	os.Chtimes(filepath.Join(p, "another.JPG"), time.Now(), time.Now())
	w.scan()
	if got, _ := w.scan(); got != filepath.Join(p, "another.JPG") {
		t.Fatal(got)
	}
}
func TestNewFieldsRoundTrip(t *testing.T) {
	s := testState()
	s.RankProgress = "25"
	s.WatchFolder = "example"
	s.Games[0].Allies = "Peni Parker"
	s.Games[0].Enemies = "Hela"
	p := filepath.Join(t.TempDir(), "matches.json")
	if e := save(p, s); e != nil {
		t.Fatal(e)
	}
	g, e := load(p)
	if e != nil || g.WatchFolder != s.WatchFolder || g.RankProgress != "25" || g.Games[0].Allies != "Peni Parker" || g.Games[0].Enemies != "Hela" {
		t.Fatal(g, e)
	}
}
