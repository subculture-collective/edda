package game

import (
	"context"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// rayTargets are the lasting spells here that Disintegrate can target: the creations
// of magical force, and a Wall of Stone, which is a nonmagical object.
func rayTargets(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, now int, lock bool) error {
	if pc.CurrentLocationID == nil {
		return nil
	}
	casters, err := magicCasters(ctx, database, campaign.ID, lock)
	if err != nil {
		return err
	}
	plan.Ongoing = map[uuid.UUID][]OngoingSpell{}
	for _, c := range casters {
		with := c.location != nil && *c.location == *pc.CurrentLocationID
		for _, m := range StoryMagicOn(c.stats, c.location, now) {
			disk := m.Spell == srd521.FloatingDiskSpell
			if !disk && m.Hand == nil && (m.Wall == nil || m.Wall.Open || !m.WallFacts().Force && !m.WallFacts().Stays) || !with && (disk || m.Location != *pc.CurrentLocationID) {
				continue
			}
			name := m.label(now)
			if c.id != pc.ID {
				name = c.name + "’s " + name
			}
			plan.Targets = append(plan.Targets, CohortTarget{ID: m.Cast, Kind: MagicEffect, Name: name})
			plan.Ongoing[m.Cast] = []OngoingSpell{{Caster: c.id, Cast: m.Cast.String(), Spell: m.Spell, Level: ongoingLevel(m.Spell, m.Slot)}}
		}
	}
	return nil
}

// DisintegrateMagic turns a character's lasting spell to dust. It returns what happens
// to it, or "" when it isn't there any longer.
func DisintegrateMagic(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, o OngoingSpell, now int) (string, error) {
	live, _, _, err := readStoryMagic(ctx, database, campaign, o.Caster, now, true)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(live, func(m StoryMagic) bool { return m.Cast.String() == o.Cast })
	if i < 0 {
		return "", nil
	}
	m := &live[i]
	if m.Wall != nil && m.WallFacts().Huge {
		wall := *m.Wall
		wall.HP, wall.Open = 0, true
		m.Wall = &wall
		return "a 10-foot Cube of it turns to dust, and creatures can go through there", SaveStoryMagic(ctx, database, campaign, o.Caster, live)
	}
	outcome := "it turns to dust"
	if m.Spell == srd521.ResilientSphereSpell || m.Spell == srd521.BeadOfForceID {
		outcome = "it is destroyed, and what is inside is unharmed"
	}
	return outcome, endStoryMagic(ctx, database, campaign, o.Caster, live, i)
}
