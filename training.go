package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

const challengeLength = 5

var trainingFocus = []string{"Survival", "Finishing", "Drone coverage", "Aim"}
var reviewFocus = []string{"Not reviewed", "Positioning / escape", "Drone coverage", "Target selection", "Aim / tracking", "Ultimate timing", "Team coordination", "Other / unclear"}

type Challenge struct {
	Focus    string  `json:"focus"`
	Start    int     `json:"start"`
	Prefix   string  `json:"prefix"`
	Baseline float64 `json:"baseline"`
	Target   float64 `json:"target"`
	Rank     string  `json:"rank"`
	N        int     `json:"baseline_n"`
}

// Only data used to identify/evaluate the challenge is hashed. Review notes are not metrics.
func prefixHash(gs []Match) string {
	h := sha256.New()
	for _, g := range gs {
		g.ReviewAction = ""
		g.ReviewFocus = ""
		g.Notes = ""
		g.Replay = ""
		b, _ := json.Marshal(g)
		h.Write(b)
		h.Write([]byte{0})
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
func trainingMetric(focus string, g Match) (float64, bool) {
	if focus == "Aim" {
		return float64(g.Accuracy), true
	}
	if g.Minutes <= 0 {
		return 0, false
	}
	f := 10 / g.Minutes
	switch focus {
	case "Survival":
		return float64(g.D) * f, true
	case "Finishing":
		return float64(g.Final) * f, true
	case "Drone coverage":
		return float64(g.Healing) * f, true
	}
	return 0, false
}
func metricLabel(f string) string {
	switch f {
	case "Survival":
		return "deaths/10 min"
	case "Finishing":
		return "final hits/10 min"
	case "Drone coverage":
		return "healing/10 min (proxy)"
	case "Aim":
		return "accuracy %"
	}
	return "unknown"
}
func trainingMean(f string, gs []Match) (float64, int) {
	sum := 0.
	n := 0
	for _, g := range gs {
		if v, ok := trainingMetric(f, g); ok {
			sum += v
			n++
		}
	}
	if n == 0 {
		return 0, 0
	}
	return sum / float64(n), n
}
func rankedHistory(gs []Match, rank string, n int) []Match {
	var out []Match
	for _, g := range gs {
		if g.Rank == rank {
			out = append(out, g)
		}
	}
	return lastGames(out, n)
}
func startChallenge(s State, focus string) (*Challenge, error) {
	if !contains(trainingFocus, focus) {
		return nil, fmt.Errorf("Choose a training focus")
	}
	b, n := trainingMean(focus, rankedHistory(s.Games, s.Rank, 15))
	if n < 5 {
		return nil, fmt.Errorf("Need 5 eligible matches at current logged rank (have %d). Record duration for rate goals.", n)
	}
	target := b * 1.1
	switch focus {
	case "Survival":
		target = b * .9
	case "Aim":
		target = math.Min(100, b+2)
	}
	return &Challenge{Focus: focus, Start: len(s.Games), Prefix: prefixHash(s.Games), Baseline: b, Target: target, Rank: s.Rank, N: n}, nil
}
func challengeRows(s State) []string {
	c := s.Challenge
	if c == nil {
		return []string{"No active challenge. Choose a focus and start a fixed five-match block."}
	}
	if c.Start < 0 || c.Start > len(s.Games) || !contains(trainingFocus, c.Focus) || c.Prefix != prefixHash(s.Games[:c.Start]) {
		return []string{"Challenge invalidated by edited/deleted baseline matches. Start a new block."}
	}
	gs := s.Games[c.Start:]
	if len(gs) > challengeLength {
		gs = gs[:challengeLength]
	}
	v, n := trainingMean(c.Focus, gs)
	op := ">="
	if c.Focus == "Survival" {
		op = "<="
	}
	out := []string{fmt.Sprintf("%s | %d/5 logged games | baseline %.1f (%d games at %s)", c.Focus, len(gs), c.Baseline, c.N, c.Rank), fmt.Sprintf("Target %s %.1f %s", op, c.Target, metricLabel(c.Focus))}
	if n > 0 {
		out = append(out, fmt.Sprintf("Current block %.1f | eligible %d/%d | %d wins", v, n, len(gs), stats(gs).W))
	}
	if len(gs) == challengeLength {
		if n != challengeLength {
			out = append(out, "Incomplete: missing duration. Edit the relevant matches to evaluate.")
		} else {
			met := v >= c.Target
			if c.Focus == "Survival" {
				met = v <= c.Target
			}
			result := "Not met"
			if met {
				result = "Target met"
			}
			out = append(out, result+". Compare context and replay notes; not evidence of causation.")
		}
	} else {
		out = append(out, "In progress. Target stays fixed until you start a new block.")
	}
	for _, g := range gs {
		if g.Rank != c.Rank {
			out = append(out, "Rank changed within block; difficulty may differ.")
			break
		}
	}
	return out
}
func drill(f string) []string {
	switch f {
	case "Survival":
		return []string{"Before firing, identify cover and an escape route.", "After each death, review whether you could have disengaged earlier."}
	case "Finishing":
		return []string{"Prioritise a vulnerable enemy already under team pressure.", "Review missed finishing windows without abandoning healing responsibilities."}
	case "Drone coverage":
		return []string{"Check which allies are taking sustained damage and whether they remain in drone coverage.", "Reassess drone targets as fights move; raw healing is not proof of good placement."}
	case "Aim":
		return []string{"Track a target smoothly and choose shots you can land.", "Review aim misses separately from purposeful pressure; avoid farming accuracy."}
	}
	return nil
}
func matchReview(gs []Match, i int) []string {
	if i < 0 || i >= len(gs) {
		return []string{"Log a match to review."}
	}
	g := gs[i]
	prior := rankedHistory(gs[:i], g.Rank, 15)
	out := []string{fmt.Sprintf("%s | %s | %s | %s", g.Date, g.Rank, map[bool]string{true: "Win", false: "Loss"}[g.Win], g.Award)}
	for _, f := range trainingFocus {
		v, ok := trainingMetric(f, g)
		b, n := trainingMean(f, prior)
		if !ok {
			out = append(out, metricLabel(f)+": duration missing")
			continue
		}
		if n < 5 {
			out = append(out, fmt.Sprintf("%s %.1f | need 5 comparable prior matches (have %d)", metricLabel(f), v, n))
			continue
		}
		out = append(out, fmt.Sprintf("%s %.1f vs %.1f prior mean (%+0.1f; n=%d)", metricLabel(f), v, b, v-b, n))
	}
	if strings.TrimSpace(g.Replay) != "" {
		out = append(out, "Replay: "+g.Replay)
	} else {
		out = append(out, "Add replay code via History if available.")
	}
	out = append(out, "Review a fight or first death; choose a cause only if supported by the replay.")
	return out
}
func reviewPatterns(gs []Match) []string {
	var out []string
	recent := lastGames(gs, 30)
	n := 0
	for _, f := range reviewFocus[1:] {
		count := 0
		for _, g := range recent {
			if g.ReviewFocus == f {
				count++
			}
		}
		n += count
		if count > 0 {
			out = append(out, fmt.Sprintf("%s: %d manually tagged", f, count))
		}
	}
	return append([]string{fmt.Sprintf("%d reviewed / %d recent logged matches (self-reported)", n, len(recent))}, out...)
}

// Highlight the largest relative weakness in losses, without inferring causation.
func recommendedFocus(s State) string {
	w, l := split(rankedHistory(s.Games, s.Rank, 30))
	best, focus := 0.0, ""
	for _, f := range trainingFocus {
		a, n := trainingMean(f, w)
		b, m := trainingMean(f, l)
		if n < 3 || m < 3 {
			continue
		}
		gap := a - b
		if f == "Survival" {
			gap = b - a
		}
		scale := math.Max(math.Max(a, b), 1)
		if f == "Aim" {
			scale = 100
		}
		if x := gap / scale; x > best && x >= .05 {
			best = x
			focus = f
		}
	}
	return focus
}
