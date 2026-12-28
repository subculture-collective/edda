//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Light, chosen as a class cantrip, lights an object the caster carries, in a
// fight as well as outside one.
func TestIntegrationClassLight(t *testing.T) {
	e := newCircleEnv(t, "Class Light")
	e.entitle(srd521.LightSpell)
	e.give(e.mira, "Staff", 1, `{}`)
	staff := uuid.MustParse(e.scalar(`SELECT id::text FROM items WHERE campaign_id=$1 AND name='Staff'`, e.campaign))
	e.exec(`UPDATE items SET item_type='weapon' WHERE id=$1`, staff)
	rival := startWaveEncounter(t, e, false)
	e.rule(game.SceneLightKey, map[string]any{"profile": "scene-light-v1", "location_id": e.location, "light": map[string]string{e.mira.String(): "dark", rival.String(): "dark"}})
	if p := e.prepare(e.spell("light:blue", 0)); !p.Available || !strings.Contains(p.Options[0], "Light (class cantrip)") || p.CostStatus != "encounter" {
		t.Fatalf("Light: %+v", p)
	}
	e.confirm(e.request(e.spell("light:blue", 0), staff))
	enc := e.encounter()
	if enc.Budget.Action || enc.Budget.SpellSlotSpent || enc.Budget.LeveledCast {
		t.Fatalf("budget: %+v", enc.Budget)
	}
	if enc.Light == nil || enc.Light.Levels[rival] != combat.LightBright || enc.Light.Levels[e.mira] != combat.LightBright {
		t.Fatalf("scene light: %+v", enc.Light)
	}
	if light := e.sheetOf(e.mira).Light; light == nil || light.ItemID != staff.String() || light.Color != "blue" {
		t.Fatalf("sheet: %+v", light)
	}
	// The action is spent; dismissing it costs nothing.
	e.unavailable("light:red", 0, "")
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.DismissLight}))
	if light := e.sheetOf(e.mira).Light; light != nil {
		t.Fatalf("dismissed: %+v", light)
	}
}

// A Wizard's record holds no focus of its own: the spellbook or Arcane Focus in
// hand supplies Light's Material component, as it does for every other spell.
func TestIntegrationWizardLightThroughAHeldFocus(t *testing.T) {
	s := newSceneTable(t, "wizard", 4, false, map[string]int{"near": 5})
	s.hold(srd521.LightSpell)
	staff := s.item("Pole", `{}`, false)
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, s.actor)
	light := castIntent("light:blue", 0)
	s.refused(light, "hold your Arcane Focus or your spellbook, or carry a Component Pouch first")
	s.exec(`UPDATE items SET equipped=true WHERE player_character_id=$1 AND properties->>'srd521_id'='spellbook'`, s.actor)
	request, result := s.races(s.request(s.previewIntent(light), staff))
	s.replays(request, result)
	if saved := s.savedBuild().Casting; saved.Focus || saved.Light == nil || saved.Light.ItemID != staff.String() || saved.Light.Color != "blue" {
		t.Fatalf("saved: %+v", saved)
	}
}
