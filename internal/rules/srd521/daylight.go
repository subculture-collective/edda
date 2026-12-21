package srd521

// Daylight (SRD 5.2.1 PDF pp. 122-123; adapted): a Magic action, V S, range 60
// feet, 1 hour, no Concentration. Sunlight fills a 60-foot-radius Sphere of
// Bright Light around a point, with Dim Light for 60 feet more, or a 60-foot
// Emanation from an object nobody wears or carries; covering the object with
// something opaque blocks it. It dispels Darkness from a spell of level 3 or
// lower that its area overlaps.
const (
	DaylightSpell   = "daylight"
	DaylightSeconds = 3600
	DaylightFeet    = 60
	// DaylightDimFeet is the Dim Light beyond the Bright Light.
	DaylightDimFeet       = 60
	DaylightDispelsAtMost = 3
)

func init() {
	paladinWave3Spells = append(paladinWave3Spells, CohortSpell{ID: DaylightSpell, Label: "Daylight", Level: 3, Casting: CastingAction, RangeFeet: 60, Somatic: true})
}

// DaylightEffect is the caster's latest live Daylight. ObjectID is empty for
// sunlight around a point.
type DaylightEffect struct {
	CastID     string `json:"cast_id"`
	LocationID string `json:"location_id"`
	ObjectID   string `json:"object_id,omitempty"`
	StartedAt  int    `json:"started_at"`
	ExpiresAt  int    `json:"expires_at"`
}

func (e *DaylightEffect) valid() bool {
	return e.CastID != "" && e.LocationID != "" && e.StartedAt >= 0 && e.ExpiresAt-e.StartedAt == DaylightSeconds
}

// Live reports whether the sunlight still shines.
func (e *DaylightEffect) Live(now int) bool {
	return e != nil && e.valid() && e.StartedAt <= now && now < e.ExpiresAt
}
