package engine

import (
	"context"
	"encoding/json"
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
func confirmGeas(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, p *game.GeasPlan, target game.CohortTarget, sheet *srd521.CharacterSheet, r *srd521.CohortCastReceipt, request PreparedAction, dice srd521.Dice) error {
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
