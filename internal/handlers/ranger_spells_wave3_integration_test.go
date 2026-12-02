//go:build integration

package handlers_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// rangerWeapon gives the Ranger an equipped weapon.
func (e *circleEnv) rangerWeapon(id, name string) uuid.UUID {
	e.t.Helper()
	var item uuid.UUID
	e.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,$3,'weapon','common',true,jsonb_build_object('srd521_id',$4::text))RETURNING id`, e.campaign, e.mira, name, id).Scan(&item))
	return item
}

// attackWith confirms a weapon attack on rival that hits (every die shows 15).
func (e *circleEnv) attackWith(item, rival uuid.UUID, options ...string) srd521.AttackReceipt {
	e.t.Helper()
	e.dice.face = 15
	defer func() { e.dice.face = 3 }()
	entry := strings.Join(append([]string{item.String()}, options...), "+")
	return receiptAs[srd521.AttackReceipt](e.t, e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.MartialAttack, EntryID: entry}, rival)))
}

// ensnaringEncounter starts an encounter with one Medium foe (Strength save
// +2) at 5 feet and gives the level 13 Ranger (Wisdom +3, Proficiency +5: spell
// save DC 16) a Shortsword.
func ensnaringEncounter(t *testing.T, size string) (*circleEnv, uuid.UUID, uuid.UUID) {
	t.Helper()
	e := newRangerEnv(t, "Ranger Ensnaring Strike", "ensnaring-strike", "hunters-mark", "shillelagh")
	rival := startWaveEncounter(t, e, false)
	e.defense(rival, "strength_save_modifier", 2)
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,size}',to_jsonb($2::text)) WHERE id=$1`, rival, size)
	return e, rival, e.rangerWeapon("shortsword", "Shortsword")
}

// #1055 and #1056 (#2155): Ensnaring Strike after a weapon hit.
func TestIntegrationRangerEnsnaringStrike(t *testing.T) {
	e, rival, sword := ensnaringEncounter(t, "medium")
	e.unavailable("ensnaring-strike", 1, "needs a weapon attack that hit")
	e.attackWith(sword, rival)
	hp := func() int { return e.parseHP(e.hp(rival)) }
	before := hp()

	// The window is the hit just made: a preview is inert and costs the Bonus
	// Action and a slot; the slot level sets the dice.
	e.unavailable("ensnaring-strike", 0, "level 1")
	p := e.prepare(e.spell("ensnaring-strike", 2))
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "bonus-action", Amount: 1}) || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-2", Amount: 1}) {
		t.Fatalf("preview: %+v", p)
	}
	// The Strength save (d20 2 + 2) fails DC 16: Restrained, and no damage yet.
	e.dice.face = 2
	cast := e.cast("ensnaring-strike", 2, rival)
	e.dice.face = 3
	effects := e.encounter().TurnEffectsOn(rival)
	if !e.actorOf(rival).Has(srd521.ConditionRestrained) || len(effects) != 1 || effects[0].Dice != 2 || effects[0].DC != 16 || !effects[0].Concentration || e.concentrating() != "ensnaring-strike" || hp() != before || e.encounter().Active().Smite != nil || len(e.encounter().Afflictions) != 1 || cast.SlotLevel != 2 {
		t.Fatalf("cast: %+v effects %+v", cast, effects)
	}
	if strings.Contains(uuidPattern.ReplaceAllString(e.encode(cast), ""), "16") {
		t.Fatalf("the DC leaked: %s", e.encode(cast))
	}

	// Its turn starts: 2d6 Piercing (3 and 3), then it spends its action on a
	// Strength (Athletics) check (3 + 2 against DC 16) and fails.
	p2 := e.endTurnWith(3)
	if hp() != before-6 || !e.actorOf(rival).Has(srd521.ConditionRestrained) || len(p2.Saves) != 2 || p2.Saves[0].Damage != 6 || p2.Saves[1].Success || len(p2.NPC) != 0 {
		t.Fatalf("first turn: hp %d saves %+v npc %+v", hp(), p2.Saves, p2.NPC)
	}
	// The next turn: 2d6 of 6 and 6, then a check of 18 + 2 breaks the vines.
	p2 = e.endTurnWith(18)
	if hp() != before-6-12 || e.actorOf(rival).Has(srd521.ConditionRestrained) || len(e.encounter().TurnEffects) != 0 || len(e.encounter().Afflictions) != 0 || len(p2.Saves) != 2 || !p2.Saves[1].Success {
		t.Fatalf("escape: hp %d saves %+v", hp(), p2.Saves)
	}
	if got := e.encounter().Active(); !got.Player {
		t.Fatal("not the player's turn")
	}
}

func TestIntegrationRangerEnsnaringStrikeSaves(t *testing.T) {
	// A save that succeeds ends the spell on the spot, with its Concentration.
	e, rival, sword := ensnaringEncounter(t, "medium")
	e.attackWith(sword, rival)
	e.dice.face = 20
	cast := e.cast("ensnaring-strike", 1, rival)
	e.dice.face = 3
	if e.actorOf(rival).Has(srd521.ConditionRestrained) || len(e.encounter().TurnEffects) != 0 || e.concentrating() != "" || cast.After != nil || !strings.Contains(cast.Results[0].Outcome, "shrivel") || e.slotsLeft() != "[3, 3, 3, 1, 0, 0, 0, 0, 0]" {
		t.Fatalf("saved: %+v concentration %q slots %s", cast, e.concentrating(), e.slotsLeft())
	}

	// A Large creature saves with Advantage: of two dice (2 and 20) the 20
	// counts, which the same dice do not do for a Medium one.
	for size, succeeds := range map[string]bool{"medium": false, "large": true} {
		e, rival, sword = ensnaringEncounter(t, size)
		e.attackWith(sword, rival)
		e.dice.queue = []int{2, 20}
		e.cast("ensnaring-strike", 1, rival)
		e.dice.queue = nil
		if held := e.actorOf(rival).Has(srd521.ConditionRestrained); held == succeeds {
			t.Errorf("%s: restrained %t", size, held)
		}
	}
}

func TestIntegrationRangerEnsnaringStrikeWindows(t *testing.T) {
	e, rival, sword := ensnaringEncounter(t, "medium")
	// An Unarmed Strike is not a weapon attack, and a miss is no hit.
	e.dice.face = 15
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterUnarmed, EntryID: "damage"}, rival))
	e.dice.face = 3
	e.unavailable("ensnaring-strike", 1, "needs a weapon attack that hit")
	e.endTurnWith(3)
	e.dice.face = 1
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.MartialAttack, EntryID: sword.String()}, rival))
	e.dice.face = 3
	e.unavailable("ensnaring-strike", 1, "needs a weapon attack that hit")
	// A ranged weapon hit counts (the Shortbow is Two-Handed, so the Shortsword
	// is put away); another action closes the window.
	e.endTurnWith(3)
	e.exec(`UPDATE items SET equipped=false WHERE id=$1`, sword)
	bow := e.rangerWeapon("shortbow", "Shortbow")
	e.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties)VALUES($1,$2,'Arrows','misc','common',20,'{"srd521_id":"arrows"}')`, e.campaign, e.mira)
	e.attackWith(bow, rival)
	if p := e.prepare(e.spell("ensnaring-strike", 1)); !p.Available {
		t.Fatalf("ranged hit: %+v", p)
	}
	e.action(combat.EncounterMove)
	e.unavailable("ensnaring-strike", 1, "needs a weapon attack that hit")
}

func TestIntegrationRangerEnsnaringStrikeEndsWithConcentration(t *testing.T) {
	e, rival, sword := ensnaringEncounter(t, "medium")
	e.attackWith(sword, rival)
	e.dice.face = 2
	e.cast("ensnaring-strike", 1, rival)
	e.dice.face = 3
	before := e.parseHP(e.hp(rival))
	e.action(srd521.EndConcentration)
	// The vines go with the Concentration, so the turn starts with no damage.
	p := e.endTurnWith(3)
	if e.actorOf(rival).Has(srd521.ConditionRestrained) || len(e.encounter().TurnEffects) != 0 || e.parseHP(e.hp(rival)) != before || len(p.Saves) != 0 {
		t.Fatalf("after concentration: %+v hp %s", p.Saves, e.hp(rival))
	}
}

// #1079 (#2155): Shillelagh changes a held Club or Quarterstaff.
func TestIntegrationRangerShillelagh(t *testing.T) {
	// Level 13, Wisdom +3 against Strength +0, Proficiency +5: a d12.
	e, rival, _ := ensnaringEncounter(t, "medium")
	e.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, e.mira)
	club := e.rangerWeapon("club", "Club")
	e.unavailable("shillelagh:force", 0, "")
	// A longsword is no target.
	if p := e.prepare(e.spell("shillelagh", 0)); !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != club {
		t.Fatalf("preview: %+v", p)
	}
	// Without the spell the Club rolls its d4 with Strength +0.
	hp := e.parseHP(e.hp(rival))
	plain := e.attackWith(club, rival)
	if plain.DamageType != "bludgeoning" || plain.Damage > 4 {
		t.Fatalf("plain: %+v", plain)
	}
	e.endTurnWith(3)
	e.mutateEncounter(func(enc *combat.Encounter) {})
	if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: srd521.MartialAttack, EntryID: club.String() + "+shillelagh-force"}); p.Available || !strings.Contains(p.Reason, "live Shillelagh") {
		t.Fatalf("force without the spell: %+v", p)
	}

	cast := e.cast("shillelagh", 0, club)
	if len(cast.Results) != 1 || !strings.Contains(cast.Results[0].Outcome, "1d12") || e.slotsLeft() != "[4, 3, 3, 1, 0, 0, 0, 0, 0]" {
		t.Fatalf("cast: %+v", cast)
	}
	p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: srd521.MartialAttack, EntryID: club.String() + "+shillelagh-force"})
	options := strings.Join(p.Options, " ")
	// Wisdom +3 and Proficiency +5 on the roll.
	if !p.Available || p.Modifier.Value != 8 || !strings.Contains(options, "1d12 force") || !strings.Contains(options, "wisdom modifier") {
		t.Fatalf("shillelagh preview: %+v", p)
	}
	// d20 15 + 8 hits; the d12 of 7 + Wisdom 3 is 10 Force damage.
	e.dice.queue = []int{15, 7}
	hp = e.parseHP(e.hp(rival))
	hit := receiptAs[srd521.AttackReceipt](t, e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.MartialAttack, EntryID: club.String() + "+shillelagh-force"}, rival)))
	if hit.Total != 23 || hit.Damage != 10 || hit.DamageType != "force" || e.parseHP(e.hp(rival)) != hp-10 {
		t.Fatalf("hit: %+v", hit)
	}
	// Without the Force choice it keeps the weapon's own type.
	e.endTurnWith(3)
	e.dice.queue = []int{15, 7}
	normal := receiptAs[srd521.AttackReceipt](t, e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.MartialAttack, EntryID: club.String()}, rival)))
	if normal.Damage != 10 || normal.DamageType != "bludgeoning" {
		t.Fatalf("normal: %+v", normal)
	}

	// After a minute the spell is over: the d4 and Strength again.
	e.endTurnWith(3)
	e.setClock(61)
	if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: srd521.MartialAttack, EntryID: club.String()}); !p.Available || p.Modifier.Value != 5 || strings.Contains(strings.Join(p.Options, " "), "Shillelagh") {
		t.Fatalf("expired: %+v", p)
	}
}

func TestIntegrationRangerShillelaghMovesWithTheCast(t *testing.T) {
	e, rival, _ := ensnaringEncounter(t, "medium")
	_ = rival
	club := e.rangerWeapon("club", "Club")
	staff := e.rangerWeapon("quarterstaff", "Quarterstaff")
	attack := func(item uuid.UUID) *game.ActionPreview {
		return e.prepare(game.ActionIntent{ActorID: e.mira, Kind: srd521.MartialAttack, EntryID: item.String()})
	}
	e.cast("shillelagh", 0, club)
	if !strings.Contains(strings.Join(attack(club).Options, " "), "Shillelagh") || strings.Contains(strings.Join(attack(staff).Options, " "), "Shillelagh") {
		t.Fatal("the cast changed the wrong weapon")
	}
	// Casting it again ends the earlier one.
	e.endTurnWith(3)
	e.cast("shillelagh", 0, staff)
	if strings.Contains(strings.Join(attack(club).Options, " "), "Shillelagh") || !strings.Contains(strings.Join(attack(staff).Options, " "), "Shillelagh") {
		t.Fatal("the new cast did not replace the old")
	}
}
