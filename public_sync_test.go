package main

import (
	"context"
	"encoding/json"
	"strings"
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

func TestPublicDetailVariants(t *testing.T) {
	for _, raw := range []string{
		`{"match_uid":"test_1","match_players":[{"player_uid":null,"is_win":"unexpected"},{"player_uid":"123","is_win":1,"k":"20","d":3,"a":"10","total_hero_damage":"12000.5","total_hero_heal":14000,"player_heroes":[{"hero_id":"1028","play_time":"600"}]}]}`,
		`{"data":{"match_uid":"test_1","match_players":[{"player_uid":123,"is_win":true,"k":20,"d":3,"a":10,"total_hero_damage":12000,"total_hero_heal":14000,"player_heroes":[{"hero_id":1028,"play_time":600}]}]}}`,
	} {
		var envelope publicDetailEnvelope
		if err:=json.Unmarshal([]byte(raw),&envelope);err!=nil{t.Fatal(err)}
		d,err:=publicTargetDetail(envelope,"123")
		if err!=nil{t.Fatal(err)}
		h:=publicHistory{ID:"test_1",Mode:2,Timestamp:time.Now().Add(-time.Hour).Unix(),Duration:600}
		g,ok:=publicMatch(h,d,"123",initial().Rank)
		if !ok || !g.Win || g.K!=20 || g.Final!=-1 || g.Accuracy!=-1 {t.Fatalf("bad conversion: %+v",g)}
	}
}
func TestPublicDetailRejectsMalformedTarget(t *testing.T) {
	for _, tc:=range []struct{raw,want string}{
		{`{"match_uid":"m","match_players":[{"player_uid":123,"k":"SECRET_VALUE"}]}`,"invalid k"},
		{`{"match_uid":"m","match_players":[{"player_uid":123,"player_heroes":[]},{"player_uid":"123","player_heroes":[]}]}`,"duplicate player"},
		{`{"match_uid":"m","match_players":[{"player_uid":456}]}`,"does not contain"},
		{`{"error":"SECRET_VALUE"}`,"missing match_uid"},
	}{
		var env publicDetailEnvelope
		if err:=json.Unmarshal([]byte(tc.raw),&env);err!=nil{t.Fatal(err)}
		_,err:=publicTargetDetail(env,"123")
		if err==nil || !strings.Contains(err.Error(),tc.want) || strings.Contains(err.Error(),"SECRET_VALUE"){t.Fatalf("unexpected diagnostic: %v",err)}
	}
}
