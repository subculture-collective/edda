package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// zoneTurn is 6 seconds outside a fight of a lasting area (srd521.ZoneTurns).
type zoneTurn struct {
	*storm
	slot int
	// now is the campaign second at which the turn ends.
	now int
	// held are whom the area holds since before the turn.
	held []game.HeldOne
	// walks says who travels over the thorns of a Spike Growth.
	walks *game.StormRuling
}

// confirmZoneTurn has the area meet whoever the storyteller says is there. The caster comes
// last, since its own damage can end the spell.
func confirmZoneTurn(ctx context.Context, z *zoneTurn, area *game.CohortArea, r *srd521.CohortCastReceipt) error {
	if z.walks = area.Ruling.Storm; z.walks == nil {
		return ErrActionRefresh
	}
	rule, _ := srd521.ZoneRuleFor(z.spell.ID)
	lasts := area.Ruling.Anchor != srd521.WebUnanchored
	if !lasts {
		if err := z.ends(ctx); err != nil {
			return err
		}
		z.tell(uuid.Nil, z.spell.Label, "nothing holds the webs: they collapse, and the spell ends")
	} else {
		if err := z.loosens(ctx, area.Ruling.Creatures); err != nil {
			return err
		}
		told := "6 seconds pass"
		if rule.Drifts {
			told = fmt.Sprintf("it rolls %d feet farther away from you", srd521.DriftFeet)
		}
		if len(area.Creatures) == 0 {
			told += ", and nobody is in it"
		} else if z.spell.ID == srd521.SpikeGrowthSpell && len(z.walks.Walks) == 0 {
			told += ", and nobody moves over the thorns"
		}
		z.tell(uuid.Nil, z.spell.Label, told)
		for _, last := range []bool{false, true} {
			for _, t := range area.Creatures {
				if (t.ID == z.caster) != last {
					continue
				}
				if err := z.meets(ctx, t.ID); err != nil {
					return err
				}
			}
		}
		var err error
		if lasts, err = concentrates(ctx, z.tx, z.campaign, z.caster, z.cast); err != nil {
			return err
		}
	}
	if !lasts {
		r.After = nil
	}
	r.Results = append(r.Results, z.results...)
	return nil
}

// loosens frees whoever got out of the area's hold by the end of this turn, and whoever is
// no longer in the webs. The others stay held.
func (z *zoneTurn) loosens(ctx context.Context, inside []uuid.UUID) error {
	if !srd521.HoldsInZone(z.spell.ID) {
		return nil
	}
	h, _, _, err := game.ReadCasterMagic(ctx, z.tx, z.campaign, z.caster)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(h.Magic, func(m game.StoryMagic) bool { return m.Spell == z.spell.ID && m.Cast.String() == z.cast })
	if i < 0 {
		return nil
	}
	m, free := &h.Magic[i], []game.HeldOne{}
	for _, one := range m.Held {
		switch {
		case m.Freed(one, z.now):
			z.tell(one.ID, one.Name, "breaks free of the "+srd521.ZoneHoldName(m.Spell)+" with a Strength (Athletics) check")
		case m.Spell == srd521.WebSpell && !slices.Contains(inside, one.ID):
			z.tell(one.ID, one.Name, "is no longer in the webs and is no longer Restrained by them")
		default:
			z.held = append(z.held, one)
			continue
		}
		free = append(free, one)
	}
	if len(free) == 0 {
		return nil
	}
	if err := game.EndHolds(ctx, z.tx, z.campaign, *m, free); err != nil {
		return err
	}
	if m.Held = z.held; len(m.Held) == 0 {
		h.Magic = slices.Delete(h.Magic, i, i+1)
	}
	return game.SaveHeldMagic(ctx, z.tx, z.campaign, h)
}

// webWalks reports a character in a Cloak of Arachnida, whom the webs of a Web can't catch.
func webWalks(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, character bool, spell string) (bool, error) {
	if !character || spell != srd521.WebSpell {
		return false, nil
	}
	item, _, err := wornImmunity(ctx, tx, campaign, id, srd521.WebSource)
	return item != "", err
}

// meets has the area do to one creature what it does on each turn.
func (z *zoneTurn) meets(ctx context.Context, id uuid.UUID) error {
	rule, _ := srd521.ZoneRuleFor(z.spell.ID)
	area, _ := srd521.AreaSpellByID(z.spell.ID)
	stuck := slices.ContainsFunc(z.held, func(one game.HeldOne) bool { return one.ID == id })
	// The webs already hold it.
	if stuck && z.spell.ID == srd521.WebSpell {
		return nil
	}
	v, err := z.victim(ctx, id)
	if err != nil || v == nil {
		return err
	}
	if free, err := webWalks(ctx, z.tx, z.campaign, id, v.player, z.spell.ID); err != nil || free {
		return err
	}
	if z.spell.ID == srd521.SpikeGrowthSpell {
		return z.pricks(ctx, v)
	}
	saved, says := false, ""
	if !rule.Sure {
		saver, err := saverFor(ctx, z.tx, z.campaign, z.caster, z.location, id, area.Ability, "none", z.dc, z.encounter)
		if err != nil {
			return err
		}
		if z.spell.ID == srd521.StinkingCloudSpell {
			saver.against(srd521.ConditionPoisoned)
		}
		if saved, err = saver.Save.Resolve(z.dice); err != nil {
			return err
		}
		says = saveWord(saved, area.Ability) + saver.from()
	}
	killed, hurt := false, ""
	if d := srd521.ZoneDamage(z.spell, z.slot); d.Count > 0 && (!saved || area.HalfOnSave) {
		rolls, err := srd521.RollAreaDamage(z.spell, 0, z.slot, z.dice)
		if err != nil {
			return err
		}
		h, err := damageAreaTarget(ctx, z.tx, z.campaign, id, v.player, []srd521.DamagePart{{Type: d.Type, Amount: area.SaveDamage(rolls[0].Total, saved)}}, fmt.Sprintf("zone-%s-%d-%s", z.cast, z.turn, id), z.encounter, z.dice)
		if err != nil {
			return err
		}
		killed, hurt = h.Killed, fmt.Sprintf("takes %d %s damage", h.Taken, capitalWord(d.Type))
		if v.player && h.Note != "" && !strings.HasPrefix(h.Note, " (") {
			hurt += "."
		}
		hurt += h.Note
	} else if d.Count > 0 {
		hurt = "takes no damage"
	}
	after := ""
	if !saved && !killed && !stuck {
		if after, err = z.fails(ctx, v); err != nil {
			return err
		}
	}
	if saved && hurt == "" {
		after = "nothing happens to it"
	}
	z.tell(id, v.name, strings.Join(slices.DeleteFunc([]string{says, hurt, after}, func(s string) bool { return s == "" }), "; "))
	return nil
}

// pricks has a creature travel over the thorns of a Spike Growth, unless it searches the
// ground first and notices them.
func (z *zoneTurn) pricks(ctx context.Context, v *quakeVictim) error {
	if z.walks == nil || !slices.Contains(z.walks.Walks, v.id) {
		return nil
	}
	says := ""
	if slices.Contains(z.walks.Searches, v.id) {
		check, known, err := game.NoticeCheck(ctx, z.tx, z.campaign, v.id)
		if err != nil {
			return err
		}
		if !known {
			return ErrActionRefresh
		}
		notices, err := (srd521.AreaSave{DC: z.dc, Modifier: check.Modifier, Advantage: check.Advantage}).Resolve(z.dice)
		if err != nil {
			return err
		}
		if notices {
			z.tell(v.id, v.name, "searches the ground, notices the thorns and stays off them")
			return nil
		}
		says = "searches the ground and notices nothing; "
	}
	d := srd521.ThornDamage(z.walks.Feet)
	_, total, _, err := srd521.RollSpellDamage(d.Count, d.Sides, d.Type, z.dice)
	if err != nil {
		return err
	}
	return z.hurts(ctx, v, says+fmt.Sprintf("travels %d feet over the thorns and ", z.walks.Feet), d.Type, total)
}

// fails gives a creature what the area does to one that failed its save besides the
// damage. It returns the words for that, or "".
func (z *zoneTurn) fails(ctx context.Context, v *quakeVictim) (string, error) {
	switch z.spell.ID {
	case srd521.WebSpell, srd521.BlackTentaclesSpell:
		// Its caster may have lost its Concentration to the damage.
		lasts, err := concentrates(ctx, z.tx, z.campaign, z.caster, z.cast)
		if err != nil || !lasts {
			return "", err
		}
		return z.traps(ctx, v)
	case srd521.StinkingCloudSpell:
		if !v.player {
			if immune, err := game.ConditionImmune(ctx, z.tx, z.campaign, v.id, srd521.ConditionPoisoned); err != nil || immune {
				return "it is immune to the Poisoned condition", err
			}
		}
	case srd521.SleetStormSpell:
		falls, err := z.fells(ctx, v.id, v.player)
		if err != nil {
			return "", err
		}
		broken, err := z.distracts(ctx, v.id, v.player, srd521.ConcentrationSleetStorm)
		return "it " + falls + broken, err
	case srd521.MoonbeamSpell:
		if was, err := trueForm(ctx, z.tx, z.campaign, v.id, z.encounter); err != nil || was {
			return strings.TrimPrefix(srd521.MoonbeamTrueForm, "; "), err
		}
	}
	if harm := game.ZoneFails(z.spell.ID); harm != "" {
		return "it " + harm, nil
	}
	return "", nil
}

// traps has the area take hold of a creature until it gets free.
func (z *zoneTurn) traps(ctx context.Context, v *quakeVictim) (string, error) {
	cast, err := uuid.Parse(z.cast)
	if err != nil {
		return "", ErrActionRefresh
	}
	h, _, _, err := game.ReadCasterMagic(ctx, z.tx, z.campaign, z.caster)
	if err != nil {
		return "", err
	}
	if h.Concentration == nil {
		return "", ErrActionRefresh
	}
	g := &grip{caster: z.caster, StoryMagic: game.StoryMagic{Cast: cast, Spell: z.spell.ID, Slot: z.slot, At: h.Concentration.StartedAt, DC: z.dc}}
	took, err := g.snares(ctx, z.tx, z.campaign, z.location, game.HeldOne{ID: v.id, Name: v.name, Character: v.player}, z.now, h.Concentration.ExpiresAt, z.dice)
	if err != nil {
		return "", err
	}
	if !took {
		return "it can't be Restrained", nil
	}
	return "it has the Restrained condition and tries to break free about every 6 seconds of game time", nil
}
