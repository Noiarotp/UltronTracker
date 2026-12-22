package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const syncFixture = `{"uid":"123456","matches":[{"match_uid":"match-1","played_at":"2025-12-10T12:30:00Z","category":{"id":2},"map":{"name":"Example"},"duration":{"seconds":600},"draw":false,"replay":{"id":"123","hidden":false},"players":[{"uid":"123456","team_id":0,"result":"win","mvp":true,"rank":{"after":{"rank":"Gold 2","rs":45},"change":22.3},"heroes":[{"name":"ULTRON","play_time":{"seconds":600},"kills":21,"deaths":4,"assists":20,"final_hits":7,"damage":10000.3,"healing":18000.1,"damage_taken":4000,"accuracy":0.453}]},{"uid":"other","team_id":0,"heroes":[{"name":"IRON MAN"}]},{"uid":"enemy","team_id":1,"heroes":[{"name":"HELA"}]}]}],"pagination":{"has_more":false}}`

func pageFixture(t *testing.T) syncPage {
	t.Helper()
	var p syncPage
	if e := json.Unmarshal([]byte(syncFixture), &p); e != nil {
		t.Fatal(e)
	}
	return p
}
func TestSyncMapping(t *testing.T) {
	p := pageFixture(t)
	g, rs, ok := remoteToMatch(p.Matches[0], p.UID)
	if !ok || g.Rank != "Gold II" || rs != 45 || g.Points != "22" || g.Accuracy != 45 || g.Damage != 10000 || g.Healing != 18000 || !g.BlockedUnknown || g.Minutes != 10 || g.Final != 7 || g.Allies != "IRON MAN" || g.Enemies != "HELA" || g.Award != "MVP" {
		t.Fatalf("%+v %d %t", g, rs, ok)
	}
}
func TestSyncSkipMissingMixedDraw(t *testing.T) {
	for _, fn := range []func(*remoteMatch){func(m *remoteMatch) { m.Draw = true }, func(m *remoteMatch) { m.Players[0].Heroes = append(m.Players[0].Heroes, remoteHero{Name: "HELA"}) }, func(m *remoteMatch) { m.Players[0].Heroes[0].Accuracy = nil }, func(m *remoteMatch) { m.Players[0].Heroes[0].Final = nil }, func(m *remoteMatch) { m.Players[0].UID = "other" }, func(m *remoteMatch) { m.Category.ID = 1 }, func(m *remoteMatch) { m.Players[0].Left = true }} {
		p := pageFixture(t)
		fn(&p.Matches[0])
		if _, _, ok := remoteToMatch(p.Matches[0], p.UID); ok {
			t.Fatal("invalid accepted")
		}
	}
}
func TestSyncMerge(t *testing.T) {
	p := pageFixture(t)
	s, r := mergeSync(initial(), p, p.UID)
	if r.Added != 1 || len(s.Games) != 1 || s.RankProgress != "45" || s.SyncCursor == "" {
		t.Fatalf("%+v %+v", s, r)
	}
	s, r = mergeSync(s, p, p.UID)
	if r.Added != 0 || r.Duplicates != 1 {
		t.Fatal(r)
	}
	s.Games = nil
	s, r = mergeSync(s, p, p.UID)
	if len(s.Games) != 0 || r.Duplicates != 1 {
		t.Fatal("deleted game reimported")
	}
	g, _, _ := remoteToMatch(p.Matches[0], p.UID)
	g.RemoteID = ""
	g.RemoteUID = ""
	s = initial()
	s.Games = []Match{g}
	s, r = mergeSync(s, p, p.UID)
	if r.Duplicates != 1 || len(s.Games) != 1 {
		t.Fatal(r)
	}
	s = initial()
	g.Date = "2025-12-11"
	s.Games = []Match{g}
	_, r = mergeSync(s, p, p.UID)
	if r.Older != 1 {
		t.Fatal(r)
	}
}
func TestSyncRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/players/123456/detailed-match-history" || r.URL.Query().Get("category") != "2" || r.URL.Query().Get("page_size") != "20" || r.URL.Query().Get("since") != "2025-12-10T12:20:00Z" || r.Header.Get("x-api-key") != "test-key" {
			t.Errorf("request %s", r.URL)
		}
		fmt.Fprint(w, syncFixture)
	}))
	defer srv.Close()
	p, e := fetchSync(context.Background(), syncClient(), srv.URL, "123456", "test-key", "2025-12-10T12:30:00Z")
	if e != nil || len(p.Matches) != 1 {
		t.Fatal(e)
	}
}
func TestSyncFailures(t *testing.T) {
	for _, status := range []int{401, 402, 403, 429, 500} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status); fmt.Fprint(w, "private-key") }))
		_, e := fetchSync(context.Background(), syncClient(), srv.URL, "123456", "private-key", "")
		srv.Close()
		if e == nil || strings.Contains(e.Error(), "private-key") {
			t.Fatal(e)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, strings.Replace(syncFixture, `"uid":"123456"`, `"uid":"654321"`, 1))
	}))
	defer srv.Close()
	if _, e := fetchSync(context.Background(), syncClient(), srv.URL, "123456", "test-key", ""); e == nil {
		t.Fatal("wrong UID accepted")
	}
}
func TestSyncRedirectNoKeyLeak(t *testing.T) {
	hit := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit = true }))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, http.StatusFound) }))
	defer redirect.Close()
	_, e := fetchSync(context.Background(), syncClient(), redirect.URL, "123456", "test-key", time.Now().Format(time.RFC3339))
	if e == nil || hit {
		t.Fatal("redirect followed")
	}
}
