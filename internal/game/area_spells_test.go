package game

import (
	"encoding/json"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestSpellDefenseHumanoidIsOptionalAndNeverGuessed(t *testing.T) {
	const base = `"profile":"spell-defense-v1","armor_class":14,"constitution_save_modifier":2,"wisdom_save_modifier":1,"plant":false,"sleeps":true,"exhaustion_immune":false`
	for name, c := range map[string]struct {
		raw      string
		ok       bool
		humanoid bool
	}{
		"no type stated":  {`{` + base + `}`, true, false},
		"stated Humanoid": {`{` + base + `,"humanoid":true}`, true, true},
		"stated other":    {`{` + base + `,"humanoid":false}`, true, false},
		"null type":       {`{` + base + `,"humanoid":null}`, false, false},
		"unknown field":   {`{` + base + `,"undead":true}`, false, false},
		"wrong profile":   {`{"profile":"spell-defense-v2",` + base[len(`"profile":"spell-defense-v1",`):] + `,"humanoid":true}`, false, false},
	} {
		d, ok := ParseSpellDefense([]byte(c.raw))
		if ok != c.ok || (ok && (d.Humanoid != nil && *d.Humanoid) != c.humanoid) || (ok && name == "no type stated" && srd521.StatedValidity(d.Humanoid) != srd521.TargetUnverified) || (ok && name == "stated other" && srd521.StatedValidity(d.Humanoid) != srd521.TargetInvalid) {
			t.Errorf("%s: ok=%t %+v", name, ok, d)
		}
	}
}

func TestWebRulingStatesItsAnchor(t *testing.T) {
	location := uuid.New()
	spell, _ := srd521.CohortSpellByID(srd521.WebSpell)
	ruling := func(anchor string) []byte {
		fields := map[string]any{"profile": "spell-area-v1", "location_id": location, "hidden": false, "distance_feet": 40, "clear_path": true, "size_feet": 20, "creature_ids": []uuid.UUID{}, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}}
		if anchor != "" {
			fields["anchor"] = anchor
		}
		raw, _ := json.Marshal(map[string]any{spellAreasKey: map[string]any{srd521.WebSpell: fields}})
		return raw
	}
	for _, anchor := range []string{srd521.WebAnchored, srd521.WebSurface, srd521.WebUnanchored} {
		if r, ok := ReadAreaRuling(ruling(anchor), &location, spell, 2); !ok || r.Anchor != anchor {
			t.Errorf("%s: %+v %t", anchor, r, ok)
		}
	}
	for _, anchor := range []string{"", "tied", "ANCHORED"} {
		if _, ok := ReadAreaRuling(ruling(anchor), &location, spell, 2); ok {
			t.Errorf("anchor %q accepted", anchor)
		}
	}
	// Another spell's ruling states no anchor, and an unexpected one is refused.
	fog, _ := srd521.CohortSpellByID(srd521.FogCloudSpell)
	raw, _ := json.Marshal(map[string]any{spellAreasKey: map[string]any{srd521.FogCloudSpell: map[string]any{"profile": "spell-area-v1", "location_id": location, "hidden": false, "distance_feet": 40, "clear_path": true, "size_feet": 20, "creature_ids": []uuid.UUID{}, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}, "anchor": "anchored"}}})
	if _, ok := ReadAreaRuling(raw, &location, fog, 1); ok {
		t.Error("Fog Cloud takes no anchor")
	}
}
