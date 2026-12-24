package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func init() {
	for id, text := range map[string]string{
		srd521.FalseLifeSpell:            "Self: gain 2d4 + 4 Temporary Hit Points, 5 more for each slot level above 1. They don't add to a pool you already have: you then choose which pool to keep. Healing can't restore them, and they last until spent or until you finish a Long Rest.",
		srd521.MageArmorSpell:            "A willing creature you touch that wears no armor has a base Armor Class of 13 plus its Dexterity modifier for 8 hours. Donning armor ends the spell. A Shield still adds. Edda’s limit: yourself and your own characters.",
		srd521.InvisibilitySpell:         "A creature you touch (one more for each slot level above 2) is Invisible for up to 1 hour of concentration. The spell ends on a target right after it makes an attack roll, deals damage or casts a spell. Edda’s limit: yourself and your own characters.",
		srd521.GreaterInvisibilitySpell:  "A creature you touch is Invisible for up to 1 minute of concentration. Attacking or casting doesn't end it. Edda’s limit: yourself and your own characters.",
		srd521.ProtectionFromPoisonSpell: "A creature you touch, for 1 hour: the Poisoned condition on it ends, and it has Advantage on saving throws to avoid or end the Poisoned condition and Resistance to Poison damage. Other conditions stay. Edda’s limit: yourself and your own characters.",
		srd521.FlySpell:                  "A willing creature you touch (one more for each slot level above 3) has a Fly Speed of 60 feet and can hover for up to 10 minutes of concentration. A declared altitude triggers a fall when the last source of flight ends. Edda’s limit: yourself and your own characters.",
		srd521.GaseousFormSpell:          "A willing creature you touch (one more for each slot level above 3) is a cloud of mist, with everything it wears and carries, for up to 1 hour of concentration. It only moves with a Fly Speed of 10 feet and can hover. It has Resistance to Bludgeoning, Piercing and Slashing damage, Immunity to Prone and Advantage on Strength, Dexterity and Constitution saving throws. It can't talk, use or drop objects, attack or cast spells. The spell ends on a creature that drops to 0 Hit Points or takes a Magic action to end it. Edda’s limit: yourself and your own characters.",
		srd521.EnlargeReduceSpell:        "Enlarge or Reduce one visible character of verified size within 30 feet for 1 minute of concentration. Enlarge grants Strength Advantage and +1d4 physical hit damage; Reduce imposes Strength Disadvantage and −1d4 physical hit damage (minimum 1). An explicitly unwilling co-owned character makes a Constitution save against Reduce; success has no effect. Willing creatures make no save. Unsupported NPC and object targets remain unavailable. Edda’s limit: yourself and your own characters.",
		srd521.AlterSelfSpell:            "Self only, V/S, concentration up to one hour. Choose one form: a cosmetic same-size, same-basic-shape appearance with unchanged statistics; underwater breathing and a Swim Speed equal to Speed; or claws, fangs, horns, or hooves that make Unarmed Strikes use the spellcasting ability, 1d6, and the stated damage type. Change form with a later Magic action without a slot.",
	} {
		cohortRules[id] = text
	}
}

// prepareBuff offers a buff spell's targets: the caster, and the owner's other
// living characters within touch. Mage Armor offers only those that wear no
// armor, and Fly, Gaseous Form and Spider Climb only willing ones.
func prepareBuff(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, slot, rangeFeet int, lock bool) (string, error) {
	spell := plan.Spell
	self := CohortTarget{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}
	plan.MaxTargets = srd521.BuffTargets(spell.ID, slot)
	// Armor of Shadows casts Mage Armor, and One with Shadows Invisibility, on
	// the Warlock itself only.
	if spell.ID == srd521.FalseLifeSpell || plan.Choice == srd521.CohortShadows || plan.Choice == srd521.CohortOneShadows {
		if spell.ID != srd521.MageArmorSpell || srd521.WearsNoArmor(self.Raw) {
			plan.Targets = []CohortTarget{self}
		}
		return "", nil
	}
	willing := srd521.FlightSpell(spell.ID) || spell.ID == srd521.SpiderClimbSpell || spell.ID == srd521.MageArmorSpell || spell.ID == srd521.EnlargeReduceSpell && plan.Choice != srd521.ReduceChoice
	found, err := readCohortCharacters(ctx, database, campaign, pc, cohortNeeds{rangeFeet: rangeFeet, willing: willing, visible: spell.ID == srd521.EnlargeReduceSpell}, lock)
	if err != nil {
		return "", err
	}
	for _, t := range append([]CohortTarget{self}, found...) {
		if spell.ID == srd521.EnlargeReduceSpell && plan.Choice == srd521.ReduceChoice && t.Kind == "character" {
			var stored map[string]json.RawMessage
			if json.Unmarshal(t.Raw, &stored) != nil {
				continue
			}
			facts, ok := parseSpellTarget(stored[spellTargetKey], pc.ID, pc.CurrentLocationID, false)
			if !ok || facts.Willing == nil {
				continue
			}
			t.ResizeUnwilling = !*facts.Willing
		}
		_, resizes := srd521.ResizedCreature(srd521.CharacterSize(t.Raw), plan.Choice)
		if t.HP > 0 && (spell.ID != srd521.MageArmorSpell || srd521.WearsNoArmor(t.Raw)) && (spell.ID != srd521.EnlargeReduceSpell || resizes) {
			plan.Targets = append(plan.Targets, t)
		}
	}
	return "", nil
}

// ReadTempHP reads a character's pool of Temporary Hit Points. A creature that
// is not a character has none.
func ReadTempHP(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID) (*srd521.TempHP, error) {
	var stats []byte
	if err := database.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, actor, campaign).Scan(&stats); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return srd521.DecodeTempHP(stats)
}

// ReadTempHPOffer reads a character's grant waiting for a keep-or-replace
// choice. A creature that is not a character has none.
func ReadTempHPOffer(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID) (*srd521.TempHP, error) {
	var stats []byte
	if err := database.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, actor, campaign).Scan(&stats); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return srd521.DecodeTempHPOffer(stats)
}

// SpellInvisibility is the condition source of the live Invisibility or
// Greater Invisibility that makes actor Invisible at campaign second now, or
// "". The caster's saved Concentration is the authority, so the condition
// ends with it.
func SpellInvisibility(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int) (string, error) {
	for _, spell := range []string{srd521.GreaterInvisibilitySpell, srd521.InvisibilitySpell, srd521.MisleadSpell} {
		live, err := ReadCohortEffects(ctx, database, campaign, actor, spell, now)
		// An item's outlasts what ends the spell.
		if i := slices.IndexFunc(live, func(e CohortEffect) bool { return e.Item != nil }); i >= 0 {
			return live[i].Item.Source(), nil
		}
		if err != nil || len(live) > 0 {
			return srd521.InvisibilitySourceOf(spell), err
		}
	}
	return "", nil
}

// MarkSpellInvisible sets each player actor's Invisible condition from a live
// Invisibility spell, and the live ward spells of the player and its allies.
// They are read again every time, never saved.
func MarkSpellInvisible(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, encounter *combat.Encounter) error {
	if encounter == nil || encounter.Status != "active" {
		return nil
	}
	var err error
	now, ok := encounter.RollClock()
	if !ok {
		if now, err = ReadSpellClock(ctx, database, campaign); err != nil {
			return err
		}
	}
	for i, a := range encounter.Actors {
		if !a.Player && !a.Ally {
			continue
		}
		if encounter.Actors[i].Wards, err = ReadWards(ctx, database, campaign, a.ID, now, encounter); err != nil {
			return err
		}
		if !a.Player {
			continue
		}
		source, err := SpellInvisibility(ctx, database, campaign, a.ID, now)
		if err != nil {
			return err
		}
		encounter.Actors[i].SpellInvisible = source
	}
	return nil
}

// applyBuffState lists a character's Temporary Hit Points, a live Fly Speed
// and a live Invisibility on its sheet.
func applyBuffState(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int, sheet *srd521.CharacterSheet) error {
	pool, err := ReadTempHP(ctx, database, campaign, actor)
	if err != nil {
		return err
	}
	if pool != nil {
		sheet.TemporaryHP = pool.Amount
	}
	// A waiting grant: the character chooses which pool to keep.
	if offer, err := ReadTempHPOffer(ctx, database, campaign, actor); err != nil {
		return err
	} else if offer != nil {
		sheet.TemporaryHPOffer = offer.Amount
	}
	beacon, err := BeaconOfHopeCastID(ctx, database, campaign, actor, now)
	if err != nil {
		return err
	}
	if beacon != "" {
		sheet.BeaconOfHope = true
		sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: srd521.BeaconOfHopeSpell, Label: srd521.BeaconOfHopeNote, SourceID: srd521.SourceID(srd521.BeaconOfHopeSpell)})
	}
	if err := ApplyWards(ctx, database, campaign, actor, now, sheet); err != nil {
		return err
	}
	fly, err := ReadCohortEffects(ctx, database, campaign, actor, srd521.FlySpell, now)
	if err != nil {
		return err
	}
	for _, f := range fly {
		sheet.FlySpeed = max(sheet.FlySpeed, f.FlyFeet(sheet.WalkingSpeed()))
	}
	climb, err := ReadCohortEffects(ctx, database, campaign, actor, srd521.SpiderClimbSpell, now)
	if err != nil {
		return err
	}
	if len(climb) > 0 {
		sheet.ClimbSpeed = max(sheet.ClimbSpeed, sheet.SpeedFeet())
		sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: srd521.SpiderClimbSpell, Label: "Spider Climb: move on walls and ceilings with your hands free", SourceID: srd521.SourceID(srd521.SpiderClimbSpell)})
	}
	if potions, err := ReadPotions(ctx, database, campaign, actor, now); err != nil {
		return err
	} else if slices.ContainsFunc(potions, func(p srd521.PotionEffect) bool { return p.Potion == srd521.PotionOfClimbingID }) {
		sheet.ClimbSpeed = max(sheet.ClimbSpeed, sheet.SpeedFeet())
	}
	var stored []byte
	if err := database.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, actor, campaign).Scan(&stored); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	// Large Form comes before Alter Self, whose Swim Speed copies the Speed.
	large := srd521.ApplyLargeForm(stored, sheet, now)
	if active := ActiveAlterSelf(stored, actor, now); active != nil {
		switch active.Choice {
		case srd521.AlterSelfAquatic:
			sheet.SwimSpeed = sheet.WalkingSpeed()
			sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: "alter-self-aquatic", Label: "Alter Self: breathe underwater", SourceID: srd521.SourceID(srd521.AlterSelfSpell)})
		case srd521.AlterSelfAppearance:
			var appearance srd521.AlterSelfAppearanceState
			if readContact(stored, srd521.AlterSelfAppearanceStateKey, &appearance) && appearance.Cast.String() == active.ID && appearance.Description != "" {
				sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: "alter-self-appearance", Label: "Alter Self appearance: " + appearance.Description, SourceID: srd521.SourceID(srd521.AlterSelfSpell)})
			}
		}
	}
	// The mist drifts at its own Fly Speed and moves no other way.
	if sheet.Wards.Mist != "" {
		sheet.FlySpeed, sheet.ClimbSpeed, sheet.SwimSpeed = srd521.GaseousFormFlyFeet, 0, 0
	}
	// A live Enlarge increases size by one category.
	sheet.Size = srd521.CharacterSize(stored)
	if large {
		sheet.Size = "large"
	}
	enlarged, err := ReadCohortEffects(ctx, database, campaign, actor, srd521.EnlargeReduceSpell, now)
	if err != nil {
		return err
	}
	if len(enlarged) > 0 {
		c := enlarged[0].Concentration
		if size, ok := srd521.ResizedCreature(sheet.Size, c.Choice); ok {
			sheet.Size = size
			if c.Choice == srd521.ReduceChoice {
				sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: srd521.LiveReduce, Label: "Reduced: Strength checks and saves have Disadvantage; physical hits deal 1d4 less damage", SourceID: srd521.EnlargeSource})
			} else {
				sheet.EnlargedBy = c.ID
			}
		}
	}
	var effects []byte
	if err := database.QueryRow(ctx, `SELECT COALESCE(stats#>'{srd521,casting,spell_cohort,prestidigitation}','[]'::jsonb) FROM player_characters WHERE id=$1 AND campaign_id=$2`, actor, campaign).Scan(&effects); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	var thaumaturgy []srd521.PrestidigitationEffect
	if json.Unmarshal(effects, &thaumaturgy) == nil && srd521.BoomingVoiceLive(thaumaturgy, now) {
		sheet.BoomingVoice = true
	}
	source, err := SpellInvisibility(ctx, database, campaign, actor, now)
	if err != nil {
		return err
	}
	if source != "" {
		label := "Invisible (Invisibility; ends after you attack, deal damage or cast a spell)"
		if source == srd521.SourceID(srd521.MisleadSpell) {
			label = "Invisible (Mislead; ends after you attack, deal damage or cast a spell)"
		} else if source == srd521.GreaterInvisibilitySource {
			label = "Invisible (Greater Invisibility)"
		} else if source != srd521.InvisibilitySource {
			label = "Invisible (" + srd521.ItemLabel(strings.TrimPrefix(source, "srd-5.2.1:content/items/")) + ")"
		}
		sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: "spell-invisible", Label: label, SourceID: source})
	}
	return nil
}

// prepareTireless previews one Tireless use of a Ranger: a Magic
// action that gives it 1d8 plus its Wisdom modifier Temporary Hit Points. In
// an active encounter it needs the Ranger's own turn and its action. It rolls
// and writes nothing.
func prepareTireless(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	result := &StoredAction{Preview: p}
	p.Intent = intent
	if !p.Available {
		return result, nil
	}
	p.Available, p.Modifier, p.Targets = false, nil, []ActionTarget{}
	p.Reason = "Tireless requires a Ranger of level 10 or more."
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || pc.UserID == uuid.Nil || pc.UserID != campaign.CreatedBy || intent.Ability != "" || intent.Skill != "" || intent.EntryID != "" || intent.SlotLevel != 0 {
		return result, nil
	}
	if reason := srd521.TirelessReason(sheet); reason != "" {
		p.Reason = reason
		return result, nil
	}
	pool, err := srd521.DecodeTempHP(pc.Stats)
	if err != nil {
		p.Reason = "Your Temporary Hit Points are unreadable."
		return result, nil
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		switch {
		case encounter.Reaction != nil && encounter.Reaction.Pending != nil:
			p.Reason = "Choose or decline the pending reaction before continuing."
			return result, nil
		case !encounter.Active().Player || encounter.Active().ID != pc.ID:
			p.Reason = "Tireless needs your own encounter turn."
			return result, nil
		case !encounter.Budget.Action:
			p.Reason = "Your action is already spent this turn."
			return result, nil
		}
		result.Encounter = encounter
	}
	if result.Clock, err = ReadSpellClock(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	uses, _ := resourceOf(sheet, srd521.FeatureTireless)
	wisdom := sheet.Abilities["wisdom"].Modifier.Value
	held := 0
	if pool != nil {
		held = pool.Amount
	}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:content/ranger/tireless", srd521.TempHPSource}
	p.Costs = []ActionCost{{ResourceID: "magic-action", Amount: 1}, {ResourceID: srd521.FeatureTireless, Amount: 1}}
	p.Options = []string{fmt.Sprintf("Magic action: gain 1d8 %+d Temporary Hit Points (at least 1). You hold %d; pools never add together, so with a pool you then choose which to keep. %d Tireless uses remain; a Long Rest restores them.", wisdom, held, uses)}
	p.Available, p.Reason = true, ""
	return result, nil
}

// prepareTempHPChoice previews the keep-or-replace choice on a grant of
// Temporary Hit Points that arrived while the character had a pool. It takes
// no action and rolls nothing. In an encounter it needs the character's own
// turn and no pending reaction.
func prepareTempHPChoice(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	result := &StoredAction{Preview: p}
	p.Intent = intent
	if !p.Available {
		return result, nil
	}
	p.Available, p.Modifier, p.Targets = false, nil, []ActionTarget{}
	p.Reason = "No Temporary Hit Points are waiting for your choice."
	if pc.UserID == uuid.Nil || pc.UserID != campaign.CreatedBy || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || (intent.EntryID != srd521.TempHPKeep && intent.EntryID != srd521.TempHPReplace) {
		return result, nil
	}
	pool, err := srd521.DecodeTempHP(pc.Stats)
	if err != nil {
		p.Reason = "Your Temporary Hit Points are unreadable."
		return result, nil
	}
	offer, err := srd521.DecodeTempHPOffer(pc.Stats)
	if err != nil || offer == nil {
		return result, nil
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		switch {
		case encounter.Reaction != nil && encounter.Reaction.Pending != nil:
			p.Reason = "Choose or decline the pending reaction before continuing."
			return result, nil
		case !encounter.Active().Player || encounter.Active().ID != pc.ID:
			p.Reason = "Choose on your own encounter turn."
			return result, nil
		}
	}
	held := 0
	if pool != nil {
		held = pool.Amount
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, pool, offer, intent})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("temp-hp-choice-v1:%x", sha256.Sum256(encoded))
	p.SourceIDs = []string{srd521.TempHPSource, offer.Source}
	p.Costs = []ActionCost{}
	p.CostStatus = "none"
	if intent.EntryID == srd521.TempHPKeep {
		p.Options = []string{fmt.Sprintf("Keep your %d Temporary Hit Points and let the %d new ones go. Pools never add together. Takes no action.", held, offer.Amount)}
	} else {
		p.Options = []string{fmt.Sprintf("Take the %d new Temporary Hit Points, replacing your %d. Pools never add together. Takes no action.", offer.Amount, held)}
	}
	p.Available, p.Reason = true, ""
	return result, nil
}
