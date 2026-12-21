package main

type Team [5]int
type Card struct {
	ID, Name, Rarity, Faction, Ability string
	Giant, Screened                    bool
	Groups                             []string
}
type Config struct {
	Mode                            string
	A, B                            Team
	Pool, OppPool                   []int
	Copies                          map[int]int
	Duplicates, Distinct            bool
	Battles, Workers, Seed          int
	Boss, HP, Power, Target, Rounds int
	Immune                          bool
	Buff                            string
	PowerPct, HealthPct             int
}
type Result struct {
	Team                           Team
	Battles, Wins, Attack, Defense int
	Damage, Rounds                 float64
}
