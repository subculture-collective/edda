package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmGeas speaks the ruled command. A creature that can't understand it
// succeeds, and a suicidal command ends the spell, both without dice. Otherwise
// a failed Wisdom save puts the Geas on the creature. The slot is spent either
// way.
func confirmGeas(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, p *game.GeasPlan, target game.CohortTarget, sheet *srd521.CharacterSheet, encounter *combat.Encounter, r *srd521.CohortCastReceipt, request PreparedAction, dice srd521.Dice) error {
	if p != nil && p.Violation != nil {
		return confirmGeasViolation(ctx, tx, campaignID, pc.ID, p, target, encounter, request.ActionID, r, dice)
	}
	seconds, ok := srd521.GeasDuration(request.Intent.SlotLevel)
	if p == nil || !ok || target.Kind != "creature" {
		return ErrActionRefresh
	}
	result := func(outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: outcome})
	}
	switch {
	case !p.Understands:
		result("can't understand the command and succeeds automatically; no Geas takes hold")
		return nil
	case p.Suicidal:
		result("is given a command that would mean certain death, so the spell ends at once")
		return nil
	case p.Immune:
		result("can't be Charmed, so no Geas takes hold")
		return nil
	}
	saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, target.ID, "wisdom", "none", srd521.SpellSaveDC(sheet), nil)
	if err != nil || saver.Defense == nil {
		return cmpErr(err)
	}
	saved, err := saver.Save.Resolve(dice)
	if err != nil {
		return err
	}
	if saved {
		result(saveWord(true, "wisdom") + "; no Geas takes hold")
		return nil
	}
	effect := srd521.GeasEffect{CastID: request.ActionID.String(), CasterID: pc.ID.String(), Command: p.Command, SlotLevel: request.Intent.SlotLevel, StartedAt: r.TimeAfter}
	lasts := "until Remove Curse, Greater Restoration or Wish ends it"
	if seconds > 0 {
		effect.ExpiresAt = r.TimeAfter + seconds
		lasts = fmt.Sprintf("for %d days", seconds/86400)
	}
	raw, err := json.Marshal(effect)
	if err != nil {
		return err
	}
	if err := guarded(ctx, tx, `UPDATE npcs SET properties=jsonb_set(properties,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, target.ID, campaignID, srd521.GeasKey, raw); err != nil {
		return err
	}
	result(saveWord(false, "wisdom") + ": Charmed by you and under your Geas " + lasts)
	return nil
}

// GeasViolationDeclaration is the GM's account of one act of a creature under a
// Geas. Only an act the GM is certain was directly counter to the command
// qualifies.
type GeasViolationDeclaration struct {
	CastID   uuid.UUID `json:"cast_id"`
	TargetID uuid.UUID `json:"target_id"`
	// Act is "direct", "indirect" or "uncertain".
	Act string `json:"act"`
}

// DeclareGeasViolation records one act directly counter to the owner's
// character's live Geas. It rolls nothing: the caster's follow-up resolves it.
// A later declaration replaces one that is still unresolved.
func (e *Engine) DeclareGeasViolation(ctx context.Context, campaignID, ownerID, actorID uuid.UUID, d GeasViolationDeclaration) (*srd521.GeasViolation, error) {
	tx, done, err := e.beginRuling(ctx, campaignID, ownerID)
	if err != nil {
		return nil, err
	}
	defer done()
	_, pc, err := game.ReadActionSnapshot(ctx, tx, campaignID, actorID, ownerID, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRulingNotFound
	}
	if err != nil {
		return nil, err
	}
	if d.Act != "direct" {
		return nil, RulingRefusal{Reason: "Declare only an act you are certain was directly counter to the command."}
	}
	now, err := game.ReadSpellClock(ctx, tx, campaignID)
	if err != nil {
		return nil, err
	}
	v := srd521.GeasViolation{EventID: uuid.New(), CastID: d.CastID, TargetID: d.TargetID, At: now}
	target, _, reason, err := game.GeasViolated(ctx, tx, campaignID, pc.ID, v, now, true)
	if err != nil {
		return nil, err
	}
	if reason != "" {
		return nil, RulingRefusal{Reason: reason, Conflict: true}
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaignID, srd521.GeasViolationKey, raw); err != nil {
		return nil, err
	}
	if err := recordRuling(ctx, tx, campaignID, "gm_geas_violation", v, fmt.Sprintf("GM ruling: %s acted directly against %s's Geas. Resolve it to roll its damage.", target.Name, pc.Name)); err != nil {
		return nil, err
	}
	return &v, nil
}

// confirmGeasViolation deals the 5d10 Psychic damage of one declared act, marks
// the campaign day it happened on the Geas and consumes the declaration.
func confirmGeasViolation(ctx context.Context, tx pgx.Tx, campaignID, caster uuid.UUID, p *game.GeasPlan, target game.CohortTarget, encounter *combat.Encounter, actionID uuid.UUID, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if p.Effect == nil || target.ID != p.Violation.TargetID || srd521.GeasViolationReason(*p.Effect, *p.Violation, caster.String()) != "" {
		return ErrActionRefresh
	}
	rolls, total, err := srd521.RollGeasDamage(dice)
	if err != nil {
		return err
	}
	if err := guarded(ctx, tx, `UPDATE npcs SET properties=jsonb_set(properties,ARRAY[$3::text,'punished_at'],to_jsonb($4::int)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND properties#>>ARRAY[$3::text,'cast_id']=$5`, target.ID, campaignID, srd521.GeasKey, p.Violation.At, p.Effect.CastID); err != nil {
		return err
	}
	h, err := damageAreaTarget(ctx, tx, campaignID, target.ID, false, []srd521.DamagePart{{Type: "psychic", Amount: total}}, "geas-"+actionID.String(), encounter, dice)
	if err != nil {
		return err
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=stats-$3::text,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, caster, campaignID, srd521.GeasViolationKey); err != nil {
		return err
	}
	outcome := fmt.Sprintf("acted directly against your Geas and takes %d psychic damage", h.Taken) + h.Note
	if h.Killed {
		outcome += " and dies"
	}
	r.Dice, r.Total = rolls, total
	r.Reason = "Your Geas punishes the declared act: no action or slot, at most once each day."
	r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: outcome, DamageDice: rolls})
	return nil
}

// endGeas frees a creature from its Geas.
func endGeas(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID) error {
	return guarded(ctx, tx, `UPDATE npcs SET properties=properties-$3::text,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND properties ? $3::text`, id, campaignID, srd521.GeasKey)
}

// charmByGeas gives a creature joining an encounter the Charmed condition of
// its live Geas, unless its stat block refuses it.
func charmByGeas(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, t game.MartialTarget, foe *combat.EncounterActor, now int) error {
	if slices.ContainsFunc(t.ConditionImmunities(), func(c string) bool { return strings.EqualFold(c, srd521.ConditionCharmed) }) {
		return nil
	}
	var properties []byte
	if err := tx.QueryRow(ctx, `SELECT properties FROM npcs WHERE id=$1 AND campaign_id=$2`, t.ID, campaignID).Scan(&properties); err != nil {
		return err
	}
	if geas, ok := srd521.LiveGeas(properties, now); ok {
		foe.Instances = append(slices.Clone(foe.Instances), geas.Charm())
	}
	return nil
}
