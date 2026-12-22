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
	"strings"
	"time"
)

// Experimental public website endpoint, documented in GS-Rionnag/rivals-api
// RIVALSTRACKER_API.md (2026-10-01). No API key, refresh mutation, or scraping bypass.
const publicSyncBase = "https://api.rivalstracker.com/api"
const publicDetailLimit = 5

type publicID string

func (p *publicID) UnmarshalJSON(b []byte) error {
	var s string
	if len(b) > 0 && b[0] == '"' {
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
	} else {
		s = string(b)
	}
	if !validUID(s) {
		return errors.New("invalid numeric ID")
	}
	*p = publicID(s)
	return nil
}

type publicHistory struct {
	ID        string  `json:"match_uid"`
	Mode      int     `json:"game_mode_id"`
	Duration  float64 `json:"match_play_duration"`
	Timestamp int64   `json:"match_time_stamp"`
}
type publicHero struct {
	ID   publicID `json:"hero_id"`
	Time *float64 `json:"play_time"`
}
type publicPlayer struct {
	UID     publicID     `json:"player_uid"`
	Win     *bool        `json:"is_win"`
	K       *int         `json:"k"`
	D       *int         `json:"d"`
	A       *int         `json:"a"`
	Damage  *float64     `json:"total_hero_damage"`
	Healing *float64     `json:"total_hero_heal"`
	Heroes  []publicHero `json:"player_heroes"`
}
type publicDetails struct {
	ID      string         `json:"match_uid"`
	Players []publicPlayer `json:"match_players"`
}

func publicJSON(ctx context.Context, c *http.Client, endpoint string, dest any) error {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if e != nil {
		return errors.New("Cannot create public provider request.")
	}
	req.Header.Set("Accept", "application/json")
	res, e := c.Do(req)
	if e != nil {
		return errors.New("RivalsTracker network error or timeout.")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("RivalsTracker HTTP %d (no import).", res.StatusCode)
	}
	b, e := limited(res.Body, 8*1024*1024)
	if e != nil {
		return errors.New("Public response too large or unreadable.")
	}
	if json.Unmarshal(b, dest) != nil {
		return errors.New("Unexpected RivalsTracker response; no import.")
	}
	return nil
}
func publicMatch(h publicHistory, d publicDetails, uid, rank string) (Match, bool) {
	var g Match
	t := time.Unix(h.Timestamp, 0)
	if h.ID == "" || h.ID != d.ID || h.Mode != 2 || h.Timestamp <= 0 || t.After(time.Now().Add(10*time.Minute)) || h.Duration <= 0 || h.Duration > 18000 || math.IsNaN(h.Duration) || !contains(ranks, rank) {
		return g, false
	}
	var p *publicPlayer
	for i := range d.Players {
		if string(d.Players[i].UID) == uid {
			if p != nil {
				return g, false
			}
			p = &d.Players[i]
		}
	}
	if p == nil || p.Win == nil || p.K == nil || p.D == nil || p.A == nil || len(p.Heroes) != 1 || p.Heroes[0].ID != "1028" || !finite(p.Heroes[0].Time, 18000) || *p.Heroes[0].Time <= 0 || !finite(p.Damage, 1e8) || !finite(p.Healing, 1e8) {
		return g, false
	}
	if *p.K < 0 || *p.K > 1e8 || *p.D < 0 || *p.D > 1e8 || *p.A < 0 || *p.A > 1e8 {
		return g, false
	}
	// Unknown required fields are deliberately blank in the review form. The
	// observed last_kill/session_hit_rate meanings are not established.
	g = Match{Date: t.Local().Format("2006-01-02"), LoggedAt: t.UTC().Format(time.RFC3339), Win: *p.Win, K: *p.K, D: *p.D, A: *p.A, Damage: int(math.Round(*p.Damage)), Healing: int(math.Round(*p.Healing)), Final: -1, Accuracy: -1, BlockedUnknown: true, Minutes: h.Duration / 60, Rank: rank, Award: "None", RemoteID: h.ID, RemoteUID: uid, ImportSource: "RivalsTracker review"}
	return g, true
}
func safePublicID(s string) bool {
	if s == "" || len(s) > 200 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

type publicReport struct {
	Candidates       []Match
	History, Skipped int
	DetailError      string
}

func publicSeen(s State, uid, id string) bool {
	for _, x := range s.SyncSeen {
		if x == uid+":"+id {
			return true
		}
	}
	for _, g := range s.Games {
		if g.RemoteUID == uid && g.RemoteID == id {
			return true
		}
	}
	return false
}
func publicOlder(s State, h publicHistory) bool {
	t := time.Unix(h.Timestamp, 0)
	day := t.Local().Format("2006-01-02")
	for _, g := range s.Games {
		if day < g.Date {
			return true
		}
		if g.RemoteID != "" {
			if old, e := time.Parse(time.RFC3339, g.LoggedAt); e == nil && t.Before(old) {
				return true
			}
		}
	}
	return false
}
func fetchPublic(ctx context.Context, c *http.Client, base, uid string, s State) (publicReport, error) {
	var out publicReport
	if !validUID(uid) {
		return out, errors.New("Enter your numeric player UID.")
	}
	var rows []publicHistory
	if e := publicJSON(ctx, c, base+"/player-match-history/"+url.PathEscape(uid)+"?skip=0&game_mode_id=2&hero_id=1028", &rows); e != nil {
		return out, e
	}
	if rows == nil || len(rows) > 20 {
		return out, errors.New("Unexpected history format; no import.")
	}
	out.History = len(rows)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Timestamp < rows[j].Timestamp })
	// Prioritise newest matches, then review them oldest-first to preserve chronology.
	if len(rows) > publicDetailLimit {
		out.Skipped += len(rows) - publicDetailLimit
		rows = rows[len(rows)-publicDetailLimit:]
	}
	visited := map[string]bool{}
	for _, h := range rows {
		if !safePublicID(h.ID) || visited[h.ID] || h.Mode != 2 || publicSeen(s, uid, h.ID) || publicOlder(s, h) {
			out.Skipped++
			continue
		}
		visited[h.ID] = true
		var d publicDetails
		if e := publicJSON(ctx, c, base+"/matches/"+url.PathEscape(h.ID), &d); e != nil {
			out.DetailError = e.Error()
			break
		}
		if g, ok := publicMatch(h, d, uid, s.Rank); ok {
			out.Candidates = append(out.Candidates, g)
		} else {
			out.Skipped++
		}
	}
	return out, nil
}
func publicSummary(r publicReport) string {
	return fmt.Sprintf("Free history: %d rows, %d ready for review, %d skipped. %s", r.History, len(r.Candidates), r.Skipped, strings.TrimSpace(r.DetailError))
}
