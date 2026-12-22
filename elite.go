package main

import (
	"fmt"
	"math"
)

// Leaderboard order is preserved. These are dated third-party tracked-player
// samples, not an official global hero rank or a population percentile.
var eliteSources=[]string{"RivalsTracker top 10","RivalsData top 10","My reference CSV"}
var eliteWindows=[]string{"Last 10 games","Last 20 games","Last 50 games","All logged games"}

type elitePlayer struct {
	Name, Rank string
	Matches int
	V [6]*float64
}
type eliteSet struct {
	Title, Source, AsOf, Season, Platform string
	PerGameDeaths bool
	Players []elitePlayer
}
type eliteMetric struct {
	Name string
	Own, Average, First *float64
	OwnN, RefN int
}
func eliteSnapshot(choice string, custom *BenchmarkSet) eliteSet {
	if choice==eliteSources[2] {
		out:=eliteSet{Title:"Custom ordered reference (first 10)"}
		if custom==nil{return out}
		out.Source,out.AsOf,out.Season,out.Platform=custom.Source,custom.AsOf,custom.Season,custom.Platform
		for _,p:=range custom.Rows {
			if len(out.Players)>=10 {break}
			if p.Matches<10 || p.Wins<0 || p.Wins>p.Matches {continue}
			var a,b *float64
			if p.DamagePerMin!=nil{a=floatPtr(*p.DamagePerMin*10)}
			if p.HealingPerMin!=nil{b=floatPtr(*p.HealingPerMin*10)}
			out.Players=append(out.Players,elitePlayer{p.Player,p.Rank,p.Matches,[6]*float64{floatPtr(100*float64(p.Wins)/float64(p.Matches)),a,b,p.DeathsPer10,p.FinalPer10,p.Accuracy}})
		}
		return out
	}
	if choice==eliteSources[1] {
		out:=eliteSet{Title:"RivalsData hero leaderboard",Source:"https://rivalsdata.com/heroes/ultron/leaderboard",AsOf:"2026-12-22",Season:"11.5",Platform:"Unknown",PerGameDeaths:true}
		for _,p:=range []struct{ name,rank string; wins,losses int; deaths float64 }{
			{"SilxntBlazе","One Above All",17,6,2.7},{"Zexloq","One Above All",12,3,3.6},
			{"VIRGIY","One Above All",20,10,5.0},{"harlem1st_ TTV","One Above All",73,41,5.4},
			{"Lucifer Graves","Celestial I",23,8,5.6},{"THE-DIFF","Eternity",127,68,6.7},
			{"Wifels","Celestial I",15,4,5.9},{"LilZorox","Celestial II",20,7,5.5},
			{"Рrохy","Celestial II",43,13,3.9},{"TP Fishy","Celestial I",11,5,2.8},
		}{
			n:=p.wins+p.losses
			out.Players=append(out.Players,elitePlayer{p.name,p.rank,n,[6]*float64{floatPtr(100*float64(p.wins)/float64(n)),nil,nil,floatPtr(p.deaths),nil,nil}})
		}
		return out
	}
	out:=eliteSet{Title:"RivalsTracker hero leaderboard",Source:"https://rivalstracker.com/heroes/ultron",AsOf:"2026-12-22",Season:"11.5",Platform:"Unknown"}
	for _,p:=range []struct{name,rank string; wins,losses int; damage,heal,deaths,hours float64}{
		{"MaybeGlare","Celestial II",23,4,1322,2603,3.2,4.4},
		{"Ultron's Fist","Grandmaster II",22,13,1177,2422,4.3,6.2},
		{"THE-DIFF","Eternity",20,6,939,1927,7.5,5.0},
		{"ShayACMA_CGMA7","Grandmaster III",17,10,893,2421,4.0,5.0},
		{"ᵃⁿⁿᵃ ᵐᵃʳⁱᵉ","Diamond II",17,9,702,2303,3.2,4.4},
		{"that one_guy","Platinum II",23,9,962,2205,3.9,5.4},
		{"ZapAppleJam","Grandmaster I",17,9,995,2136,5.7,4.4},
		{"Drakna","Celestial III",21,11,1025,2305,6.7,6.0},
		{"Ѕtееl","Celestial II",23,12,1017,2211,6.7,6.8},
		{"dhdi","Celestial III",17,13,891,2452,5.8,5.6},
	}{
		n:=p.wins+p.losses
		// Approximation using rounded playtime and average deaths per game.
		out.Players=append(out.Players,elitePlayer{p.name,p.rank,n,[6]*float64{floatPtr(100*float64(p.wins)/float64(n)),floatPtr(p.damage*10),floatPtr(p.heal*10),floatPtr(p.deaths*float64(n)/(p.hours*6)),nil,nil}})
	}
	return out
}
func eliteGames(s State,window string) []Match {
	n:=len(s.Games)
	switch window {case eliteWindows[0]:n=min(n,10);case eliteWindows[1]:n=min(n,20);case eliteWindows[2]:n=min(n,50)}
	return s.Games[len(s.Games)-n:]
}
func eliteKnown(p *float64) bool {return p!=nil && *p>=0 && !math.IsNaN(*p) && !math.IsInf(*p,0)}
func eliteCompare(gs []Match,b eliteSet) [6]eliteMetric {
	names:=[6]string{"Win rate %","Damage / 10m","Healing / 10m","Deaths / 10m","Final hits / 10m","Accuracy %"}
	if b.PerGameDeaths {names[3]="Deaths / game"}
	var out [6]eliteMetric
	for i,name:=range names {
		m:=eliteMetric{Name:name}
		var sum,den,refSum float64
		for _,g:=range gs {
			v:=0.0
			switch i {case 0:if g.Win{v=100};case 1:v=float64(g.Damage);case 2:v=float64(g.Healing);case 3:v=float64(g.D);case 4:v=float64(g.Final);case 5:v=float64(g.Accuracy)}
			if !eliteKnown(&v) || (i==5 && v>100) {continue}
			timed:=i==1 || i==2 || i==4 || (i==3 && !b.PerGameDeaths)
			if timed {
				if g.Minutes<=0 || math.IsNaN(g.Minutes) || math.IsInf(g.Minutes,0){continue}
				den+=g.Minutes/10
			}else{den++}
			sum+=v;m.OwnN++
		}
		if den>0{m.Own=floatPtr(sum/den)}
		for j,p:=range b.Players{
			v:=p.V[i]
			if !eliteKnown(v){continue}
			if j==0 {m.First=floatPtr(*v)}
			refSum+=*v;m.RefN++
		}
		if m.RefN>0{m.Average=floatPtr(refSum/float64(m.RefN))}
		out[i]=m
	}
	return out
}
// 100% means the mean for that axis, not a score or a percentile.
// Deaths use an inverse ratio; zero deaths are capped for display.
func eliteRatio(v,ref *float64,lower bool)(float64,bool){
	if !eliteKnown(v)||!eliteKnown(ref)||*ref<=0{return 0,false}
	r:=*v / *ref
	if lower {if *v==0 {return 1.5,true};r=*ref / *v}
	return math.Min(r,1.5),true
}
func eliteValue(v *float64,i int)string{
	if !eliteKnown(v){return "—"}
	if i==1||i==2{return fmt.Sprintf("%.0f",*v)}
	if i==0||i==5{return fmt.Sprintf("%.1f%%",*v)}
	return fmt.Sprintf("%.1f",*v)
}
func eliteGap(v,ref *float64,i int)string{
	if !eliteKnown(v)||!eliteKnown(ref){return "—"}
	d:=*v-*ref
	if i==1||i==2{return fmt.Sprintf("%+.0f",d)}
	if i==0||i==5{return fmt.Sprintf("%+.1fpp",d)}
	return fmt.Sprintf("%+.1f",d)
}
