package srd521

import "strings"

const (
	FeatureDragonCompanion = "dragon-companion"
	DragonCompanionsKey    = "srd521_dragon_companions"
	DragonCompanionSeconds = 60
)

func DragonCompanionSource() string {
	subclass, _ := classSubclass("sorcerer")
	return subclass.FeatureSourceID(FeatureDragonCompanion)
}

func HasDragonCompanion(b *Build, level int) bool {
	return isSorcererCaster(b) && hasDraconicFeature(level, b.subclassOf("sorcerer"), FeatureDragonCompanion)
}

// DragonCast keeps the slot decision independent of the duration decision.
// Both are fixed in the entry before the caster begins casting.
type DragonCast struct {
	Free, Brief        bool
	Resistance, Breath string
}

// DragonCompanion is one live casting without Concentration, kept in its caster's stats
// (DragonCompanionsKey) under the casting's ID: what the caster chose, and until when.
type DragonCompanion struct {
	Choice    string `json:"choice"`
	ExpiresAt int    `json:"expires_at"`
}

func ParseDragonCast(choice string) (DragonCast, bool) {
	choice, free := strings.CutPrefix(choice, "free-")
	choice, brief := strings.CutPrefix(choice, "brief-")
	resistance, breath, ok := SummonDragonChoice(choice)
	return DragonCast{Free: free, Brief: brief, Resistance: resistance, Breath: breath}, ok
}

func dragonCompanionChoices() []SpellChoice {
	ordinary := SummonDragonChoices()
	out := make([]SpellChoice, 0, 4*len(ordinary))
	for _, c := range ordinary {
		out = append(out, c,
			SpellChoice{ID: "brief-" + c.ID, Label: c.Label + " (slot, 1 minute without Concentration)"},
			SpellChoice{ID: "free-" + c.ID, Label: c.Label + " (free, 1 hour with Concentration)", Slotless: true},
			SpellChoice{ID: "free-brief-" + c.ID, Label: c.Label + " (free, 1 minute without Concentration)", Slotless: true})
	}
	return out
}
