package engine

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// What the spells in a spell glyph do besides the damage, the saving throws and the
// conditions of the other wards (srd521.WardStrike): spell attacks, healing and other gifts,
// words of power, Dispel Magic, Polymorph and Prismatic Spray, and the holds that act on
// a creature's turns. A character that sets off a ward here is always its own caster.

// stores has a spell of the glyph do what no other ward does to a creature. It reports a
// strike that it took care of.
func (w *wardSpring) stores(c wardCreature, held bool) (string, bool, error) {
	s := w.strike
	var act func(wardCreature) (string, error)
	switch {
	case w.ward.Spell != srd521.GlyphSpell:
		return "", false, nil
	case s.Dispels > 0:
		act = w.dispels
	case s.Source == srd521.PrismaticSpraySpell:
		act = w.sprays
	case s.Gift && (s.Ability == "" || c.ID == w.caster):
		act = w.gives
	case s.Attack:
		act = func(c wardCreature) (string, error) { return w.attacks(c, held) }
	case s.Most > 0:
		act = w.speaks
	case s.Ability == "" && s.Holds():
		act = func(c wardCreature) (string, error) { return w.hold(c, "") }
	case s.Ability == "" && len(w.damage) > 0:
		act = func(c wardCreature) (string, error) {
			takes, _, err := w.hurt(c, nil, false)
			return w.does(strings.TrimPrefix(takes, " and ")), err
		}
	case s.Ability == "" && s.One:
		return w.does(""), true, nil
	case s.Becomes != "" || s.Source == srd521.AnimalMessengerSpell:
		reason, err := w.misfits(c)
		return reason, reason != "", err
	default:
		return "", false, nil
	}
	outcome, err := act(c)
	return outcome, true, err
}

// does ends a sentence about a creature with what the strike does besides.
func (w *wardSpring) does(outcome string) string {
	does := strings.TrimSuffix(w.strike.Does, ".")
	switch {
	case does == "":
		return outcome
	case outcome == "" && strings.HasPrefix(does, "It "):
		return strings.TrimPrefix(does, "It ")
	case outcome == "":
		return "sets it off. " + does
	}
	return outcome + ". " + does
}

// record is the stat block of a creature, or nil.
func (w *wardSpring) record(c wardCreature) (*srd521.Monster, error) {
	if c.Block != nil || c.Character || w.fight(c) == nil {
		return c.Block, nil
	}
	facts, ok := w.encounter.OwnBlocks(c.ID)
	if !ok {
		return nil, nil
	}
	return npcRecord(facts)
}

// misfits says why an Animal Messenger or a Polymorph can't affect a creature, or "".
func (w *wardSpring) misfits(c wardCreature) (string, error) {
	limit := ""
	if c.Character {
		var level int
		if err := w.tx.QueryRow(w.ctx, `SELECT level FROM player_characters WHERE id=$1 AND campaign_id=$2`, c.ID, w.campaign).Scan(&level); err != nil {
			return "", fmt.Errorf("read the character: %w", err)
		}
		limit = srd521.PolymorphLimit(level)
	} else {
		block, err := w.record(c)
		if err != nil || block == nil {
			return "", err
		}
		limit = block.CR
	}
	if w.strike.Becomes != "" {
		if srd521.PolymorphReason(w.strike.Becomes, c.Name, limit) != "" {
			return fmt.Sprintf("isn't affected, because that Beast has a higher Challenge Rating than %s allows", limit), nil
		}
		return "", nil
	}
	if limit != "0" {
		return "isn't affected, because its Challenge Rating is above 0", nil
	}
	return "", nil
}

// attacks makes the spell attacks of the strike against a creature.
func (w *wardSpring) attacks(c wardCreature, held bool) (string, error) {
	s := w.strike
	armor, facts, err := w.defends(c)
	if err != nil {
		return "", err
	}
	said, landed := []string{}, false
	for range max(1, s.Rays) {
		roll, err := s.AttackRoll(w.ward.DC, armor, facts, w.dice)
		if err != nil {
			return "", err
		}
		w.encounter.SpendAdvantageAgainst(c.ID, uuid.Nil)
		outcome, amount := fmt.Sprintf("is hit by the spell attack (%d)", roll.Total), roll.Damage
		switch {
		case roll.Outcome == "critical-hit":
			outcome = fmt.Sprintf("is hit by the spell attack (%d, a Critical Hit)", roll.Total)
		case roll.Outcome != "miss":
		case !s.Grazes:
			said = append(said, fmt.Sprintf("isn't hit by the spell attack (%d)", roll.Total))
			continue
		default:
			d := s.Damage[0]
			if _, amount, err = srd521.RollCohortDice(d.Count, d.Sides, w.dice); err != nil {
				return "", err
			}
			outcome, amount = fmt.Sprintf("isn't hit by the spell attack (%d), but is splashed", roll.Total), amount/2
		}
		landed = landed || roll.Outcome != "miss"
		w.damage = []srd521.DamagePart{{Type: roll.DamageType, Amount: amount}}
		takes, down, err := w.hurt(c, nil, false)
		if err != nil {
			return "", err
		}
		if said = append(said, outcome+takes); down {
			return strings.Join(said, "; "), nil
		}
	}
	outcome := strings.Join(said, "; ")
	if !landed {
		return outcome, nil
	}
	later, down, err := w.later(c)
	if outcome += later; err != nil || down {
		return outcome, err
	}
	switch {
	case held:
		return outcome + ": it is still " + s.Grip(), nil
	case s.Holds():
		return w.hold(c, outcome)
	}
	return w.does(outcome), nil
}

// defends is the Armor Class of a creature against a spell attack, and what else counts
// for the roll.
func (w *wardSpring) defends(c wardCreature) (int, srd521.IncomingAttack, error) {
	var facts srd521.IncomingAttack
	fight := w.fight(c)
	if c.Character || fight != nil {
		_, _, _, conditions, err := conditionHolder(w.ctx, w.tx, w.campaign, c.ID, fight)
		if err != nil {
			return 0, facts, err
		}
		against, err := srd521.ConditionAttack(srd521.Combatant{ID: "ward"}, srd521.Combatant{ID: c.ID.String(), Conditions: conditions}, false, nil)
		if err != nil {
			return 0, facts, err
		}
		facts = srd521.IncomingAttack{Advantage: append(against.Advantage, w.encounter.AdvantageAgainst(c.ID, uuid.Nil).Labels...), Disadvantage: against.Disadvantage, CriticalOnHit: against.CriticalOnHit}
		if actor := encounterActor(fight, c.ID); actor != nil && actor.Dodging {
			facts.Disadvantage = append(facts.Disadvantage, "it dodges")
		}
	}
	switch {
	case c.Character:
		armor, err := playerArmorClass(w.ctx, w.tx, w.campaign, c.ID)
		return armor, facts, err
	case fight == nil:
		return c.Block.AC, facts, nil
	}
	known, err := game.FightFacts(w.ctx, w.tx, w.campaign, c.ID, w.caster, &w.location, true, fight)
	if err != nil || known == nil || known.Defense == nil {
		return 0, facts, cmpErr(err)
	}
	change, err := spellArmor(w.ctx, w.tx, w.campaign, fight, c.ID)
	return known.Defense.ArmorClass + change, facts, err
}

// later deals the damage that comes at the end of a creature's next turn: then in a fight,
// and at once where nobody's turns are tracked. It reports a creature that it dropped.
func (w *wardSpring) later(c wardCreature) (string, bool, error) {
	if len(w.strike.Later) == 0 {
		return "", false, nil
	}
	d := w.strike.Later[0]
	if fight := w.fight(c); fight != nil && !c.Character {
		event := srd521.DelayedDamage{CastID: w.ward.Cast.String(), Spell: w.strike.Source, CasterID: w.caster.String(), TargetID: c.ID.String(), Target: c.Name, DamageType: d.Type, Slot: w.ward.Ward.StoredSlot}
		_, err := fight.ScheduleTargetTurnEnd(event)
		return fmt.Sprintf("; %dd%d more %s damage waits for the end of its next turn", d.Count, d.Sides, capitalWord(d.Type)), false, err
	}
	_, total, err := srd521.RollCohortDice(d.Count, d.Sides, w.dice)
	if err != nil {
		return "", false, err
	}
	w.damage, w.strike.Half = []srd521.DamagePart{{Type: d.Type, Amount: total}}, false
	takes, down, err := w.hurt(c, nil, false)
	return "; a few seconds later it" + strings.TrimPrefix(takes, " and"), down, err
}

// speaks has a word of power work on a creature that has few enough Hit Points.
func (w *wardSpring) speaks(c wardCreature) (string, error) {
	hp, err := w.hitPoints(c)
	if err != nil {
		return "", err
	}
	if hp <= w.strike.Most {
		if w.strike.Kills {
			return w.dies(c)
		}
		return w.hold(c, "")
	}
	w.strike = *w.strike.Beyond
	if len(w.strike.Damage) == 0 {
		w.slows(c)
		return w.does(""), nil
	}
	if err := w.roll(); err != nil {
		return "", err
	}
	takes, _, err := w.hurt(c, nil, false)
	return "has too many Hit Points to die of it" + takes, err
}

// hitPoints are what a creature has now.
func (w *wardSpring) hitPoints(c wardCreature) (hp int, err error) {
	switch actor := encounterActor(w.encounter, c.ID); {
	case actor != nil:
		return actor.HP, nil
	case c.Character:
		err = w.tx.QueryRow(w.ctx, `SELECT hp FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, c.ID, w.campaign).Scan(&hp)
	default:
		if err = w.hasHitPoints(c); err == nil {
			err = w.tx.QueryRow(w.ctx, `SELECT hp FROM npcs WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, c.ID, w.campaign).Scan(&hp)
		}
	}
	if err != nil {
		return 0, fmt.Errorf("read Hit Points: %w", err)
	}
	return hp, nil
}

// hasHitPoints records the Hit Points of a creature that the story has not hurt yet.
func (w *wardSpring) hasHitPoints(c wardCreature) error {
	if c.Block == nil {
		return nil
	}
	if _, err := w.tx.Exec(w.ctx, `UPDATE npcs SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND hp IS NULL`, c.Block.HP.Average, c.ID, w.campaign); err != nil {
		return fmt.Errorf("set Hit Points: %w", err)
	}
	return nil
}

// dies has a creature die at once.
func (w *wardSpring) dies(c wardCreature) (string, error) {
	fight := w.fight(c)
	if !c.Character {
		return "dies", killCreatureOutright(w.ctx, w.tx, w.campaign, c.ID, fight)
	}
	ward, err := NegateInstantDeath(w.ctx, w.tx, w.campaign, c.ID, fight, srd521.SourceID(w.strike.Source))
	if err != nil {
		return "", err
	}
	if ward != nil {
		return "would die, but Death Ward keeps it alive and ends", nil
	}
	var stats []byte
	if err := w.tx.QueryRow(w.ctx, `UPDATE player_characters SET hp=0,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 RETURNING stats`, c.ID, w.campaign).Scan(&stats); err != nil {
		return "", fmt.Errorf("set Hit Points: %w", err)
	}
	if fight != nil {
		fight.SetHP(c.ID, 0)
	}
	// Without its Hit Points a host's body or an astral form dies, not the character.
	if srd521.BodySpared(stats) {
		return "dies", nil
	}
	if err := saveDeathSaves(w.ctx, w.tx, w.campaign, c.ID, srd521.DeathSaves{Dead: true}); err != nil {
		return "", err
	}
	if fight != nil {
		fight.Status = "completed"
	}
	return "dies", recordDeath(w.ctx, w.tx, w.campaign, c.ID, w.now, srd521.DeathByInstantEffect)
}

// slows takes the whole Speed of a creature in the fight until the caster's next turn.
func (w *wardSpring) slows(c wardCreature) {
	if fight := w.fight(c); fight != nil {
		fight.Slow(c.ID, w.caster, powerWordStunSlowFeet)
	}
}

// spares is what the strike still does to a creature that saved.
func (w *wardSpring) spares(c wardCreature, outcome string) string {
	fight := w.fight(c)
	switch {
	case w.strike.Source == srd521.FleshToStoneSpell:
		w.slows(c)
	case fight == nil:
	case w.strike.Source == srd521.IrresistibleDanceSpell:
		fight.AddDance(c.ID, w.caster, w.ward.Cast.String())
	case w.strike.Source == srd521.RayOfEnfeeblementSpell:
		fight.AddTurnEffect(combat.TurnEffect{ID: w.ward.Cast.String(), Kind: combat.TurnEffectEnfeebledNext, Spell: w.strike.Source, CasterID: w.caster, TargetID: c.ID}, 1)
	}
	return outcome + ". " + w.strike.Saved
}

// fails is what a failed save leads to before any hold: the creature falls Prone, takes more
// damage later, or loses Hit Points from its maximum. It reports one that dropped to 0.
func (w *wardSpring) fails(c wardCreature, outcome string) (string, bool, error) {
	if w.strike.Prone {
		if err := w.falls(c); err != nil {
			return "", false, err
		}
	}
	if w.ward.Spell != srd521.GlyphSpell {
		return outcome, false, nil
	}
	harmed, err := w.harmed(c)
	if err != nil {
		return "", false, err
	}
	later, down, err := w.later(c)
	return outcome + harmed + later, down, err
}

// harmed is what Harm does besides its damage: the creature's Hit Point maximum falls by as
// much.
func (w *wardSpring) harmed(c wardCreature) (string, error) {
	if w.strike.Source != srd521.HarmSpell || w.taken < 1 {
		return "", nil
	}
	if !c.Character {
		most := w.taken + 1
		if c.Block != nil {
			most = c.Block.HP.Average
		}
		return reduceCreatureHitPointMaximum(w.ctx, w.tx, w.campaign, game.CohortTarget{ID: c.ID, MaxHP: most}, w.encounter, srd521.HPMaxReduction{ID: uuid.NewString(), Source: srd521.HarmSource, Amount: w.taken})
	}
	var most int
	if err := w.tx.QueryRow(w.ctx, `SELECT max_hp FROM player_characters WHERE id=$1 AND campaign_id=$2`, c.ID, w.campaign).Scan(&most); err != nil {
		return "", fmt.Errorf("read Hit Points: %w", err)
	}
	amount := min(w.taken, most-1)
	if amount < 1 {
		return "", nil
	}
	receipt, err := ReduceHitPointMaximum(w.ctx, w.tx, w.campaign, c.ID, w.encounter, srd521.HPMaxReduction{ID: uuid.New().String(), Source: srd521.HarmSource, Amount: amount})
	if err != nil {
		return "", err
	}
	if receipt.Prevented {
		return "; its Hit Point maximum can't be reduced", nil
	}
	return fmt.Sprintf("; its Hit Point maximum is reduced by %d, the Necrotic damage it took, until it finishes a Long Rest", receipt.Reduction.Amount), nil
}

// falls has a creature fall Prone. Outside a fight only a character keeps that.
func (w *wardSpring) falls(c wardCreature) error {
	if actor := encounterActor(w.encounter, c.ID); actor != nil {
		actor.FallProne()
		return nil
	}
	if !c.Character {
		return nil
	}
	_, _, _, conditions, err := conditionHolder(w.ctx, w.tx, w.campaign, c.ID, nil)
	if err != nil {
		return err
	}
	conditions.Prone = true
	return saveConditions(w.ctx, w.tx, w.campaign, c.ID, conditions)
}

// gives has a beneficial spell work on a creature. The caster has its real effect; what
// another creature has besides Hit Points is for the storyteller to play.
func (w *wardSpring) gives(c wardCreature) (string, error) {
	s := w.strike
	if c.ID == w.caster {
		switch srd521.GiftOnCaster(s.Source) {
		case srd521.GiftCast:
			return w.casts()
		case srd521.GiftLasts:
			return w.lasts(c)
		}
	}
	if fight := w.fight(c); s.Willing && fight != nil && !c.Character && !fight.IsAlly(c.ID) {
		return "isn't willing, so the spell does nothing to it", nil
	}
	said := []string{}
	if s.Heals.Count > 0 || s.Flat > 0 {
		if w.healed == 0 {
			_, total, err := srd521.RollCohortDice(s.Heals.Count, s.Heals.Sides, w.dice)
			if err != nil {
				return "", err
			}
			w.healed = total + s.Flat
		}
		healed, err := w.heals(c)
		if err != nil {
			return "", err
		}
		said = append(said, healed)
	}
	if len(s.Cures) > 0 {
		cured, err := w.cures(c)
		if err != nil {
			return "", err
		}
		said = append(said, cured)
	}
	if ends := s.Source == srd521.HealSpell || w.ward.Ward.StoredChoice == srd521.GreaterRestorationMind; ends && !c.Character {
		mind, err := clearMind(w.ctx, w.tx, w.campaign, c.ID, w.now)
		if err != nil {
			return "", err
		}
		if mind != "" {
			said = append(said, strings.TrimPrefix(mind, "; "))
		}
	}
	if s.Holds() {
		return w.hold(c, strings.Join(said, "; "))
	}
	return w.does(strings.Join(said, "; ")), nil
}

// heals gives a creature Hit Points back.
func (w *wardSpring) heals(c wardCreature) (string, error) {
	hp, err := w.hitPoints(c)
	if err != nil {
		return "", err
	}
	target := game.CohortTarget{ID: c.ID, Kind: "creature", Name: c.Name, HP: hp, MaxHP: hp}
	if c.Character {
		target.Kind = "character"
	} else if actor := encounterActor(w.encounter, c.ID); actor != nil {
		target.MaxHP = max(hp, actor.MaxHP)
	} else if c.Block != nil {
		target.MaxHP = max(hp, c.Block.HP.Average)
	}
	healed, err := healCohortTarget(w.ctx, w.tx, w.campaign, target, min(w.healed, max(1, target.MaxHP-hp)), w.encounter, w.dice)
	if err == nil && target.Kind == "creature" && hp >= target.MaxHP && healed.Outcome == "regains up to 1 Hit Points" {
		return "has all its Hit Points", nil
	}
	return healed.Outcome, err
}

// cures ends the conditions that the spell ends on a creature.
func (w *wardSpring) cures(c wardCreature) (string, error) {
	names := []string{}
	for _, name := range w.strike.Cures {
		names = append(names, capitalWord(name))
	}
	said, last := "isn't ", names[len(names)-1]
	if len(names) > 1 {
		said += strings.Join(names[:len(names)-1], ", ") + " or "
	}
	said += last + " any more"
	ends := func(i srd521.ConditionInstance) bool { return slices.Contains(w.strike.Cures, i.Condition) }
	switch fight := w.fight(c); {
	case fight != nil:
		actor, over := encounterActor(fight, c.ID), []combat.Affliction{}
		for _, a := range slices.Clone(fight.Afflictions) {
			if a.TargetID == c.ID && slices.ContainsFunc(actor.Instances, func(i srd521.ConditionInstance) bool { return i.ID == a.InstanceID && ends(i) }) {
				if gone := fight.EndAffliction(c.ID, a.CastID); gone != nil {
					over = append(over, *gone)
				}
			}
		}
		actor.Conditions, _ = actor.Without(ends)
		if err := recordCharmEnded(w.ctx, w.tx, w.campaign, over); err != nil {
			return "", err
		}
	case !c.Character:
		var properties []byte
		if err := w.tx.QueryRow(w.ctx, `SELECT properties FROM npcs WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, c.ID, w.campaign).Scan(&properties); err != nil {
			return "", fmt.Errorf("read the conditions of the creature: %w", err)
		}
		before, err := srd521.DecodeConditions(properties)
		if err != nil {
			return "", err
		}
		if after, gone := before.Without(ends); len(gone) > 0 {
			if err := saveIndigoConditions(w.ctx, w.tx, w.campaign, c.ID, after); err != nil {
				return "", err
			}
		}
	}
	return said, nil
}

// casts has the glyph's own caster get a stored spell as if they had cast it on themselves.
func (w *wardSpring) casts() (string, error) {
	r, held, err := castHeld(w.ctx, w.tx, w.campaign, w.caster, w.ward, w.encounter, w.dice)
	switch {
	case err != nil:
		return "", err
	case held.Blocked != "":
		if len(w.strike.Cures) > 0 || w.strike.State == "" {
			return "has nothing on it that " + w.strike.Name + " ends", nil
		}
		return "gets nothing from " + w.strike.Name + ": " + strings.TrimSuffix(held.Blocked, "."), nil
	}
	if w.receipt != nil && r.Spell != "" {
		w.receipt.After, w.receipt.SourceIDs = r.After, append(w.receipt.SourceIDs, r.SourceIDs...)
	}
	said := []string{}
	for _, one := range r.Results {
		said = append(said, strings.TrimSuffix(one.Outcome, "."))
	}
	return strings.Join(said, "; "), nil
}

// lasts gives the glyph's own caster a spell that would need Concentration, for its whole
// duration.
func (w *wardSpring) lasts(c wardCreature) (string, error) {
	effect := w.strike.StoredEffect(uuid.New().String(), w.ward.Ward.StoredChoice, w.ward.Ward.StoredSlot, w.now)
	if err := storePotion(w.ctx, w.tx, w.campaign, c.ID, effect); err != nil {
		return "", err
	}
	if w.strike.Source == srd521.GaseousFormSpell {
		if err := enterMist(w.ctx, w.tx, w.campaign, c.ID, w.encounter); err != nil {
			return "", err
		}
	}
	outcome := w.does("is " + w.strike.State + " for " + srd521.TimeLeft(w.strike.Seconds))
	if !activeEncounter(w.encounter) {
		return outcome, nil
	}
	return outcome, game.MarkSpellInvisible(w.ctx, w.tx, w.campaign, w.encounter)
}

// dispels has a stored Dispel Magic end the spells on a creature.
func (w *wardSpring) dispels(c wardCreature) (string, error) {
	campaign, pc, err := game.ReadActionSnapshot(w.ctx, w.tx, w.campaign, w.caster, uuid.Nil, true)
	if err != nil {
		return "", fmt.Errorf("read the caster: %w", err)
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return "", err
	}
	target := game.CohortTarget{ID: c.ID, Kind: "creature", Name: c.Name}
	if c.Character {
		target.Kind = "self"
	}
	links, ongoing, err := game.DispelOn(w.ctx, w.tx, campaign, pc, target, w.strike.Dispels, w.now)
	if err != nil {
		return "", err
	}
	if len(links)+len(ongoing) == 0 {
		return "is under no spell that Dispel Magic can end", nil
	}
	r := &srd521.CohortCastReceipt{SlotLevel: w.strike.Dispels, TimeBefore: w.now, TimeAfter: w.now}
	if w.receipt != nil {
		r.After = w.receipt.After
	}
	if err := confirmDispelLow(w.ctx, w.tx, w.campaign, target, links, ongoing, w.encounter, "", sheet, r, w.dice); err != nil {
		return "", err
	}
	if w.receipt != nil {
		w.receipt.After = r.After
	}
	said := []string{}
	for _, one := range r.Results[:len(r.Results)-1] {
		said = append(said, one.Target+": "+strings.TrimSuffix(one.Outcome, "."))
	}
	return "is struck by Dispel Magic. " + strings.Join(said, "; "), nil
}

// sprays has the rays of a Prismatic Spray strike a creature, with one saving throw against
// them all.
func (w *wardSpring) sprays(c wardCreature) (string, error) {
	rolled, err := srd521.RollPrismaticSpray(w.dice)
	if err != nil {
		return "", err
	}
	w.strike.Half = true
	saved, outcome, err := w.saves(c)
	if err != nil {
		return "", err
	}
	saver, stone, gone := w.last, false, false
	for _, ray := range rolled.Rays {
		condition := srd521.ConditionRestrained
		if ray.Face == 7 {
			condition = srd521.ConditionBlinded
		}
		switch {
		case ray.DamageType != "":
			w.damage = []srd521.DamagePart{{Type: ray.DamageType, Amount: ray.Total}}
			takes, down, err := w.hurt(c, saver, saved)
			if outcome += takes; err != nil || down {
				return outcome, err
			}
		case saved:
			outcome += "; a ray without damage doesn't affect it"
		case w.immune(c, condition):
			outcome += "; it is immune to the " + capitalWord(condition) + " condition"
		case w.fight(c) != nil:
			does, err := w.dyed(c, condition)
			if err != nil {
				return "", err
			}
			outcome += "; it " + does
		default:
			outcome += "; it is " + capitalWord(condition)
			stone, gone = stone || ray.Face == 6, gone || ray.Face == 7
		}
	}
	for _, more := range []struct {
		due bool
		act func(wardCreature) (string, error)
	}{{gone, w.banished}, {stone, w.petrified}} {
		if more.due {
			does, err := more.act(c)
			if err != nil {
				return "", err
			}
			outcome += ". " + strings.TrimSuffix(does, ".")
		}
	}
	return outcome, nil
}

// becomes has a stored Polymorph give a creature the shape of a Beast.
func (w *wardSpring) becomes(c wardCreature, outcome string) (string, error) {
	form, err := srd521.BeastFormRecord(w.strike.Becomes)
	if err != nil {
		return "", ErrActionRefresh
	}
	if err := w.hasHitPoints(c); err != nil {
		return "", err
	}
	shape := &srd521.Polymorphed{Cast: w.ward.Cast.String(), Caster: w.caster.String(), Form: form.Slug, Revision: form.Revision, Until: w.now + w.strike.Seconds, Level: w.ward.Ward.StoredSlot, Unbound: true}
	pool, err := takeShape(w.ctx, w.tx, w.campaign, w.caster, &srd521.Build{}, c.ID, c.Character, shape, true, w.now)
	if err != nil {
		return "", err
	}
	outcome += ": it becomes " + form.WithArticle() + " for " + srd521.TimeLeft(w.strike.Seconds) + pool
	if !activeEncounter(w.encounter) {
		return w.does(outcome), nil
	}
	return w.does(outcome), syncShapes(w.ctx, w.tx, w.campaign, w.encounter, w.now)
}

// befuddles has a stored Befuddlement take the mind of a creature, for as long as it does
// after the caster's own casting.
func (w *wardSpring) befuddles(c wardCreature, outcome string) (string, error) {
	saver := w.last
	if c.Block != nil {
		mind := c.Block.Abilities["int"].Save
		saver.Defense = &game.SpellDefense{Intelligence: &mind, MagicResistance: srd521.MagicResistant(*c.Block)}
	}
	r := &srd521.CohortCastReceipt{TimeBefore: w.now, TimeAfter: w.now}
	if err := befuddle(w.ctx, w.tx, w.campaign, w.caster, c.ID, saver, r, w.ward.Cast, w.fight(c), w.dice); err != nil {
		return "", err
	}
	return w.does(outcome + ": it is " + w.strike.State), nil
}

// favors changes the saving throw of a creature against a stored spell: some kinds always
// succeed, and some spells give one that is fighting Advantage.
func (w *wardSpring) favors(c wardCreature, saver *areaSaver) error {
	if s := w.strike; s.Spares != "" && w.kind(c) == s.Spares {
		saver.Save.AutoSucceed = true
		saver.Notes = append(saver.Notes, "a "+capitalWord(s.Spares)+" always does")
	} else if s.Sleepers {
		awake, err := w.sleepless(c, saver)
		if err != nil {
			return err
		}
		if awake {
			saver.Save.AutoSucceed = true
			saver.Notes = append(saver.Notes, "magic can't put it to sleep")
		}
	}
	if w.strike.Wary && w.fight(c) != nil {
		saver.Save.Advantage = true
		saver.Notes = append(saver.Notes, "it is fighting, which gives Advantage")
	}
	return nil
}

// sleepless reports a creature that Sleep never affects: it doesn't sleep, or it is immune
// to the Exhaustion condition.
func (w *wardSpring) sleepless(c wardCreature, saver *areaSaver) (bool, error) {
	switch {
	case c.Character:
		var stats []byte
		if err := w.tx.QueryRow(w.ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, c.ID, w.campaign).Scan(&stats); err != nil {
			return false, fmt.Errorf("read the character: %w", err)
		}
		return srd521.MagicCantSleep(stats, w.now), nil
	case c.Block != nil:
		return slices.ContainsFunc(c.Block.ConditionImmunities, func(id string) bool { return strings.EqualFold(id, "exhaustion") }), nil
	case saver.Defense != nil:
		return saver.Defense.ExhaustionImmune || !saver.Defense.Sleeps && !saver.Defense.SleepUnstated, nil
	}
	return false, nil
}

// outlasts rolls how long a hold lasts whose creature saves against it at the end of each of
// its turns, outside a fight, and returns the campaign second that ends it.
func (w *wardSpring) outlasts(c wardCreature) (int, error) {
	again := w.strike
	again.Ability = again.Again
	before := w.strike
	w.strike = again
	saver, err := w.saver(c)
	w.strike = before
	if err != nil {
		return 0, err
	}
	saver.against(again.Condition)
	seconds, err := srd521.RepeatedSaves(saver.Save, 600, w.dice)
	if err != nil {
		return 0, err
	}
	return w.now + cmp.Or(seconds, 600*srd521.SaveSeconds), nil
}

// decides rolls the saving throws that a creature outside a fight makes at the end of its
// turns against a hold that so many of them decide. It reports one that failed them.
func (w *wardSpring) decides(c wardCreature) (bool, string, error) {
	tries, ability, won, lost := w.strike.Tries, w.strike.Ability, 0, 0
	for won < tries && lost < tries {
		saved, _, err := w.saves(c)
		if err != nil {
			return false, "", err
		}
		if saved {
			won++
		} else {
			lost++
		}
	}
	return lost == tries, fmt.Sprintf("%s saves: %d succeeded, %d failed", capitalWord(ability), won, lost), nil
}

// gripInFight brings the hold of a ward on a creature into the fight: its condition, and
// what acts on the creature's turns. It reports whether the hold took.
func gripInFight(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, fight *combat.Encounter, m game.StoryMagic, caster uuid.UUID, one game.HeldOne, strike srd521.WardStrike, now int, dice srd521.Dice) (bool, error) {
	actor := encounterActor(fight, one.ID)
	if actor == nil {
		return false, ErrActionRefresh
	}
	foe, stood := !actor.Player && !actor.Ally, !actor.Prone
	a, rounds := wardAffliction(m, caster, one, strike, now)
	if strike.Condition != "" {
		instance := strike.Instance(m.Cast, one.Part, one.Until)
		if foe && m.Spell == srd521.GlyphSpell && strike.Condition == srd521.ConditionCharmed {
			// A creature that a glyph charms is charmed by its caster, not by the glyph.
			instance.Creator = caster.String()
		}
		if !slices.ContainsFunc(actor.Instances, func(i srd521.ConditionInstance) bool { return i.ID == instance.ID }) {
			if applied, err := holdInWard(ctx, tx, campaign, one.ID, fight, instance, dice); err != nil || !applied {
				return false, err
			}
		}
	}
	if foe && !one.Deep && m.Spell == srd521.GlyphSpell {
		if turns, err := wardTurns(fight, actor, a, strike, m.Ward.StoredChoice, m.Ward.StoredSlot, rounds, stood); err != nil || turns {
			return true, err
		}
	}
	if actor.Player && m.Spell == srd521.GlyphSpell && wardBoon(fight, a, strike.Source, m.Ward.StoredModifier, rounds) {
		return true, nil
	}
	if actor.Player || m.Spell != srd521.GlyphSpell {
		fight.StartAffliction(a, rounds)
		return true, nil
	}
	switch strike.Source {
	case srd521.BanishmentSpell:
		a.Exile = srd521.Extraplanar(game.ChannelCreatureType(fight, one.ID))
		fight.Banish(one.ID, a.CastID)
	case srd521.MazeSpell, srd521.ResilientSphereSpell:
		fight.Banish(one.ID, a.CastID)
	case srd521.LevitateSpell:
		if fight.Lift == nil {
			fight.TakeHold(combat.Lift{CastID: m.Cast, On: one.ID, Floats: true}, 20)
		}
	}
	fight.StartAffliction(a, rounds)
	if slices.Contains([]string{srd521.RayOfSicknessSpell, srd521.ColorSpraySpell}, strike.Source) {
		held := fight.WardOn(one.ID, srd521.WardInstanceID(m.Cast, one.Part))
		held.EndsRound, held.EndsTurn = fight.UntilTurnEndOf(caster)
	}
	return true, nil
}

// wardBoon starts a stored Haste or Heroism on the glyph's own caster by the record of the
// spell itself, with nobody concentrating on it. It reports a spell that has one.
func wardBoon(fight *combat.Encounter, a combat.Affliction, spell string, modifier, rounds int) bool {
	effect := combat.TurnEffect{ID: a.CastID, Spell: spell, CasterID: a.CasterID, TargetID: a.TargetID}
	switch spell {
	case srd521.HasteSpell:
		effect.Kind = combat.TurnEffectHaste
		fight.AddSelfSpell(effect, rounds)
		fight.Hasten(a.TargetID)
	case srd521.HeroismSpell:
		effect.Kind, effect.At, effect.Amount = combat.TurnEffectHeroism, combat.TurnStart, srd521.HeroismTempHP(modifier)
		fight.AddTurnEffect(effect, rounds)
	default:
		return false
	}
	return true
}

// wardTurns starts a hold that acts on the turns of a foe, or on the attacks against it, by
// the same record as the spell that its caster keeps up. It reports a strike that has one.
func wardTurns(fight *combat.Encounter, foe *combat.EncounterActor, a combat.Affliction, strike srd521.WardStrike, choice string, slot, rounds int, stood bool) (bool, error) {
	effect := combat.TurnEffect{ID: a.CastID, Spell: strike.Source, CasterID: a.CasterID, TargetID: a.TargetID, DC: a.DC, Ability: strike.Ability, At: combat.TurnEnd}
	switch strike.Source {
	case srd521.SlowSpell:
		effect.Kind, foe.SlowSpell = combat.TurnEffectSlow, !foe.FreeMovement
	case srd521.RayOfEnfeeblementSpell:
		effect.Kind = combat.TurnEffectEnfeebled
	case srd521.ConfusionSpell:
		effect.Kind, effect.At = combat.TurnEffectConfusion, combat.TurnBoth
	case srd521.PhantasmalKillerSpell:
		effect.Kind, effect.Dice, effect.Sides, effect.DamageType = combat.TurnEffectPhantasmal, strike.Damage[0].Count, strike.Damage[0].Sides, strike.Damage[0].Type
	case srd521.WeirdSpell:
		effect.Kind, effect.Dice, effect.Sides, effect.DamageType, effect.Choice = combat.TurnEffectWeird, srd521.WeirdRepeatDice, srd521.WeirdRepeatSides, "psychic", a.InstanceID
	case srd521.IrresistibleDanceSpell:
		effect = danceEffect(a.CastID, a.CasterID, a.TargetID, a.DC, a.InstanceID)
		effect.Concentration = false
	case srd521.HideousLaughterSpell:
		if effect.Kind, effect.Choice = combat.TurnEffectLaughter, a.InstanceID; stood {
			effect.Amount = 1
		}
	case srd521.CommandSpell:
		effect.Kind, effect.At, effect.Choice, effect.Ability, effect.DC, rounds = combat.TurnEffectCommand, combat.TurnStart, choice, "", 0, 1
	case srd521.BestowCurseSpell:
		effect.Ability, effect.At, effect.DC = "", "", 0
		_, span, err := bestowCurse(&effect, choice, slot, a.DC)
		if err != nil {
			return false, err
		}
		effect.Concentration, rounds = false, span
	case srd521.GuidingBoltSpell:
		round, turn := fight.UntilTurnEndOf(a.CasterID)
		fight.AddAdvantageRider(combat.TurnEffect{ID: a.CastID, Spell: strike.Source, CasterID: a.CasterID, TargetID: a.TargetID, Choice: srd521.GuidingBoltAdvantage, Amount: 1}, round, turn)
		return true, nil
	case srd521.FaerieFireSpell:
		fight.AddAdvantageRider(combat.TurnEffect{ID: a.CastID, Spell: strike.Source, CasterID: a.CasterID, TargetID: a.TargetID, Choice: srd521.FaerieFireAdvantage, Unmask: true, Sighted: true}, fight.Round+rounds, fight.Turn)
		return true, nil
	default:
		return false, nil
	}
	fight.AddTurnEffect(effect, rounds)
	return true, nil
}

// wardRepeat is the saving throw at the end of a creature's turn against a hold of a glyph
// that so many of them decide: enough successes end it, and enough failures make it what
// it stays. It reports false for a hold that one success ends.
func (r *emanationRun) wardRepeat(ctx context.Context, encounter *combat.Encounter, a combat.Affliction, saved bool) (string, bool, error) {
	h, _, _, err := game.ReadCasterMagic(ctx, r.tx, r.campaignID, a.CasterID)
	if err != nil {
		return "", false, err
	}
	i := slices.IndexFunc(h.Magic, func(m game.StoryMagic) bool { return a.OfCast(m.Cast.String()) })
	if i < 0 {
		return "", false, ErrActionRefresh
	}
	m := &h.Magic[i]
	held := encounter.WardOn(a.TargetID, srd521.WardInstanceID(m.Cast, strings.TrimPrefix(strings.TrimPrefix(a.CastID, m.Cast.String()), ":")))
	j := slices.IndexFunc(m.Held, func(one game.HeldOne) bool {
		return one.ID == a.TargetID && srd521.WardCastID(srd521.WardInstanceID(m.Cast, one.Part)) == a.CastID
	})
	if held == nil || j < 0 {
		return "", false, ErrActionRefresh
	}
	one := &m.Held[j]
	strike, ok := m.StrikeOf(*one)
	if ok && !saved && len(strike.Each) > 0 {
		parts := []srd521.DamagePart{}
		for _, d := range strike.Each {
			_, total, err := srd521.RollCohortDice(d.Count, d.Sides, r.dice)
			if err != nil {
				return "", false, err
			}
			parts = append(parts, srd521.DamagePart{Type: d.Type, Amount: total})
		}
		actor := encounterActor(encounter, a.TargetID)
		h, err := damageAreaTarget(ctx, r.tx, r.campaignID, a.TargetID, actor != nil && actor.Player, parts, "glyph-"+a.CastID+"-"+turnKey(encounter), encounter, r.dice)
		if err != nil {
			return "", false, err
		}
		still := ": it is still " + strike.Grip()
		if h.Killed || !encounter.WardGrips(a.TargetID, srd521.WardInstanceID(m.Cast, one.Part)) {
			still = ""
		}
		return fmt.Sprintf(" and takes %d %s damage%s%s", h.Taken, capitalWord(parts[0].Type), h.Note, still), true, nil
	}
	if !ok || strike.Then == nil {
		return "", false, nil
	}
	if saved {
		held.Successes++
	} else {
		held.Failures++
	}
	tally := ""
	if strike.Tries > 1 {
		tally = fmt.Sprintf(" (%d succeeded and %d failed so far)", held.Successes, held.Failures)
	}
	switch {
	case held.Successes >= strike.Tries:
		encounter.EndAffliction(a.TargetID, a.CastID)
		return tally + ": it is free", true, nil
	case held.Failures < strike.Tries:
		return tally + ": it is still " + strike.Grip(), true, nil
	}
	// What the failures make of it takes the place of the first hold.
	now, err := damageClock(ctx, r.tx, r.campaignID, encounter)
	if err != nil {
		return "", false, err
	}
	then := *strike.Then
	one.Deep, one.Until = true, m.HoldsUntil(then, now)
	encounter.EndAffliction(a.TargetID, a.CastID)
	took, err := gripInFight(ctx, r.tx, r.campaignID, encounter, *m, a.CasterID, *one, then, now, r.dice)
	if err != nil {
		return "", false, err
	}
	if !took {
		return tally + ": it is immune to what follows, and free", true, nil
	}
	return tally + ": it is " + then.Grip() + " now", true, game.SaveHeldMagic(ctx, r.tx, r.campaignID, h)
}

// castHeld casts the spell that a glyph or a Contingency of the character holds on that
// character. The receipt is nil for one that can't take effect, and held.Blocked says why.
func castHeld(ctx context.Context, tx pgx.Tx, campaignID, actor uuid.UUID, m game.StoryMagic, encounter *combat.Encounter, dice srd521.Dice) (*srd521.CohortCastReceipt, *game.HeldCast, error) {
	campaign, pc, err := game.ReadActionSnapshot(ctx, tx, campaignID, actor, uuid.Nil, true)
	if err != nil {
		return nil, nil, fmt.Errorf("read the caster: %w", err)
	}
	held, err := game.PrepareHeld(ctx, tx, campaign, pc, m, true)
	switch {
	case err != nil:
		return nil, nil, err
	case held.Fades:
		return &srd521.CohortCastReceipt{Results: []srd521.CohortResult{{Target: held.Name, Outcome: "ends at once, because you can't concentrate while Incapacitated"}}}, held, nil
	case held.Blocked != "":
		return nil, held, nil
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil, nil, err
	}
	targets, ok := held.Action.Cohort.Select(pc.ID, nil)
	if !ok {
		return nil, nil, ErrActionRefresh
	}
	request := PreparedAction{ActionID: uuid.New(), Intent: held.Action.Preview.Intent, TargetID: pc.ID}
	r, err := confirmSpellCohort(ctx, tx, campaignID, pc, held.Action, sheet, targets, encounter, request, dice)
	return r, held, err
}
