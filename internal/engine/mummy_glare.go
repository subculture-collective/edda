package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// mummyGroupNote is the turn of a Mummy among several creatures.
const mummyGroupNote = "The Mummy takes no action: Edda supports its Dreadful Glare and Multiattack only against one character alone."

type mummyGlareReceipt struct {
	Save srd521.SaveRoll `json:"save"`
	// Target is the foe a Mummy on the player's side used it on.
	Target  string `json:"target,omitempty"`
	Outcome string `json:"outcome"`
	Source  string `json:"source"`
}

// mummyGlare uses Dreadful Glare on the player: as the Mummy's Action, or with
// multiattack as the part of a Multiattack its Action already paid for.
func (r *emanationRun) mummyGlare(ctx context.Context, e *combat.Encounter, multiattack bool) error {
	target := e.MummyGlareTarget()
	if multiattack {
		target = e.MummySees()
	}
	if target == uuid.Nil {
		r.areaNotes = append(r.areaNotes, "Dreadful Glare needs one visible creature within 60 feet.")
		return nil
	}
	mummy := e.Active().ID
	immune, err := r.glareImmune(ctx, e, mummy, target)
	if err != nil {
		return err
	}
	if immune {
		r.areaNotes = append(r.areaNotes, "You are still immune to this Mummy’s Dreadful Glare.")
		return nil
	}
	if !multiattack {
		if err := e.SpendMummyGlare(target); err != nil {
			return ErrActionRefresh
		}
	}
	ward, err := mindWard(ctx, r.tx, r.campaignID, e, mummy, target, srd521.ConditionFrightened)
	if err != nil {
		return err
	}
	if ward != "" {
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("The Mummy uses Dreadful Glare, but %s keeps it from frightening you.", ward))
		return nil
	}
	saver, err := saverForFacts(ctx, r.tx, r.campaignID, mummy, target, "wisdom", "none", srd521.MummyGlareDC, e, nil)
	if err != nil {
		return err
	}
	return r.glareSave(ctx, e, mummy, target, "", saver.notSpell())
}

// allyGlare is the Dreadful Glare of a Mummy that fights for the player, as the
// part of its Multiattack that follows its Fists: on the foe it struck, or when
// that one fell on another beside it.
func (r *emanationRun) allyGlare(ctx context.Context, e *combat.Encounter, mummy, struck uuid.UUID) error {
	foe := encounterActor(e, struck)
	if foe == nil || !foe.Standing() {
		foe = e.EngagedFoe(mummy)
	}
	if !activeEncounter(e) || foe == nil || !e.CanSee(mummy, foe.ID) {
		return nil
	}
	immune, err := r.glareImmune(ctx, e, mummy, foe.ID)
	if err != nil || immune {
		return err
	}
	saver, err := statBlockSaver(ctx, r.tx, r.campaignID, mummy, foe, "wisdom", srd521.MummyGlareDC, e)
	if err != nil {
		return err
	}
	if saver == nil {
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("Dreadful Glare needs a supported Wisdom save of %s.", foe.Name))
		return nil
	}
	return r.glareSave(ctx, e, mummy, foe.ID, foe.Name, saver)
}

// glareImmune reports a creature that succeeded on its save against this Mummy's
// Dreadful Glare within the last 24 hours.
func (r *emanationRun) glareImmune(ctx context.Context, e *combat.Encounter, mummy, target uuid.UUID) (immune bool, err error) {
	now, err := r.now(ctx, e)
	if err != nil {
		return false, err
	}
	err = r.tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM srd521_mummy_glare_immunities WHERE campaign_id=$1
	    AND source_id=$2 AND recipient_id=$3 AND expires_at>$4)`, r.campaignID, mummy, target, now).Scan(&immune)
	return immune, err
}

const dreadfulGlare = "Dreadful Glare"

// waitsForCountercharm is the outcome of a failed save that the Bard may still answer.
const waitsForCountercharm = "waiting"

// immuneToGlare makes a creature immune to this Mummy's Dreadful Glare for 24 hours.
func immuneToGlare(ctx context.Context, tx pgx.Tx, campaign, mummy, target uuid.UUID, now int) error {
	_, err := tx.Exec(ctx, `INSERT INTO srd521_mummy_glare_immunities(campaign_id,source_id,recipient_id,expires_at)
		VALUES($1,$2,$3,$4) ON CONFLICT(campaign_id,source_id,recipient_id) DO UPDATE SET expires_at=EXCLUDED.expires_at`,
		campaign, mummy, target, now+srd521.MummyGlareImmunitySeconds)
	return err
}

// glareSave makes the save of a creature Dreadful Glare is used on: name is a foe's,
// or empty for the player.
func (r *emanationRun) glareSave(ctx context.Context, e *combat.Encounter, mummy, target uuid.UUID, name string, saver *areaSaver) error {
	saver.against(srd521.ConditionFrightened)
	watch := watchRoll(e, target)
	save, err := saver.Save.Roll(r.dice)
	if err != nil {
		return err
	}
	receipt := mummyGlareReceipt{Save: save, Target: name, Source: srd521.MummyGlareSource}
	note := "Dreadful Glare: "
	if name != "" {
		note = "Dreadful Glare on " + name + ": "
	}
	note += fmt.Sprintf("Wisdom saving throw %d against DC %d%s.", save.Total, save.DC, saver.from())
	if name == "" {
		waits, err := r.offerCountercharm(ctx, e, mummy, saver, save, dreadfulGlare, srd521.ConditionFrightened, srd521.MummyGlareSource)
		if err != nil {
			return err
		}
		if waits {
			receipt.Outcome = waitsForCountercharm
			r.mummyGlareSaves, r.areaNotes = append(r.mummyGlareSaves, receipt), append(r.areaNotes, note+" Failure.")
			return nil
		}
	}
	outcome, more, err := r.settleGlare(ctx, e, mummy, target, save.Success)
	if err != nil {
		return err
	}
	receipt.Outcome = outcome
	note += more
	r.mummyGlareSaves = append(r.mummyGlareSaves, receipt)
	r.areaNotes = append(r.areaNotes, note)
	return watch.noteSave(ctx, r.tx, r.campaignID, e, mummy, dreadfulGlare, "wisdom", save)
}

// settleGlare is what a save against Dreadful Glare comes to, and how the turn tells it.
func (r *emanationRun) settleGlare(ctx context.Context, e *combat.Encounter, mummy, target uuid.UUID, success bool) (outcome, note string, err error) {
	if success {
		now, err := r.now(ctx, e)
		if err != nil {
			return "", "", err
		}
		return "immune-to-this-mummy", " Success: immune to this Mummy’s Dreadful Glare for 24 hours.", immuneToGlare(ctx, r.tx, r.campaignID, mummy, target, now)
	}
	instance := srd521.ConditionInstance{ID: "mummy-glare:" + uuid.NewString(), Condition: srd521.ConditionFrightened, Source: srd521.MummyGlareSource, Creator: mummy.String()}
	applied, err := ApplyConditionInstance(ctx, r.tx, r.campaignID, target, e, instance, r.dice)
	if err != nil {
		return "", "", err
	}
	if !applied.Applied {
		return "immune-to-condition", " Failure: immune to Frightened.", nil
	}
	e.AddTimed(combat.TimedCondition{HolderID: target, InstanceID: instance.ID, Source: instance.Source, EndsOn: mummy, SkipApplied: true})
	return "frightened", " Failure: Frightened until the end of the Mummy’s next turn.", nil
}

// npcRottingFist is what a Rotting Fist that hit does to a creature other than the
// player: one it dropped to 0 Hit Points is dust, and any other is cursed.
func npcRottingFist(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, e *combat.Encounter, target uuid.UUID, hp int, attack *srd521.AttackReceipt) error {
	if hp <= 0 {
		attack.Condition = srd521.RottingFistDust
		return dustCreature(ctx, tx, campaignID, target)
	}
	now, err := damageClock(ctx, tx, campaignID, e)
	if err != nil {
		return err
	}
	placed, err := curseCreature(ctx, tx, campaignID, target, srd521.Curse{ID: uuid.NewString(), Source: srd521.RottingFistSource, StartedAt: now})
	if err != nil {
		return err
	}
	attack.Condition = srd521.RottingFistHeld
	if placed {
		attack.Condition = srd521.RottingFistCursed
		e.Rot(target, true)
	}
	return nil
}

// applyRottingFist puts the curse of a Rotting Fist that hit on the player. A
// character the hit killed is dust, and nothing is cursed.
func applyRottingFist(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, e *combat.Encounter, target uuid.UUID, action string, attack *srd521.AttackReceipt) error {
	if !e.Foe.TurnsToDust(action) || attack.Outcome != "hit" && attack.Outcome != "critical-hit" || attack.ZeroHP != nil && attack.ZeroHP.After.Dead {
		return nil
	}
	now, err := damageClock(ctx, tx, campaignID, e)
	if err != nil {
		return err
	}
	placed, err := PlaceCurse(ctx, tx, campaignID, target, srd521.Curse{ID: uuid.NewString(), Source: srd521.RottingFistSource, StartedAt: now})
	if err != nil {
		return err
	}
	attack.Condition = srd521.RottingFistHeld
	if placed {
		attack.Condition = srd521.RottingFistCursed
		e.Rot(target, true)
	}
	return nil
}
