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

// fallingSource is the rule for falls.
const fallingSource = "srd-5.2.1:content/rules-glossary/falling"

// settleFalls has every creature of the fight fall that is up in the air with nothing to
// hold it there, or that Reverse Gravity turns around. It returns what happened to each.
func settleFalls(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) ([]srd521.CohortResult, error) {
	var out []srd521.CohortResult
	if !activeEncounter(encounter) {
		return nil, nil
	}
	for _, id := range encounter.Falling() {
		a := encounterActor(encounter, id)
		if a == nil {
			break
		}
		feet, player, dead := a.Height, a.Player, a.HP <= 0 && !a.Player
		result := srd521.CohortResult{TargetID: id.String(), Target: a.Name, Outcome: fmt.Sprintf("falls %d feet", feet)}
		encounter.Raise(id, 0)
		if player {
			var stats []byte
			var location *uuid.UUID
			if err := tx.QueryRow(ctx, `SELECT stats,current_location_id FROM player_characters WHERE id=$1 AND campaign_id=$2`, id, campaign).Scan(&stats, &location); err != nil {
				return nil, err
			}
			if held := game.AnchoredFall(stats, location, feet); held < feet {
				feet, result.Outcome = held, fmt.Sprintf("falls %d feet, and the anchor of the Climber's Kit stops the fall", held)
			}
			// A flight that ended has declared the same fall already.
			if game.HasDeclaredFall(stats) {
				continue
			}
		}
		if !dead {
			hurt, err := landsHard(ctx, tx, campaign, id, player, feet, "fall-", encounter, dice)
			if err != nil {
				return nil, err
			}
			result.Outcome += hurt
		}
		out = append(out, result)
	}
	for _, id := range encounter.Rising() {
		a := encounterActor(encounter, id)
		if a == nil || !activeEncounter(encounter) || encounter.Zone == nil {
			break
		}
		result := srd521.CohortResult{TargetID: id.String(), Target: a.Name}
		var err error
		if result.Outcome, err = fallsUp(ctx, tx, campaign, id, a.Player, encounter.Zone.Top, encounter, dice); err != nil {
			return nil, err
		}
		out = append(out, result)
	}
	return out, nil
}

// landsHard deals creature id the damage of a fall and has it land Prone. It returns the
// words that follow the fall. kind tells one fall of a turn from another.
func landsHard(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, player bool, feet int, kind string, encounter *combat.Encounter, dice srd521.Dice) (string, error) {
	count := srd521.FallDice(feet)
	if count == 0 {
		return "", nil
	}
	_, total, _, err := srd521.RollSpellDamage(count, 6, "bludgeoning", dice)
	if err != nil {
		return "", err
	}
	source := kind + id.String()
	if activeEncounter(encounter) {
		source += "-" + turnKey(encounter)
	}
	h, err := damageAreaTarget(ctx, tx, campaign, id, player, []srd521.DamagePart{{Type: "bludgeoning", Amount: total}}, source, encounter, dice)
	if err != nil {
		return "", err
	}
	out := fmt.Sprintf(" and takes %d Bludgeoning damage", h.Taken)
	stands, err := standing(ctx, tx, campaign, id, player, encounter)
	if err != nil {
		return "", err
	}
	if h.Taken > 0 && !h.Killed && stands {
		lands, err := ApplyConditionInstance(ctx, tx, campaign, id, encounter, srd521.ConditionInstance{ID: "fall:" + id.String(), Condition: srd521.ConditionProne, Source: fallingSource}, dice)
		if err != nil {
			return "", err
		}
		if lands.Applied {
			out += ", landing Prone"
		}
	}
	if h.Killed {
		out += "; the fall kills it"
	}
	// What the damage does to a character is told in sentences of its own.
	if player && h.Note != "" && !strings.HasPrefix(h.Note, " (") {
		out += "."
	}
	return out + h.Note, nil
}

// standing reports a creature whose record can take the Prone condition and doesn't hold
// it yet. Outside a fight only a character has such a record.
func standing(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, player bool, encounter *combat.Encounter) (bool, error) {
	if activeEncounter(encounter) {
		a := encounterActor(encounter, id)
		return a != nil && !a.IsProne(), nil
	}
	if !player {
		return false, nil
	}
	var stats []byte
	err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, id, campaign).Scan(&stats)
	return err == nil && !game.ReadConditions(stats).IsProne(), err
}

// letGo ends the hold of a lift spell in a fight and settles the fall that follows.
func letGo(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) ([]srd521.CohortResult, error) {
	held := encounter.Lift
	if held == nil {
		return nil, nil
	}
	name := actorName(encounter, held.On)
	encounter.LetGo()
	out := []srd521.CohortResult{{TargetID: held.On.String(), Target: name, Outcome: "is free: your spell lets go"}}
	if held.Floats {
		out[0].Outcome = "floats gently to the ground"
	}
	falls, err := settleFalls(ctx, tx, campaign, encounter, dice)
	return append(out, falls...), err
}

// syncLift keeps what Telekinesis and Levitate hold up true to the caster's saved spell,
// and has whoever nothing holds up any more fall. It reports that somebody fell.
func (r *emanationRun) syncLift(ctx context.Context, encounter *combat.Encounter, caster *areaCaster, now int) (bool, error) {
	var live *game.StoryMagic
	magic := game.StoryMagicOn(caster.Stats, caster.Location, now)
	if i := slices.IndexFunc(magic, func(m game.StoryMagic) bool { return m.Contract().Lift }); i >= 0 {
		live = &magic[i]
	}
	// The Levitate in a glyph holds its creature without the caster.
	if l := encounter.Lift; l != nil && encounter.WardOn(l.On, srd521.WardInstanceID(l.CastID, "")) != nil {
		return r.fall(ctx, encounter)
	}
	if l := encounter.Lift; l != nil && (live == nil || live.Cast != l.CastID) {
		note := "Telekinesis lets go of %s."
		if l.Floats {
			note = "Levitate ends, and %s floats gently to the ground."
		}
		if encounterActor(encounter, l.On) != nil {
			r.areaNotes = append(r.areaNotes, fmt.Sprintf(note, actorName(encounter, l.On)))
		}
		encounter.LetGo()
	}
	if encounter.Lift == nil && live != nil && live.Lift != nil {
		on := live.Lift.On
		if live.Lift.Self {
			on = caster.ID
		}
		if encounterActor(encounter, on) != nil {
			encounter.TakeHold(combat.Lift{CastID: live.Cast, On: on, Floats: true}, live.Lift.Up)
		}
	}
	return r.fall(ctx, encounter)
}

// fall settles the falls of the fight and tells them.
func (r *emanationRun) fall(ctx context.Context, encounter *combat.Encounter) (bool, error) {
	falls, err := settleFalls(ctx, r.tx, r.campaignID, encounter, r.dice)
	for _, f := range falls {
		r.areaNotes = append(r.areaNotes, f.Target+" "+strings.TrimSuffix(f.Outcome, ".")+".")
	}
	return len(falls) > 0, err
}

// liftTurnEnd ends the hold of Telekinesis at the end of its caster's next turn, unless
// they took hold again on that turn.
func (r *emanationRun) liftTurnEnd(ctx context.Context, encounter *combat.Encounter) error {
	l := encounter.Lift
	if l == nil || l.Floats || !encounter.Active().Player {
		return nil
	}
	if l.Fresh {
		next := *l
		next.Fresh = false
		encounter.Lift = &next
		return nil
	}
	if encounterActor(encounter, l.On) != nil {
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("Telekinesis lets go of %s.", actorName(encounter, l.On)))
	}
	encounter.LetGo()
	_, err := r.fall(ctx, encounter)
	return err
}

// confirmLift casts a lift spell or uses a live one. It reports that the spell took hold
// of nothing, so there is nothing to concentrate on.
func confirmLift(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, t game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) (bool, error) {
	story, lift := plan.Story, plan.Story.Lift
	spell, fighting := story.Spell, activeEncounter(encounter)
	if pc.CurrentLocationID == nil || lift.Later != (lift.Live != nil) || spell.StoryAsks(plan.Choice) && (story.Ruling == nil || !story.Ruling.Possible) {
		return false, ErrActionRefresh
	}
	var m game.StoryMagic
	if lift.Later {
		m = *lift.Live
	} else {
		m = game.StoryMagic{Cast: request.ActionID, Spell: spell.ID, Slot: max(spell.Level, request.Intent.SlotLevel), At: r.TimeAfter, DC: dc}
		extended := plan.Metamagic != nil && plan.Metamagic.Plan.ExtendsSpell(spell.ID)
		m.Until = r.TimeAfter + spell.Span("", m.Slot, extended)
	}
	m.Location, m.Place = *pc.CurrentLocationID, story.Place
	grips := spell.ID == srd521.TelekinesisSpell
	if grips {
		m.What, m.Tells = "", ""
	}
	// A new casting ends what the caster concentrated on, and Telekinesis lets go of
	// what it held when it takes hold of something else.
	if fighting && !lift.Later {
		endConcentrationEffects(encounter)
		falls, err := settleFalls(ctx, tx, campaign, encounter, dice)
		if err != nil {
			return false, err
		}
		r.Results = append(r.Results, falls...)
	}
	if l := encounterLift(encounter); l != nil && (!lift.Later || grips && (l.On != t.ID || lift.Does == srd521.GripWrest)) {
		freed, err := letGo(ctx, tx, campaign, encounter, dice)
		if err != nil {
			return false, err
		}
		r.Results = append(r.Results, freed...)
	}
	outcome, holds := "", true
	var err error
	switch lift.Does {
	case srd521.GripStory, srd521.FloatStory:
		outcome, holds, err = liftInStory(ctx, tx, campaign, pc, plan, &m, encounter, dice)
	case srd521.FloatSelf, srd521.FloatRise, srd521.FloatShift:
		outcome, err = floatTo(pc, lift, t, &m, encounter)
	default:
		if encounterActor(encounter, t.ID) == nil {
			return false, ErrActionRefresh
		}
		if !encounter.Living(t.ID) {
			// The fall from an earlier hold killed it.
			outcome = "is dead, and your spell finds nothing to take hold of"
			break
		}
		outcome, holds, err = takeHold(ctx, tx, campaign, pc, lift, t, &m, encounter, dice)
	}
	if err != nil {
		return false, err
	}
	result := srd521.CohortResult{Target: spell.Label, Outcome: outcome}
	if t.Kind == "creature" {
		result.TargetID, result.Target = t.ID.String(), t.Name
	}
	r.Results = append(r.Results, result)
	live := slices.DeleteFunc(slices.Clone(story.Live), func(other game.StoryMagic) bool { return other.Spell == spell.ID })
	ended := !holds && !grips
	if !ended {
		live = append(live, m)
	}
	return ended, game.SaveStoryMagic(ctx, tx, campaign, pc.ID, live)
}

// encounterLift is what a lift spell holds in an active fight.
func encounterLift(encounter *combat.Encounter) *combat.Lift {
	if !activeEncounter(encounter) {
		return nil
	}
	return encounter.Lift
}

// resistsLift is the saving throw of creature id against a lift spell.
func resistsLift(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, id uuid.UUID, m *game.StoryMagic, encounter *combat.Encounter, dice srd521.Dice) (bool, string, error) {
	return savesWith(ctx, tx, campaign, pc.ID, pc.CurrentLocationID, id, srd521.LiftSave(m.Spell), m.DC, encounter, dice)
}

// savesWith is the saving throw of creature id against a spell of the caster, and the words
// for it.
func savesWith(ctx context.Context, tx pgx.Tx, campaign, caster uuid.UUID, location *uuid.UUID, id uuid.UUID, ability string, dc int, encounter *combat.Encounter, dice srd521.Dice) (bool, string, error) {
	saver, err := saverFor(ctx, tx, campaign, caster, location, id, ability, "none", dc, encounter)
	if err != nil {
		return false, "", err
	}
	saved, err := saver.Save.Resolve(dice)
	if err != nil {
		return false, "", err
	}
	return saved, saveWord(saved, ability) + saver.from(), nil
}

// takeHold has a lift spell take hold of a creature of the fight, and reports whether it
// did.
func takeHold(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, lift *game.LiftPlan, t game.CohortTarget, m *game.StoryMagic, encounter *combat.Encounter, dice srd521.Dice) (string, bool, error) {
	weapon := encounter.Wields(t.ID)
	if lift.Does == srd521.GripWrest && weapon == nil {
		return "", false, ErrActionRefresh
	}
	saved, outcome, err := resistsLift(ctx, tx, campaign, pc, t.ID, m, encounter, dice)
	if err != nil {
		return "", false, err
	}
	switch {
	case saved && lift.Does == srd521.GripWrest:
		return outcome + " and holds on to its " + weapon.Label, false, nil
	case saved && lift.Does != srd521.FloatCreature:
		return outcome + ", and your spell doesn't move it", false, nil
	}
	height := encounter.HeightOf(t.ID)
	if lift.Does == srd521.FloatCreature {
		to := lift.To(encounter, pc.ID, t.ID)
		rises, err := srd521.ResolveLevitate(srd521.LevitateFacts{Target: "creature", SaveSucceeded: saved, RiseFeet: to - height, DistanceFeet: encounter.DistanceTo(t.ID)})
		if err != nil {
			return "", false, ErrActionRefresh
		}
		if !rises.Affected {
			return outcome + " and is unaffected", false, nil
		}
		m.Lift = &game.LiftRecord{On: t.ID, Name: t.Name, Up: height + rises.RiseFeet}
		encounter.TakeHold(combat.Lift{CastID: m.Cast, On: t.ID, Floats: true}, m.Lift.Up)
		return outcome + fmt.Sprintf(": it rises and hangs %d feet up in the air", m.Lift.Up), true, nil
	}
	if encounter.Multi() {
		if err := encounter.FocusOn(t.ID); err != nil {
			return "", false, ErrActionRefresh
		}
	}
	switch lift.Does {
	case srd521.GripWrest:
		weapon.Feet = srd521.TelekinesisPush(encounter.GroundTo(t.ID))
		encounter.Wrest(t.ID, *weapon)
		return outcome + fmt.Sprintf(": its %s flies out of its hands and lands %d feet beyond it", weapon.Label, weapon.Feet), true, nil
	case srd521.GripLift:
		height = lift.To(encounter, pc.ID, t.ID)
		outcome += fmt.Sprintf(": you lift it, and it hangs %d feet up in the air", height)
	case srd521.GripPush, srd521.GripPull:
		kind, feet, way := combat.EncounterRetreat, srd521.TelekinesisPush(encounter.GroundTo(t.ID)), "away from you"
		if lift.Does == srd521.GripPull {
			kind, feet, way = combat.EncounterApproach, srd521.TelekinesisMoveFeet, "toward you"
		}
		if moved := encounter.Shove(kind, feet); moved > 0 {
			outcome += fmt.Sprintf(": you move it %d feet %s", moved, way)
		} else {
			outcome += ": something is in the way, and it stays where it is"
		}
	default:
		return "", false, ErrActionRefresh
	}
	encounter.TakeHold(combat.Lift{CastID: m.Cast, On: t.ID, Fresh: true}, height)
	hold := srd521.TelekinesisHold(m.Cast.String(), t.ID.String())
	// One that it holds already stays Restrained.
	if a := encounterActor(encounter, t.ID); a == nil || !slices.ContainsFunc(a.Instances, func(c srd521.ConditionInstance) bool { return c.ID == hold.ID }) {
		applied, err := ApplyConditionInstance(ctx, tx, campaign, t.ID, encounter, hold, dice)
		if err != nil {
			return "", false, err
		}
		if !applied.Applied {
			return outcome + ". It can't be Restrained", true, nil
		}
	}
	return outcome + ". It is Restrained until the end of your next turn", true, nil
}

// floatTo takes the caster, or the creature that Levitate holds, to the height that the
// player chose.
func floatTo(pc domain.PlayerCharacter, lift *game.LiftPlan, t game.CohortTarget, m *game.StoryMagic, encounter *combat.Encounter) (string, error) {
	to, ok := lift.Height(t.ID)
	if !ok {
		return "", ErrActionRefresh
	}
	fighting := activeEncounter(encounter)
	record := game.LiftRecord{Self: true, On: pc.ID, Up: to.Feet}
	var err error
	if lift.Later {
		record = *m.Lift
		away := 0
		if fighting {
			caster := encounter.HeightOf(pc.ID)
			record.Up, away = encounter.HeightOf(to.On), max(0, encounter.GroundTo(to.On), to.Feet-caster, caster-to.Feet)
		}
		if record.Self {
			away = 0
		}
		record.Up, err = srd521.LevitateAltitudeChange(record.Up, to.Feet-record.Up, record.Self, lift.Does == srd521.FloatShift, away)
	} else {
		_, err = srd521.ResolveLevitate(srd521.LevitateFacts{Target: "creature", Willing: true, RiseFeet: to.Feet})
	}
	if err != nil {
		return "", ErrActionRefresh
	}
	m.Lift = &record
	where := fmt.Sprintf("%d feet up in the air", to.Feet)
	if to.Feet == 0 {
		where = "on the ground"
	}
	switch lift.Does {
	case srd521.FloatSelf:
		if fighting {
			encounter.TakeHold(combat.Lift{CastID: m.Cast, On: pc.ID, Floats: true}, to.Feet)
		}
		return "you rise and hang " + where, nil
	case srd521.FloatRise:
		if fighting && encounter.Float(to.Feet) != nil {
			return "", ErrActionRefresh
		}
		return "you are now " + where, nil
	}
	if !fighting || encounterActor(encounter, to.On) == nil {
		return "", ErrActionRefresh
	}
	encounter.Raise(to.On, to.Feet)
	return record.Name + " is now " + where, nil
}

// liftInStory does what the player says a lift spell does to an object, or to a creature
// outside a fight, and reports whether it took hold.
func liftInStory(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, m *game.StoryMagic, encounter *combat.Encounter, dice srd521.Dice) (string, bool, error) {
	ruling, lift := plan.Story.Ruling, plan.Story.Lift
	if ruling.Lift == nil {
		return "", false, ErrActionRefresh
	}
	outcome := "“" + ruling.What + "”"
	if lift.Resists != nil {
		saved, says, err := resistsLift(ctx, tx, campaign, pc, lift.Resists.ID, m, encounter, dice)
		if err != nil {
			return "", false, err
		}
		outcome += ". " + lift.Resists.Name + " " + says
		if saved {
			return outcome + ", and nothing moves", false, nil
		}
	}
	m.What = ruling.What
	if m.Spell != srd521.LevitateSpell {
		return outcome, true, nil
	}
	record := game.LiftRecord{Up: ruling.Lift.Up}
	var err error
	if m.Lift != nil {
		record = *m.Lift
		record.Up, err = srd521.LevitateAltitudeChange(record.Up, ruling.Lift.Up-record.Up, false, true, 0)
	} else {
		// The storyteller ruled that an object is light enough and in range.
		facts := srd521.LevitateFacts{Target: "object", Willing: true, RiseFeet: record.Up}
		if lift.Moves != nil {
			record.On, record.Name, facts.Target = lift.Moves.ID, lift.Moves.Name, "creature"
		}
		_, err = srd521.ResolveLevitate(facts)
	}
	if err != nil {
		return "", false, ErrActionRefresh
	}
	m.Lift = &record
	if record.Up == 0 {
		return outcome + ". It is on the ground now", true, nil
	}
	return outcome + fmt.Sprintf(". It hangs %d feet up in the air", record.Up), true, nil
}

// weaponFetch marks the turn of a foe that waits, on its way to a weapon it lost, for the
// player's Opportunity Attack.
const weaponFetch = "fetch-weapon"

// fetchWeapon has the active foe go after a weapon that Telekinesis pulled out of its
// hands. It reports that the player decides about an Opportunity Attack first.
func (r *emanationRun) fetchWeapon(ctx context.Context, encounter *combat.Encounter) (bool, error) {
	foe := encounter.Active()
	if foe.Wrested == nil {
		return false, nil
	}
	if foe.Wrested.Feet > 0 && encounter.Budget.Commanded == "" {
		encounter.Budget.Commanded = weaponFetch
		offered, err := offerOpportunity(ctx, r.tx, r.campaignID, encounter, r, true)
		if err != nil || offered {
			return true, err
		}
		encounter.Budget.Commanded = ""
	}
	_, err := r.fetchOn(ctx, encounter)
	return false, err
}

// fetchOn walks the active foe toward its weapon as far as its movement goes, and reports
// whether it moved.
func (r *emanationRun) fetchOn(ctx context.Context, encounter *combat.Encounter) (bool, error) {
	foe := encounter.Active()
	name, label, moved := foe.Name, foe.Wrested.Label, false
	r.noteSpeed(encounter)
	for activeEncounter(encounter) && encounter.Fetches() {
		moved = true
		if err := r.stepped(ctx, encounter, srd521.TriggerCreatureEnters); err != nil {
			return true, err
		}
	}
	if !activeEncounter(encounter) || encounter.Active().Name != name {
		return moved, nil
	}
	switch left := encounter.Active().Wrested; {
	case left == nil:
		r.areaNotes = append(r.areaNotes, name+" picks up its "+label+".")
	case moved:
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s goes after its %s, which lies %d feet away from it.", name, label, left.Feet))
	}
	return moved, nil
}
