package game

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// Summoned creatures (docs/summons.md). A creature Animate Dead raises keeps
// its NPC row: the cast adds its bond (srd521.SummonKey) and an ally target
// ruling of profile summonTargetProfile naming its caster, copied from the
// remains' ruling. While the caster controls it, it joins the caster's
// encounters as an ally.

// summonTargetProfile is the srd521_target profile of a summoned creature.
const summonTargetProfile = "summon-v1"

// summonTarget is the ruling a summoned creature gets: its caster's ally, at
// the ruled distance, sight and cover of the remains it rose from.
type summonTarget struct {
	Profile  string `json:"profile"`
	ActorID  string `json:"actor_id"`
	Side     string `json:"side"`
	Hidden   bool   `json:"hidden"`
	Distance int    `json:"distance_feet"`
	Sight    bool   `json:"line_of_sight"`
	Cover    string `json:"cover"`
}

// SummonTargetFacts is the target ruling of a creature caster raised where
// the remains lay.
func SummonTargetFacts(caster uuid.UUID, remains CohortTarget) ([]byte, error) {
	return json.Marshal(summonTarget{Profile: summonTargetProfile, ActorID: caster.String(), Side: "ally", Distance: remains.Distance, Sight: true, Cover: remains.Cover})
}

// controlledSummon reads a summoned creature's bond: an ally of caster's,
// still under its control at campaign second now.
func controlledSummon(facts, raw []byte, caster uuid.UUID, now int) (*srd521.Summon, bool) {
	var side struct {
		Profile string `json:"profile"`
		Side    string `json:"side"`
	}
	summon, err := srd521.DecodeSummon(raw)
	if err != nil || summon == nil || json.Unmarshal(facts, &side) != nil || side.Profile != summonTargetProfile || side.Side != "ally" || !summon.Controls(caster.String(), now) {
		return nil, false
	}
	return summon, true
}

// keepControlledSummons drops every summoned creature the player no longer
// controls and binds the others. Other targets pass unchanged.
func keepControlledSummons(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, targets []MartialTarget) ([]MartialTarget, error) {
	now := -1
	out := targets[:0]
	for _, t := range targets {
		profile := struct {
			Profile string `json:"profile"`
		}{}
		_ = json.Unmarshal(t.targetFacts, &profile)
		if len(t.summoned) == 0 && profile.Profile != summonTargetProfile {
			out = append(out, t)
			continue
		}
		if now < 0 {
			var err error
			if now, err = ReadSpellClock(ctx, database, campaign.ID); err != nil {
				return nil, err
			}
		}
		summon, ok := controlledSummon(t.targetFacts, t.summoned, pc.ID, now)
		if !ok {
			continue
		}
		// A steed attacks and saves against with its caster's current numbers,
		// or those of the item it was cast from.
		if summon.Steed() && !summon.FromItem {
			if sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err == nil && sheet.Spellcasting != nil {
				summon.AttackBonus, summon.SaveDC = sheet.Proficiency.Value+sheet.Spellcasting.Modifier.Value, srd521.SpellSaveDC(sheet)
			}
		}
		t.Summon, t.Ally = summon, true
		out = append(out, t)
	}
	return out, nil
}

// readAnimatableRemains offers the remains within Animate Dead's range that a
// trusted ruling names as the bones or corpse of a Medium or Small Humanoid,
// and that no live Gentle Repose protects.
func readAnimatableRemains(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, now int, lock bool) ([]CohortTarget, error) {
	found, err := readCohortRemains(ctx, database, campaign, pc, srd521.AnimateDeadRangeFeet, lock)
	if err != nil {
		return nil, err
	}
	var out []CohortTarget
	for _, t := range found {
		var stored map[string]json.RawMessage
		if json.Unmarshal(t.Raw, &stored) != nil {
			continue
		}
		remains, err := srd521.DecodeAnimateRemains(stored[srd521.AnimateRemainsKey])
		if err != nil || !remains.Animatable() || srd521.UnderGentleRepose(t.Raw, now) {
			continue
		}
		t.Detail = " (" + remains.Remains + ")"
		out = append(out, t)
	}
	return out, nil
}

// readAnimatedDead offers the caster's own Animate Dead creatures it still
// controls within the spell's range, for a cast that reasserts control.
func readAnimatedDead(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, now int, lock bool) ([]CohortTarget, error) {
	if pc.CurrentLocationID == nil {
		return nil, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE OF n"
	}
	rows, err := database.Query(ctx, `SELECT n.id,n.name,COALESCE(n.hp,0),n.updated_at,n.properties->'srd521_target',n.properties FROM npcs n WHERE n.campaign_id=$1 AND n.location_id=$2 AND n.alive AND n.hp>0 AND n.properties->'`+srd521.SummonKey+`'->>'caster_id'=$3::text ORDER BY n.id`+locking, campaign.ID, *pc.CurrentLocationID, pc.ID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CohortTarget
	for rows.Next() {
		t := CohortTarget{Kind: "summon"}
		var facts []byte
		if err := rows.Scan(&t.ID, &t.Name, &t.HP, &t.UpdatedAt, &facts, &t.Raw); err != nil {
			return nil, err
		}
		var stored map[string]json.RawMessage
		if json.Unmarshal(t.Raw, &stored) != nil {
			continue
		}
		summon, ok := controlledSummon(facts, stored[srd521.SummonKey], pc.ID, now)
		space := fixtureSpace(facts)
		if !ok || summon.Source != srd521.AnimateDeadSpell || space.Validate() != nil || *space.DistanceFeet > srd521.AnimateDeadRangeFeet || !*space.LineOfSight || space.Cover == "total" {
			continue
		}
		t.Distance, t.Cover = *space.DistanceFeet, space.Cover
		out = append(out, t)
	}
	return out, rows.Err()
}

// prepareAnimateDead offers Animate Dead's targets: remains to animate, or with
// the reassert choice the caster's creatures. The slot sets how many.
func prepareAnimateDead(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, slot, now int, lock bool) (err error) {
	reassert := plan.Choice == srd521.CohortReassert
	plan.MaxTargets = max(1, srd521.AnimateDeadCount(slot, reassert))
	if reassert {
		plan.Targets, err = readAnimatedDead(ctx, database, campaign, pc, now, lock)
	} else {
		plan.Targets, err = readAnimatableRemains(ctx, database, campaign, pc, now, lock)
	}
	return err
}

// CommandableSummons are the living Animate Dead creatures of the player in
// the encounter within 60 feet of it.
func CommandableSummons(encounter *combat.Encounter, pc uuid.UUID) []combat.EncounterActor {
	var out []combat.EncounterActor
	for _, a := range encounter.Allies() {
		if f := a.Foe; f != nil && f.Summon != nil && f.Summon.Source == srd521.AnimateDeadSpell && f.Summon.CasterID == pc.String() && a.HP > 0 {
			if d := encounter.DistanceTo(a.ID); d >= 0 && d <= srd521.AnimateDeadCommandFeet {
				out = append(out, a)
			}
		}
	}
	return out
}

// prepareSummonCommand previews commanding the player's Animate Dead creatures
// with a Bonus Action: every one within 60 feet follows the same command,
// "attack" (a foe ruled within 5 feet of it, on its turn) or "dodge".
func prepareSummonCommand(p *ActionPreview, intent ActionIntent, encounter *combat.Encounter, pc domain.PlayerCharacter) {
	p.Available, p.Modifier = false, nil
	p.Targets = []ActionTarget{}
	p.CostStatus = "encounter"
	p.SourceIDs = []string{"srd-5.2.1:content/spells/animate-dead"}
	switch {
	case (intent.EntryID != srd521.SummonCommandAttack && intent.EntryID != srd521.SummonCommandDodge) || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0:
		p.Reason = "Choose the command: attack or dodge."
	case len(CommandableSummons(encounter, pc.ID)) == 0:
		p.Reason = "No creature you made with Animate Dead is in this encounter within 60 feet of you."
	case !encounter.Budget.BonusAction:
		p.Reason = "bonus action already spent"
	default:
		names := ""
		for i, a := range CommandableSummons(encounter, pc.ID) {
			if i > 0 {
				names += ", "
			}
			names += a.Name
		}
		what := "attacks a foe ruled within 5 feet of it, or holds when none is"
		if intent.EntryID == srd521.SummonCommandDodge {
			what = "takes the Dodge action"
		}
		p.Options = []string{fmt.Sprintf("Animate Dead: %s follows the command until it is done: on each of its turns it %s. With no command it takes the Dodge action.", names, what)}
		p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
		p.Available, p.Reason = true, ""
	}
}
