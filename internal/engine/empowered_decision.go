package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func empoweredRiderClear(sheet *srd521.CharacterSheet, t uuid.UUID, enc *combat.Encounter, now int) bool {
	_, mark := srd521.MarkRiderOn(sheet.Concentration, t.String(), now)
	return !mark && enc.Cursed(t) != srd521.BestowCurseNecrotic
}
func openEmpoweredWindow(pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, plan *game.CohortPlan, t game.CohortTarget, enc *combat.Encounter, request PreparedAction, attack *srd521.AttackReceipt, now int) bool {
	if enc == nil || enc.Status != "active" || enc.Multi() || enc.Active().ID != pc.ID || t.Kind != "creature" || !enc.IsFoe(t.ID) || plan.Choice != "" || !empoweredRiderClear(sheet, t.ID, enc, now) {
		return false
	}
	// Existing preselected automatic Empowered/Seeking paths are not this
	// optional source. Only ordinary casts or one paid casting-only option.
	if m := plan.Metamagic; m != nil {
		if m.Plan.PointsAfter < 1 || len(m.Picks) != 1 || (m.Picks[0].Option != "subtle-spell" && m.Picks[0].Option != "distant-spell") {
			return false
		}
	}
	if _, err := game.EmpoweredDecisionPlan(pc, sheet, plan.Spell); err != nil {
		return false
	}
	slot := request.Intent.SlotLevel
	sides, ok := srd521.EmpoweredHitSpec(plan.Spell, plan.Level, slot, attack)
	if !ok {
		return false
	}
	attack.TargetID, attack.Target = t.ID.String(), t.Name
	source := &combat.EmpoweredSpellWindow{SeekingSpellWindow: combat.SeekingSpellWindow{CastID: request.ActionID.String(), SpellID: plan.Spell.ID, Slot: slot, Level: plan.Level, RangeFeet: srd521.CohortRange(plan.Spell, plan.Level), KnockOut: plan.KnockOut}, Limit: min(srd521.MetamagicCharismaLimit(sheet), len(attack.DamageDice)), Sides: sides}
	return enc.OpenRoll(combat.RollWindow{Action: combat.RollSpellDamage, Options: []string{srd521.EmpoweredDecision, srd521.EmpoweredAccept}, TargetID: t.ID, Attack: attack, Empowered: source})
}

type EmpoweredDecisionReceipt struct {
	CastID       string                `json:"cast_id"`
	Spell        string                `json:"spell"`
	Choice       string                `json:"choice"`
	Attack       *srd521.AttackReceipt `json:"attack"`
	Reroll       *srd521.EmpoweredRoll `json:"reroll,omitempty"`
	Results      []srd521.CohortResult `json:"results"`
	PointsBefore int                   `json:"points_before"`
	PointsAfter  int                   `json:"points_after"`
	Reason       string                `json:"reason"`
}

func resolveEmpoweredDecision(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, enc *combat.Encounter, request PreparedAction, w *combat.RollWindow, dice srd521.Dice) (any, string, string, string, error) {
	fail := func() (any, string, string, string, error) { return nil, "", "", "", ErrActionRefresh }
	if w == nil || w.Empowered == nil || w.Attack == nil || enc.Active().ID != pc.ID {
		return fail()
	}
	source := w.Empowered
	t := prepared.SeekingTarget
	spell, known := srd521.CohortSpellByID(source.SpellID)
	castID, err := uuid.Parse(source.CastID)
	if t == nil || t.ID != w.TargetID || !known || err != nil || source.Level != pc.Level {
		return fail()
	}
	indices, ok := srd521.EmpoweredChoiceIndices(request.Intent.EntryID, len(w.Attack.DamageDice), source.Limit)
	if !ok {
		return fail()
	}
	now, err := damageClock(ctx, tx, campaignID, enc)
	if err != nil {
		return nil, "", "", "", err
	}
	if !empoweredRiderClear(sheet, t.ID, enc, now) {
		return fail()
	}
	attack := *w.Attack
	receipt := &EmpoweredDecisionReceipt{CastID: source.CastID, Spell: source.SpellID, Choice: request.Intent.EntryID, Attack: &attack}
	receipt.Reason = "Accepted the original damage without spending a Sorcery Point."
	for _, resource := range sheet.Resources {
		if resource.ID == srd521.ResourceSorceryPoints {
			receipt.PointsBefore, receipt.PointsAfter = resource.Current, resource.Current
		}
	}
	if len(indices) > 0 {
		m, err := game.EmpoweredDecisionPlan(pc, sheet, spell)
		if err != nil {
			return fail()
		}
		e, err := srd521.EmpowerRolls(sheet, m, attack.DamageDice, source.Sides, indices, dice)
		if err != nil {
			return fail()
		}
		attack.DamageDice, attack.Damage = e.After, e.Total+attack.SpellBonus
		receipt.Reroll = e
		receipt.PointsBefore, receipt.PointsAfter = m.PointsBefore, m.PointsAfter
		tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,sorcery_points_spent}',to_jsonb(COALESCE((stats#>>'{srd521,features,sorcery_points_spent}')::int,0)+1)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaignID)
		if err != nil {
			return nil, "", "", "", err
		}
		if tag.RowsAffected() != 1 {
			return fail()
		}
		receipt.Reason = fmt.Sprintf("Empowered Spell replaces selected damage dice: %v to %v. One Sorcery Point spent (%d to %d).", e.Before, e.After, m.PointsBefore, m.PointsAfter)
	}
	enc.CloseRoll()
	plan := &game.CohortPlan{Spell: spell, Level: source.Level, KnockOut: source.KnockOut}
	r := &srd521.CohortCastReceipt{RulesVersion: "srd-5.2.1", Spell: spell.ID, Label: spell.Label, SlotLevel: source.Slot}
	original := request
	original.ActionID = castID
	original.Intent.Kind = srd521.SpellCast
	original.Intent.EntryID = spell.ID
	original.Intent.SlotLevel = source.Slot
	cantrip, _ := srd521.AttackSpellByID(spell.ID)
	if _, err = finishResolvedSpellAttack(ctx, tx, campaignID, pc, sheet, plan, *t, enc, original, r, &attack, cantrip, now, "", dice); err != nil {
		return nil, "", "", "", err
	}
	receipt.Results = r.Results
	for _, result := range r.Results {
		receipt.Reason += " " + result.Target + ": " + result.Outcome + "."
	}
	return receipt, "srd_encounter", "Empowered Spell", receipt.Reason, nil
}
