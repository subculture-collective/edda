package engine

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// A ward on a place holds a creature in its caster's record, in a fight and
// outside one. In a fight the encounter keeps an affliction for the creature
// besides, so that its turns and damage can end the hold; settleHeld then takes
// the creature out of the record.

// wardDayRounds are the rounds of a hold that no time ends in a fight.
const wardDayRounds = 24 * 600

// wardCreature is one creature that a ward takes in. Block is its stat block, for
// one that is neither a character nor in a fight, and that no ruling is about. A
// vehicle that a wave strikes has only a name.
type wardCreature struct {
	ID        uuid.UUID
	Name      string
	Character bool
	Block     *srd521.Monster
}

// wardSpring is one time that something sets off a ward of a character.
type wardSpring struct {
	ctx       context.Context
	tx        pgx.Tx
	campaign  uuid.UUID
	caster    uuid.UUID
	location  uuid.UUID
	ward      game.StoryMagic
	part      string
	encounter *combat.Encounter
	now       int
	dice      srd521.Dice

	strike srd521.WardStrike
	damage []srd521.DamagePart
	held   []game.HeldOne
	safe   []game.WardSafe
	freed  []uuid.UUID
	// saw names who saw through an illusion.
	saw []string
	// note is what the damage did besides to the creature it was dealt to last, and
	// last that creature's saving throw. taken is how much it was, and fell that it left
	// the creature with 0 Hit Points.
	note  string
	last  *areaSaver
	taken int
	fell  bool
	// healed is what a healing spell gives everyone, and receipt what the caster's action
	// in a fight does, or nil in the story.
	healed  int
	receipt *srd521.CohortCastReceipt
}

// on has the ward do what it does to each creature, the one that set it off
// first, and keeps whom it holds.
func (w *wardSpring) on(creatures []wardCreature) ([]srd521.CohortResult, error) {
	var ok bool
	if w.strike, ok = w.ward.Strike(w.part); !ok || !slices.Contains(w.ward.Springs(w.now), w.part) || len(creatures) == 0 {
		return nil, ErrActionRefresh
	}
	if w.strike.One {
		creatures = creatures[:1]
	}
	source, results := w.strike.Source, []srd521.CohortResult{}
	if burst := w.strike.Burst; burst != nil {
		// Only the creature that set it off is attacked. The rest takes in everyone.
		first, err := w.hit(creatures[0])
		if err != nil {
			return nil, err
		}
		results = append(results, srd521.CohortResult{TargetID: creatures[0].ID.String(), Target: creatures[0].Name, Outcome: first})
		if w.strike = *burst; w.fell {
			creatures = creatures[1:]
		}
	}
	if err := w.roll(); err != nil {
		return nil, err
	}
	for i, c := range creatures {
		outcome, err := w.hit(c)
		if err != nil {
			return nil, err
		}
		if i == 0 && len(results) > 0 && results[0].TargetID == c.ID.String() {
			results[0].Outcome += "; then it " + outcome
			continue
		}
		results = append(results, srd521.CohortResult{TargetID: c.ID.String(), Target: c.Name, Outcome: outcome})
	}
	// Outside a fight whoever a Finger of Death killed rises at once.
	if source == srd521.FingerOfDeathSpell && !activeEncounter(w.encounter) {
		if _, err := raiseTheSlain(w.ctx, w.tx, w.campaign, nil); err != nil {
			return nil, err
		}
	}
	return results, w.keep()
}

// roll rolls the damage of the strike, once for everyone it hits. A spell attack rolls its
// own.
func (w *wardSpring) roll() error {
	w.damage = nil
	if w.strike.Attack {
		return nil
	}
	for i, d := range w.strike.Damage {
		_, total, err := srd521.RollCohortDice(d.Count, d.Sides, w.dice)
		if err != nil {
			return err
		}
		if i == 0 {
			total += w.strike.Flat
		}
		w.damage = append(w.damage, srd521.DamagePart{Type: d.Type, Amount: total})
	}
	return nil
}

// hit is what the ward does to one creature, as the rest of a sentence about it.
func (w *wardSpring) hit(c wardCreature) (string, error) {
	strike, damage := w.strike, w.damage
	w.note, w.taken, w.fell = "", 0, false
	outcome, err := w.affect(c)
	w.strike, w.damage = strike, damage
	if note := strings.TrimSpace(w.note); note != "" {
		outcome += ". " + strings.TrimSuffix(note, ".")
	}
	return outcome, err
}

func (w *wardSpring) affect(c wardCreature) (string, error) {
	s := w.strike
	switch {
	case s.Misleads:
		_, roll, err := srd521.RollCohortDice(1, 100, w.dice)
		if err != nil {
			return "", err
		}
		if roll <= 50 {
			return fmt.Sprintf("rolls %d on the d100 (1 to 50): it believes it goes the opposite way from the one it chose", roll), nil
		}
		return fmt.Sprintf("rolls %d on the d100 (1 to 50): the fog doesn't mislead it", roll), nil
	case s.Vehicles:
		_, roll, err := srd521.RollCohortDice(1, 100, w.dice)
		if err != nil {
			return "", err
		}
		if roll <= srd521.WaveCapsizes {
			return fmt.Sprintf("rolls %d on the d100 (1 to %d): it capsizes, and the wave carries it along", roll, srd521.WaveCapsizes), nil
		}
		return fmt.Sprintf("rolls %d on the d100 (1 to %d): it stays upright, and the wave carries it along", roll, srd521.WaveCapsizes), nil
	case s.Check != "":
		return w.check(c)
	case s.Only != "" && w.kind(c) != s.Only:
		return "is no " + capitalWord(s.Only) + ", so " + s.Name + " can't affect it", nil
	}
	lasting := w.ward.Spell == srd521.AntipathySympathySpell
	held := slices.ContainsFunc(w.ward.Held, func(one game.HeldOne) bool { return one.ID == c.ID && one.Part == w.part })
	if i := slices.IndexFunc(w.ward.Ward.Safe, func(safe game.WardSafe) bool { return safe.ID == c.ID && w.now < safe.Until }); i >= 0 {
		return "saved a short while ago, and the ward can't affect it for " + srd521.TimeLeft(w.ward.Ward.Safe[i].Until-w.now) + " more", nil
	}
	if held && !lasting && !s.Attack && len(w.damage) == 0 {
		return "is " + s.Grip() + " by it already", nil
	}
	if outcome, done, err := w.stores(c, held); done || err != nil {
		return outcome, err
	}
	if s.Ability == "" && len(w.damage) > 0 {
		return w.harms(c)
	}
	if s.Ability == "" {
		return "is in it. " + strings.TrimSuffix(s.Does, "."), nil
	}
	saved, outcome, err := w.saves(c)
	if err != nil {
		return "", err
	}
	saver, down := w.last, false
	if len(w.damage) > 0 && (!saved || s.Half) {
		takes, zero, err := w.hurt(c, saver, saved)
		if err != nil {
			return "", err
		}
		outcome, down = outcome+takes, zero
	}
	switch {
	case saved && lasting:
		w.safe = append(w.safe, game.WardSafe{ID: c.ID, Until: w.now + srd521.WardImmune})
		if !held {
			return outcome + ": it isn't affected, and can't be for 1 minute", nil
		}
		w.freed = append(w.freed, c.ID)
		return outcome + ": it is free, and the ward can't affect it again for 1 minute", w.release(c)
	case saved && s.Saved != "":
		return w.spares(c, outcome), nil
	case saved && len(w.damage) == 0:
		return outcome + ": it isn't affected", nil
	case down && s.Slain != "" && !c.Character:
		if s.Source == srd521.FingerOfDeathSpell {
			if w.kind(c) != "humanoid" {
				return outcome, nil
			}
			w.note += " " + s.Slain
			return outcome, markToRise(w.ctx, w.tx, w.campaign, c.ID, srd521.Rises{CasterID: w.caster.String(), CastID: w.ward.Cast.String()})
		}
		w.note += " " + s.Slain
		return outcome, dustCreature(w.ctx, w.tx, w.campaign, c.ID)
	case saved || down:
		return outcome, nil
	}
	if outcome, down, err = w.fails(c, outcome); err != nil || down {
		return outcome, err
	}
	switch {
	case s.Becomes != "":
		return w.becomes(c, outcome)
	case s.Source == srd521.BefuddlementSpell && !c.Character:
		return w.befuddles(c, outcome)
	case !s.Holds():
		return w.does(outcome), nil
	case held:
		return outcome + ": it is still " + s.Grip(), nil
	}
	return w.hold(c, outcome)
}

// check has a creature outside a fight roll the skill of the strike against the DC of
// the spell.
func (w *wardSpring) check(c wardCreature) (string, error) {
	s := w.strike
	if c.Block == nil {
		return "", ErrActionRefresh
	}
	if slices.Contains(w.ward.Ward.Saw, c.Name) {
		return "saw through it already", nil
	}
	bonus, trained := c.Block.Skills[s.Check]
	if !trained {
		bonus = c.Block.Abilities[s.Ability[:3]].Modifier
	}
	_, die, err := srd521.RollCohortDice(1, 20, w.dice)
	if err != nil {
		return "", err
	}
	said := fmt.Sprintf("the %s (%s) check (%d against DC %d)", capitalWord(s.Ability), capitalWord(s.Check), die+bonus, w.ward.DC)
	if die+bonus < w.ward.DC {
		return "fails " + said, nil
	}
	if w.ward.Spell == srd521.ProjectImageSpell {
		w.saw = append(w.saw, c.Name)
	}
	return "succeeds on " + said + ". " + strings.TrimSuffix(s.Does, "."), nil
}

// kind is the creature type of a creature. Every character is a Humanoid.
func (w *wardSpring) kind(c wardCreature) string {
	switch {
	case c.Character:
		return "humanoid"
	case encounterActor(w.encounter, c.ID) != nil:
		return game.ChannelCreatureType(w.encounter, c.ID)
	case c.Block != nil:
		return srd521.CreatureTypeOf(c.Block.Type)
	}
	return ""
}

func (w *wardSpring) saver(c wardCreature) (*areaSaver, error) {
	switch {
	case c.Character:
		return saverForFacts(w.ctx, w.tx, w.campaign, w.caster, c.ID, w.strike.Ability, "none", w.ward.DC, w.fight(c), nil)
	case c.Block == nil:
		return saverFor(w.ctx, w.tx, w.campaign, w.caster, &w.location, c.ID, w.strike.Ability, "none", w.ward.DC, w.fight(c))
	}
	s := &areaSaver{Name: c.Name, Save: srd521.AreaSave{DC: w.ward.DC, Modifier: c.Block.Abilities[w.strike.Ability[:3]].Save}}
	if srd521.MagicResistant(*c.Block) {
		s.Save.Advantage, s.Notes = true, []string{srd521.MagicResistanceAdvantage}
	}
	return s, nil
}

// fight is the encounter for a creature that is in it, or nil.
func (w *wardSpring) fight(c wardCreature) *combat.Encounter {
	if encounterActor(w.encounter, c.ID) == nil {
		return nil
	}
	return w.encounter
}

// hurt deals the ward's damage to a creature and says how much it takes. It reports
// one that dropped to 0 Hit Points.
func (w *wardSpring) hurt(c wardCreature, saver *areaSaver, saved bool) (string, bool, error) {
	evades := false
	if c.Character && w.strike.Half && saver != nil {
		_, _, _, conditions, err := conditionHolder(w.ctx, w.tx, w.campaign, c.ID, w.fight(c))
		if err != nil {
			return "", false, err
		}
		evades = srd521.EvasionApplies(saver.sheet, w.strike.Ability, conditions)
	}
	parts, amounts := []srd521.DamagePart{}, []string{}
	for _, part := range w.damage {
		part.Amount = srd521.SaveForHalfDamage(w.strike.Ability, part.Amount, saved, evades)
		parts = append(parts, part)
		w.taken += part.Amount
		amounts = append(amounts, fmt.Sprintf("%d %s", part.Amount, capitalWord(part.Type)))
	}
	takes := " and takes " + strings.Join(amounts, " and ") + " damage"
	if evades {
		takes += " with Evasion"
	}
	switch {
	case c.Character:
		h, err := damageAreaCharacter(w.ctx, w.tx, w.campaign, c.ID, parts, w.strike.Name, w.fight(c), w.dice)
		if err != nil {
			return "", false, err
		}
		w.note += h.Note
		w.fell = h.HPAfter != nil && *h.HPAfter <= 0
		return takes, w.fell, nil
	case c.Block == nil:
		h, err := damageAreaTarget(w.ctx, w.tx, w.campaign, c.ID, false, parts, w.strike.Name, w.fight(c), w.dice)
		if err != nil {
			return "", false, err
		}
		w.note += h.Note
		if h.Killed {
			w.note += " It drops to 0 Hit Points."
		}
		w.fell = h.Killed
		return takes, h.Killed, nil
	}
	// A creature the story has not hurt yet has no Hit Points recorded.
	if err := w.hasHitPoints(c); err != nil {
		return "", false, err
	}
	target, err := readCreatureDamageTarget(w.ctx, w.tx, w.campaign, c.ID, nil)
	if err != nil {
		return "", false, err
	}
	if target.block == nil {
		target.block = c.Block
	}
	for _, part := range parts {
		amount, resisted, err := target.mitigate(w.ctx, w.tx, w.campaign, c.ID, part, nil)
		if err != nil {
			return "", false, err
		}
		if target.hp, _, err = target.commit(w.ctx, w.tx, w.campaign, c.ID, part.Type, amount, nil); err != nil {
			return "", false, err
		}
		w.note += srd521.ResistanceNote(resisted)
	}
	if target.hp <= 0 {
		w.note += " It dies."
		w.fell = true
		return takes, true, nil
	}
	return takes + fmt.Sprintf(" (%d Hit Points left)", target.hp), false, nil
}

// hold gives a creature the condition of the ward, or what else its grip is, and records
// the hold. A creature that a stored spell holds outside a fight makes the saving throws
// that end the hold, or make it worse, right away.
func (w *wardSpring) hold(c wardCreature, outcome string) (string, error) {
	fight, deep, one := w.fight(c), false, game.HeldOne{ID: c.ID, Name: c.Name, Character: c.Character, Part: w.part}
	if fight == nil && w.strike.Tries > 0 {
		worse, tally, err := w.decides(c)
		if err != nil {
			return "", err
		}
		if outcome = joinOutcome(outcome, "it is "+w.strike.Grip()) + " (" + tally + ")"; !worse {
			return outcome + ", and a moment later it is free", nil
		}
		w.strike, deep = *w.strike.Then, true
		outcome += ". In the end"
	}
	s := w.strike
	one.Deep, one.Until = deep, w.ward.HoldsUntil(s, w.now)
	if fight == nil && s.Again != "" {
		// Nobody is told how long its saving throws leave it that way.
		ends, err := w.outlasts(c)
		if err != nil {
			return "", err
		}
		one.Until = ends
	}
	if s.DamageSave && w.last != nil {
		one.Save = w.last.Save.Modifier
	}
	if s.Condition != "" && w.immune(c, s.Condition) {
		return joinOutcome(outcome, "but it is immune to the "+capitalWord(s.Condition)+" condition"), nil
	}
	if s.Charms && !c.Character {
		if block, err := w.record(c); err != nil {
			return "", err
		} else if block != nil && slices.ContainsFunc(block.ConditionImmunities, func(id string) bool { return strings.EqualFold(id, srd521.ConditionCharmed) }) {
			return joinOutcome(outcome, "but it is immune to the Charmed condition"), nil
		}
	}
	took := true
	var err error
	switch {
	case fight != nil:
		if took, err = gripInFight(w.ctx, w.tx, w.campaign, fight, w.ward, w.caster, one, s, w.now, w.dice); err == nil && took && fight.Active().ID == c.ID {
			fight.StopIfPinned()
		}
	case c.Character && s.Condition != "":
		took, err = holdInWard(w.ctx, w.tx, w.campaign, c.ID, nil, s.Instance(w.ward.Cast, w.part, one.Until), w.dice)
	}
	if err != nil {
		return "", err
	}
	if !took {
		return joinOutcome(outcome, "but it is immune to the "+capitalWord(s.Condition)+" condition"), nil
	}
	w.held = append(w.held, one)
	if outcome = joinOutcome(outcome, "it is "+s.Grip()); one.Until > 0 && (fight != nil || s.Again == "") {
		outcome += " for " + srd521.TimeLeft(one.Until-w.now)
	}
	if s.Willing && fight == nil && !c.Character {
		outcome += ", if it is willing"
	}
	return w.does(outcome), nil
}

// joinOutcome goes on with the sentence about a creature, or starts it.
func joinOutcome(outcome, more string) string {
	switch {
	case outcome == "":
		return strings.TrimPrefix(strings.TrimPrefix(more, "but "), "it ")
	case strings.HasPrefix(more, "but "):
		return outcome + ", " + more
	case strings.HasSuffix(outcome, ". In the end"):
		return outcome + " " + more
	}
	return outcome + ": " + more
}

// holdInWard applies the condition of a ward. Unconscious and Hideous Laughter
// leave the creature Prone.
func holdInWard(ctx context.Context, tx pgx.Tx, campaign, creature uuid.UUID, encounter *combat.Encounter, instance srd521.ConditionInstance, dice srd521.Dice) (bool, error) {
	actor, _, _, before, err := conditionHolder(ctx, tx, campaign, creature, encounter)
	if err != nil {
		return false, err
	}
	falls := instance.Condition == srd521.ConditionUnconscious || instance.Source == srd521.SourceID(srd521.HideousLaughterSpell)
	prone := func(now bool, conditions srd521.Conditions) error {
		if actor != nil {
			actor.Prone = now
			return nil
		}
		conditions.Prone = now
		return saveConditions(ctx, tx, campaign, creature, conditions)
	}
	if falls && !before.Prone {
		if err := prone(true, before); err != nil {
			return false, err
		}
	}
	applied, err := ApplyConditionInstance(ctx, tx, campaign, creature, encounter, instance, dice)
	if err != nil {
		return false, err
	}
	if !applied.Applied && falls && !before.Prone {
		return false, prone(false, before)
	}
	return applied.Applied, nil
}

// wardAffliction is the encounter's record of a hold on one creature, with the rounds it
// lasts.
func wardAffliction(m game.StoryMagic, caster uuid.UUID, one game.HeldOne, strike srd521.WardStrike, now int) (combat.Affliction, int) {
	instance := strike.Instance(m.Cast, one.Part, one.Until)
	a := combat.Affliction{CastID: srd521.WardCastID(instance.ID), Spell: m.Spell, CasterID: caster, TargetID: one.ID, InstanceID: instance.ID, Source: instance.Source, DC: m.DC,
		DamageEnds: strike.DamageEnds, Ability: strike.EndTurnSave(), Choice: m.Choice, Slot: m.Slot, Order: strike.Order}
	if strike.Condition == "" {
		a.InstanceID = ""
	}
	if m.Ward.StoredSlot > 0 {
		a.Slot, a.Choice = m.Ward.StoredSlot, cmp.Or(m.Ward.StoredChoice, m.Choice)
	}
	if strike.Away {
		a.Order = srd521.WardAway
	}
	if strike.DamageSave {
		// Without a command a dominated creature only protects itself.
		a.DamageSave, a.Order, a.SaveModifier = strike.Ability, combat.OrderSelfDefense, one.Save
	}
	if one.Until == 0 {
		return a, wardDayRounds
	}
	return a, min(wardDayRounds, max(1, (one.Until-now)/6))
}

// release takes the condition of a lasting ward from a creature that saved.
func (w *wardSpring) release(c wardCreature) error {
	id := srd521.WardInstanceID(w.ward.Cast, w.part)
	if fight := w.fight(c); fight != nil {
		if a := fight.WardOn(c.ID, id); a != nil {
			fight.EndAffliction(c.ID, a.CastID)
		}
		return nil
	}
	return game.EndWardHolds(w.ctx, w.tx, w.campaign, w.ward.Cast, []game.HeldOne{{ID: c.ID, Character: c.Character, Part: w.part}})
}

// keep records with the caster what the ward did, if that changed it. The damage may
// have changed the caster's record of other holds, so it is read again.
func (w *wardSpring) keep() error {
	if !w.ward.Contract().Dispelled && len(w.held)+len(w.safe)+len(w.freed)+len(w.saw) == 0 {
		return nil
	}
	h, _, _, err := game.ReadCasterMagic(w.ctx, w.tx, w.campaign, w.caster)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(h.Magic, func(m game.StoryMagic) bool { return m.Cast == w.ward.Cast })
	if i < 0 {
		return ErrActionRefresh
	}
	m := &h.Magic[i]
	m.Spring(w.now, w.held, w.safe, func(one game.HeldOne) bool { return one.Part == w.part && slices.Contains(w.freed, one.ID) })
	m.Ward.Saw = append(slices.Clone(m.Ward.Saw), w.saw...)
	if m.Over(w.now) {
		h.Magic = slices.Delete(h.Magic, i, i+1)
	}
	return game.SaveHeldMagic(w.ctx, w.tx, w.campaign, h)
}

// capitalWord names a condition or a creature type in a sentence.
func capitalWord(word string) string {
	if word == "" {
		return ""
	}
	return strings.ToUpper(word[:1]) + word[1:]
}

// springInFight sets off a ward in a fight, on the creatures the storyteller named.
func springInFight(ctx context.Context, tx pgx.Tx, campaign, caster, location uuid.UUID, m game.StoryMagic, spring *game.WardSpring, encounter *combat.Encounter, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if spring == nil || !activeEncounter(encounter) {
		return ErrActionRefresh
	}
	creatures := []wardCreature{}
	for _, id := range spring.Who {
		actor := encounterActor(encounter, id)
		if actor == nil {
			return ErrActionRefresh
		}
		creatures = append(creatures, wardCreature{ID: id, Name: actor.Name, Character: actor.Player})
	}
	w := &wardSpring{ctx: ctx, tx: tx, campaign: campaign, caster: caster, location: location, ward: m, part: spring.Part, encounter: encounter, now: r.TimeAfter, dice: dice, receipt: r}
	results, err := w.on(creatures)
	if err != nil {
		return err
	}
	r.Results = append(append(r.Results, srd521.CohortResult{Target: m.Contract().Label, Outcome: m.GoesOff(spring.What)}), results...)
	return nil
}

// materializeWards brings the holds of wards into the encounter that Initiative
// was just rolled for.
func materializeWards(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) error {
	casters, err := game.ReadHeldMagic(ctx, tx, campaign)
	if err != nil || len(casters) == 0 {
		return err
	}
	now, err := damageClock(ctx, tx, campaign, encounter)
	if err != nil {
		return err
	}
	for _, h := range casters {
		for _, m := range h.Magic {
			if m.Ward == nil || !m.Live(h.Concentration, now) {
				continue
			}
			for _, one := range m.Held {
				strike, ok := m.StrikeOf(one)
				if encounterActor(encounter, one.ID) == nil || !ok || one.Until > 0 && now >= one.Until {
					continue
				}
				if _, err := gripInFight(ctx, tx, campaign, encounter, m, h.Caster, one, strike, now, dice); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// carryWards takes the creatures that a ward lost in a fight out of its caster's
// record. It runs at the end of the fight, before the encounter forgets its
// afflictions. What a character could end only with a save at the end of a turn is
// over with the turns.
func carryWards(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter) error {
	encounter.DropLooseWards()
	casters, err := game.ReadHeldMagic(ctx, tx, campaign)
	if err != nil {
		return err
	}
	for _, h := range casters {
		changed := false
		for i := range h.Magic {
			m := &h.Magic[i]
			if m.Ward == nil {
				continue
			}
			before := len(m.Held)
			m.Held = slices.DeleteFunc(m.Held, func(one game.HeldOne) bool {
				j := slices.IndexFunc(encounter.Actors, func(actor combat.EncounterActor) bool { return actor.ID == one.ID })
				if j < 0 {
					return false
				}
				id := srd521.WardInstanceID(m.Cast, one.Part)
				if a := encounter.WardOn(one.ID, id); a != nil && one.Character && a.Ability != "" {
					encounter.EndAffliction(one.ID, a.CastID)
				}
				return !encounter.WardGrips(one.ID, id) || encounter.Actors[j].HP <= 0 && !one.Character
			})
			changed = changed || len(m.Held) != before
		}
		if !changed {
			continue
		}
		if err := game.SaveHeldMagic(ctx, tx, campaign, h); err != nil {
			return err
		}
	}
	return nil
}

// ward returns the creatures that a ward still holds.
func (s *heldSettling) ward(m game.StoryMagic) ([]game.HeldOne, error) {
	left := []game.HeldOne{}
	for _, one := range m.Held {
		id := srd521.WardInstanceID(m.Cast, one.Part)
		strike, ok := m.StrikeOf(one)
		if !ok || one.Until > 0 && s.now >= one.Until {
			continue
		}
		holds := false
		switch {
		case encounterActor(s.encounter, one.ID) != nil:
			holds = s.encounter.WardGrips(one.ID, id)
		case one.Character && strike.Condition == "":
			holds = true
		case one.Character:
			var err error
			if holds, err = s.has(one.ID, id); err != nil {
				return nil, err
			}
		default:
			if err := s.tx.QueryRow(s.ctx, `SELECT COALESCE((SELECT alive AND COALESCE(hp,1)>0 FROM npcs WHERE id=$1 AND campaign_id=$2),false)`, one.ID, s.campaign).Scan(&holds); err != nil {
				return nil, fmt.Errorf("read what the ward holds: %w", err)
			}
			switch {
			case !holds || !one.Hurt:
			case strike.DamageSave:
				saved, err := srd521.AreaSave{DC: m.DC, Modifier: one.Save, Advantage: true}.Resolve(s.dice)
				if err != nil {
					return nil, err
				}
				if holds = !saved; saved {
					s.notes += fmt.Sprintf(" Taking damage, %s succeeds on the repeated %s save: %s ends on it.", one.Name, abilityLabel(strike.Ability), strike.Name)
				} else {
					s.notes += fmt.Sprintf(" Taking damage, %s fails the repeated %s save: %s holds.", one.Name, abilityLabel(strike.Ability), strike.Name)
				}
			case strike.DamageEnds:
				s.notes += fmt.Sprintf(" %s took damage: %s ends on it.", one.Name, m.Contract().Label)
				holds = false
			}
		}
		if holds {
			one.Hurt = false
			left = append(left, one)
		}
	}
	return left, nil
}

// endWardInFight frees the creatures of the fight that a ward still holds, when
// its caster ends it.
func endWardInFight(encounter *combat.Encounter, cast uuid.UUID) {
	if !activeEncounter(encounter) {
		return
	}
	for _, a := range slices.Clone(encounter.Afflictions) {
		if a.OfCast(cast.String()) {
			encounter.EndAffliction(a.TargetID, a.CastID)
		}
	}
	for _, t := range slices.Clone(encounter.TurnEffects) {
		if t.ID == cast.String() {
			encounter.EndTurnEffect(t.ID, t.TargetID)
		}
	}
}

// wardTool sets off the wards of a character for the storyteller, inside the
// transaction of the story turn.
type wardTool struct{}

func (wardTool) SpringWard(ctx context.Context, campaign, actor uuid.UUID, plan tools.WardSpring) (map[string]any, error) {
	tx, ok := ctx.Value(toolTxKey{}).(pgx.Tx)
	if !ok {
		return nil, errors.New("a ward goes off only in a story turn")
	}
	return SpringWard(ctx, tx, campaign, actor, plan, actionDice{})
}

// SpringWard sets off a ward of the acting character outside a fight and returns
// what it did, for the story.
func SpringWard(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, plan tools.WardSpring, dice srd521.Dice) (map[string]any, error) {
	ward, err := game.NewStoryService(tx).ReadyWard(ctx, campaign, actor, plan)
	if err != nil {
		return nil, err
	}
	var results []srd521.CohortResult
	if ward.Magic.Spell == srd521.ContingencySpell {
		results, err = holdInStory(ctx, tx, campaign, actor, ward.Magic, dice)
	} else {
		results, err = springInStory(ctx, tx, campaign, actor, ward, dice)
	}
	if err != nil {
		return nil, err
	}
	// The damage may have ended another spell's hold.
	freed, err := settleHeld(ctx, tx, campaign, nil, func(uuid.UUID) bool { return false }, dice)
	if err != nil {
		return nil, err
	}
	souls, err := settleHosts(ctx, tx, campaign, nil, uuid.Nil, nil, false, dice)
	if err != nil {
		return nil, err
	}
	freed += souls
	out := []string{}
	for _, r := range results {
		out = append(out, r.Target+" "+strings.TrimSuffix(r.Outcome, ".")+".")
	}
	if freed = strings.TrimSpace(freed); freed != "" {
		out = append(out, freed)
	}
	return map[string]any{"name": ward.Magic.Contract().Label, "reason": plan.Reason, "results": out}, nil
}

// springInStory rolls what a ward does to the creatures that the storyteller named.
func springInStory(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, ward *game.ReadyWard, dice srd521.Dice) ([]srd521.CohortResult, error) {
	w := &wardSpring{ctx: ctx, tx: tx, campaign: campaign, caster: actor, location: ward.Magic.Location, ward: ward.Magic, part: ward.Part, now: ward.Now, dice: dice}
	creatures := []wardCreature{}
	for _, c := range ward.Creatures {
		creatures = append(creatures, wardCreature{ID: c.ID, Name: c.Name, Character: c.Block == nil, Block: c.Block})
	}
	for i := range ward.Vehicles {
		creatures = append(creatures, wardCreature{Name: fmt.Sprintf("Vehicle %d", i+1)})
	}
	return w.on(creatures)
}
