package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// timedRangerOutcome reports the saved expiry rather than the base spell
// duration when the cast was extended.
func timedRangerOutcome(effect srd521.RangerEffect, outcome string) string {
	if !effect.Extended {
		return outcome
	}
	base, actual := srd521.RangerEffectSeconds(effect.Spell), effect.ExpiresAt-effect.StartedAt
	hourText := func(seconds int) string {
		if seconds == 3600 {
			return "for 1 hour"
		}
		return fmt.Sprintf("for %d hours", seconds/3600)
	}
	return strings.Replace(outcome, hourText(base), hourText(actual), 1)
}

// storeRangerEffect saves one cast's Longstrider, Barkskin or Darkvision on a
// character, in the cast's transaction. Casts of one spell never combine: the
// stored list keeps each on its own clock and the sheet reads the one that
// governs.
func storeRangerEffect(ctx context.Context, tx pgx.Tx, campaignID, recipient uuid.UUID, effect srd521.RangerEffect, now int) error {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, recipient, campaignID).Scan(&stats); err != nil {
		return err
	}
	stored, err := srd521.DecodeRangerEffects(stats)
	if err != nil {
		return ErrActionRefresh
	}
	encoded, err := json.Marshal(srd521.AddRangerEffect(stored, effect, now))
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.RangerEffectsKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, encoded, recipient, campaignID)
	if err == nil && tag.RowsAffected() != 1 {
		err = ErrActionRefresh
	}
	return err
}

// confirmRanger commits one Ranger spell's effect in the cast's transaction.
func confirmRanger(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	plan := prepared.Cohort
	spell := plan.Spell
	result := func(t game.CohortTarget, outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	switch spell.ID {
	case srd521.ConjureWoodlandBeingsSpell:
		r.Results = append(r.Results, srd521.CohortResult{Target: "Conjure Woodland Beings", Outcome: "nature spirits flit in a 10-foot Emanation around you for up to 10 minutes of Concentration; in an encounter a creature you can see saves when it enters or ends its turn there; while it lasts you can Disengage with a Bonus Action"})
	case srd521.CommuneNatureSpell:
		if len(plan.Answers) != 3 && len(plan.Answers) != 1 {
			return ErrActionRefresh
		}
		for _, answer := range plan.Answers {
			r.Results = append(r.Results, srd521.CohortResult{Target: "Nature", Outcome: answer})
		}
	case srd521.LongstriderSpell, srd521.BarkskinSpell, srd521.DarkvisionSpell, srd521.WaterBreathingSpell, srd521.WaterWalkSpell, srd521.NondetectionSpell:
		if spell.ID == srd521.NondetectionSpell {
			if err := consumeMaterial(ctx, tx, campaignID, pc.ID, plan.Material); err != nil {
				return err
			}
		}
		for _, t := range targets {
			effect := srd521.NewRangerSpellEffect(spell.ID, request.ActionID.String(), pc.ID.String(), r.TimeAfter, r.Metamagic)
			if err := storeRangerEffect(ctx, tx, campaignID, t.ID, effect, r.TimeAfter); err != nil {
				return err
			}
			switch spell.ID {
			case srd521.LongstriderSpell:
				result(t, "gains +10 feet of Speed for 1 hour")
			case srd521.BarkskinSpell:
				result(t, "has an Armor Class of 17 if it is lower, for 1 hour")
			case srd521.WaterBreathingSpell:
				result(t, timedRangerOutcome(effect, "can breathe underwater for 24 hours and keeps its normal respiration"))
			case srd521.WaterWalkSpell:
				result(t, timedRangerOutcome(effect, "can move across liquid surfaces as if they were harmless solid ground for 1 hour; a Bonus Action passes from a surface into the liquid and back, and lava's heat still hurts"))
			case srd521.NondetectionSpell:
				result(t, "can't be targeted by Divination magic or perceived through magical scrying sensors for 8 hours. Diamond dust consumed")
			default:
				result(t, timedRangerOutcome(effect, "has Darkvision out to 150 feet for 8 hours"))
			}
		}
	case srd521.ComprehendLanguagesSpell, srd521.SpeakWithAnimalsSpell, srd521.SeeInvisibilitySpell, srd521.TonguesSpell, srd521.TrueSeeingSpell, srd521.JumpSpell, srd521.TelepathicBondSpell:
		return confirmCoverageEffect(ctx, tx, campaignID, pc, plan, targets, request, r)
	case srd521.PassWithoutTrace:
		r.Results = append(r.Results, srd521.CohortResult{Target: "Pass without Trace", Outcome: "a concealing 30-foot Emanation surrounds you for up to 1 hour: you and the creatures you chose have a +10 bonus to Dexterity (Stealth) checks while inside it. Tracks are not simulated"})
		for _, t := range targets {
			if t.ID != pc.ID {
				result(t, "is covered by it while within 30 feet of you")
			}
		}
	case srd521.HexSpell:
		if plan.Choice == srd521.CohortMove {
			result(targets[0], "is now cursed by your Hex: the same cast, ability, duration and concentration, no new slot")
			break
		}
		result(targets[0], fmt.Sprintf("is cursed for up to %d hours: each attack roll of yours that hits it deals 1d6 more Necrotic damage, and it has Disadvantage on %s ability checks", srd521.HexSeconds(r.SlotLevel)/3600, plan.Choice))
	case srd521.HuntersMarkSpell:
		if plan.Choice == srd521.CohortMove {
			result(targets[0], "is now marked by your Hunter's Mark: the same cast, duration and concentration, no new slot")
			break
		}
		result(targets[0], fmt.Sprintf("is marked for up to %d hours: each attack roll of yours that hits it deals 1d6 more Force damage", srd521.HuntersMarkSeconds(r.SlotLevel)/3600))
	case srd521.EnhanceAbilitySpell:
		for _, t := range targets {
			result(t, fmt.Sprintf("has Advantage on %s ability checks for up to 1 hour", plan.Choice))
		}
	case srd521.StoneskinSpell:
		if err := consumeMaterial(ctx, tx, campaignID, pc.ID, plan.Material); err != nil {
			return err
		}
		result(targets[0], "has Resistance to Bludgeoning, Piercing and Slashing damage for up to 1 hour. Diamond dust consumed")
	case srd521.GoodberrySpell:
		properties, err := json.Marshal(map[string]any{
			"srd521_id":         srd521.GoodberrySpell,
			srd521.GoodberryKey: map[string]any{"cast_id": request.ActionID.String(), "caster_id": pc.ID.String(), "created_at": r.TimeAfter, "expires_at": r.TimeAfter + srd521.GoodberrySeconds},
		})
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `WITH created AS (INSERT INTO items(campaign_id,player_character_id,name,description,item_type,rarity,properties,quantity) SELECT $1,$2,'Goodberry','A berry made by the Goodberry spell; it lasts 24 hours.','consumable','common',$3::jsonb,1 FROM generate_series(1,$4::int) RETURNING id) INSERT INTO srd521_goodberry_sources(item_id,campaign_id,cast_id,caster_id,holder_id,created_at,expires_at) SELECT id,$1,$5,$2,$2,$6,$7 FROM created`, campaignID, pc.ID, properties, srd521.GoodberryCount, request.ActionID, r.TimeAfter, r.TimeAfter+srd521.GoodberrySeconds)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != srd521.GoodberryCount {
			return ErrActionRefresh
		}
		result(targets[0], fmt.Sprintf("creates %d berries you carry; each lasts 24 hours uneaten", srd521.GoodberryCount))
	case srd521.FindTrapsSpell:
		for _, trap := range plan.Traps {
			r.Results = append(r.Results, srd521.CohortResult{Target: "A trap", Outcome: "is present within 120 feet: " + trap.Danger})
		}
		if len(plan.Traps) == 0 {
			r.Results = append(r.Results, srd521.CohortResult{Target: "Traps", Outcome: "none is sensed within 120 feet in your line of sight; this does not establish that none is present"})
		}
	default:
		return confirmWave2(ctx, tx, campaignID, pc, prepared, sheet, targets, encounter, request, r, dice)
	}
	return nil
}

// markHit is the extra damage of a live Hunter's Mark or Hex that a hit dealt.
type markHit struct {
	Extra *srd521.ExtraDamage
	Rider srd521.MarkRider
	HP    int
	Taken int
}

// Note is the sentence a hit's text adds for the mark.
func (m *markHit) Note() string {
	return fmt.Sprintf(" %s adds %d (%s) %s damage; %d taken.", m.Rider.Label, m.Extra.Damage, joinFaces(m.Extra.Dice), damageTypeLabel(m.Rider.DamageType), m.Taken)
}

// Record stores the extra damage on the attack receipt under its own spell.
func (m *markHit) Record(attack *srd521.AttackReceipt) {
	if m.Rider.Label == "Bestow Curse" {
		attack.BestowCurse = m.Extra
		return
	}
	if m.Rider.DamageType == "necrotic" {
		attack.Hex = m.Extra
		return
	}
	attack.HuntersMark = m.Extra
}

func damageTypeLabel(t string) string { return strings.ToUpper(t[:1]) + t[1:] }

// huntersMarkDamage rolls the extra damage of the caster's live Hunter's Mark
// (1d6 Force) or Hex (1d6 Necrotic) for an attack roll that hit target, and
// deals it to the creature as its own damage instance. It returns nil for a
// miss, an unmarked target or no mark.
func huntersMarkDamage(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, sheet *srd521.CharacterSheet, target uuid.UUID, now int, outcome string, encounter *combat.Encounter, dice srd521.Dice) (*markHit, error) {
	rider, ok := srd521.MarkRiderOn(sheet.Concentration, target.String(), now)
	var extra *srd521.ExtraDamage
	var err error
	switch {
	case ok:
		// A Ranger with Foe Slayer rolls a d10 for its own Hunter's Mark; a Hex
		// stays a d6.
		die := srd521.HuntersMarkDie
		if rider.Label == "Hunter's Mark" {
			die = srd521.HuntersMarkDieOf(sheet)
		}
		extra, err = srd521.RollHuntersMarkDie(outcome, die, dice)
	case activeEncounter(encounter) && encounter.Cursed(target) == srd521.BestowCurseNecrotic:
		// Bestow Curse's necrotic curse: the caster's concentration is on the
		// curse, so no Hex or Hunter's Mark competes with it.
		rider = srd521.MarkRider{Label: "Bestow Curse", DamageType: "necrotic"}
		extra, err = srd521.RollBestowCurse(outcome, dice)
	default:
		return nil, nil
	}
	if err != nil || extra == nil {
		return nil, err
	}
	hp, taken, _, err := damageCreature(ctx, tx, campaignID, target, srd521.DamagePart{Type: rider.DamageType, Amount: extra.Damage}, encounter)
	return &markHit{Extra: extra, Rider: rider, HP: hp, Taken: taken}, err
}

// PreviewJumpDismissal lists the acting character's own ongoing casts.
func (e *Engine) PreviewJumpDismissal(ctx context.Context, campaign uuid.UUID) (*game.ActionPreview, error) {
	prepared, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: game.DismissJump})
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}

// The preparation locked every affected character. Remove only this cast,
// retaining other spells and overlapping casts in their original order.
func dismissJump(ctx context.Context, tx pgx.Tx, campaign, caster, cast uuid.UUID, recipients []uuid.UUID) error {
	for _, recipient := range recipients {
		tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.RangerEffectsKey+`}',
    (SELECT COALESCE(jsonb_agg(effect ORDER BY n),'[]'::jsonb)
     FROM jsonb_array_elements(stats->'`+srd521.RangerEffectsKey+`') WITH ORDINALITY AS effects(effect,n)
     WHERE NOT effect @> jsonb_build_object('spell','jump','caster_id',$1::text,'cast_id',$2::text))),
    updated_at=clock_timestamp() WHERE campaign_id=$3 AND id=$4`, caster.String(), cast.String(), campaign, recipient)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrActionRefresh
		}
	}
	return nil
}
