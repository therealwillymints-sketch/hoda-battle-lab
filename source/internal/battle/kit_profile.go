package battle

type KitProfile struct {
	ID                string `json:"id"`
	Level             int    `json:"level"`
	Tier              string `json:"tier"`
	Power             int    `json:"power"`
	Health            int    `json:"health"`
	PvpPower          int    `json:"pvp_power"`
	PvpHealth         int    `json:"pvp_health"`
	FortifyPower      int    `json:"fortify_power"`
	FortifyHealth     int    `json:"fortify_health"`
	BaseCritChance    int    `json:"base_crit_chance"`
	AbilityPotencyCut int    `json:"ability_potency_cut"`
	PassivePotencyCut int    `json:"passive_potency_cut"`
	HasCombatRecipe   bool   `json:"has_combat_recipe"`
}

func (d *Data) KitProfile(c Combatant) KitProfile {
	h := c.built
	power, health := h.statPower(), h.statHealth()
	pvpPower, pvpHealth := d.statBudget.apply(h, power, health)
	return KitProfile{
		ID: h.def.id, Level: h.level, Tier: h.tier.String(),
		Power: power, Health: health, PvpPower: pvpPower, PvpHealth: pvpHealth,
		FortifyPower: h.fortifyPower, FortifyHealth: h.fortifyHealth,
		BaseCritChance:    h.critChance,
		AbilityPotencyCut: d.statBudget.potencyCutPct(h),
		PassivePotencyCut: d.statBudget.passiveCutPct(h),
		HasCombatRecipe:   h.recipe != nil,
	}
}
