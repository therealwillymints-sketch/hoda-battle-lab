package main

import (
 "context"
 "fmt"
 "math"
 "slices"
 "sort"
)

type Build struct { Label string; Team Team; Gear Loadout; Stars Stars; Auto bool }
type MatrixRequest struct { Teams, Opponents []Build; Trials, Workers, Seed, Slots int; Optimize bool; Copies map[int]int }
type MatrixCell struct { Attack, Defense, Trials int }
type MatrixResult struct { Teams, Opponents []Build; Cells [][]MatrixCell; Portfolio []int; Training, Validation float64; Battles int; DuplicateCopies map[string]int }
func rate(x MatrixCell)float64{return float64(x.Attack)/float64(max(x.Trials,1))}
func choosePortfolio(cells [][]MatrixCell,k int)([]int,float64){
 if len(cells)==0||len(cells[0])==0{return nil,0}
 top:=make([]float64,len(cells[0]));var picks []int
 for range min(k,len(cells)){
  best:=-1;score:=-1.0
  for i,row:=range cells{if slices.Contains(picks,i){continue};v:=0.0;for j,x:=range row{v+=math.Max(top[j],rate(x))};if v>score{best=i;score=v}}
  if best<0{break};picks=append(picks,best)
  for j,x:=range cells[best]{top[j]=math.Max(top[j],rate(x))}
 }
 total:=0.0;for _,v:=range top{total+=v};return picks,total/float64(len(top))
}
func (e *Engine) checkBuild(b Build)error{
 if len(b.Label)>200{return fmt.Errorf("label too long")}
 _,err:=e.configuredLineup(b.Team,b.Gear,b.Stars,b.Auto,0);return err
}
func (e *Engine) cell(ctx context.Context,a,b Build,n,workers,seed int)(MatrixCell,error){
 c:=Config{Mode:"duel",GearA:a.Gear,GearB:b.Gear,StarsA:a.Stars,StarsB:b.Stars,AutoA:a.Auto,AutoB:b.Auto}
 var out MatrixCell;out.Trials=n;win:=make([]bool,n*2)
 err:=searchParallel(n*2,workers,func(i int)error{
  if err:=ctx.Err();err!=nil{return err};s:=uint32(searchMix(uint64(seed)+uint64(i/2)))
  cfg:=c;aa,bb:=a.Team,b.Team
  if i%2==1 {aa,bb=bb,aa;cfg.GearA,cfg.GearB=cfg.GearB,cfg.GearA;cfg.StarsA,cfg.StarsB=cfg.StarsB,cfg.StarsA;cfg.AutoA,cfg.AutoB=cfg.AutoB,cfg.AutoA}
  w,_,_,err:=e.Fight(cfg,aa,bb,s);win[i]=w!=(i%2==1);return err
 })
 if err!=nil{return out,err};for i,v:=range win{if v{if i%2==0{out.Attack++}else{out.Defense++}}};return out,nil
}
func (e *Engine) matrix(ctx context.Context,r MatrixRequest)(MatrixResult,error){
 var out MatrixResult
 if len(r.Teams)<1||len(r.Teams)>16||len(r.Opponents)<1||len(r.Opponents)>16||r.Trials<20||r.Trials>2000||r.Workers<1||r.Workers>128||r.Slots<1||r.Slots>16{return out,fmt.Errorf("use 1–16 teams and opponents, 20–2000 trials/side, 1–128 workers")}
 if len(r.Teams)*len(r.Opponents)*r.Trials>256000{return out,fmt.Errorf("matrix too large; reduce trials or teams")}
 for _,b:=range append(slices.Clone(r.Teams),r.Opponents...){if err:=e.checkBuild(b);err!=nil{return out,err}}
 if r.Copies!=nil{for _,b:=range r.Teams{counts:=map[int]int{};for _,id:=range b.Team{counts[id]++;if counts[id]>r.Copies[id]{return out,fmt.Errorf("%s needs more copies of %s",b.Label,e.Cards[id].Name)}}}}
 out.Teams=slices.Clone(r.Teams);out.Opponents=r.Opponents
 // Bounded coordinate search over three legal gear profiles per hero, with fixed
 // screening seeds and independent evaluation. Explicit enemy gear stays fixed.
 if r.Optimize {
  if len(r.Teams)*len(r.Opponents)>32{return out,fmt.Errorf("gear optimisation: use at most 32 team/opponent pairs")}
  for i,a:=range out.Teams{
   for j,id:=range a.Team{if a.Auto&&len(a.Gear[j])==0{a.Gear[j]=slices.Clone(e.auto[id][0])}}
   a.Auto=false
   for j,id:=range a.Team{
    choices:=append([][]string{slices.Clone(a.Gear[j])},e.auto[id]...)
    best:= -1.0;var bestGear []string
    for _,items:=range choices{
     a.Gear[j]=items;value:=0.0
     for k,b:=range r.Opponents{n:=min(80,r.Trials);x,err:=e.cell(ctx,a,b,n,r.Workers,r.Seed+12347+k*97);if err!=nil{return out,err};out.Battles+=2*n;value+=rate(x)}
     if value>best{best=value;bestGear=slices.Clone(items)}
    }
    a.Gear[j]=bestGear
   }
   out.Teams[i]=a
  }
 }
 // Use a distinct seed for every opponent and two independent panels of trials.
 out.Cells=make([][]MatrixCell,len(out.Teams));valid:=make([][]MatrixCell,len(out.Teams))
 for i,a:=range out.Teams{for j,b:=range r.Opponents{
  x,err:=e.cell(ctx,a,b,r.Trials,r.Workers,r.Seed+1000003+j*701);if err!=nil{return out,err}
  y,err:=e.cell(ctx,a,b,r.Trials,r.Workers,r.Seed+2000003+j*701);if err!=nil{return out,err}
  out.Battles+=4*r.Trials;out.Cells[i]=append(out.Cells[i],x);valid[i]=append(valid[i],y)
 }}
 out.Portfolio,out.Training=choosePortfolio(out.Cells,r.Slots)
 // Lock assignments to training winners, then report independent validation.
 for j:=range r.Opponents{best:=out.Portfolio[0];for _,i:=range out.Portfolio{if rate(out.Cells[i][j])>rate(out.Cells[best][j]){best=i}};out.Validation+=rate(valid[best][j])}
 out.Validation/=float64(len(r.Opponents))
 // Display independent validation win rates, not pooled training counts.
 out.Cells=valid
 out.DuplicateCopies=map[string]int{}
 for _,i:=range out.Portfolio{counts:=map[string]int{};for _,id:=range out.Teams[i].Team{counts[e.Cards[id].ID]++};for id,n:=range counts{if n>1&&n>out.DuplicateCopies[id]{out.DuplicateCopies[id]=n}}}
 return out,nil
}
// Compare result scores without rounding; ties preserve the original order.
func sortAttack(rows []Result){sort.SliceStable(rows,func(i,j int)bool{return float64(rows[i].Attack)/float64(max(1,rows[i].AttackTrials))>float64(rows[j].Attack)/float64(max(1,rows[j].AttackTrials))})}
