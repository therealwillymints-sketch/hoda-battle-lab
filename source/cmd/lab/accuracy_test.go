package main

import (
	"crypto/sha256"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

var qaLoadOnce sync.Once
var qaEngine *Engine
var qaErr error
var qaDir = filepath.Join("..", "..", "internal", "catalog", "data")

func qaLoad(t testing.TB) *Engine {
	t.Helper()
	qaLoadOnce.Do(func() { qaEngine, qaErr = LoadEngine(qaDir) })
	if qaErr != nil {
		t.Fatal(qaErr)
	}
	return qaEngine
}

var qaTeams = []Team{{654, 500, 605, 534, 658}, {417, 342, 417, 459, 658}, {276, 276, 276, 276, 658}, {500, 534, 425, 311, 402}, {661, 605, 654, 500, 658}}

func TestArchivedDuelAgreement(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(qaDir, "hero_pool.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != "e2aa9158b1151fbd89d5a830a2dad6a5cba7245b9b554ac412feb0afde4d6f64" {
		t.Skip("requires the December 10 archive's hero pool")
	}
	e := qaLoad(t)
	for _, r := range [][4]int{{0, 1, 22, 16}, {0, 2, 0, 0}, {0, 3, 190, 173}, {0, 4, 152, 143}, {1, 2, 0, 0}, {1, 3, 242, 245}, {1, 4, 223, 208}, {2, 3, 256, 256}, {2, 4, 256, 256}, {3, 4, 45, 41}} {
		rng := rand.New(rand.NewSource(20261221))
		var at, df int
		for range 256 {
			seed := rng.Uint32()
			for side := range 2 {
				a, b := qaTeams[r[side]], qaTeams[r[1-side]]
				won, _, _, err := e.Fight(Config{Mode: "duel"}, a, b, seed)
				if err != nil {
					t.Fatal(err)
				}
				if side == 0 && won {
					at++
				}
				if side == 1 && !won {
					df++
				}
			}
		}
		if at != r[2] || df != r[3] {
			t.Errorf("teams %d vs %d got %d %d expected %d %d", r[0], r[1], at, df, r[2], r[3])
		}
	}
}

func TestBossProjectionBounds(t *testing.T) {
	e := qaLoad(t)
	lookup := map[string]int{}
	for i, c := range e.Cards {
		lookup[c.ID] = i
	}
	id := func(s string) int {
		v, ok := lookup["UNIT_"+s]
		if !ok {
			t.Fatalf("missing test hero %s", s)
		}
		return v
	}
	team := Team{id("REDLYRIUMIRONBULL"), id("SABOTEURMARIANHAWKE"), id("MOVRANTHEUNDER"), id("EMPRESSCELENE"), id("HAKKONWINTERSBREATH")}
	c := Config{Mode: "boss", Boss: id("GREATERRAGEDEMON"), HP: 1120029825, Power: 6192, Target: 6000000, Rounds: 10}
	for _, limit := range []int{1, 10} {
		c.Rounds = limit
		for _, immune := range []bool{false, true} {
			c.Immune = immune
			for i := 1; i <= 100; i++ {
				win, damage, rounds, err := e.Fight(c, team, Team{}, uint32(i))
				if err != nil || win != (damage >= c.Target) || damage < 0 || damage > c.HP || rounds < 1 || rounds > limit {
					t.Fatalf("bad boss result %t %d %d %v", win, damage, rounds, err)
				}
			}
		}
	}
	bad := team
	bad[4] = bad[1]
	if _, _, _, err := e.Fight(c, bad, Team{}, 1); err == nil {
		t.Fatal("accepted regular hero as giant")
	}
}

func BenchmarkLabDuel(b *testing.B) {
	e := qaLoad(b)
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		var seed uint32
		for pb.Next() {
			seed++
			if _, _, _, err := e.Fight(Config{Mode: "duel"}, qaTeams[0], qaTeams[1], seed); err != nil {
				b.Error(err)
				return
			}
		}
	})
}
