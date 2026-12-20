package engine

import (
	"encoding/json"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// Invisibility ends right after its target makes an attack roll, deals damage
// or casts a spell (SRD 5.2.1 PDF p. 143). Hellish Rebuke is a cast, and a
// redirect or Channel Divinity use that damages a creature is damage without an
// attack roll.
func TestInvisibilityEndsOnCastsAndUnrolledDamage(t *testing.T) {
	if !endsInvisibility(game.ActionIntent{Kind: combat.EncounterHellishRebuke}) {
		t.Fatal("Hellish Rebuke is a cast")
	}
	for _, intent := range []game.ActionIntent{{Kind: combat.EncounterShield}, {Kind: combat.EncounterDeflect}, {Kind: combat.EncounterDecline}, {Kind: combat.EncounterChannelDivinity}} {
		if endsInvisibility(intent) {
			t.Fatalf("%s ends it by kind alone", intent.Kind)
		}
	}
	for _, c := range []struct {
		name    string
		receipt any
		want    bool
	}{
		{"redirect that hurt", &srd521.DeflectReceipt{Redirect: &srd521.RedirectReceipt{Taken: 6}}, true},
		{"redirect the target saved against", &srd521.DeflectReceipt{Redirect: &srd521.RedirectReceipt{}}, false},
		{"Deflect Attacks without a redirect", &srd521.DeflectReceipt{}, false},
		{"Divine Spark that damaged", &srd521.ChannelReceipt{Results: []srd521.ChannelResult{{Outcome: "healed", Healing: 4}, {Outcome: "damaged", Damage: 5}}}, true},
		{"Divine Spark that healed", &srd521.ChannelReceipt{Results: []srd521.ChannelResult{{Outcome: "healed", Healing: 4}}}, false},
		{"another receipt", &srd521.AttackReceipt{}, false},
		{"no receipt", nil, false},
	} {
		if got := dealtDamageWithoutRoll(c.receipt); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestDragonBreathRevealHooks(t *testing.T) {
	intent := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.DragonsBreathSpell + ":" + srd521.CohortRepeat}
	if endsInvisibility(intent) {
		t.Fatal("exhalation was classified as casting")
	}
	grant := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.DragonsBreathSpell + ":fire"}
	if !endsInvisibility(grant) {
		t.Fatal("initial Dragon's Breath cast was exempted")
	}
	for _, damaging := range []bool{false, true} {
		r := &srd521.CohortCastReceipt{Spell: srd521.DragonsBreathSpell, Choice: srd521.CohortRepeat, BreathDamageDealt: damaging}
		if got := dealtDamageWithoutRoll(r); got != damaging {
			t.Fatalf("ordinary reveal = %t, damaging = %t", got, damaging)
		}
		if !revealsMislead(intent, r, damaging) {
			t.Fatalf("prior Mislead behavior changed on damaging=%t exhalation", damaging)
		}
		raw, err := json.Marshal(r)
		if err != nil || strings.Contains(strings.ToLower(string(raw)), "breathdamagedealt") {
			t.Fatalf("private damage flag serialized: %s (%v)", raw, err)
		}
	}
	if dealtDamageWithoutRoll(&srd521.CohortCastReceipt{Spell: srd521.DragonsBreathSpell, Choice: "fire", BreathDamageDealt: true}) ||
		dealtDamageWithoutRoll(&srd521.CohortCastReceipt{Spell: srd521.ThunderwaveSpell, Choice: srd521.CohortRepeat, BreathDamageDealt: true}) {
		t.Fatal("hint from an unrelated cast caused a damage-only reveal")
	}
}
