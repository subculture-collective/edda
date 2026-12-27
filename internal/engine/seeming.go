package engine

import (
	"context"
	"encoding/json"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type seemingDice struct {
	d     srd521.Dice
	draws []srd521.SeemingDie
}

func (d *seemingDice) Intn(n int) int {
	v := d.d.Intn(n)
	d.draws = append(d.draws, srd521.SeemingDie{Sides: n, Face: v + 1})
	return v
}

// NoteLuck passes a Luck reroll on to the confirmation's dice.
func (d *seemingDice) NoteLuck(r srd521.LuckReroll) {
	if noter, ok := d.d.(srd521.LuckNoter); ok {
		noter.NoteLuck(r)
	}
}
func confirmSeeming(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, p *game.CohortPlan, targets []game.CohortTarget, req PreparedAction, sheet *srd521.CharacterSheet, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if pc.CurrentLocationID == nil || p.Choice != "" || r.SlotLevel < 5 || len(targets) < 1 || len(targets) > srd521.SeemingMaxWitnesses {
		return ErrActionRefresh
	}
	out := &srd521.SeemingCastReceipt{Cast: req.ActionID, End: r.TimeAfter + srd521.SeemingSeconds, Digests: []string{}}
	for _, t := range targets {
		i := slices.IndexFunc(p.Seeming, func(x game.SeemingTargetPlan) bool { return x.Recipient == t.ID })
		if i < 0 || t.Kind != "character" && t.Kind != "self" {
			return ErrActionRefresh
		}
		d := p.Seeming[i]
		if !game.ValidateDisguiseRuling(ctx, tx, campaign, pc.UserID, t.ID, d.Disguise, true) {
			return ErrActionRefresh
		}
		outcome := "Visual appearance changes; actual body and gear remain unchanged."
		if !d.Willing {
			save, err := saverFor(ctx, tx, campaign, pc.ID, pc.CurrentLocationID, t.ID, "charisma", "none", srd521.SpellSaveDC(sheet), nil)
			if err != nil {
				return err
			}
			if !save.Character {
				return ErrActionRefresh
			}
			recorder := &seemingDice{d: dice}
			roll, err := save.Save.Roll(recorder)
			if err != nil {
				return err
			}
			out.Saves = append(out.Saves, srd521.SeemingSave{Recipient: t.ID, Dice: recorder.draws, Saved: roll.Success})
			if roll.Success {
				r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: "Charisma saving throw succeeds: appearance unchanged."})
				continue
			}
			outcome = "Charisma saving throw fails. " + outcome
		}
		m := srd521.SeemingMark{Cast: req.ActionID, Caster: pc.ID, Recipient: t.ID, Start: r.TimeAfter, DC: srd521.SpellSaveDC(sheet), Slot: r.SlotLevel, Ruling: d.Disguise}
		if !m.Live(r.TimeAfter) {
			return ErrActionRefresh
		}
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT stats->$3::text FROM player_characters WHERE campaign_id=$1 AND id=$2 FOR UPDATE`, campaign, t.ID, srd521.SeemingMarkKey).Scan(&raw); err != nil {
			return err
		}
		var marks []srd521.SeemingMark
		if len(raw) > 0 && json.Unmarshal(raw, &marks) != nil {
			return ErrActionRefresh
		}
		marks = slices.DeleteFunc(marks, func(x srd521.SeemingMark) bool { return !x.Live(r.TimeAfter) })
		if len(marks) >= 64 {
			return ErrActionRefresh
		}
		marks = append(marks, m)
		encoded, err := json.Marshal(marks)
		if err != nil {
			return err
		}
		if err = guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaign, t.ID, srd521.SeemingMarkKey, encoded); err != nil {
			return err
		}
		out.Digests = append(out.Digests, m.Digest())
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	r.Seeming = out
	return nil
}

func saveSeemingDiscerned(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, m srd521.SeemingMark, action uuid.UUID, now int) error {
	var outer map[string]json.RawMessage
	var known []srd521.SeemingDiscerned
	if json.Unmarshal(pc.Stats, &outer) != nil || (len(outer[srd521.SeemingDiscernedKey]) > 0 && json.Unmarshal(outer[srd521.SeemingDiscernedKey], &known) != nil) {
		return ErrActionRefresh
	}
	known = slices.DeleteFunc(known, func(x srd521.SeemingDiscerned) bool {
		return x.End <= now || x.Cast == m.Cast && x.Recipient == m.Recipient
	})
	if len(known) >= 64 {
		return ErrActionRefresh
	}
	known = append(known, srd521.SeemingDiscerned{Cast: m.Cast, Recipient: m.Recipient, Action: action, End: m.Start + srd521.SeemingSeconds})
	raw, err := json.Marshal(known)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaign, pc.ID, srd521.SeemingDiscernedKey, raw)
}
func confirmSeemingInspection(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, p *game.StoredAction, req PreparedAction, dice srd521.Dice) (*srd521.SeemingInspectionReceipt, error) {
	target, ok, touch := srd521.SeemingObservationTarget(req.Intent.Kind, req.Intent.EntryID)
	if p.SeemingObservation == nil || !ok || p.SeemingObservation.Touch != touch || req.Intent.ActorID != pc.ID || req.TargetID != uuid.Nil {
		return nil, ErrActionRefresh
	}
	m, a, now := p.SeemingObservation.Mark, p.SeemingObservation.Audience, p.SeemingObservation.Now
	if target != m.Recipient || !slices.Contains(a.Observers, pc.ID) || touch && !slices.Contains(a.TouchObservers, pc.ID) {
		return nil, ErrActionRefresh
	}
	r := &srd521.SeemingInspectionReceipt{Cast: m.Cast, Recipient: m.Recipient, OutcomeText: "You have not discerned this appearance."}
	if touch {
		r.Discerned = true
		r.OutcomeText = "Physical inspection contradicts this body's apparent form or gear; the illusion is not solid."
	} else {
		conditions, err := srd521.DecodeConditions(pc.Stats)
		if err != nil {
			return nil, ErrActionRefresh
		}
		guidance, err := game.GuidanceCastID(ctx, tx, campaign, pc.ID, "investigation", now)
		if err != nil {
			return nil, err
		}
		enhanced, err := game.EnhanceAbilityCastID(ctx, tx, campaign, pc.ID, "intelligence", now)
		if err != nil {
			return nil, err
		}
		check, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Tester: pc.ID.String(), Ability: "intelligence", Skill: "investigation", Guidance: guidance, Enhanced: enhanced, Conditions: &conditions}, srd521.Difficulty{Value: m.DC, OutcomeKnown: true}, dice)
		if err != nil {
			return nil, err
		}
		receipt := check.PlayerReceipt()
		r.Check = &receipt
		r.Discerned = check.Success()
		if r.Discerned {
			r.OutcomeText = "You discern that this specific appearance is a disguise."
		}
	}
	if r.Discerned {
		if err := saveSeemingDiscerned(ctx, tx, campaign, pc, m, req.ActionID, now); err != nil {
			return nil, err
		}
	}
	return r, nil
}
func confirmSeemingDismiss(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, p *game.StoredAction, req PreparedAction) (*srd521.SeemingDismissReceipt, error) {
	d := p.SeemingDismiss
	if d == nil || req.Intent.Kind != srd521.SeemingDismiss || req.Intent.EntryID != d.Cast.String() || req.Intent.ActorID != pc.ID || req.TargetID != uuid.Nil || len(d.Marks) == 0 {
		return nil, ErrActionRefresh
	}
	for _, m := range d.Marks {
		if m.Cast != d.Cast || m.Caster != pc.ID || !m.Live(d.Now) || !game.VerifiedSeeming(ctx, tx, campaign, m) {
			return nil, ErrActionRefresh
		}
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT stats->$3::text FROM player_characters WHERE campaign_id=$1 AND id=$2 FOR UPDATE`, campaign, m.Recipient, srd521.SeemingMarkKey).Scan(&raw); err != nil {
			return nil, err
		}
		var marks []srd521.SeemingMark
		if json.Unmarshal(raw, &marks) != nil {
			return nil, ErrActionRefresh
		}
		before := len(marks)
		marks = slices.DeleteFunc(marks, func(x srd521.SeemingMark) bool {
			return x.Cast == d.Cast && x.Caster == pc.ID && x.Recipient == m.Recipient
		})
		if before-len(marks) != 1 {
			return nil, ErrActionRefresh
		}
		encoded, err := json.Marshal(marks)
		if err != nil {
			return nil, err
		}
		if err = guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaign, m.Recipient, srd521.SeemingMarkKey, encoded); err != nil {
			return nil, err
		}
	}
	return &srd521.SeemingDismissReceipt{Kind: srd521.SeemingDismiss, Cast: d.Cast, Caster: pc.ID, Count: len(d.Marks)}, nil
}
