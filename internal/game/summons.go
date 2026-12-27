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
	"github.com/jackc/pgx/v5"
)

// Summoned creatures (docs/summons.md). A creature Animate Dead or Create Undead
// raises keeps its NPC row: the cast adds its bond (srd521.SummonKey) and an ally target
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
	// Foe is the foe roster's stat block of a creature that has one.
	Foe *srd521.FoeStatBlock `json:"foe,omitempty"`
}

// SummonTargetFacts is the target ruling of a creature caster raised where
// the remains lay. foe is its roster stat block, or nil.
func SummonTargetFacts(caster uuid.UUID, remains CohortTarget, foe *srd521.FoeStatBlock) ([]byte, error) {
	return json.Marshal(summonTarget{Profile: summonTargetProfile, ActorID: caster.String(), Side: "ally", Distance: remains.Distance, Sight: true, Cover: remains.Cover, Foe: foe})
}

// summonForm is the form of its Shape-Shift that a summoned creature's ruling holds, or "".
func summonForm(facts []byte) string {
	var ruling summonTarget
	if json.Unmarshal(facts, &ruling) != nil || ruling.Foe == nil {
		return ""
	}
	return ruling.Foe.Form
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
				sheet = sheet.Caster(srd521.FindSteedSpell)
				summon.AttackBonus, summon.SaveDC = sheet.Proficiency.Value+sheet.Spellcasting.Modifier.Value, srd521.SpellSaveDC(sheet)
			}
		}
		t.Summon, t.Ally = summon, true
		if foe := summon.Roster(); foe != nil {
			t.Foe = foe
			// A familiar keeps the form that its Shape-Shift gave it.
			if summon.Familiar() {
				t.Foe = foe.InForm(summonForm(t.targetFacts))
			}
		}
		out = append(out, t)
	}
	return out, nil
}

// readAnimatableRemains offers the remains within a raising spell's range that a
// trusted ruling names as those of a Medium or Small Humanoid, and that no live
// Gentle Repose protects. Create Undead raises corpses only, not bones, and
// neither spell raises dust.
func readAnimatableRemains(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, spell srd521.CohortSpell, now int, lock bool) ([]CohortTarget, error) {
	found, err := readCohortRemains(ctx, database, campaign, pc, spell.RangeFeet, lock)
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
		if err != nil || !remains.Animatable() || spell.ID == srd521.CreateUndeadSpell && remains.Remains != "corpse" || srd521.UnderGentleRepose(t.Raw, now) || srd521.LeftNoBody(t.Raw) {
			continue
		}
		t.Detail = " (" + remains.Remains + ")"
		out = append(out, t)
	}
	return out, nil
}

// readRaisedUndead offers the undead the caster raised with spell and still
// controls within its range, for a cast that reasserts control.
func readRaisedUndead(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, spell srd521.CohortSpell, now int, lock bool) ([]CohortTarget, error) {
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
		if !ok || summon.Source != spell.ID || summon.Wight != "" || space.Validate() != nil || *space.DistanceFeet > spell.RangeFeet || !*space.LineOfSight || space.Cover == "total" {
			continue
		}
		t.Distance, t.Cover, t.Summon = *space.DistanceFeet, space.Cover, summon.Kind
		out = append(out, t)
	}
	return out, rows.Err()
}

// prepareRaising offers the targets of a spell that raises undead: remains, or
// with the reassert choice the undead the caster raised with it. The slot sets how
// many. It returns what else keeps the spell from being cast.
func prepareRaising(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, slot, now int, lock bool) (blocked string, err error) {
	reassert := plan.Choice == srd521.CohortReassert
	count := srd521.AnimateDeadCount(slot, reassert)
	if plan.Spell.ID == srd521.CreateUndeadSpell {
		plan.Slot = slot
		kind := srd521.UndeadKind(plan.Choice)
		count = srd521.CreateUndeadCount(kind, slot)
		switch {
		case !srd521.Night(now) && !plan.Spell.Wished:
			return "Create Undead can be cast only at night, from 18:00 to 06:00.", nil
		case count == 0:
			return fmt.Sprintf("A %s takes a level %d slot.", titled(kind), map[bool]int{true: 9, false: 8}[kind == srd521.FoeMummy]), nil
		}
		// The stones are its Material component, one for each corpse. An item's
		// casting waives them.
		if !reassert && plan.Item == nil && plan.Spell.Costly {
			stones, err := ownedComponents(ctx, database, campaign.ID, pc.ID, srd521.BlackOnyxID, srd521.BlackOnyxMinGP, lock)
			if err != nil {
				return "", err
			}
			if stones == 0 {
				return fmt.Sprintf("Create Undead needs a black onyx stone worth %d GP or more for each corpse. It isn't used up.", srd521.BlackOnyxMinGP), nil
			}
			count = min(count, stones)
		}
	}
	plan.MaxTargets = max(1, count)
	if reassert {
		plan.Targets, err = readRaisedUndead(ctx, database, campaign, pc, plan.Spell, now, lock)
	} else {
		plan.Targets, err = readAnimatableRemains(ctx, database, campaign, pc, plan.Spell, now, lock)
	}
	return "", err
}

// undeadSources is the condition on an NPC row n that a raising spell made it, or True
// Polymorph out of an object, or that it serves a caster (service_spells.go): it obeys its
// caster for a time and stays afterwards.
const undeadSources = `n.properties->'` + srd521.SummonKey + `'->>'source' IN ('` + srd521.AnimateDeadSpell + `','` + srd521.CreateUndeadSpell + `','` + srd521.FingerOfDeathSpell + `','` + srd521.TruePolymorphSpell + `','` + srd521.PlanarBindingSpell + `','` + srd521.PlanarAllySpell + `','` + srd521.SimulacrumSpell + `')`

// raisedUndead is such a creature of a character, with the campaign second its
// control ends or ended, or 0 for control without an end.
type raisedUndead struct {
	Name, Spell string
	Until       int
}

func (u raisedUndead) obeys(now int) bool { return u.Until == 0 || u.Until > now }

// readRaised reads the undead at a character's place that it raised, and the creatures it
// made of objects.
func readRaised(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID) ([]raisedUndead, error) {
	rows, err := database.Query(ctx, `SELECT n.name,n.properties->'`+srd521.SummonKey+`'->>'source',(n.properties->'`+srd521.SummonKey+`'->>'controlled_until')::int FROM npcs n
 JOIN player_characters c ON c.id=$2 AND c.campaign_id=n.campaign_id AND c.current_location_id=n.location_id
 WHERE n.campaign_id=$1 AND n.alive AND n.hp>0 AND `+undeadSources+` AND n.properties->'`+srd521.SummonKey+`'->>'caster_id'=$2::uuid::text ORDER BY 2,3,1,n.id`, campaign, actor)
	if err != nil {
		return nil, fmt.Errorf("read raised undead: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[raisedUndead])
}

// undeadLines tell the storyteller of the undead beside a character that it
// raised: the ones that obey it, and the ones whose control has ended.
func undeadLines(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int) ([]string, error) {
	raised, err := readRaised(ctx, database, campaign, actor)
	if err != nil {
		return nil, err
	}
	var obey, loose, made, out []string
	for _, u := range raised {
		switch {
		case (srd521.Summon{Source: u.Spell}).Serves():
			// servantLine tells of these.
		case u.Spell == srd521.TruePolymorphSpell:
			// shapeLines tell of the ones that no longer obey.
			if u.obeys(now) {
				made = append(made, fmt.Sprintf("%s (for another %s)", u.Name, srd521.TimeLeft(u.Until-now)))
			}
		case u.Until == 0:
			obey = append(obey, u.Name+" (for good)")
		case u.obeys(now):
			obey = append(obey, fmt.Sprintf("%s (for another %s)", u.Name, srd521.TimeLeft(u.Until-now)))
		default:
			loose = append(loose, u.Name)
		}
	}
	if len(obey) > 0 {
		out = append(out, "raised undead that obey it and fight on its side: "+strings.Join(obey, ", "))
	}
	if len(made) > 0 {
		out = append(out, "creatures it made of objects, which obey it and fight on its side: "+strings.Join(made, ", "))
	}
	if len(loose) > 0 {
		out = append(out, "raised undead that no longer obey it and act as such creatures do: "+strings.Join(loose, ", ")+". They stay until something destroys them, and can be the foes of a fight")
	}
	return out, nil
}

// UndeadCapability is the sheet's entry for the undead a raising spell made that
// obey the character, or for its animated objects, which it can command in a fight.
func UndeadCapability(spell string) string { return "undead:" + spell }

// projectUndead lists the undead beside a character that obey it on its sheet.
func projectUndead(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, sheet *srd521.CharacterSheet, now int) error {
	raised, err := readRaised(ctx, database, campaign, actor)
	if err != nil {
		return err
	}
	names, order := map[string][]string{}, []string{}
	for _, u := range raised {
		if !u.obeys(now) {
			continue
		}
		if len(names[u.Spell]) == 0 {
			order = append(order, u.Spell)
		}
		name := u.Name
		if u.Until > 0 {
			name = fmt.Sprintf("%s (%s left)", name, srd521.TimeLeft(u.Until-now))
		}
		names[u.Spell] = append(names[u.Spell], name)
	}
	for _, id := range order {
		spell, _ := srd521.CohortSpellByID(id)
		what := "undead"
		if id == srd521.TruePolymorphSpell {
			what = "creatures"
		} else if (srd521.Summon{Source: id}).Serves() {
			what = "servants"
		}
		sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: UndeadCapability(id), Label: fmt.Sprintf("Your %s from %s: %s", what, spell.Label, strings.Join(names[id], ", ")), SourceID: srd521.SourceID(id)})
	}
	return nil
}

// releaseUndead makes the undead at a place whose control has ended, and the creatures made
// of objects, creatures like any other, so that they can join a fight against whoever
// raised them.
func releaseUndead(ctx context.Context, database statedb.DBTX, campaign, location uuid.UUID) error {
	now, err := ReadSpellClock(ctx, database, campaign)
	if err != nil {
		return err
	}
	if _, err := database.Exec(ctx, `UPDATE npcs n SET properties=n.properties-'`+srd521.SummonKey+`'-'srd521_target',updated_at=clock_timestamp()
 WHERE n.campaign_id=$1 AND n.location_id=$2 AND n.alive AND `+undeadSources+` AND (n.properties->'`+srd521.SummonKey+`'->>'controlled_until')::int BETWEEN 1 AND $3`, campaign, location, now); err != nil {
		return fmt.Errorf("release undead: %w", err)
	}
	return nil
}

// CommandableSummons are the living creatures the player made or bound with spell in the
// encounter, within the reach of the spell's commands.
func CommandableSummons(encounter *combat.Encounter, pc uuid.UUID, spell string) []combat.EncounterActor {
	var out []combat.EncounterActor
	for _, a := range encounter.Allies() {
		if f := a.Foe; f != nil && f.Summon != nil && f.Summon.Source == spell && f.Summon.CasterID == pc.String() && !f.Summon.Released() && a.HP > 0 {
			if d := encounter.DistanceTo(a.ID); d >= 0 && d <= srd521.CommandFeet(spell) {
				out = append(out, a)
			}
		}
	}
	return out
}

// prepareSummonCommand previews a command to the undead the player raised, or the
// objects it animated, with one spell. It is a Bonus Action, except that Finger of
// Death's Zombies, True Polymorph's creatures, giant insects and servants follow a spoken
// order, which costs nothing. Every one within the spell's reach follows the same command: "attack" (go to the nearest foe and attack it, on
// its turn) or "dodge".
func prepareSummonCommand(p *ActionPreview, intent ActionIntent, encounter *combat.Encounter, pc domain.PlayerCharacter) {
	p.Available, p.Modifier = false, nil
	p.Targets = []ActionTarget{}
	p.CostStatus = "encounter"
	source, command, ok := srd521.UndeadCommand(intent.EntryID)
	if !ok || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		p.Reason = "Choose the command: attack or dodge."
		return
	}
	spell, _ := srd521.CohortSpellByID(source)
	p.SourceIDs = []string{srd521.SourceID(source)}
	undead := CommandableSummons(encounter, pc.ID, source)
	spoken := srd521.SpokenOrder(source)
	switch {
	case len(undead) == 0 && (srd521.Summon{Source: source}).Serves():
		p.Reason = fmt.Sprintf("No creature that serves you through %s is in this encounter within %d feet of you.", spell.Label, srd521.CommandFeet(source))
	case len(undead) == 0:
		p.Reason = fmt.Sprintf("No creature you made with %s is in this encounter within %d feet of you.", spell.Label, srd521.CommandFeet(source))
	case !spoken && !encounter.Budget.BonusAction:
		p.Reason = "bonus action already spent"
	case spoken && encounter.Silenced(pc.ID):
		p.Reason = "They can't hear an order from inside a Silence."
	default:
		names := make([]string, len(undead))
		for i, a := range undead {
			names[i] = a.Name
		}
		what := "goes to the nearest foe and attacks it"
		if command == srd521.SummonCommandDodge {
			what = "takes the Dodge action"
		}
		p.Options = []string{fmt.Sprintf("%s: the command goes to %s. Until it is done, each of them %s on each of its turns. With no command it takes the Dodge action.", spell.Label, strings.Join(names, ", "), what)}
		p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
		if spoken {
			p.Costs = []ActionCost{}
		}
		p.Available, p.Reason = true, ""
	}
}
