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

// storm is one later turn of a Storm of Vengeance or a Tsunami, with what it did so far.
type storm struct {
	quake
	spell srd521.CohortSpell
	turn  int
}

// comes resolves what the spell does as its turn starts. zone is nil outside a fight.
func (s *storm) comes(ctx context.Context, ruling game.AreaRuling, zone *combat.SpellZone) error {
	open := []uuid.UUID{}
	for _, id := range ruling.Creatures {
		shut, err := spellShut(ctx, s.tx, s.campaign, s.encounter, id, s.spell.ID)
		if err != nil {
			return err
		}
		if !shut {
			open = append(open, id)
		}
	}
	ruling.Creatures = open
	if s.spell.ID == srd521.TsunamiSpell {
		return s.rolls(ctx, ruling, zone)
	}
	return s.rains(ctx, ruling)
}

// rains is a later turn of a Storm of Vengeance. The caster's own damage comes last, since
// it can end the spell.
func (s *storm) rains(ctx context.Context, ruling game.AreaRuling) error {
	now, ok := srd521.StormTurnOf(s.turn)
	if !ok {
		return nil
	}
	d := now.Damage
	_, total, _, err := srd521.RollSpellDamage(d.Count, d.Sides, d.Type, s.dice)
	if err != nil {
		return err
	}
	kind := capitalWord(d.Type) + " damage"
	struck, told := ruling.Creatures, fmt.Sprintf("%s, %d %s to whoever is under the cloud", now.Tells, total, kind)
	if now.Bolts {
		struck, told = game.StormTargets(ruling, ruling.Creatures, s.encounter), fmt.Sprintf("%s, %d %s to each creature they hit, or half on a successful save", now.Tells, total, kind)
		if len(struck) == 0 {
			told = now.Tells + " and hit no creature"
		}
	}
	if s.turn == srd521.StormWindTurn {
		told += "; until the spell ends the area is Difficult Terrain and Heavily Obscured, and nobody there can make a ranged attack with a weapon"
	}
	s.tell(uuid.Nil, s.spell.Label, told)
	last := []uuid.UUID{}
	if slices.Contains(struck, s.caster) {
		last = append(last, s.caster)
	}
	for _, id := range append(s.others(struck), last...) {
		v, err := s.victim(ctx, id)
		if err != nil {
			return err
		}
		if v == nil {
			continue
		}
		amount, says := total, ""
		if now.Bolts {
			saved, words, err := s.saves(ctx, id)
			if err != nil {
				return err
			}
			if says = words + " and "; saved {
				amount /= 2
			}
		}
		if err := s.hurts(ctx, v, says, d.Type, amount); err != nil {
			return err
		}
	}
	return nil
}

// hurts deals the turn's damage to a creature and tells of it after says.
func (s *storm) hurts(ctx context.Context, v *quakeVictim, says, kind string, amount int) error {
	h, err := damageAreaTarget(ctx, s.tx, s.campaign, v.id, v.player, []srd521.DamagePart{{Type: kind, Amount: amount}}, fmt.Sprintf("storm-%d-%s-%s", s.turn, v.id, s.cast), s.encounter, s.dice)
	if err != nil {
		return err
	}
	outcome := fmt.Sprintf("%stakes %d %s damage", says, h.Taken, capitalWord(kind))
	if v.player && h.Note != "" && !strings.HasPrefix(h.Note, " (") {
		outcome += "."
	}
	s.tell(v.id, v.name, outcome+h.Note)
	return nil
}

// rolls is a later turn of a Tsunami: the wave rolls on with whoever is in it.
func (s *storm) rolls(ctx context.Context, ruling game.AreaRuling, zone *combat.SpellZone) error {
	d := srd521.WaveDamage(s.turn)
	told := fmt.Sprintf("the wave rolls %d feet farther away from you, with whoever is in it", srd521.TsunamiMoves)
	total := 0
	if d.Count > 0 {
		var err error
		if _, total, _, err = srd521.RollSpellDamage(d.Count, d.Sides, d.Type, s.dice); err != nil {
			return err
		}
		told += fmt.Sprintf(", %d %s damage to each Huge or smaller creature in it that fails its save", total, capitalWord(d.Type))
	}
	if zone != nil {
		told += ". The GM says who is in it now"
	}
	s.tell(uuid.Nil, s.spell.Label, told)
	carries := zone != nil && !slices.Contains(ruling.Creatures, s.caster)
	for _, id := range ruling.Creatures {
		if err := s.swamps(ctx, id, total, carries); err != nil {
			return err
		}
		if zone != nil {
			zone.Saved[id.String()] = waveMark(s.turn)
		}
	}
	return nil
}

// waveMark notes that a creature met the wave on a turn of the spell.
func waveMark(turn int) string { return fmt.Sprintf("wave-%d", turn) }

// swamps has the wave wash over a creature, and carry it away from the caster.
func (s *storm) swamps(ctx context.Context, id uuid.UUID, total int, carries bool) error {
	v, err := s.victim(ctx, id)
	if err != nil || v == nil {
		return err
	}
	carried := ""
	if carries && !v.player && activeEncounter(s.encounter) {
		if feet := s.encounter.Blast(id, srd521.TsunamiMoves); feet > 0 {
			carried = fmt.Sprintf("is carried %d feet farther away from you, ", feet)
		}
	}
	size, err := s.size(ctx, id, v.player)
	if err != nil {
		return err
	}
	if srd521.SizeRank(size) > srd521.SizeRank("huge") {
		s.tell(id, v.name, carried+"is too big for the wave to hurt")
		return nil
	}
	if total == 0 {
		if carried != "" {
			s.tell(id, v.name, strings.TrimSuffix(carried, ", "))
		}
		return nil
	}
	saved, says, err := savesWith(ctx, s.tx, s.campaign, s.caster, s.location, id, "strength", s.dc, s.encounter, s.dice)
	if err != nil {
		return err
	}
	if saved {
		s.tell(id, v.name, carried+says+" and takes no damage")
		return nil
	}
	return s.hurts(ctx, v, carried+says+" and ", srd521.WaveDamage(s.turn).Type, total)
}

// size is how big a creature is, or "" when nothing says so.
func (s *storm) size(ctx context.Context, id uuid.UUID, player bool) (string, error) {
	if activeEncounter(s.encounter) && encounterActor(s.encounter, id) != nil {
		return sizeInFight(ctx, s.tx, s.campaign, s.encounter, id)
	}
	if player {
		return "", nil // No character is bigger than Large.
	}
	var properties []byte
	if err := s.tx.QueryRow(ctx, `SELECT properties FROM npcs WHERE id=$1 AND campaign_id=$2`, id, s.campaign).Scan(&properties); err != nil {
		return "", err
	}
	size, err := game.CreatureSize(properties, nil, nil)
	if err != nil {
		return "", nil // Nobody ruled it, so it counts as one that the wave can hurt.
	}
	return size, nil
}

// concentrates reports whether a character still concentrates on a cast.
func concentrates(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, cast string) (bool, error) {
	var on bool
	err := tx.QueryRow(ctx, `SELECT COALESCE(stats#>>'{srd521,casting,concentration,id}'=$1,false) FROM player_characters WHERE id=$2 AND campaign_id=$3`, cast, id, campaign).Scan(&on)
	return on, err
}

// deafens gives a creature that failed its save against the thunder the Deafened condition
// until the spell ends. It returns the words for that. Outside a fight only a character has
// a record that keeps it.
func deafens(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, player bool, c *srd521.Concentration, encounter *combat.Encounter, dice srd521.Dice) (string, error) {
	const deaf = "; it has the Deafened condition until the spell ends"
	if !player && (!activeEncounter(encounter) || encounterActor(encounter, id) == nil) {
		return deaf, nil
	}
	held, err := ApplyConditionInstance(ctx, tx, campaign, id, encounter, srd521.Thunderstruck(c.ID, c.ExpiresAt), dice)
	if err != nil {
		return "", err
	}
	if !held.Applied {
		return "; it can't be Deafened", nil
	}
	return deaf, nil
}

// stormOutcome words what a Storm of Vengeance or a Tsunami begins with.
func stormOutcome(ruled *game.CohortArea, spell string) string {
	if spell == srd521.TsunamiSpell {
		return fmt.Sprintf("a wall of water %d feet long, %d feet high and %d feet thick rises at the ruled point for up to 6 rounds; at the start of each of your later turns it rolls %d feet farther away from you, and at the end of each of them it is %d feet lower; ruled in it: %s",
			*ruled.Ruling.Size, ruled.Ruling.Storm.Height, srd521.TsunamiThick, srd521.TsunamiMoves, srd521.TsunamiShrink, ruled.Names())
	}
	return "a churning storm cloud with a 300-foot radius hangs above the ruled point for up to 1 minute; at the start of each of your later turns it does something else to whoever is under it; ruled under it: " + ruled.Names()
}

// confirmNextTurn lets the next turn of the caster's lasting area come outside a fight.
func confirmNextTurn(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, plan *game.CohortPlan, encounter *combat.Encounter, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if activeEncounter(encounter) || plan.Area == nil || r.After == nil || plan.Turn != srd521.SpellTurn(r.After, r.TimeAfter) {
		return ErrActionRefresh
	}
	cast, ruling := *r.After, plan.Area.Ruling
	s := &storm{quake: quake{tx: tx, campaign: campaign, caster: pc.ID, location: pc.CurrentLocationID, cast: cast.ID, dc: cast.SaveDCFor(plan.Spell.ID, srd521.SpellSaveDC(sheet)), encounter: encounter, dice: dice}, spell: plan.Spell, turn: plan.Turn}
	if srd521.ZoneTurns(plan.Spell.ID) {
		return confirmZoneTurn(ctx, &zoneTurn{storm: s, slot: plan.RepeatSlot, now: r.TimeAfter}, plan.Area, r)
	}
	if err := s.comes(ctx, ruling, nil); err != nil {
		return err
	}
	lasts, err := concentrates(ctx, tx, campaign, pc.ID, cast.ID)
	if err != nil {
		return err
	}
	if plan.Spell.ID == srd521.TsunamiSpell && lasts {
		if ruling.Storm == nil {
			return ErrActionRefresh
		}
		if height := srd521.WaveHeight(ruling.Storm.Height, plan.Turn); height > 0 {
			s.tell(uuid.Nil, plan.Spell.Label, fmt.Sprintf("the wave is %d feet high now", height))
		} else {
			if err := s.ends(ctx); err != nil {
				return err
			}
			lasts = false
			s.tell(uuid.Nil, plan.Spell.Label, "the wave has no height left, and the spell ends")
		}
	}
	if !lasts {
		r.After = nil
	}
	r.Results = append(r.Results, s.results...)
	return nil
}

// ends ends the caster's lasting area outside a fight, with the Concentration on it.
func (s *storm) ends(ctx context.Context) error {
	if _, err := s.tx.Exec(ctx, `UPDATE player_characters SET stats=stats #- '{srd521,casting,concentration}' #- '{srd521,casting,spell_cohort,area}',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND stats#>>'{srd521,casting,concentration,id}'=$3`, s.caster, s.campaign, s.cast); err != nil {
		return fmt.Errorf("end the area: %w", err)
	}
	return nil
}

// stormTurnStart is what the caster's Storm of Vengeance or Tsunami does as the caster's
// turn starts.
func (r *emanationRun) stormTurnStart(ctx context.Context, encounter *combat.Encounter) error {
	zone := encounter.Zone
	if zone == nil || !srd521.HasTurns(zone.Spell) || zone.CasterID != encounter.Active().ID {
		return nil
	}
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	now, err := r.now(ctx, encounter)
	if err != nil {
		return err
	}
	if caster.Build.Casting == nil || caster.Build.Casting.Concentration == nil || caster.Build.Casting.Concentration.ID != zone.CastID {
		return nil
	}
	turn := srd521.SpellTurn(caster.Build.Casting.Concentration, now)
	if turn <= zone.Stage {
		return nil
	}
	zone.Stage = turn
	ruling, ok := ruleFor(encounter, caster, zone.Spell, zone.Slot)
	if !ok {
		return nil
	}
	dc, err := caster.zoneDC(zone)
	if err != nil {
		return err
	}
	spell, _ := srd521.CohortSpellByID(zone.Spell)
	if zone.Saved == nil {
		zone.Saved = map[string]string{}
	}
	s := &storm{quake: quake{tx: r.tx, campaign: r.campaignID, caster: caster.ID, location: caster.Location, cast: zone.CastID, dc: dc, encounter: encounter, dice: r.dice}, spell: spell, turn: turn}
	if err := s.comes(ctx, ruling, zone); err != nil {
		return err
	}
	for _, x := range s.results {
		told := x.Target + " " + strings.TrimSuffix(x.Outcome, ".") + "."
		if x.TargetID == "" {
			told = "Your " + x.Target + ": " + strings.TrimSuffix(x.Outcome, ".") + "."
		}
		r.areaNotes = append(r.areaNotes, told)
	}
	r.concentration = append(r.concentration, s.effects...)
	return r.syncAreas(ctx, encounter)
}

// waveReaches has a creature that the storyteller says is in the wave now save against it,
// once on each turn of the spell. On the first turn the wave stands still.
func (r *emanationRun) waveReaches(ctx context.Context, encounter *combat.Encounter, caster *areaCaster, zone *combat.SpellZone, actor *combat.EncounterActor) error {
	d := srd521.WaveDamage(zone.Stage)
	if zone.Stage < 2 || d.Count == 0 || zone.Saved[actor.ID.String()] == waveMark(zone.Stage) {
		return nil
	}
	dc, err := caster.zoneDC(zone)
	if err != nil {
		return err
	}
	if zone.Saved == nil {
		zone.Saved = map[string]string{}
	}
	zone.Saved[actor.ID.String()] = waveMark(zone.Stage)
	_, total, _, err := srd521.RollSpellDamage(d.Count, d.Sides, d.Type, r.dice)
	if err != nil {
		return err
	}
	spell, _ := srd521.CohortSpellByID(zone.Spell)
	s := &storm{quake: quake{tx: r.tx, campaign: r.campaignID, caster: caster.ID, location: caster.Location, cast: zone.CastID, dc: dc, encounter: encounter, dice: r.dice}, spell: spell, turn: zone.Stage}
	if err := s.swamps(ctx, actor.ID, total, false); err != nil {
		return err
	}
	for _, x := range s.results {
		r.areaNotes = append(r.areaNotes, "The wave reaches "+x.Target+": it "+strings.TrimSuffix(x.Outcome, ".")+".")
	}
	r.concentration = append(r.concentration, s.effects...)
	return nil
}

// waveTurnEnd lowers the wave at the end of each of the caster's later turns.
func (r *emanationRun) waveTurnEnd(ctx context.Context, encounter *combat.Encounter) error {
	zone := encounter.Zone
	if zone == nil || zone.Spell != srd521.TsunamiSpell || zone.CasterID != encounter.Active().ID || zone.Stage < 2 {
		return nil
	}
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	ruling, ok := ruleFor(encounter, caster, zone.Spell, zone.Slot)
	if !ok || ruling.Storm == nil {
		return nil
	}
	if height := srd521.WaveHeight(ruling.Storm.Height, zone.Stage); height > 0 {
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("The wave is %d feet high now.", height))
		return nil
	}
	now, err := r.now(ctx, encounter)
	if err != nil {
		return err
	}
	return r.runsOut(ctx, encounter, now, srd521.TsunamiSpell, "The wave has no height left, and Tsunami ends.", "Tsunami ended: the wave has no height left.")
}

// swims is the Strength (Athletics) check of a creature that starts its turn in the wave.
// One that fails it can't move on that turn.
func (r *emanationRun) swims(ctx context.Context, encounter *combat.Encounter) error {
	zone, creature := encounter.Zone, encounter.Active()
	if zone == nil || zone.Spell != srd521.TsunamiSpell || !slices.Contains(zone.Members, creature.ID) || encounter.Away(creature.ID) || encounter.Budget.SpeedZero || encounter.BaseSpeed() == 0 || creature.IsIncapacitated() || creature.Effects().SpeedZero {
		return nil
	}
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	dc, err := caster.zoneDC(zone)
	if err != nil {
		return err
	}
	free, rolled := false, ""
	if creature.Player {
		sheet, err := srd521.Project(caster.Stats, caster.Level, caster.HP, caster.MaxHP, caster.XP)
		if err != nil {
			return ErrActionRefresh
		}
		sheet.Seared = encounter.Seared(creature.ID)
		conditions := creature.Conditions.Clone()
		check, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Tester: creature.ID.String(), Ability: "strength", Skill: "athletics", Conditions: &conditions, Roller: creature.ID.String(), Sees: encounter.Sees, Raging: encounter.RageOf(creature.ID) != nil}, srd521.Difficulty{Value: dc, OutcomeKnown: true}, r.dice)
		if err != nil {
			return ErrActionRefresh
		}
		free, rolled = check.Success(), fmt.Sprintf(" (%d against DC %d)", check.PlayerReceipt().Total, dc)
	} else {
		check, known := game.FoeCheck(encounter, creature.ID, "athletics", "str")
		if !known {
			return nil
		}
		hampered, err := r.hampered(ctx, encounter, creature, "strength")
		if err != nil {
			return err
		}
		if free, err = (srd521.AreaSave{Creature: creatureRoller(creature), Test: "Strength (Athletics) check", DC: dc, Modifier: check.Modifier, Advantage: check.Advantage || encounter.Strengthened(creature.ID, "strength"), Disadvantage: hampered}).Resolve(r.dice); err != nil {
			return err
		}
	}
	if free {
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s succeeds on a Strength (Athletics) check%s and can swim in the wave on this turn.", creature.Name, rolled))
		return nil
	}
	encounter.Sweep()
	r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s fails a Strength (Athletics) check%s and can't move in the wave on this turn.", creature.Name, rolled))
	return nil
}
