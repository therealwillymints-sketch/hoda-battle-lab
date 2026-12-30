package battle

import (
	"fmt"
	"sync"
)

var labSims = sync.Pool{New: func() any { return &sim{actions: make([]Action, 0, 96)} }}

func (d *Data) LabBossCombatant(id, tier string, slot int) (Combatant, error) {
	level := d.characters[id].stats[ParseTier(tier)].maxLevel
	if id == "UNIT_GREATERRAGEDEMON" {
		level = 90
	}
	h, err := d.buildHero(Unit{ID: id, Slot: slot, Tier: tier, Level: level}, false)
	return Combatant{h}, err
}

type LabBoss struct {
	Power, Health, Target, Rounds int
	Immune                        bool
}

func LabChanger(group, faction string, health, power int) *Changer {
	if health == 0 && power == 0 {
		return nil
	}
	e := ChangerEffect{HealthPct: health, PowerPct: power}
	if group != "" {
		e.Groups = []string{group}
	}
	if faction != "" {
		e.FactionMask = factionMask(parseFaction(faction))
	}
	return &Changer{Effects: []ChangerEffect{e}}
}

func (d *Data) LabFight(a, b [SlotCount]Combatant, seed uint32, event *Changer, boss *LabBoss) (bool, int, int, error) {
	var player, enemy side
	for i := range a {
		player.heroes[i] = a[i].built
		enemy.heroes[i] = b[i].built
	}
	s := labSims.Get().(*sim)
	defer func() {
		clear(s.actions)
		*s = sim{actions: s.actions[:0]}
		labSims.Put(s)
	}()
	if boss == nil {
		s.useStatBudget(d.statBudget)
		err := s.run(&player, &enemy, event, seed)
		return s.playerWon, s.rounds, 0, err
	}
	if boss.Health < 1 || boss.Power < 0 || boss.Target < 1 || boss.Rounds < 1 {
		return false, 0, 0, fmt.Errorf("invalid boss stats")
	}
	s.setup(&player, &enemy, event)
	s.rng = seed
	if seed == 0 {
		s.rng = defaultSeed
	}
	var target *unit
	for i := range SlotCount {
		if u := s.unitAt(1, i); u.present {
			if target != nil {
				return false, 0, 0, fmt.Errorf("boss requires one enemy")
			}
			target = u
		}
	}
	if target == nil {
		return false, 0, 0, fmt.Errorf("missing boss")
	}
	target.power, target.startPower = boss.Power, boss.Power
	target.health, target.maxHealth = boss.Health, boss.Health
	if boss.Immune {
		target.gear.stunImmune = true
		target.gear.slowImmune = true
	}
	var damage int64
	actionCount := 0
	for round := 1; round <= boss.Rounds; round++ {
		s.rounds = round
		if round > 1 {
			if nr := s.emit(-1); nr != nil {
				nr.NewRound = true
			}
		}
		for _, idx := range s.rollRoundOrder() {
			s.takeTurn(idx)
			s.gearResolveDeaths(idx)
			if s.overflow {
				return false, 0, 0, ErrActionOverflow
			}
			for _, a := range s.actions[actionCount:] {
				if a.Actor < 0 || a.Actor/SlotCount != 0 {
					continue
				}
				for _, t := range a.Targets {
					if t.Unit/SlotCount != 0 && t.HealthDelta+t.HealthFactionDelta < 0 {
						damage -= int64(t.HealthDelta + t.HealthFactionDelta)
					}
				}
			}
			actionCount = len(s.actions)
			credited := int(min(damage, int64(boss.Health)))
			if credited >= boss.Target || s.teamDead(0) || !target.alive {
				return credited >= boss.Target, round, credited, nil
			}
		}
	}
	return false, boss.Rounds, int(min(damage, int64(boss.Health))), nil
}

// LabConfigure clones a max-build combatant before applying a loadout, so concurrent
// comparisons never mutate shared hero templates. Stars are ranks 0–15.
func (d *Data) LabConfigure(base Combatant, items []string, stars int) (Combatant, error) {
 if base.built == nil || stars < 0 || stars > StarRankMax { return Combatant{}, fmt.Errorf("invalid build or star rank") }
 h := *base.built
 for i := 0; i < gearSlotCapacity; i++ { h.gear[i] = nil }
 if err := d.wearGear(&h, Unit{ID:h.def.id, Gear:items}); err != nil { return Combatant{}, err }
 if stars > 0 {
  bonus := StarBonusLevels(stars)
  for i := range h.stats { h.stats[i].maxLevel += bonus }
  h.level += bonus
  if p := d.consume[h.def.id]; p != nil { p.normalize(&h) }
 }
 return Combatant{&h}, nil
}
