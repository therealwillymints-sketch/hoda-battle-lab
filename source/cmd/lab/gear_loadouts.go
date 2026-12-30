package main

import (
 "encoding/json"
 "fmt"
 "slices"
 "sort"
 "strings"

 "github.com/jealous-sound/hoda-custom-backend/internal/battle"
)

type GearCategory struct { Kind, Value string }
type GearItem struct {
 ID string
 Rarity int
 Categories []GearCategory
 All bool `json:"categories_all"`
 Effects []struct { Stat, On, Scope, Basis string; Value int; Wearer, Who, Vs [][]string }
}
func eligible(g GearItem,c Card) bool {
 if len(g.Categories)==0{return true}
 n:=0
 for _,r:=range g.Categories {
  ok:=false
  switch strings.ToLower(r.Kind) {
  case "group": ok=slices.Contains(c.Groups,r.Value)
  case "faction": ok=strings.EqualFold(c.Faction,r.Value)||slices.Contains(strings.Split(c.Faction,"/"),r.Value)
  case "initiative": ok=strings.EqualFold(c.Speed,r.Value)
  case "specialty": for _,s:=range c.Specialties {if strings.EqualFold(s,r.Value){ok=true}}
  }
  if ok {n++}
 }
 if g.All{return n==len(g.Categories)};return n>0
}
func gearValue(g GearItem,c Card,style int) float64 {
 score:=float64(g.Rarity)
 for _,x:=range g.Effects {
  if len(x.Wearer)>0 {matched:=false;for _,f:=range x.Wearer{if len(f)>1 && ((f[0]=="character_id"&&f[1]==c.ID)||(f[0]=="group"&&slices.Contains(c.Groups,f[1]))){matched=true}};if !matched{continue}}
  w:=1.0
  switch x.Stat {case "damage_resist","raw_damage_resist","drain_resist","curse_health_resist","curse_power_resist","stun_resist":w=1.8;case "power","damage","bonus_damage","crit","drain":w=1.3;case "health":w=1.5;case "haste","perceptive","defender","stealth":w=8}
  if style==1 && (x.Stat=="power"||x.Stat=="damage"||x.Stat=="bonus_damage"||x.Stat=="crit"){w*=2}
  if style==2 && (x.Stat=="health"||strings.Contains(x.Stat,"resist")){w*=2}
  if x.Scope=="allies"||x.Scope=="enemies"{w*=2}
  if x.On!="battle"{w*=1.25}
  if len(x.Vs)>0 || len(x.Who)>0 {w*=0.7}
  score+=float64(x.Value)*w
 }
 return score
}
func (e *Engine) loadGear(read func(string)([]byte,error)) error {
 raw,err:=read("gear.json");if err!=nil{return err}
 var d struct{Items []GearItem}; if err=json.Unmarshal(raw,&d);err!=nil{return err}
 e.gear=d.Items;e.gearByID=map[string]GearItem{};e.auto=make([][][]string,len(e.Cards))
 for _,g:=range e.gear{e.gearByID[g.ID]=g}
 for i,c:=range e.Cards{
  for style:=0;style<3;style++{
   var gg []GearItem;for _,g:=range e.gear{if eligible(g,c){gg=append(gg,g)}}
   sort.SliceStable(gg,func(a,b int)bool{return gearValue(gg[a],c,style)>gearValue(gg[b],c,style)})
   var ids []string
   for _,g:=range gg[:min(len(gg),c.GearSlots)]{ids=append(ids,g.ID)}
   e.auto[i]=append(e.auto[i],ids)
  }
 }
 return nil
}
func (e *Engine) configuredLineup(t Team,load Loadout,stars Stars,auto bool,style int)([5]battle.Combatant,error){
 p,err:=e.lineup(t);if err!=nil{return p,err}
 for i,id:=range t{
  items:=load[i];if auto&&len(items)==0 {items=e.auto[id][style%3]}
  if len(items)==0&&stars[i]==0 {continue}
  if len(items)>e.Cards[id].GearSlots{return p,fmt.Errorf("too many items for %s",e.Cards[id].Name)}
  seen:=map[string]bool{}
  for _,item:=range items{if item==""{continue};g,ok:=e.gearByID[item];if !ok||!eligible(g,e.Cards[id])||seen[item]{return p,fmt.Errorf("invalid or duplicate item %s on %s",item,e.Cards[id].Name)};seen[item]=true}
  p[i],err=e.data.LabConfigure(p[i],items,stars[i]);if err!=nil{return p,err}
 }
 return p,nil
}
func (e *Engine) validateConfig(c Config)error{
 for _,s:=range append(c.StarsA[:],c.StarsB[:]...){if s<0||s>15{return fmt.Errorf("stars must be 0–15")}}
 if c.Mode=="duel"||c.Mode=="positions"||c.Mode=="boss"{if _,err:=e.configuredLineup(c.A,c.GearA,c.StarsA,c.AutoA,0);err!=nil{return err}}
 if c.Mode=="counter"||c.Mode=="duel"||c.Mode=="positions"{if _,err:=e.configuredLineup(c.B,c.GearB,c.StarsB,c.AutoB,0);err!=nil{return err}}
 // Candidate gear is chosen per hero by automatic profiles; fixed per-slot loadouts
 // cannot be copied blindly onto mutated heroes.
 if c.Mode=="counter"||c.Mode=="search"||c.Mode=="boss_search"{for _,g:=range c.GearA{if len(g)>0{return fmt.Errorf("use automatic candidate equipment for team searches")}}}
 if c.Mode=="search" {for _,g:=range c.GearB{if len(g)>0{return fmt.Errorf("use automatic enemy equipment for team searches")}}}
 if c.Mode=="positions" {for _,g:=range c.GearA{if len(g)>0{return fmt.Errorf("use automatic equipment for position searches")}}}
 return nil
}
