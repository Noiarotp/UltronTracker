package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPublicReview(t *testing.T) {
	ts := time.Now().Add(-time.Hour).Unix()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "" {
			t.Error("key sent to free provider")
		}
		switch r.URL.Path {
		case "/player-match-history/123":
			if r.URL.Query().Get("game_mode_id") != "2" {
				t.Error("wrong mode")
			}
			fmt.Fprintf(w, `[{"match_uid":"test_1","game_mode_id":2,"match_play_duration":600,"match_time_stamp":%d}]`, ts)
		case "/matches/test_1":
			fmt.Fprint(w, `{"match_uid":"test_1","match_players":[{"player_uid":123,"is_win":true,"k":20,"d":3,"a":10,"total_hero_damage":12000,"total_hero_heal":14000,"player_heroes":[{"hero_id":1028,"play_time":600}]}]}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	s := initial()
	r, e := fetchPublic(context.Background(), syncClient(), srv.URL, "123", s)
	if e != nil || len(r.Candidates) != 1 {
		t.Fatalf("%+v %v", r, e)
	}
	g := r.Candidates[0]
	if g.Final != -1 || g.Accuracy != -1 || !g.BlockedUnknown || g.Damage != 12000 || g.RemoteID != "test_1" {
		t.Fatal(g)
	}
	if g.validate() == nil {
		t.Fatal("incomplete match must not save")
	}
	s.SyncSeen = []string{"123:test_1"}
	r, e = fetchPublic(context.Background(), syncClient(), srv.URL, "123", s)
	if e != nil || len(r.Candidates) != 0 {
		t.Fatal(r, e)
	}
}
func TestPublicFailure(t *testing.T) {
	for _, status := range []int{403, 429, 500} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
		_, e := fetchPublic(context.Background(), syncClient(), srv.URL, "123", initial())
		srv.Close()
		if e == nil {
			t.Fatal(status)
		}
	}
}
