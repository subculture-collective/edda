package srd521

// Guardian of Faith (SRD 5.2.1 PDF p. 137; adapted, see Attribution;
// docs/spell-cohort.md). The guardian is not a creature: it has no Hit Points,
// Armor Class or attacks. It is the caster's saved effect, with a running
// total of the damage it has dealt.
const (
	GuardianOfFaithSpell = "guardian-of-faith"

	// GuardianKey holds the saved guardian in the caster's stats.
	// GuardianSceneKey and GuardianSceneProfile name the GM's trusted ruling,
	// also in the caster's stats, of the space it takes and who is near it.
	GuardianKey          = "srd521_guardian_of_faith"
	GuardianProfile      = "guardian-of-faith-v1"
	GuardianSceneKey     = "srd521_guardian_scene"
	GuardianSceneProfile = "guardian-scene-v1"

	GuardianRangeFeet = 30
	GuardianReachFeet = 10
	GuardianSeconds   = 8 * 3600
	GuardianDamage    = 20
	// GuardianLimit is the total damage after which it vanishes.
	GuardianLimit = 60
)

// Guardian is the caster's live guardian.
type Guardian struct {
	Profile    string `json:"profile"`
	CastID     string `json:"cast_id"`
	LocationID string `json:"location_id"`
	Slot       int    `json:"slot"`
	StartedAt  int    `json:"started_at"`
	ExpiresAt  int    `json:"expires_at"`
	Dealt      int    `json:"dealt"`
	// ItemDC is the save DC of the item it was cast from.
	ItemDC int `json:"item_dc,omitempty"`
}

// Live reports a guardian that stands at location at now.
func (g *Guardian) Live(location string, now int) bool {
	return g != nil && g.Profile == GuardianProfile && g.CastID != "" && g.LocationID == location && g.ExpiresAt-g.StartedAt == GuardianSeconds &&
		g.StartedAt <= now && now < g.ExpiresAt && g.Dealt >= 0 && g.Dealt < GuardianLimit
}

// GuardianStrike is the Radiant damage after the Dexterity saving throw: 20,
// or half on a success. The last strike is not cut to the remaining total.
func GuardianStrike(saved bool) int {
	if saved {
		return GuardianDamage / 2
	}
	return GuardianDamage
}

var guardianSpells = []CohortSpell{{ID: GuardianOfFaithSpell, Label: "Guardian of Faith", Level: 4, Casting: CastingAction, RangeFeet: GuardianRangeFeet}}
