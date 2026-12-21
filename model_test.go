package main

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"testing"
)

func testState() State {
	s := initial()
	s.Games = []Match{
		{Date: "2025-01-01", K: 10, D: 5, A: 8, Final: 3, Damage: 10000, Healing: 15000, Blocked: 3000, Accuracy: 50, Rank: ranks[0], Award: "SVP"},
		{Date: "2025-01-02", Win: true, K: 20, D: 4, A: 20, Final: 8, Damage: 14000, Healing: 18000, Blocked: 4000, Accuracy: 45, Rank: ranks[0], Award: "MVP"},
		{Date: "2025-01-03", Win: true, K: 30, D: 3, A: 25, Final: 10, Damage: 15000, Healing: 20000, Blocked: 5000, Accuracy: 55, Rank: ranks[0], Award: "MVP"},
		{Date: "2025-01-04", Win: true, K: 12, D: 2, A: 14, Final: 5, Damage: 8000, Healing: 7000, Blocked: 2000, Accuracy: 40, Rank: ranks[0], Award: "None"},
	}
	return s
}
func TestInitial(t *testing.T) {
	if len(initial().Games) != 0 {
		t.Fatal("new installation should be empty")
	}
	s := stats(testState().Games)
	if s.N != 4 || s.W != 3 || s.K != 72 || s.D != 14 || s.A != 67 || s.Healing != 60000 || s.Damage != 47000 || s.Accuracy != 190 || s.Final != 26 || s.Awards != 3 {
		t.Fatalf("%+v", s)
	}
	if kda(s.K, s.D, s.A) != "9.93" || s.wr() != 75 {
		t.Fatal("ratio")
	}
}
func TestSave(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a", "matches.json")
	s := testState()
	if e := save(p, s); e != nil {
		t.Fatal(e)
	}
	s.Games = s.Games[:3]
	if e := save(p, s); e != nil {
		t.Fatal(e)
	}
	got, e := load(p)
	if e != nil || len(got.Games) != 3 {
		t.Fatal(got, e)
	}
	c := filepath.Join(filepath.Dir(p), "out.csv")
	if e = exportCSV(c, got.Games); e != nil {
		t.Fatal(e)
	}
	f, e := os.Open(c)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	r, e := csv.NewReader(f).ReadAll()
	if e != nil || len(r) != 4 || r[1][1] != "Loss" {
		t.Fatal(r, e)
	}
}
func TestValidation(t *testing.T) {
	g := testState().Games[0]
	g.Accuracy = 101
	if g.validate() == nil {
		t.Fatal("invalid accuracy accepted")
	}
	g = testState().Games[0]
	g.Final = 99
	if g.validate() == nil {
		t.Fatal("invalid final hits accepted")
	}
}
