package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const syncBase = "https://api.rivalsisland.com"
const syncInterval = time.Hour

type syncPage struct {
	UID        string        `json:"uid"`
	Matches    []remoteMatch `json:"matches"`
	Pagination struct {
		HasMore bool `json:"has_more"`
	} `json:"pagination"`
}
type remoteDuration struct {
	Seconds *float64 `json:"seconds"`
}
type remoteHero struct {
	Name     string         `json:"name"`
	PlayTime remoteDuration `json:"play_time"`
	K        *int           `json:"kills"`
	D        *int           `json:"deaths"`
	A        *int           `json:"assists"`
	Final    *int           `json:"final_hits"`
	Damage   *float64       `json:"damage"`
	Healing  *float64       `json:"healing"`
	Taken    *float64       `json:"damage_taken"`
	Accuracy *float64       `json:"accuracy"`
}
type remoteRank struct {
	Rank string `json:"rank"`
	RS   *int   `json:"rs"`
}
type remotePlayer struct {
	UID    string       `json:"uid"`
	Team   *int         `json:"team_id"`
	Result string       `json:"result"`
	AI     bool         `json:"is_ai"`
	Left   bool         `json:"left_game"`
	MVP    bool         `json:"mvp"`
	SVP    bool         `json:"svp"`
	Heroes []remoteHero `json:"heroes"`
	Rank   struct {
		After  remoteRank `json:"after"`
		Change *float64   `json:"change"`
	} `json:"rank"`
}
type remoteMatch struct {
	ID       string `json:"match_uid"`
	Played   string `json:"played_at"`
	Draw     bool   `json:"draw"`
	Category struct {
		ID int `json:"id"`
	} `json:"category"`
	Map struct {
		Name string `json:"name"`
	} `json:"map"`
	Duration remoteDuration `json:"duration"`
	Replay   struct {
		ID     string `json:"id"`
		Hidden bool   `json:"hidden"`
	} `json:"replay"`
	Players []remotePlayer `json:"players"`
}

func validUID(s string) bool {
	if len(s) < 1 || len(s) > 20 {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
func fetchSync(ctx context.Context, client *http.Client, base, uid, key, cursor string) (syncPage, error) {
	var page syncPage
	if !validUID(uid) || strings.TrimSpace(key) == "" {
		return page, errors.New("Enter your numeric player UID and API key.")
	}
	endpoint := base + "/players/" + url.PathEscape(uid) + "/detailed-match-history?category=2&page=0&page_size=20"
	if t, e := time.Parse(time.RFC3339, cursor); e == nil {
		endpoint += "&since=" + url.QueryEscape(t.Add(-10*time.Minute).UTC().Format(time.RFC3339))
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if e != nil {
		return page, errors.New("Could not create sync request.")
	}
	req.Header.Set("x-api-key", key)
	req.Header.Set("Accept", "application/json")
	res, e := client.Do(req)
	if e != nil {
		return page, errors.New("Network request failed or timed out.")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 200:
	case 401:
		return page, errors.New("API key rejected (401). Check your key.")
	case 402:
		return page, errors.New("API credits exhausted (402). Check your provider dashboard.")
	case 403:
		return page, errors.New("Access denied (403): profile privacy or plan restriction.")
	case 429:
		return page, errors.New("Provider rate limit (429). Pause syncing and try later.")
	default:
		return page, fmt.Errorf("Provider returned HTTP %d.", res.StatusCode)
	}
	b, e := limited(res.Body, 8*1024*1024)
	if e != nil {
		return page, errors.New("Response too large or unreadable.")
	}
	if e = json.Unmarshal(b, &page); e != nil || page.Matches == nil || page.UID != uid || len(page.Matches) > 20 {
		return syncPage{}, errors.New("Unexpected API response; nothing imported.")
	}
	return page, nil
}
func syncClient() *http.Client {
	return &http.Client{Timeout: 35 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func finite(v *float64, max float64) bool {
	return v != nil && !math.IsNaN(*v) && !math.IsInf(*v, 0) && *v >= 0 && *v <= max
}
func normalizeRemoteRank(r string) string {
	r = strings.TrimSpace(r)
	for _, v := range ranks {
		if strings.EqualFold(v, r) {
			return v
		}
		p := strings.NewReplacer(" III", " 3", " II", " 2", " I", " 1").Replace(v)
		if strings.EqualFold(p, r) {
			return v
		}
	}
	return ""
}
func remoteToMatch(m remoteMatch, uid string) (Match, int, bool) {
	var g Match
	if m.ID == "" || len(m.ID) > 200 || m.Category.ID != 2 || m.Draw || len(m.Players) == 0 {
		return g, 0, false
	}
	t, e := time.Parse(time.RFC3339, m.Played)
	if e != nil || t.IsZero() || t.After(time.Now().Add(10*time.Minute)) {
		return g, 0, false
	}
	var p *remotePlayer
	for i := range m.Players {
		if m.Players[i].UID == uid {
			if p != nil {
				return g, 0, false
			}
			p = &m.Players[i]
		}
	}
	// Only complete single-hero competitive matches: mixed-hero games would contaminate Ultron-specific rates.
	if p == nil || p.AI || p.Left || p.Team == nil || len(p.Heroes) != 1 || (p.Result != "win" && p.Result != "loss") {
		return g, 0, false
	}
	h := p.Heroes[0]
	if !strings.EqualFold(h.Name, "Ultron") || !finite(h.PlayTime.Seconds, 18000) || *h.PlayTime.Seconds <= 0 || h.K == nil || h.D == nil || h.A == nil || h.Final == nil || !finite(h.Damage, 1e8) || !finite(h.Healing, 1e8) || !finite(h.Accuracy, 1) {
		return g, 0, false
	}
	rank := normalizeRemoteRank(p.Rank.After.Rank)
	if rank == "" {
		return g, 0, false
	}
	points := ""
	if p.Rank.Change != nil && math.Abs(*p.Rank.Change) <= 1000 {
		points = strconv.Itoa(int(math.Round(*p.Rank.Change)))
	}
	award := "None"
	if p.MVP {
		award = "MVP"
	} else if p.SVP {
		award = "SVP"
	}
	// Damage taken is not damage blocked. The existing schema needs an integer; exclude from automatically imported blocked stats (see README).
	g = Match{Date: t.Local().Format("2006-01-02"), Win: p.Result == "win", K: *h.K, D: *h.D, A: *h.A, Final: *h.Final, Damage: int(math.Round(*h.Damage)), Healing: int(math.Round(*h.Healing)), Accuracy: int(math.Round(*h.Accuracy * 100)), Minutes: *h.PlayTime.Seconds / 60, Rank: rank, Award: award, Map: m.Map.Name, Points: points, ImportSource: "RivalsIsland API", RemoteID: m.ID, RemoteUID: uid, LoggedAt: t.Format(time.RFC3339), BlockedUnknown: true}
	if !m.Replay.Hidden {
		g.Replay = m.Replay.ID
	}
	var allies, enemies []string
	for _, q := range m.Players {
		if q.UID == uid || q.Team == nil {
			continue
		}
		for _, hero := range q.Heroes {
			if hero.Name == "" {
				continue
			}
			if *q.Team == *p.Team {
				allies = append(allies, hero.Name)
			} else {
				enemies = append(enemies, hero.Name)
			}
		}
	}
	g.Allies = strings.Join(heroes(strings.Join(allies, ",")), ", ")
	g.Enemies = strings.Join(heroes(strings.Join(enemies, ",")), ", ")
	rs := -1
	if p.Rank.After.RS != nil && *p.Rank.After.RS >= 0 && *p.Rank.After.RS <= 99 {
		rs = *p.Rank.After.RS
	}
	return g, rs, g.validate() == nil
}

type syncReport struct {
	Added, Duplicates, Skipped, Older int
	More                              bool
}

func sameScore(a, b Match) bool {
	return a.Date == b.Date && a.Win == b.Win && a.K == b.K && a.D == b.D && a.A == b.A && a.Final == b.Final && math.Abs(float64(a.Damage-b.Damage)) <= 1 && math.Abs(float64(a.Healing-b.Healing)) <= 1
}
func mergeSync(s State, p syncPage, uid string) (State, syncReport) {
	out := s
	out.Games = append([]Match(nil), s.Games...)
	out.SyncSeen = append([]string(nil), s.SyncSeen...)
	r := syncReport{More: p.Pagination.HasMore}
	seen := map[string]bool{}
	for _, id := range out.SyncSeen {
		seen[id] = true
	}
	latestDate := ""
	var latestRemote time.Time
	for _, g := range out.Games {
		if g.RemoteID != "" {
			seen[g.RemoteUID+":"+g.RemoteID] = true
			if t, e := time.Parse(time.RFC3339, g.LoggedAt); e == nil && t.After(latestRemote) {
				latestRemote = t
			}
		}
		if g.Date > latestDate {
			latestDate = g.Date
		}
	}
	rows := append([]remoteMatch(nil), p.Matches...)
	sort.SliceStable(rows, func(i, j int) bool {
		a, _ := time.Parse(time.RFC3339, rows[i].Played)
		b, _ := time.Parse(time.RFC3339, rows[j].Played)
		return a.Before(b)
	})
	for _, m := range rows {
		if t, e := time.Parse(time.RFC3339, m.Played); e == nil && !t.After(time.Now()) {
			old, _ := time.Parse(time.RFC3339, out.SyncCursor)
			if t.After(old) {
				out.SyncCursor = t.UTC().Format(time.RFC3339)
			}
		}
		key := uid + ":" + m.ID
		if seen[key] {
			r.Duplicates++
			continue
		}
		g, rs, ok := remoteToMatch(m, uid)
		if !ok {
			r.Skipped++
			continue
		}
		t, _ := time.Parse(time.RFC3339, g.LoggedAt)
		if g.Date < latestDate || (!latestRemote.IsZero() && t.Before(latestRemote)) {
			r.Older++
			continue
		}
		dup := false
		for _, old := range out.Games {
			if old.RemoteID == "" && sameScore(old, g) {
				dup = true
				break
			}
		}
		if dup {
			r.Duplicates++
		} else {
			out.Games = append(out.Games, g)
			out.Rank = g.Rank
			if rs >= 0 {
				out.RankProgress = strconv.Itoa(rs)
			} else {
				out.RankProgress = ""
			}
			r.Added++
		}
		out.SyncSeen = append(out.SyncSeen, key)
		seen[key] = true
	}
	return out, r
}
