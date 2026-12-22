package main

import "testing"

func TestHistoryColumns(t *testing.T){
	for _,w:=range []int{0,640,920,936,1024,1536,2560}{
		c:=historyColumns(w)
		if len(c)!=11 {t.Fatal(len(c))}
		for i,v:=range c{
			if v.W<0 {t.Fatal(w,v)}
			if i>0 && v.X!=c[i-1].X+c[i-1].W {t.Fatal("gap or overlap",w,c)}
		}
		if w>=16 && c[len(c)-1].X+c[len(c)-1].W!=w-8 {t.Fatal("right edge",w,c)}
	}
}
func TestHistoryCells(t *testing.T){
	g:=Match{Date:"2026-12-22",Win:true,K:24,D:3,A:18,Final:-1,Damage:123456,Healing:98765,Accuracy:-1,Award:"MVP"}
	v:=historyCells(g,1001)
	if len(v)!=len(historyColumns(920)) || v[0]!="1001" || v[2]!="WIN" || v[3]!="24" || v[4]!="3" || v[5]!="18" || v[6]!="—" || v[9]!="—" || v[10]!="MVP" {t.Fatal(v)}
}
