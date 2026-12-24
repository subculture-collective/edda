package srd521

// Spells of the class lists that earlier waves left out, continued.

// list2Spells are this wave's spells: a cantrip that lights an object, and the
// wards of wards.go.
var list2Spells = []CohortSpell{
	{ID: LightSpell, Label: "Light", Casting: CastingAction, RangeFeet: 5, MaterialText: "a firefly or phosphorescent moss"},
	{ID: ForesightSpell, Label: "Foresight", Level: 9, Casting: CastingMinute, RangeFeet: 5, Somatic: true, MaterialText: "a hummingbird feather"},
	{ID: MindBlankSpell, Label: "Mind Blank", Level: 8, Casting: CastingAction, RangeFeet: 5, Somatic: true},
	{ID: SanctuarySpell, Label: "Sanctuary", Level: 1, Casting: CastingBonusAction, RangeFeet: SanctuaryFeet, Somatic: true, MaterialText: "a shard of glass from a mirror"},
	{ID: HeroesFeastSpell, Label: "Heroes' Feast", Level: 6, Casting: CastingTenMinutes, Somatic: true, MaterialText: "a gem-encrusted bowl worth 1,000+ GP, consumed", Costly: true, MaxTargets: HeroesFeastGuests},
	{ID: HolyAuraSpell, Label: "Holy Aura", Level: 8, Casting: CastingAction, Concentration: HolyAuraSeconds, Somatic: true, MaterialText: "a reliquary worth 1,000+ GP, retained", Costly: true},
}
