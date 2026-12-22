//go:build windows

package main

import (
	"fmt"
	"strings"
)

const (
	idTraining       = 126
	idChallengeStart = 127
	idChallengeClear = 128
	idReviewSave     = 129
	idReviewSelect   = 227
	idTrainingFocus  = 228
	idReviewFocus    = 229
	idReviewAction   = 230
	idTrainingRows   = 231
)

var reviewIndex = -1

func reviewChoices() []string {
	var out []string
	for i := len(state.Games) - 1; i >= 0 && i >= len(state.Games)-30; i-- {
		g := state.Games[i]
		out = append(out, fmt.Sprintf("%d | %s | %s | %s", i+1, g.Date, g.Rank, map[bool]string{true: "Win", false: "Loss"}[g.Win]))
	}
	return out
}
func trainingControls() {
	focus := trainingFocus[0]
	if f := recommendedFocus(state); f != "" {
		focus = f
	}
	if state.Challenge != nil && contains(trainingFocus, state.Challenge.Focus) {
		focus = state.Challenge.Focus
	}
	combo(idTrainingFocus, trainingFocus, focus)
	button(idChallengeStart, "Start 5-match block")
	button(idChallengeClear, "Clear block")
	choices := reviewChoices()
	if reviewIndex < 0 || reviewIndex >= len(state.Games) || reviewIndex < len(state.Games)-30 {
		reviewIndex = len(state.Games) - 1
	}
	current := ""
	g := Match{}
	if reviewIndex >= 0 {
		g = state.Games[reviewIndex]
		current = choices[len(state.Games)-1-reviewIndex]
	}
	combo(idReviewSelect, choices, current)
	rf := g.ReviewFocus
	if !contains(reviewFocus, rf) {
		rf = reviewFocus[0]
	}
	combo(idReviewFocus, reviewFocus, rf)
	edit(idReviewAction, g.ReviewAction, false)
	button(idReviewSave, "Save review")
	control(idTrainingRows, "LISTBOX", "", wsBorder|wsVScroll|0x100|0x10|0x40)
	rows := append([]string{"FIXED TRAINING CHALLENGE"}, challengeRows(state)...)
	if f := recommendedFocus(state); f != "" {
		rows = append(rows, "Suggested focus: "+f+" (same-rank win/loss association, not cause).")
	} else {
		rows = append(rows, "No clear win/loss pattern yet; choose a focus manually.")
	}
	rows = append(rows, "", "PRACTICE DRILL")
	rows = append(rows, drill(focus)...)
	rows = append(rows, "", "MATCH REVIEW (same logged rank, up to 15 prior games)")
	rows = append(rows, matchReview(state.Games, reviewIndex)...)
	rows = append(rows, "", "REVIEW PATTERNS (last 30)")
	rows = append(rows, reviewPatterns(state.Games)...)
	rows = append(rows, "", "Scoreboards cannot measure drone uptime, positioning or ultimate quality directly.")
	for _, r := range rows {
		send.Call(controls[idTrainingRows], lbAdd, 0, ptr(u(r)))
	}
}
func trainingLayout() {
	place(idTrainingFocus, 24, 179, 220, 200)
	place(idChallengeStart, 254, 179, 170, 29)
	place(idChallengeClear, 434, 179, 115, 29)
	place(idReviewSelect, 24, 246, 360, 240)
	place(idReviewFocus, 394, 246, 260, 240)
	place(idReviewAction, 24, 308, width-180, 29)
	place(idReviewSave, width-144, 308, 120, 29)
	place(idTrainingRows, 24, 455, width-48, height-505)
}
func trainingPaint(dc uintptr) {
	label(dc, "Ultron coaching lab", 24, 132, width-48, 28, "section", white)
	label(dc, "Choose a focus (fixed goal based on your recent same-rank matches)", 24, 157, width-48, 21, "small", muted)
	label(dc, "Select a recent match and manually tag a replay observation", 24, 222, width-48, 21, "small", muted)
	label(dc, "One action to practise next match (saved locally)", 24, 284, width-48, 21, "small", muted)
	challengeVisual(dc)
}
func trainingCommand(id, notification int) {
	switch id {
	case idChallengeStart:
		if state.Challenge != nil && !ask("Replace the current challenge?") {
			return
		}
		c, e := startChallenge(state, comboValue(idTrainingFocus, trainingFocus))
		if e != nil {
			msg(e.Error())
			return
		}
		s := state
		s.Challenge = c
		if change(s) {
			rebuild()
		}
	case idChallengeClear:
		if state.Challenge != nil && ask("Clear the current training challenge?") {
			s := state
			s.Challenge = nil
			if change(s) {
				rebuild()
			}
		}
	case idReviewSelect:
		if notification == 1 {
			choices := reviewChoices()
			v := comboValue(idReviewSelect, choices)
			for j, c := range choices {
				if c == v {
					reviewIndex = len(state.Games) - 1 - j
					break
				}
			}
			rebuild()
		}
	case idReviewSave:
		if reviewIndex < 0 || reviewIndex >= len(state.Games) {
			msg("Select a logged match first.")
			return
		}
		s := state
		s.Games = append([]Match{}, s.Games...)
		s.Games[reviewIndex].ReviewFocus = comboValue(idReviewFocus, reviewFocus)
		s.Games[reviewIndex].ReviewAction = strings.TrimSpace(value(idReviewAction))
		if change(s) {
			rebuild()
		}
	}
}
