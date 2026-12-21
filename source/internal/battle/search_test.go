package battle

import "testing"

func TestSearchDuelReproducesRecordedPVPWinners(t *testing.T) {
	d := loadTestData(t)
	count := 0
	for _, record := range loadCorpus(t).Battles {
		if !record.StatBudget || record.Changer != nil || !record.Enemy.HeroBuilds || len(record.Player.Runes)+len(record.Enemy.Runes) > 0 || record.Player.Renown != nil || record.Enemy.Renown != nil {
			continue
		}
		var a, b [5]Combatant
		for i, side := range []Side{record.Player, record.Enemy} {
			for _, u := range side.Units {
				h, e := d.buildHero(u, true)
				if e != nil {
					t.Fatal(e)
				}
				if i == 0 {
					a[u.Slot] = Combatant{h}
				} else {
					b[u.Slot] = Combatant{h}
				}
			}
		}
		w, e := d.Duel(a, b, record.Seed)
		if e != nil || w != record.Won {
			t.Fatalf("%s: %v %v", record.Name, w, e)
		}
		count++
	}
	if count == 0 {
		for _, record := range loadCorpus(t).Battles {
			if !record.StatBudget || !record.Enemy.HeroBuilds {
				continue
			}
			r := record.Replay
			r.Player.Runes = nil
			r.Enemy.Runes = nil
			r.Changer = nil
			r.Player.Renown = nil
			r.Enemy.Renown = nil
			expected, e := d.Run(r)
			if e != nil {
				t.Fatal(e)
			}
			var sides [2][5]Combatant
			for i, s := range []Side{r.Player, r.Enemy} {
				for _, u := range s.Units {
					h, e := d.buildHero(u, true)
					if e != nil {
						t.Fatal(e)
					}
					sides[i][u.Slot] = Combatant{h}
				}
			}
			won, e := d.Duel(sides[0], sides[1], r.Seed)
			if e != nil || won != expected.Won {
				t.Fatal(record.Name)
			}
			count++
		}
	}
	if count == 0 {
		t.Fatal("no replay cases")
	}
	t.Logf("%d matching PvP replay cases", count)
}
