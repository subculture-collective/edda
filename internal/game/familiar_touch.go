package game

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

type FamiliarTouchPlan struct {
	Ruling   srd521.FamiliarTouchRuling
	Familiar CohortTarget
}

func ReadFamiliarTouchRuling(stats []byte) *srd521.FamiliarTouchRuling {
	var outer map[string]json.RawMessage
	if json.Unmarshal(stats, &outer) != nil {
		return nil
	}
	var r srd521.FamiliarTouchRuling
	if json.Unmarshal(outer[srd521.FamiliarTouchKey], &r) != nil || !r.Valid() {
		return nil
	}
	return &r
}
func prepareFamiliarTouch(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, now int, lock bool) (string, error) {
	const unavailable = "Familiar touch delivery needs your living familiar in this encounter, a current touch ruling for a known willing other character, within 100 feet of you, and its own Reaction."
	enc, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return "", err
	}
	r := ReadFamiliarTouchRuling(pc.Stats)
	if enc == nil || enc.Status != "active" || enc.Active().ID != pc.ID || r == nil || pc.CurrentLocationID == nil || r.Scene != *pc.CurrentLocationID || r.Encounter != enc.ID || r.At != now || !*r.Touch {
		return unavailable, nil
	}
	familiar, err := ReadFamiliar(ctx, db, campaign.ID, pc, lock)
	if err != nil || familiar == nil || !familiar.Present || familiar.Target.ID != r.Familiar || familiar.Distance != *r.Distance {
		return unavailable, nil
	}
	reaction := false
	for _, a := range enc.Actors {
		if a.ID == r.Familiar && a.Ally && a.HP > 0 && a.Foe != nil && a.Foe.Summon != nil && a.Foe.Summon.Familiar() && a.Foe.Summon.CasterID == pc.ID.String() && a.Foe.Summon.CastID == familiar.Summon.CastID && !a.ReactionSpent && !a.IsIncapacitated() {
			reaction = true
		}
	}
	if _, err := srd521.DeliverTouch("touch", familiar.Distance, reaction); err != nil {
		return err.Error(), nil
	}
	chars, err := readCohortCharacters(ctx, db, campaign, pc, cohortNeeds{anywhere: true}, lock)
	if err != nil {
		return "", err
	}
	for _, t := range chars {
		if t.ID != r.Target || t.HP <= 0 {
			continue
		}
		var outer map[string]json.RawMessage
		if json.Unmarshal(t.Raw, &outer) != nil {
			continue
		}
		facts, ok := parseSpellTarget(outer[spellTargetKey], pc.ID, pc.CurrentLocationID, false)
		if !ok || facts.Willing == nil || !*facts.Willing {
			continue
		}
		t.Distance = 0
		t.Cover = "none"
		plan.Targets = []CohortTarget{t}
		plan.FamiliarTouch = &FamiliarTouchPlan{Ruling: *r, Familiar: familiar.Target}
		return "", nil
	}
	return unavailable, nil
}
