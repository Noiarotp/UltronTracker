package main

import (
	"fmt"
	"strconv"
)

type historyColumn struct {
	Title string
	X,W int
	Right bool
}

// The listbox item and its header use the same client-width calculation.
// Integer boundaries are cumulative, so resizing never accumulates rounding drift.
func historyColumns(width int) []historyColumn {
	spec := []struct{title string; weight int; right bool}{
		{"#",5,true},{"Date",14,false},{"Result",9,false},
		{"Elims",6,true},{"Deaths",6,true},{"Assists",6,true},
		{"FH",7,true},{"Damage",15,true},{"Healing",15,true},
		{"Acc.",9,true},{"Award",8,false},
	}
	usable:=width-16
	if usable<0 { usable=0 }
	used:=0
	var out []historyColumn
	for _,c:=range spec {
		x:=8+usable*used/100
		used+=c.weight
		end:=8+usable*used/100
		out=append(out,historyColumn{c.title,x,end-x,c.right})
	}
	return out
}
func historyCells(g Match,number int) []string {
	result:="LOSS"
	if g.Win {result="WIN"}
	display:=func(v int)string{if v<0{return "—"};return strconv.Itoa(v)}
	big:=func(v int)string{if v<0{return "—"};return num(v)}
	acc:="—"
	if g.Accuracy>=0 {acc=fmt.Sprintf("%d%%",g.Accuracy)}
	return []string{strconv.Itoa(number),g.Date,result,display(g.K),display(g.D),display(g.A),display(g.Final),big(g.Damage),big(g.Healing),acc,g.Award}
}
