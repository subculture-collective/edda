package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// The casting rules of the class-list spells, as the preview words them.
func init() {
	const passing = " A creature saves again when it enters the area or ends its turn there, once per turn."
	const cloud = " A strong wind disperses it. At the start of each of your turns it rolls 10 feet away from you: the GM says who stands in it then."
	cohortRules[srd521.SpiritGuardiansSpell] = "Spirits fill a 15-foot Emanation around you while you concentrate, up to 10 minutes. They spare you, your allies, and any foe you choose with spirit-guardians:spare-foes. A creature's Speed is halved inside. When it enters, or the Emanation reaches it, or it ends its turn inside, it makes a Wisdom saving throw, once per turn: 3d8 damage, or half on a success, and 1d8 more for each slot level above 3. The damage is Radiant, or Necrotic for an evil caster. Appearing around a creature isn't entering it."
	cohortRules[srd521.CallLightningSpell] = "Lightning strikes a ruled point within 120 feet while you concentrate, up to 10 minutes. Each creature within 5 feet of the point makes a Dexterity saving throw: 3d10 Lightning damage, or half on a success, and 1d10 more for each slot level above 3. On a later turn a Magic action calls another bolt with no slot (call-lightning:repeat). Each bolt deals 1d10 more if you were outdoors in a storm when you cast the spell; the storyteller says so."
	cohortRules[srd521.CloudkillSpell] = "A 20-foot-radius Sphere of poisonous fog at a ruled point within 120 feet, Heavily Obscured, while you concentrate, up to 10 minutes. Each creature in it makes a Constitution saving throw: 5d8 Poison damage, or half on a success, and 1d8 more for each slot level above 5." + passing + cloud
	cohortRules[srd521.IncendiaryCloudSpell] = "A 20-foot-radius Sphere of embers and smoke at a ruled point within 150 feet, Heavily Obscured, while you concentrate, up to 1 minute. Each creature in it makes a Dexterity saving throw: 10d8 Fire damage, or half on a success." + passing + cloud
	cohortRules[srd521.WallOfFireSpell] = "A wall of fire along a ruled line of up to 60 feet, or a ring up to 20 feet across, within 120 feet, while you concentrate, up to 1 minute. Each creature in it as it appears makes a Dexterity saving throw: 5d8 Fire damage, or half on a success, and 1d8 more for each slot level above 4. After that it deals the same damage with no save to a creature that enters it, or that ends its turn in it or within 10 feet of the hot side you chose. The wall is opaque: the GM says whom it hides."
	cohortRules[srd521.BladeBarrierSpell] = "A wall of whirling blades along a ruled line of up to 100 feet, or a ring up to 60 feet across, within 90 feet, while you concentrate, up to 10 minutes. Its space is Difficult Terrain and it gives Three-Quarters Cover: the GM says whom it covers. Each creature in it makes a Dexterity saving throw: 6d10 Force damage, or half on a success." + passing
	cohortRules[srd521.WallOfThornsSpell] = "A wall of thorns along a ruled line of up to 60 feet, or a circle 20 feet across, within 120 feet, while you concentrate, up to 10 minutes. Each foot through it costs 4 feet of movement, and it blocks line of sight: the GM says whom it hides. Each creature in it as it appears makes a Dexterity saving throw: 7d8 Piercing damage, or half on a success, and 1d8 more for each slot level above 6. A creature saves again, against the same Slashing damage, when it enters the wall or ends its turn there, once per turn."
	cohortRules[srd521.DissonantWhispersSpell] = "A creature you can see within 60 feet makes a Wisdom saving throw. On a failure it takes 3d6 Psychic damage and uses its Reaction, if it has one, to move as far from you as it can. On a success it takes half the damage only. 1d6 more for each slot level above 1. If it leaves your reach, you can use your Reaction for an Opportunity Attack."
	cohortRules[srd521.SuggestionSpell] = "A creature you can see within 30 feet makes a Wisdom saving throw or is Charmed while you concentrate, up to 8 hours, and pursues what you suggest in no more than 25 words. The storyteller says whether it can hear and understand you and whether the suggestion can work. In a fight you can also suggest at once that it goes away or stands down. The spell ends on it when it has done what you suggested, and when you or your allies damage it."
	cohortRules[srd521.MassSuggestionSpell] = "Up to twelve creatures you can see within 60 feet each make a Wisdom saving throw or are Charmed for 24 hours, or 10, 30 or 366 days with a level 7, 8 or 9 slot, and pursue what you suggest in no more than 25 words. No Concentration. The storyteller says whether they can hear and understand you and whether the suggestion can work. In a fight you can also suggest at once that they go away or stand down. The spell ends on a creature that has done what you suggested, and when you or your allies damage it."
	cohortRules[srd521.SpiritualWeaponSpell] = "Bonus Action. A spectral weapon appears within 60 feet while you concentrate, up to 1 minute, and makes one melee spell attack against a creature within 5 feet of it: 1d8 Force damage plus your spellcasting ability modifier, and 1d8 more for each slot level above 2. On a later turn a Bonus Action moves it up to 20 feet and attacks again with no slot (spiritual-weapon:repeat)."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.SpiritGuardiansSpell, srd521.CallLightningSpell, srd521.CloudkillSpell, srd521.IncendiaryCloudSpell, srd521.WallOfFireSpell,
		srd521.BladeBarrierSpell, srd521.WallOfThornsSpell, srd521.DissonantWhispersSpell, srd521.SuggestionSpell, srd521.MassSuggestionSpell, srd521.SpiritualWeaponSpell)
}

const (
	// WeaponPlaceKey, in the caster's stats, says where its Spiritual Weapon or its
	// Fey spirit was left: beside the creature it last attacked, in the ScenePose of
	// the time.
	WeaponPlaceKey = "srd521_spiritual_weapon"
	// weaponReachKey holds the owner's answer about whom it can reach now.
	weaponReachKey     = "srd521_spiritual_weapon_reach"
	weaponReachProfile = "srd521-spiritual-weapon-reach-v1"
	// weaponAttackFeet is how far from its wielder's range a creature beside the
	// new weapon can stand.
	weaponAttackFeet = 5
)

// WeaponPlace is the place of a live Spiritual Weapon or Fey spirit.
type WeaponPlace struct {
	Cast   string    `json:"cast_id"`
	Target uuid.UUID `json:"target_id"`
	Pose   string    `json:"pose"`
}

type weaponReach struct {
	Profile   string      `json:"profile"`
	Location  uuid.UUID   `json:"location_id"`
	Cast      string      `json:"cast_id"`
	Pose      string      `json:"pose"`
	Creatures []uuid.UUID `json:"creature_ids"`
}

// strikerReach lists the creatures the weapon or spirit of cast can attack after it
// has moved: the owner's answer, or, while nobody has moved, the
// creature it already floats beside. ok is false when somebody has moved since.
func strikerReach(stats []byte, location *uuid.UUID, enc *combat.Encounter, cast string) ([]uuid.UUID, bool) {
	var stored struct {
		Place *WeaponPlace `json:"srd521_spiritual_weapon"`
		Reach *weaponReach `json:"srd521_spiritual_weapon_reach"`
	}
	if location == nil || json.Unmarshal(stats, &stored) != nil {
		return nil, false
	}
	pose := ScenePose(location, enc)
	if r := stored.Reach; r != nil && r.Profile == weaponReachProfile && r.Location == *location && r.Cast == cast && r.Pose == pose {
		return r.Creatures, true
	}
	if p := stored.Place; p != nil && p.Cast == cast && p.Pose == pose {
		return []uuid.UUID{p.Target}, true
	}
	return nil, false
}

// prepareSparedFoes offers the foes a Spirit Guardians can leave unaffected.
// Allies are spared without asking, and the source needs no sight of a creature
// to designate it.
func prepareSparedFoes(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, plan *CohortPlan) (string, error) {
	plan.Targets = nil
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	if enc != nil && enc.Status == "active" {
		for _, a := range enc.Actors {
			if !a.Player && !a.Ally && enc.Living(a.ID) {
				plan.Targets = append(plan.Targets, CohortTarget{ID: a.ID, Kind: "creature", Name: a.Name})
			}
		}
	}
	plan.MaxTargets = len(plan.Targets)
	if len(plan.Targets) == 0 {
		return "There is no foe to spare. Cast Spirit Guardians without that option.", nil
	}
	return "", nil
}

// prepareStriker turns the visible creatures into the ones a Spiritual Weapon or a
// Fey spirit can attack. It attacks from beside its target, so cover from the caster
// doesn't count.
func prepareStriker(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, casting *srd521.CastingBuild) (string, error) {
	striker, _ := srd521.StrikerOf(plan.Spell.ID)
	if plan.Choice == srd521.CohortRepeat {
		enc, err := ReadEncounter(ctx, database, campaign.ID)
		if err != nil {
			return "", err
		}
		if reason := usedLater(enc, pc.ID, plan.Spell); reason != "" {
			return reason, nil
		}
		reach, ok := strikerReach(pc.Stats, pc.CurrentLocationID, enc, casting.Concentration.ID)
		if !ok {
			return "The GM has to say which creatures your " + striker.Name + " can reach now.", nil
		}
		plan.Targets = slices.DeleteFunc(plan.Targets, func(t CohortTarget) bool { return !slices.Contains(reach, t.ID) })
		if len(plan.Targets) == 0 {
			return "Your " + striker.Name + " can reach no creature you can see.", nil
		}
	}
	for i := range plan.Targets {
		plan.Targets[i].Distance, plan.Targets[i].Cover, plan.Targets[i].SwordOrigin = weaponAttackFeet, "none", true
	}
	return "", nil
}

// strikerForm asks whom a live Spiritual Weapon or Fey spirit can reach.
func (b *sceneBuilder) strikerForm(spell srd521.CohortSpell, striker srd521.ConjuredStriker) (*SceneForm, error) {
	if b.build.Casting == nil || b.build.Casting.Concentration == nil || b.build.Casting.Concentration.Spell != spell.ID {
		return nil, nil
	}
	cast := b.build.Casting.Concentration.ID
	known, options, _, err := b.creatures(anywhereFeet)
	if err != nil {
		return nil, err
	}
	options = slices.DeleteFunc(options, func(o SceneOption) bool {
		return !slices.ContainsFunc(known, func(t CohortTarget) bool { return t.Kind == "creature" && t.ID.String() == o.ID })
	})
	now, _ := strikerReach(b.pc.Stats, b.pc.CurrentLocationID, b.enc, cast)
	what := spell.Label
	if spell.ID == srd521.ConjureFeySpell {
		what = "Fey spirit"
	}
	form := &SceneForm{Title: "Whom your " + what + " can reach", Help: fmt.Sprintf("The %s %s up to %d feet and attacks a creature within 5 feet of it. Edda keeps no map, so say who is close enough to it.", striker.Name, striker.Moves, striker.Feet),
		Fields: []SceneField{{ID: fieldInside, Label: fmt.Sprintf("Creatures within %d feet of the %s", striker.Feet+weaponAttackFeet, striker.Name), Kind: SceneMany, Options: options, Value: idStrings(now)}}}
	return b.settle(form, weaponReachKey, "The GM ruled on whom the "+what+" can reach.", func(stats []byte) bool {
		_, ok := strikerReach(stats, b.pc.CurrentLocationID, b.enc, cast)
		return !ok
	}, func(v SceneAnswers) (any, error) {
		inside := v.ids(fieldInside)
		if len(inside) == 0 {
			return nil, errors.New("Choose at least one creature the " + striker.Name + " can reach.")
		}
		return weaponReach{Profile: weaponReachProfile, Location: *b.pc.CurrentLocationID, Cast: cast, Pose: ScenePose(b.pc.CurrentLocationID, b.enc), Creatures: inside}, nil
	}), nil
}
