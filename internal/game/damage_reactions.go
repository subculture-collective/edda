package game

import (
	"context"
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// RebukeSlot is the lowest slot level at which the caster could cast Hellish
// Rebuke now, or 0 with the reason it can't: the spell entitled and prepared,
// a slot of that level left and the components at hand. slot 0 asks for any
// level; another value checks that level only. The choice "species" asks for
// the free cast of an Infernal Tiefling instead of a slot.
func RebukeSlot(stats []byte, sheet *srd521.CharacterSheet, choice string, slot int) (int, string) {
	return reactionSpellSlot(stats, sheet, srd521.HellishRebukeSpell, choice, slot)
}

// RebukeReady reports a cast of Hellish Rebuke with a slot, if slots says that the
// turn still allows one, or without one.
func RebukeReady(stats []byte, sheet *srd521.CharacterSheet, slots bool) bool {
	slot, _ := RebukeSlot(stats, sheet, "", 0)
	free, _ := RebukeSlot(stats, sheet, srd521.CohortSpecies, 0)
	return slots && slot > 0 || free > 0
}

// reactionSpellSlot is RebukeSlot for any Reaction cohort spell.
func reactionSpellSlot(stats []byte, sheet *srd521.CharacterSheet, id, choice string, slot int) (int, string) {
	if srd521.Quelled(stats) {
		return 0, srd521.InsideAntimagic
	}
	spell, _ := srd521.CohortSpellByID(id)
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &envelope) != nil || envelope.Build.Casting == nil || envelope.Build.Casting.SpellCohort == nil || !srd521.IsSpellCohortFixture(sheet) {
		return 0, spell.Label + " is not available to this caster."
	}
	b, own := &envelope.Build, *sheet
	sheet = &own
	srd521.BindClassCasting(b, sheet, id)
	levels := []int{slot}
	if slot == 0 {
		levels = []int{1, 2, 3, 4, 5, 6, 7, 8, 9}
	}
	reason := fmt.Sprintf("No spell slot of level %d or higher remains for %s.", max(spell.Level, 1), spell.Label)
	for _, level := range levels {
		if level < spell.Level {
			reason = fmt.Sprintf("%s needs a spell slot of level %d or higher.", spell.Label, spell.Level)
			continue
		}
		if access := srd521.CohortAccessReasonAt(b, srd521.CasterClassLevel(sheet), spell, choice, level); access != "" {
			reason = access
			continue
		}
		if choice == "" && srd521.CastSlotsLeft(sheet, level) < 1 {
			reason = fmt.Sprintf("No level %d spell slot remains.", level)
			continue
		}
		if components := srd521.CohortBuildComponents(b, spell); components != "" {
			return 0, components
		}
		return level, ""
	}
	return 0, reason
}

// RebukeTargetReason is why Hellish Rebuke can't answer attacker's hit: the
// creature must be one the player sees within 60 feet, with its ruled
// Dexterity saving throw. It is "" when it can.
func RebukeTargetReason(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter, attacker uuid.UUID, lock bool) (string, error) {
	if !encounter.PlayerSees(attacker) || !encounter.SpaceOf(attacker).SeenWithin(srd521.HellishRebukeRangeFeet) {
		return "Hellish Rebuke needs the creature that damaged you, seen within 60 feet.", nil
	}
	facts, err := ReadCreatureFacts(ctx, database, campaignID, attacker, pc.ID, pc.CurrentLocationID, lock)
	if err != nil || facts == nil {
		return "Hellish Rebuke needs the creature's ruled Dexterity saving throw.", err
	}
	return "", nil
}

// RetaliationWeapons are the equipped melee weapons Berserker Retaliation can
// attack with.
func RetaliationWeapons(ctx context.Context, database statedb.DBTX, campaignID, actor uuid.UUID) ([]uuid.UUID, error) {
	rows, err := database.Query(ctx, `SELECT id,properties FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND item_type='weapon' AND equipped AND quantity>0 ORDER BY id`, db.ToPgUUID(campaignID), db.ToPgUUID(actor))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	torches := map[uuid.UUID][]byte{}
	for rows.Next() {
		var id uuid.UUID
		var properties []byte
		if err := rows.Scan(&id, &properties); err != nil {
			return nil, err
		}
		if w, ok := srd521.HandWeapon(properties); ok && !w.Ranged() {
			out = append(out, id)
			if w.ID == srd521.Torch {
				torches[id] = properties
			}
		}
	}
	rows.Close()
	if rows.Err() != nil || len(torches) == 0 {
		return out, rows.Err()
	}
	now, err := ReadSpellClock(ctx, database, campaignID)
	return slices.DeleteFunc(out, func(id uuid.UUID) bool { return torches[id] != nil && !torchBurns(torches[id], now) }), err
}

// OpportunityWeapon is the weapon the character makes an Opportunity Attack with
// when a creature steps out of its 5-foot reach: the held melee weapon it can
// attack with that deals the most damage, or uuid.Nil. A weapon with the Reach
// property still reaches that creature after its step.
func OpportunityWeapon(ctx context.Context, database statedb.DBTX, campaignID, actor uuid.UUID) (uuid.UUID, error) {
	held, err := ReadHeldObjects(ctx, database, campaignID, actor, true)
	if err != nil {
		return uuid.Nil, err
	}
	now, err := ReadSpellClock(ctx, database, campaignID)
	if err != nil {
		return uuid.Nil, err
	}
	best, most := uuid.Nil, 0
	for _, item := range held.Drop {
		others, shield := 0, held.BuildShield
		for _, other := range held.Drop {
			switch {
			case other.Shield:
				shield = true
			case other.ID != item.ID:
				others++
			}
		}
		w, ok := srd521.HandWeapon(item.properties)
		if !ok || w.Ranged() || w.Has("reach") || srd521.WeaponPlayableReason(w) != "" || srd521.WeaponHandsReason(w, others, shield) != "" || w.ID == srd521.Torch && !torchBurns(item.properties, now) {
			continue
		}
		// Twice the average damage, so that it stays a whole number.
		if damage := w.Damage.Dice*(w.Damage.Sides+1) + 2*w.Damage.Flat; damage > most {
			best, most = item.ID, damage
		}
	}
	return best, nil
}

// ReactionWeapon splits the entry of an Opportunity Attack or Retaliation into
// its weapon and the one option such an attack takes: Knocking Out a Creature.
func ReactionWeapon(entry string) (weapon string, knockOut bool) {
	return strings.CutSuffix(entry, "+"+srd521.KnockOutOption)
}

// UnarmedReaction reads the Unarmed Strike a Reaction makes: damage, with
// Martial Arts or Knocking Out a Creature and no other option.
func UnarmedReaction(intent ActionIntent) (srd521.UnarmedChoice, bool) {
	c, ok := srd521.ParseUnarmedEntry(intent.EntryID)
	if intent.Kind != combat.EncounterReact || !ok || c.Option != srd521.UnarmedDamage || c.Reckless || c.Bonus || c.Flurry || c.Stun || c.Palm || c.Grab || c.Hurl || c.Brutal != "" || c.SuperiorPrey != "" {
		return srd521.UnarmedChoice{}, false
	}
	return c, true
}

// RetaliationReady reports a Berserker whose Retaliation can answer
// attacker's hit: the feature, and the creature within 5 feet on a clear melee
// path. An Unarmed Strike needs no weapon.
func RetaliationReady(sheet *srd521.CharacterSheet, encounter *combat.Encounter, attacker uuid.UUID) bool {
	s := encounter.SpaceOf(attacker)
	return srd521.HasFeature(sheet, srd521.FeatureRetaliation) && s != nil && s.Melee() == nil
}

// applyDamaged previews the player's answer to a foe's hit that has damaged
// it: Hellish Rebuke, Storm's Thunder, Berserker Retaliation (a melee attack through
// combat-react) or declining.
func applyDamaged(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, result *StoredAction, encounter *combat.Encounter, intent ActionIntent, lock bool) (*StoredAction, error) {
	p := result.Preview
	refuse := func(reason string) (*StoredAction, error) { p.Available, p.Reason = false, reason; return result, nil }
	trigger := encounter.Reaction.Pending
	d := trigger.Damaged
	if intent.Kind != combat.EncounterHellishRebuke && intent.Kind != combat.EncounterHuntersDefense && intent.Kind != combat.EncounterStormsThunder && intent.Kind != combat.EncounterReact && intent.Kind != combat.EncounterDecline {
		return refuse("Choose or decline the pending reaction before continuing.")
	}
	if d.Attack == nil || intent.Ability != "" || intent.Skill != "" || encounter.Striker() == nil {
		return refuse("This reaction trigger is unavailable.")
	}
	attacker := encounter.Striker()
	hit := fmt.Sprintf("%s's %s hit you for %d %s damage, which you have taken.", attacker.Name, d.Attack.Weapon, d.Taken, d.Attack.DamageType)
	p.CostStatus = "encounter"
	p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/combat/reactions")
	switch intent.Kind {
	case combat.EncounterDecline:
		if intent.EntryID != "" || intent.SlotLevel != 0 {
			return refuse("Choose the supported reaction response.")
		}
		p.Modifier = nil
		p.Targets = []ActionTarget{}
		p.Costs = []ActionCost{}
		p.Options = []string{hit + " Declining spends no Reaction; " + goesOn(encounter)}
		return result, nil
	case combat.EncounterHellishRebuke:
		p.Modifier = nil
		p.Targets = []ActionTarget{}
		p.SourceIDs = append(p.SourceIDs, srd521.SourceID(srd521.HellishRebukeSpell))
		if intent.EntryID != "" && intent.EntryID != srd521.CohortSpecies || !d.Rebuke {
			return refuse("Hellish Rebuke can't answer this hit.")
		}
		sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
		if err != nil {
			return refuse("Action previews are unavailable for this character build.")
		}
		if reason, err := readReactionSpell(ctx, database, campaign, pc, result, sheet, intent, lock); err != nil {
			return nil, err
		} else if reason != "" {
			return refuse(reason)
		}
		if reason, err := RebukeTargetReason(ctx, database, campaign.ID, pc, encounter, attacker.ID, lock); err != nil || reason != "" {
			p.Available, p.Reason = false, reason
			return result, err
		}
		copy := *encounter
		state := *encounter.Reaction
		copy.Reaction = &state
		if err := copy.SpendRebuke(); err != nil {
			return refuse(err.Error())
		}
		if reason := encounter.ReactionCastReason(result.Scroll == nil && intent.EntryID == ""); reason != "" {
			return refuse(reason)
		}
		_, p.Costs = result.reactionCasting(sheet)
		if intent.EntryID != "" {
			p.Costs[1].ResourceID, _ = srd521.GrantedFreeCast(srd521.HellishRebukeSpell, intent.EntryID)
		}
		p.Options = append(result.scrollOption(sheet), fmt.Sprintf("%s Hellish Rebuke: %s makes a Dexterity saving throw, taking %dd10 Fire damage on a failure or half on a success.", hit, attacker.Name, srd521.HellishRebukeDice(p.Intent.SlotLevel)))
		return result, nil
	case combat.EncounterStormsThunder:
		applyStormsThunder(pc, result, encounter, intent, hit)
		return result, nil
	case combat.EncounterHuntersDefense:
		p.Modifier = nil
		p.Targets = []ActionTarget{}
		p.SourceIDs = append(p.SourceIDs, srd521.HuntersDefenseSource)
		if intent.EntryID != "" || intent.SlotLevel != 0 || !d.Defense {
			return refuse("Superior Hunter's Defense can't answer this hit.")
		}
		sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
		if err != nil {
			return refuse("Action previews are unavailable for this character build.")
		}
		if reason := srd521.HuntersDefenseReason(sheet, d.Attack, d.Taken); reason != "" {
			return refuse(reason)
		}
		copy := *encounter
		state := *encounter.Reaction
		copy.Reaction = &state
		if err := copy.SpendDefense(); err != nil {
			return refuse(err.Error())
		}
		after := d.Taken / 2
		p.Costs = []ActionCost{{ResourceID: "reaction", Amount: 1}}
		p.Options = []string{fmt.Sprintf("%s Superior Hunter's Defense: you gain Resistance to %s damage until the end of this turn. The %d damage you took is halved to %d, so you regain %d Hit Points (at most what the hit took).", hit, d.Attack.DamageType, d.Taken, after, srd521.HuntersDefenseRestores(d.Taken, d.HPLost, d.Absorbed))}
		return result, nil
	}
	// Berserker Retaliation: one melee attack against the creature.
	if !d.Retaliate || intent.SlotLevel != 0 {
		return refuse("Retaliation can't answer this hit.")
	}
	const needs = "Retaliation attacks with an equipped melee weapon or an Unarmed Strike."
	_, unarmed := UnarmedReaction(intent)
	entry, knockOut := ReactionWeapon(intent.EntryID)
	if unarmed {
		knockOut = false
		if err := applyUnarmed(ctx, database, campaign, pc, result, encounter, intent, lock); err != nil || !p.Available {
			return result, err
		}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/combat/reactions")
	} else {
		weapon, err := uuid.Parse(entry)
		if err != nil {
			return refuse(needs)
		}
		weapons, err := RetaliationWeapons(ctx, database, campaign.ID, pc.ID)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(weapons, weapon) {
			return refuse(needs)
		}
		p.Options = nil
	}
	copy := *encounter
	state := *encounter.Reaction
	copy.Reaction = &state
	if err := copy.SpendReaction(); err != nil {
		return refuse(err.Error())
	}
	p.Costs = []ActionCost{{ResourceID: "reaction", Amount: 1}}
	p.Options = append([]string{hit + " Retaliation: one melee attack against it with your Reaction."}, p.Options...)
	if knockOut {
		p.Options = append(p.Options, srd521.KnockOutPreview())
	}
	p.SourceIDs = append(p.SourceIDs, srd521.RetaliationSource)
	var err error
	if p.Options, p.SourceIDs, err = withAttackConditions(encounter, p.Options, p.SourceIDs); err != nil {
		return refuse(err.Error())
	}
	return result, nil
}
