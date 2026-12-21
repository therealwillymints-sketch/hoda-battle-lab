package battle

import "fmt"

type Combatant struct{ built *hero }

func (d *Data) MaxCombatant(id, tier string, slot int, ascend bool, donors []FortifyChild) (Combatant, error) {
	u := Unit{ID: id, Tier: tier, Slot: slot, Level: 1000, ConsumeXP: 1 << 50, Ascended: ascend}
	h, err := d.buildHero(u, true)
	if err != nil {
		return Combatant{}, err
	}
	arch := d.consume[h.def.dataID()].archetype
	profile := d.consume[h.def.dataID()]
	for i := range min(FortifySlotCount, profile.unlockedTotal(levelForXP(profile.consumeTable, h.consumeXP), 2)) {
		best := -1
		var choice FortifyChild
		for _, child := range donors {
			child.Slot = i
			b, e := d.fortifyBonus(h, arch, child)
			if e != nil {
				return Combatant{}, e
			}
			if b.total() > best {
				best = b.total()
				choice = child
			}
		}
		if best < 0 {
			return Combatant{}, fmt.Errorf("missing donor")
		}
		u.Fortify = append(u.Fortify, choice)
	}
	h, err = d.buildHero(u, true)
	return Combatant{h}, err
}

func (d *Data) Duel(a, b [5]Combatant, seed uint32) (bool, error) {
	var player, enemy side
	for i := range a {
		player.heroes[i] = a[i].built
		enemy.heroes[i] = b[i].built
	}
	s := sim{}
	s.useStatBudget(d.statBudget)
	err := s.run(&player, &enemy, nil, seed)
	return s.playerWon, err
}
