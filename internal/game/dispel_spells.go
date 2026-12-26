package game

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// MagicEffect is the Kind of a lasting spell that Dispel Magic can target where
// it works.
const MagicEffect = "magic-effect"

// OngoingSpell is one spell that Dispel Magic can end and that no DispelLink
// covers: a lasting spell that works here, or a spell that has hold of a
// creature. It is fingerprinted, never shown.
type OngoingSpell struct {
	Caster uuid.UUID
	Cast   string
	Spell  string
	Level  int
	// Fight says the encounter keeps it.
	Fight bool
	// Shape says that it gives the target another shape, and Service that it makes the
	// target serve its caster. A fight changes nothing about either.
	Shape, Service bool
	// Refuses is why this slot can't end it, or "".
	Refuses string
}

// undispelled are the lasting spells Dispel Magic can't reach here: those whose
// caster or chest is on another plane, the ones that have happened already, and the ones
// that give a creature another shape, which it targets on the creature. Nothing it does
// touches an Antimagic Field. A wall says so itself.
var undispelled = []string{srd521.EtherealnessSpell, srd521.BlinkSpell, srd521.SecretChestSpell, srd521.AwakenSpell, srd521.CloneSpell, srd521.ShapechangeSpell, srd521.AnimalShapesSpell, srd521.TruePolymorphSpell, srd521.WindWalkSpell, srd521.PowerWordStunSpell, srd521.IceStormSpell, srd521.AntimagicFieldSpell}

// ongoingLevel is the level a spell was cast at: the slot, or its own level when
// nothing recorded one.
func ongoingLevel(spell string, slot int) int {
	printed, _ := srd521.CohortSpellByID(spell)
	return cmp.Or(slot, printed.Level)
}

// magicCaster is a character of the campaign with the spells it has cast.
type magicCaster struct {
	id       uuid.UUID
	name     string
	stats    json.RawMessage
	location *uuid.UUID
}

// magicCasters reads the campaign's characters, and locks them when lock says so.
func magicCasters(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, lock bool) ([]magicCaster, error) {
	query := `SELECT id,name,stats,current_location_id FROM player_characters WHERE campaign_id=$1 ORDER BY id`
	if lock {
		query += ` FOR UPDATE`
	}
	rows, err := database.Query(ctx, query, campaign)
	if err != nil {
		return nil, fmt.Errorf("read the lasting spells: %w", err)
	}
	defer rows.Close()
	casters := []magicCaster{}
	for rows.Next() {
		var c magicCaster
		if err := rows.Scan(&c.id, &c.name, &c.stats, &c.location); err != nil {
			return nil, err
		}
		casters = append(casters, c)
	}
	return casters, rows.Err()
}

// prepareOngoing finds the spells that Dispel Magic can end on the plan's
// targets, and outside a fight adds the lasting spells that work here.
func prepareOngoing(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, slot, now int, lock bool) error {
	plan.Ongoing = map[uuid.UUID][]OngoingSpell{}
	shapes, err := ReadShifted(ctx, database, campaign.ID)
	if err != nil {
		return err
	}
	for _, s := range shapes {
		if caster, err := uuid.Parse(s.Shape.Caster); err == nil && s.Shape.Spell != "" {
			plan.Ongoing[s.ID] = append(plan.Ongoing[s.ID], OngoingSpell{Caster: caster, Cast: s.Shape.Cast, Spell: s.Shape.Spell, Level: ongoingLevel(s.Shape.Spell, s.Shape.Level), Shape: true})
		}
	}
	casters, err := magicCasters(ctx, database, campaign.ID, lock)
	if err != nil {
		return err
	}
	walkers, err := windWalkers(ctx, database, campaign.ID, now)
	if err != nil {
		return err
	}
	for _, w := range walkers {
		if caster, err := uuid.Parse(w.Walk.Caster); err == nil {
			plan.Ongoing[w.ID] = append(plan.Ongoing[w.ID], OngoingSpell{Caster: caster, Cast: w.Walk.Cast, Spell: srd521.WindWalkSpell, Level: ongoingLevel(srd521.WindWalkSpell, w.Walk.Slot), Shape: true})
		}
	}
	for _, c := range casters {
		for _, m := range StoryMagicOn(c.stats, c.location, now) {
			// Nothing is left of Planar Ally's magic to dispel.
			if m.Servant != nil && m.Spell != srd521.PlanarAllySpell {
				plan.Ongoing[m.Servant.ID] = append(plan.Ongoing[m.Servant.ID], OngoingSpell{Caster: c.id, Cast: m.Cast.String(), Spell: m.Spell, Level: ongoingLevel(m.Spell, m.Slot), Service: true})
			}
		}
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return err
	}
	if encounter != nil && encounter.Status == "active" {
		for _, a := range encounter.Afflictions {
			if spell, ok := srd521.CohortSpellByID(a.Spell); !ok || spell.Level == 0 || a.Persistent || srd521.IsAfterEffect(a.Spell) || a.Source == srd521.IceSource || a.Spell == srd521.PrismaticSpraySpell || a.Spell == srd521.PrismaticWallSpell || a.Spell == srd521.PowerWordStunSpell || a.Spell == srd521.DivineWordSpell {
				continue
			}
			cast, _, _ := strings.Cut(a.CastID, ":")
			on := plan.Ongoing[a.TargetID]
			if !slices.ContainsFunc(on, func(o OngoingSpell) bool { return o.Cast == cast }) {
				plan.Ongoing[a.TargetID] = append(on, OngoingSpell{Caster: a.CasterID, Cast: cast, Spell: a.Spell, Level: ongoingLevel(a.Spell, a.Slot), Fight: true})
			}
		}
		return nil
	}
	if pc.CurrentLocationID == nil {
		return nil
	}
	for _, c := range casters {
		with := c.location != nil && *c.location == *pc.CurrentLocationID
		for _, m := range StoryMagicOn(c.stats, c.location, now) {
			one := OngoingSpell{Caster: c.id, Cast: m.Cast.String(), Spell: m.Spell, Level: ongoingLevel(m.Spell, m.Slot)}
			name := m.label(now)
			switch {
			case slices.Contains(undispelled, m.Spell) || srd521.IsAfterEffect(m.Spell) || srd521.HoldsInZone(m.Spell) || m.Servant != nil || m.Wall != nil && m.lastingWall():
				continue
			case m.Spell == srd521.ImprisonmentSpell:
				// Only the prison or the statuette will do.
				reach, err := prisonReach(ctx, database, campaign.ID, pc, c.id, with, m, lock)
				if err != nil {
					return err
				}
				if reach == "" {
					continue
				}
				name += " (" + reach + ")"
				if slot < 9 {
					one.Refuses = "Only Dispel Magic cast with a level 9 slot ends Imprisonment."
				}
			case m.Ward != nil:
				if c.id != pc.ID {
					name = c.name + "’s " + name
				}
				plan.dispelWard(m, one, name, m.Location == *pc.CurrentLocationID && m.Spell != srd521.ContingencySpell || with && m.Spell == srd521.ContingencySpell, now)
				continue
			case len(m.Held) > 0:
				for _, held := range m.Held {
					plan.Ongoing[held.ID] = append(plan.Ongoing[held.ID], one)
				}
				continue
			case m.Location != *pc.CurrentLocationID && (!with || !slices.Contains(storyFollows, m.Spell)):
				continue
			}
			if c.id != pc.ID {
				name = c.name + "’s " + name
			}
			plan.Targets = append(plan.Targets, CohortTarget{ID: m.Cast, Kind: MagicEffect, Name: name})
			plan.Ongoing[m.Cast] = []OngoingSpell{one}
		}
	}
	return nil
}

// prisonReach names what of an Imprisonment is in reach here: the chains where
// they hold their creature, or the statuette its caster still has. It is "" when
// neither is.
func prisonReach(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, caster uuid.UUID, with bool, m StoryMagic, lock bool) (string, error) {
	if m.Choice == srd521.PrisonChains && m.Location == *pc.CurrentLocationID {
		return "the chains", nil
	}
	if !with {
		return "", nil
	}
	statuette, err := readCostlyItem(ctx, database, campaign, caster, srd521.StatuetteID, srd521.StatuetteMinGP, lock)
	if err != nil || !statuette.Worth(srd521.StatuetteMinGP) {
		return "", err
	}
	return "the statuette", nil
}

// dispelRefused is why Dispel Magic can't be cast on target, or "".
func (p *CohortPlan) dispelRefused(target uuid.UUID) string {
	if !DispelLinksSupported(p.DispelLinks[target]) {
		return "Dispel Magic can't end every spell on that target yet."
	}
	for _, o := range p.Ongoing[target] {
		if o.Refuses != "" {
			return o.Refuses
		}
	}
	return ""
}

// DispelStoryMagic ends a character's lasting spell, or only its hold on one
// creature while it holds others. It reports whether the spell was still there.
func DispelStoryMagic(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, o OngoingSpell, target uuid.UUID, now int) (bool, error) {
	live, _, _, err := readStoryMagic(ctx, database, campaign, o.Caster, now, true)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(live, func(m StoryMagic) bool { return m.Cast.String() == o.Cast })
	if i < 0 {
		return false, nil
	}
	if live[i].Ward != nil {
		if held := slices.ContainsFunc(live[i].Held, func(one HeldOne) bool { return one.ID == target }); held {
			return true, endWardSome(ctx, database, campaign, o.Caster, live, i, func(m *StoryMagic) ([]HeldOne, bool) { return m.freed(target, ""), false })
		}
		if j := slices.IndexFunc(srd521.GuardsParts, func(part string) bool { return live[i].PartID(part) == target }); j >= 0 {
			return true, endWardSome(ctx, database, campaign, o.Caster, live, i, func(m *StoryMagic) ([]HeldOne, bool) { return m.endWardPart(srd521.GuardsParts[j]) })
		}
	}
	if j := slices.IndexFunc(live[i].Held, func(one HeldOne) bool { return one.ID == target }); j >= 0 && len(live[i].Held) > 1 {
		one := live[i].Held[j]
		live[i].Held = slices.Delete(slices.Clone(live[i].Held), j, j+1)
		if err := RecordCharmOver(ctx, database, campaign, o.Caster, live[i], []HeldOne{one}, 0); err != nil {
			return false, err
		}
		return true, SaveStoryMagic(ctx, database, campaign, o.Caster, live)
	}
	return true, endStoryMagic(ctx, database, campaign, o.Caster, live, i)
}

// EndOngoing ends a spell that has hold of a creature in a fight, and the
// caster's concentration when it holds nobody else. It returns the records.
func EndOngoing(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, encounter *combat.Encounter, o OngoingSpell, target uuid.UUID) ([]combat.Affliction, error) {
	ended := []combat.Affliction{}
	for _, a := range slices.Clone(encounter.Afflictions) {
		if a.TargetID == target && a.OfCast(o.Cast) {
			if gone := encounter.EndAffliction(a.TargetID, a.CastID); gone != nil {
				ended = append(ended, *gone)
			}
		}
	}
	cast, err := uuid.Parse(o.Cast)
	if err != nil || len(ended) == 0 || ended[0].FoeCast || !ended[0].Concentration || slices.ContainsFunc(encounter.Afflictions, func(a combat.Affliction) bool { return a.OfCast(o.Cast) }) {
		return ended, nil
	}
	return ended, EndCast(ctx, database, campaign, o.Caster, cast)
}
