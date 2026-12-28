//go:build integration

package handlers_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// #2357 I31: every Potion of Healing that was bought, given or made is drunk the same way, and
// only from the hands: not out of a pack or off a mule.
func TestIntegrationBoughtHealingPotions(t *testing.T) {
	f := newPotionTable(t)
	most := f.number(`SELECT max_hp FROM player_characters WHERE id=$1`, f.actor)
	for _, tc := range []struct {
		variant, heals string
		dice, total    int
	}{{"basic", "2d4 + 2", 2, 4}, {"greater", "4d4 + 4", 4, 8}, {"superior", "8d4 + 8", 8, 16}, {"supreme", "10d4 + 20", 10, 30}} {
		f.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, f.actor)
		potion := f.potion("potion-of-healing", tc.variant)
		intent := game.ActionIntent{Kind: srd521.ConsumableUse, EntryID: potion.String()}
		p := f.previewIntent(intent)
		if !p.Available {
			t.Fatalf("%s: %s", tc.variant, p.Reason)
		}
		has(t, strings.Join(p.Options, " "), tc.heals)
		faces := make([]int, tc.dice)
		for i := range faces {
			faces[i] = 1
		}
		r := receiptAs[srd521.HealingReceipt](t, f.act(srd521.ConsumableUse, potion.String(), f.actor, faces...))
		if r.RolledHealing != tc.total || f.hp() != min(1+tc.total, most) || f.owned(potion) {
			t.Fatalf("%s: %+v, %d HP", tc.variant, r, f.hp())
		}
	}

	potion := f.potion("potion-of-healing", "superior")
	intent := game.ActionIntent{Kind: srd521.ConsumableUse, EntryID: potion.String()}
	bag := f.item("Backpack", fmt.Sprintf(`{"srd521_item":%q,"srd521_backpack_contents":[%q]}`, srd521.BackpackIdentity, potion), false)
	f.exec(`UPDATE items SET rarity='common' WHERE id=$1`, bag)
	f.refused(intent, "out of its container")
}

// In a fight a potion goes to anybody within 5 feet, a knocked-out enemy too, and wakes them.
func TestIntegrationHealingPotionForACreatureInAFight(t *testing.T) {
	f, hound := newKnockOutPack(t, 5)
	f.pack(hound)
	f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 1, 1)
	f.roll(f.request(f.previewIntent(f.knockOutAttack()), f.target), 15, 8)
	if _, conditions, _ := f.knockedOut(f.target); !conditions.Has(srd521.ConditionUnconscious) {
		t.Fatalf("not knocked out: %+v", conditions)
	}
	potion := f.potion("potion-of-healing", "greater")
	p := f.previewIntent(game.ActionIntent{Kind: srd521.ConsumableUse, EntryID: potion.String()})
	at := func(id uuid.UUID) *game.ActionTarget {
		if i := slices.IndexFunc(p.Targets, func(x game.ActionTarget) bool { return x.ID == id }); i >= 0 {
			return &p.Targets[i]
		}
		return nil
	}
	if !p.Available || len(p.Targets) != 3 || at(f.target) == nil || !strings.HasSuffix(at(f.target).Label, "(enemy)") || at(f.actor) == nil {
		t.Fatalf("preview: %q %+v", p.Reason, p.Targets)
	}

	// Ten feet away is too far.
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Place(hound, 10); return nil })
	if p = f.previewIntent(p.Intent); at(hound) != nil || at(f.target) == nil {
		t.Fatalf("reaches the Hound: %+v", p.Targets)
	}
	result := f.act(srd521.ConsumableUse, potion.String(), f.target, 1, 2, 3, 4)
	playerText(t, result.Narrative)
	has(t, result.Narrative, "a Potion of Healing (greater)", "regains 4 HP (1 to 5)", "no longer Unconscious")
	hp, conditions, _ := f.knockedOut(f.target)
	if hp != 5 || conditions.Has(srd521.ConditionUnconscious) || f.owned(potion) {
		t.Fatalf("%d HP, %+v", hp, conditions)
	}
	if left := f.encounter().Budget; left.BonusAction {
		t.Fatal("it took no Bonus Action")
	}
}

// Outside a fight the storyteller says who is near, and the potion brings back a dying
// companion.
func TestIntegrationHealingPotionForACompanion(t *testing.T) {
	s := newSceneTable(t, "fighter", 5, false, nil)
	s.party("Ash", 0, 40)
	s.exec(`UPDATE player_characters SET stats=stats||$2::jsonb WHERE id=$1`, s.names["Ash"], dying)
	s.meets("Bram")
	s.exec(`UPDATE npcs SET hp=3 WHERE id=$1`, s.names["Bram"])
	potion := s.potion("potion-of-healing", "basic")
	s.exec(`UPDATE items SET quantity=3 WHERE id=$1`, potion)
	give := game.ActionIntent{Kind: srd521.ConsumableUse, EntryID: potion.String()}
	if p := s.offered(give); !p.Available || len(p.Targets) != 1 || p.SceneForm == nil || p.SceneForm.Spell != game.SceneCompany {
		t.Fatalf("alone: %+v", p)
	}
	s.near(5, "Ash", "Bram")
	has(t, s.invokes(srd521.ConsumableUse, potion.String(), "Ash", 1, 1), "gives Ash a Potion of Healing", "2 left")
	if hp := s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.names["Ash"]); hp != 4 {
		t.Fatalf("Ash has %d Hit Points", hp)
	}
	if n := s.number(`SELECT COUNT(*) FROM player_characters WHERE id=$1 AND stats#>>'{srd521_conditions,unconscious}'='true'`, s.names["Ash"]); n != 0 {
		t.Fatal("Ash is still unconscious")
	}
	has(t, s.invokes(srd521.ConsumableUse, potion.String(), "Bram", 1, 1), "gives Bram a Potion of Healing", "1 left")
	if hp := s.hp(s.names["Bram"]); hp != 7 {
		t.Fatalf("Bram has %d Hit Points", hp)
	}
	s.near(10, "Ash", "Bram")
	if p := s.offered(give); slices.ContainsFunc(p.Targets, func(o game.ActionTarget) bool { return o.ID == s.names["Bram"] && o.UnavailableReason == "" }) {
		t.Fatalf("ten feet: %+v", p.Targets)
	}
}
