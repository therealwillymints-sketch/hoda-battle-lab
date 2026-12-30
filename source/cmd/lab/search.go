package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
)

func searchMix(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func searchParallel(n, workers int, fn func(int) error) error {
	var wg sync.WaitGroup
	workers = min(n, max(1, workers))
	failures := make([]error, workers)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				if v := recover(); v != nil {
					failures[w] = fmt.Errorf("battle failed: %v", v)
				}
			}()
			for i := w; i < n; i += workers {
				if err := fn(i); err != nil {
					failures[w] = err
					return
				}
			}
		}()
	}
	wg.Wait()
	for _, err := range failures {
		if err != nil {
			return err
		}
	}
	return nil
}

func allFormations(t Team) []Team {
	var out []Team
	var visit func(int)
	visit = func(i int) {
		if i == 4 {
			out = append(out, t)
			return
		}
		for j := i; j < 4; j++ {
			if slices.Contains(t[i:j], t[j]) {
				continue
			}
			t[i], t[j] = t[j], t[i]
			visit(i + 1)
			t[i], t[j] = t[j], t[i]
		}
	}
	visit(0)
	return out
}

type searchPool struct {
	regular, giants []int
	cap             map[int]int
}

func (p searchPool) legal(t Team) bool {
	if !slices.Contains(p.giants, t[4]) {
		return false
	}
	count := map[int]int{}
	for _, id := range t[:4] {
		count[id]++
		if count[id] > p.cap[id] {
			return false
		}
	}
	return true
}

func (p searchPool) repair(t Team, r *rand.Rand) Team {
	for i := 0; i < 4; i++ {
		fits := func(id int) bool {
			n := p.cap[id]
			for _, v := range t[:i] {
				if id == v {
					n--
				}
			}
			return n > 0
		}
		if !fits(t[i]) {
			start := r.IntN(len(p.regular))
			for j := range p.regular {
				id := p.regular[(start+j)%len(p.regular)]
				if fits(id) {
					t[i] = id
					break
				}
			}
		}
	}
	if !slices.Contains(p.giants, t[4]) {
		t[4] = p.giants[r.IntN(len(p.giants))]
	}
	return t
}

func (p searchPool) generate(r *rand.Rand, parents []Team) Team {
	t := Team{-1, -1, -1, -1, -1}
	if len(parents) > 0 && r.IntN(5) != 0 {
		t = parents[r.IntN(len(parents))]
		i, j := r.IntN(4), r.IntN(4)
		switch r.IntN(8) {
		case 0:
			t[i], t[j] = t[j], t[i]
		case 1:
			t[i] = t[j]
		case 2:
			t[4] = -1
		case 3:
			partner := parents[r.IntN(len(parents))]
			for k := range t {
				if r.IntN(2) == 1 {
					t[k] = partner[k]
				}
			}
		case 4:
			t[i], t[j] = -1, -1
		default:
			t[i] = -1
		}
	} else if r.IntN(5) == 0 {
		id := p.regular[r.IntN(len(p.regular))]
		for i := range 4 {
			t[i] = id
		}
	}
	return p.repair(t, r)
}

type Search struct {
	Config    Config
	Done      int
	Rows      []Result
	Finalists []Team
	Opponents []Team
	Tallies   []searchTally
	Reranking bool
}
type searchTally struct {
	Battles, Wins, Attack, Defense int
	Damage, WinRounds              int64
 AttackTrials, DefenseTrials int
}
type searchOutcome struct {
	win, reverse        bool
	damage, rounds, idx int
}

func makePool(c Config, cards []Card) (searchPool, error) {
	p := searchPool{cap: make(map[int]int)}
	room := 0
	seen := make(map[int]bool)
	for _, id := range c.Pool {
		if id < 0 || id >= len(cards) {
			return p, fmt.Errorf("invalid hero index %d", id)
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		n := 4
		if c.Copies != nil {
			n = min(n, c.Copies[id])
		}
		if n < 1 {
			continue
		}
		if cards[id].Giant {
			p.giants = append(p.giants, id)
			continue
		}
		if !c.Duplicates {
			n = 1
		}
		p.cap[id] = n
		room += n
		p.regular = append(p.regular, id)
	}
	if room < 4 || len(p.giants) == 0 {
		return p, fmt.Errorf("filters need four legal regular slots and at least one giant. Check rarity, ownership and duplicate limits")
	}
	return p, nil
}
func NewSearch(c Config, cards []Card) (*Search, error) {
	if c.Battles <= 0 || c.Workers < 1 || c.Workers > 256 {
		return nil, fmt.Errorf("invalid battle or worker count")
	}
	s := &Search{Config: c}
	check := func(t Team) error {
		for i, id := range t {
			if id < 0 || id >= len(cards) || cards[id].Giant != (i == 4) {
				return fmt.Errorf("invalid hero in slot %d", i+1)
			}
		}
		return nil
	}
	switch c.Mode {
	case "boss", "duel", "positions":
		if err := check(c.A); err != nil {
			return nil, err
		}
		if c.Mode == "boss" {
			if c.Boss < 0 || c.Boss >= len(cards) || c.HP <= 0 || c.Target <= 0 || c.Target > c.HP || c.Power < 0 || c.Rounds <= 0 {
				return nil, fmt.Errorf("check boss stats and damage target")
			}
		} else if err := check(c.B); err != nil {
			return nil, err
		}
		s.Finalists = []Team{c.A}
		if c.Mode == "positions" {
			s.Finalists = allFormations(c.A)
			if c.Battles < 2*len(s.Finalists) {
				return nil, fmt.Errorf("select at least %d battles for every formation in both directions", 2*len(s.Finalists))
			}
		}
	case "search", "counter", "boss_search":
		if c.Mode == "counter" {
			if err := check(c.B); err != nil {
				return nil, err
			}
		}
		if c.Mode == "boss_search" && (c.Boss < 0 || c.Boss >= len(cards) || c.HP <= 0 || c.Target <= 0 || c.Target > c.HP || c.Power < 0 || c.Rounds <= 0) {
			return nil, fmt.Errorf("check boss stats and damage target")
		}
		if _, err := makePool(c, cards); err != nil {
			return nil, err
		}
		if c.Mode == "search" && len(c.OppPool) > 0 {
			oc := c
			oc.Pool = c.OppPool
			oc.Copies = nil
			if _, err := makePool(oc, cards); err != nil {
				return nil, err
			}
		}
	default:
		return nil, fmt.Errorf("unknown simulation mode")
	}
	return s, nil
}

func searchRank(teams []Team, stats []searchTally, distinct, boss bool, attack ...bool) []Result {
	rows := make([]Result, 0, len(stats))
	for i, t := range stats {
		if t.Battles == 0 {
			continue
		}
		rows = append(rows, Result{Team: teams[i], Battles: t.Battles, Wins: t.Wins, Attack: t.Attack, Defense: t.Defense, AttackTrials:t.AttackTrials, DefenseTrials:t.DefenseTrials, Damage: float64(t.Damage) / float64(t.Battles), Rounds: float64(t.WinRounds) / float64(max(1, t.Wins))})
	}
	slices.SortStableFunc(rows, func(a, b Result) int {
		x, y := float64(a.Wins)/float64(a.Battles), float64(b.Wins)/float64(b.Battles)
		if x > y {
			return -1
		}
		if x < y {
			return 1
		}
		if boss {
			if a.Wins > 0 && b.Wins > 0 && a.Rounds != b.Rounds {
				if a.Rounds < b.Rounds {
					return -1
				}
				return 1
			}
			if a.Damage > b.Damage {
				return -1
			}
			if a.Damage < b.Damage {
				return 1
			}
		}
		return b.Battles - a.Battles
	})
	if len(attack)>0 && attack[0] && !boss {sortAttack(rows)}
 if distinct {
		used := map[int]bool{}
		var filtered []Result
		for _, row := range rows {
			ok := true
			for _, id := range row.Team[:4] {
				if used[id] {
					ok = false
				}
			}
			if ok {
				filtered = append(filtered, row)
				for _, id := range row.Team[:4] {
					used[id] = true
				}
			}
		}
		rows = filtered
	}
	return rows[:min(50, len(rows))]
}

func (s *Search) Step(e *Engine) error {
	c := s.Config
	if s.Done >= c.Battles {
		return nil
	}
	batch := min(1024, c.Battles-s.Done)
	boss := c.Mode == "boss" || c.Mode == "boss_search"
	evolving := c.Mode == "search" || c.Mode == "counter" || c.Mode == "boss_search"
	split := c.Battles
	if evolving && c.Battles >= 2048 {
		split = (c.Battles * 3 / 4) &^ 1
	}
	fresh := evolving && s.Done < split
	rerank := evolving && !fresh
	teams, panel := s.Finalists, s.Opponents
	tally := s.Tallies
	base := s.Done
	if evolving {
		p, err := makePool(c, e.Cards)
		if err != nil {
			return err
		}
		r := rand.New(rand.NewPCG(uint64(c.Seed), uint64(s.Done)))
		op := p
		if c.Mode == "search" && len(c.OppPool) > 0 {
			oc := c
			oc.Pool = c.OppPool
			oc.Copies = nil
			op, err = makePool(oc, e.Cards)
			if err != nil {
				return err
			}
		}
		presets := make([]Team, 0, len(e.presets))
		opponents := make([]Team, 0, len(e.presets))
		for _, t := range e.presets {
			if p.legal(t) {
				presets = append(presets, t)
			}
			if op.legal(t) {
				opponents = append(opponents, t)
			}
		}
		if fresh {
			batch = min(batch, split-s.Done)
			if left := split - s.Done - batch; left > 0 && left < 512 {
				batch = (batch + left) / 4 * 2
			}
			size := min(48, max(1, batch/24))
			teams = nil
			parents := make([]Team, 0, 10)
			for _, row := range s.Rows[:min(len(s.Rows), min(10, size))] {
				parents = append(parents, row.Team)
			}
			teams = append(teams, parents...)
			if s.Done == 0 && p.legal(c.A) {
				teams = append(teams, c.A)
			}
			if len(presets) > 0 {
				start := r.IntN(len(presets))
				for k := 0; k < min(len(presets), size/4); k++ {
					t := presets[(start+k)%len(presets)]
					if !slices.Contains(teams, t) {
						teams = append(teams, t)
					}
				}
			}
			for tries := 0; tries < size*12 && len(teams) < size; tries++ {
				t := p.generate(r, parents)
				if !slices.Contains(teams, t) {
					teams = append(teams, t)
				}
			}
			panel = nil
			if c.Mode == "search" {
				panel = append(panel, parents[:min(len(parents), 4)]...)
				if len(opponents) > 0 {
					start := r.IntN(len(opponents))
					for k := 0; k < min(len(opponents), 8); k++ {
						panel = append(panel, opponents[(start+k)%len(opponents)])
					}
				}
				for len(panel) < 16 {
					panel = append(panel, op.generate(r, nil))
				}
			}
			tally = nil
			base = 0
		} else {
			base -= split
			if !s.Reranking {
				teams = nil
				for _, row := range s.Rows {
					teams = append(teams, row.Team)
				}
				panel = nil
				if c.Mode == "search" {
					panel = append(panel, teams...)
					for _, t := range opponents {
						if !slices.Contains(panel, t) {
							panel = append(panel, t)
						}
					}
					for k := 0; k < 8; k++ {
						panel = append(panel, op.generate(r, nil))
					}
				}
				tally = nil
			}
		}
	}
	if len(teams) == 0 {
		return fmt.Errorf("no valid candidates")
	}
	if len(tally) == 0 {
		tally = make([]searchTally, len(teams))
	}
	outcomes := make([]searchOutcome, batch)
	seedStart := uint64(c.Seed)
	if fresh {
		seedStart = searchMix(seedStart + uint64(s.Done))
	} else if rerank {
		seedStart = searchMix(seedStart ^ 0xa071ab1e)
	}
	err := searchParallel(batch, c.Workers, func(i int) error {
		index := base + i
		if !boss {
			index /= 2
		}
		ti := index % len(teams)
		k := index / len(teams)
		seed := uint32(searchMix(seedStart + uint64(k)))
		a, b := teams[ti], c.B
		if len(panel) > 0 {
			b = panel[k%len(panel)]
		}
		reverse := !boss && (base+i)%2 == 1
		if reverse {
			a, b = b, a
		}
  cfg := c
  if reverse { cfg.GearA,cfg.GearB = c.GearB,c.GearA; cfg.StarsA,cfg.StarsB = c.StarsB,c.StarsA; cfg.AutoA,cfg.AutoB=c.AutoB,c.AutoA }
		win, damage, rounds, err := e.Fight(cfg, a, b, seed)
		if err != nil {
			return err
		}
		outcomes[i] = searchOutcome{win: win != reverse, reverse: reverse, damage: damage, rounds: rounds, idx: ti}
		return nil
	})
	if err != nil {
		return err
	}
	for _, v := range outcomes {
		t := &tally[v.idx]
		t.Battles++
 if v.reverse { t.DefenseTrials++ } else { t.AttackTrials++ }
		t.Damage += int64(v.damage)
		if v.win {
			t.Wins++
			t.WinRounds += int64(v.rounds)
			if v.reverse {
				t.Defense++
			} else {
				t.Attack++
			}
		}
	}
	s.Tallies = tally
	s.Finalists = teams
	s.Opponents = panel
	s.Reranking = rerank
	s.Rows = searchRank(teams, tally, evolving && c.Distinct, boss,c.AttackOnly)
	s.Done += batch
	return nil
}
