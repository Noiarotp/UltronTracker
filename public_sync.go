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
const publicDetailLimit = 20
const publicRefreshInterval = time.Hour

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
	if e := json.Unmarshal(b, dest); e != nil {
		var typ *json.UnmarshalTypeError
		var syntax *json.SyntaxError
		switch {
		case errors.As(e, &typ):
			if typ.Field != "" {
				return fmt.Errorf("RivalsTracker invalid field %s; no import.", typ.Field)
			}
			return errors.New("RivalsTracker unexpected JSON type; no import.")
		case errors.As(e, &syntax):
			return errors.New("RivalsTracker returned invalid JSON; no import.")
		default:
			// Do not show raw response data or arbitrary error strings.
			return errors.New("RivalsTracker response could not be decoded; no import.")
		}
	}
	return nil
}

// Decode only the requested player's statistics. A malformed unrelated player
// (for example an absent/bot UID) must not prevent review of a valid player.
// Accept explicit numeric strings and binary win encodings, never invent values.
type publicDetailEnvelope struct {
	ID string `json:"match_uid"`
	Players []json.RawMessage `json:"match_players"`
	Data *publicDetailEnvelope `json:"data"`
}

func publicScalar(row map[string]json.RawMessage, field string, dest any) error {
	raw, ok := row[field]
	if !ok || string(raw) == "null" {
		return nil
	}
	// JSON strings are accepted only if their contents decode as the requested
	// scalar type; objects, arrays and non-numeric text are not accepted.
	if len(raw) > 0 && raw[0] == '"' {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return fmt.Errorf("RivalsTracker invalid %s; no import.", field)
		}
		raw = []byte(s)
		// A quoted null is not a known missing-value encoding.
		if len(raw) == 0 || strings.TrimSpace(s) != s || s == "null" {
			return fmt.Errorf("RivalsTracker invalid %s; no import.", field)
		}
	}
	if _, ok := dest.(**bool); ok {
		switch string(raw) {
		case "0":
			raw = []byte("false")
		case "1":
			raw = []byte("true")
		}
	}
	if json.Unmarshal(raw, dest) != nil {
		return fmt.Errorf("RivalsTracker invalid %s; no import.", field)
	}
	return nil
}

func publicTargetDetail(env publicDetailEnvelope, uid string) (publicDetails, error) {
	var d publicDetails
	// Some JSON APIs wrap their payload in data; only unwrap if the outer
	// object has neither of the expected fields.
	if env.ID == "" && env.Players == nil && env.Data != nil {
		env = *env.Data
	}
	if env.ID == "" || env.Players == nil || len(env.Players) > 64 {
		return d, errors.New("RivalsTracker detail missing match_uid or match_players.")
	}
	d.ID = env.ID
	for _, raw := range env.Players {
		var row map[string]json.RawMessage
		if json.Unmarshal(raw, &row) != nil {
			continue
		}
		var id publicID
		if json.Unmarshal(row["player_uid"], &id) != nil || string(id) != uid {
			continue
		}
		if len(d.Players) != 0 {
			return publicDetails{}, errors.New("RivalsTracker duplicate player UID; no import.")
		}
		p := publicPlayer{UID:id}
		for _, f := range []struct{key string; dest any}{
			{"is_win",&p.Win},{"k",&p.K},{"d",&p.D},{"a",&p.A},
			{"total_hero_damage",&p.Damage},{"total_hero_heal",&p.Healing},
		} {
			if err := publicScalar(row,f.key,f.dest); err != nil { return d,err }
		}
		var heroes []map[string]json.RawMessage
		if err := json.Unmarshal(row["player_heroes"], &heroes); err != nil {
			return d,errors.New("RivalsTracker invalid player_heroes; no import.")
		}
		for _, h := range heroes {
			var hero publicHero
			if json.Unmarshal(h["hero_id"], &hero.ID) != nil {
				return d,errors.New("RivalsTracker invalid hero_id; no import.")
			}
			if err := publicScalar(h,"play_time",&hero.Time); err != nil { return d,err }
			p.Heroes = append(p.Heroes,hero)
		}
		d.Players = append(d.Players,p)
	}
	if len(d.Players) != 1 {
		return d,errors.New("RivalsTracker match does not contain your player UID.")
	}
	return d,nil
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
	Limited, Duplicate, Older, OtherMode, InvalidID, UserSkipped int
}

func publicSkipped(s State,uid,id string) bool {
	return contains(s.SyncSkipped,uid+":"+id)
}
func skipPublic(s State,uid,id string) State {
	if validUID(uid) && safePublicID(id) && !publicSkipped(s,uid,id) && !publicSeen(s,uid,id) {
		s.SyncSkipped=append(append([]string(nil),s.SyncSkipped...),uid+":"+id)
	}
	return s
}
func restorePublicSkipped(s State,uid string) State {
	var keep []string
	for _,v:=range s.SyncSkipped {
		if !strings.HasPrefix(v,uid+":"){keep=append(keep,v)}
	}
	s.SyncSkipped=keep
	return s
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
		out.Limited = len(rows) - publicDetailLimit
		out.Skipped += out.Limited
		rows = rows[len(rows)-publicDetailLimit:]
	}
	visited := map[string]bool{}
	for i, h := range rows {
		if ctx.Err()!=nil {
			out.Skipped += len(rows)-i
			out.DetailError = "Sync timed out; remaining matches not checked."
			break
		}
		switch {
		case !safePublicID(h.ID):
			out.InvalidID++
		case visited[h.ID] || publicSeen(s,uid,h.ID):
			out.Duplicate++
		case publicSkipped(s,uid,h.ID):
			out.UserSkipped++
		case h.Mode != 2:
			out.OtherMode++
		case publicOlder(s,h):
			out.Older++
		default:
			goto eligible
		}
		out.Skipped++
		continue
	eligible:
		visited[h.ID] = true
		var envelope publicDetailEnvelope
		if e := publicJSON(ctx, c, base+"/matches/"+url.PathEscape(h.ID), &envelope); e != nil {
			out.DetailError = "Match detail: " + e.Error()
			out.Skipped++
			if strings.Contains(e.Error(),"HTTP 429") {
				out.Skipped += len(rows)-i-1
				out.DetailError += " Remaining matches not checked."
				break
			}
			continue
		}
		d, e := publicTargetDetail(envelope,uid)
		if e != nil {
			out.DetailError = e.Error()
			out.Skipped++
			continue
		}
		if g, ok := publicMatch(h, d, uid, s.Rank); ok {
			out.Candidates = append(out.Candidates, g)
		} else {
			out.Skipped++
			out.DetailError = "Match detail incomplete or not a single-hero Ultron game."
		}
	}
	return out, nil
}
func publicSummary(r publicReport) string {
	var reasons []string
	for _, item := range []struct{ n int; label string }{
		{r.Duplicate,"already recorded or duplicate"},
		{r.UserSkipped,"previously skipped by you"},
		{r.Older,"older than saved history (backfill not supported)"},
		{r.OtherMode,"not competitive"},
		{r.InvalidID,"unsupported match ID"},
		{r.Limited,"outside 20-match check"},
	} {
		if item.n>0 { reasons=append(reasons,fmt.Sprintf("%d %s",item.n,item.label)) }
	}
	if r.DetailError!="" { reasons=append(reasons,strings.TrimSpace(r.DetailError)) }
	if r.History==0 { reasons=append(reasons,"Provider returned no history; check profile visibility and freshness.") }
	summary:=fmt.Sprintf("Free history: %d rows, %d ready for review, %d skipped.",r.History,len(r.Candidates),r.Skipped)
	if len(reasons)>0 { summary+=" "+strings.Join(reasons,"; ") }
	return summary
}

func publicRefreshDue(last string, now time.Time) bool {
	t, err := time.Parse(time.RFC3339,last)
	return err != nil || !now.Before(t.Add(publicRefreshInterval))
}

// Explicitly opted-in request to the provider's observed refresh endpoint.
// A successful response requests a refresh, not proof that history is fresh.
func requestPublicRefresh(ctx context.Context,c *http.Client,base,uid string) string {
	if !validUID(uid) { return "Refresh not requested: invalid UID." }
	req,e:=http.NewRequestWithContext(ctx,http.MethodPost,base+"/update-player/"+url.PathEscape(uid),nil)
	if e!=nil { return "Refresh request could not be created." }
	req.Header.Set("Accept","application/json")
	res,e:=c.Do(req)
	if e!=nil { return "Profile refresh unavailable; reading cached history." }
	defer res.Body.Close()
	if res.StatusCode==429 { return "Provider refresh cooldown/rate limit; reading cached history." }
	if res.StatusCode!=200 && res.StatusCode!=202 {return fmt.Sprintf("Refresh HTTP %d; reading cached history.",res.StatusCode)}
	b,e:=limited(res.Body,64*1024)
	if e!=nil {return "Refresh response unreadable; reading cached history."}
	var result struct {Status string `json:"status"`}
	if json.Unmarshal(b,&result)!=nil || result.Status!="success" {return "Refresh not confirmed; reading cached history."}
	return "Profile refresh requested; provider may still be processing."
}
