package engine

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Web's webs are flammable (SRD 5.2.1 PDF p. 174): a 5-foot Cube exposed to
// fire burns away in 1 round, and a creature that starts its turn in the fire
// takes 2d4 Fire damage. Edda keeps no map, so a trusted ruling says which
// Cube fire has reached and who is in it.

// outsideBurned records a newly ruled fire in the live Web and takes the
// creatures ruled in a burned Cube out of the webs.
func (r *emanationRun) outsideBurned(encounter *combat.Encounter, caster *areaCaster, castID string, members []uuid.UUID) []uuid.UUID {
	zone := encounter.Zone
	if zone == nil || zone.Spell != srd521.WebSpell || zone.CastID != castID {
		return members
	}
	ruling, ok := game.ReadWebFire(caster.Stats, caster.Location, castID)
	if !ok {
		return members
	}
	fire := zone.Fire(ruling.Cube)
	if fire == nil {
		zone.Fires = append(zone.Fires, combat.WebFire{CubeID: ruling.Cube, EndsRound: encounter.Round + 1, EndsTurn: encounter.Turn})
		r.areaNotes = append(r.areaNotes, "Fire catches a 5-foot Cube of the webs.")
		return members
	}
	if !fire.Burned {
		return members
	}
	return slices.DeleteFunc(members, func(id uuid.UUID) bool { return slices.Contains(ruling.Creatures, id) })
}

// webFireTurn burns the creature that starts its turn in a burning Cube, once
// for that fire, then burns away every Cube whose round has passed.
func (r *emanationRun) webFireTurn(ctx context.Context, encounter *combat.Encounter, creature uuid.UUID) error {
	zone := encounter.Zone
	if zone == nil || zone.Spell != srd521.WebSpell || len(zone.Fires) == 0 {
		return nil
	}
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	ruling, ruled := game.ReadWebFire(caster.Stats, caster.Location, zone.CastID)
	if fire := zone.Fire(ruling.Cube); ruled && fire != nil && !fire.Burned && slices.Contains(ruling.Creatures, creature) && !slices.Contains(fire.Hurt, creature) {
		actor := encounterActor(encounter, creature)
		if actor != nil && actor.HP > 0 {
			fire.Hurt = append(fire.Hurt, creature)
			dice, total, err := srd521.RollCohortDice(2, 4, r.dice)
			if err != nil {
				return err
			}
			h, err := damageAreaTarget(ctx, r.tx, r.campaignID, creature, actor.Player, []srd521.DamagePart{{Type: "fire", Amount: total}}, fmt.Sprintf("web-fire-%s-%s", zone.CastID, ruling.Cube), encounter, r.dice)
			if err != nil {
				return err
			}
			r.areaSaves = append(r.areaSaves, &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: zone.CastID, Spell: zone.Spell, CreatureID: creature.String(), Creature: actor.Name, Trigger: srd521.ZoneTurnStart, Dice: dice, Damage: h.Taken,
				Reason:    fmt.Sprintf("%s starts its turn in the burning webs and takes %d fire damage.", actor.Name, h.Taken) + h.Note,
				SourceIDs: []string{srd521.SourceID(zone.Spell)}})
		}
	}
	// Damage to the caster can end the Concentration, and the webs with it.
	if encounter.Zone != zone || !activeEncounter(encounter) {
		return nil
	}
	burned := false
	for i := range zone.Fires {
		if f := &zone.Fires[i]; !f.Burned && f.BurnsOut(encounter.Round, encounter.Turn) {
			f.Burned, burned = true, true
			r.areaNotes = append(r.areaNotes, "A burning 5-foot Cube of the webs has burned away.")
		}
	}
	if !burned {
		return nil
	}
	return r.syncAreas(ctx, encounter)
}
