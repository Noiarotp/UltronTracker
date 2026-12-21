package main

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

type Word struct {
	Text       string
	X, Y, W, H float64
}

func (w Word) cx() float64 { return w.X + w.W/2 }
func (w Word) cy() float64 { return w.Y + w.H/2 }
func norm(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

var numberPattern = regexp.MustCompile(`^[0-9][0-9,.]*%?$`)

func readNumber(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if !numberPattern.MatchString(s) {
		return 0, false
	}
	n, e := strconv.Atoi(strings.NewReplacer(",", "", ".", "", "%", "").Replace(s))
	return n, e == nil
}

// Geometry is derived from scoreboard headers, not the display resolution.
func parseScoreboard(words []Word, player string, base Match) (Match, error) {
	// Gather the named column headers and fit their centres to a linear grid.
	var final, hits Word
	haveFinal, haveHits := false, false
	headers := map[int]Word{}
	for _, w := range words {
		switch norm(w.Text) {
		case "accuracy":
			headers[4] = w
		case "healing":
			headers[3] = w
		case "damage":
			if old, ok := headers[1]; !ok || w.X < old.X {
				headers[1] = w
			}
		case "final":
			final = w
			haveFinal = true
		case "hits":
			hits = w
			haveHits = true
		case "finalhits":
			final = w
			hits = w
			haveFinal = true
			haveHits = true
		}
	}
	if haveFinal && haveHits && math.Abs(hits.cy()-final.cy()) <= math.Max(hits.H, final.H)*1.5 {
		headers[0] = Word{X: final.X, Y: final.Y, W: hits.X + hits.W - final.X, H: final.H}
	}
	var head Word
	hasHead := false
	for _, i := range []int{4, 0, 3, 1} {
		if w, ok := headers[i]; ok {
			head = w
			hasHead = true
			break
		}
	}
	if !hasHead {
		return base, fmt.Errorf("Scoreboard headers not found. Use a full English scoreboard screenshot")
	}
	var n, sx, sy, sxx, sxy float64
	for i, w := range headers {
		if math.Abs(w.cy()-head.cy()) > math.Max(w.H, head.H)*1.5 {
			continue
		}
		x := float64(i)
		y := w.cx()
		n++
		sx += x
		sy += y
		sxx += x * x
		sxy += x * y
	}
	if n < 2 || n*sxx-sx*sx == 0 {
		return base, fmt.Errorf("Could not identify enough scoreboard columns. Keep the column headers visible")
	}
	step := (n*sxy - sx*sy) / (n*sxx - sx*sx)
	start := (sy - step*sx) / n
	if step < 12 {
		return base, fmt.Errorf("Unrecognised scoreboard column layout")
	}
	// Find the exact username, including names split into several OCR words.
	target := norm(player)
	if target == "" {
		return base, fmt.Errorf("Player name is empty")
	}
	var match Word
	found := false
	for _, w := range words {
		if w.cy() <= head.cy() || w.cx() > start-3.6*step {
			continue
		}
		candidate := norm(w.Text)
		if candidate == target {
			match = w
			found = true
			break
		}
		if !strings.HasPrefix(target, candidate) || candidate == "" {
			continue
		}
		last := w.X + w.W
		for j := 0; j < 5; j++ {
			var best Word
			ok := false
			for _, v := range words {
				if v.X >= last-1 && v.X-last < step*.35 && v.X > w.X && math.Abs(v.cy()-w.cy()) < math.Max(w.H, v.H)*.65 && (!ok || v.X < best.X) {
					best = v
					ok = true
				}
			}
			if !ok {
				break
			}
			candidate += norm(best.Text)
			last = best.X + best.W
			if candidate == target {
				match = w
				found = true
				break
			}
			if !strings.HasPrefix(target, candidate) {
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		return base, fmt.Errorf("Could not find player %q. Check the name and screenshot", player)
	}
	positions := []float64{-3.17, -2.74, -2.31, 0, 1, 2, 3, 4}
	values := make([]int, 8)
	missing := []string{}
	names := []string{"eliminations", "deaths", "assists", "final hits", "damage", "damage blocked", "healing", "accuracy"}
	for i, p := range positions {
		cx := start + p*step
		best := step * .215
		ok := false
		if i >= 3 {
			best = step * .34
		}
		for _, w := range words {
			if math.Abs(w.cy()-match.cy()) > math.Max(w.H, match.H)*.72 {
				continue
			}
			d := math.Abs(w.cx() - cx)
			if n, good := readNumber(w.Text); good && d < best {
				best = d
				values[i] = n
				ok = true
			}
		}
		if !ok {
			values[i] = -1
			missing = append(missing, names[i])
		}
	}
	base.K, base.D, base.A, base.Final, base.Damage, base.Blocked, base.Healing, base.Accuracy = values[0], values[1], values[2], values[3], values[4], values[5], values[6], values[7]
	for _, w := range words {
		if w.cx() < start-6*step && math.Abs(w.cy()-match.cy()) < math.Max(w.H, match.H)*.75 {
			switch norm(w.Text) {
			case "mvp":
				base.Award = "MVP"
			case "svp":
				base.Award = "SVP"
			}
		}
	}
	if len(missing) > 0 {
		return base, &PartialOCR{Missing: missing}
	}
	if err := base.validate(); err != nil {
		return base, &PartialOCR{Missing: []string{"one or more values may be incorrect: " + err.Error()}}
	}
	return base, nil
}

// PartialOCR indicates that the player row was found but requires manual review.
type PartialOCR struct{ Missing []string }

func (e *PartialOCR) Error() string {
	return "Check these fields: " + strings.Join(e.Missing, ", ") + ". Unreadable fields are left blank."
}
