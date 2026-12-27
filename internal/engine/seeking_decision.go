package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func openSeekingWindow(pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, plan *game.CohortPlan, t game.CohortTarget, enc *combat.Encounter, request PreparedAction, attack *srd521.AttackReceipt, facts srd521.IncomingAttack) bool {
	if enc == nil || enc.Status != "active" || enc.Multi() || enc.Active().ID != pc.ID || t.Kind != "creature" || !enc.IsFoe(t.ID) || plan.Choice != "" || !srd521.SeekingDecisionSpell(plan.Spell.ID) {
		return false
	}
	if m := plan.Metamagic; m != nil {
		if m.Plan.PointsAfter < 1 || len(m.Picks) != 1 || (m.Picks[0].Option != "subtle-spell" && m.Picks[0].Option != "distant-spell") {
			return false
		}
	}
	if _, err := game.SeekingDecisionPlan(pc, sheet, plan.Spell); err != nil {
		return false
	}
	options := srd521.SeekingDecisionOptions(attack)
	if len(options) < 2 {
		return false
	}
	attack.TargetID, attack.Target = t.ID.String(), t.Name
	w := &combat.SeekingSpellWindow{CastID: request.ActionID.String(), SpellID: plan.Spell.ID, Slot: request.Intent.SlotLevel, Level: plan.Level, RangeFeet: srd521.CohortRange(plan.Spell, plan.Level), KnockOut: plan.KnockOut}
	return enc.OpenRoll(combat.RollWindow{Action: combat.RollSpellAttack, Options: options, Attack: attack, TargetID: t.ID, CriticalOnHit: facts.CriticalOnHit, Seeking: w})
}

type SeekingDecisionReceipt struct {
	CastID       string                `json:"cast_id"`
	Spell        string                `json:"spell"`
	Choice       string                `json:"choice"`
	Attack       *srd521.AttackReceipt `json:"attack"`
	Reroll       *srd521.SeekingReroll `json:"reroll,omitempty"`
	Results      []srd521.CohortResult `json:"results,omitempty"`
	PointsBefore int                   `json:"points_before,omitempty"`
	PointsAfter  int                   `json:"points_after,omitempty"`
	Reason       string                `json:"reason"`
}

func resolveSeekingDecision(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, enc *combat.Encounter, request PreparedAction, w *combat.RollWindow, dice srd521.Dice) (any, string, string, string, error) {
	fail := func() (any, string, string, string, error) { return nil, "", "", "", ErrActionRefresh }
	if w == nil || w.Seeking == nil || w.Attack == nil || enc.Active().ID != pc.ID || !slices.Contains(w.Options, request.Intent.EntryID) {
		return fail()
	}
	receipt := &SeekingDecisionReceipt{CastID: w.Seeking.CastID, Spell: w.Seeking.SpellID, Choice: request.Intent.EntryID, Attack: w.Attack}
	if request.Intent.EntryID == srd521.RollAccept {
		enc.CloseRoll()
		receipt.Reason = "Accepted the original " + w.Attack.Weapon + " miss. Nothing more spent or rolled."
		return receipt, "srd_encounter", "Seeking Spell", receipt.Reason, nil
	}
	t := prepared.SeekingTarget
	spell, known := srd521.CohortSpellByID(w.Seeking.SpellID)
	castID, err := uuid.Parse(w.Seeking.CastID)
	if t == nil || t.ID != w.TargetID || !known || err != nil || w.Seeking.Level != pc.Level {
		return fail()
	}
	m, err := game.SeekingDecisionPlan(pc, sheet, spell)
	if err != nil {
		return fail()
	}
	now, err := damageClock(ctx, tx, campaignID, enc)
	if err != nil {
		return nil, "", "", "", err
	}
	ac, err := spellAttackArmorClass(ctx, tx, campaignID, sheet, *t, enc, now)
	if err != nil {
		return nil, "", "", "", err
	}
	index := 0
	if request.Intent.EntryID == srd521.SeekingSecond {
		index = 1
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err = json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, "", "", "", err
	}
	dice = srd521.PowerSpell(&envelope.Build, sheet, spell, m, false, dice)
	attack, reroll, err := srd521.ResolveSeekingSpellAttackAt(sheet, spell, w.Seeking.Level, w.Seeking.Slot, ac, srd521.IncomingAttack{CriticalOnHit: w.CriticalOnHit}, w.Attack, m, index, dice)
	if err != nil {
		return fail()
	}
	enc.CloseRoll()
	receipt.Attack, receipt.Reroll = attack, reroll
	plan := &game.CohortPlan{Spell: spell, Level: w.Seeking.Level, KnockOut: w.Seeking.KnockOut}
	r := &srd521.CohortCastReceipt{RulesVersion: "srd-5.2.1", Spell: spell.ID, Label: spell.Label, SlotLevel: w.Seeking.Slot}
	original := request
	original.ActionID = castID
	original.Intent.Kind = srd521.SpellCast
	original.Intent.EntryID = spell.ID
	original.Intent.SlotLevel = w.Seeking.Slot
	cantrip, _ := srd521.AttackSpellByID(spell.ID)
	if _, err = finishResolvedSpellAttack(ctx, tx, campaignID, pc, sheet, plan, *t, enc, original, r, attack, cantrip, now, "", dice); err != nil {
		return nil, "", "", "", err
	}
	m.PointsAfter = m.PointsBefore
	if err = chargeSeeking(ctx, tx, campaignID, pc, &game.CohortMetamagic{Plan: m, Seeking: true}, r); err != nil {
		return nil, "", "", "", err
	}
	receipt.PointsBefore, receipt.PointsAfter = m.PointsBefore, m.PointsAfter
	receipt.Results = r.Results
	receipt.Reason = fmt.Sprintf("Seeking Spell replaces d20 %d with %d; counted d20 %d. One Sorcery Point spent (%d to %d).", reroll.Before[reroll.ReplacedIndex], reroll.NewFace, reroll.Counted, m.PointsBefore, m.PointsAfter)
	for _, result := range r.Results {
		receipt.Reason += " " + result.Target + ": " + result.Outcome + "."
	}
	return receipt, "srd_encounter", "Seeking Spell", receipt.Reason, nil
}

func (e *Engine) PreviewSeekingDecision(ctx context.Context, campaignID uuid.UUID, choice string) (*game.ActionPreview, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	c, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	result, err := game.PrepareStoredAction(ctx, e.baseDB, c, pc, game.ActionIntent{ActorID: pc.ID, Kind: combat.EncounterRollChoice, EntryID: choice}, false)
	if err != nil {
		return nil, err
	}
	return result.Preview, nil
}
