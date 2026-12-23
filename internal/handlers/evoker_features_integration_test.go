//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// powerDice rolls one face on every d20 and another on every other die.
type powerDice struct{ d20, other int }

func (d powerDice) Intn(n int) int {
	if n == 20 {
		return d.d20 - 1
	}
	return min(d.other, n) - 1
}

func (s sceneTable) rolls(request engine.PreparedAction, dice powerDice) (*engine.TurnResult, srd521.CohortCastReceipt) {
	s.t.Helper()
	e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(dice))
	s.must(err)
	result, err := e.ConfirmAction(context.Background(), s.campaign, request)
	s.must(err)
	return result, receiptAs[srd521.CohortCastReceipt](s.t, result)
}

// inside has the owner put these creatures in the spell's area.
func (s sceneTable) inside(entry string, slot int, names ...string) {
	s.t.Helper()
	form := s.form(game.SceneFormSubject(s.previewIntent(castIntent(entry, slot)).Intent))
	s.must(s.answer(form, game.SceneAnswers{"inside": names}))
}

func (s sceneTable) features() (f srd521.FeatureFixture, hp int) {
	s.t.Helper()
	var raw []byte
	s.must(testPool.QueryRow(s.t.Context(), `SELECT stats#>'{srd521,features}',hp FROM player_characters WHERE id=$1`, s.actor).Scan(&raw, &hp))
	s.must(json.Unmarshal(raw, &f))
	return f, hp
}

// An Evoker shapes a Fireball around a creature it can see in a fight: the
// creature takes nothing, and the others take the whole of it.
func TestIntegrationEvokerSculptsASpell(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, true, map[string]int{"Bones": 20, "Rattle": 25})
	bones, rattle := s.names["Bones"], s.names["Rattle"]
	for _, id := range []string{"fireball", "sunbeam", "magic-missile"} {
		s.hold(id)
	}
	s.fight(bones)
	full := s.hp(rattle)
	intelligence := s.sheet().Abilities["intelligence"].Modifier.Value
	s.inside("fireball", 4, "Bones", "Rattle")

	p := s.previewIntent(castIntent("fireball", 4))
	if !p.Available || p.Evoker == nil || p.Evoker.Sculpt == nil || p.Evoker.Sculpt.Limit != 5 || len(p.Evoker.Sculpt.Targets) != 2 || !strings.Contains(p.Evoker.Overchannel, "free") {
		t.Fatalf("offer: %+v %+v", p, p.Evoker)
	}
	if missile := s.previewIntent(castIntent("magic-missile", 1)); missile.Evoker == nil || missile.Evoker.Sculpt != nil {
		t.Fatalf("Magic Missile has no save to sculpt: %+v", missile.Evoker)
	}
	for entry, want := range map[string]string{
		"fireball+sculpt-spells":                                 "Choose the creatures",
		"fireball+sculpt-spells=" + uuid.NewString():             "other creatures you can see",
		"fireball+sculpt-spells=" + s.actor.String():             "other creatures you can see",
		"magic-missile+sculpt-spells=" + rattle.String():         "saving throw",
		"fireball+overchannel":                                   "",
		"fireball+sculpt-spells=" + rattle.String():              "",
		"fireball+sculpt-spells=" + rattle.String() + "+unknown": "",
	} {
		id, _, _ := strings.Cut(entry, "+")
		slot := map[string]int{"fireball": 4, "magic-missile": 1}[id]
		if strings.HasSuffix(entry, "+unknown") {
			if got := s.previewIntent(castIntent(entry, slot)); got.Available {
				t.Errorf("%s is available", entry)
			}
			continue
		}
		if got := s.previewIntent(castIntent(entry, slot)); got.Available != (want == "") || !strings.Contains(got.Reason, want) {
			t.Errorf("%s: %t %q, want %q", entry, got.Available, got.Reason, want)
		}
	}
	// A level 6 slot is past Overchannel.
	if got := s.previewIntent(castIntent("fireball", 6)); got.Evoker == nil || got.Evoker.Overchannel != "" {
		t.Errorf("a level 6 slot: %+v", got.Evoker)
	}

	entry := "fireball+sculpt-spells=" + rattle.String()
	request := s.area(entry, 4)
	result, r := s.rolls(request, powerDice{2, 1})
	if s.hp(rattle) != full || s.hp(bones) != full-9-intelligence {
		t.Fatalf("Rattle %d, Bones %d: %s", s.hp(rattle), s.hp(bones), result.Narrative)
	}
	if r.Power == nil || !slices.Equal(r.Power.Sculpted, []string{rattle.String()}) || r.Power.Bonus != intelligence || r.Power.OverchannelUse != 0 || !strings.Contains(result.Narrative, "Sculpt Spells protects Rattle") {
		t.Fatalf("%+v %s", r.Power, result.Narrative)
	}
}

// A Sunbeam keeps sparing the creatures its cast was shaped around.
func TestIntegrationEvokerSculptsLaterBeams(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, false, map[string]int{"Bones": 20, "Rattle": 25})
	bones, rattle := s.names["Bones"], s.names["Rattle"]
	s.hold("sunbeam")
	full := s.hp(rattle)
	s.inside("sunbeam", 6, "Bones", "Rattle")
	s.rolls(s.area("sunbeam+sculpt-spells="+rattle.String(), 6), powerDice{2, 1})
	hurt := s.hp(bones)
	if hurt >= full || s.hp(rattle) != full {
		t.Fatalf("the first beam: %d and %d", hurt, s.hp(rattle))
	}
	s.inside("sunbeam:"+srd521.CohortRepeat, 0, "Bones", "Rattle")
	p := s.previewIntent(castIntent("sunbeam:"+srd521.CohortRepeat, 0))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Sculpt Spells protects Rattle") {
		t.Fatalf("the second beam: %+v", p)
	}
	s.rolls(s.request(p, p.Targets[0].ID), powerDice{2, 1})
	if s.hp(bones) >= hurt || s.hp(rattle) != full {
		t.Fatalf("the second beam: %d and %d", s.hp(bones), s.hp(rattle))
	}
}

// The first Overchannel since a Long Rest is free. Each later one deals the
// Evoker Necrotic damage that its Resistance doesn't halve, once.
func TestIntegrationEvokerOverchannels(t *testing.T) {
	s := newSceneTableOf(t, "tiefling", "chthonic", "wizard", 6, false, map[string]int{"Bones": 20})
	bones := s.names["Bones"]
	s.hold("fireball")
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	intelligence := s.sheet().Abilities["intelligence"].Modifier.Value
	for use, backlash := range []int{0, 2 * 6, 2 * 9} {
		s.exec(`UPDATE npcs SET hp=60 WHERE id=$1`, bones)
		s.exec(`UPDATE player_characters SET stats=stats#-'{srd521,features,slots_spent}' WHERE id=$1`, s.actor)
		s.inside("fireball", 3, "Bones")
		_, before := s.features()
		request := s.area("fireball+overchannel", 3)
		result, r := s.rolls(request, powerDice{2, 2})
		if got := 60 - s.hp(bones); got != 48+intelligence {
			t.Fatalf("use %d dealt %d: %s", use+1, got, result.Narrative)
		}
		f, after := s.features()
		if before-after != backlash || r.Power == nil || r.Power.OverchannelUse != use+1 || r.Power.Necrotic != backlash || f.OverchannelUses() != use+1 {
			t.Fatalf("use %d: HP %d to %d, want -%d: %+v %+v %s", use+1, before, after, backlash, r.Power, f, result.Narrative)
		}
		// The same confirmation again changes nothing.
		saved := campaignSnapshot(t, s.campaign)
		s.rolls(request, powerDice{2, 2})
		if campaignSnapshot(t, s.campaign) != saved {
			t.Fatalf("use %d was charged twice", use+1)
		}
	}
	// A Long Rest clears the count; a Short Rest does not.
	for _, rest := range []struct {
		kind string
		uses int
	}{{srd521.ShortRest, 3}, {srd521.LongRest, 0}} {
		p := s.previewIntent(game.ActionIntent{Kind: rest.kind})
		target := uuid.Nil
		if len(p.Targets) > 0 {
			target = p.Targets[0].ID
		}
		s.confirm(s.request(p, target), 10)
		if f, _ := s.features(); f.OverchannelUses() != rest.uses {
			t.Fatalf("%s leaves %d uses, want %d", rest.kind, f.OverchannelUses(), rest.uses)
		}
	}
}

// Overchannel and Empowered Evocation reach Magic Missile, which rolls its
// damage outside an area; one dart takes the bonus.
func TestIntegrationEvokerPowersDarts(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, true, map[string]int{"Bones": 20})
	bones := s.names["Bones"]
	s.hold("magic-missile")
	// The missile's Somatic component needs a free hand.
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1 AND name='Spellbook'`, s.actor)
	s.fight(bones)
	intelligence := s.sheet().Abilities["intelligence"].Modifier.Value
	for _, tc := range []struct {
		entry  string
		damage int
	}{
		{"magic-missile", 3*2 + intelligence},
		{"magic-missile+overchannel", 3*5 + intelligence},
	} {
		s.exec(`UPDATE player_characters SET stats=stats#-'{srd521,features,slots_spent}' WHERE id=$1`, s.actor)
		s.exec(`UPDATE npcs SET hp=13 WHERE id=$1`, bones)
		p := s.previewIntent(castIntent(tc.entry, 1))
		if !p.Available {
			t.Fatalf("%s: %+v", tc.entry, p)
		}
		request := s.request(p, uuid.Nil)
		request.TargetIDs = []uuid.UUID{bones, bones, bones}
		result, r := s.rolls(request, powerDice{2, 1})
		if r.Total != tc.damage || r.Power == nil || r.Power.Bonus != intelligence {
			t.Fatalf("%s: %d, want %d: %+v %s", tc.entry, r.Total, tc.damage, r.Power, result.Narrative)
		}
		if tc.entry == "magic-missile" {
			s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 2)
		}
	}
}

// Elemental Affinity adds the Draconic Sorcerer's Charisma modifier to one
// damage roll of a spell that deals the chosen type.
func TestIntegrationElementalAffinityPowersACast(t *testing.T) {
	s := newSceneTable(t, "sorcerer", 6, false, map[string]int{"Bones": 20})
	bones := s.names["Bones"]
	s.hold("fireball")
	charisma := s.sheet().Abilities["charisma"].Modifier.Value
	for _, tc := range []struct {
		damageType string
		bonus      int
	}{{"fire", charisma}, {"cold", 0}} {
		s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,elemental_affinity}',to_jsonb($2::text)) WHERE id=$1`, s.actor, tc.damageType)
		s.exec(`UPDATE npcs SET hp=60 WHERE id=$1`, bones)
		s.inside("fireball", 3, "Bones")
		result, _ := s.rolls(s.area("fireball", 3), powerDice{2, 1})
		if got := 60 - s.hp(bones); got != 8+tc.bonus || strings.Contains(result.Narrative, "Elemental Affinity") != (tc.bonus > 0) {
			t.Fatalf("%s: %d, want %d: %s", tc.damageType, got, 8+tc.bonus, result.Narrative)
		}
	}
}
