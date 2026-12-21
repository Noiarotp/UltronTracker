package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func trainingState() State {
	s := initial()
	s.Rank = "Gold III"
	for i := 0; i < 6; i++ {
		s.Games = append(s.Games, Match{Date: "2026-12-01", Rank: s.Rank, Award: "None", Minutes: 10, D: 5, K: 10, Final: 4, Healing: 10000, Accuracy: 50, Win: i < 3})
	}
	return s
}
func TestChallengeFixed(t *testing.T) {
	s := trainingState()
	c, e := startChallenge(s, "Survival")
	if e != nil || c.Target != 4.5 || c.N != 6 {
		t.Fatal(c, e)
	}
	s.Challenge = c
	for i := 0; i < 5; i++ {
		g := s.Games[0]
		g.D = 4
		s.Games = append(s.Games, g)
	}
	if !strings.Contains(strings.Join(challengeRows(s), " "), "Target met") {
		t.Fatal(challengeRows(s))
	}
	s.Games[0].ReviewAction = "review"
	if !strings.Contains(strings.Join(challengeRows(s), " "), "Target met") {
		t.Fatal("review invalidated block")
	}
	s.Games[0].D++
	if !strings.Contains(strings.Join(challengeRows(s), " "), "invalidated") {
		t.Fatal("baseline edit not detected")
	}
}
func TestChallengeMissingAndRank(t *testing.T) {
	s := trainingState()
	c, _ := startChallenge(s, "Finishing")
	s.Challenge = c
	for i := 0; i < 5; i++ {
		g := s.Games[0]
		g.Final = 5
		s.Games = append(s.Games, g)
	}
	s.Games[6].Minutes = 0
	s.Games[7].Rank = "Gold II"
	r := strings.Join(challengeRows(s), " ")
	if !strings.Contains(r, "Incomplete") || !strings.Contains(r, "Rank changed") {
		t.Fatal(r)
	}
	s.Games[6].Minutes = 10
	if !strings.Contains(strings.Join(challengeRows(s), " "), "Target met") {
		t.Fatal(challengeRows(s))
	}
	s.Games = append(s.Games, Match{})
	if !strings.Contains(strings.Join(challengeRows(s), " "), "5/5") {
		t.Fatal(challengeRows(s))
	}
}
func TestTrainingPersistence(t *testing.T) {
	s := trainingState()
	s.Challenge, _ = startChallenge(s, "Aim")
	s.Games[0].ReviewFocus = "Drone coverage"
	s.Games[0].ReviewAction = "Keep allies in coverage"
	p := filepath.Join(t.TempDir(), "matches.json")
	if e := save(p, s); e != nil {
		t.Fatal(e)
	}
	v, e := load(p)
	if e != nil || v.Challenge == nil || v.Challenge.Target != 52 || v.Games[0].ReviewAction != s.Games[0].ReviewAction {
		t.Fatal(v, e)
	}
	if !strings.Contains(strings.Join(reviewPatterns(v.Games), " "), "Drone coverage: 1") {
		t.Fatal(reviewPatterns(v.Games))
	}
}
func TestTrainingBaseline(t *testing.T) {
	s := trainingState()
	s.Games[0].Rank = "Silver I"
	s.Games[1].Minutes = 0
	if _, e := startChallenge(s, "Survival"); e == nil {
		t.Fatal("invalid baseline")
	}
	if c, e := startChallenge(s, "Aim"); e != nil || c.N != 5 {
		t.Fatal(c, e)
	}
	s = trainingState()
	for i := 3; i < 6; i++ {
		s.Games[i].D = 10
	}
	if f := recommendedFocus(s); f != "Survival" {
		t.Fatal(f)
	}
	if f := recommendedFocus(State{}); f != "" {
		t.Fatal(f)
	}
	if r := strings.Join(matchReview(s.Games, 5), " "); !strings.Contains(r, "prior mean") {
		t.Fatal(r)
	}
}
