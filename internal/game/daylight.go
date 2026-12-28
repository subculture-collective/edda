package game

import (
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

// daylightRulingKey holds the trusted account of the caster's Daylight: where
// the sunlight starts and who stands in it. The model can't write it.
const (
	daylightRulingKey = "srd521_daylight_ruling"
	daylightProfile   = "daylight-v1"
)

// DaylightRuling states a point, or an object with whether something opaque
// covers it. Bright lists the creatures within 60 feet of the origin and Dim
// those in the 60 feet beyond. DarknessOverlap says whether the sunlight's
// area overlaps the caster's own Darkness; it is nil when nobody has ruled.
type DaylightRuling struct {
	Profile         string      `json:"profile"`
	Location        uuid.UUID   `json:"location_id"`
	Hidden          *bool       `json:"hidden"`
	Distance        *int        `json:"distance_feet"`
	ClearPath       *bool       `json:"clear_path"`
	Object          *uuid.UUID  `json:"object_id,omitempty"`
	Covered         *bool       `json:"covered,omitempty"`
	Bright          []uuid.UUID `json:"bright_ids"`
	Dim             []uuid.UUID `json:"dim_ids"`
	DarknessOverlap *bool       `json:"darkness_overlap,omitempty"`
}

// covered reports an object ruled to be under something opaque.
func (r DaylightRuling) covered() bool { return r.Covered != nil && *r.Covered }

// ReadDaylightRuling reads the ruling for the caster's current scene: a clear
// path to an origin within 60 feet, each creature named once, and Covered
// stated for an object and only for an object.
func ReadDaylightRuling(stats []byte, location *uuid.UUID) (DaylightRuling, bool) {
	var r DaylightRuling
	var stored map[string]json.RawMessage
	if location == nil || json.Unmarshal(stats, &stored) != nil {
		return r, false
	}
	raw := stored[daylightRulingKey]
	if !exactFieldsWith(raw, []string{"profile", "location_id", "hidden", "distance_feet", "clear_path", "bright_ids", "dim_ids"}, "object_id", "covered", "darkness_overlap") || json.Unmarshal(raw, &r) != nil {
		return r, false
	}
	if r.Profile != daylightProfile || r.Location != *location || r.Hidden == nil || *r.Hidden || r.ClearPath == nil || !*r.ClearPath ||
		r.Distance == nil || *r.Distance < 0 || *r.Distance > srd521.DaylightFeet || (r.Object == nil) != (r.Covered == nil) {
		return r, false
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range slices.Concat(r.Bright, r.Dim) {
		if seen[id] {
			return r, false
		}
		seen[id] = true
	}
	return r, true
}

// liveDaylight is the caster's Daylight that still shines and is not blocked:
// the saved casting, in this scene, with a ruling that still describes its
// origin. An object ruled covered gives no light.
func liveDaylight(stats []byte, location *uuid.UUID, now int) (DaylightRuling, bool) {
	var env struct {
		Build srd521.Build `json:"srd521"`
	}
	if location == nil || json.Unmarshal(stats, &env) != nil || env.Build.Casting == nil || env.Build.Casting.SpellCohort == nil {
		return DaylightRuling{}, false
	}
	effect := env.Build.Casting.SpellCohort.Daylight
	if !effect.Live(now) || effect.LocationID != location.String() {
		return DaylightRuling{}, false
	}
	r, ok := ReadDaylightRuling(stats, location)
	object := ""
	if ok && r.Object != nil {
		object = r.Object.String()
	}
	if !ok || object != effect.ObjectID || r.covered() {
		return DaylightRuling{}, false
	}
	return r, true
}

// Sunlit lists the creatures that stand in the sunlight of the character's live
// Daylight: those in its Bright Light.
func Sunlit(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int) ([]uuid.UUID, error) {
	var stats []byte
	var location *uuid.UUID
	if err := database.QueryRow(ctx, `SELECT stats,current_location_id FROM player_characters WHERE id=$1 AND campaign_id=$2`, actor, campaign).Scan(&stats, &location); err != nil {
		return nil, err
	}
	r, _ := liveDaylight(stats, location, now)
	return r.Bright, nil
}

var lightOrder = []string{combat.LightDark, combat.LightDim, combat.LightBright}

// LitOn is the light at one creature's space once the caster's live Daylight,
// Flaming Sphere or Moonbeam is added to the ruled level: it only ever makes a
// space brighter.
func LitOn(stats []byte, location *uuid.UUID, now int, id uuid.UUID, level string) string {
	shed, _ := AreaLight(stats, location, now, id)
	level = brighter(shed, level)
	r, ok := liveDaylight(stats, location, now)
	switch {
	case !ok:
	case slices.Contains(r.Bright, id):
		return brighter(combat.LightBright, level)
	case slices.Contains(r.Dim, id):
		return brighter(combat.LightDim, level)
	}
	return level
}

// brighter is the brighter one of two light levels.
func brighter(a, b string) string {
	if slices.Index(lightOrder, a) > slices.Index(lightOrder, b) {
		return a
	}
	return b
}

// DaylightPlan is a prepared Daylight, or a prepared Darkness that a live
// Daylight would dispel.
type DaylightPlan struct {
	Ruling *DaylightRuling `json:"ruling,omitempty"`
	// Names are the lit creatures, Bright first.
	Bright []string `json:"bright,omitempty"`
	Dim    []string `json:"dim,omitempty"`
	// Object names the object the sunlight comes from.
	Object string `json:"object,omitempty"`
	// Darkness is the cast ID of the Darkness this casting ends, or of the
	// Darkness being cast.
	Darkness     string `json:"darkness,omitempty"`
	DarknessSlot int    `json:"darkness_slot,omitempty"`
	// Dazzles reports sunlight within 5 feet of the Robe of Eyes that its caster wears.
	Dazzles bool `json:"dazzles,omitempty"`
	// Notes are what the preview says about it.
	Notes []string `json:"notes,omitempty"`
}

// ownDarkness is the caster's live Darkness: its cast ID and the slot that
// made it. The slot is 0 when the saved casting doesn't say.
func ownDarkness(casting *srd521.CastingBuild, now int) (string, int, bool) {
	c := casting.Concentration
	if c == nil || c.Spell != srd521.DarknessSpell || c.StartedAt > now || c.ExpiresAt <= now {
		return "", 0, false
	}
	slot := 0
	if f := casting.SpellCohort; f != nil && f.Area != nil && f.Area.CastID == c.ID {
		slot = f.Area.SlotLevel
	}
	return c.ID, slot, true
}

func prepareDaylight(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, casting *srd521.CastingBuild, plan *CohortPlan, now int, lock bool) (string, error) {
	const unruled = "Daylight needs a ruled point or unattended object within 60 feet with a clear path."
	ruling, ok := ReadDaylightRuling(pc.Stats, pc.CurrentLocationID)
	if !ok {
		return unruled, nil
	}
	daylight := &DaylightPlan{Ruling: &ruling}
	if ruling.Object != nil {
		objects, err := readCohortObjects(ctx, database, campaign, pc, []uuid.UUID{*ruling.Object}, cohortNeeds{anywhere: true}, lock)
		if err != nil {
			return "", err
		}
		if len(objects) != 1 || objects[0].Distance != *ruling.Distance {
			return unruled, nil
		}
		if *objects[0].Object.Attended {
			return "Daylight can't be cast on an object that is being worn or carried.", nil
		}
		daylight.Object = objects[0].Name
	}
	needs := cohortNeeds{anywhere: true}
	characters, err := readCohortCharacters(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return "", err
	}
	creatures, err := readCohortCreatures(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return "", err
	}
	known := slices.Concat([]CohortTarget{{ID: pc.ID, Name: pc.Name + " (you)"}}, characters, creatures)
	for _, band := range []struct {
		ids   []uuid.UUID
		names *[]string
	}{{ruling.Bright, &daylight.Bright}, {ruling.Dim, &daylight.Dim}} {
		for _, id := range band.ids {
			i := slices.IndexFunc(known, func(t CohortTarget) bool { return t.ID == id })
			if i < 0 {
				return "Daylight's ruled area names a creature that isn't known here.", nil
			}
			*band.names = append(*band.names, known[i].Name)
		}
	}
	note := ""
	if cast, slot, live := ownDarkness(casting, now); live {
		switch {
		case ruling.DarknessOverlap == nil || slot == 0:
			return "Daylight needs a ruling on whether its area overlaps your Darkness.", nil
		case !*ruling.DarknessOverlap || ruling.covered():
			note = "Your Darkness is outside the sunlight and remains."
		case slot > srd521.DaylightDispelsAtMost:
			note = fmt.Sprintf("Your Darkness was cast with a level %d slot, so it remains.", slot)
		default:
			daylight.Darkness, daylight.DarknessSlot = cast, slot
			note = "Your Darkness overlaps the sunlight and is dispelled."
		}
	}
	plan.Daylight = daylight
	name := "Sunlight: " + daylight.area()
	plan.Targets = []CohortTarget{{ID: pc.ID, Kind: "area", Name: name, Raw: pc.Stats}}
	daylight.Notes = []string{name}
	if note != "" {
		daylight.Notes = append(daylight.Notes, note)
	}
	if *ruling.Distance <= srd521.RobeOfEyesFeet && srd521.WornRobeOfEyes(pc.Stats, now) != "" {
		daylight.Dazzles = true
		daylight.Notes = append(daylight.Notes, srd521.RobeOfEyesWarning(srd521.DaylightSpell))
	}
	return "", nil
}

// area says where the sunlight comes from and who is in it.
func (d *DaylightPlan) area() string {
	out := fmt.Sprintf("a point %d feet away", *d.Ruling.Distance)
	if d.Object != "" {
		out = fmt.Sprintf("%s, %d feet away", d.Object, *d.Ruling.Distance)
	}
	if d.Ruling.covered() {
		return out + "; it is covered, so no light gets out"
	}
	names := func(in []string) string {
		if len(in) == 0 {
			return "nobody"
		}
		return strings.Join(in, ", ")
	}
	return out + fmt.Sprintf("; Bright Light: %s; Dim Light: %s", names(d.Bright), names(d.Dim))
}

// Outcome is the receipt's account of the casting.
func (d *DaylightPlan) Outcome() string {
	return fmt.Sprintf("sunlight shines for 1 hour, Bright Light in a %d-foot radius and Dim Light %d feet beyond, from %s", srd521.DaylightFeet, srd521.DaylightDimFeet, d.area())
}

// prepareDarknessInDaylight reads what a live Daylight does to a new Darkness.
// Sunlight dispels Darkness of level 3 or lower that it overlaps.
func prepareDarknessInDaylight(pc domain.PlayerCharacter, plan *CohortPlan, slot, now int) string {
	ruling, live := liveDaylight(pc.Stats, pc.CurrentLocationID, now)
	switch {
	case !live || slot > srd521.DaylightDispelsAtMost:
	case ruling.DarknessOverlap == nil:
		return "Darkness needs a ruling on whether your Daylight overlaps it."
	case *ruling.DarknessOverlap:
		plan.Daylight = &DaylightPlan{DarknessSlot: slot, Notes: []string{"Your Daylight overlaps this Darkness and dispels it at once."}}
	}
	return ""
}
