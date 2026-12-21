package main

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// All analyses use logging order (old matches have no exact timestamps).
func heroes(s string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		v = strings.TrimSpace(v)
		k := strings.ToLower(v)
		if k == "" || k == "unknown" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, v)
	}
	return out
}
func heroRows(gs []Match, allies bool) []string {
	type group struct {
		name string
		n, w int
	}
	groups := map[string]group{}
	for _, g := range gs {
		s := g.Enemies
		if allies {
			s = g.Allies
		}
		for _, h := range heroes(s) {
			k := strings.ToLower(h)
			v := groups[k]
			if v.n == 0 {
				v.name = h
			}
			v.n++
			if g.Win {
				v.w++
			}
			groups[k] = v
		}
	}
	var keys []string
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := groups[keys[i]], groups[keys[j]]
		if a.n == b.n {
			return keys[i] < keys[j]
		}
		return a.n > b.n
	})
	var out []string
	for _, k := range keys {
		v := groups[k]
		hint := ""
		if v.n < 5 {
			hint = " (small sample)"
		}
		out = append(out, fmt.Sprintf("%s: %dW-%dL | %.0f%% win | n=%d%s", v.name, v.w, v.n-v.w, 100*div(v.w, v.n), v.n, hint))
	}
	return out
}
func timedMetrics(g Match) [5]float64 {
	f := 10 / g.Minutes
	return [5]float64{-float64(g.D) * f, float64(g.Final) * f, float64(g.Damage) * f, float64(g.Healing) * f, float64(g.Accuracy)}
}

// Equal-weight empirical percentiles; ties receive mid-rank. Win/loss never enters score.
func performance(g Match, prior []Match) (float64, int, bool) {
	if g.Minutes <= 0 {
		return 0, 0, false
	}
	m := timedMetrics(g)
	var sums [5]float64
	n := 0
	for _, p := range lastGames(prior, 50) {
		if p.Minutes <= 0 {
			continue
		}
		n++
		v := timedMetrics(p)
		for i := range v {
			if m[i] > v[i]+1e-8 {
				sums[i]++
			} else if math.Abs(m[i]-v[i]) <= 1e-8 {
				sums[i] += .5
			}
		}
	}
	if n < 8 {
		return 0, n, false
	}
	total := 0.
	for _, x := range sums {
		total += x
	}
	return 100 * total / (5 * float64(n)), n, true
}
func rankDistance(rank string, points int) (int, bool) {
	if points < 0 || points > 99 {
		return 0, false
	}
	var divisions []string
	for _, r := range ranks {
		if r != "Gold (division unknown)" {
			divisions = append(divisions, r)
		}
	}
	for i, r := range divisions {
		if r == rank {
			if i >= len(divisions)-2 {
				return 0, true
			}
			return (len(divisions)-2-i)*100 - points, true
		}
	}
	return 0, false
}
func projection(s State) []string {
	out := []string{pointSummary(s.Games)}
	gs := lastGames(s.Games, 20)
	n, total := 0, 0
	for _, g := range gs {
		if g.Points != "" {
			p, e := strconv.Atoi(g.Points)
			if e == nil {
				n++
				total += p
			}
		}
	}
	if n < 5 {
		return append(out, fmt.Sprintf("Need 5 recent point changes for a projection (%d recorded).", n))
	}
	avg := float64(total) / float64(n)
	out = append(out, fmt.Sprintf("Recent climb: %+.1f points/game (%d of %d logged).", avg, n, len(gs)))
	p, e := strconv.Atoi(s.RankProgress)
	if e != nil {
		return append(out, "Set current division points (0-99) to estimate games to Eternity.")
	}
	d, ok := rankDistance(s.Rank, p)
	if !ok {
		return append(out, "Select an exact rank division for projection.")
	}
	if d == 0 {
		return append(out, "Eternity reached (or higher).")
	}
	out = append(out, fmt.Sprintf("Approx. %d points remaining (assumes 100 points/division).", d))
	if avg <= 0 {
		return append(out, "No positive climb rate; no finite games estimate.")
	}
	return append(out, fmt.Sprintf("At recent pace: about %.0f games; not a prediction.", math.Ceil(float64(d)/avg)))
}
func session(gs []Match) []Match {
	if len(gs) == 0 {
		return nil
	}
	i := len(gs) - 1
	for i > 0 {
		a, b := gs[i-1], gs[i]
		ta, ea := time.Parse(time.RFC3339, a.LoggedAt)
		tb, eb := time.Parse(time.RFC3339, b.LoggedAt)
		if a.Date != b.Date {
			break
		}
		if ea == nil && eb == nil && (tb.Sub(ta) > time.Hour || tb.Before(ta)) {
			break
		}
		i--
	}
	return gs[i:]
}
func sessionRows(gs []Match) []string {
	ss := session(gs)
	if len(ss) == 0 {
		return []string{"No matches logged."}
	}
	s := stats(ss)
	out := []string{fmt.Sprintf("Latest logged session: %dW-%dL | %.0f%% win | %.1f%% accuracy", s.W, s.N-s.W, s.wr(), div(s.Accuracy, s.N))}
	if len(ss) >= 6 {
		a, b := stats(ss[:len(ss)-3]), stats(lastGames(ss, 3))
		acc := div(b.Accuracy, b.N) - div(a.Accuracy, a.N)
		out = append(out, fmt.Sprintf("Last 3 accuracy vs earlier session: %+.1f pp.", acc))
		if acc <= -5 {
			out = append(out, "Accuracy declined 5+ points; consider a short break.")
		}
		ad, bd := 0., 0.
		if a.Timed >= 3 && b.Timed == 3 {
			ad = 10 * float64(a.TimedDeaths) / a.Minutes
			bd = 10 * float64(b.TimedDeaths) / b.Minutes
			out = append(out, fmt.Sprintf("Deaths/10 min: %.1f -> %.1f", ad, bd))
			if bd >= ad+1 {
				out = append(out, "Deaths increased; review escape timing.")
			}
		}
	}
	streak := 0
	for i := len(ss) - 1; i >= 0 && !ss[i].Win; i-- {
		streak++
	}
	if streak >= 3 {
		out = append(out, fmt.Sprintf("%d consecutive session losses; review or take a break.", streak))
	}
	return out
}
func goalRows(gs []Match) []string {
	r := lastGames(gs, 10)
	if len(r) < 5 {
		return []string{"Log at least 5 matches to personalise goals.", "Record duration for survival and damage-rate targets."}
	}
	s := stats(r)
	out := []string{fmt.Sprintf("Next 5: aim for average accuracy >= %.0f%% (recent %.1f%%).", math.Min(100, math.Ceil(div(s.Accuracy, s.N)+2)), div(s.Accuracy, s.N))}
	if s.Timed >= 3 {
		d := 10 * float64(s.TimedDeaths) / s.Minutes
		out = append(out, fmt.Sprintf("Next 5: aim for deaths/10 min <= %.1f (recent %.1f).", math.Max(0, d*.9), d))
	}
	out = append(out, "Next 5: review one first death; plan an escape before each engagement.", "These targets refresh after each saved match; not a fixed challenge.")
	return out
}
func insightRows(s State) []string {
	gs := s.Games
	var rows []string
	section := func(title string, v []string) {
		rows = append(rows, "", title)
		if len(v) == 0 {
			v = []string{"No tagged matches yet."}
		}
		rows = append(rows, v...)
	}
	p := []string{"Record duration and at least 8 prior timed matches for a rating."}
	if len(gs) > 0 {
		if score, n, ok := performance(gs[len(gs)-1], gs[:len(gs)-1]); ok {
			p = []string{fmt.Sprintf("Last match: %.0f/100 vs %d prior timed games (50 = typical).", score, n), "Equal weights: survival, final hits, damage, healing per 10 min and accuracy.", "Relative to your own history across ranks; not a skill or win probability rating."}
		}
	}
	section("PERSONAL PERFORMANCE", p)
	section("ROAD TO ETERNITY", projection(s))
	section("RANK POINT HISTORY (latest 10 recorded matches)", pointRows(gs))
	section("NEXT FIVE MATCHES", goalRows(gs))
	section("SESSION (same date; 60-min logging gap when known)", sessionRows(gs))
	section("ALLIED HEROES", heroRows(gs, true))
	section("ENEMY HEROES", heroRows(gs, false))
	return rows
}
func pointRows(gs []Match) []string {
	var out []string
	total := 0
	for _, g := range gs {
		if g.Points == "" {
			continue
		}
		v, e := strconv.Atoi(g.Points)
		if e != nil {
			continue
		}
		total += v
		out = append(out, fmt.Sprintf("%s | %s | %+d | recorded cumulative %+d", g.Date, g.Rank, v, total))
	}
	if len(out) > 10 {
		out = out[len(out)-10:]
	}
	return out
}

// Only advance a known points balance when rank and arithmetic remain consistent.
func advanceProgress(s State, g Match) string {
	if s.Rank != g.Rank {
		return ""
	}
	p, e := strconv.Atoi(s.RankProgress)
	d, f := strconv.Atoi(g.Points)
	if e != nil || f != nil || p < 0 || p > 99 || p+d < 0 || p+d > 99 {
		return ""
	}
	return strconv.Itoa(p + d)
}
