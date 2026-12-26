package srd521

import "strings"

// Plant Growth (SRD 5.2.1 PDF p. 153), adapted to Edda's positionless scenes:
// a ruling names the separate areas of normal plants in the Sphere and who
// stands in each, and the crops within half a mile.
const (
	PlantGrowthSpell = "plant-growth"
	// PlantEnrichment is the 8-hour casting; the Action casting is Overgrowth.
	PlantEnrichment = "enrichment"

	PlantGrowthRangeFeet = 150
	// PlantMoveFeet is the movement each foot through overgrown plants costs.
	PlantMoveFeet = 4
	// EnrichmentCastSeconds and EnrichmentSeconds are the 8-hour casting and
	// the 365 days it lasts, during which a plant gains from no other cast.
	EnrichmentCastSeconds = 8 * 3600
	EnrichmentSeconds     = 365 * 24 * 3600
	// EnrichedHarvest is how many times the normal food an enriched plant
	// yields.
	EnrichedHarvest = 2

	// OvergrowthKey and EnrichedKey hold the caster's overgrown areas and
	// enriched crops in its own stats.
	OvergrowthKey = "srd521_overgrowth"
	EnrichedKey   = "srd521_enriched_crops"

	// Speak with Plants' two changes to plant terrain while it is active:
	// plant Difficult Terrain becomes ordinary, or ordinary terrain with
	// plants becomes Difficult.
	PlantsPart   = "part-plants"
	PlantsTangle = "tangle-plants"
	// PlantSpeechSeconds is Speak with Plants' 10 minutes, and PlantSpeechKey
	// holds the live casting and its terrain changes in the caster's stats.
	PlantSpeechSeconds = 600
	PlantSpeechKey     = "srd521_plant_speech"
)

// PlantTerrainChoice reports a change of terrain by a live Speak with Plants.
func PlantTerrainChoice(choice string) bool { return choice == PlantsPart || choice == PlantsTangle }

// PlantSpeech is one live Speak with Plants: the ruled areas it has parted and
// tangled. Its changes end with it.
type PlantSpeech struct {
	CastID     string   `json:"cast_id"`
	LocationID string   `json:"location_id"`
	StartedAt  int      `json:"started_at"`
	ExpiresAt  int      `json:"expires_at"`
	Parted     []string `json:"parted"`
	Tangled    []string `json:"tangled"`
}

// Overgrowth is one cast's overgrown areas at one location. The areas of the
// ruling it leaves out were excluded by the caster.
type Overgrowth struct {
	CastID     string   `json:"cast_id"`
	LocationID string   `json:"location_id"`
	Areas      []string `json:"areas"`
	// Names are the areas' names, in the same order.
	Names []string `json:"names,omitempty"`
}

// Cleared is casts without the area named name at location, which was cut down or
// burned, and whether one of them had it.
func Cleared(casts []Overgrowth, location, name string) ([]Overgrowth, bool) {
	out, cleared := []Overgrowth{}, false
	for _, c := range casts {
		if c.LocationID == location && len(c.Names) == len(c.Areas) {
			left := Overgrowth{CastID: c.CastID, LocationID: c.LocationID}
			for i, id := range c.Areas {
				if strings.EqualFold(c.Names[i], name) {
					cleared = true
					continue
				}
				left.Areas, left.Names = append(left.Areas, id), append(left.Names, c.Names[i])
			}
			c = left
		}
		if len(c.Areas) > 0 {
			out = append(out, c)
		}
	}
	return out, cleared
}

// EnrichedCrop is one crop a cast enriched: its normal harvest, the harvest it
// yields until ExpiresAt, and the campaign seconds it lasts.
type EnrichedCrop struct {
	CastID        string `json:"cast_id"`
	CropID        string `json:"crop_id"`
	LocationID    string `json:"location_id"`
	Name          string `json:"name"`
	NormalPounds  int    `json:"normal_pounds"`
	HarvestPounds int    `json:"harvest_pounds"`
	StartedAt     int    `json:"started_at"`
	ExpiresAt     int    `json:"expires_at"`
}

// Enrich doubles a crop's harvest for 365 days. A crop enriched within the last
// year gains nothing: it returns false.
func Enrich(crops []EnrichedCrop, cast, crop, location, name string, pounds, now int) ([]EnrichedCrop, bool) {
	for _, c := range crops {
		if c.CropID == crop && c.ExpiresAt > now {
			return crops, false
		}
	}
	return append(crops, EnrichedCrop{CastID: cast, CropID: crop, LocationID: location, Name: name, NormalPounds: pounds, HarvestPounds: pounds * EnrichedHarvest, StartedAt: now, ExpiresAt: now + EnrichmentSeconds}), true
}
