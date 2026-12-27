package game

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

type FamiliarTouchPlan struct {
	Ruling   srd521.FamiliarTouchRuling
	Familiar CohortTarget
}

// touchedBy is the familiar that can deliver plan's spell to target in a fight, or nil when
// the spell isn't one that it delivers or its caster is near enough.
func (p *CohortPlan) touchedBy(encounter *combat.Encounter, target uuid.UUID) *combat.EncounterActor {
	if encounter == nil || encounter.Status != "active" || !srd521.FamiliarDelivers(p.Spell) {
		return nil
	}
	return encounter.TouchedBy(target)
}

// deliverTouches has the familiar deliver the touch to each target that only it is beside.
// The touch, and its attack roll, comes from there.
func (p *CohortPlan) deliverTouches(encounter *combat.Encounter, preview *ActionPreview) {
	if !srd521.FamiliarDelivers(p.Spell) {
		return
	}
	var by *combat.EncounterActor
	for i := range p.Targets {
		t := &p.Targets[i]
		familiar := p.touchedBy(encounter, t.ID)
		if familiar != nil {
			by = familiar
			t.Distance, t.Cover, t.SwordOrigin = weaponAttackFeet, "none", true
		}
		for j := range preview.Targets {
			if o := &preview.Targets[j]; o.ID == t.ID && o.ReachFeet > 0 {
				o.ReachFeet = p.Spell.RangeFeet
				if familiar != nil {
					label, told := strings.CutSuffix(o.Label, ")")
					if o.ReachFeet = 0; told {
						o.Label = label + ", touched by your familiar)"
					} else {
						o.Label += " (touched by your familiar)"
					}
				}
			}
		}
	}
	if by != nil {
		preview.SourceIDs = append(preview.SourceIDs, srd521.FamiliarTouchSource)
		preview.Options = append(preview.Options, by.Name+" can deliver the touch to a creature beside it. That takes its Reaction, not yours.")
	}
}

// DeliverTouch spends the Reaction of the familiar that delivers plan's spell to target, and
// returns what it did, or "" when the caster touches the target.
func (p *CohortPlan) DeliverTouch(encounter *combat.Encounter, target CohortTarget) string {
	familiar := p.touchedBy(encounter, target.ID)
	if familiar == nil {
		return ""
	}
	familiar.ReactionSpent = true
	return fmt.Sprintf(" %s delivers the touch to %s with its Reaction.", familiar.Name, target.Name)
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
