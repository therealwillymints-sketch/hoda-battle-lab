package main

import (
	"encoding/json"
	"slices"
)

const counterArchiveLimit = 200

func counterKey(r Snapshot) string {
	c := r.Config
	cfg := struct {
		Version              string
		B                    Team
		Pool                 []int
		Copies               map[int]int
		Duplicates, Distinct bool
		Buff                 string
		PowerPct, HealthPct  int
	}{r.Version, c.B, c.Pool, c.Copies, c.Duplicates, c.Distinct, c.Buff, c.PowerPct, c.HealthPct}
	cfg.Pool = slices.Clone(cfg.Pool)
	slices.Sort(cfg.Pool)
	b, _ := json.Marshal(struct { Base any; GearA,GearB Loadout; StarsA,StarsB Stars; AutoA,AutoB,AttackOnly bool }{cfg,c.GearA,c.GearB,c.StarsA,c.StarsB,c.AutoA,c.AutoB,c.AttackOnly})
	return string(b)
}

func counterQuality(r Snapshot) int {
	if r.Status == "complete" && r.Reranking {
		return 3
	}
	if r.Reranking {
		return 2
	}
	if r.Status == "complete" {
		return 1
	}
	return 0
}

func betterCounter(a, b Snapshot) bool {
	x, y := counterQuality(a), counterQuality(b)
	if x != y {
		return x > y
	}
	return a.Done >= b.Done
}

func retainCounter(records []Record, next Record) []Record {
	key := counterKey(next.Snapshot)
	for i, old := range records {
		if counterKey(old.Snapshot) == key {
			if !betterCounter(next.Snapshot, old.Snapshot) {
				return records
			}
			records = append(slices.Clone(records[:i]), records[i+1:]...)
			break
		}
	}
	out := append([]Record{next}, records...)
	return out[:min(len(out), counterArchiveLimit)]
}

func countersFor(target Team) []Snapshot {
	records := append(slices.Clone(counterHistory), history...)
	best := make(map[string]Snapshot)
	keys := []string{}
	for _, r := range remapRecords(records) {
		if r.Config.Mode != "counter" || r.Config.B != target || len(r.Rows) == 0 {
			continue
		}
		key := counterKey(r)
		old, ok := best[key]
		if !ok {
			keys = append(keys, key)
		}
		if !ok || betterCounter(r, old) {
			best[key] = r
		}
	}
	out := make([]Snapshot, 0, len(keys))
	for _, key := range keys {
		out = append(out, best[key])
	}
	slices.SortStableFunc(out, func(a, b Snapshot) int {
		if a.Version == version && b.Version != version {
			return -1
		}
		if b.Version == version && a.Version != version {
			return 1
		}
		if a.Time > b.Time {
			return -1
		}
		if a.Time < b.Time {
			return 1
		}
		return 0
	})
	return out
}
