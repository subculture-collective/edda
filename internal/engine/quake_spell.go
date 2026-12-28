package engine

import (
	"context"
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

// quake is one tremor of an Earthquake, with what it did so far.
type quake struct {
	tx        pgx.Tx
	campaign  uuid.UUID
	caster    uuid.UUID
	location  *uuid.UUID
	cast      string
	dc        int
	encounter *combat.Encounter
	dice      srd521.Dice
	results   []srd521.CohortResult
	effects   []*srd521.EffectReceipt
}

func (q *quake) tell(id uuid.UUID, name, outcome string) {
	entry := srd521.CohortResult{Target: name, Outcome: outcome}
	if id != uuid.Nil {
		entry.TargetID = id.String()
	}
	q.results = append(q.results, entry)
}

// quakeVictim is a creature that an Earthquake can hurt.
type quakeVictim struct {
	id     uuid.UUID
	name   string
	player bool
}

// victim reads creature id. It returns nil for one that is dead, or out of the fight's
// reach.
func (q *quake) victim(ctx context.Context, id uuid.UUID) (*quakeVictim, error) {
	if activeEncounter(q.encounter) {
		if a := encounterActor(q.encounter, id); a != nil {
			if a.HP <= 0 && !a.Player || q.encounter.Away(id) {
				return nil, nil
			}
			return &quakeVictim{id, a.Name, a.Player}, nil
		}
	}
	v := &quakeVictim{id: id, player: true}
	err := q.tx.QueryRow(ctx, `SELECT name FROM player_characters WHERE id=$1 AND campaign_id=$2 AND stats#>'{srd521_death_saves,dead}' IS DISTINCT FROM 'true'::jsonb`, id, q.campaign).Scan(&v.name)
	if err == pgx.ErrNoRows {
		v.player = false
		err = q.tx.QueryRow(ctx, `SELECT name FROM npcs WHERE id=$1 AND campaign_id=$2 AND alive`, id, q.campaign).Scan(&v.name)
	}
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return v, err
}

// saves is the creature's Dexterity saving throw against the spell, and the words for it.
func (q *quake) saves(ctx context.Context, id uuid.UUID) (bool, string, error) {
	return savesWith(ctx, q.tx, q.campaign, q.caster, q.location, id, "dexterity", q.dc, q.encounter, q.dice)
}

// shakes has a creature on the ground save or fall Prone and lose its Concentration.
func (q *quake) shakes(ctx context.Context, id uuid.UUID) error {
	name, player := "", false
	if a := encounterActor(q.encounter, id); a != nil && activeEncounter(q.encounter) {
		// Even at the bottom of a fissure the ground shakes.
		if !q.encounter.Shaken(id) {
			return nil
		}
		name, player = a.Name, a.Player
	} else if v, err := q.victim(ctx, id); err != nil || v == nil {
		return err
	} else {
		name, player = v.name, v.player
	}
	saved, says, err := q.saves(ctx, id)
	if err != nil {
		return err
	}
	if saved {
		q.tell(id, name, says+" and keeps its footing")
		return nil
	}
	falls, err := q.fells(ctx, id, player)
	if err != nil {
		return err
	}
	broken, err := q.distracts(ctx, id, player, srd521.ConcentrationEarthquake)
	if err != nil {
		return err
	}
	q.tell(id, name, says+" and "+falls+broken)
	return nil
}

// fells knocks a creature Prone. It returns the words for that. Outside a fight only a
// character has a record that keeps it.
func (q *quake) fells(ctx context.Context, id uuid.UUID, player bool) (string, error) {
	fighting := activeEncounter(q.encounter) && encounterActor(q.encounter, id) != nil
	if !fighting && !player {
		return "falls Prone", nil
	}
	stands, err := standing(ctx, q.tx, q.campaign, id, player, q.encounter)
	if err != nil {
		return "", err
	}
	if !stands {
		return "stays Prone", nil
	}
	lands, err := ApplyConditionInstance(ctx, q.tx, q.campaign, id, q.encounter, srd521.ConditionInstance{ID: "quake:" + id.String(), Condition: srd521.ConditionProne, Source: srd521.SourceID(srd521.EarthquakeSpell)}, q.dice)
	if err != nil {
		return "", err
	}
	if !lands.Applied {
		return "can't be knocked Prone", nil
	}
	return "falls Prone", nil
}

// distracts breaks the Concentration of a creature, with no saving throw, through this
// event. It returns the words that follow.
func (q *quake) distracts(ctx context.Context, id uuid.UUID, player bool, event string) (string, error) {
	if !player {
		if !activeEncounter(q.encounter) {
			return "", nil
		}
		ended := q.encounter.EndFoeCasts(id)
		if q.encounter.RevealFoe(id) || len(ended) > 0 {
			return " and loses its Concentration", nil
		}
		return "", nil
	}
	var hp int
	if err := q.tx.QueryRow(ctx, `SELECT hp FROM player_characters WHERE id=$1 AND campaign_id=$2`, id, q.campaign).Scan(&hp); err != nil {
		return "", err
	}
	effects, err := applyConcentrationEvents(ctx, q.tx, q.campaign, id, hp, []srd521.ConcentrationEvent{{Kind: event}}, q.encounter, q.dice)
	if err != nil || len(effects) == 0 {
		return "", err
	}
	q.effects = append(q.effects, effects...)
	return " and loses its Concentration", nil
}

// batters deals the tremor's damage to every structure and brings down those that have no
// Hit Points left. What still stands stays in the ruling.
func (q *quake) batters(ctx context.Context, r *game.QuakeRuling) error {
	still := []game.QuakeStructure{}
	for n, s := range r.Structures {
		s.HP -= srd521.QuakeStructureDamage
		if s.HP > 0 {
			outcome := fmt.Sprintf("takes %d Bludgeoning damage and has %d Hit Points left", srd521.QuakeStructureDamage, s.HP)
			if !activeEncounter(q.encounter) {
				outcome += fmt.Sprintf("; it takes as much again every 6 seconds and collapses after %d", 6*srd521.QuakeTremors(s.HP))
			}
			q.tell(uuid.Nil, s.Name(), outcome)
			still = append(still, s)
			continue
		}
		if err := q.collapses(ctx, s, n); err != nil {
			return err
		}
	}
	r.Structures = still
	return nil
}

// collapses brings down structure n on whoever is within half its height.
func (q *quake) collapses(ctx context.Context, s game.QuakeStructure, n int) error {
	near := []*quakeVictim{}
	for _, id := range s.Near {
		v, err := q.victim(ctx, id)
		if err != nil {
			return err
		}
		if v != nil {
			near = append(near, v)
		}
	}
	outcome := fmt.Sprintf("takes %d Bludgeoning damage and collapses", srd521.QuakeStructureDamage)
	if len(near) == 0 {
		q.tell(uuid.Nil, s.Name(), outcome)
		return nil
	}
	_, total, _, err := srd521.RollSpellDamage(srd521.QuakeCollapseDice, 6, "bludgeoning", q.dice)
	if err != nil {
		return err
	}
	q.tell(uuid.Nil, s.Name(), fmt.Sprintf("%s: %d Bludgeoning damage to whoever is within %d feet of it, or half on a successful save", outcome, total, srd521.RubbleReach(s.Height)))
	key := q.cast
	if activeEncounter(q.encounter) {
		key += "-" + turnKey(q.encounter)
	}
	for _, v := range near {
		saved, says, err := q.saves(ctx, v.id)
		if err != nil {
			return err
		}
		amount := total
		if saved {
			amount /= 2
		}
		h, err := damageAreaTarget(ctx, q.tx, q.campaign, v.id, v.player, []srd521.DamagePart{{Type: "bludgeoning", Amount: amount}}, fmt.Sprintf("rubble-%d-%s-%s", n, v.id, key), q.encounter, q.dice)
		if err != nil {
			return err
		}
		outcome := fmt.Sprintf("%s and takes %d Bludgeoning damage", says, h.Taken)
		if !saved && !h.Killed {
			held, err := q.buries(ctx, v)
			if err != nil {
				return err
			}
			outcome += held
		}
		if v.player && h.Note != "" && !strings.HasPrefix(h.Note, " (") {
			outcome += "."
		}
		q.tell(v.id, v.name, outcome+h.Note)
	}
	return nil
}

// buries knocks a creature Prone and holds it under the rubble. Outside a fight nothing
// but the story keeps it there.
func (q *quake) buries(ctx context.Context, v *quakeVictim) (string, error) {
	falls, err := q.fells(ctx, v.id, v.player)
	if err != nil {
		return "", err
	}
	free := fmt.Sprintf("until it makes a DC %d Strength (Athletics) check as an action", srd521.RubbleDC)
	if !activeEncounter(q.encounter) || encounterActor(q.encounter, v.id) == nil {
		return ", " + falls + " and is buried in the rubble " + free, nil
	}
	held, err := ApplyConditionInstance(ctx, q.tx, q.campaign, v.id, q.encounter, srd521.Rubble(q.cast), q.dice)
	if err != nil {
		return "", err
	}
	if held.Immune {
		return ", " + falls + " and gets clear of the rubble", nil
	}
	return ", " + falls + " and is buried in the rubble, Restrained " + free, nil
}

// splits opens 1d6 fissures, one under each creature that the caster named while there are
// enough.
func (q *quake) splits(ctx context.Context, r *game.QuakeRuling) error {
	n, err := srd521.RollFissures(q.dice)
	if err != nil {
		return err
	}
	depths, told := make([]int, n), make([]string, n)
	for i := range depths {
		if depths[i], err = srd521.RollFissureDepth(q.dice); err != nil {
			return err
		}
		told[i] = fmt.Sprint(depths[i])
	}
	opens := "1 fissure opens"
	if n > 1 {
		opens = fmt.Sprintf("%d fissures open", n)
	}
	q.tell(uuid.Nil, "Earthquake", fmt.Sprintf("%s from edge to edge of the area, 10 feet wide and %s feet deep", opens, strings.Join(told, ", ")))
	under := r.Under
	r.Open, r.Under = false, nil
	for _, id := range under {
		if len(depths) == 0 {
			return nil
		}
		v, err := q.victim(ctx, id)
		if err != nil {
			return err
		}
		if v == nil || activeEncounter(q.encounter) && encounterActor(q.encounter, id) != nil && !q.encounter.Shaken(id) {
			continue
		}
		depth := depths[0]
		depths = depths[1:]
		saved, says, err := q.saves(ctx, id)
		if err != nil {
			return err
		}
		if saved {
			q.tell(id, v.name, says+" and moves with the edge of a fissure")
			continue
		}
		hurt, err := landsHard(ctx, q.tx, q.campaign, id, v.player, depth, "fissure-", q.encounter, q.dice)
		if err != nil {
			return err
		}
		q.tell(id, v.name, fmt.Sprintf("%s and falls %d feet into a fissure", says, depth)+hurt)
		if activeEncounter(q.encounter) {
			q.encounter.Swallow(id, depth)
		}
	}
	return nil
}

// others are the ruled creatures without the caster.
func (q *quake) others(ids []uuid.UUID) []uuid.UUID {
	return slices.DeleteFunc(slices.Clone(ids), func(id uuid.UUID) bool { return id == q.caster })
}

// applyQuake is the tremor of an Earthquake as it is cast. It reports whether the spell
// lasts: a caster that the tremor throws down loses its Concentration with it.
func applyQuake(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, ruled *game.CohortArea, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) (bool, error) {
	if ruled.Ruling.Quake == nil {
		return false, ErrActionRefresh
	}
	now := *ruled.Ruling.Quake
	q := &quake{tx: tx, campaign: campaign, caster: pc.ID, location: pc.CurrentLocationID, cast: request.ActionID.String(), dc: dc, encounter: encounter, dice: dice}
	q.tell(uuid.Nil, "Earthquake", "an intense tremor rips through the ruled 100-foot-radius circle of ground, Difficult Terrain while you concentrate; at the end of each of your turns it comes again; ruled in it: "+ruled.Names())
	for _, id := range q.others(ruled.Ruling.Creatures) {
		if err := q.shakes(ctx, id); err != nil {
			return false, err
		}
	}
	if err := q.batters(ctx, &now); err != nil {
		return false, err
	}
	if slices.Contains(ruled.Ruling.Creatures, pc.ID) {
		if err := q.shakes(ctx, pc.ID); err != nil {
			return false, err
		}
	}
	lasts, err := concentrates(ctx, tx, campaign, pc.ID, q.cast)
	if err != nil {
		return false, err
	}
	// Outside a fight the turn is over at once, and the fissures open with it.
	if now.Open && lasts && !activeEncounter(encounter) {
		if err := q.splits(ctx, &now); err != nil {
			return false, err
		}
	}
	r.Results = append(r.Results, q.results...)
	return lasts, game.SaveQuake(ctx, tx, campaign, pc.ID, now)
}

// quakeTurnEnd is the tremor at the end of the caster's turn. Fissures open at the end of
// the turn on which the spell was cast. The caster's own saving throw comes last, because
// the spell ends when it fails.
func (r *emanationRun) quakeTurnEnd(ctx context.Context, encounter *combat.Encounter, zone *combat.SpellZone) error {
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	ruling, ok := ruleFor(encounter, caster, zone.Spell, zone.Slot)
	if !ok || ruling.Quake == nil {
		return nil
	}
	dc, err := caster.zoneDC(zone)
	if err != nil {
		return err
	}
	now := *ruling.Quake
	q := &quake{tx: r.tx, campaign: r.campaignID, caster: caster.ID, location: caster.Location, cast: zone.CastID, dc: dc, encounter: encounter, dice: r.dice}
	for _, id := range q.others(ruling.Creatures) {
		if err := q.shakes(ctx, id); err != nil {
			return err
		}
	}
	if err := q.batters(ctx, &now); err != nil {
		return err
	}
	if now.Open && activeEncounter(encounter) {
		if err := q.splits(ctx, &now); err != nil {
			return err
		}
	}
	if slices.Contains(ruling.Creatures, caster.ID) {
		if err := q.shakes(ctx, caster.ID); err != nil {
			return err
		}
	}
	if len(q.results) > 0 {
		r.areaNotes = append(r.areaNotes, "Your Earthquake shakes the ground.")
	}
	for _, x := range q.results {
		r.areaNotes = append(r.areaNotes, x.Target+" "+strings.TrimSuffix(x.Outcome, ".")+".")
	}
	r.concentration = append(r.concentration, q.effects...)
	if err := game.SaveQuake(ctx, r.tx, r.campaignID, caster.ID, now); err != nil {
		return err
	}
	return r.syncAreas(ctx, encounter)
}

// climbsOut is the start of the turn of a creature that is down in a fissure. It reports
// that the turn is over: the creature is still down there, or the climb took its action.
// Rubble that holds it has to go first.
func (r *emanationRun) climbsOut(ctx context.Context, encounter *combat.Encounter) (bool, error) {
	creature := encounter.Active()
	if encounter.Budget.Turned || encounter.Budget.Commanded != "" || creature.IsIncapacitated() || creature.CantTakeActions() {
		return true, nil
	}
	if dug, err := r.digsOut(ctx, encounter); err != nil || dug {
		return dug, err
	}
	feet, over := encounter.ClimbOut()
	switch left := encounter.Active().Depth; {
	case feet == 0:
		r.areaNotes = append(r.areaNotes, creature.Name+" can't climb out of the fissure.")
	case left > 0:
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s climbs %d feet and is still %d feet down in the fissure.", creature.Name, feet, left))
	default:
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s climbs %d feet, out of the fissure.", creature.Name, feet))
	}
	return over, nil
}

// digsOut is the action of a creature that is on fire or that rubble, ice or a piece of gear
// holds: it puts the fire out, or makes a check to get free. It reports that the creature took
// it. One that can't succeed does something else.
func (r *emanationRun) digsOut(ctx context.Context, encounter *combat.Encounter) (bool, error) {
	if r.smothers(encounter) {
		return true, nil
	}
	held := encounter.Trapped()
	if held == nil {
		return false, nil
	}
	if srd521.HeldGear(*held) != "" {
		return r.slipsGear(ctx, encounter, *held)
	}
	if held.Source == srd521.IceSource {
		return r.breaksFree(ctx, encounter, *held, srd521.TrappedDC(*held), srd521.FreezingSphereSpell, "break out of the ice", "breaks out of the ice")
	}
	return r.breaksFree(ctx, encounter, *held, srd521.TrappedDC(*held), srd521.EarthquakeSpell, "dig itself out of the rubble", "digs itself out of the rubble")
}

// breaksFree is the active creature's action to get out of what holds it with a Strength
// (Athletics) check: it tries to do something, and does it. It reports that the creature
// took the action. One that can't succeed does something else.
func (r *emanationRun) breaksFree(ctx context.Context, encounter *combat.Encounter, held srd521.ConditionInstance, dc int, spell, tries, does string) (bool, error) {
	creature := encounter.Active()
	if !encounter.Budget.Action {
		return false, nil
	}
	check, known := game.FoeCheck(encounter, creature.ID, "athletics", "str")
	if !known || check.Modifier+20 < dc {
		return false, nil
	}
	encounter.Budget.Action = false
	hampered, err := r.hampered(ctx, encounter, creature, "strength")
	if err != nil {
		return false, err
	}
	free, err := srd521.AreaSave{Creature: creatureRoller(creature), Test: "Strength (Athletics) check", DC: dc, Modifier: check.Modifier, Advantage: check.Advantage || encounter.Strengthened(creature.ID, "strength"), Disadvantage: hampered}.Resolve(r.dice)
	if err != nil {
		return false, err
	}
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: strings.TrimPrefix(held.ID, srd521.EscapableInstancePrefix(held.Source)), Spell: spell, CreatureID: creature.ID.String(), Creature: creature.Name, Trigger: "action", Success: free, SourceIDs: []string{srd521.SourceID(spell)}}
	receipt.Reason = creature.Name + " takes its action to " + tries + " with a Strength (Athletics) check and fails."
	if free {
		encounter.Escape(held.ID)
		receipt.Reason = creature.Name + " takes its action and " + does + " with a Strength (Athletics) check."
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return true, nil
}
