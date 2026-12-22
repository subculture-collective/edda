package srd521

import (
	"encoding/json"
	"errors"
	"strings"
)

// legacyLastLevel is the last level the first Fighter and Cleric records hold.
// Their own fields can't describe a subclass, so the next level moves the
// character onto the class record every other class uses.
var legacyLastLevel = map[string]int{"fighter": 2, "cleric": 1}

func isLegacyRecord(b *Build) bool {
	return b != nil && legacyLastLevel[b.Class] != 0 && b.Features == nil && b.Multiclass == nil && b.FeatSelection == nil && b.CreationChoices == nil &&
		(b.Class == "fighter" && b.Casting == nil || b.Class == "cleric" && b.Casting != nil && b.Casting.SpellCohort == nil && b.Casting.SpiritGuardians == nil)
}

// UpgradeLegacyRecord returns the stats with a first Fighter's or Cleric's
// record rewritten as a class record of the same level, and whether it
// changed. Scores, skills, worn armor, Hit Dice, saved Hit Points and spent
// uses stay. It writes nothing.
func UpgradeLegacyRecord(stats []byte, level int) ([]byte, bool, error) {
	var envelope struct {
		Build *Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &envelope) != nil || !isLegacyRecord(envelope.Build) || level != legacyLastLevel[envelope.Build.Class] {
		return stats, false, nil
	}
	b := envelope.Build
	var all, build map[string]json.RawMessage
	if err := json.Unmarshal(stats, &all); err != nil {
		return nil, false, err
	}
	if err := json.Unmarshal(all["srd521"], &build); err != nil {
		return nil, false, err
	}
	set := map[string]any{}
	f := &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true}
	background := recordBackground(stats, b.Class)
	f.GrantBackgroundFeat(background)
	switch b.Class {
	case "fighter":
		masteries, err := MasteryChoices(stats)
		if err != nil || b.Advancement == nil || !correctMasteryKinds(masteries, FighterMasteryWeapons(), 3) {
			return nil, false, errors.New("your saved Weapon Mastery choices can't be read, so this Fighter can't advance")
		}
		f.FighterChoices = &FighterChoices{Style: b.FightingStyle, Masteries: masteries}
		f.SecondWindSpent = 2 - b.SecondWind
		if b.ActionSurgeSpent {
			f.ActionSurgeSpent = 1
		}
		f.LastLongRest = b.LastFighterLongRest
		saved := *b.Advancement
		saved.Level = level
		set["advancement"] = saved
		for _, key := range []string{"action_surge_spent", "last_fighter_long_rest"} {
			delete(build, key)
		}
		set["fighting_style"], set["second_wind"] = "", 0
	case "cleric":
		c := b.Casting
		switch {
		case c.Choices == nil:
			return nil, false, errors.New("your saved spell choices can't be read, so this Cleric can't advance")
		case c.PendingCast != nil:
			return nil, false, errors.New("finish the spell you are casting before you advance")
		case c.Light != nil:
			return nil, false, errors.New("dismiss your Light before you advance")
		}
		cohort := &SpellCohortFixture{Profile: ClericCastProfile, Entitled: true}
		spellIDs := func(names ...string) (ids []string) {
			for _, name := range names {
				ids = append(ids, strings.ReplaceAll(strings.ToLower(name), " ", "-"))
			}
			return ids
		}
		cohort.Spells = append(spellIDs(c.Choices.Cantrips...), spellIDs(c.Choices.PreparedSpells...)...)
		// The Acolyte's Magic Initiate keeps its spells and its spent free cast.
		if background == "acolyte" {
			f.Feats = []SelectedFeat{{Grant: "background", Feat: magicInitiateFeat, Spells: &MagicInitiateChoice{List: "cleric", Ability: c.Choices.FeatAbility, Cantrips: spellIDs(c.Choices.FeatCantrips...), Spell: spellIDs(c.Choices.FeatSpell)[0], Used: c.Choices.FeatUses == 0}}}
		}
		f.DivineOrder = strings.ToLower(c.Choices.DivineOrder)
		if spent := FullCasterSlots(level)[0] - c.Slots; spent > 0 {
			f.SlotsSpent = []int{spent}
		}
		f.LastLongRest = c.LastLongRest
		set["casting"] = &CastingBuild{Verbal: c.Verbal, Somatic: c.Somatic, Focus: c.Focus, Concentration: c.Concentration, SpellCohort: cohort}
	}
	set["features"] = f
	for key, value := range set {
		raw, err := json.Marshal(value)
		if err != nil {
			return nil, false, err
		}
		build[key] = raw
	}
	raw, err := json.Marshal(build)
	if err != nil {
		return nil, false, err
	}
	all["srd521"] = raw
	upgraded, err := json.Marshal(all)
	return upgraded, err == nil, err
}

// legacyLevelChoices lists what the first Cleric record chooses at level 2.
func legacyLevelChoices(sheet *CharacterSheet, stats []byte, level, hp, maxHP, xp int) {
	upgraded, changed, err := UpgradeLegacyRecord(stats, level)
	if err != nil || !changed {
		return
	}
	if next, err := Project(upgraded, level, hp, maxHP, xp); err == nil {
		sheet.ClericLevelChoices = next.ClericLevelChoices
	}
}
