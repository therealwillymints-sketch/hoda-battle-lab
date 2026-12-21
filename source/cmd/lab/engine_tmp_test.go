package main

import (
	"fmt"
	"testing"
)

func TestLabEngineWrapper(t *testing.T) {
	for _, dir := range []string{"../../internal/catalog/data"} {
		e, err := LoadEngine(dir)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Println(dir, len(e.Cards))
		ids := map[string]int{}
		for i, c := range e.Cards {
			ids[c.ID] = i
		}
		a := Team{ids["UNIT_TRANQUILMADDOX"], ids["UNIT_REDLYRIUMIRONBULL"], ids["UNIT_MOVRANTHEUNDER"], ids["UNIT_EMPRESSCELENE"], ids["UNIT_HAKKONWINTERSBREATH"]}
		b := Team{ids["UNIT_DIVINEVIVIENNE"], ids["UNIT_IRONBULL"], ids["UNIT_DIVINEVIVIENNE"], ids["UNIT_SPIRITOFCOLE"], ids["UNIT_SUNDERMOUNTVARTERRAL"]}
		x, _ := e.lineup(a)
		y, _ := e.lineup(b)
		var hits int
		for i := 1; i <= 100; i++ {
			seed := uint32(i) * 2654435761
			win, _, _, err := e.Fight(Config{}, a, b, seed)
			w, err2 := e.data.Duel(x, y, seed)
			if err != nil || err2 != nil || win != w {
				t.Fatalf("mismatch %v %v %v %v", win, w, err, err2)
			}
			ok, d, r, err := e.Fight(Config{Mode: "boss", HP: 1120029825, Power: 6192, Target: 6000000, Rounds: 10, Boss: ids["UNIT_GREATERRAGEDEMON"]}, a, Team{}, seed)
			if err != nil || ok != (d >= 6000000) || r < 1 || r > 10 {
				t.Fatal(ok, d, r, err)
			}
			if ok {
				hits++
			}
		}
		fmt.Println("hits", hits)
	}
}
