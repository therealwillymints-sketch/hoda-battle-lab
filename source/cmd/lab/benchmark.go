package main

import (
	"fmt"
	"runtime"
	"time"
)

func runBenchmark(e *Engine) error {
	lookup := map[string]int{}
	for i, c := range e.Cards {
		lookup[c.ID] = i
	}
	resolve := func(ids [5]string) (Team, error) {
		var t Team
		for i, id := range ids {
			n, ok := lookup["UNIT_"+id]
			if !ok {
				return t, fmt.Errorf("benchmark hero %s absent", id)
			}
			t[i] = n
		}
		return t, nil
	}
	a, err := resolve([5]string{"REDLYRIUMIRONBULL", "SABOTEURMARIANHAWKE", "MOVRANTHEUNDER", "EMPRESSCELENE", "HAKKONWINTERSBREATH"})
	if err != nil {
		return err
	}
	b, err := resolve([5]string{"REDLYRIUMBARTRAND", "TRANQUILMADDOX", "REDLYRIUMIRONBULL", "SABOTEURMARIANHAWKE", "SUNDERMOUNTVARTERRAL"})
	if err != nil {
		return err
	}
	fmt.Printf("Local CPU benchmark — %s — %d logical CPUs\n\n", runtime.GOARCH, runtime.NumCPU())
	seen := map[int]bool{}
	for _, workers := range []int{1, min(8, runtime.NumCPU()), min(16, runtime.NumCPU()), runtime.NumCPU()} {
		if seen[workers] {
			continue
		}
		seen[workers] = true
		cfg := Config{Mode: "duel", A: a, B: b, Battles: 50000, Workers: workers, Seed: 20261221}
		s, err := NewSearch(cfg, e.Cards)
		if err != nil {
			return err
		}
		start := time.Now()
		for s.Done < cfg.Battles {
			if err = s.Step(e); err != nil {
				return err
			}
		}
		seconds := time.Since(start).Seconds()
		fmt.Printf("%2d workers: %6.0f battles/sec | %.2fs for %d battles | %.1fs projected per million | %d wins\n", workers, float64(s.Done)/seconds, seconds, s.Done, seconds*1000000/float64(s.Done), s.Rows[0].Wins)
	}
	fmt.Println("\nActual throughput depends on team abilities and battle duration.")
	return nil
}
