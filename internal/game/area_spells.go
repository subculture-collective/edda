package game

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Trusted facts the Circle spells read. The model can write none of them, and
// every field is explicit: a missing, unknown, hidden or foreign-scene fact is
// never used.
const (
	// spellAreasKey, in the caster's stats, holds one ruling per area spell.
	spellAreasKey = "srd521_spell_areas"
	areaProfile   = "spell-area-v1"
	// defenseKey rules a creature's Armor Class and saving throw facts.
	defenseKey      = "srd521_spell_defense"
	defenseProfile  = "spell-defense-v1"
	objectKey       = "srd521_object"
	objectProfile   = "object-v1"
	plantKey        = "srd521_plant"
	plantProfile    = "plant-v1"
	teleportKey     = "srd521_teleport"
	teleportProfile = "teleport-v1"
	windKey         = "srd521_strong_wind"
	windProfile     = "strong-wind-v1"
	webFireKey      = "srd521_web_fire"
	webFireProfile  = "web-fire-v1"
	sensesKey       = "srd521_senses"
	sensesProfile   = "attacker-senses-v1"
	// BurningKey and WitheredKey mark an object or plant a spell changed.
	BurningKey  = "srd521_burning"
	WitheredKey = "srd521_withered"
	// StatueKey marks remains Cone of Cold froze.
	StatueKey = "srd521_frozen_statue"

	unresolvedArea = "The ruled area names something Edda can't resolve; the GM must rule on it."
)

// SpellDefense is a creature's trusted Armor Class and the saving throw facts
// the Circle spells read. It is never shown.
type SpellDefense struct {
	Profile          string `json:"profile"`
	ArmorClass       int    `json:"armor_class"`
	Constitution     int    `json:"constitution_save_modifier"`
	Wisdom           int    `json:"wisdom_save_modifier"`
	Plant            bool   `json:"plant"`
	Sleeps           bool   `json:"sleeps"`
	ExhaustionImmune bool   `json:"exhaustion_immune"`
	// Humanoid is optional. Unstated is unverified, so Hold Person doesn't
	// offer the creature; false is a known invalid target (see
	// srd521.InvalidTargetOutcome), offered like any other.
	Humanoid *bool `json:"humanoid,omitempty"`
	// Strength is optional: only Entangle reads it, and a creature without it
	// can't be ruled into an Entangle's area.
	Strength *int `json:"strength_save_modifier,omitempty"`
	// Beast is optional, like Humanoid: Animal Friendship offers a creature that
	// states it, and one that doesn't is unverified.
	Beast *bool `json:"beast,omitempty"`
	// Construct is optional the same way: Shatter and Flesh to Stone read it, and
	// a creature that doesn't state it is not offered to them.
	Construct *bool `json:"construct,omitempty"`
	// Charisma is optional: Bane reads it, and a creature without it is not
	// offered to Bane.
	Charisma *int `json:"charisma_save_modifier,omitempty"`
	// Intelligence is populated only by the pinned roster stat block, never a client ruling.
	Intelligence *int `json:"-"`
	// MagicResistance is read from a roster foe's pinned stat block, never
	// from a ruling: Advantage on saving throws against spells.
	MagicResistance bool `json:"-"`
	// Type is a roster foe's creature type, for a Holy Ward save it forces.
	Type string `json:"-"`
	// SleepUnstated marks a ruled foe: nothing states whether it sleeps.
	SleepUnstated bool `json:"-"`
}

var defenseKeys = []string{"profile", "armor_class", "constitution_save_modifier", "wisdom_save_modifier", "plant", "sleeps", "exhaustion_immune"}

// ParseSpellDefense reads one exact ruling.
func ParseSpellDefense(raw []byte) (*SpellDefense, bool) {
	var d SpellDefense
	if !exactFieldsWith(raw, defenseKeys, "humanoid", "strength_save_modifier", "beast", "construct", "charisma_save_modifier") || json.Unmarshal(raw, &d) != nil {
		return nil, false
	}
	if d.Profile != defenseProfile || d.ArmorClass < 1 || d.ArmorClass > 40 || d.Constitution < -10 || d.Constitution > 20 || d.Wisdom < -10 || d.Wisdom > 20 || (d.Strength != nil && (*d.Strength < -10 || *d.Strength > 20)) {
		return nil, false
	}
	return &d, true
}

// ObjectFacts is a trusted ruling for an object a spell can hit or ignite.
type ObjectFacts struct {
	Profile    string      `json:"profile"`
	Actors     []uuid.UUID `json:"actor_ids"`
	Location   uuid.UUID   `json:"location_id"`
	Hidden     *bool       `json:"hidden"`
	Distance   *int        `json:"distance_feet"`
	Sight      *bool       `json:"line_of_sight"`
	Cover      string      `json:"cover"`
	ArmorClass int         `json:"armor_class"`
	Flammable  *bool       `json:"flammable"`
	Attended   *bool       `json:"attended"`
	// Magical is optional: Shatter damages only an object that states it is not.
	Magical *bool `json:"magical,omitempty"`
	// Access lists only the explicitly ruled barriers that prevent access.
	// Knock opens one mundane barrier, or suppresses an Arcane Lock briefly.
	Access                    []string `json:"access_preventers,omitempty"`
	ArcaneLock                *bool    `json:"arcane_lock,omitempty"`
	ArcaneLockSuppressedUntil *int     `json:"arcane_lock_suppressed_until,omitempty"`
}

// Ignites reports a flammable object that is neither worn nor carried.
func (o *ObjectFacts) Ignites() bool { return o != nil && *o.Flammable && !*o.Attended }

// PlantFacts is a trusted ruling for a plant that isn't a creature.
type PlantFacts struct {
	Profile  string      `json:"profile"`
	Actors   []uuid.UUID `json:"actor_ids"`
	Location uuid.UUID   `json:"location_id"`
	Hidden   *bool       `json:"hidden"`
	Distance *int        `json:"distance_feet"`
	Sight    *bool       `json:"line_of_sight"`
	Cover    string      `json:"cover"`
	Magical  *bool       `json:"magical"`
}

// AreaRuling is the trusted account of one area spell's area: where it is and
// who and what are inside. Cover lists are subsets of the creatures.
type AreaRuling struct {
	Profile       string      `json:"profile"`
	Location      uuid.UUID   `json:"location_id"`
	Hidden        *bool       `json:"hidden"`
	Distance      *int        `json:"distance_feet"`
	ClearPath     *bool       `json:"clear_path"`
	Size          *int        `json:"size_feet"`
	Creatures     []uuid.UUID `json:"creature_ids"`
	Half          []uuid.UUID `json:"half_cover_ids"`
	ThreeQuarters []uuid.UUID `json:"three_quarters_cover_ids"`
	Objects       []uuid.UUID `json:"object_ids"`
	// Anchor is a Web's ruled anchoring: anchored between two solid masses,
	// layered across a surface, or unanchored. No other spell states it.
	Anchor string `json:"anchor,omitempty"`
	// Grounded is a Wind Wall's ruled continuous path along the ground: no
	// gap, nothing floating. No other spell states it.
	Grounded *bool `json:"grounded,omitempty"`
	// Sleepless names the creatures of a Sleep's area that never sleep. Only an
	// owner's scene ruling states it; nil leaves the question open.
	Sleepless []uuid.UUID `json:"sleepless_ids,omitzero"`
	// Near names the creatures within 10 feet of a Wall of Fire's hot side but
	// not in the wall, or within 5 feet of a conjured elemental spirit but not in
	// its space, or those of a Reverse Gravity's area that can reach something
	// fixed. Only an owner's scene ruling states it; nil leaves the question open.
	Near []uuid.UUID `json:"near_ids,omitzero"`
	// Top is how much open space is above the ground of a Reverse Gravity's area.
	// No other spell states it.
	Top *int `json:"top_feet,omitempty"`
	// Flames is how many protected flames, such as lanterns, are in the Line of a Gust of
	// Wind. No other spell states it.
	Flames *int `json:"protected_flames,omitempty"`
	// Quake is what an Earthquake shakes besides creatures, and where its fissures open.
	// No other spell states it.
	Quake *QuakeRuling `json:"quake,omitempty"`
	// Storm is what the spells that bring a storm or a wave need besides. No other spell
	// states it.
	Storm *StormRuling `json:"storm,omitempty"`
	// Bright and Dim are the creatures farther than 5 feet from a Flaming Sphere that its
	// light reaches. No other spell states them.
	Bright []uuid.UUID `json:"bright_ids,omitempty"`
	Dim    []uuid.UUID `json:"dim_ids,omitempty"`
	// Water says that a Freezing Sphere strikes a body of water, and Swimming who swims on
	// the surface that freezes. No other spell states them.
	Water    bool        `json:"water,omitempty"`
	Swimming []uuid.UUID `json:"swimming_ids,omitempty"`
	// Healed are the creatures of a Conjure Celestial's Cylinder on which the Healing
	// Light shines. The Searing Light shines on the others. No other spell states them.
	Healed []uuid.UUID `json:"healed_ids,omitempty"`
	// Beside says that the caster stands within 5 feet of a Conjure Animals' pack. No
	// other spell states it.
	Beside bool `json:"beside,omitempty"`
	// Steps is how often that caster had moved in the fight when this was ruled.
	Steps int `json:"steps,omitempty"`
	// Calmed are the creatures of a Calm Emotions that its caster keeps from being
	// Charmed or Frightened; it makes the others Indifferent. nil, the caster
	// didn't say: then it is whoever fights on the caster's side.
	Calmed []uuid.UUID `json:"calmed_ids,omitzero"`
	// Pose is the ScenePose the ruling was made for. A cast reads the ruling only
	// while the creatures still stand there. A ruling without one has no limit.
	Pose string `json:"pose,omitempty"`
}

// Cover is the cover the area's origin has against one creature.
func (r AreaRuling) Cover(id uuid.UUID) string {
	switch {
	case slices.Contains(r.Half, id):
		return "half"
	case slices.Contains(r.ThreeQuarters, id):
		return "three-quarters"
	}
	return "none"
}

// ReadAreaRuling reads the caster's ruling for spell cast with slot: the exact
// fields, the caster's scene, a clear path, the spell's range (an area that
// starts at the caster has none) and the size the slot gives it.
func ReadAreaRuling(stats []byte, location *uuid.UUID, spell srd521.CohortSpell, slot int) (AreaRuling, bool) {
	var r AreaRuling
	area, ok := spell.Area()
	var stored, areas map[string]json.RawMessage
	if !ok || location == nil || json.Unmarshal(stats, &stored) != nil || json.Unmarshal(stored[spellAreasKey], &areas) != nil {
		return r, false
	}
	raw := areas[spell.ID]
	keys := []string{"profile", "location_id", "hidden", "distance_feet", "clear_path", "size_feet", "creature_ids", "half_cover_ids", "three_quarters_cover_ids", "object_ids"}
	if spell.ID == srd521.WebSpell {
		keys = append(keys, "anchor")
	}
	if spell.ID == srd521.WindWallSpell {
		keys = append(keys, "grounded")
	}
	if spell.ID == srd521.ReverseGravitySpell {
		keys = append(keys, "near_ids", fieldTop)
	}
	if spell.ID == srd521.EarthquakeSpell {
		keys = append(keys, "quake")
	}
	if !exactFieldsWith(raw, keys, "pose", "sleepless_ids", "near_ids", fieldFlames, "bright_ids", "dim_ids", fieldWater, "swimming_ids", "healed_ids", "calmed_ids", "storm", fieldBeside, "steps") || json.Unmarshal(raw, &r) != nil || (spell.ID == srd521.WebSpell && !slices.Contains([]string{srd521.WebAnchored, srd521.WebSurface, srd521.WebUnanchored}, r.Anchor)) || (spell.ID == srd521.WindWallSpell && (r.Grounded == nil || !*r.Grounded)) {
		return r, false
	}
	reach := spell.RangeFeet
	if area.FromCaster {
		reach = 0
	}
	// The casting range doesn't hold a pack that moves, nor a spirit, a bead or a
	// Cylinder whose caster has walked away from it.
	if srd521.StaysPut(spell.ID) {
		reach = farFeet
	}
	// Neither does it hold a cloud that has rolled away.
	if rule, _ := srd521.ZoneRuleFor(spell.ID); rule.Drifts {
		reach = farFeet
	}
	if r.Profile != areaProfile || r.Location != *location || r.Hidden == nil || *r.Hidden || r.ClearPath == nil || !*r.ClearPath || r.Distance == nil || *r.Distance < 0 || *r.Distance > reach || r.Size == nil || !area.AllowsSize(*r.Size, spell.Level, slot) {
		return r, false
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range slices.Concat(r.Creatures, r.Objects) {
		if seen[id] {
			return r, false
		}
		seen[id] = true
	}
	covered := map[uuid.UUID]bool{}
	for _, id := range slices.Concat(r.Half, r.ThreeQuarters) {
		if covered[id] || !slices.Contains(r.Creatures, id) {
			return r, false
		}
		covered[id] = true
	}
	if r.Flames != nil && (spell.ID != srd521.GustOfWindSpell || *r.Flames < 0 || *r.Flames > mostFlames) {
		return r, false
	}
	if spell.ID != srd521.FlamingSphereSpell && len(r.Bright)+len(r.Dim) > 0 || slices.ContainsFunc(r.Dim, func(id uuid.UUID) bool { return slices.Contains(r.Bright, id) }) {
		return r, false
	}
	if r.Water && spell.ID != srd521.FreezingSphereSpell || len(r.Swimming) > 0 && !r.Water || slices.ContainsFunc(r.Swimming, func(id uuid.UUID) bool { return !slices.Contains(r.Creatures, id) }) {
		return r, false
	}
	if (r.Beside || r.Steps != 0) && spell.ID != srd521.ConjureAnimalsSpell {
		return r, false
	}
	if len(r.Healed) > 0 && (spell.ID != srd521.ConjureCelestialSpell || slices.ContainsFunc(r.Healed, func(id uuid.UUID) bool { return !slices.Contains(r.Creatures, id) })) {
		return r, false
	}
	if r.Calmed != nil && (spell.ID != srd521.CalmEmotionsSpell || slices.ContainsFunc(r.Calmed, func(id uuid.UUID) bool { return !slices.Contains(r.Creatures, id) })) {
		return r, false
	}
	if spell.ID == srd521.ReverseGravitySpell && (r.Top == nil || *r.Top < 1 || *r.Top > srd521.ReverseGravityHeight || slices.ContainsFunc(r.Near, func(id uuid.UUID) bool { return !slices.Contains(r.Creatures, id) })) {
		return r, false
	}
	if spell.ID == srd521.EarthquakeSpell && !r.Quake.valid(r.Creatures) || !r.Storm.valid(spell.ID, r.Creatures) {
		return r, false
	}
	return r, true
}

// CohortArea is a ruled area with its resolved creatures and objects. Beside are the
// creatures outside it that a collapsing structure can still hit.
type CohortArea struct {
	Violet    uuid.UUID
	Ruling    AreaRuling
	Creatures []CohortTarget
	Beside    []CohortTarget
	Objects   []CohortTarget
}

// Names lists what the area holds, for the preview.
func (a *CohortArea) Names() string {
	var names []string
	for _, c := range a.Creatures {
		label := c.Name
		if c.Kind == "self" {
			label += " (you)"
		}
		names = append(names, label)
	}
	for _, o := range a.Objects {
		names = append(names, o.Name+" (object)")
	}
	if len(names) == 0 {
		return "nothing"
	}
	return strings.Join(names, ", ")
}

// Teleport is a caster's ruled Misty Step destination.
type Teleport struct {
	Distance int
	// Foe is the destination's distance from the encounter's other creature.
	Foe *int
	// From is its distance from each creature of an encounter with several.
	From map[uuid.UUID]int
	// Crosses are the casts of the caster's walls that stand before it.
	Crosses []uuid.UUID
	// pose is the ScenePose the distances were given for, and location its scene.
	pose     string
	location uuid.UUID
}

// FeetFrom is the destination's distance from every creature that still stands
// in the encounter, or nil while one is unknown or someone has moved since.
func (t *Teleport) FeetFrom(e *combat.Encounter) map[uuid.UUID]int {
	if t == nil || e == nil || e.Status != "active" || t.pose != "" && t.pose != ScenePose(&t.location, e) {
		return nil
	}
	feet, focus := map[uuid.UUID]int{}, e.FocusFoe()
	for _, a := range e.Actors {
		if a.Player || a.HP <= 0 {
			continue
		}
		d, ok := t.From[a.ID]
		if !ok && t.Foe != nil && !e.Multi() && focus != nil && focus.ID == a.ID {
			d, ok = *t.Foe, true
		}
		if !ok {
			return nil
		}
		feet[a.ID] = d
	}
	if len(feet) == 0 {
		return nil
	}
	return feet
}

// Preview reports whether the teleport can happen in the encounter, and how far
// everyone is then. It changes nothing.
func (t *Teleport) Preview(e *combat.Encounter) (string, error) {
	feet := t.FeetFrom(e)
	if feet == nil {
		return "", errors.New("The GM has to say how far the space is from each creature in the fight.")
	}
	copied := *e
	copied.Actors = slices.Clone(e.Actors)
	if err := copied.TeleportTo(feet); err != nil {
		return "", err
	}
	text := strings.ReplaceAll(TeleportText(e, feet), " is now ", " is then ")
	if cage := e.CageAround(); cage != nil && slices.Contains(t.Crosses, cage.CastID) {
		text += fmt.Sprintf(". The Forcecage first asks for a Charisma saving throw against DC %d", cage.DC)
	}
	return text, nil
}

// TeleportText says how far each creature is after a teleport: "the foe is now
// 40 feet away", or each by name.
func TeleportText(e *combat.Encounter, feet map[uuid.UUID]int) string {
	if !e.Multi() {
		return fmt.Sprintf("the foe is now %d feet away", feet[e.FocusFoe().ID])
	}
	parts := []string{}
	for _, a := range e.Actors {
		if d, ok := feet[a.ID]; ok {
			parts = append(parts, fmt.Sprintf("%s is now %d feet away", a.Name, d))
		}
	}
	return joinNames(parts)
}

type teleportFacts struct {
	Profile  string    `json:"profile"`
	Location uuid.UUID `json:"location_id"`
	Hidden   *bool     `json:"hidden"`
	Distance *int      `json:"distance_feet"`
	Seen     *bool     `json:"seen"`
	Occupied *bool     `json:"occupied"`
	Foe      *int      `json:"foe_distance_feet"`
	// From is the distance from each creature in the fight, by ID.
	From map[uuid.UUID]int `json:"from_feet,omitempty"`
	// Pose is the ScenePose the distances were given for.
	Pose string `json:"pose,omitempty"`
	// Crosses are the casts of the walls between the caster and the destination.
	Crosses []uuid.UUID `json:"crosses,omitempty"`
}

// ReadTeleport reads the caster's destination: unoccupied, seen, at most 30
// feet away. Every refusal is the same, so nothing about an occupant leaks.
// foe_distance_feet is the destination's distance from the encounter's other
// creature and may be null outside an encounter.
func ReadTeleport(stats []byte, location *uuid.UUID) (*Teleport, bool) {
	return readLanding(stats, location, teleportKey, teleportFeet)
}

// readLanding is ReadTeleport for a destination kept under key, at most most
// feet away.
func readLanding(stats []byte, location *uuid.UUID, key string, most int) (*Teleport, bool) {
	var stored, fields map[string]json.RawMessage
	var f teleportFacts
	if json.Unmarshal(stats, &stored) != nil || json.Unmarshal(stored[key], &fields) != nil || json.Unmarshal(stored[key], &f) != nil {
		return nil, false
	}
	if _, ok := fields["foe_distance_feet"]; !ok {
		return nil, false
	}
	delete(fields, "foe_distance_feet")
	delete(fields, "from_feet")
	delete(fields, "pose")
	delete(fields, "crosses")
	trimmed, err := json.Marshal(fields)
	if err != nil || !exactFields(trimmed, "profile", "location_id", "hidden", "distance_feet", "seen", "occupied") {
		return nil, false
	}
	if f.Profile != teleportProfile || location == nil || f.Location != *location || f.Hidden == nil || *f.Hidden || f.Distance == nil || *f.Distance < 0 || *f.Distance > most || f.Seen == nil || !*f.Seen || f.Occupied == nil || *f.Occupied || (f.Foe != nil && *f.Foe < 0) {
		return nil, false
	}
	for _, d := range f.From {
		if d < 0 {
			return nil, false
		}
	}
	return &Teleport{Distance: *f.Distance, Foe: f.Foe, From: f.From, Crosses: f.Crosses, pose: f.Pose, location: f.Location}, true
}

// WindReaches reports a trusted ruling that a strong wind reaches the caster's
// live Fog Cloud.
func WindReaches(stats []byte, location *uuid.UUID, castID string) bool {
	var stored map[string]json.RawMessage
	var f struct {
		Profile  string    `json:"profile"`
		Location uuid.UUID `json:"location_id"`
		Cast     string    `json:"cast_id"`
	}
	return json.Unmarshal(stats, &stored) == nil && exactFields(stored[windKey], "profile", "location_id", "cast_id") && json.Unmarshal(stored[windKey], &f) == nil && f.Profile == windProfile && location != nil && f.Location == *location && f.Cast == castID && castID != ""
}

// AttackerSenses are the Blindsight and Truesight ranges a trusted record
// gives an attacker, from its pinned stat block and its own ruling.
type AttackerSenses struct{ Blindsight, Truesight int }

// ReadAttackerSenses reads the senses of the NPC attacker with the given
// properties. Only a valid ruling counts; a claim of perception is not one.
func ReadAttackerSenses(properties []byte, attacker uuid.UUID, location *uuid.UUID, pinned srd521.MonsterSenses) AttackerSenses {
	s := AttackerSenses{Blindsight: pinned.Special["blindsight"], Truesight: pinned.Special["truesight"]}
	var stored map[string]json.RawMessage
	var f struct {
		Profile    string    `json:"profile"`
		Actor      uuid.UUID `json:"actor_id"`
		Location   uuid.UUID `json:"location_id"`
		Blindsight int       `json:"blindsight_feet"`
		Truesight  int       `json:"truesight_feet"`
	}
	if json.Unmarshal(properties, &stored) == nil && exactFields(stored[sensesKey], "profile", "actor_id", "location_id", "blindsight_feet", "truesight_feet") && json.Unmarshal(stored[sensesKey], &f) == nil && f.Profile == sensesProfile && f.Actor == attacker && location != nil && f.Location == *location && f.Blindsight >= 0 && f.Truesight >= 0 {
		s.Blindsight, s.Truesight = max(s.Blindsight, f.Blindsight), max(s.Truesight, f.Truesight)
	}
	return s
}

func objectAllows(f *ObjectFacts, needs cohortNeeds) bool {
	return needs.anywhere || *f.Distance <= needs.rangeFeet && *f.Sight && f.Cover != "total"
}

// readCohortObjects offers the known objects whose ruling names the caster. ids
// narrows them; nil reads every one. Objects the area names are not tested for
// range or sight.
func readCohortObjects(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, ids []uuid.UUID, needs cohortNeeds, lock bool) ([]CohortTarget, error) {
	if pc.CurrentLocationID == nil {
		return nil, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE OF n"
	}
	rows, err := database.Query(ctx, `SELECT n.id,n.name,n.updated_at,n.properties->'`+objectKey+`',n.properties ? '`+BurningKey+`',n.properties->'`+srd521.ObjectBodyKey+`',n.properties->'`+srd521.OilCoatingKey+`' FROM npcs n WHERE n.campaign_id=$1 AND n.location_id=$2 AND n.properties ? '`+objectKey+`' AND ($3::uuid[] IS NULL OR n.id=ANY($3)) AND EXISTS(SELECT 1 FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved)) ORDER BY n.id`+locking, campaign.ID, *pc.CurrentLocationID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CohortTarget
	for rows.Next() {
		t := CohortTarget{Kind: "object"}
		var made, oil []byte
		if err := rows.Scan(&t.ID, &t.Name, &t.UpdatedAt, &t.Raw, &t.Burning, &made, &oil); err != nil {
			return nil, err
		}
		var f ObjectFacts
		if !exactFieldsWith(t.Raw, []string{"profile", "actor_ids", "location_id", "hidden", "distance_feet", "line_of_sight", "cover", "armor_class", "flammable", "attended"}, "magical", "access_preventers", "arcane_lock", "arcane_lock_suppressed_until") || json.Unmarshal(t.Raw, &f) != nil {
			continue
		}
		space := combat.Space{DistanceFeet: f.Distance, LineOfSight: f.Sight, Cover: f.Cover}
		if f.Profile != objectProfile || f.Hidden == nil || *f.Hidden || f.Location != *pc.CurrentLocationID || !slices.Contains(f.Actors, pc.ID) || f.Distance == nil || f.Sight == nil || f.Flammable == nil || f.Attended == nil || f.ArmorClass < 1 || space.Validate() != nil || !objectAllows(&f, needs) {
			continue
		}
		body, ok := readObjectBody(made)
		if !ok || body != nil && (body.HP == 0 || f.ArmorClass != srd521.ObjectArmorClass(body.MadeOf) || f.Magical == nil) {
			continue
		}
		if body != nil {
			coating, err := srd521.DecodeOilCoating(oil)
			if err != nil {
				continue
			}
			t.OilCoating = coating
		}
		t.Object, t.Distance, t.Body = &f, *f.Distance, body
		out = append(out, t)
	}
	return out, rows.Err()
}

// readCohortPlants offers known nonmagical plants within range and sight.
func readCohortPlants(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, rangeFeet int, lock bool) ([]CohortTarget, error) {
	if pc.CurrentLocationID == nil {
		return nil, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE OF n"
	}
	rows, err := database.Query(ctx, `SELECT n.id,n.name,n.updated_at,n.properties->'`+plantKey+`' FROM npcs n WHERE n.campaign_id=$1 AND n.location_id=$2 AND n.properties ? '`+plantKey+`' AND NOT n.properties ? '`+WitheredKey+`' AND EXISTS(SELECT 1 FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved)) ORDER BY n.id`+locking, campaign.ID, *pc.CurrentLocationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CohortTarget
	for rows.Next() {
		t := CohortTarget{Kind: "plant"}
		if err := rows.Scan(&t.ID, &t.Name, &t.UpdatedAt, &t.Raw); err != nil {
			return nil, err
		}
		var f PlantFacts
		if !exactFields(t.Raw, "profile", "actor_ids", "location_id", "hidden", "distance_feet", "line_of_sight", "cover", "magical") || json.Unmarshal(t.Raw, &f) != nil {
			continue
		}
		space := combat.Space{DistanceFeet: f.Distance, LineOfSight: f.Sight, Cover: f.Cover}
		if f.Profile != plantProfile || f.Hidden == nil || *f.Hidden || f.Location != *pc.CurrentLocationID || !slices.Contains(f.Actors, pc.ID) || f.Magical == nil || *f.Magical || space.Validate() != nil || *f.Distance > rangeFeet || !*f.Sight || f.Cover == "total" {
			continue
		}
		t.Distance = *f.Distance
		out = append(out, t)
	}
	return out, rows.Err()
}

// attachDefense reads one creature's trusted defense; false means it has no
// valid one.
func attachDefense(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, t *CohortTarget, lock bool) (bool, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	var raw, target []byte
	if err := database.QueryRow(ctx, `SELECT properties->'`+defenseKey+`',properties->'srd521_target' FROM npcs WHERE id=$1 AND campaign_id=$2`+locking, t.ID, campaignID).Scan(&raw, &target); err != nil {
		return false, err
	}
	d, ok := ParseSpellDefense(raw)
	if ok && withStatBlock(d, target) != nil {
		d, ok = nil, false
	}
	if len(raw) == 0 {
		ruled, err := readRuledSpellFacts(ctx, database, campaignID, uuid.Nil)
		if err != nil {
			return false, err
		}
		if f, found := ruled[t.ID]; found {
			d, ok = &f.defense, true
		}
	}
	if ok {
		kind, err := MagicCreatureType(ctx, database, campaignID, t.ID, d.Type)
		if err != nil {
			return false, err
		}
		applyMagicalDefenseType(d, kind)
	}
	t.Defense = d
	return ok, nil
}

// withDefense keeps the creatures that have a valid trusted defense, and
// every other kind of target.
func withDefense(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, targets []CohortTarget, lock bool) ([]CohortTarget, error) {
	out := make([]CohortTarget, 0, len(targets))
	for _, t := range targets {
		if t.Kind == "creature" {
			if ok, err := attachDefense(ctx, database, campaignID, &t, lock); err != nil || !ok {
				if err != nil {
					return nil, err
				}
				continue
			}
		}
		out = append(out, t)
	}
	return out, nil
}

// ScenePose names who stands where: the scene and, in a fight, each creature's
// declared position. What a ruling says about one pose says nothing about
// another. Damage, conditions and rounds leave it alone.
func ScenePose(location *uuid.UUID, enc *combat.Encounter) string {
	if location == nil {
		return ""
	}
	pose := []any{*location}
	if enc != nil && enc.Status == "active" {
		pose = append(pose, enc.ID)
		for _, a := range enc.Actors {
			if a.Height > 0 {
				pose = append(pose, a.ID, a.Height)
			}
			if a.Player {
				continue
			}
			pose = append(pose, a.ID)
			if s := enc.HomeSpace(a.ID); s != nil {
				pose = append(pose, s.DistanceFeet, s.LineOfSight, s.Cover)
			}
		}
	}
	raw, err := json.Marshal(pose)
	if err != nil {
		return ""
	}
	// What was ruled for a spell cast from another space says nothing about one cast
	// from here.
	return fmt.Sprintf("scene-pose-v1:%x", sha256.Sum256(raw)) + castFromMark(enc.CastsFrom())
}

// Stands reports a ruling whose creatures are still where they stood when it
// was made.
func (r AreaRuling) Stands(location *uuid.UUID, enc *combat.Encounter) bool {
	return r.Pose == "" || r.Pose == ScenePose(location, enc)
}

// areaCreatures are the caster and every living creature of its scene that a
// spell's area can hold.
func areaCreatures(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, lock bool) ([]CohortTarget, error) {
	needs := cohortNeeds{anywhere: true}
	characters, err := readCohortCharacters(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return nil, err
	}
	creatures, err := readCohortCreatures(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return nil, err
	}
	return slices.Concat([]CohortTarget{{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}}, living(characters), creatures), nil
}

// readCohortArea resolves the caster's ruled area: every creature and object it
// names that is known, in the caster's scene and still alive. A dead creature
// is skipped; anything else it can't resolve, or a creature that lacks the
// defense the spell reads, makes the whole area unusable, since sparing it
// would be a guess. reason is empty when the area is usable.
func readCohortArea(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, spell srd521.CohortSpell, slot int, needDefense, lock bool) (*CohortArea, string, error) {
	area, _ := srd521.AreaSpellByID(spell.ID)
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, "", err
	}
	ruling, ok := ReadAreaRuling(pc.Stats, pc.CurrentLocationID, spell, slot)
	// A cloud starts within range, however far it has rolled since.
	ok = ok && (area.FromCaster || *ruling.Distance <= spell.RangeFeet) && !ruling.spent()
	if !ok || !ruling.Stands(pc.CurrentLocationID, enc) {
		derived, reason, err := ruledFightArea(ctx, database, campaign.ID, pc, spell, slot)
		if err != nil || reason != "" {
			return nil, reason, err
		}
		ruling = derived
	}
	if start := cmp.Or(enc.CastsFrom(), pc.ID); area.FromCaster && slices.Contains(ruling.Creatures, start) {
		return nil, unresolvedArea, nil
	}
	if spell.ID == srd521.WallOfFireSpell && ruling.Near == nil {
		return nil, "The GM has to say who stands within 10 feet of the wall's hot side.", nil
	}
	if spell.ID == srd521.ConjureElementalSpell && ruling.Near == nil {
		return nil, "The GM has to say who stands within 5 feet of the spirit.", nil
	}
	return resolveArea(ctx, database, campaign, pc, spell, ruling, enc, needDefense, lock)
}

// resolveArea is the ruling with its creatures and objects as they are now (see
// readCohortArea).
func resolveArea(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, spell srd521.CohortSpell, ruling AreaRuling, enc *combat.Encounter, needDefense, lock bool) (*CohortArea, string, error) {
	known, err := areaCreatures(ctx, database, campaign, pc, lock)
	if err != nil {
		return nil, "", err
	}
	gone := map[uuid.UUID]bool{}
	if area, _ := srd521.AreaSpellByID(spell.ID); area.User && !slices.Contains(ruling.Creatures, pc.ID) {
		ruling.Creatures = append(slices.Clone(ruling.Creatures), pc.ID)
	}
	ruled := slices.Concat(ruling.Creatures, ruling.beside())
	rows, err := database.Query(ctx, `SELECT id FROM npcs WHERE campaign_id=$1 AND id=ANY($2) AND NOT alive UNION ALL SELECT id FROM player_characters WHERE campaign_id=$1 AND id=ANY($2) AND stats#>'{srd521_death_saves,dead}'='true'::jsonb`, campaign.ID, ruled)
	if err != nil {
		return nil, "", err
	}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, "", err
		}
		gone[id] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	result := &CohortArea{Ruling: ruling}
	for n, id := range ruled {
		i := slices.IndexFunc(known, func(t CohortTarget) bool { return t.ID == id })
		switch {
		case enc != nil && enc.Status == "active" && enc.Away(id):
			// It is on another plane, out of every area here.
		case i >= 0 && !gone[id]:
			t := known[i]
			t.Cover = ruling.Cover(id)
			if t.Kind == "creature" && needDefense {
				if ok, err := attachDefense(ctx, database, campaign.ID, &t, lock); err != nil {
					return nil, "", err
				} else if !ok {
					return nil, unresolvedArea, nil
				}
				if ruling.Sleepless != nil && t.Defense.SleepUnstated {
					t.Defense.Sleeps, t.Defense.SleepUnstated = !slices.Contains(ruling.Sleepless, id), false
				}
			}
			if n < len(ruling.Creatures) {
				result.Creatures = append(result.Creatures, t)
			} else {
				result.Beside = append(result.Beside, t)
			}
		case gone[id]:
		default:
			return nil, unresolvedArea, nil
		}
	}
	if result.Objects, err = readCohortObjects(ctx, database, campaign, pc, append([]uuid.UUID{}, ruling.Objects...), cohortNeeds{anywhere: true}, lock); err != nil {
		return nil, "", err
	}
	if len(result.Objects) != len(ruling.Objects) {
		return nil, unresolvedArea, nil
	}
	// Shatter reads whether each creature is a Construct and whether each object
	// is magical; one that doesn't say would be spared or hurt by a guess.
	if area, _ := srd521.AreaSpellByID(spell.ID); area.ConstructDisadvantage || area.Objects {
		if area.ConstructDisadvantage && slices.ContainsFunc(result.Creatures, func(t CohortTarget) bool { return t.Kind == "creature" && t.Defense.Construct == nil }) {
			return nil, unresolvedArea, nil
		}
		if slices.ContainsFunc(result.Objects, func(o CohortTarget) bool { return o.Object.Magical == nil }) {
			return nil, unresolvedArea, nil
		}
	}
	return result, "", nil
}

// casterConditions are the caster's conditions: the active encounter's actor,
// or its saved ones.
func casterConditions(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter) (srd521.Conditions, error) {
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return srd521.Conditions{}, err
	}
	if encounter != nil && encounter.Status == "active" {
		for _, a := range encounter.Actors {
			if a.Player && a.ID == pc.ID {
				return a.Conditions, nil
			}
		}
	}
	return srd521.DecodeConditions(pc.Stats)
}

// instanceTargetID names one condition instance as a target.
func instanceTargetID(holder uuid.UUID, instance string) uuid.UUID {
	return uuid.NewSHA1(holder, []byte(instance))
}

// lesserTargets lists, for each creature, each instance of the chosen
// condition separately, so exactly one is chosen.
func lesserTargets(holders []CohortTarget, conditions map[uuid.UUID]srd521.Conditions, choice string) []CohortTarget {
	var out []CohortTarget
	for _, h := range holders {
		for _, i := range conditions[h.ID].Instances {
			if i.Condition != choice {
				continue
			}
			label := " (" + strings.ToUpper(choice[:1]) + choice[1:] + " from " + sourceLabel(i.Source) + ")"
			out = append(out, CohortTarget{ID: instanceTargetID(h.ID, i.ID), Holder: h.ID, Kind: "instance", Instance: i.ID, Name: h.Name, Detail: label, Raw: h.Raw, UpdatedAt: h.UpdatedAt})
		}
	}
	return out
}

func sourceLabel(source string) string {
	if i := strings.LastIndex(source, "/"); i >= 0 {
		source = source[i+1:]
	}
	return strings.ReplaceAll(source, "-", " ")
}

// prepareCircle offers a Circle spell's targets and names what blocks it. It
// handles only the spells this file owns.
func prepareCircle(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, casting *srd521.CastingBuild, slot, rangeFeet, now int, lock bool) (string, error) {
	spell, choice := plan.Spell, plan.Choice
	self := CohortTarget{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}
	conditions, err := casterConditions(ctx, database, campaign, pc)
	if err != nil {
		return "", err
	}
	sees := !conditions.Has(srd521.ConditionBlinded)
	// A priced Material component the cast needs and doesn't use up must be
	// among the caster's recorded items.
	if need, ok := srd521.OwnedComponentOf(spell.ID); ok && spell.NeedsComponents(choice) {
		if plan.Material, err = plan.costly(ctx, database, campaign.ID, pc.ID, need.ItemID, need.MinGP, lock); err != nil {
			return "", err
		}
		if plan.Material == nil {
			return fmt.Sprintf("%s needs %s you own recorded at %d GP or more; the cast doesn't use it up.", spell.Label, need.Text, need.MinGP), nil
		}
	}
	_, attacks := srd521.AttackSpellByID(spell.ID)
	area, hasArea := srd521.AreaSpellByID(spell.ID)
	ranged := cohortNeeds{rangeFeet: rangeFeet, visible: true}
	if _, strikes := srd521.StrikerOf(spell.ID); strikes {
		// The range is the weapon's or the spirit's: it attacks a creature beside it,
		// and once it is there it has no range from its caster.
		ranged.rangeFeet += weaponAttackFeet
		ranged.anywhere = choice == srd521.CohortRepeat
	}
	// Using a live Vampiric Touch or Sunbeam again needs the concentration.
	if choice == srd521.CohortRepeat {
		c := casting.Concentration
		if c == nil || c.Spell != spell.ID || c.StartedAt > now || c.ExpiresAt <= now {
			return spell.Label + " concentration is required.", nil
		}
		if a := casting.SpellCohort.Area; a != nil && a.CastID == c.ID && a.SlotLevel >= spell.Level {
			plan.RepeatSlot = a.SlotLevel
		} else {
			return spell.Label + " has no recorded slot level to use again.", nil
		}
		// Dragon's Breath exhales the type chosen at the cast, for the one
		// creature it was given to.
		if spell.ID == srd521.DragonsBreathSpell {
			if plan.BreathType = srd521.DragonsBreathLive(c, pc.ID.String(), now); plan.BreathType == "" {
				return spell.Label + " has no live breath to exhale.", nil
			}
		}
	}
	switch {
	case srd521.BeadChoice(choice):
		return prepareBead(ctx, database, campaign, pc, plan, casting, now, lock)
	case choice == srd521.HoldGlobe:
		plan.Targets = []CohortTarget{self}
		return prepareHold(pc, plan, casting, now), nil
	case srd521.GlobeUse(choice):
		return prepareGlobe(ctx, database, campaign, pc, plan, casting, now, lock)
	case srd521.MovesArea(choice):
		return prepareAreaMove(ctx, database, campaign, pc, plan, casting, now, lock)
	case choice == srd521.NextTurn:
		return prepareNextTurn(ctx, database, campaign, pc, plan, casting, now, lock)
	case spell.ID == srd521.DragonsBreathSpell && choice != srd521.CohortRepeat:
		// The recipient must be a willing character the caster can touch. It
		// uses its own later Magic action while the caster concentrates.
		allies, err := readCohortCharacters(ctx, database, campaign, pc, cohortNeeds{rangeFeet: 0, willing: true}, lock)
		if err != nil {
			return "", err
		}
		plan.Targets = append([]CohortTarget{self}, living(allies)...)
	case choice == srd521.CohortShake || choice == srd521.CohortDisperse:
		plan.Targets = []CohortTarget{self}
		c := casting.Concentration
		if c == nil || c.Spell != spell.ID || c.StartedAt > now || c.ExpiresAt <= now {
			return spell.Label + " concentration is required.", nil
		}
		if choice == srd521.CohortDisperse && !WindReaches(pc.Stats, pc.CurrentLocationID, c.ID) {
			return "No ruled strong wind reaches your " + spell.Label + ".", nil
		}
	case spell.ID == srd521.BlurSpell:
		plan.Targets = []CohortTarget{self}
	case spell.ID == srd521.MistyStepSpell:
		plan.Targets = []CohortTarget{self}
		var ok bool
		if plan.Teleport, ok = ReadTeleport(pc.Stats, pc.CurrentLocationID); !ok || !sees {
			plan.Teleport = nil
			return "Misty Step needs a ruled unoccupied space you can see within 30 feet.", nil
		}
	case spell.ID == srd521.LesserRestoration:
		found, err := readCohortCharacters(ctx, database, campaign, pc, cohortNeeds{rangeFeet: rangeFeet}, lock)
		if err != nil {
			return "", err
		}
		holders := append([]CohortTarget{self}, living(found)...)
		all := map[uuid.UUID]srd521.Conditions{}
		for _, h := range holders {
			c := conditions
			if h.ID != pc.ID {
				if c, err = srd521.DecodeConditions(h.Raw); err != nil {
					continue
				}
			}
			all[h.ID] = c
		}
		plan.Targets = lesserTargets(holders, all, choice)
	case spell.ID == srd521.BlightSpell && choice == srd521.CohortPlant:
		if sees {
			plan.Targets, err = readCohortPlants(ctx, database, campaign, pc, rangeFeet, lock)
		}
	case isAffliction(spell.ID) || spell.ID == srd521.CommandSpell || spell.ID == srd521.PhantasmalKillerSpell || srd521.IsFoeRollSpell(spell.ID):
		if plan.Metamagic.Has("twinned-spell") {
			slot = plan.Metamagic.Plan.EffectiveLevel
		}
		switch {
		case srd521.IsFoeRollSpell(spell.ID):
			plan.MaxTargets = srd521.FoeRollTargets(spell.ID, slot)
		case isAffliction(spell.ID):
			plan.MaxTargets = srd521.AfflictionTargets(spell.ID, slot)
		case spell.ID == srd521.CommandSpell:
			plan.MaxTargets = srd521.CommandTargets(slot)
		case spell.ID == srd521.PhantasmalKillerSpell:
			plan.MaxTargets = 1
		}
		var encounter *combat.Encounter
		if encounter, err = ReadEncounter(ctx, database, campaign.ID); err != nil {
			break
		}
		fight := encounter != nil && encounter.Status == "active"
		if !fight && !srd521.AfflictsOutside(spell.ID) {
			return spell.Label + " needs an active encounter: an affected creature's turns are tracked only there.", nil
		}
		if blocked := prepareHeld(pc, plan, slot, fight); blocked != "" {
			return blocked, nil
		}
		if spell.ID == srd521.ImprisonmentSpell {
			if blocked, err := prepareImprisonment(ctx, database, campaign, pc, plan, now, lock); blocked != "" || err != nil {
				return blocked, err
			}
		}
		// Divine Word reaches a creature its caster can't see.
		ranged.visible = spell.ID != srd521.DivineWordSpell
		if !sees && ranged.visible {
			break
		}
		var found []CohortTarget
		if found, err = readCohortCreatures(ctx, database, campaign, pc, ranged, lock); err != nil {
			break
		}
		if found, err = withDefense(ctx, database, campaign.ID, found, lock); err != nil {
			break
		}
		// A creature whose type is unstated is unverified and isn't offered. A
		// ruled non-Humanoid is offered alike, so the offer never discloses it.
		humanoids := spell.ID == srd521.HoldPersonSpell
		if a, ok := srd521.AfflictionByID(spell.ID); ok {
			humanoids = a.Humanoid
		}
		constructs, beasts := false, false
		if a, ok := srd521.AfflictionByID(spell.ID); ok {
			constructs, beasts = a.ConstructSucceeds, a.Beast
		}
		if plan.Held != nil {
			found = slices.DeleteFunc(found, func(t CohortTarget) bool { return !slices.Contains(plan.Held.Who, t.ID) })
		}
		// These need the creature's ruled Charisma save, and Phantasmal Force its
		// Intelligence save.
		charisma := spell.ID == srd521.BaneSpell || spell.ID == srd521.BanishmentSpell || spell.ID == srd521.DivineWordSpell
		plan.Targets = slices.DeleteFunc(found, func(t CohortTarget) bool {
			if fight && spell.ID == srd521.IrresistibleDanceSpell {
				if !encounter.Living(t.ID) {
					return true
				}
				space := encounter.SpaceOf(t.ID)
				if space == nil || space.Validate() != nil || !*space.LineOfSight || space.Cover == "total" || *space.DistanceFeet > rangeFeet {
					return true
				}
			}
			return t.Defense == nil || (humanoids && srd521.StatedValidity(t.Defense.Humanoid) == srd521.TargetUnverified) || (constructs && t.Defense.Construct == nil) || (beasts && srd521.StatedValidity(t.Defense.Beast) == srd521.TargetUnverified) || (charisma && t.Defense.Charisma == nil) || (spell.ID == srd521.PhantasmalForceSpell && t.Defense.Intelligence == nil)
		})
		if srd521.ManyTargets(spell.ID) {
			// MaxTargets above one selects a list, even when only one is offered.
			plan.MaxTargets = max(2, len(plan.Targets))
		}
	case spell.ID == srd521.AnimalFriendshipSpell:
		plan.MaxTargets = srd521.AnimalFriendshipTargets(slot)
		var encounter *combat.Encounter
		if encounter, err = ReadEncounter(ctx, database, campaign.ID); err != nil {
			break
		}
		if encounter == nil || encounter.Status != "active" {
			return "Animal Friendship needs an active encounter: a charmed creature's conditions are tracked only there.", nil
		}
		if !sees {
			break
		}
		var found []CohortTarget
		if found, err = readCohortCreatures(ctx, database, campaign, pc, ranged, lock); err != nil {
			break
		}
		if found, err = withDefense(ctx, database, campaign.ID, found, lock); err != nil {
			break
		}
		// A creature whose type is unstated is unverified and isn't offered. A
		// ruled non-Beast is offered alike, so the offer never discloses it.
		plan.Targets = slices.DeleteFunc(found, func(t CohortTarget) bool {
			return t.Defense == nil || srd521.StatedValidity(t.Defense.Beast) == srd521.TargetUnverified
		})
	case spell.ID == srd521.FreedomOfMovementSpell:
		plan.MaxTargets = srd521.FreedomOfMovementTargets(slot)
		var found []CohortTarget
		if found, err = readCohortCharacters(ctx, database, campaign, pc, cohortNeeds{rangeFeet: rangeFeet, willing: true}, lock); err != nil {
			break
		}
		plan.Targets = []CohortTarget{self}
		for _, t := range found {
			if t.HP > 0 {
				plan.Targets = append(plan.Targets, t)
			}
		}
	case spell.ID == srd521.ChainLightningSpell:
		if sees {
			if plan.Targets, err = readCohortCreatures(ctx, database, campaign, pc, ranged, lock); err != nil {
				break
			}
			// A target can be an object (PDF p. 114): a known one the caster
			// sees within range, the same way a creature is offered.
			var objects []CohortTarget
			if objects, err = readCohortObjects(ctx, database, campaign, pc, nil, ranged, lock); err != nil {
				break
			}
			plan.Targets = append(plan.Targets, objects...)
		}
		err = prepareLeaps(ctx, database, campaign, pc, plan, slot, lock)
	case attacks || srd521.CreatureSave(spell.ID) || spell.ID == srd521.MagicMissileSpell:
		if srd521.IsStrikeSpell(spell.ID) {
			plan.Strikes = srd521.StrikeCount(spell.ID, slot)
			if spell.ID == srd521.EldritchBlastSpell {
				plan.Strikes = srd521.EldritchBlastBeams(plan.Level)
			}
			plan.MaxTargets = plan.Strikes
		}
		if spell.ID == srd521.WhipStrike {
			if plan.Whip = liveWhip(pc, now); plan.Whip == nil {
				return srd521.StrikeUnmet(spell.ID, func(string) bool { return false }), nil
			}
		}
		if spell.ID == srd521.SpheresStrike {
			if plan.Spheres = liveSpheres(pc, now); plan.Spheres == nil {
				return srd521.StrikeUnmet(spell.ID, func(string) bool { return false }), nil
			}
			plan.Strikes, plan.MaxTargets = plan.Spheres.Left, plan.Spheres.Left
		}
		if spell.ID == srd521.AcidArrowSpell {
			var encounter *combat.Encounter
			if encounter, err = ReadEncounter(ctx, database, campaign.ID); err != nil {
				break
			}
			if encounter == nil || encounter.Status != "active" {
				return "Acid Arrow needs an active encounter: its second damage waits for the end of the target's next turn.", nil
			}
		}
		var found []CohortTarget
		if found, err = readCohortCreatures(ctx, database, campaign, pc, ranged, lock); err != nil {
			break
		}
		if plan.Targets, err = withDefense(ctx, database, campaign.ID, found, lock); err != nil {
			break
		}
		if spell.ID == srd521.BefuddlementSpell {
			// Its save needs the creature's Intelligence.
			plan.Targets = slices.DeleteFunc(plan.Targets, func(t CohortTarget) bool { return t.Defense == nil || t.Defense.Intelligence == nil })
		}
		if spell.ID == srd521.IceKnifeSpell {
			// The burst is a ruled area on the target: the knife needs both.
			var reason string
			if plan.Area, reason, err = readCohortArea(ctx, database, campaign, pc, spell, slot, true, lock); err != nil || plan.Area == nil {
				return reason, err
			}
			plan.Targets = slices.DeleteFunc(plan.Targets, func(t CohortTarget) bool {
				return !slices.ContainsFunc(plan.Area.Creatures, func(c CohortTarget) bool { return c.ID == t.ID })
			})
		}
		if spell.ID == srd521.ChromaticOrbSpell {
			err = prepareLeaps(ctx, database, campaign, pc, plan, slot, lock)
		}
		if slices.Contains([]string{srd521.FireBoltSpell, srd521.SorcerousBurstSpell, srd521.StarryWispSpell, srd521.EldritchBlastSpell}, spell.ID) {
			var objects []CohortTarget
			if objects, err = readCohortObjects(ctx, database, campaign, pc, nil, ranged, lock); err == nil {
				plan.Targets = append(plan.Targets, objects...)
			}
		}
		if srd521.CreatureSave(spell.ID) && !sees {
			plan.Targets = nil
		}
		if spell.ID == srd521.DisintegrateSpell {
			err = rayTargets(ctx, database, campaign, pc, plan, now, lock)
		}
		if _, strikes := srd521.StrikerOf(spell.ID); strikes {
			if reason, err := prepareStriker(ctx, database, campaign, pc, plan, casting); reason != "" || err != nil {
				return reason, err
			}
		}
		if plan.Whip != nil {
			if reason, err := whipReaches(ctx, database, campaign, pc, plan); reason != "" || err != nil {
				return reason, err
			}
		}
		if spell.ID == srd521.ViciousMockerySpell {
			contacts, err := privateMockeryTargets(ctx, database, campaign, pc, rangeFeet, lock)
			if err != nil {
				return "", err
			}
			plan.Targets = append(plan.Targets, contacts...)
		}
	case choice == srd521.HeatObject, spell.ID == srd521.HeatMetalSpell && choice == srd521.CohortRepeat && casting.SpellCohort.Area.Heat != nil:
		return prepareHeatObject(ctx, database, campaign, pc, plan, casting, now, sees, lock)
	case spell.ID == srd521.HeatMetalSpell:
		return prepareHeatMetal(ctx, database, campaign, pc, plan, casting, ranged, sees, lock)
	case choice == srd521.CalmWard:
		encounter, err := activeEncounter(ctx, database, campaign.ID)
		if err != nil || encounter == nil {
			return calmNeedsEncounter, err
		}
		plan.Targets = calmSide(encounter, self)
		plan.MaxTargets = max(2, len(plan.Targets))
	case hasArea:
		if spell.ID == srd521.ConjureAnimalsSpell && !sees {
			return packUnseen, nil
		}
		if spell.ID == srd521.CalmEmotionsSpell {
			if encounter, err := activeEncounter(ctx, database, campaign.ID); err != nil || encounter == nil {
				return calmNeedsEncounter, err
			}
		}
		if spell.ID == srd521.SlowSpell {
			encounter, err := ReadEncounter(ctx, database, campaign.ID)
			if err != nil {
				return "", err
			}
			if encounter == nil || encounter.Status != "active" {
				return "Slow needs an active encounter: its repeated saves and turn limits are tracked only there.", nil
			}
		}
		needDefense := spell.ID == srd521.PrismaticSpraySpell || area.Ability == "constitution" || area.Ability == "wisdom" || area.Ability == "strength" || area.Ability == "charisma"
		var reason string
		if plan.Area, reason, err = readCohortArea(ctx, database, campaign, pc, spell, slot, needDefense, lock); err != nil || plan.Area == nil {
			return reason, err
		}
		if spell.ID == srd521.VanishingDustID && plan.Item != nil && srd521.ChokingInTruth(plan.Item.Properties) {
			if plan.Choking, reason, err = chokingArea(ctx, database, campaign, pc, plan.Area, lock); reason != "" || err != nil {
				return reason, err
			}
		}
		if spell.ID == srd521.PrismaticSpraySpell {
			if reason, err := preparePrismatic(ctx, database, campaign.ID, pc.Stats, plan.Area, lock); reason != "" || err != nil {
				return reason, err
			}
		}
		if spell.ID == srd521.CallLightningSpell {
			if choice == srd521.CohortRepeat {
				plan.Storm = casting.SpellCohort.Area.Storm
			} else if plan.Storm, reason, err = underStorm(ctx, database, campaign.ID, pc.CurrentLocationID, plan.Area.Ruling); reason != "" || err != nil {
				return reason, err
			}
		}
		switch {
		case (restrains(spell.ID) || spell.ID == srd521.TsunamiSpell) && slices.ContainsFunc(plan.Area.Creatures, func(t CohortTarget) bool {
			return t.Kind == "creature" && t.Defense.Strength == nil
		}):
			// Entangle, Black Tentacles and Tsunami read a Strength saving throw; a creature
			// without a ruled modifier would be spared by a guess.
			return unresolvedArea, nil
		case spell.ID == srd521.ZoneOfTruthSpell && slices.ContainsFunc(plan.Area.Creatures, func(t CohortTarget) bool {
			return t.Kind == "creature" && t.Defense.Charisma == nil
		}):
			// Zone of Truth reads a Charisma saving throw; a creature without a
			// ruled modifier would be spared by a guess.
			return unresolvedArea, nil
		case spell.ID == srd521.CalmEmotionsSpell && calmUnstated(plan.Area):
			return unresolvedArea, nil
		case spell.ID == srd521.SleepSpell && slices.ContainsFunc(plan.Area.Creatures, func(t CohortTarget) bool {
			return t.Defense != nil && t.Defense.SleepUnstated && !t.Defense.ExhaustionImmune
		}):
			return "Sleep needs to know whether each creature sleeps: the initiative ruling and the stat block don't state it.", nil
		case spell.ID == srd521.SleepSpell || spell.ID == srd521.SlowSpell:
			for _, t := range plan.Area.Creatures {
				if t.Kind == "creature" {
					plan.Targets = append(plan.Targets, t)
				}
			}
			plan.MaxTargets = len(plan.Targets)
			if spell.ID == srd521.SlowSpell {
				plan.MaxTargets = min(len(plan.Targets), srd521.SlowTargets)
			}
		default:
			plan.Targets = []CohortTarget{{ID: pc.ID, Kind: "area", Name: "Ruled area: " + plan.Area.Names(), Raw: pc.Stats}}
		}
	}
	return "", err
}

type dragonBreathGrant struct {
	caster        uuid.UUID
	slot, started int
	breath        string
	dc            int
	castID        string
}

// readDragonBreathGrant finds the one live caster grant for a recipient. The
// recipient never receives spellcasting or a slot; it receives only this
// caster's repeat Magic action while that concentration remains live.
func readDragonBreathGrant(ctx context.Context, database statedb.DBTX, campaign, recipient uuid.UUID, now int, lock bool) (*dragonBreathGrant, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,stats,level,hp,max_hp,experience FROM player_characters WHERE campaign_id=$1 AND status='active' AND hp>0 AND stats#>>'{srd521,casting,concentration,spell}'=$2 AND stats#>'{srd521,casting,concentration,recipient_ids}' ? $3`+locking, campaign, srd521.DragonsBreathSpell, recipient.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found *dragonBreathGrant
	for rows.Next() {
		var raw []byte
		var level, hp, maxHP, xp int
		var caster uuid.UUID
		if err := rows.Scan(&caster, &raw, &level, &hp, &maxHP, &xp); err != nil {
			return nil, err
		}
		var envelope struct {
			Build srd521.Build `json:"srd521"`
		}
		if json.Unmarshal(raw, &envelope) != nil || envelope.Build.Casting == nil || envelope.Build.Casting.SpellCohort == nil {
			continue
		}
		c := envelope.Build.Casting.Concentration
		if c == nil || srd521.DragonsBreathLive(c, recipient.String(), now) == "" {
			continue
		}
		a := envelope.Build.Casting.SpellCohort.Area
		sheet, err := srd521.Project(raw, level, hp, maxHP, xp)
		if err != nil || a == nil || a.CastID != c.ID || a.SlotLevel < 2 || srd521.SpellSaveDC(sheet) < 1 {
			continue
		}
		candidate := &dragonBreathGrant{caster: caster, slot: a.SlotLevel, started: c.StartedAt, breath: srd521.DragonsBreathLive(c, recipient.String(), now), dc: c.SaveDCFor(srd521.DragonsBreathSpell, srd521.SpellSaveDC(sheet)), castID: c.ID}
		// Two casters can grant the same recipient a breath. The stronger cast
		// wins, then the most recent cast, then its stable UUID; this is both
		// deterministic for projection and rechecked under confirmation lock.
		if found == nil || candidate.slot > found.slot || candidate.slot == found.slot && (candidate.started > found.started || candidate.started == found.started && candidate.castID > found.castID) {
			found = candidate
		}
	}
	return found, rows.Err()
}

// A recipient need not have a casting build. Use the same actor, area and
// encounter checks as a cast, with only the live grant as its entitlement.
func prepareDragonBreathRecipient(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	preview, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	preview.Intent, preview.Modifier = intent, nil
	result := &StoredAction{Preview: preview, SelfName: pc.Name}
	if !preview.Available {
		return result, nil
	}
	preview.Available = false
	if intent.SlotLevel != 0 || intent.Ability != "" || intent.Skill != "" || pc.UserID != campaign.CreatedBy {
		preview.Reason = "Dragon's Breath repeat spends no slot and requires the recipient's own action."
		return result, nil
	}
	spell, choice, ok := srd521.ParseCohortEntry(intent.EntryID)
	if !ok || spell.ID != srd521.DragonsBreathSpell || choice != srd521.CohortRepeat {
		preview.Reason = "Choose the granted Dragon's Breath action."
		return result, nil
	}
	now, err := ReadSpellClock(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	grant, err := readDragonBreathGrant(ctx, database, campaign.ID, pc.ID, now, lock)
	if err != nil {
		return nil, err
	}
	if grant == nil {
		preview.Reason = spell.Label + " concentration is required."
		return result, nil
	}
	if grant.caster == pc.ID {
		return prepareSpellCohort(ctx, database, campaign, pc, intent, lock)
	}
	area, blocked, err := readCohortArea(ctx, database, campaign, pc, spell, 0, false, lock)
	if err != nil {
		return nil, err
	}
	if blocked != "" || area == nil {
		preview.Reason = blocked
		return result, nil
	}
	plan := &CohortPlan{Spell: spell, Choice: choice, Level: pc.Level, Area: area, RepeatSlot: grant.slot, BreathType: grant.breath, DragonBreathCastID: grant.castID, DragonBreathDC: grant.dc,
		Targets: []CohortTarget{{ID: pc.ID, Kind: "area", Name: "Ruled area: " + area.Names(), Raw: pc.Stats}}}
	result.Cohort, result.Clock = plan, now
	preview.Costs = []ActionCost{{ResourceID: "magic-action", Amount: 1}}
	preview.SourceIDs = []string{srd521.SourceID(spell.ID)}
	preview.Options = []string{fmt.Sprintf("Exhale %dd6 %s damage in a 15-foot Cone as a Magic action. Each creature makes a Dexterity save for half damage. No slot.", plan.RepeatSlot+1, plan.BreathType)}
	preview.Targets = []ActionTarget{{ID: pc.ID, Label: plan.Targets[0].Name}}
	encoded, err := json.Marshal([]any{preview.ExpectedRevision, intent, plan.DragonBreathCastID, plan.BreathType, plan.RepeatSlot, plan.DragonBreathDC, plan.Area, now})
	if err != nil {
		return nil, err
	}
	preview.ExpectedRevision = fmt.Sprintf("dragons-breath-v1:%x", sha256.Sum256(encoded))
	preview.Available, preview.Reason = true, ""
	return result, nil
}

// circleEncounterLimit names why a Circle spell can't be cast in the active
// encounter, or returns "".
func circleEncounterLimit(plan *CohortPlan, encounter *combat.Encounter, pc domain.PlayerCharacter) string {
	spell := plan.Spell
	if !srd521.IsCircleSpell(spell.ID) {
		return ""
	}
	switch {
	case plan.Choice == srd521.CohortShake && spell.ID == srd521.HypnoticPatternSpell:
		if len(encounter.HypnotizedWithin(5)) == 0 {
			return "No creature held by Hypnotic Pattern is within 5 feet of you."
		}
	case plan.Choice == srd521.CohortShake:
		if len(encounter.SleepersWithin(5)) == 0 {
			return "No sleeper is within 5 feet of you."
		}
	case spell.ID == srd521.MistyStepSpell:
		if plan.Teleport != nil {
			if _, err := plan.Teleport.Preview(encounter); err != nil {
				return err.Error()
			}
		}
	case (restrains(spell.ID) || spell.ID == srd521.CalmEmotionsSpell) && plan.Area != nil:
		// The effect is tracked for the encounter's creatures only.
		for _, c := range plan.Area.Creatures {
			if c.ID != pc.ID && !slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.ID == c.ID }) {
				return "The ruled area names a creature this encounter doesn't track; its effect needs a GM ruling."
			}
		}
	case plan.Area != nil:
		// A Cone or Line starts at the caster, so a creature it names can't be
		// farther than its length.
		if area, _ := srd521.AreaSpellByID(spell.ID); area.FromCaster {
			for _, c := range plan.Area.Creatures {
				// Each foe's own declared distance from the caster.
				if encounter.IsFoe(c.ID) && (encounter.DistanceTo(c.ID) < 0 || encounter.DistanceTo(c.ID) > *plan.Area.Ruling.Size) {
					return "The ruled area no longer reaches the foe at the encounter's distance; it needs a GM ruling."
				}
			}
		}
	}
	return ""
}

// circleExcluded reports a target a Circle spell can't use in the active
// encounter. The encounter's declared distance, sight and cover replace the
// scene ruling for its other creature.
func circleExcluded(plan *CohortPlan, encounter *combat.Encounter, pc domain.PlayerCharacter, t CohortTarget, other bool) bool {
	spell := plan.Spell
	_, attacks := srd521.AttackSpellByID(spell.ID)
	if t.HearingNPC != uuid.Nil {
		space := encounter.SpaceOf(t.HearingNPC)
		return spell.ID != srd521.ViciousMockerySpell || !encounter.Living(t.HearingNPC) || space == nil || space.Validate() != nil || space.Cover == "total" || *space.DistanceFeet > 60
	}
	switch {
	case plan.Globe != nil || plan.Choice == srd521.HoldGlobe:
		return false // Read from the encounter: the caster, or an ally beside it.
	case plan.Heat != nil:
		return false // The storyteller says who is in contact with the object.
	case plan.Choice == srd521.CohortShake || plan.Choice == srd521.CohortDisperse || srd521.Compels(plan.Choice):
		return t.ID != pc.ID
	case plan.Choice == srd521.CalmWard:
		return false // Read from the encounter: the caster and its allies.
	case spell.ID == srd521.LesserRestoration:
		return t.Holder != pc.ID
	case spell.ID == srd521.DivineWordSpell || (spell.ID == srd521.HeatMetalSpell && plan.Choice == srd521.CohortRepeat):
		// Range decides; only the word needs a clear path, and neither sight.
		s := encounter.SpaceOf(t.ID)
		return !other || s == nil || s.Validate() != nil || *s.DistanceFeet > srd521.CohortRange(spell, 0) || (spell.ID == srd521.DivineWordSpell && s.Cover == "total")
	case attacks || srd521.CreatureSave(spell.ID) || spell.ID == srd521.MagicMissileSpell || spell.ID == srd521.AnimalFriendshipSpell || spell.ID == srd521.ChainLightningSpell || isAffliction(spell.ID) || spell.ID == srd521.CommandSpell || spell.ID == srd521.PhantasmalKillerSpell || srd521.IsFoeRollSpell(spell.ID) || spell.ID == srd521.HeatMetalSpell:
		if t.Kind != "creature" {
			return false
		}
		// Each foe's own declared distance, sight and cover.
		s := encounter.SpaceOf(t.ID)
		if !other || s == nil || s.Validate() != nil || !*s.LineOfSight || s.Cover == "total" || encounter.Unseen(t.ID) {
			return true
		}
		if _, strikes := srd521.StrikerOf(spell.ID); strikes {
			return plan.Choice != srd521.CohortRepeat && *s.DistanceFeet > srd521.CohortRange(spell, 0)+weaponAttackFeet
		}
		return *s.DistanceFeet > srd521.CohortRange(spell, 0) && plan.touchedBy(encounter, t.ID) == nil
	case spell.ID == srd521.SleepSpell || spell.ID == srd521.SlowSpell:
		return !other
	case t.Kind == "area":
		return false
	}
	return t.ID != pc.ID
}

// CreatureFacts are a known creature's trusted facts, read where its
// turn-based saves resolve.
type CreatureFacts struct {
	ID      uuid.UUID
	Name    string
	HP      int
	Dex     int
	Defense *SpellDefense
	// Properties are its saved properties, for the senses an attacker has.
	Properties []byte
}

// ReadCreatureFacts reads an NPC whose spell-target ruling names the caster.
// It returns nil for one that is missing, not ruled for this caster or dead.
// Defense is nil when its ruling is missing or invalid.
func ReadCreatureFacts(ctx context.Context, database statedb.DBTX, campaignID, id, caster uuid.UUID, location *uuid.UUID, lock bool) (*CreatureFacts, error) {
	return FightFacts(ctx, database, campaignID, id, caster, location, lock, nil)
}

// FightFacts is ReadCreatureFacts during an action in fight, which isn't stored yet
// when the action starts it.
func FightFacts(ctx context.Context, database statedb.DBTX, campaignID, id, caster uuid.UUID, location *uuid.UUID, lock bool, fight *combat.Encounter) (*CreatureFacts, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	f := &CreatureFacts{ID: id}
	var alive bool
	var ruling, defense, target []byte
	err := database.QueryRow(ctx, `SELECT name,COALESCE(hp,0),alive,properties->'`+spellTargetKey+`',properties->'`+defenseKey+`',properties,properties->'srd521_target' FROM npcs WHERE id=$1 AND campaign_id=$2`+locking, id, campaignID).Scan(&f.Name, &f.HP, &alive, &ruling, &defense, &f.Properties, &target)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	var ruled *ruledSpellFacts
	if len(ruling) == 0 || len(defense) == 0 {
		all, err := ruledSpellFactsIn(ctx, database, campaignID, caster, fight)
		if err != nil {
			return nil, err
		}
		if r, found := all[id]; found {
			ruled = &r
		}
	}
	if ruled != nil && len(ruling) == 0 {
		ruling = ruled.target
	}
	facts, ok := parseSpellTarget(ruling, caster, location, true)
	if !alive || f.HP <= 0 || !ok {
		return nil, nil
	}
	f.Dex = facts.DexSave
	d, ok := ParseSpellDefense(defense)
	ok = ok && withStatBlock(d, target) == nil
	if ruled != nil {
		// The creature's target facts come from the encounter too.
		if len(target) == 0 {
			if f.Properties, err = withTargetFacts(f.Properties, ruled.profile); err != nil {
				return nil, err
			}
		}
		if len(defense) == 0 {
			d, ok = &ruled.defense, true
		}
	}
	if ok {
		kind, err := MagicCreatureType(ctx, database, campaignID, id, d.Type)
		if err != nil {
			return nil, err
		}
		applyMagicalDefenseType(d, kind)
		f.Defense = d
	}
	return f, nil
}

// restrains reports an area spell that Restrains on a failed Strength save and
// tracks the escape: Entangle and Black Tentacles.
func restrains(id string) bool {
	return id == srd521.EntangleSpell || id == srd521.BlackTentaclesSpell
}

// isAffliction reports a spell that gives a condition to creatures the caster
// picks one by one, such as Blindness/Deafness, Hold Person and the charms. Sleep
// picks them in an area.
func isAffliction(id string) bool {
	_, ok := srd521.AfflictionByID(id)
	return ok && id != srd521.SleepSpell
}

const (
	spellChainKey     = "srd521_spell_chain"
	spellChainProfile = "spell-chain-v1"
)

// ReadChainLinks reads the caster's trusted ruling of who stands within 30
// feet of whom, which Chain Lightning (of the first target) and Chromatic Orb
// (of the prior target) read. A ruling that is missing, unknown, from another
// scene or not exactly this shape is none. Every creature names the others
// within 30 feet of it; a creature never names itself.
func ReadChainLinks(stats []byte, location *uuid.UUID) map[uuid.UUID][]uuid.UUID {
	var stored map[string]json.RawMessage
	var f struct {
		Profile  string                    `json:"profile"`
		Location uuid.UUID                 `json:"location_id"`
		Links    map[uuid.UUID][]uuid.UUID `json:"links"`
	}
	if location == nil || json.Unmarshal(stats, &stored) != nil || !exactFields(stored[spellChainKey], "profile", "location_id", "links") || json.Unmarshal(stored[spellChainKey], &f) != nil {
		return nil
	}
	if f.Profile != spellChainProfile || f.Location != *location {
		return nil
	}
	for id, near := range f.Links {
		if slices.Contains(near, id) {
			return nil
		}
		seen := map[uuid.UUID]bool{}
		for _, n := range near {
			if seen[n] {
				return nil
			}
			seen[n] = true
		}
	}
	return f.Links
}

// WebFireRuling is a trusted ruling that fire reaches one 5-foot Cube of the
// caster's live Web, and who is in that Cube. The model can't write it.
type WebFireRuling struct {
	Profile   string      `json:"profile"`
	Location  uuid.UUID   `json:"location_id"`
	Cast      string      `json:"cast_id"`
	Cube      string      `json:"cube_id"`
	Creatures []uuid.UUID `json:"creatures"`
}

// ReadWebFire reads the fire ruled in the caster's live Web.
func ReadWebFire(stats []byte, location *uuid.UUID, castID string) (WebFireRuling, bool) {
	var stored map[string]json.RawMessage
	var f WebFireRuling
	ok := json.Unmarshal(stats, &stored) == nil && exactFields(stored[webFireKey], "profile", "location_id", "cast_id", "cube_id", "creatures") &&
		json.Unmarshal(stored[webFireKey], &f) == nil && f.Profile == webFireProfile && location != nil && f.Location == *location && f.Cast == castID && castID != "" && f.Cube != ""
	return f, ok
}

// chokingArea is whom a Dust of Sneezing and Choking reaches that its user takes for a Dust
// of Disappearance, whose area is seen. Outside a fight that is all the company, when nobody
// in it is farther than 30 feet away.
func chokingArea(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, seen *CohortArea, lock bool) (*CohortArea, string, error) {
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, "", err
	}
	spell, _ := srd521.CohortSpellByID(srd521.ChokingDustID)
	area, _ := spell.Area()
	ruling := seen.Ruling
	if enc != nil && enc.Status == "active" {
		ruling, _, _ = strikeAround(pc, enc, spell, 0)
	} else if company, ok := readCompany(pc.Stats, pc.CurrentLocationID, enc); ok {
		ruling.Creatures = slices.Clone(ruling.Creatures)
		for id, c := range company.Creatures {
			if c.Distance <= area.SizeFeet && !slices.Contains(ruling.Creatures, id) {
				ruling.Creatures = append(ruling.Creatures, id)
			}
		}
		slices.SortFunc(ruling.Creatures, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	}
	return resolveArea(ctx, database, campaign, pc, spell, ruling, enc, true, lock)
}
