package main
import("testing";"math")
func TestEliteSnapshots(t *testing.T){
	for _,source:=range eliteSources[:2]{
		b:=eliteSnapshot(source,nil)
		if len(b.Players)!=10||b.AsOf!="2026-12-22"||b.Players[0].V[4]!=nil||b.Players[0].V[5]!=nil{t.Fatal(b)}
		m:=eliteCompare(nil,b)
		if m[0].RefN!=10||m[0].Own!=nil||m[4].Average!=nil||m[5].First!=nil{t.Fatal(m)}
		if b.PerGameDeaths && m[1].Average!=nil{t.Fatal("invented damage")}
	}
}
func TestEliteMetrics(t *testing.T){
	s:=initial()
	for i:=0;i<60;i++{s.Games=append(s.Games,Match{Win:true,Minutes:10,Damage:10000,Healing:20000,D:4,Final:5,Accuracy:70})}
	for i,n:=range []int{10,20,50,60}{if len(eliteGames(s,eliteWindows[i]))!=n{t.Fatal(n)}}
	b:=eliteSnapshot(eliteSources[0],nil)
	m:=eliteCompare([]Match{{Win:true,Minutes:5,Damage:5000,Healing:10000,D:2,Final:-1,Accuracy:-1},{Minutes:15,Damage:15000,Healing:30000,D:6,Final:9,Accuracy:70}},b)
	if *m[0].Own!=50||*m[1].Own!=10000||*m[2].Own!=20000||*m[3].Own!=4||math.Abs(*m[4].Own-6)>0.00001||*m[5].Own!=70||m[4].OwnN!=1{t.Fatal(m)}
	if _,ok:=eliteRatio(m[4].Own,m[4].Average,false);ok{t.Fatal("missing axis plotted")}
	if r,ok:=eliteRatio(floatPtr(2),floatPtr(4),true);!ok||r!=1.5{t.Fatal(r,ok)}
	if r,ok:=eliteRatio(floatPtr(8),floatPtr(4),true);!ok||r!=0.5{t.Fatal(r,ok)}
}
func TestEliteFirstNotMetricMaximum(t *testing.T){
	b:=eliteSnapshot(eliteSources[0],nil)
	m:=eliteCompare(nil,b)
	if *m[0].First!=100*23.0/27.0||m[0].RefN!=10{t.Fatal(m[0])}
}
