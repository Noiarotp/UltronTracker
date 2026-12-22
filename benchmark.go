package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Source rows are player aggregates, not independent matches. No population percentile is inferred.
type BenchmarkRow struct {
	Player, Rank                                                   string
	Matches, Wins                                                  int
	DamagePerMin, HealingPerMin, DeathsPer10, Accuracy, FinalPer10 *float64
}
type BenchmarkSet struct {
	Season, Platform, AsOf, Source string
	Rows                           []BenchmarkRow
}

var benchmarkRanks = []string{"Grandmaster and above", "Celestial and above", "Eternity and above", "Grandmaster only", "Celestial only", "Eternity only"}
var benchmarkWindows = []string{"Last 20 logged matches", "Last 50 logged matches", "Last 20 at current rank tier"}

const benchmarkHeader = "player,rank,matches,wins,damage_per_min,healing_per_min,deaths_per_10,accuracy_pct,final_hits_per_10,season,platform,as_of,source"
const benchmarkSource = "https://rivalstracker.com/heroes/ultron"

// Public Season 11.5 leaderboard, retrieved 2026-12-21; high-rank rows among the 23 displayed.
// Damage/healing are reported rates. Deaths/10 estimated from rounded average deaths and hours.
func defaultBenchmark() BenchmarkSet {
	b := BenchmarkSet{Season: "11.5", Platform: "Unknown", AsOf: "2026-12-21", Source: benchmarkSource}
	for _, x := range []struct {
		n, matches, wins            int
		rank                        string
		damage, heal, deaths, hours float64
	}{
		{1, 35, 22, "Grandmaster II", 1177, 2422, 4.3, 6.2}, {2, 26, 20, "Eternity", 939, 1927, 7.5, 5.0},
		{3, 27, 17, "Grandmaster III", 893, 2421, 4.0, 5.0}, {4, 32, 23, "Celestial II", 1006, 2180, 6.5, 6.2},
		{7, 25, 17, "Grandmaster I", 991, 2136, 6.0, 4.3}, {8, 30, 17, "Celestial III", 891, 2452, 5.8, 5.6},
		{9, 31, 20, "Celestial III", 1026, 2307, 6.7, 5.9}, {10, 36, 24, "Grandmaster II", 953, 2209, 6.2, 6.3},
		{12, 61, 36, "Celestial III", 1047, 2252, 6.6, 12.0}, {13, 51, 27, "Celestial II", 965, 2288, 6.1, 9.6},
		{15, 58, 34, "Celestial II", 969, 1997, 7.9, 10.2}, {16, 37, 18, "Grandmaster I", 1021, 2192, 5.7, 6.2},
		{20, 42, 21, "Grandmaster II", 1003, 2078, 9.4, 8.0},
	} {
		b.Rows = append(b.Rows, BenchmarkRow{Player: fmt.Sprintf("Leaderboard row %d", x.n), Rank: x.rank, Matches: x.matches, Wins: x.wins, DamagePerMin: floatPtr(x.damage), HealingPerMin: floatPtr(x.heal), DeathsPer10: floatPtr(x.deaths * float64(x.matches) / (x.hours * 6))})
	}
	return b
}
func floatPtr(v float64) *float64 { return &v }
func rankTier(r string) string {
	if r == "One Above All" {
		return r
	}
	return strings.Split(r, " ")[0]
}
func highRank(r string) int {
	switch rankTier(r) {
	case "Grandmaster":
		return 1
	case "Celestial":
		return 2
	case "Eternity":
		return 3
	case "One Above All":
		return 4
	}
	return 0
}
func cohortOK(r, c string) bool {
	n := highRank(r)
	switch c {
	case benchmarkRanks[0]:
		return n >= 1
	case benchmarkRanks[1]:
		return n >= 2
	case benchmarkRanks[2]:
		return n >= 3
	case benchmarkRanks[3]:
		return n == 1
	case benchmarkRanks[4]:
		return n == 2
	case benchmarkRanks[5]:
		return n == 3
	}
	return false
}
func parseBenchmark(r io.Reader) (BenchmarkSet, error) {
	data, err := limited(r, 2*1024*1024)
	if err != nil {
		return BenchmarkSet{}, err
	}
	c := csv.NewReader(bytes.NewReader(data))
	c.FieldsPerRecord = 13
	c.TrimLeadingSpace = true
	header, e := c.Read()
	if e != nil {
		return BenchmarkSet{}, fmt.Errorf("CSV header: %w", e)
	}
	header[0] = strings.TrimPrefix(header[0], "\ufeff")
	if strings.Join(header, ",") != benchmarkHeader {
		return BenchmarkSet{}, fmt.Errorf("Use the exact benchmark CSV header in the README/template")
	}
	var b BenchmarkSet
	seen := map[string]bool{}
	for line := 2; ; line++ {
		v, e := c.Read()
		if e == io.EOF {
			break
		}
		if e != nil {
			return BenchmarkSet{}, fmt.Errorf("CSV row %d: %w", line, e)
		}
		if len(b.Rows) >= 500 {
			return BenchmarkSet{}, fmt.Errorf("Maximum 500 reference players")
		}
		for i := range v {
			v[i] = strings.TrimSpace(v[i])
		}
		bad := func(s string) (BenchmarkSet, error) { return BenchmarkSet{}, fmt.Errorf("CSV row %d: %s", line, s) }
		if v[0] == "" || len(v[0]) > 100 || strings.ContainsAny(v[0], "\r\n\x00") || seen[strings.ToLower(v[0])] {
			return bad("blank, duplicate or invalid player ID")
		}
		seen[strings.ToLower(v[0])] = true
		if !contains(ranks, v[1]) || highRank(v[1]) == 0 {
			return bad("use a Grandmaster-or-higher tracker rank")
		}
		n, e := strconv.Atoi(v[2])
		if e != nil || n < 10 || n > 100000 {
			return bad("matches must be 10–100000")
		}
		w, e := strconv.Atoi(v[3])
		if e != nil || w < 0 || w > n {
			return bad("wins must be between 0 and matches")
		}
		p := make([]*float64, 5)
		limits := []float64{100000, 100000, 100, 100, 100}
		for i := range p {
			if v[4+i] == "" {
				continue
			}
			f, e := strconv.ParseFloat(v[4+i], 64)
			if e != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f > limits[i] {
				return bad("invalid optional metric")
			}
			p[i] = floatPtr(f)
		}
		if v[9] == "" || len(v[9]) > 50 || strings.ContainsAny(v[9], "\r\n\x00") || !contains([]string{"PC", "Console", "Unknown"}, v[10]) {
			return bad("season and platform (PC/Console/Unknown) required")
		}
		if _, e := time.Parse("2006-01-02", v[11]); e != nil {
			return bad("as_of must be YYYY-MM-DD")
		}
		u, e := url.Parse(v[12])
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(v[12]) > 300 {
			return bad("source must be a public HTTPS URL")
		}
		if len(b.Rows) == 0 {
			b.Season, b.Platform, b.AsOf, b.Source = v[9], v[10], v[11], v[12]
		} else if b.Season != v[9] || b.Platform != v[10] || b.AsOf != v[11] || b.Source != v[12] {
			return bad("all rows must share season, platform, date and source")
		}
		b.Rows = append(b.Rows, BenchmarkRow{v[0], v[1], n, w, p[0], p[1], p[2], p[3], p[4]})
	}
	if len(b.Rows) == 0 {
		return BenchmarkSet{}, fmt.Errorf("CSV has no reference players")
	}
	return b, nil
}
func benchmarkGames(s State, window string) []Match {
	n := 20
	if window == benchmarkWindows[1] {
		n = 50
	}
	var out []Match
	for i := len(s.Games) - 1; i >= 0 && len(out) < n; i-- {
		g := s.Games[i]
		if window == benchmarkWindows[2] && rankTier(g.Rank) != rankTier(s.Rank) {
			continue
		}
		out = append(out, g)
	}
	return out
}
func median(v []float64) float64 {
	sort.Float64s(v)
	n := len(v)
	if n%2 == 1 {
		return v[n/2]
	}
	return (v[n/2-1] + v[n/2]) / 2
}
func benchmarkRows(s State, b BenchmarkSet, cohort, window string) []string {
	gs := benchmarkGames(s, window)
	var ref []BenchmarkRow
	total := 0
	for _, p := range b.Rows {
		if p.Matches >= 10 && p.Wins >= 0 && p.Wins <= p.Matches && cohortOK(p.Rank, cohort) {
			ref = append(ref, p)
			total += p.Matches
		}
	}
	out := []string{"REFERENCE: season " + b.Season + " | platform " + b.Platform + " | snapshot " + b.AsOf, "Source: " + b.Source, fmt.Sprintf("%s: %d reference players / %d reported games (selected leaderboard, not all players)", cohort, len(ref), total), "Reference ranks are profile ranks; historical games may be from lower ranks."}
	if len(ref) < 5 {
		out = append(out, "Small sample: fewer than 5 players; treat comparisons as individual examples.")
	}
	if b.Platform == "Unknown" {
		out = append(out, "Reference platform not confirmed; PC-only comparison is not guaranteed.")
	}
	out = append(out, fmt.Sprintf("YOUR SAMPLE: %d logged matches | %s", len(gs), window), "Duration-based metrics exclude matches without duration; dates/patches may differ.")
	if len(gs) > 0 {
		lo, hi := gs[0].Date, gs[0].Date
		for _, g := range gs {
			if g.Date < lo {
				lo = g.Date
			}
			if g.Date > hi {
				hi = g.Date
			}
		}
		out = append(out, "Your date range: "+lo+" to "+hi)
	}
	if len(gs) < 10 {
		out = append(out, "Fewer than 10 personal matches; early results can be noisy.")
	}
	type metric struct {
		name  string
		ref   func(BenchmarkRow) *float64
		own   func(Match) float64
		timed bool
	}
	metrics := []metric{
		{"Win rate (%)", func(p BenchmarkRow) *float64 { return floatPtr(100 * float64(p.Wins) / float64(p.Matches)) }, func(g Match) float64 {
			if g.Win {
				return 100
			}
			return 0
		}, false},
		{"Damage / 10m", func(p BenchmarkRow) *float64 { return p.DamagePerMin }, func(g Match) float64 { return float64(g.Damage) }, true},
		{"Healing / 10m", func(p BenchmarkRow) *float64 { return p.HealingPerMin }, func(g Match) float64 { return float64(g.Healing) }, true},
		{"Deaths / 10m (lower is better)", func(p BenchmarkRow) *float64 { return p.DeathsPer10 }, func(g Match) float64 { return float64(g.D) }, true},
		{"Accuracy (%)", func(p BenchmarkRow) *float64 { return p.Accuracy }, func(g Match) float64 { return float64(g.Accuracy) }, false},
		{"Final hits / 10m", func(p BenchmarkRow) *float64 { return p.FinalPer10 }, func(g Match) float64 { return float64(g.Final) }, true},
	}
	out = append(out, "", "METRIC | YOU | PLAYER MEDIAN | DIFFERENCE | N (your matches / reference players)")
	for _, m := range metrics {
		var vals []float64
		for _, p := range ref {
			if v := m.ref(p); v != nil && !math.IsNaN(*v) && !math.IsInf(*v, 0) && *v >= 0 {
				f := *v
				if m.name == "Damage / 10m" || m.name == "Healing / 10m" {
					f *= 10
				}
				vals = append(vals, f)
			}
		}
		sum, den := 0., 0.
		n := 0
		for _, g := range gs {
			v := m.own(g)
			if v<0 || math.IsNaN(v) || math.IsInf(v,0) { continue }
			if m.timed {
				if g.Minutes <= 0 {
					continue
				}
				den += g.Minutes
			} else {
				den++
			}
			sum += v
			n++
		}
		own, med, diff := "N/A", "N/A", "N/A"
		var a, z float64
		if den > 0 {
			a = sum / den
			if m.timed {
				a *= 10
			}
			own = fmt.Sprintf("%.1f", a)
		}
		if len(vals) > 0 {
			z = median(vals)
			med = fmt.Sprintf("%.1f", z)
		}
		if den > 0 && len(vals) > 0 {
			diff = fmt.Sprintf("%+.1f", a-z)
		}
		out = append(out, fmt.Sprintf("%s | %s | %s | %s | %d / %d", m.name, own, med, diff, n, len(vals)))
	}
	if b.Source == benchmarkSource && b.AsOf == "2026-12-21" {
		out = append(out, "Deaths/10 in bundled sample estimated from rounded deaths and play time.")
	}
	out = append(out, "Player median weights each reference player equally. It is not a rank percentile.", "Higher output alone does not imply better play; team composition and match length matter.", "", "OFFICIAL HERO HOT LIST CONTEXT (PC competitive; Nov 13–Dec 8, 2026)", "All ranks 55.84% | Gold 57.05% | Platinum 55.32% | Diamond 54.41%", "Grandmaster 53.12% | Celestial+ 52.83% (not Eternity-specific)", "Bronze 58.94% | Silver 58.19%", "Source: https://www.marvelrivals.com/heroes_data/", "Rank breakdown via https://www.rivalsmaster.com/heroes/ultron", "Official rates are a separate dated population aggregate, not the leaderboard median.", "", "CUSTOM DATA: import a CSV using the template; blank optional metrics remain N/A.", "No automatic scraping or live API; refresh references manually or via app releases.")
	return out
}
