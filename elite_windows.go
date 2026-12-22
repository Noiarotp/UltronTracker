//go:build windows

package main

import("fmt";"math")

var eliteThirdColor=rgb(114,190,244)

func elitePlotPoint(cx,cy,r,i int,v float64)(int,int){
	a:=float64(i)*math.Pi/3
	return cx+int(math.Round(float64(r)*v*math.Sin(a))),cy-int(math.Round(float64(r)*v*math.Cos(a)))
}
func eliteHexagon(dc uintptr,x,y,w,h int,ms [6]eliteMetric) {
	rect(dc,x,y,w,h,panel)
	label(dc,"PERFORMANCE HEXAGON",x+14,y+8,w-28,23,"section",white)
	cx,cy:=x+w/2,y+194
	r:=min((w-158)/2,118)
	if r<40{return}
	for _,scale:=range []float64{0.333333,0.666667,1}{
		c:=line
		th:=1
		if scale>0.6&&scale<0.8{c=muted;th=2}
		for i:=0;i<6;i++{
			ax,ay:=elitePlotPoint(cx,cy,r,i,scale)
			bx,by:=elitePlotPoint(cx,cy,r,(i+1)%6,scale)
			rule(dc,ax,ay,bx,by,c,th)
		}
	}
	axis:=[6]string{"WIN RATE","DAMAGE","HEALING","SURVIVAL","FINAL HITS","ACCURACY"}
	for i,name:=range axis {
		ax,ay:=elitePlotPoint(cx,cy,r,i,1)
		rule(dc,cx,cy,ax,ay,line,1)
		lx,ly:=elitePlotPoint(cx,cy,r+26,i,1)
		tc:=white
		if ms[i].Average==nil {name+=" —";tc=muted}
		txt(dc,name,lx-56,ly-10,112,20,"small",tc,0x20|0x4|0x1|0x8000)
	}
	for _,series:=range []struct{color uintptr;which int}{{gold,1},{eliteThirdColor,2},{cyan,0}}{
		var xs,ys [6]int
		var present [6]bool
		for i,m:=range ms{
			v:=m.Own
			if series.which==1{v=m.Average}
			if series.which==2{v=m.First}
			ratio,ok:=eliteRatio(v,m.Average,i==3)
			present[i]=ok
			if ok{xs[i],ys[i]=elitePlotPoint(cx,cy,r,i,ratio/1.5)}
		}
		for i:=0;i<6;i++{
			j:=(i+1)%6
			if present[i]&&present[j]{rule(dc,xs[i],ys[i],xs[j],ys[j],series.color,2)}
			if present[i]{dot(dc,xs[i],ys[i],3,series.color)}
		}
	}
	ly:=y+h-62
	for i,s:=range []struct{label string;color uintptr}{{"You",cyan},{"Mean",gold},{"#1",eliteThirdColor}}{
		lx:=x+18+i*(w-36)/3
		rect(dc,lx,ly+6,12,5,s.color)
		label(dc,s.label,lx+17,ly,w/3-20,18,"small",s.color)
	}
	label(dc,"Middle ring = 100% of mean; outer = 150% cap",x+12,ly+20,w-24,19,"small",muted)
	label(dc,"Missing axes are not plotted. Survival: fewer deaths.",x+12,ly+39,w-24,19,"small",muted)
}
func eliteCell(dc uintptr,s string,x,y,w,h int,c uintptr,right bool){
	flags:=uintptr(0x20|0x4|0x8000)
	if right{flags|=2}
	txt(dc,s,x+4,y,w-8,h,"small",c,flags)
}
func eliteTable(dc uintptr,x,y,w,h int,ms [6]eliteMetric,b eliteSet,ownN int){
	rect(dc,x,y,w,h,panel)
	label(dc,"STAT-BY-STAT COMPARISON",x+12,y+8,w-24,23,"section",white)
	first:="No reference data"
	if len(b.Players)>0{first=b.Players[0].Name}
	label(dc,fmt.Sprintf("You: %d games • #1: %s",ownN,first),x+12,y+35,w-24,24,"small",muted)
	start:=x+8
	usable:=w-16
	weights:=[]int{28,14,14,14,15,15}
	headers:=[]string{"Metric","You","Mean","#1","Δ mean","Δ #1"}
	draw:=func(cells []string,yy,hh int,colors []uintptr){
		sum:=0
		for i,weight:=range weights{
			l:=start+usable*sum/100
			sum+=weight
			rr:=start+usable*sum/100
			eliteCell(dc,cells[i],l,yy,rr-l,hh,colors[i],i>0)
		}
	}
	draw(headers,y+67,26,[]uintptr{muted,cyan,gold,eliteThirdColor,muted,muted})
	for i,m:=range ms{
		yy:=y+94+i*38
		rect(dc,start,yy,usable,36,panel2)
		col:=func(ref *float64)uintptr{
			if !eliteKnown(ref)||!eliteKnown(m.Own){return muted}
			d:=*m.Own-*ref
			if i==3{d=-d}
			if math.Abs(d)<0.000001{return white}
			if d>0{return green}
			return red
		}
		draw([]string{m.Name,eliteValue(m.Own,i),eliteValue(m.Average,i),eliteValue(m.First,i),eliteGap(m.Own,m.Average,i),eliteGap(m.Own,m.First,i)},yy,36,[]uintptr{white,cyan,gold,eliteThirdColor,col(m.Average),col(m.First)})
	}
	label(dc,"Δ = your value minus reference; green = favourable.",x+12,y+h-55,w-24,20,"small",muted)
	label(dc,"Mean weights available players equally; no percentile.",x+12,y+h-34,w-24,20,"small",muted)
}
func elitePaint(dc uintptr){
	b:=eliteSnapshot(benchmarkCohort,state.Benchmark)
	gs:=eliteGames(state,benchmarkWindow)
	ms:=eliteCompare(gs,b)
	label(dc,fmt.Sprintf("%s • %d players • Season %s • %s",b.Title,len(b.Players),b.Season,b.AsOf),24,219,width-48,24,"small",muted)
	ww:=(width-60)*44/100
	h:=370
	eliteHexagon(dc,24,249,ww,h,ms)
	eliteTable(dc,36+ww,249,width-60-ww,h,ms,b,len(gs))
	label(dc,"REFERENCE PLAYERS / DATA COVERAGE",24,624,width-48,24,"small",white)
}
