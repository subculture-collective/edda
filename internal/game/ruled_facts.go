package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// joinedFoe is one living creature the owner's initiative ruling brought into
// the active encounter, with the encounter's current facts about it.
type joinedFoe struct {
	actor combat.EncounterActor
	block ruledFoe
	facts combat.FoeFacts
	space combat.Space
}

// joinedFoes lists the living creatures of the encounter that rulings admitted
// to it, while the encounter still names each one's ruled stat block.
func joinedFoes(enc *combat.Encounter, rulings map[uuid.UUID]banditAdmission, size string) []joinedFoe {
	var out []joinedFoe
	for _, x := range enc.Actors {
		a, ruled := rulings[x.ID]
		if !ruled || x.Player || x.Ally || x.HP <= 0 || !a.admitted || a.joined == nil || *a.joined != enc.ID {
			continue
		}
		block, err := readRuledFoe(a.statBlock, size)
		if err != nil || block.version != a.version {
			continue
		}
		facts, ok := enc.FactsOf(x.ID)
		space := enc.SpaceOf(x.ID)
		if !ok || space == nil || !block.matches(facts) {
			continue
		}
		out = append(out, joinedFoe{actor: x, block: block, facts: facts, space: *space})
	}
	return out
}

// ruledSpellFacts is what an active encounter states about one ruled foe, in
// the shapes the spell readers already use.
type ruledSpellFacts struct {
	// target is a spell target ruling naming the encounter's character, and
	// profile the creature's target facts.
	target, profile []byte
	defense         SpellDefense
}

// readRuledSpellFacts returns the facts of each living ruled foe in the
// campaign's active encounter: distance, sight and cover from the encounter and
// everything else from the pinned stat block. A ruling written on a creature
// wins over these.
func readRuledSpellFacts(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID) (map[uuid.UUID]ruledSpellFacts, error) {
	enc, err := ReadEncounter(ctx, database, campaignID)
	if err != nil || enc == nil || enc.Status != "active" {
		return nil, err
	}
	player := slices.IndexFunc(enc.Actors, func(a combat.EncounterActor) bool { return a.Player })
	if player < 0 {
		return nil, nil
	}
	caster := enc.Actors[player].ID
	rulings, err := readBanditAdmissions(ctx, database, campaignID, caster, false)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID]ruledSpellFacts{}
	for _, f := range joinedFoes(enc, rulings, "") {
		yes, no, monster := true, false, f.block.monster
		target, err := json.Marshal(spellTargetFacts{
			Profile: spellTargetProfile, Actors: []uuid.UUID{caster}, Location: rulings[f.actor.ID].location,
			Hidden: &no, Distance: f.space.DistanceFeet, Sight: f.space.LineOfSight, Cover: f.space.Cover, Willing: &no,
			MaxHP: max(monster.HP.Average, f.actor.HP), DexSave: monster.Abilities["dex"].Save,
		})
		if err != nil {
			return nil, err
		}
		profile, err := encounterTargetProfile(f.facts, monster.Sizes)
		if err != nil {
			return nil, err
		}
		// No stat block says whether the creature sleeps.
		defense := SpellDefense{Profile: defenseProfile, SleepUnstated: true, Sleeps: yes}
		fillStatBlock(&defense, monster)
		out[f.actor.ID] = ruledSpellFacts{target: target, profile: profile, defense: defense}
	}
	return out, nil
}

// encounterTargetProfile writes the encounter's stat block facts about a
// creature in the shape of its target facts, with its size when the stat block
// has only one.
func encounterTargetProfile(facts combat.FoeFacts, sizes []string) ([]byte, error) {
	out := map[string]any{}
	switch {
	case facts.Bandit != nil:
		out["profile"], out["bandit"] = "bandit-v1", facts.Bandit
	case facts.Beast != nil:
		out["profile"], out["beast"] = facts.Beast.Profile(), facts.Beast
	case facts.Foe != nil:
		out["profile"], out["foe"] = srd521.FoeProfile, facts.Foe
	default:
		return nil, nil
	}
	if len(sizes) == 1 {
		out["size"] = sizes[0]
	}
	return json.Marshal(out)
}

// EncounterTargetProfile is a creature's target facts as its encounter holds
// them, for a creature that has none written on it.
func EncounterTargetProfile(encounter *combat.Encounter, id uuid.UUID) ([]byte, error) {
	if encounter == nil {
		return nil, nil
	}
	facts, ok := encounter.FactsOf(id)
	if !ok {
		return nil, nil
	}
	return encounterTargetProfile(facts, nil)
}

// withTargetFacts adds profile to a creature's properties as its target facts.
func withTargetFacts(properties, profile []byte) ([]byte, error) {
	out := map[string]json.RawMessage{}
	if len(properties) > 0 {
		if err := json.Unmarshal(properties, &out); err != nil {
			return nil, err
		}
	}
	if len(profile) > 0 {
		out["srd521_target"] = profile
	}
	return json.Marshal(out)
}

// ruledFightArea states an area in a fight the owner ruled, when the declared
// distances alone decide who is inside: only one creature of the fight is close
// enough, and it is a ruled foe. Edda keeps no map, so it knows neither a
// creature's direction nor how far the creatures are from each other. A spell
// whose area lasts, or whose ruling states its size or footing, is not derived.
// reason says why the area is unusable.
func ruledFightArea(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, pc domain.PlayerCharacter, spell srd521.CohortSpell, slot int) (AreaRuling, string, error) {
	area, _ := srd521.AreaSpellByID(spell.ID)
	none := fmt.Sprintf("%s needs a ruled %s you can reach with a clear path.", spell.Label, area.Shape)
	if pc.CurrentLocationID == nil || area.UpTo || srd521.ZoneSpell(spell.ID) || restrains(spell.ID) || spell.ID == srd521.WebSpell || !slices.Contains([]string{"cone", "cube", "line", "sphere", "cylinder"}, area.Shape) {
		return AreaRuling{}, none, nil
	}
	// A ruling the caster has for this scene answers, even when it refuses. One
	// made before the creatures moved is over.
	var stored struct {
		Areas map[string]struct {
			Location uuid.UUID `json:"location_id"`
			Pose     string    `json:"pose"`
		} `json:"srd521_spell_areas"`
	}
	if json.Unmarshal(pc.Stats, &stored) == nil && stored.Areas[spell.ID].Location == *pc.CurrentLocationID && stored.Areas[spell.ID].Pose == "" {
		return AreaRuling{}, none, nil
	}
	ruled, err := readRuledSpellFacts(ctx, database, campaignID)
	if err != nil || len(ruled) == 0 {
		return AreaRuling{}, none, err
	}
	enc, err := ReadEncounter(ctx, database, campaignID)
	if err != nil {
		return AreaRuling{}, "", err
	}
	if !slices.ContainsFunc(enc.Actors, func(a combat.EncounterActor) bool { return a.Player && a.ID == pc.ID }) {
		return AreaRuling{}, none, nil
	}
	size := area.SizeAt(spell.Level, slot)
	reach := size
	if !area.FromCaster {
		reach += spell.RangeFeet
	}
	var near []uuid.UUID
	for _, a := range enc.Actors {
		if space := enc.SpaceOf(a.ID); !a.Player && a.HP > 0 && !enc.Away(a.ID) && (space == nil || space.DistanceFeet == nil || *space.DistanceFeet <= reach) {
			near = append(near, a.ID)
		}
	}
	switch {
	case len(near) == 0:
		return AreaRuling{}, fmt.Sprintf("No creature in the fight is close enough for %s.", spell.Label), nil
	case len(near) > 1:
		return AreaRuling{}, fmt.Sprintf("%s needs a ruling of which creatures stand in its %s: the initiative ruling states each creature's distance from you, not its direction or how far the creatures are from each other.", spell.Label, area.Shape), nil
	}
	space := enc.SpaceOf(near[0])
	// A point placed past a creature at your own space would hold you too.
	if _, ok := ruled[near[0]]; !ok || space == nil || space.Validate() != nil || !*space.LineOfSight || space.Cover == "total" || (!area.FromCaster && *space.DistanceFeet == 0) {
		return AreaRuling{}, none, nil
	}
	yes, no, distance := true, false, 0
	if !area.FromCaster {
		distance = min(spell.RangeFeet, *space.DistanceFeet)
	}
	r := AreaRuling{Profile: areaProfile, Location: *pc.CurrentLocationID, Hidden: &no, ClearPath: &yes, Distance: &distance, Size: &size, Creatures: near, Half: []uuid.UUID{}, ThreeQuarters: []uuid.UUID{}, Objects: []uuid.UUID{}}
	switch space.Cover {
	case "half":
		r.Half = near
	case "three-quarters":
		r.ThreeQuarters = near
	}
	return r, "", nil
}

// EmanationArea is an Emanation around the caster in a fight: every foe whose
// declared distance is within it. It needs no ruling, because it is measured
// from the caster. Outside a fight it holds nobody.
func EmanationArea(location *uuid.UUID, enc *combat.Encounter, spell srd521.CohortSpell, slot int) (AreaRuling, bool) {
	area, ok := srd521.AreaSpellByID(spell.ID)
	if !ok || location == nil || !area.FromCaster || area.Shape != "emanation" {
		return AreaRuling{}, false
	}
	yes, no, distance, size := true, false, 0, area.SizeAt(spell.Level, slot)
	r := AreaRuling{Profile: areaProfile, Location: *location, Hidden: &no, ClearPath: &yes, Distance: &distance, Size: &size, Creatures: []uuid.UUID{}, Half: []uuid.UUID{}, ThreeQuarters: []uuid.UUID{}, Objects: []uuid.UUID{}}
	if enc != nil && enc.Status == "active" {
		for _, a := range enc.Actors {
			if d := enc.DistanceTo(a.ID); enc.Living(a.ID) && d >= 0 && d <= size {
				r.Creatures = append(r.Creatures, a.ID)
			}
		}
	}
	return r, true
}
