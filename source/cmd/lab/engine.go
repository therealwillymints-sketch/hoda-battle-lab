package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/jealous-sound/hoda-custom-backend/internal/battle"
)

type Engine struct {
	Cards   []Card
	data    *battle.Data
	builds  []battle.Combatant
	bosses  []battle.Combatant
	groups  map[string]bool
	presets []Team
 gear []GearItem
 gearByID map[string]GearItem
 auto [][][]string
}

type labDefinition struct {
	ID, Name, Rarity, Faction string
	Original                  string `json:"original_rarity"`
	Tier                      string `json:"max_tier"`
	Giant                     bool
	Groups                    []string
 Speed string
 Specialties []string
 GearSlots int `json:"gear_slots"`
 Prestige bool `json:"has_prestige_slot"`
	Ability                   struct{ Text string }
	Rune                      string `json:"equipped_rune_text"`
}

func LoadEngine(dir string) (e *Engine, err error) {
	defer func() {
		if p := recover(); p != nil {
			e = nil
			err = fmt.Errorf("invalid game files: %v", p)
		}
	}()
	read := func(name string) ([]byte, error) { b,er:=os.ReadFile(filepath.Join(dir,name)); if os.IsNotExist(er) && name==battle.GauntletRostersFile {return []byte(`{"campaigns":[]}`),nil};return b,er }
	data, err := battle.Load(read)
	if err != nil {
		return nil, err
	}
	e = &Engine{data: data, groups: make(map[string]bool)}
	var pool struct{ Heroes []labDefinition }
	var base, extra struct{ Characters []labDefinition }
	for _, file := range []struct {
		name string
		out  any
	}{{"hero_pool.json", &pool}, {battle.CharactersFile, &base}, {battle.CustomHeroesFile, &extra}} {
		raw, readErr := read(file.name)
		if readErr != nil {
			return nil, readErr
		}
		if err = json.Unmarshal(raw, file.out); err != nil {
			return nil, fmt.Errorf("%s: %w", file.name, err)
		}
	}
	all := pool.Heroes
	inPool := map[string]bool{}
	for _, h := range all {
		inPool[h.ID] = true
	}
	for _, h := range extra.Characters {
		if !inPool[h.ID] {
			all = append(all, h)
		}
	}
	if len(all) < 5 || len(all) > 5000 {
		return nil, fmt.Errorf("invalid hero count %d", len(all))
	}
	details := map[string]labDefinition{}
	for _, c := range append(base.Characters, extra.Characters...) {
		details[c.ID] = c
	}
	donors := make([]battle.FortifyChild, 0, len(all))
	ids := map[string]bool{}
	for _, h := range all {
		if ids[h.ID] || h.ID == "" || h.Name == "" || !data.Knows(h.ID) || battle.ParseTier(h.Tier).String() != h.Tier {
			return nil, fmt.Errorf("invalid or duplicate hero %q", h.ID)
		}
		ids[h.ID] = true
		donors = append(donors, battle.FortifyChild{ID: h.ID, Tier: h.Tier})
	}
	tags := regexp.MustCompile("<[^>]+>")
	for _, h := range all {
		slot := 0
		if h.Giant {
			slot = battle.GiantSlot
		}
		card, buildErr := data.MaxCombatant(h.ID, h.Tier, slot, h.Rarity != "Mythic" && data.HasPrestigeGearSlot(h.ID), donors)
		if buildErr != nil {
			return nil, fmt.Errorf("building %s: %w", h.ID, buildErr)
		}
		e.builds = append(e.builds, card)
		boss, bossErr := data.LabBossCombatant(h.ID, h.Tier, slot)
		if bossErr != nil {
			return nil, bossErr
		}
		e.bosses = append(e.bosses, boss)
		detail := details[h.ID]
		ability := strings.TrimSpace(tags.ReplaceAllString(detail.Ability.Text+" "+detail.Rune, ""))
		for _, g := range h.Groups {
			e.groups[g] = true
		}
		e.Cards = append(e.Cards, Card{ID: h.ID, Name: h.Name, Rarity: firstRarity(h.Original, detail.Original, h.Rarity), Faction: h.Faction, Ability: ability, Giant: h.Giant, Groups: h.Groups, Speed:detail.Speed, Specialties:detail.Specialties, GearSlots:min(5,detail.GearSlots+boolInt(detail.Prestige))})
	}
	var presets [][5]string
	raw, _ := assets.ReadFile("presets.json")
	if err := json.Unmarshal(raw, &presets); err != nil {
		return nil, err
	}
	byID := map[string]int{}
	for i, card := range e.Cards {
		byID[card.ID] = i
	}
	for _, ids := range presets {
		var t Team
		ok := true
		for i, id := range ids {
			pos, found := byID[id]
			if !found || e.Cards[pos].Giant != (i == 4) {
				ok = false
				break
			}
			t[i] = pos
		}
		if ok {
			e.presets = append(e.presets, t)
		}
	}
	if err := e.loadGear(read); err != nil { return nil, err }; return e, nil
}
func firstRarity(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
func (e *Engine) lineup(team Team) ([5]battle.Combatant, error) {
	var squad [5]battle.Combatant
	for i, index := range team {
		if index < 0 || index >= len(e.Cards) || e.Cards[index].Giant != (i == battle.GiantSlot) {
			return squad, fmt.Errorf("invalid hero at slot %d", i+1)
		}
		squad[i] = e.builds[index]
	}
	return squad, nil
}
func (e *Engine) Fight(c Config, a, b Team, seed uint32) (win bool, damage int, rounds int, err error) {
	p, err := e.configuredLineup(a,c.GearA,c.StarsA,c.AutoA,0)
	if err != nil {
		return false, 0, 0, err
	}
	var q [5]battle.Combatant
	var boss *battle.LabBoss
	if c.Mode == "boss" || c.Mode == "boss_search" {
		if c.Boss < 0 || c.Boss >= len(e.Cards) {
			return false, 0, 0, fmt.Errorf("invalid boss")
		}
		slot := 1
		if e.Cards[c.Boss].Giant {
			slot = battle.GiantSlot
		}
		q[slot] = e.bosses[c.Boss]
		boss = &battle.LabBoss{Power: c.Power, Health: c.HP, Target: c.Target, Rounds: c.Rounds, Immune: c.Immune}
	} else {
		q, err = e.configuredLineup(b,c.GearB,c.StarsB,c.AutoB,0)
		if err != nil {
			return false, 0, 0, err
		}
	}
	var group, faction string
	switch c.Buff {
	case "", "All":
	case "White", "Blue", "Red", "Black", "White/Red", "White/Blue", "White/Black", "Blue/Black", "Red/Black", "Red/Blue":
		faction = c.Buff
	default:
		if !e.groups[c.Buff] {
			return false, 0, 0, fmt.Errorf("unknown boost group %q", c.Buff)
		}
		group = c.Buff
	}
	event := battle.LabChanger(group, faction, c.HealthPct, c.PowerPct)
	win, rounds, damage, err = e.data.LabFight(p, q, seed, event, boss)
	return
}

func boolInt(v bool) int {if v{return 1};return 0}
