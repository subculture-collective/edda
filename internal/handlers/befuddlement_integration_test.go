//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestIntegrationBefuddlementMagicBlock(t *testing.T) {
	for _, tc := range []struct {
		name, foe    string
		save, damage int
		blocked      bool
	}{
		{"failed-cultist", srd521.FoeCultistFanatic, 1, 120, true},
		{"success-cultist", srd521.FoeCultistFanatic, 20, 60, false},
		{"failed-priest", srd521.FoePriestAcolyte, 1, 10, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newWarlockTable(t, 15, map[string]any{"mystic_arcanum": []string{srd521.CircleOfDeathSpell, srd521.FingerOfDeathSpell, srd521.BefuddlementSpell}}, "eldritch-blast")
			f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
			f.rosterFoe(tc.foe)
			f.spellRuled(f.target)
			initial, damageDie := 200, 12
			if tc.foe == srd521.FoePriestAcolyte {
				initial, damageDie = 11, 1
				f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target}',$2::jsonb) WHERE id=$1`, f.target, rosterRuling(t, f.actor, tc.foe, 30))
				f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,distance_feet}','30') WHERE id=$1`, f.target)
			}
			f.exec(`UPDATE npcs SET hp=$2 WHERE id=$1`, f.target, initial)
			spell := srd521.BefuddlementSpell + ":" + srd521.CohortArcanum
			intent := game.ActionIntent{Kind: srd521.SpellCast, EntryID: spell, SlotLevel: 8}
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			before := campaignSnapshot(t, f.campaign)
			p := f.previewIntent(intent)
			if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.target || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "mystic-arcanum-8", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("preview %+v", p)
			}
			req := f.request(p, f.target)
			faces := append(slices.Repeat([]int{damageDie}, 10), tc.save)
			if tc.blocked {
				// Its save after 30 days fails, and the one after 60 succeeds.
				faces = append(faces, 1, 20)
			}
			f.rollsBack(req, faces, actionStages...)
			req, result := f.races(req, faces...)
			receipt := receiptAs[srd521.CohortCastReceipt](t, result)
			if receipt.BefuddlementSave == nil || receipt.BefuddlementSave.Success == tc.blocked || !slices.Equal(receipt.BefuddlementSave.Dice, []int{tc.save}) || receipt.Total != 10*damageDie || !slices.Equal(receipt.Dice, slices.Repeat([]int{damageDie}, 10)) || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != initial-tc.damage || f.ledger().ArcanumEightSpent != 1 || f.ledger().PactSlotsSpent != 0 {
				t.Fatalf("cast %+v ledger %+v", receipt, f.ledger())
			}
			f.replays(req, result)
			var raw []byte
			f.must(testPool.QueryRow(t.Context(), `SELECT properties->'srd521_befuddlement' FROM npcs WHERE id=$1`, f.target).Scan(&raw))
			if tc.blocked {
				var effect game.BefuddlementEffect
				if json.Unmarshal(raw, &effect) != nil || effect.CastID != req.ActionID || effect.TargetID != f.target || effect.CasterID != f.actor || effect.EndsAt != receipt.TimeAfter+60*86400 || !strings.Contains(receipt.Results[0].Outcome, "it can't cast spells or take the Magic action") {
					t.Fatalf("effect %s receipt %+v", raw, receipt)
				}
			} else if len(raw) != 0 || strings.Contains(receipt.Results[0].Outcome, "Magic action") {
				t.Fatalf("success effect %s", raw)
			}
			// The encounter reads who is befuddled from the creature and shows neither
			// the cast nor its caster.
			enc := f.encounter()
			public, _ := json.Marshal(enc.Public())
			if strings.Contains(string(public), "BefuddlementCast") || strings.Contains(string(public), req.ActionID.String()) || len(game.BefuddlementRevision(enc)) != btoi(tc.blocked) {
				t.Fatalf("encounter projection %s", public)
			}
			p = f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn})
			if !p.Available {
				t.Fatal(p.Reason)
			}
			if tc.blocked && (strings.Contains(strings.Join(p.Options, " "), "casts Hold Person") || !strings.Contains(strings.Join(p.Options, " "), "Befuddlement prevents")) {
				t.Fatalf("blocked preview %+v", p)
			}
			// Failed save: no spell roll or spent use, ordinary weapon attack.
			// Success: actual Cultist casts Hold Person and spends its daily use.
			turnReq := f.request(p, uuid.Nil)
			turnFaces := []int{3}
			if tc.blocked && tc.foe == srd521.FoeCultistFanatic {
				turnFaces = []int{15, 3, 3, 3}
			}
			turn := f.roll(turnReq, turnFaces...)
			enc = f.encounter()
			foe := enc.FocusFoe()
			if tc.blocked {
				if foe.UseSpent(srd521.FoeHoldPerson) || foe.UseSpent(srd521.FoeHealingWord) || enc.FoeSpellPending() || strings.Contains(turn.Narrative, "casts Hold Person") || strings.Contains(turn.Narrative, "casts Healing Word") || (!strings.Contains(turn.Narrative, "Pact Blade") && !strings.Contains(turn.Narrative, "Radiant") && !strings.Contains(turn.Narrative, "Mace")) {
					t.Fatalf("blocked ordinary turn %s actor %+v", turn.Narrative, foe)
				}
			} else if !foe.UseSpent(srd521.FoeHoldPerson) || !strings.Contains(turn.Narrative, "casts Hold Person") {
				t.Fatalf("success ordinary casting %s", turn.Narrative)
			}
			f.replays(turnReq, turn)
		})
	}
}
func btoi(v bool) int {
	if v {
		return 1
	}
	return 0
}

// Anyone the caster sees can be befuddled. The creature repeats the save every 30 days,
// and Heal and Greater Restoration free it (#1583).
func TestIntegrationBefuddlementEnds(t *testing.T) {
	s := storyMagicTable(t, "druid")
	mind := srd521.GreaterRestoration + ":" + srd521.GreaterRestorationMind
	for _, spell := range []string{srd521.BefuddlementSpell, srd521.HealSpell, srd521.GreaterRestoration} {
		s.hold(spell)
	}
	s.component(srd521.RestorationDustID, srd521.RestorationDustMinGP)
	dust := func() int {
		return s.number(`SELECT COALESCE(sum(quantity),0) FROM items WHERE campaign_id=$1 AND properties->>'srd521_id'=$2`, s.campaign, srd521.RestorationDustID)
	}
	s.meets("Bram", "Hild")
	s.near(5, "Bram", "Hild")
	befuddle := func(name string, faces ...int) {
		t.Helper()
		s.refill()
		s.exec(`UPDATE npcs SET hp=80 WHERE id=$1`, s.names[name])
		r := s.roll(s.request(s.previewIntent(castIntent(srd521.BefuddlementSpell, 8)), s.names[name]), append(slices.Repeat([]int{1}, 10), faces...)...)
		has(t, r.Narrative, "it can't cast spells or take the Magic action, and repeats the save at the end of every 30 days")
	}
	held := func(name string) bool {
		t.Helper()
		return strings.Contains(s.tells(), name+" can't cast spells or take the Magic action")
	}

	// A creature that saves keeps its wits.
	has(t, s.at(srd521.BefuddlementSpell, 8, "Bram", 20), "succeeds")
	if held("Bram") {
		t.Fatalf("befuddled after its save: %s", s.tells())
	}
	// Bram's third save succeeds: 90 days.
	befuddle("Bram", 1, 1, 1, 20)
	if !held("Bram") || held("Hild") {
		t.Fatalf("after the casting: %s", s.tells())
	}
	s.later(90*86400 - 60)
	if !held("Bram") {
		t.Fatalf("a minute before 90 days: %s", s.tells())
	}
	s.passes(60)
	if held("Bram") || s.offers(mind, 5, "Bram") {
		t.Fatalf("after 90 days: %s", s.tells())
	}

	// Heal restores its Hit Points and its mind.
	befuddle("Hild", 1, 1, 20)
	s.refill()
	has(t, s.at(srd521.HealSpell, 6, "Hild", 2), "regains up to 70 Hit Points", "its Befuddlement ends")
	if held("Hild") {
		t.Fatalf("after Heal: %s", s.tells())
	}
	s.refill()
	if got := s.at(srd521.HealSpell, 6, "Hild", 2); strings.Contains(got, "Befuddlement") {
		t.Fatalf("Heal on a clear mind: %s", got)
	}

	// Greater Restoration ends it as its one chosen effect and uses up its dust.
	befuddle("Bram", 1, 1, 20)
	befuddle("Hild", 1, 1, 20)
	s.refill()
	before := dust()
	has(t, s.at(mind, 5, "Bram", 2), "is freed from its Befuddlement")
	if held("Bram") || !held("Hild") || dust() != before-1 {
		t.Fatalf("after Greater Restoration: %s; dust %d to %d", s.tells(), before, dust())
	}

	// It ends one too when it is cast for something else, such as a Geas.
	s.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_geas}',$2::jsonb) WHERE id=$1`, s.names["Hild"], s.encode(srd521.GeasEffect{
		CastID: uuid.NewString(), CasterID: s.actor.String(), Command: "Guard the bridge", SlotLevel: 5, StartedAt: s.clock(), ExpiresAt: s.clock() + 30*86400}))
	s.refill()
	s.component(srd521.RestorationDustID, srd521.RestorationDustMinGP)
	has(t, s.at(srd521.GreaterRestoration+":"+srd521.ConditionCharmed, 5, "Hild", 2), "is freed from its Geas", "its Befuddlement ends")
	if held("Hild") {
		t.Fatalf("after the Geas: %s", s.tells())
	}
}

// In a fight with several foes any of them can be befuddled.
func TestIntegrationBefuddlementAmongSeveralFoes(t *testing.T) {
	s := storyMagicTable(t, "druid")
	s.hold(srd521.BefuddlementSpell)
	s.hold(srd521.HealSpell)
	s.meets("Bones", "Vess")
	s.against(60, map[string]string{"Bones": "violet-fungus", "Vess": srd521.FoePriestAcolyte})
	s.sturdy("Bones", "Vess")
	for _, name := range []string{"Bones", "Vess"} {
		if !s.offers(srd521.BefuddlementSpell, 8, name) {
			t.Fatalf("%s isn't offered", name)
		}
	}
	// A mindless fungus can never meet the DC, so no later save is rolled.
	r := s.roll(s.request(s.previewIntent(castIntent(srd521.BefuddlementSpell, 8)), s.names["Bones"]), slices.Repeat([]int{1}, 11)...)
	has(t, r.Narrative, "it can't cast spells")
	if e := s.encounter(); len(game.BefuddlementRevision(e)) != 1 {
		t.Fatalf("who is befuddled: %v", game.BefuddlementRevision(e))
	}

	// Heal works in the fight too, on the caster.
	s.all(2)
	s.refill()
	s.exec(`UPDATE player_characters SET hp=5 WHERE id=$1`, s.actor)
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.actor, 5); return nil })
	if s.offers(srd521.HealSpell, 6, "Bones") {
		t.Fatal("Heal is offered for a foe")
	}
	has(t, s.at(srd521.HealSpell, 6, "me", 2), "Hit Points")
	if got := s.myHP(); got <= 5 {
		t.Fatalf("Hit Points after Heal: %d", got)
	}
}
