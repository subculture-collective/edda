package srd521

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"
)

// Astral Projection sends the astral bodies of its caster and of willing creatures to the
// Astral Plane, while their own bodies lie in suspended animation (SRD 5.2.1 PDF pp. 111-112;
// adapted, see Attribution). A creature's record is about its astral form while it has one,
// and AstralForm.Own holds the body.
const (
	AstralProjectionSpell = "astral-projection"
	AstralProjectionLabel = "Astral Projection"

	// AstralPlane is where the astral bodies go.
	AstralPlane = "Astral Plane"

	astralCompany = 8
	astralFeet    = 10

	// JacinthID and SilverBarID are what the spell consumes for each of its targets.
	JacinthID      = "jacinth"
	JacinthMinGP   = 1000
	SilverBarID    = "silver-bar"
	SilverBarMinGP = 100

	// StoryHome ends the spell for all its targets.
	StoryHome = "end-for-all"

	// AstralFormKey is, on a creature, the body that its astral form left.
	AstralFormKey = "srd521_astral_form"
)

var astralSpells = []StorySpell{
	{CohortSpell: CohortSpell{ID: AstralProjectionSpell, Label: AstralProjectionLabel, Level: 9, Casting: CastingHour, RangeFeet: astralFeet, Somatic: true, MaterialText: "for each target a jacinth worth 1,000+ GP and a silver bar worth 100+ GP, consumed", Costly: true}, Dispelled: true,
		Effect: "The astral bodies of the caster and up to eight willing creatures within 10 feet go to the Astral Plane. Their own bodies stay behind Unconscious, in suspended animation. An astral form is like its body, with the same statistics and possessions, and with a silvery cord that fades from view after 1 foot. What happens to the form doesn't happen to the body, or the other way round. When a form leaves the Astral Plane, its body and possessions follow the cord, and the creature is in its body again where it arrives. The spell ends for a creature whose form or body drops to 0 Hit Points: it wakes in its body. Both die if something says that it cuts the cord."},
}

// IsAstral reports a plane that is the Astral Plane, by either of its names.
func IsAstral(plane string) bool {
	return SamePlane(plane, AstralPlane) || SamePlane(plane, "Astral Sea")
}

// Reaches reports whether a trip that starts on the plane here can end on plane.
func (t Trip) Reaches(here, plane string) bool {
	return SamePlane(here, plane) != t.Planes && (t.Plane == "" || IsAstral(plane))
}

// AstralForm is what a creature whose astral body is out knows of its own body.
type AstralForm struct {
	CastID string `json:"cast_id"`
	Caster string `json:"caster_id"`
	// Location and Place are where the body lies, and Since when the form left it.
	Location string `json:"location_id"`
	Place    string `json:"place"`
	Since    int    `json:"since"`
	// Own is the body. Items are the records of what it has on it.
	Own   OwnBody         `json:"own"`
	Items json.RawMessage `json:"items,omitempty"`
	// Cut says that the silver cord is cut, and Down that the body dropped to 0 Hit Points.
	Cut  bool `json:"cut,omitempty"`
	Down bool `json:"down,omitempty"`
}

// AstralOf is the astral form that a creature with these stats or properties is in, or nil.
func AstralOf(stored []byte) *AstralForm {
	var s struct {
		Form *AstralForm `json:"srd521_astral_form"`
	}
	if json.Unmarshal(stored, &s) != nil {
		return nil
	}
	return s.Form
}

// EnterAstral gives a character's stats an astral form that is like its body, which has hp of
// maxHP Hit Points.
func EnterAstral(stats []byte, form AstralForm, hp, maxHP int) ([]byte, error) {
	body, err := readBody(stats)
	if err != nil {
		return nil, err
	}
	if body.build["host"] != nil || len(body.stats[AstralFormKey]) > 0 {
		return nil, fmt.Errorf("the character isn't in its own body")
	}
	b := readBuild(stats)
	form.Own = OwnBody{HP: hp, MaxHP: maxHP, HitDice: b.HitDice, Armor: b.Armor, Shield: b.Shield, Keys: bodyRecords(body.stats)}
	if body.stats[AstralFormKey], err = json.Marshal(form); err != nil {
		return nil, err
	}
	return json.Marshal(body.stats)
}

// LeaveAstral ends a character's astral form at the time now. It returns the stats of the body
// as it was left.
func LeaveAstral(stats []byte, now int) ([]byte, *AstralForm, error) {
	form := AstralOf(stats)
	if form == nil {
		return nil, nil, fmt.Errorf("the character has no astral form")
	}
	body, err := readBody(stats)
	if err != nil {
		return nil, nil, err
	}
	delete(body.stats, AstralFormKey)
	delete(body.stats, DeathRecordKey)
	body.restore(form.Own.Keys, now)
	// A shape that the form took is the form's.
	if raw := body.build["features"]; len(raw) > 0 {
		var features map[string]json.RawMessage
		if err := json.Unmarshal(raw, &features); err != nil {
			return nil, nil, fmt.Errorf("read the character's features: %w", err)
		}
		if len(features["wild_shape"]) > 0 {
			delete(features, "wild_shape")
			if body.build["features"], err = json.Marshal(features); err != nil {
				return nil, nil, err
			}
		}
	}
	out, err := body.wear(nil, form.Own.HitDice, form.Own.Armor, form.Own.Shield)
	return out, form, err
}

// InWildShape reports a character's stats that have it in a form of its own Wild Shape.
func InWildShape(stats []byte, now int) bool { return ActiveWildShape(readBuild(stats), now) != nil }

// EnterAstralCreature gives the properties of a creature other than a character an astral
// form. hp are the Hit Points of its body, or 0 when nobody has said how many it has.
func EnterAstralCreature(properties []byte, form AstralForm, hp int) ([]byte, error) {
	stored, err := readProperties(properties)
	if err != nil {
		return nil, err
	}
	if len(stored[AstralFormKey]) > 0 {
		return nil, fmt.Errorf("the creature has an astral form already")
	}
	form.Own = OwnBody{HP: hp, Keys: bodyRecords(stored)}
	if stored[AstralFormKey], err = json.Marshal(form); err != nil {
		return nil, err
	}
	return json.Marshal(stored)
}

// LeaveAstralCreature ends a creature's astral form. It returns the properties of the body as
// it was left.
func LeaveAstralCreature(properties []byte, now int) ([]byte, *AstralForm, error) {
	form := AstralOf(properties)
	stored, err := readProperties(properties)
	if err != nil || form == nil {
		return nil, nil, fmt.Errorf("the creature has no astral form")
	}
	delete(stored, AstralFormKey)
	delete(stored, DeathRecordKey)
	(&storedBody{stats: stored}).restore(form.Own.Keys, now)
	out, err := json.Marshal(stored)
	return out, form, err
}

func readProperties(properties []byte) (map[string]json.RawMessage, error) {
	stored := map[string]json.RawMessage{}
	if len(properties) > 0 {
		if err := json.Unmarshal(properties, &stored); err != nil {
			return nil, fmt.Errorf("read the creature: %w", err)
		}
	}
	return stored, nil
}

// bodyRecords are the records that go with the body whose stats these are.
func bodyRecords(stats map[string]json.RawMessage) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for _, key := range bodyKeys {
		if value := stats[key]; len(value) > 0 {
			out[key] = value
		}
	}
	return out
}

// restore puts the records of a body that waited back in the place of those of the one that
// was used. Its food and water are counted day by day, so a count that missed a midnight is
// over: it starts anew.
func (b *storedBody) restore(keys map[string]json.RawMessage, now int) {
	for _, key := range bodyKeys {
		delete(b.stats, key)
	}
	maps.Copy(b.stats, keys)
	for _, key := range []string{nutritionKey, waterKey} {
		var count struct {
			LastDay int `json:"last_day"`
		}
		if raw := b.stats[key]; len(raw) > 0 && (json.Unmarshal(raw, &count) != nil || count.LastDay < now/NutritionDaySeconds) {
			delete(b.stats, key)
		}
	}
}

// BodySpared reports a creature whose death doesn't kill it: its soul is in the body of a host,
// or this is its astral form.
func BodySpared(stats []byte) bool { return HostOf(stats) != nil || AstralOf(stats) != nil }

// ZeroHPAstral is the end of an astral form that dropped to 0 Hit Points.
const ZeroHPAstral = "astral-form-ends"

// SpareDrop is a drop to 0 Hit Points, or a death outright, as it is for a character with these
// stats: the end of its host or of its astral form, or the drop itself.
func SpareDrop(stats []byte, drop *ZeroHPReceipt) *ZeroHPReceipt {
	if host := HostOf(stats); host != nil {
		return HostDeath(drop, host.Name)
	}
	form := AstralOf(stats)
	if form == nil {
		return drop
	}
	r := *drop
	r.Event, r.Outcome, r.After = ZeroHPAstral, "", r.Before
	r.SourceIDs = []string{prefix + "damage/dropping-to-0-hit-points", SourceID(AstralProjectionSpell)}
	r.Reason = "Dropped to 0 HP: the astral form is gone, and " + AstralProjectionLabel + " ends for this character."
	return &r
}

// Spared reports a drop to 0 Hit Points of a body that isn't the character's own.
func (r *ZeroHPReceipt) Spared() bool { return r.Event == ZeroHPHost || r.Event == ZeroHPAstral }

// Note is what a character's sheet says of its astral form.
func (f *AstralForm) Note() string {
	return "Astral form: your body lies Unconscious in " + strings.TrimSpace(f.Place) + ". Leave the Astral Plane, and you are in your body again where you arrive. At 0 Hit Points you wake in it there"
}
