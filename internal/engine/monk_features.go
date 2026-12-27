package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// resolveStun runs a Stunning Strike after a hit: it spends 1 Focus Point,
// rolls the target's Constitution saving throw against the Focus save DC and
// applies the outcome. A failure applies Stunned until the start of the Monk's
// next turn; a success halves the target's Speed and gives the next attack
// roll against it Advantage until then.
func resolveStun(ctx context.Context, tx pgx.Tx, campaignID, actionID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, target *game.MartialTarget, foe *combat.EncounterActor, encounter *combat.Encounter, focus *focusLedger, dice srd521.Dice) (*srd521.StunningStrikeReceipt, string, error) {
	if reason := srd521.StunReason(sheet, 0); reason != "" || encounter.Budget.StunUsed {
		return nil, "", ErrActionRefresh
	}
	modifier, err := target.ConstitutionSave()
	if err != nil {
		return nil, "", ErrActionRefresh
	}
	bless, err := rollBlessCast(ctx, tx, campaignID, target.ID, encounter)
	if err != nil {
		return nil, "", err
	}
	if err := focus.spend(srd521.StunFocus); err != nil {
		return nil, "", err
	}
	encounter.Budget.StunUsed = true
	r, err := srd521.ResolveStunningStrike(sheet, modifier, foe.SaveConditions(), bless, srd521.SavedBy(dice, target.ID.String(), target.Name))
	if err != nil {
		return nil, "", err
	}
	text := fmt.Sprintf(" Stunning Strike (1 Focus Point): %s makes a Constitution saving throw against DC %d", target.Name, r.DC)
	if r.Save.AutomaticFailure != "" {
		text += " and fails without a roll: " + r.Save.AutomaticFailure + "."
	} else if r.Stunned {
		text += " and fails."
	} else {
		text += " and succeeds."
	}
	if r.Stunned {
		instance := srd521.ConditionInstance{ID: "stunning-strike:" + actionID.String(), Condition: srd521.ConditionStunned, Source: srd521.StunningStrikeSource}
		applied, err := ApplyConditionInstance(ctx, tx, campaignID, target.ID, encounter, instance, dice)
		if err != nil {
			return nil, "", err
		}
		if !applied.Applied {
			r.Stunned, r.Immune = false, true
			return r, text + " It is immune to the Stunned condition.", nil
		}
		encounter.StunnedUntilNextTurn(target.ID, pc.ID, instance)
		return r, text + " It has the Stunned condition until the start of your next turn.", nil
	}
	if r.Save.AutomaticFailure != "" {
		return r, text, nil
	}
	r.SpeedBefore, r.SpeedAfter = encounter.StunSlow(target.ID, pc.ID)
	encounter.StunAdvantageFor(target.ID, pc.ID)
	return r, text + fmt.Sprintf(" Its Speed is halved (%d to %d feet) and the next attack roll against it before the start of your next turn has Advantage.", r.SpeedBefore, r.SpeedAfter), nil
}

// startPalm runs a Quivering Palm after a hit: it spends 4 Focus Points and
// saves the creature the vibrations are in, for one day per Monk level.
func startPalm(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, target *game.MartialTarget, now int, focus *focusLedger) (*srd521.PalmReceipt, string, error) {
	if srd521.PalmReason(sheet, now) != "" {
		return nil, "", ErrActionRefresh
	}
	before := focus.left
	if err := focus.spend(srd521.PalmFocus); err != nil {
		return nil, "", err
	}
	days := srd521.PalmDays(sheet.MonkLevel)
	palm := srd521.QuiveringPalm{TargetID: target.ID.String(), Target: target.Name, StartedAt: now, ExpiresAt: now + days*86400}
	encoded, err := json.Marshal(palm)
	if err != nil {
		return nil, "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk,quivering_palm}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID), encoded); err != nil {
		return nil, "", err
	}
	// What the creature saves with stays known when the fight is over.
	save := map[string]any{}
	if constitution, err := target.ConstitutionSave(); err == nil {
		save[srd521.PalmKey] = constitution
	}
	if _, err := tx.Exec(ctx, `UPDATE npcs SET properties=(COALESCE(properties,'{}'::jsonb)-'`+srd521.PalmKey+`')||$3,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, target.ID, campaignID, save); err != nil {
		return nil, "", err
	}
	r := &srd521.PalmReceipt{Target: target.Name, StartedAt: now, ExpiresAt: palm.ExpiresAt, Days: days, FocusBefore: before, SourceIDs: []string{"srd-5.2.1:character/feature/monk/warrior-of-the-open-hand/quivering-palm"}}
	return r, fmt.Sprintf(" Quivering Palm (4 Focus Points): imperceptible vibrations start in %s and last %d days. You can end them harmlessly with no action.", target.Name, days), nil
}

// resolveMetabolism uses Uncanny Metabolism as Initiative is rolled: it spends
// the use, restores every expended Focus Point and heals the Monk, and saves
// them with the encounter's start.
func resolveMetabolism(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, dice srd521.Dice) (*srd521.UncannyMetabolismReceipt, error) {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	r, err := srd521.ResolveMetabolism(&envelope.Build, sheet, dice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET hp=$1,stats=jsonb_set(jsonb_set(stats,'{srd521,monk,focus_spent}','0'),'{srd521,monk,metabolism_spent}','true'),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND COALESCE((stats#>>'{srd521,monk,metabolism_spent}')::boolean,false)=false`, r.HPAfter, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID))
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	encounter.SetHP(pc.ID, r.HPAfter)
	return r, nil
}

// resolveRedirect redirects a hit that Deflect Attacks reduced to 0. It spends
// 1 Focus Point, rolls two Martial Arts dice plus Dexterity as damage and the
// attacker's Dexterity saving throw, and applies the damage to a failure. A
// hit that is still above 0 spends nothing.
func resolveRedirect(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, sheet *srd521.CharacterSheet, encounter *combat.Encounter, deflect *srd521.DeflectReceipt, attack *srd521.AttackReceipt, focus *focusLedger, dice srd521.Dice) (string, error) {
	if deflect.DamageAfter > 0 {
		return " The hit was not reduced to 0, so it is not redirected and no Focus Point is spent.", nil
	}
	if srd521.RedirectReason(sheet, encounter.FoeDistance()) != "" || !encounter.PlayerSeesFoe() {
		return "", ErrActionRefresh
	}
	saves, err := game.MartialTarget{Bandit: encounter.Bandit, Beast: encounter.Beast, Foe: encounter.Foe}.PhysicalSaves()
	if err != nil {
		return "", ErrActionRefresh
	}
	foe := encounter.FocusFoe()
	bless, err := rollBlessCast(ctx, tx, campaignID, foe.ID, encounter)
	if err != nil {
		return "", err
	}
	if err := focus.spend(srd521.RedirectFocus); err != nil {
		return "", err
	}
	r, err := srd521.ResolveRedirect(sheet, attack, saves["dexterity"], foe.SaveConditions(), bless, srd521.SavedBy(dice, foe.ID.String(), foe.Name))
	if err != nil {
		return "", err
	}
	deflect.Redirect, deflect.Focus = r, focus.spent()
	deflect.SourceIDs = append(deflect.SourceIDs, r.SourceIDs...)
	text := fmt.Sprintf(" Redirect (1 Focus Point): %s makes a Dexterity saving throw against DC %d", foe.Name, r.DC)
	if r.Save.AutomaticFailure != "" {
		text += " and fails without a roll: " + r.Save.AutomaticFailure + "."
	} else if r.Save.Outcome == "failure" {
		text += " and fails."
	} else {
		return text + " and succeeds. It takes no damage.", nil
	}
	hp, taken, resisted, err := damageCreature(ctx, tx, campaignID, foe.ID, srd521.DamagePart{Type: r.DamageType, Amount: r.Damage}, encounter)
	if err != nil {
		return "", err
	}
	r.Taken, r.Resistance = taken, resisted
	encounter.SetHP(foe.ID, hp)
	return text + fmt.Sprintf(" It takes %d %s damage (2d%d %+d: %d + %d).%s", taken, r.DamageType, r.Sides, r.Dexterity, r.Dice[0], r.Dice[1], srd521.ResistanceNote(resisted)), nil
}

// resolveSuperior enters Superior Defense at the start of the Monk's turn: it
// spends 3 Focus Points and saves the effect on the encounter. The turn's
// resources stay untouched.
func resolveSuperior(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter) (*srd521.SuperiorDefenseReceipt, error) {
	if encounter == nil || encounter.Status != "active" || encounter.Budget.Acted || encounter.SuperiorOf(pc.ID) != nil || srd521.SuperiorDefenseReason(sheet) != "" {
		return nil, ErrActionRefresh
	}
	focus := newFocusLedger(ctx, tx, campaignID, pc.ID, sheet)
	if err := focus.spend(srd521.SuperiorFocus); err != nil {
		return nil, err
	}
	encounter.StartSuperior()
	superior := encounter.SuperiorOf(pc.ID)
	return &srd521.SuperiorDefenseReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.FeatureSuperiorDefense, StartRound: superior.StartRound, EndsRound: superior.EndsRound, FocusBefore: focus.before, FocusAfter: focus.left, SourceIDs: []string{"srd-5.2.1:content/monk/superior-defense", "srd-5.2.1:content/rules-glossary/resistance"}}, nil
}

// endPalm ends the Open Hand Monk's Quivering Palm harmlessly, with no action.
func endPalm(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, now int) (*srd521.PalmReceipt, error) {
	palm := sheet.QuiveringPalm
	if !palm.Live(now) || !srd521.HasFeature(sheet, srd521.FeatureQuiveringPalm) {
		return nil, ErrActionRefresh
	}
	if err := stillPalm(ctx, tx, campaignID, pc.ID, palm); err != nil {
		return nil, err
	}
	return &srd521.PalmReceipt{Target: palm.Target, StartedAt: palm.StartedAt, ExpiresAt: palm.ExpiresAt, Ended: true, SourceIDs: []string{"srd-5.2.1:character/feature/monk/warrior-of-the-open-hand/quivering-palm"}}, nil
}

// stillPalm ends the vibrations once: the write commits only while they are
// still in this creature.
func stillPalm(ctx context.Context, tx pgx.Tx, campaignID, monk uuid.UUID, palm *srd521.QuiveringPalm) error {
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=stats #- '{srd521,monk,quivering_palm}',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND stats#>>'{srd521,monk,quivering_palm,target_id}'=$3`, monk, campaignID, palm.TargetID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE npcs SET properties=properties-'`+srd521.PalmKey+`',updated_at=clock_timestamp() WHERE id::text=$1 AND campaign_id=$2 AND properties ? '`+srd521.PalmKey+`'`, palm.TargetID, campaignID)
	return err
}

// detonatePalm ends the vibrations in the creature under Quivering Palm with
// the action or a forgone attack (the caller has spent it), in the Monk's fight or
// wherever else the creature is on the same plane. The creature makes
// a Constitution saving throw against the Focus save DC and takes 10d12 Force
// damage, or half on a success. The vibrations end either way, once.
func detonatePalm(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, request PreparedAction, encounter *combat.Encounter, dice srd521.Dice) (*srd521.PalmReceipt, string, error) {
	palm := sheet.QuiveringPalm
	entry := request.Intent.EntryID
	if (entry != srd521.PalmDetonateEntry && entry != srd521.PalmDetonateAttackEntry) || srd521.PalmDetonateReason(sheet, prepared.Clock) != "" {
		return nil, "", ErrActionRefresh
	}
	creature := prepared.Palm
	if creature == nil {
		target, foe := preparedTarget(prepared, request.TargetID), encounterActor(encounter, request.TargetID)
		if target == nil || foe == nil {
			return nil, "", ErrActionRefresh
		}
		modifier, err := target.ConstitutionSave()
		if err != nil {
			return nil, "", ErrActionRefresh
		}
		creature = &game.PalmCreature{ID: target.ID, Name: target.Name, Constitution: modifier, Conditions: foe.SaveConditions()}
	}
	if creature.ID != request.TargetID || creature.ID.String() != palm.TargetID {
		return nil, "", ErrActionRefresh
	}
	if err := stillPalm(ctx, tx, campaignID, pc.ID, palm); err != nil {
		return nil, "", err
	}
	bless, err := rollBlessCast(ctx, tx, campaignID, creature.ID, encounter)
	if err != nil {
		return nil, "", err
	}
	d, err := srd521.ResolvePalmDetonation(sheet, creature.Constitution, creature.Conditions, bless, srd521.SavedBy(dice, creature.ID.String(), creature.Name))
	if err != nil {
		return nil, "", err
	}
	hp, taken, resisted, err := damageCreature(ctx, tx, campaignID, creature.ID, srd521.DamagePart{Type: "force", Amount: d.Damage}, encounter)
	if err != nil {
		return nil, "", err
	}
	d.Taken, d.Resistance = taken, resisted
	if prepared.Palm == nil {
		encounter.SetHP(creature.ID, hp)
	}
	via := map[string]string{srd521.PalmDetonateEntry: "your action", srd521.PalmDetonateAttackEntry: "a forgone attack"}[entry]
	outcome := "fails"
	if d.Half {
		outcome = "succeeds"
	}
	text := fmt.Sprintf("You end the vibrations in %s with %s. It makes a Constitution saving throw against DC %d and %s: %d Force damage rolled (%s)", creature.Name, via, d.DC, outcome, d.Rolled, joinFaces(d.Dice))
	if d.Half {
		text += fmt.Sprintf(", half of it, %d, dealt.", d.Damage)
	} else {
		text += fmt.Sprintf(", all %d dealt.", d.Damage)
	}
	text += srd521.ResistanceNote(resisted)
	if hp == 0 && prepared.Palm != nil {
		text += fmt.Sprintf(" %s drops to 0 Hit Points.", creature.Name)
	}
	r := &srd521.PalmReceipt{Target: palm.Target, StartedAt: palm.StartedAt, ExpiresAt: palm.ExpiresAt, Detonation: d, Via: entry, SourceIDs: []string{"srd-5.2.1:character/feature/monk/warrior-of-the-open-hand/quivering-palm"}}
	return r, text, nil
}

// resolveTechnique applies one Open Hand Technique to the creature a Flurry
// strike hit: Addle stops its Opportunity Attacks until the start of its next
// turn, Push moves it away on a failed Strength saving throw and Topple makes
// it Prone on a failed Dexterity saving throw. Each save is against the Focus
// save DC.
func resolveTechnique(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, sheet *srd521.CharacterSheet, target *game.MartialTarget, foe *combat.EncounterActor, encounter *combat.Encounter, technique srd521.Technique, strike int, dice srd521.Dice) (*srd521.TechniqueReceipt, string, error) {
	var modifier int
	var bless string
	if ability := srd521.TechniqueSaveAbility(technique.Effect); ability != "" {
		saves, err := target.PhysicalSaves()
		if err != nil {
			return nil, "", ErrActionRefresh
		}
		modifier = saves[ability]
		if bless, err = rollBlessCast(ctx, tx, campaignID, target.ID, encounter); err != nil {
			return nil, "", err
		}
	}
	r, err := srd521.ResolveTechnique(sheet, technique, strike, modifier, foe.SaveConditions(), bless, srd521.SavedBy(dice, target.ID.String(), target.Name))
	if err != nil {
		return nil, "", ErrActionRefresh
	}
	name := map[string]string{srd521.TechniqueAddle: "Addle", srd521.TechniquePush: "Push", srd521.TechniqueTopple: "Topple"}[technique.Effect]
	text := fmt.Sprintf(" Open Hand Technique, %s:", name)
	save := ""
	if r.Save != nil {
		save = fmt.Sprintf(" %s makes a %s saving throw against DC %d", target.Name, map[string]string{"strength": "Strength", "dexterity": "Dexterity"}[r.Save.Ability], r.DC)
		switch {
		case r.Save.AutomaticFailure != "":
			save += " and fails without a roll: " + r.Save.AutomaticFailure + "."
		case r.Applied:
			save += " and fails."
		default:
			save += " and succeeds. Nothing happens."
		}
	}
	switch {
	case technique.Effect == srd521.TechniqueAddle:
		encounter.DenyOpportunity(target.ID)
		text += fmt.Sprintf(" %s can't make Opportunity Attacks until the start of its next turn.", target.Name)
	case !r.Applied:
		text += save
	case technique.Effect == srd521.TechniquePush:
		if err := encounter.ForcefulPush(technique.Feet); err != nil {
			return nil, "", ErrActionRefresh
		}
		text += save + fmt.Sprintf(" You push it %d feet away; the distance is now %d feet.", technique.Feet, *encounter.Space.DistanceFeet)
	case technique.Effect == srd521.TechniqueTopple:
		foe.Prone = true
		text += save + fmt.Sprintf(" %s has the Prone condition.", target.Name)
	}
	return r, text, nil
}
