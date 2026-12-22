package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBenchmarkBundled(t *testing.T) {
	b := defaultBenchmark()
	if len(b.Rows) != 13 {
		t.Fatal(len(b.Rows))
	}
	r := strings.Join(benchmarkRows(initial(), b, benchmarkRanks[1], benchmarkWindows[0]), "\n")
	for _, v := range []string{"7 reference players / 289 reported games", "Accuracy (%) | N/A | N/A | N/A | 0 / 0", "52.83%"} {
		if !strings.Contains(r, v) {
			t.Errorf("missing %q\n%s", v, r)
		}
	}
	r = strings.Join(benchmarkRows(initial(), b, benchmarkRanks[2], benchmarkWindows[0]), "\n")
	if !strings.Contains(r, "1 reference players / 26") || !strings.Contains(r, "Small sample") {
		t.Fatal(r)
	}
}
func TestBenchmarkImport(t *testing.T) {
	row := "sample,Grandmaster II,20,12,900,2100,5,,3,11.5,PC,2026-12-21,https://example.com/stats"
	b, e := parseBenchmark(strings.NewReader(benchmarkHeader + "\n" + row))
	if e != nil || len(b.Rows) != 1 || b.Rows[0].Accuracy != nil || *b.Rows[0].FinalPer10 != 3 {
		t.Fatal(b, e)
	}
	for _, s := range []string{row + "\n" + row, strings.Replace(row, ",20,12,", ",20,22,", 1), strings.Replace(row, ",900,", ",NaN,", 1), strings.Replace(row, "Grandmaster II", "Gold II", 1), strings.Replace(row, "https://", "http://", 1), row + "\n" + strings.Replace(strings.Replace(row, "sample,", "other,", 1), ",PC,", ",Console,", 1), ""} {
		if _, e := parseBenchmark(strings.NewReader(benchmarkHeader + "\n" + s)); e == nil {
			t.Errorf("accepted invalid %s", s)
		}
	}
	s := initial()
	s.Benchmark = &b
	data, e := json.Marshal(s)
	if e != nil {
		t.Fatal(e)
	}
	var out State
	if e = json.Unmarshal(data, &out); e != nil || out.Benchmark == nil || *out.Benchmark.Rows[0].DamagePerMin != 900 {
		t.Fatal(e)
	}
}
func TestBenchmarkNormalization(t *testing.T) {
	b := BenchmarkSet{Rows: []BenchmarkRow{{Rank: "Celestial II", Matches: 10, Wins: 6, DamagePerMin: floatPtr(1000), HealingPerMin: floatPtr(2000), DeathsPer10: floatPtr(5)}, {Rank: "Celestial III", Matches: 100, Wins: 50, DamagePerMin: floatPtr(1200), HealingPerMin: floatPtr(2200), DeathsPer10: floatPtr(7)}}}
	s := initial()
	s.Rank = "Gold II"
	s.Games = []Match{{Rank: "Gold II", Minutes: 5, Damage: 5000, Healing: 10000, D: 2, Win: true}, {Rank: "Gold III", Minutes: 15, Damage: 17000, Healing: 32000, D: 10}, {Rank: "Platinum III", Minutes: 0, Damage: 99999, Healing: 99999, D: 99}}
	r := strings.Join(benchmarkRows(s, b, benchmarkRanks[1], benchmarkWindows[2]), "\n")
	for _, v := range []string{"Damage / 10m | 11000.0 | 11000.0 | +0.0 | 2 / 2", "Healing / 10m | 21000.0 | 21000.0 | +0.0 | 2 / 2", "Deaths / 10m (lower is better) | 6.0 | 6.0 | +0.0 | 2 / 2", "Win rate (%) | 50.0 | 55.0 | -5.0 | 2 / 2"} {
		if !strings.Contains(r, v) {
			t.Errorf("missing %s\n%s", v, r)
		}
	}
	r = strings.Join(benchmarkRows(s, b, benchmarkRanks[2], benchmarkWindows[0]), "\n")
	if !strings.Contains(r, "Damage / 10m | 11000.0 | N/A | N/A | 2 / 0") {
		t.Fatal(r)
	}
}

func TestBenchmarkUnknownMetrics(t *testing.T){
	s:=initial()
	s.Games=[]Match{{Minutes:10,Final:-1,Accuracy:-1},{Minutes:10,Final:6,Accuracy:70}}
	b:=BenchmarkSet{Rows:[]BenchmarkRow{{Rank:"Eternity",Matches:20,Wins:12,Accuracy:floatPtr(65),FinalPer10:floatPtr(5)}}}
	r:=strings.Join(benchmarkRows(s,b,benchmarkRanks[2],benchmarkWindows[0]),"\n")
	for _,want:=range []string{"Accuracy (%) | 70.0 | 65.0 | +5.0 | 1 / 1","Final hits / 10m | 6.0 | 5.0 | +1.0 | 1 / 1"}{
		if !strings.Contains(r,want){t.Fatal(want,r)}
	}
}
