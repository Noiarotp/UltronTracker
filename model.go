package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Match struct {
	RemoteID       string  `json:"remote_id,omitempty"`
	RemoteUID      string  `json:"remote_uid,omitempty"`
	BlockedUnknown bool    `json:"blocked_unknown,omitempty"`
	Date           string  `json:"date"`
	Win            bool    `json:"win"`
	K              int     `json:"eliminations"`
	D              int     `json:"deaths"`
	A              int     `json:"assists"`
	Final          int     `json:"final_hits"`
	Damage         int     `json:"damage"`
	Healing        int     `json:"healing"`
	Blocked        int     `json:"blocked"`
	Accuracy       int     `json:"accuracy"`
	Minutes        float64 `json:"minutes,omitempty"`
	Rank           string  `json:"rank"`
	Award          string  `json:"award"`
	Notes          string  `json:"notes,omitempty"`
	Map            string  `json:"map,omitempty"`
	Teamup         string  `json:"teamup,omitempty"`
	Composition    string  `json:"composition,omitempty"`
	Replay         string  `json:"replay,omitempty"`
	Points         string  `json:"points,omitempty"`
	ImportSource   string  `json:"import_source,omitempty"`
	ImageHash      string  `json:"image_hash,omitempty"`
	Allies         string  `json:"allies,omitempty"`
	Enemies        string  `json:"enemies,omitempty"`
	LoggedAt       string  `json:"logged_at,omitempty"`
	ReviewFocus    string  `json:"review_focus,omitempty"`
	ReviewAction   string  `json:"review_action,omitempty"`
}
type State struct {
	SyncSkipped []string `json:"sync_skipped,omitempty"`
	SyncRefresh bool `json:"sync_refresh,omitempty"`
	SyncLastRefresh string `json:"sync_last_refresh,omitempty"`
	SyncLastAttempt string        `json:"sync_last_attempt,omitempty"`
	SyncCursor      string        `json:"sync_cursor,omitempty"`
	SyncUID         string        `json:"sync_uid,omitempty"`
	SyncAuto        bool          `json:"sync_auto,omitempty"`
	SyncSeen        []string      `json:"sync_seen,omitempty"`
	Version         int           `json:"version"`
	Rank            string        `json:"rank"`
	Games           []Match       `json:"matches"`
	Player          string        `json:"player,omitempty"`
	WatchFolder     string        `json:"watch_folder,omitempty"`
	RankProgress    string        `json:"rank_progress,omitempty"`
	Challenge       *Challenge    `json:"challenge,omitempty"`
	Benchmark       *BenchmarkSet `json:"benchmark,omitempty"`
}

var ranks = []string{"Bronze III", "Bronze II", "Bronze I", "Silver III", "Silver II", "Silver I", "Gold (division unknown)", "Gold III", "Gold II", "Gold I", "Platinum III", "Platinum II", "Platinum I", "Diamond III", "Diamond II", "Diamond I", "Grandmaster III", "Grandmaster II", "Grandmaster I", "Celestial III", "Celestial II", "Celestial I", "Eternity", "One Above All"}

func initial() State { return State{Version: 1, Rank: ranks[0], Games: []Match{}} }
func dataPath() (string, error) {
	p, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(p, "UltronTracker", "matches.json"), nil
}
func save(path string, s State) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "matches-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err = f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
func load(path string) (State, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return State{}, e
	}
	var s State
	if e = json.Unmarshal(b, &s); e != nil {
		return State{}, e
	}
	if s.Version != 1 {
		return State{}, fmt.Errorf("unsupported data version")
	}
	if !contains(ranks, s.Rank) {
		return State{}, fmt.Errorf("invalid rank")
	}
	for _, m := range s.Games {
		if e = m.validate(); e != nil {
			return State{}, e
		}
	}
	return s, nil
}
func contains(a []string, s string) bool {
	for _, v := range a {
		if v == s {
			return true
		}
	}
	return false
}
func (m Match) validate() error {
	if _, e := time.Parse("2006-01-02", m.Date); e != nil {
		return fmt.Errorf("Date must be YYYY-MM-DD")
	}
	for _, v := range []int{m.K, m.D, m.A, m.Final, m.Damage, m.Healing, m.Blocked, m.Accuracy} {
		if v < 0 || v > 100000000 {
			return fmt.Errorf("Statistics must be non-negative and within range")
		}
	}
	if m.Accuracy > 100 {
		return fmt.Errorf("Accuracy must be between 0 and 100")
	}
	if m.Final > m.K {
		return fmt.Errorf("Final hits cannot exceed eliminations")
	}
	if m.Minutes < 0 || m.Minutes > 300 || m.Minutes != m.Minutes {
		return fmt.Errorf("Duration must be 0–300 minutes")
	}
	if m.Points != "" {
		n, e := strconv.Atoi(m.Points)
		if e != nil || n < -1000 || n > 1000 {
			return fmt.Errorf("Rank point change must be a signed whole number (-1000 to 1000)")
		}
	}
	if !contains(ranks, m.Rank) {
		return fmt.Errorf("Choose a rank")
	}
	if !contains([]string{"None", "MVP", "SVP"}, m.Award) {
		return fmt.Errorf("Choose an award")
	}
	return nil
}

type Stats struct {
	N, W, K, D, A, Final, Damage, Healing, Blocked, Accuracy, Awards, Timed int
	BlockedKnown                                                            int
	Minutes                                                                 float64
	TimedDamage, TimedHealing, TimedDeaths                                  int
}

func stats(gs []Match) Stats {
	s := Stats{N: len(gs)}
	for _, g := range gs {
		if g.Win {
			s.W++
		}
		if g.Award != "None" {
			s.Awards++
		}
		s.K += g.K
		s.D += g.D
		s.A += g.A
		s.Final += g.Final
		s.Damage += g.Damage
		s.Healing += g.Healing
		if !g.BlockedUnknown {
			s.Blocked += g.Blocked
			s.BlockedKnown++
		}
		s.Accuracy += g.Accuracy
		if g.Minutes > 0 {
			s.Timed++
			s.Minutes += g.Minutes
			s.TimedDamage += g.Damage
			s.TimedHealing += g.Healing
			s.TimedDeaths += g.D
		}
	}
	return s
}
func div(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}
func kda(k, d, a int) string {
	if d == 0 {
		if k+a == 0 {
			return "—"
		}
		return "Perfect"
	}
	return fmt.Sprintf("%.2f", float64(k+a)/float64(d))
}
func (s Stats) wr() float64 { return 100 * div(s.W, s.N) }
func num(n int) string {
	v := strconv.Itoa(n)
	for i := len(v) - 3; i > 0; i -= 3 {
		v = v[:i] + "," + v[i:]
	}
	return v
}
func exportCSV(path string, gs []Match) error {
	f, e := os.Create(path)
	if e != nil {
		return e
	}
	w := csv.NewWriter(f)
	e = w.Write([]string{"Date", "Result", "Rank", "Eliminations", "Deaths", "Assists", "Final hits", "Damage", "Healing", "Blocked", "Accuracy %", "Minutes", "Award", "Notes", "Map", "Team-up", "Composition", "Replay", "Rank points change", "Screenshot", "Allies", "Enemies", "Logged at", "Review focus", "Review action", "Remote match ID", "Remote player UID"})
	if e == nil {
		for _, g := range gs {
			r := "Loss"
			if g.Win {
				r = "Win"
			}
			notes := g.Notes
			if strings.HasPrefix(notes, "=") || strings.HasPrefix(notes, "+") || strings.HasPrefix(notes, "-") || strings.HasPrefix(notes, "@") || strings.HasPrefix(notes, "\t") || strings.HasPrefix(notes, "\r") {
				notes = "'" + notes
			}
			e = w.Write([]string{g.Date, r, g.Rank, strconv.Itoa(g.K), strconv.Itoa(g.D), strconv.Itoa(g.A), strconv.Itoa(g.Final), strconv.Itoa(g.Damage), strconv.Itoa(g.Healing), blockedCSV(g), strconv.Itoa(g.Accuracy), fmt.Sprint(g.Minutes), g.Award, notes, safeCSV(g.Map), safeCSV(g.Teamup), safeCSV(g.Composition), safeCSV(g.Replay), g.Points, safeCSV(g.ImportSource), safeCSV(g.Allies), safeCSV(g.Enemies), g.LoggedAt, safeCSV(g.ReviewFocus), safeCSV(g.ReviewAction), safeCSV(g.RemoteID), safeCSV(g.RemoteUID)})
			if e != nil {
				break
			}
		}
	}
	w.Flush()
	if e == nil {
		e = w.Error()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	return e
}

func safeCSV(s string) string {
	if strings.ContainsAny(s[:min(len(s), 1)], "=+-@\t\r") {
		return "'" + s
	}
	return s
}

func blockedCSV(g Match) string {
	if g.BlockedUnknown {
		return ""
	}
	return strconv.Itoa(g.Blocked)
}
