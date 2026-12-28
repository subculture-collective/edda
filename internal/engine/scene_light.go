package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// sceneLight builds the encounter's light from the caster's trusted scene
// ruling: the ruled light at each creature's space, raised by a Light the
// player carries or a Prismatic Wall, the player's Darkvision and Devil's Sight, and each foe's
// stat block Darkvision. Without a ruling the encounter reads no light.
func (r *emanationRun) sceneLight(ctx context.Context, encounter *combat.Encounter, caster *areaCaster, now int) (*combat.SceneLight, error) {
	levels, ruled := game.ReadSceneLight(caster.Stats, caster.Location)
	light := &combat.SceneLight{Levels: map[uuid.UUID]string{}, Darkvision: map[uuid.UUID]int{}, Truesight: map[uuid.UUID]int{}, Blindsight: map[uuid.UUID]int{}}
	for _, a := range encounter.Actors {
		if level, ok := levels[a.ID]; ok {
			light.Levels[a.ID] = level
		}
	}
	emitter, err := game.ReadCarriedIllumination(ctx, r.tx, r.campaignID, domain.PlayerCharacter{ID: caster.ID, Stats: caster.Stats}, now, false)
	if err != nil {
		return nil, err
	}
	if emitter != nil {
		light.RevealFeet = emitter.RevealFeet
	}
	if !ruled {
		emitter = nil
	}
	for id, level := range light.Levels {
		if id == caster.ID {
			light.Levels[id] = emitter.OnBearer(level)
			continue
		}
		distance := encounter.DistanceTo(id)
		if emitter == nil || distance < 0 {
			continue
		}
		if lit, raised := (combat.Space{DistanceFeet: &distance, Light: level}).Illuminated(emitter.BrightFeet, emitter.DimFeet); raised {
			light.Levels[id] = lit.Light
		}
	}
	// Hallow's Darkness, which no light of a lower level lights up.
	hallow := false
	for _, a := range encounter.Actors {
		if encounter.HallowOn(a.ID, srd521.HallowDarkness) != nil {
			light.Levels[a.ID], hallow = combat.LightDark, true
		}
	}
	for id, level := range light.Levels {
		if feet := encounter.LayersFrom(id); feet >= 0 {
			if lit, raised := (combat.Space{DistanceFeet: &feet, Light: level}).Illuminated(srd521.PrismaticBright, srd521.PrismaticDim); raised {
				light.Levels[id] = lit.Light
			}
		}
	}
	if a := encounterActor(encounter, caster.ID); a != nil && a.Shimmers != nil {
		for id, level := range light.Levels {
			feet := encounter.DistanceTo(id)
			if id == caster.ID {
				feet = 0
			}
			if lit, raised := (combat.Space{DistanceFeet: &feet, Light: level}).Illuminated(srd521.ShimmerBright, srd521.ShimmerDim); raised {
				light.Levels[id] = lit.Light
			}
		}
	}
	for id, level := range light.Levels {
		if encounter.HallowOn(id, srd521.HallowDarkness) == nil {
			light.Levels[id] = game.LitOn(caster.Stats, caster.Location, now, id, level)
		}
	}
	for _, a := range encounter.Actors {
		if encounter.HallowOn(a.ID, srd521.HallowDaylight) != nil {
			light.Levels[a.ID], hallow = combat.LightBright, true
		}
	}
	if sheet, err := srd521.Project(caster.Stats, caster.Level, caster.HP, caster.MaxHP, caster.XP); err == nil {
		if err := game.ApplyRangerSpellEffects(ctx, r.tx, r.campaignID, caster.ID, now, sheet); err != nil {
			return nil, err
		}
		for _, s := range sheet.Senses {
			switch s.ID {
			case "darkvision":
				light.Darkvision[caster.ID] = max(light.Darkvision[caster.ID], s.Feet)
			case srd521.TruesightSense:
				light.Truesight[caster.ID] = max(light.Truesight[caster.ID], s.Feet)
			case srd521.BlindsightSense:
				light.Blindsight[caster.ID] = max(light.Blindsight[caster.ID], s.Feet)
			case srd521.SeeInvisibilitySense:
				light.SeesInvisible = append(light.SeesInvisible, caster.ID)
			}
		}
		light.Spiked, _ = uuid.Parse(srd521.MindSpiked(sheet.Concentration, now))
		if srd521.HasFeature(sheet, srd521.FeatureDevilsSight) {
			light.DevilsSight = append(light.DevilsSight, caster.ID)
		}
	}
	if senses := game.ReadSenses(caster.Stats); senses != nil {
		light.Darkvision[caster.ID] = max(light.Darkvision[caster.ID], senses.DarkvisionFeet)
	}
	for _, a := range encounter.Actors {
		if a.Player {
			continue
		}
		var monster srd521.Monster
		if facts, ok := encounter.FactsOf(a.ID); ok && a.HP > 0 && a.Ally && facts.Summon != nil {
			if own, err := facts.Summon.Record(); err == nil {
				monster = own
			}
		}
		bandit, beast := encounter.FoeProfile(a.ID)
		switch {
		case bandit != nil:
			monster, _, _ = bandit.Record()
		case beast != nil:
			monster, _ = beast.Pinned()
		case encounter.RosterOf(a.ID) != nil:
			monster, _ = encounter.RosterOf(a.ID).Record()
		}
		if feet := monster.Senses.Special["blindsight"]; feet > 0 && a.HP > 0 {
			light.Blindsight[a.ID] = feet
		}
		if feet := monster.Senses.Special["darkvision"]; feet > 0 {
			light.Darkvision[a.ID] = feet
		}
		if feet := monster.Senses.Special["truesight"]; feet > 0 {
			light.Truesight[a.ID] = feet
		}
	}
	// Without a light ruling only a sight that sees Invisible creatures or
	// through Darkness counts; an encounter without one reads no light.
	if !ruled && !hallow && len(light.Truesight) == 0 && len(light.Blindsight) == 0 && len(light.SeesInvisible) == 0 && light.Spiked == uuid.Nil && light.RevealFeet == 0 {
		return nil, nil
	}
	return light, nil
}
