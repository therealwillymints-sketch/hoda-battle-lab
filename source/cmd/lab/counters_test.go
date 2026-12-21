package main

import (
	"reflect"
	"testing"
)

func TestCounterArchiveQuality(t *testing.T) {
	cfg := Config{Mode: "counter", B: Team{0, 1, 2, 3, 4}, Pool: []int{3, 2, 1, 0, 4}, Duplicates: true}
	first := Record{Snapshot: Snapshot{Config: cfg, Version: "a", Status: "complete", Reranking: true, Done: 100000, Rows: []Result{{Team: cfg.B, Battles: 100, Wins: 60}}}}
	records := retainCounter(nil, first)
	short := first
	short.Done = 2000
	short.Status = "stopped"
	short.Reranking = false
	records = retainCounter(records, short)
	if len(records) != 1 || records[0].Done != first.Done {
		t.Fatal("partial run replaced completed run")
	}
	long := first
	long.Done = 200000
	long.Config.Pool = []int{0, 1, 2, 3, 4}
	records = retainCounter(records, long)
	if len(records) != 1 || records[0].Done != 200000 {
		t.Fatal("larger search was not retained")
	}
	other := long
	other.Config.B = Team{1, 0, 2, 3, 4}
	records = retainCounter(records, other)
	if len(records) != 2 {
		t.Fatal("different formation was not retained")
	}
	other.Config.B = long.Config.B
	other.Config.Buff = "Red"
	other.Config.PowerPct = 100
	records = retainCounter(records, other)
	if len(records) != 3 {
		t.Fatal("different event bonus was not retained")
	}
}

func TestCounterLookupAndRemap(t *testing.T) {
	oldEngine, oldVersion, oldHistory, oldCounters := engine, version, history, counterHistory
	defer func() { engine, version, history, counterHistory = oldEngine, oldVersion, oldHistory, oldCounters }()
	engine = &Engine{Cards: []Card{{ID: "b"}, {ID: "a"}, {ID: "c"}, {ID: "d"}, {ID: "g", Giant: true}}}
	version = "new"
	cfg := Config{Mode: "counter", B: Team{0, 1, 2, 3, 4}, Pool: []int{0, 1, 2, 3, 4}}
	r := Record{Snapshot: Snapshot{Config: cfg, Version: "old", Status: "complete", Done: 100, Rows: []Result{{Team: cfg.B, Battles: 10, Wins: 7}}}, IDs: []string{"a", "b", "c", "d", "g"}}
	history = []Record{r}
	counterHistory = []Record{r}
	got := countersFor(Team{1, 0, 2, 3, 4})
	if len(got) != 1 || got[0].Version != "old" || !reflect.DeepEqual(got[0].Rows[0].Team, Team{1, 0, 2, 3, 4}) {
		t.Fatalf("unexpected remap: %+v", got)
	}
	if len(countersFor(Team{0, 1, 2, 3, 4})) != 0 {
		t.Fatal("matched a different formation")
	}
}
