package srd521

import "github.com/google/uuid"

const TerrainDiscoveryRulingKey = "srd521_hallucinatory_discovery"
const TerrainDiscernedKey = "srd521_hallucinatory_discerned"
const TerrainObserve = "observe-hallucinatory-terrain"
const TerrainStudy = "study-hallucinatory-terrain"
const TerrainTouch = "touch-hallucinatory-terrain"

func IsTerrainDiscovery(kind, entry string) bool {
	return kind == TerrainObserve || kind == TerrainTouch || kind == AbilityCheck && entry == TerrainStudy
}

type TerrainDiscoveryRuling struct {
	Caster       uuid.UUID      `json:"caster_id"`
	Witness      TerrainWitness `json:"witness"`
	ObviousTouch bool           `json:"obvious_touch"`
}

func (r TerrainDiscoveryRuling) Valid() bool {
	return r.Caster != uuid.Nil && r.Caster != r.Witness.Creature && r.Witness.Valid()
}

type TerrainDiscerned struct {
	Cast   uuid.UUID `json:"cast_id"`
	Action uuid.UUID `json:"action_id"`
	End    int       `json:"ends_at"`
}
type TerrainDiscoveryReceipt struct {
	Cast        uuid.UUID     `json:"cast_id"`
	Discerned   bool          `json:"discerned"`
	Check       *CheckReceipt `json:"check,omitempty"`
	OutcomeText string        `json:"outcome_text"`
}

func TerrainOverlay(w TerrainWitness, m HallucinatoryMark) string {
	if w.Sees != nil && *w.Sees {
		return "You see a vague image of " + naturalTerrain[m.Placement.Apparent].Look + " superimposed on the real " + naturalTerrain[m.Placement.Natural].Look + "."
	}
	return "You discern this terrain's illusion; no visual overlay is currently perceived."
}
