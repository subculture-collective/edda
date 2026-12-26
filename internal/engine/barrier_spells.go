package engine

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The barriers that stop some creatures or some spells are in their caster's record.
// While a fight lasts, the encounter says who is inside, and syncBarriers keeps both
// true.

// syncBarriers puts the caster's barriers around the creatures of the fight, ends one
// that the caster broke, and records who is inside now.
func (r *emanationRun) syncBarriers(ctx context.Context, encounter *combat.Encounter, caster *areaCaster, now int) error {
	live := game.StoryMagicOn(caster.Stats, caster.Location, now)
	barriers := append(game.Barriers(live, caster.Location), game.Hounds(live, caster.Location)...)
	if len(barriers) == 0 && len(encounter.Barriers) == 0 {
		return nil
	}
	grounds, err := r.grounds(ctx, encounter, caster, live)
	if err != nil {
		return err
	}
	barriers = append(barriers, grounds...)
	of := func(cast uuid.UUID) *game.StoryMagic {
		return &live[slices.IndexFunc(live, func(m game.StoryMagic) bool { return m.Cast == cast })]
	}
	for i := range barriers {
		m := of(barriers[i].CastID)
		if m.Barrier == nil {
			continue
		}
		for _, a := range encounter.Actors {
			kind, err := game.MagicCreatureType(ctx, r.tx, r.campaignID, a.ID, game.ChannelCreatureType(encounter, a.ID))
			if err != nil {
				return err
			}
			if a.ID != caster.ID && srd521.BarrierStops(m.Spell, m.Barrier.Kinds, kind) {
				barriers[i].Stops = append(barriers[i].Stops, a.ID)
			}
		}
	}
	encounter.SetBarriers(barriers)
	r.areaNotes = append(r.areaNotes, encounter.TakeWinks()...)
	for _, b := range slices.Clone(encounter.Barriers) {
		m := of(b.CastID)
		if m.Barrier == nil {
			continue
		}
		if b.Broken {
			over := game.OngoingSpell{Caster: caster.ID, Cast: b.CastID.String(), Spell: b.Spell}
			if _, err := game.DispelStoryMagic(ctx, r.tx, r.campaignID, over, uuid.Nil, now); err != nil {
				return err
			}
			encounter.Barriers = slices.DeleteFunc(slices.Clone(encounter.Barriers), func(x combat.Barrier) bool { return x.CastID == b.CastID })
			r.areaNotes = append(r.areaNotes, fmt.Sprintf("The %s is pressed against a creature that it stops, and the spell ends.", b.Label))
			continue
		}
		changed := false
		for _, a := range encounter.Actors {
			if slices.Contains(b.Inside, a.ID) != m.Barrier.Has(a.ID) {
				m.Pass(game.WallOne{ID: a.ID, Name: a.Name, Character: a.Player, Caster: a.ID == caster.ID})
				changed = true
			}
		}
		if changed {
			if err := game.SaveBarrier(ctx, r.tx, r.campaignID, caster.ID, *m); err != nil {
				return err
			}
		}
	}
	return nil
}

// mindWard names the spell that keeps creature source from charming or frightening a
// character in the fight, or is "": a Magic Circle, a Hallow, or Protection from Evil and
// Good.
func mindWard(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, source, target uuid.UUID, condition string) (string, error) {
	if encounter.CircleAgainst(source, target) {
		return "Magic Circle", nil
	}
	if encounter.HallowAgainst(source, target) {
		return "Hallow", nil
	}
	kind, err := game.MagicCreatureType(ctx, tx, campaign, source, game.ChannelCreatureType(encounter, source))
	if err != nil || !srd521.ProtectionBlocksCondition(kind, condition) {
		return "", err
	}
	now, err := damageClock(ctx, tx, campaign, encounter)
	if err != nil {
		return "", err
	}
	effects, err := game.ReadCohortEffects(ctx, tx, campaign, target, srd521.ProtectionFromEvilAndGoodSpell, now)
	if err != nil || len(effects) == 0 {
		return "", err
	}
	return "Protection from Evil and Good", nil
}

// globed has the active foe waste its Hold Person on a Globe of Invulnerability that
// the player is inside of.
func (r *emanationRun) globed(encounter *combat.Encounter) {
	foe, spell := encounter.Active(), srd521.HoldPersonSpell
	contract, _ := srd521.CohortSpellByID(spell)
	if !encounter.FoeHoldPersonNow() || !encounter.Globed(foe.ID, playerActor(encounter).ID, contract.Level) {
		return
	}
	encounter.Budget.Action = false
	foe.SpentUses = append(foe.SpentUses, srd521.FoeHoldPerson)
	r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s casts %s at you, and the Globe of Invulnerability stops it.", foe.Name, contract.Label))
}

// passCircle takes creatures to the other side of the Magic Circle m outside a fight.
// One that the circle stops gets there only by magic, after a saving throw.
func (w *wardSpring) passCircle(m *game.StoryMagic, creatures []game.WardCreature, teleports bool) ([]string, error) {
	out := []string{}
	for _, c := range creatures {
		one := wardCreature{ID: c.ID, Name: c.Name, Character: c.Block == nil, Block: c.Block}
		kind, err := game.MagicCreatureType(w.ctx, w.tx, w.campaign, c.ID, w.kind(one))
		if err != nil {
			return nil, err
		}
		inside := m.Barrier.Has(c.ID)
		said := "goes into the circle"
		if inside {
			said = "leaves the circle"
		}
		if m.Stops(kind, inside) {
			if !teleports {
				out = append(out, fmt.Sprintf("%s can't pass: the Magic Circle stops it.", c.Name))
				continue
			}
			w.strike = srd521.WardStrike{Ability: "charisma"}
			saved, outcome, err := w.saves(one)
			if err != nil {
				return nil, err
			}
			if !saved {
				out = append(out, c.Name+" "+outcome+": the Magic Circle stops it.")
				continue
			}
			said = outcome + " and " + said
		}
		m.Pass(game.WallOne{ID: c.ID, Name: c.Name, Character: c.Block == nil, Caster: c.ID == w.caster})
		out = append(out, c.Name+" "+said+".")
	}
	return out, nil
}
