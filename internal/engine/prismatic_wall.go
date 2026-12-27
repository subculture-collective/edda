package engine

import (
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

// What the light of a Prismatic Wall does to a creature: the layers it goes through and
// the glare near it. The indigo and violet layers work like the rays of Prismatic Spray.

// layers has every layer that is left work on a creature that goes through the wall, in
// order, and says what comes of it.
func (w *wardSpring) layers(c wardCreature) (string, error) {
	said := []string{}
	stone, gone := false, false
	for _, layer := range srd521.PrismaticLeft(w.ward.Wall.Gone) {
		w.strike, w.note = layer.Strike(), ""
		if err := w.roll(); err != nil {
			return "", err
		}
		saved, outcome, err := w.saves(c)
		if err != nil {
			return "", err
		}
		down := false
		switch {
		case layer.Condition == "":
			var takes string
			if takes, down, err = w.hurt(c, w.last, saved); err != nil {
				return "", err
			}
			outcome += takes
		case saved:
			outcome += ": it isn't affected"
		case w.immune(c, layer.Condition):
			outcome += ", but it is immune to the " + capitalWord(layer.Condition) + " condition"
		case w.fight(c) != nil:
			does, err := w.dyed(c, layer.Condition)
			if err != nil {
				return "", err
			}
			outcome += ": it " + does
		default:
			outcome += ": it is " + capitalWord(layer.Condition)
			stone, gone = stone || layer.Condition == srd521.ConditionRestrained, gone || layer.Condition == srd521.ConditionBlinded
		}
		if note := strings.TrimSpace(w.note); note != "" {
			outcome += ". " + strings.TrimSuffix(note, ".")
		}
		said = append(said, capitalWord(layer.Color)+": it "+outcome+".")
		if down {
			break
		}
	}
	if gone {
		does, err := w.banished(c)
		if err != nil {
			return "", err
		}
		said = append(said, does)
	}
	if stone {
		does, err := w.petrified(c)
		if err != nil {
			return "", err
		}
		said = append(said, does)
	}
	return strings.Join(said, " "), nil
}

// immune reports a creature outside a fight whose stat block a condition can't affect.
func (w *wardSpring) immune(c wardCreature, condition string) bool {
	return w.fight(c) == nil && c.Block != nil && slices.ContainsFunc(c.Block.ConditionImmunities, func(id string) bool { return strings.EqualFold(id, condition) })
}

// rays is the spell whose colors do it: Prismatic Wall, or the Prismatic Spray in a glyph.
func (w *wardSpring) rays() string {
	if w.ward.Spell == srd521.GlyphSpell {
		return srd521.PrismaticSpraySpell
	}
	return srd521.PrismaticWallSpell
}

// dyed gives a creature in the fight the condition of the indigo or the violet layer.
func (w *wardSpring) dyed(c wardCreature, condition string) (string, error) {
	fight, ray := w.fight(c), uuid.New().String()
	if condition == srd521.ConditionBlinded {
		return startViolet(w.ctx, w.tx, w.campaign, fight, combat.VioletRay{Instance: violetInstance(w.rays(), ray), Caster: w.caster, Target: c.ID, DC: w.ward.DC, Origin: w.location}, c.Character, w.dice)
	}
	does, err := startIndigo(w.ctx, w.tx, w.campaign, fight, w.rays(), prismaticIndigoPending{RayID: ray, CasterID: w.caster, DC: w.ward.DC}, c.ID, w.dice)
	if err == nil && fight.Active().ID == c.ID {
		fight.StopIfPinned()
	}
	return does, err
}

// banished rolls the Wisdom saving throw of a creature that the violet layer blinded
// outside a fight. One that fails is on another plane.
func (w *wardSpring) banished(c wardCreature) (string, error) {
	w.strike = srd521.WardStrike{Ability: "wisdom"}
	saved, outcome, err := w.saves(c)
	if err != nil {
		return "", err
	}
	outcome = "A few seconds later it " + outcome + " and can see again"
	switch {
	case saved:
		return outcome + ".", nil
	case c.Character:
		return outcome + ", but it is on another plane of existence. Say which one.", nil
	}
	return outcome + ", but it is on another plane of existence, which you choose.", exile(w.ctx, w.tx, w.campaign, c.ID, nil)
}

// petrified rolls the Constitution saving throws that a creature restrained by the
// indigo layer makes outside a fight, at the end of each of its turns.
func (w *wardSpring) petrified(c wardCreature) (string, error) {
	spell := w.rays()
	won, lost, ends := 0, 0, ""
	for ends != srd521.StoneEnds && ends != srd521.StonePetrifies {
		w.strike = srd521.WardStrike{Ability: "constitution", Condition: srd521.ConditionPetrified}
		saved, _, err := w.saves(c)
		if err != nil {
			return "", err
		}
		won, lost, ends = srd521.FleshToStoneTally(won, lost, saved)
	}
	tally := fmt.Sprintf(" (Constitution saves: %d succeeded, %d failed)", won, lost)
	if ends == srd521.StoneEnds || w.immune(c, srd521.ConditionPetrified) {
		return "Within half a minute it is no longer Restrained" + tally + ".", nil
	}
	instance := prismaticIndigoInstance(spell, uuid.New().String(), srd521.ConditionPetrified)
	if c.Character {
		applied, err := ApplyConditionInstance(w.ctx, w.tx, w.campaign, c.ID, nil, instance, w.dice)
		if err != nil {
			return "", err
		}
		if !applied.Applied {
			return "Within half a minute it is no longer Restrained" + tally + ".", nil
		}
	} else if err := persistPrismaticPetrified(w.ctx, w.tx, w.campaign, c.ID, instance); err != nil {
		return "", err
	}
	return "Within half a minute it turns to stone" + tally + ". It is Petrified until an effect such as Greater Restoration ends it.", nil
}

// glares has the light of the wall blind a creature that sees it from near, unless its
// saving throw succeeds.
func (w *wardSpring) glares(c wardCreature) (string, error) {
	w.strike = srd521.PrismaticGlare()
	saved, outcome, err := w.saves(c)
	if err != nil {
		return "", err
	}
	blinded, until := "", w.now+srd521.PrismaticBlinds
	ray := prismaticIndigoPending{RayID: uuid.New().String(), CasterID: w.caster, DC: w.ward.DC, Until: until}
	switch {
	case saved:
		return outcome + ": the light doesn't blind it", nil
	case w.fight(c) != nil:
		blinded, err = startGlare(w.ctx, w.tx, w.campaign, w.fight(c), ray, c.ID, w.now, w.dice)
	case c.Character:
		instance := glareInstance(ray.RayID)
		instance.Until = until
		blinded, err = blinds(w.ctx, w.tx, w.campaign, c.ID, nil, instance, w.dice)
	case w.immune(c, srd521.ConditionBlinded):
		blinded = blindImmune
	default:
		blinded = blindForNow
		err = storePrismaticIndigo(w.ctx, w.tx, w.campaign, c.ID, ray)
	}
	return outcome + blinded, err
}

const (
	blindForNow = ": it is Blinded for 1 minute"
	blindImmune = ", but it is immune to the Blinded condition"
)

func glareInstance(rayID string) srd521.ConditionInstance {
	return srd521.ConditionInstance{ID: srd521.PrismaticWallSpell + ":glare:" + rayID, Condition: srd521.ConditionBlinded, Source: srd521.SourceID(srd521.PrismaticWallSpell)}
}

// blinds gives a creature the condition of the glare and says whether it took hold.
func blinds(ctx context.Context, tx pgx.Tx, campaign, creature uuid.UUID, encounter *combat.Encounter, instance srd521.ConditionInstance, dice srd521.Dice) (string, error) {
	applied, err := ApplyConditionInstance(ctx, tx, campaign, creature, encounter, instance, dice)
	if err != nil || !applied.Applied {
		return blindImmune, err
	}
	return blindForNow, nil
}

// startGlare blinds a creature in the fight for what is left of the minute.
func startGlare(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, ray prismaticIndigoPending, creature uuid.UUID, now int, dice srd521.Dice) (string, error) {
	rounds := (ray.Until - now + 5) / 6
	if rounds < 1 {
		return "", nil
	}
	instance := glareInstance(ray.RayID)
	said, err := blinds(ctx, tx, campaign, creature, encounter, instance, dice)
	if err != nil || said != blindForNow {
		return said, err
	}
	encounter.StartAffliction(combat.Affliction{CastID: ray.RayID, Spell: srd521.PrismaticWallSpell, CasterID: ray.CasterID, TargetID: creature, InstanceID: instance.ID, Source: instance.Source, DC: ray.DC}, rounds)
	return said, nil
}

// seesGlare reports a creature of the fight that can see the light near it.
func seesGlare(actor *combat.EncounterActor) bool {
	return actor != nil && !actor.Player && actor.HP > 0 && !actor.IsUnconscious() && !actor.Has(srd521.ConditionBlinded)
}

// glareTurn has a Prismatic Wall blind the active creature that starts its turn near it.
func (r *emanationRun) glareTurn(ctx context.Context, encounter *combat.Encounter) error {
	wall, actor := encounter.Glaring(encounter.Active().ID), encounter.Active()
	if wall == nil || !seesGlare(actor) {
		return nil
	}
	w, err := r.wallSpring(ctx, encounter, wall.CastID)
	if err != nil || w == nil {
		return err
	}
	return r.glare(w, wardCreature{ID: actor.ID, Name: actor.Name})
}

// glare has the wall of w blind a creature of the fight near it.
func (r *emanationRun) glare(w *wardSpring, c wardCreature) error {
	outcome, err := w.glares(c)
	if err != nil {
		return err
	}
	r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s is near the Prismatic Wall and %s.", c.Name, outcome))
	return nil
}

// wallSpring is a wall of the player that stands now, ready to harm creatures of the
// fight, or nil when it is gone.
func (r *emanationRun) wallSpring(ctx context.Context, encounter *combat.Encounter, cast uuid.UUID) (*wardSpring, error) {
	return r.spellSpring(ctx, encounter, func(m game.StoryMagic) bool { return m.Cast == cast && m.Wall != nil })
}

// spellSpring is the first live story spell of the player that is reports, ready to
// harm creatures of the fight, or nil when there is none.
func (r *emanationRun) spellSpring(ctx context.Context, encounter *combat.Encounter, is func(game.StoryMagic) bool) (*wardSpring, error) {
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return nil, err
	}
	now, err := r.now(ctx, encounter)
	if err != nil {
		return nil, err
	}
	live := game.StoryMagicOn(caster.Stats, caster.Location, now)
	i := slices.IndexFunc(live, is)
	if i < 0 {
		return nil, nil
	}
	return &wardSpring{ctx: ctx, tx: r.tx, campaign: r.campaignID, caster: caster.ID, location: live[i].Location, ward: live[i], encounter: encounter, now: now, dice: r.dice}, nil
}

// strikeLayer has damage or another means work on the next layer of a Prismatic Wall and
// says what comes of it. It reports a wall that has no layer left.
func strikeLayer(m *game.StoryMagic, damage int, kind, means string) (string, bool) {
	layer, does, breaks := m.StrikeLayer(damage, kind, means)
	name := "The " + layer.Color + " layer of the Prismatic Wall"
	if !does {
		return name + " is the next one, and only this destroys it: " + layer.Needs() + ". Nothing happens to the wall.", false
	}
	if !breaks {
		return fmt.Sprintf("%s takes %d %s damage. %d more destroys it.", name, damage, capitalWord(layer.Breaks), m.Wall.HP), false
	}
	left := srd521.PrismaticLeft(m.Wall.Gone)
	if len(left) == 0 {
		return name + ", the last one, is destroyed. The wall is gone.", true
	}
	return fmt.Sprintf("%s is destroyed. Next is the %s one, and only this destroys it: %s.", name, left[0].Color, left[0].Needs()), false
}
