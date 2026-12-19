package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

type mummyGlareReceipt struct {
	Save    srd521.SaveRoll `json:"save"`
	Outcome string          `json:"outcome"`
	Source  string          `json:"source"`
}

func (r *emanationRun) mummyGlare(ctx context.Context, e *combat.Encounter) error {
	target := e.MummyGlareTarget()
	if target == uuid.Nil {
		r.areaNotes = append(r.areaNotes, "Dreadful Glare needs one visible creature within 60 feet in the supported two-actor encounter.")
		return nil
	}
	mummy := e.Active().ID
	now, err := r.now(ctx, e)
	if err != nil {
		return err
	}
	var immune bool
	if err = r.tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM srd521_mummy_glare_immunities WHERE campaign_id=$1
	    AND source_id=$2 AND recipient_id=$3 AND expires_at>$4)`, r.campaignID, mummy, target, now).Scan(&immune); err != nil {
		return err
	}
	if immune {
		r.areaNotes = append(r.areaNotes, "You are still immune to this Mummy’s Dreadful Glare.")
		return nil
	}
	if err := e.SpendMummyGlare(target); err != nil {
		return ErrActionRefresh
	}
	saver, err := saverForFacts(ctx, r.tx, r.campaignID, mummy, target, "wisdom", "none", srd521.MummyGlareDC, e, nil)
	if err != nil {
		return err
	}
	save, err := saver.Save.Roll(r.dice)
	if err != nil {
		return err
	}
	receipt := mummyGlareReceipt{Save: save, Outcome: "immune-to-condition", Source: srd521.MummyGlareSource}
	note := fmt.Sprintf("Dreadful Glare: Wisdom saving throw %d against DC %d.", save.Total, save.DC)
	if save.Success {
		if _, err = r.tx.Exec(ctx, `INSERT INTO srd521_mummy_glare_immunities(campaign_id,source_id,recipient_id,expires_at)
		        VALUES($1,$2,$3,$4) ON CONFLICT(campaign_id,source_id,recipient_id) DO UPDATE SET expires_at=EXCLUDED.expires_at`,
			r.campaignID, mummy, target, now+srd521.MummyGlareImmunitySeconds); err != nil {
			return err
		}
		receipt.Outcome = "immune-to-this-mummy"
		note += " Success: immune to this Mummy’s Dreadful Glare for 24 hours."
	} else {
		instance := srd521.ConditionInstance{ID: "mummy-glare:" + r.actionID.String(), Condition: srd521.ConditionFrightened, Source: srd521.MummyGlareSource, Creator: mummy.String()}
		applied, err := ApplyConditionInstance(ctx, r.tx, r.campaignID, target, e, instance, r.dice)
		if err != nil {
			return err
		}
		if applied.Applied {
			e.AddTimed(combat.TimedCondition{HolderID: target, InstanceID: instance.ID, Source: instance.Source, EndsOn: mummy, SkipApplied: true})
			receipt.Outcome = "frightened"
			note += " Failure: Frightened until the end of the Mummy’s next turn."
		} else {
			note += " Failure: immune to Frightened."
		}
	}
	r.mummyGlareSaves = append(r.mummyGlareSaves, receipt)
	r.areaNotes = append(r.areaNotes, note)
	return nil
}
