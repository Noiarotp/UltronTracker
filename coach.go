package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

func lastGames(gs []Match, n int) []Match {
	if len(gs) > n {
		return gs[len(gs)-n:]
	}
	return gs
}
func split(gs []Match) (wins, losses []Match) {
	for _, g := range gs {
		if g.Win {
			wins = append(wins, g)
		} else {
			losses = append(losses, g)
		}
	}
	return
}
func breakdown(gs []Match, field func(Match) string) []string {
	groups := map[string][]Match{}
	for _, g := range gs {
		k := strings.TrimSpace(field(g))
		if k != "" && k != "Unknown" {
			groups[k] = append(groups[k], g)
		}
	}
	keys := []string{}
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := len(groups[keys[i]]), len(groups[keys[j]])
		if a == b {
			return keys[i] < keys[j]
		}
		return a > b
	})
	out := []string{}
	for _, k := range keys {
		s := stats(groups[k])
		out = append(out, fmt.Sprintf("%s   %dW–%dL  |  %.0f%%  |  n=%d", k, s.W, s.N-s.W, s.wr(), s.N))
	}
	return out
}
func coaching(gs []Match) []string {
	w, l := split(gs)
	a, b := stats(w), stats(l)
	out := []string{}
	if a.N >= 3 && b.N >= 3 {
		diff := div(b.D, b.N) - div(a.D, a.N)
		if diff >= 1 {
			out = append(out, fmt.Sprintf("Losses average %.1f more deaths. Review first death and escape timing.", diff))
		}
		if div(a.Final, a.N) > div(b.Final, b.N)+1 {
			out = append(out, "Final hits drop in losses. Review target selection and finishing opportunities.")
		}
	} else {
		out = append(out, "Need at least 3 wins and 3 losses for basic split-based coaching.")
	}
	if len(gs) >= 6 {
		recent, earlier := stats(gs[len(gs)-3:]), stats(gs[len(gs)-6:len(gs)-3])
		if div(recent.Accuracy, recent.N)+5 < div(earlier.Accuracy, earlier.N) {
			out = append(out, "Accuracy fell 5+ points across the latest three matches. Consider a break.")
		}
	}
	streak := 0
	for i := len(gs) - 1; i >= 0 && !gs[i].Win; i-- {
		streak++
	}
	if streak >= 3 {
		out = append(out, fmt.Sprintf("%d losses in a row. Review a replay or take a short break.", streak))
	}
	if len(out) == 0 {
		out = append(out, "No strong pattern yet. Review drone placement and positioning in close losses.")
	}
	return out
}
func pointSummary(gs []Match) string {
	n, total := 0, 0
	for _, g := range gs {
		if g.Points != "" {
			if p, e := strconv.Atoi(g.Points); e == nil {
				n++
				total += p
			}
		}
	}
	if n == 0 {
		return "Rank point changes not recorded"
	}
	return fmt.Sprintf("%+d rank points across %d recorded games", total, n)
}
