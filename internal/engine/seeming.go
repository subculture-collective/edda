package engine

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"slices"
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
