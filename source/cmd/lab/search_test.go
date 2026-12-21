package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestLabSearchPermutations(t *testing.T) {
	for _, v := range []struct {
		team Team
		n    int
	}{{Team{0, 1, 2, 3, 4}, 24}, {Team{1, 1, 2, 2, 5}, 6}, {Team{1, 1, 1, 1, 4}, 1}} {
		rows := allFormations(v.team)
		if len(rows) != v.n {
			t.Fatal(rows)
		}
		for _, r := range rows {
			if r[4] != v.team[4] {
				t.Fatal(r)
			}
		}
	}
}
func TestLabSearchResume(t *testing.T) {
	e, err := LoadEngine("../../internal/catalog/data")
	if err != nil {
		t.Fatal(err)
	}
	c := Config{Mode: "search", Battles: 2583, Workers: 1, Seed: 87654, Copies: map[int]int{}, Duplicates: true}
	var m, n int
	for id, h := range e.Cards {
		if h.Giant && n < 3 {
			n++
		} else if !h.Giant && m < 25 {
			m++
		} else {
			continue
		}
		c.Pool = append(c.Pool, id)
		c.Copies[id] = 1
	}
	s, err := NewSearch(c, e.Cards)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Step(e); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var resumed Search
	if err := json.Unmarshal(raw, &resumed); err != nil {
		t.Fatal(err)
	}
	resumed.Config.Workers = 5
	for s.Done < c.Battles {
		if err := s.Step(e); err != nil {
			t.Fatal(err)
		}
		if err := resumed.Step(e); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(s.Rows, resumed.Rows) {
			t.Fatal("inconsistent resume or thread count")
		}
	}
	if s.Done != c.Battles || len(s.Rows) == 0 || !s.Reranking {
		t.Fatal("budget or leaderboard")
	}
	for _, r := range s.Rows {
		used := map[int]int{}
		for i, id := range r.Team {
			used[id]++
			if used[id] > c.Copies[id] || e.Cards[id].Giant != (i == 4) {
				t.Fatal(r)
			}
		}
		if r.Wins != r.Attack+r.Defense || r.Wins > r.Battles {
			t.Fatal(r)
		}
	}
}

func TestBossSearch(t *testing.T) {
	e := qaLoad(t)
	lookup := map[string]int{}
	for i, h := range e.Cards {
		lookup[h.ID] = i
	}
	c := Config{Mode: "boss_search", Battles: 4096, Workers: 4, Seed: 777, Boss: lookup["UNIT_GREATERRAGEDEMON"], HP: 1120029825, Power: 6192, Target: 6000000, Rounds: 10, Duplicates: true}
	for _, id := range []string{"REDLYRIUMIRONBULL", "SABOTEURMARIANHAWKE", "IRONBULL", "SPIRITOFCOLE", "DIVINEVIVIENNE", "HAKKONWINTERSBREATH", "SUNDERMOUNTVARTERRAL"} {
		c.Pool = append(c.Pool, lookup["UNIT_"+id])
	}
	s, err := NewSearch(c, e.Cards)
	if err != nil {
		t.Fatal(err)
	}
	for s.Done < c.Battles {
		if err = s.Step(e); err != nil {
			t.Fatal(err)
		}
	}
	if !s.Reranking || len(s.Rows) == 0 || s.Rows[0].Wins == 0 {
		t.Fatal(s.Rows)
	}
	for _, r := range s.Rows {
		if r.Wins > r.Battles || r.Defense != 0 || r.Damage > float64(c.HP) || r.Rounds > 10 {
			t.Fatal(r)
		}
	}
}
