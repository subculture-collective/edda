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
