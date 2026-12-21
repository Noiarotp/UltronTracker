package main

import (
	"fmt"
	"math"
	"testing"
)

func fixture(start, step, y float64, m Match) []Word {
	w := func(s string, x, y float64) Word { return Word{Text: s, X: x - 10, Y: y - 5, W: 20, H: 10} }
	ws := []Word{w("Final", start-12, 100), w("Hits", start+12, 100), w("Damage", start+step, 100), w("Healing", start+3*step, 100), w("Accuracy", start+4*step, 100), w("Test", start-5*step, y), w("Player", start-5*step+25, y)}
	if m.Award != "None" {
		ws = append(ws, w(m.Award, start-8*step, y))
	}
	for i, p := range []float64{-3.17, -2.74, -2.31, 0, 1, 2, 3, 4} {
		v := []int{m.K, m.D, m.A, m.Final, m.Damage, m.Blocked, m.Healing, m.Accuracy}[i]
		s := num(v)
		if i == 7 {
			s = fmt.Sprintf("%d%%", v)
		}
		ws = append(ws, w(s, start+p*step, y))
		ws = append(ws, w("999", start+p*step, y+32))
	}
	return ws
}
func TestScoreboardLayouts(t *testing.T) {
	for i, m := range testState().Games {
		start, step := 972.+float64(i)*50, 107.+float64(i)*8
		g, e := parseScoreboard(fixture(start, step, 317, m), "Test Player", Match{Date: m.Date, Rank: m.Rank, Award: "None"})
		if e != nil || g.K != m.K || g.D != m.D || g.A != m.A || g.Healing != m.Healing || g.Damage != m.Damage || g.Final != m.Final || g.Accuracy != m.Accuracy || g.Blocked != m.Blocked || g.Award != m.Award {
			t.Fatalf("%+v %v", g, e)
		}
	}
}
func TestPartial(t *testing.T) {
	m := testState().Games[2]
	ws := fixture(972, 107, 317, m)
	out := []Word{}
	for _, w := range ws {
		if !(w.Text == "3" && math.Abs(w.cy()-317) < 1) {
			out = append(out, w)
		}
	}
	g, e := parseScoreboard(out, "Test Player", Match{Date: m.Date, Rank: m.Rank, Award: "None"})
	if _, ok := e.(*PartialOCR); !ok || g.D != -1 || g.K != 30 || g.Healing != 20000 {
		t.Fatal(g, e)
	}
}
func TestCoach(t *testing.T) {
	gs := testState().Games
	gs[0].Teamup = "Iron Man"
	gs[1].Teamup = "Iron Man"
	gs[2].Teamup = "Peni Parker"
	gs[0].Points = "-20"
	gs[1].Points = "30"
	b := breakdown(gs, func(g Match) string { return g.Teamup })
	if len(b) != 2 || pointSummary(gs) != "+10 rank points across 2 recorded games" {
		t.Fatal(b, pointSummary(gs))
	}
	if len(coaching(gs)) == 0 {
		t.Fatal("empty coaching")
	}
}
