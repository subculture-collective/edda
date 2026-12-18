package srd521

import "fmt"

// Healing Word, Power Word Heal and Power Word Kill (SRD 5.2.1 PDF pp. 154 and
// 156; adapted, see Attribution): three Bard spells the cohort casts through
// the same preview and confirmation path. Each has a Verbal component only.
// Words of Creation (Bard level 20) always prepares the last two.
const (
	HealingWordSpell   = "healing-word"
	PowerWordHealSpell = "power-word-heal"
	PowerWordKillSpell = "power-word-kill"

	// FeatureWordsOfCreation is the Bard's level 20 feature.
	FeatureWordsOfCreation = "words-of-creation"
	// WordsOfCreationLevel is the Bard level that always prepares both spells.
	WordsOfCreationLevel = 20

	wordsOfCreationSource = prefix + "bard/words-of-creation"
	WordsOfCreationSource = wordsOfCreationSource

	// PowerWordKillThreshold is the most Hit Points a creature can have and
	// die outright; one with more takes PowerWordKillDice d12s of Psychic damage.
	PowerWordKillThreshold = 100
	PowerWordKillDice      = 12
	// PowerWordHealAll is the healing Power Word Heal offers: every Hit Point
	// the target lacks, which the shared healing path clamps to its maximum.
	PowerWordHealAll = 1 << 20
)

// PowerWordHealConditions are the conditions Power Word Heal ends on its target.
var PowerWordHealConditions = []string{ConditionCharmed, ConditionFrightened, ConditionParalyzed, ConditionPoisoned, ConditionStunned}

// PowerWordHealStand is Power Word Heal's option that has a Prone target spend
// its own Reaction to stand up. Standing is never automatic.
const PowerWordHealStand = "stand"

// PowerWordHealSource is the trusted source of Power Word Heal's ending.
const PowerWordHealSource = prefix + "spells/power-word-heal"

// bardCohortSpells are the Bard spells' casting contracts.
var bardCohortSpells = []CohortSpell{
	{ID: HealingWordSpell, Label: "Healing Word", Level: 1, Casting: CastingBonusAction, RangeFeet: 60},
	{ID: PowerWordHealSpell, Label: "Power Word Heal", Level: 9, Casting: CastingAction, RangeFeet: 60},
	{ID: PowerWordKillSpell, Label: "Power Word Kill", Level: 9, Casting: CastingAction, RangeFeet: 60},
}

// HealingWordRoll rolls 2d4, plus 1d4 for each slot level above one, plus the
// casting modifier.
func HealingWordRoll(slot, modifier int, dice Dice) ([]int, int, error) {
	if slot < 1 || slot > 9 {
		return nil, 0, fmt.Errorf("Healing Word takes a level 1 or higher slot")
	}
	rolls, total, err := RollCohortDice(2+slot-1, 4, dice)
	return rolls, max(0, total+modifier), err
}

// PowerWordKillKills reports whether a creature with hp Hit Points dies
// outright; one with more takes the damage instead.
func PowerWordKillKills(hp int) bool { return hp <= PowerWordKillThreshold }
