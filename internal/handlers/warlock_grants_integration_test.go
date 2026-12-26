//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const integrationTome = "pact-of-the-tome:fire-bolt,guidance,light+detect-magic,alarm"

// choiceStages are the writes of a Warlock choice.
var choiceStages = [][2]string{{"player_characters", "UPDATE"}, {"turn_attempts", "INSERT"}, {"session_logs", "INSERT"}}

// newWarlockTable is a class feature Warlock of level with Charisma 16, the
// cast entitlement for spells and these saved feature fields.
func newWarlockTable(t *testing.T, level int, features map[string]any, spells ...string) *featureTable {
	t.Helper()
	f := newResourceTable(t, "warlock", level, 16)
	f.spend(features)
	casting := map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{"profile": srd521.WarlockCastProfile, "isolated_entitlement": true, "spells": spells, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, casting))
	return f
}

// savedBuild is the Warlock's saved build.
func (f *featureTable) savedBuild() srd521.Build {
	f.t.Helper()
	var raw string
	f.must(testPool.QueryRow(context.Background(), `SELECT (stats->'srd521')::text FROM player_characters WHERE id=$1`, f.actor).Scan(&raw))
	var b srd521.Build
	f.must(json.Unmarshal([]byte(raw), &b))
	return b
}

// pactItems lists the saved pact weapons' srd521 ids.
func (f *featureTable) pactItems() []string {
	f.t.Helper()
	rows, err := testPool.Query(context.Background(), `SELECT properties->>'srd521_id' FROM items WHERE player_character_id=$1 AND jsonb_exists(properties,'srd521_pact_weapon') AND equipped ORDER BY 1`, f.actor)
	f.must(err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		f.must(rows.Scan(&id))
		out = append(out, id)
	}
	f.must(rows.Err())
	return out
}

func warlockChoice(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.ChooseWarlock, EntryID: entry}
}

// #1738, #1486, #1488: a Warlock choice saves once under failures, races and
// replays; replacing an invocation removes only its own grants, and each
// kind of replacement happens once per Warlock level.
func TestIntegrationWarlockChoicesKeepEachSourcesGrants(t *testing.T) {
	f := newWarlockTable(t, 5, map[string]any{"invocations": []string{srd521.FeatureArmorOfShadows, integrationTome, "agonizing-blast:eldritch-blast"}, "subclass": srd521.FiendPatron}, "eldritch-blast", "chill-touch", "hold-person")
	sheet := f.sheet()
	if !slices.ContainsFunc(sheet.CreationChoices, func(c srd521.CreationChoice) bool {
		return c.Kind == srd521.ChooseWarlock && c.EntryID == "invocation/pact-of-the-blade"
	}) {
		t.Fatalf("menu: %+v", sheet.CreationChoices)
	}
	for _, refused := range []struct{ entry, want string }{
		{"invocation/armor-of-shadows", "already have"},
		{"invocation/lessons-of-the-first-ones", "Origin feat"},
		{"invocation/investment-of-the-chain-master", "needs the pact-of-the-chain invocation"},
		{"spell/cure-wounds", "not a Warlock spell"},
		{"replace-cantrip/fire-bolt/poison-spray", "another source's spell"},
		{"replace-cantrip/eldritch-blast/poison-spray", "Agonizing Blast"},
	} {
		f.refused(warlockChoice(refused.entry), refused.want)
	}

	// Learning Pact of the Blade: the preview writes nothing; each write
	// rolls back; racing confirmations commit once; a replay regrants nothing.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(warlockChoice("invocation/pact-of-the-blade"))
	if !p.Available || campaignSnapshot(t, f.campaign) != before || !strings.Contains(strings.Join(p.Options, " "), "invocation pact-of-the-blade") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, choiceStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.CreationChoiceReceipt](t, result)
	if receipt.Warlock == nil || len(receipt.Warlock.Added) != 1 || receipt.Warlock.Added[0].Instance != "invocation/pact-of-the-blade" || len(receipt.Warlock.Removed) != 0 {
		t.Fatalf("receipt: %+v", receipt.Warlock)
	}
	f.replays(request, result)
	if got := f.ledger().Invocations; len(got) != 4 || got[3] != srd521.FeaturePactOfTheBlade {
		t.Fatalf("invocations %v", got)
	}

	// Replacing the Tome removes exactly the Tome's grants.
	old := f.savedBuild()
	grants := srd521.WarlockGrants(&old, 5)
	replace := "replace-invocation/" + integrationTome + "/agonizing-blast:chill-touch"
	request = f.request(f.previewIntent(warlockChoice(replace)), uuid.Nil)
	f.rollsBack(request, nil, choiceStages...)
	request, result = f.races(request)
	f.replays(request, result)
	receipt = receiptAs[srd521.CreationChoiceReceipt](t, result)
	if len(receipt.Warlock.Removed) != 7 || len(receipt.Warlock.Added) != 2 {
		t.Fatalf("replacement: %+v", receipt.Warlock)
	}
	saved := f.savedBuild()
	after := srd521.WarlockGrants(&saved, 5)
	if !slices.Equal(srd521.WithoutWarlockSource(after, "invocation/agonizing-blast:chill-touch"), srd521.WithoutWarlockSource(grants, "invocation/"+integrationTome)) {
		t.Fatalf("other sources changed:\n%+v\n%+v", after, grants)
	}
	if saved.Features.InvocationReplacedAt != 5 || saved.Features.Subclass != srd521.FiendPatron || !slices.Equal(saved.Casting.SpellCohort.Spells, old.Casting.SpellCohort.Spells) {
		t.Fatalf("saved %+v", saved.Features)
	}
	f.refused(warlockChoice("replace-invocation/armor-of-shadows/"+integrationTome), "already replaced an invocation at Warlock level 5")

	// A prepared spell is learned and replaced once per level; a stale
	// preview is refused after another choice changed the build.
	stale := f.request(f.previewIntent(warlockChoice("spell/invisibility")), uuid.Nil)
	r := f.request(f.previewIntent(warlockChoice("replace-spell/hold-person/misty-step")), uuid.Nil)
	f.roll(r)
	if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale confirmation: %v", err)
	}
	f.roll(f.request(f.previewIntent(warlockChoice("spell/invisibility")), uuid.Nil))
	f.refused(warlockChoice("replace-spell/misty-step/hold-person"), "already replaced a prepared spell")
	saved = f.savedBuild()
	if got := saved.Casting.SpellCohort.Spells; !slices.Equal(got, []string{"eldritch-blast", "chill-touch", "misty-step", "invisibility"}) || saved.Features.SpellReplacedAt != 5 {
		t.Fatalf("spells %v", got)
	}
	// The saved Fiend Spells and book are still castable as before: Fireball
	// from the Fiend Patron.
	if s := f.sheet(); !slices.ContainsFunc(s.Spellcasting.Spells, func(sp srd521.Spell) bool { return sp.ID == "fireball" && sp.Prepared }) {
		t.Fatal("Fireball lost")
	}
	var kept bool
	f.must(testPool.QueryRow(context.Background(), `SELECT stats->'custom'->>'keep'='7' FROM player_characters WHERE id=$1`, f.actor).Scan(&kept))
	if !kept {
		t.Fatal("unrelated JSON lost")
	}
}

// #1530, #1531, #1532, #1533: Pact of the Blade conjures a weapon item and
// bonds with it; a new bond, a dismissal and losing the invocation end it and
// the weapon disappears. With the bond the Warlock attacks with Charisma and
// proficiency.
func TestIntegrationPactOfTheBladeConjuresAttacksAndEnds(t *testing.T) {
	f := newWarlockTable(t, 3, map[string]any{"invocations": []string{srd521.FeaturePactOfTheBlade}}, "eldritch-blast", "chill-touch")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,charisma}','18') WHERE id=$1`, f.actor)
	bond := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.FeaturePactOfTheBlade, EntryID: entry}
	}
	f.refused(bond("longbow"), "Simple or Martial Melee")
	f.refused(bond(srd521.PactBladeEnd), "no pact weapon")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(bond("longsword"))
	if !p.Available || campaignSnapshot(t, f.campaign) != before || !strings.Contains(strings.Join(p.Options, " "), "Conjure a Longsword") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"items", "INSERT"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
	request, result := f.races(request)
	f.replays(request, result)
	if got := f.pactItems(); !slices.Equal(got, []string{"longsword"}) || f.ledger().PactWeapon != "longsword" {
		t.Fatalf("after the bond: %v %+v", got, f.ledger())
	}
	// A new bond ends the first; a dismissal ends the bond.
	receipt := receiptAs[srd521.PactBladeReceipt](t, f.roll(f.request(f.previewIntent(bond("greatsword")), uuid.Nil)))
	if receipt.Ended != "longsword" || !slices.Equal(f.pactItems(), []string{"greatsword"}) {
		t.Fatalf("rebond: %+v %v", receipt, f.pactItems())
	}
	f.roll(f.request(f.previewIntent(bond(srd521.PactBladeEnd)), uuid.Nil))
	if len(f.pactItems()) != 0 || f.ledger().PactWeapon != "" {
		t.Fatalf("dismissed: %v", f.pactItems())
	}

	// Bonded with a Longsword, the Warlock attacks with Charisma 18 (+4) and
	// the bond's proficiency (+2) instead of Strength 16 (+3) alone.
	f.roll(f.request(f.previewIntent(bond("longsword")), uuid.Nil))
	var item uuid.UUID
	f.must(testPool.QueryRow(context.Background(), `SELECT id FROM items WHERE player_character_id=$1 AND jsonb_exists(properties,'srd521_pact_weapon')`, f.actor).Scan(&item))
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, item.String(), f.target, 18, 1)
	attack := f.previewIntent(attackIntent(item))
	if !attack.Available || attack.Modifier.Value != 6 || !strings.Contains(strings.Join(attack.Options, " "), "Pact weapon") {
		t.Fatalf("attack preview: %+v", attack)
	}
	hit := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, item.String(), f.target, 15, 4))
	if hit.Modifier.Value != 6 || hit.Total != 21 || hit.DamageModifier != 4 || hit.Damage != 8 {
		t.Fatalf("attack: %+v", hit)
	}
	// Conjuring in the encounter spends a Bonus Action, and the first weapon's hand.
	f.roll(f.request(f.previewIntent(bond("greatsword")), uuid.Nil))
	if budget := f.encounter().Budget; budget.BonusAction || !slices.Equal(f.pactItems(), []string{"greatsword"}) {
		t.Fatalf("conjured in a fight: %+v %v", budget, f.pactItems())
	}
	f.refused(bond("mace"), "Bonus Action is already spent")
}

// pactMarks counts the items marked as a pact weapon.
func (f *featureTable) pactMarks() int {
	return f.number(`SELECT count(*)::int FROM items WHERE player_character_id=$1 AND jsonb_exists(properties,'srd521_pact_weapon')`, f.actor)
}

// #1530: Pact of the Blade also bonds with a magic weapon the Warlock carries. It
// keeps its own bonus, takes the bond's proficiency and Charisma, serves True Strike,
// and stays when the bond ends.
func TestIntegrationPactOfTheBladeBondsAMagicWeapon(t *testing.T) {
	bond := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.FeaturePactOfTheBlade, EntryID: entry}
	}
	touch := func(item uuid.UUID) game.ActionIntent { return bond(srd521.PactTouchEntry(item)) }
	table := func(t *testing.T) (*featureTable, uuid.UUID, uuid.UUID) {
		f := newWarlockTable(t, 3, map[string]any{"invocations": []string{srd521.FeaturePactOfTheBlade}}, "eldritch-blast", srd521.TrueStrikeSpell)
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,charisma}','18') WHERE id=$1`, f.actor)
		f.openFoe()
		f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
		sword := f.magic("Weapon, +1 (Longsword)", "weapon", "uncommon", boughtMagic("weapon-1-2-or-3", "plus-1", "longsword"))
		dagger := f.equip("dagger", "Dagger")
		f.exec(`UPDATE items SET equipped=true WHERE id=$1`, sword)
		return f, sword, dagger
	}

	t.Run("bond", func(t *testing.T) {
		f, sword, dagger := table(t)
		f.refused(touch(dagger), "no such magic weapon")
		f.refused(touch(uuid.New()), "no such magic weapon")
		f.refused(bond("magic/longsword"), "Simple or Martial Melee")
		strike := attackIntent(sword, "true-strike-radiant")
		f.refused(strike, "proficiency")

		// A conjured weapon is worth nothing, so True Strike refuses it.
		conjured := f.pactBonded()
		f.refused(attackIntent(conjured, "true-strike-radiant"), "at least 1 CP")
		f.exec(`UPDATE items SET equipped=true WHERE id=$1`, sword)
		f.refused(strike, "proficiency")

		request := f.request(f.previewIntent(touch(sword)), uuid.Nil)
		f.rollsBack(request, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"items", "DELETE"}, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"})
		request, result := f.races(request)
		f.replays(request, result)
		receipt := receiptAs[srd521.PactBladeReceipt](t, result)
		if receipt.Weapon != "longsword" || receipt.Item != "Weapon, +1 (Longsword)" || receipt.Ended != "longsword" || receipt.Kept || !strings.Contains(result.Narrative, "the weapon disappears") {
			t.Fatalf("receipt %+v %q", receipt, result.Narrative)
		}
		if saved := f.ledger(); saved.PactWeapon != "longsword" || !saved.PactMagic || f.pactMarks() != 1 || f.number(`SELECT count(*)::int FROM items WHERE id=$1`, conjured) != 0 {
			t.Fatalf("saved %+v, %d marks", saved, f.pactMarks())
		}
		f.refused(touch(sword), "already bonded")

		// Charisma 18 (+4), the bond's proficiency (+2) and the weapon's own +1.
		attack := f.previewIntent(attackIntent(sword))
		if !attack.Available || attack.Modifier.Value != 7 || !strings.Contains(strings.Join(attack.Options, " "), "Pact weapon") {
			t.Fatalf("attack preview %+v", attack)
		}
		hit := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(f.previewIntent(strike), f.target), 15, 4))
		if hit.Modifier.Value != 7 || hit.DamageType != "radiant" || hit.Damage != 9 {
			t.Fatalf("True Strike %+v", hit)
		}

		// Out of reach for a minute, it is an ordinary magic weapon again: Strength 16
		// (+3) and its bonus, with no proficiency.
		now := f.number(`SELECT ((day-1)*86400+hour*3600+minute*60+second)::int FROM campaign_time WHERE campaign_id=$1`, f.campaign)
		f.exec(`UPDATE items SET properties=properties||jsonb_build_object('srd521_pact_away',jsonb_build_object('profile','pact-away-v1','feet',6,'since',$2::int)) WHERE id=$1`, sword, now-60)
		if attack := f.previewIntent(attackIntent(sword)); !attack.Available || attack.Modifier.Value != 4 {
			t.Fatalf("after the bond lapsed %+v", attack)
		}
		f.refused(strike, "proficiency")
		f.refused(bond(srd521.PactBladeEnd), "no pact weapon")
		f.exec(`UPDATE items SET properties=properties-'srd521_pact_away' WHERE id=$1`, sword)

		ended := f.roll(f.request(f.previewIntent(bond(srd521.PactBladeEnd)), uuid.Nil))
		if r := receiptAs[srd521.PactBladeReceipt](t, ended); !r.Kept || r.Ended != "longsword" || !strings.Contains(ended.Narrative, "you keep the weapon") || f.pactMarks() != 0 || f.ledger().PactMagic {
			t.Fatalf("dismissed %+v %q", r, ended.Narrative)
		}

		// Death ends the bond, and the weapon stays.
		f.roll(f.request(f.previewIntent(touch(sword)), uuid.Nil))
		f.exec(`UPDATE player_characters SET hp=0,stats=jsonb_set(stats,'{srd521_death_saves}','{"failures":2}'::jsonb) WHERE id=$1`, f.actor)
		f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.DeathSave}), uuid.Nil))
		f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.DeathSave}), uuid.Nil), 2)
		if f.pactMarks() != 0 || f.ledger().PactMagic || f.number(`SELECT count(*)::int FROM items WHERE id=$1`, sword) != 1 {
			t.Fatalf("after death %+v", f.ledger())
		}
	})

	t.Run("in a fight", func(t *testing.T) {
		f, sword, dagger := table(t)
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		// A conjured weapon needs a free hand; a touched one doesn't.
		f.refused(bond("mace"), "Both of your hands are full")
		f.exec(`UPDATE items SET equipped=false WHERE id=$1`, dagger)
		if p := f.previewIntent(bond("mace")); !p.Available {
			t.Fatalf("with a free hand %+v", p)
		}
		f.exec(`UPDATE items SET equipped=true WHERE id=$1`, dagger)
		p := f.previewIntent(touch(sword))
		if !p.Available || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: "bonus-action", Amount: 1}}) {
			t.Fatalf("preview %+v", p)
		}
		f.roll(f.request(p, uuid.Nil))
		if budget := f.encounter().Budget; budget.BonusAction || !budget.Action || f.pactMarks() != 1 {
			t.Fatalf("budget %+v", budget)
		}
		f.refused(bond(srd521.PactBladeEnd), "Bonus Action is already spent")
		if hit := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, sword.String(), f.target, 15, 4)); hit.Modifier.Value != 7 || hit.Damage != 9 {
			t.Fatalf("attack %+v", hit)
		}
	})
}

// #1533, #1738: replacing Pact of the Blade ends its bond and the weapon
// disappears; nothing else changes.
func TestIntegrationReplacingPactOfTheBladeEndsTheBond(t *testing.T) {
	f := newWarlockTable(t, 3, map[string]any{"invocations": []string{srd521.FeaturePactOfTheBlade, srd521.FeatureArmorOfShadows}}, "eldritch-blast", "chill-touch")
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.FeaturePactOfTheBlade, EntryID: "longsword"}), uuid.Nil))
	var plain uuid.UUID
	f.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,'Dagger','weapon','common',false,'{"srd521_id":"dagger"}')RETURNING id`, f.campaign, f.actor).Scan(&plain))
	request := f.request(f.previewIntent(warlockChoice("replace-invocation/pact-of-the-blade/agonizing-blast:eldritch-blast")), uuid.Nil)
	f.rollsBack(request, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"items", "DELETE"}, [2]string{"turn_attempts", "INSERT"})
	receipt := receiptAs[srd521.CreationChoiceReceipt](t, f.roll(request))
	if len(f.pactItems()) != 0 || f.ledger().PactWeapon != "" || !slices.ContainsFunc(receipt.Warlock.Removed, func(g srd521.WarlockGrant) bool { return g.Kind == "proficiency" && g.ID == "longsword" }) {
		t.Fatalf("after replacement: %v %+v", f.pactItems(), receipt.Warlock)
	}
	if n := f.number(`SELECT count(*) FROM items WHERE id=$1`, plain); n != 1 {
		t.Fatal("an ordinary weapon disappeared")
	}
	if got := f.ledger().Invocations; !slices.Equal(got, []string{srd521.FeatureArmorOfShadows, "agonizing-blast:eldritch-blast"}) {
		t.Fatalf("invocations %v", got)
	}
}

// pactBonded conjures a Longsword for the table's Warlock and returns its item.
func (f *featureTable) pactBonded() uuid.UUID {
	f.t.Helper()
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.FeaturePactOfTheBlade, EntryID: "longsword"}), uuid.Nil))
	var item uuid.UUID
	f.must(testPool.QueryRow(context.Background(), `SELECT id FROM items WHERE player_character_id=$1 AND jsonb_exists(properties,'srd521_pact_weapon')`, f.actor).Scan(&item))
	// The table's own Longsword goes away, which leaves a hand free.
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1 AND item_type='weapon' AND id<>$2`, f.actor, item)
	return item
}

// #1531: each attack with the bonded pact weapon may deal Necrotic, Psychic or
// Radiant damage in place of the weapon's own type; no other weapon may, and
// Force is not offered.
func TestIntegrationPactWeaponAttackChoosesItsDamageType(t *testing.T) {
	f := newWarlockTable(t, 3, map[string]any{"invocations": []string{srd521.FeaturePactOfTheBlade}}, "eldritch-blast", "chill-touch")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,charisma}','18') WHERE id=$1`, f.actor)
	item := f.pactBonded()
	var plain uuid.UUID
	f.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,'Dagger','weapon','common',false,'{"srd521_id":"dagger"}')RETURNING id`, f.campaign, f.actor).Scan(&plain))
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, item.String(), f.target, 18, 1)
	for _, entry := range []string{item.String() + "+pact-force", plain.String() + "+pact-radiant"} {
		f.refused(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: entry}, "")
	}
	p := f.previewIntent(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: item.String() + "+pact-psychic"})
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "deals psychic damage") {
		t.Fatalf("preview: %+v", p)
	}
	hit := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, item.String()+"+pact-psychic", f.target, 15, 4))
	if hit.DamageType != "psychic" || hit.Outcome != "hit" || hit.Damage != 8 {
		t.Fatalf("psychic attack: %+v", hit)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 3)
	plainHit := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, item.String(), f.target, 15, 4))
	if plainHit.DamageType != "slashing" {
		t.Fatalf("an attack without a choice keeps the weapon's type: %+v", plainHit)
	}
}

// #1533: the bond ends when the weapon has been more than 5 feet away for a
// minute (a trusted ruling on the weapon) and when the Warlock dies; the
// conjured weapon disappears.
func TestIntegrationPactBondEndsAtDistanceAndDeath(t *testing.T) {
	f := newWarlockTable(t, 3, map[string]any{"invocations": []string{srd521.FeaturePactOfTheBlade}}, "eldritch-blast", "chill-touch")
	f.pactBonded()
	away := func(feet, since int) {
		f.exec(`UPDATE items SET properties=properties||jsonb_build_object('srd521_pact_away',jsonb_build_object('profile','pact-away-v1','feet',$2::int,'since',$3::int)) WHERE player_character_id=$1 AND jsonb_exists(properties,'srd521_pact_weapon')`, f.actor, feet, since)
	}
	clock := func() int {
		var now int
		f.must(testPool.QueryRow(context.Background(), `SELECT ((day-1)*86400+hour*3600+minute*60+second) FROM campaign_time WHERE campaign_id=$1`, f.campaign).Scan(&now))
		return now
	}
	now := clock()
	dismiss := game.ActionIntent{Kind: srd521.FeaturePactOfTheBlade, EntryID: srd521.PactBladeEnd}
	// 5 feet for any time, and 6 feet for 59 seconds, keep the bond.
	away(5, now-3600)
	if p := f.previewIntent(dismiss); !p.Available {
		t.Fatalf("5 feet: %+v", p)
	}
	away(6, now-59)
	if p := f.previewIntent(dismiss); !p.Available {
		t.Fatalf("6 feet for 59 seconds: %+v", p)
	}
	// 6 feet for 60 seconds ends it: nothing is left to dismiss, and a new bond
	// replaces the vanished weapon atomically.
	away(6, now-60)
	f.refused(dismiss, "no pact weapon")
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.FeaturePactOfTheBlade, EntryID: "greatsword"}), uuid.Nil))
	if got := f.pactItems(); !slices.Equal(got, []string{"greatsword"}) || f.ledger().PactWeapon != "greatsword" {
		t.Fatalf("after the new bond: %v %+v", got, f.ledger())
	}
	// An unreadable ruling never ends a bond.
	f.exec(`UPDATE items SET properties=properties||'{"srd521_pact_away":{"profile":"pact-away-v1","feet":6,"since":0,"extra":1}}'::jsonb WHERE player_character_id=$1 AND jsonb_exists(properties,'srd521_pact_weapon')`, f.actor)
	if p := f.previewIntent(dismiss); !p.Available {
		t.Fatalf("a ruling with an extra field ended the bond: %+v", p)
	}
	// Death ends it: the third failed Death Saving Throw.
	f.exec(`UPDATE player_characters SET hp=0,stats=jsonb_set(stats,'{srd521_death_saves}','{"failures":2}'::jsonb) WHERE id=$1`, f.actor)
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.DeathSave}), uuid.Nil))
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.DeathSave}), uuid.Nil), 2)
	if got := f.pactItems(); len(got) != 0 || f.ledger().PactWeapon != "" {
		t.Fatalf("after death: %v %+v", got, f.ledger())
	}
}

// #1516: Lifedrinker adds 1d6 of its chosen type to a pact weapon hit, once per
// turn, and may spend one Hit Die to heal its roll plus Constitution modifier,
// at least 1; with no Hit Die left nothing heals.
func TestIntegrationLifedrinkerDealsExtraDamageAndSpendsAHitDie(t *testing.T) {
	f := newWarlockTable(t, 9, map[string]any{"invocations": []string{srd521.FeaturePactOfTheBlade, "lifedrinker:necrotic"}}, "eldritch-blast", "chill-touch")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,charisma}','18') WHERE id=$1`, f.actor)
	item := f.pactBonded()
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.exec(`UPDATE player_characters SET hp=30 WHERE id=$1`, f.actor)
	f.act(combat.EncounterStart, item.String(), f.target, 18, 1)
	hp := func() int {
		var n int
		f.must(testPool.QueryRow(context.Background(), `SELECT hp FROM player_characters WHERE id=$1`, f.actor).Scan(&n))
		return n
	}
	hitDice := func() string {
		var n string
		f.must(testPool.QueryRow(context.Background(), `SELECT stats#>>'{srd521,hit_dice}' FROM player_characters WHERE id=$1`, f.actor).Scan(&n))
		return n
	}
	f.refused(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: "00000000-0000-0000-0000-000000000000+lifedrinker"}, "")
	before, dice := hp(), hitDice()
	// d20 15 hits; the longsword's d8 shows 4 (+4 Charisma), Lifedrinker's d6 5,
	// and the Hit Die d8 6: 6 + Constitution +2 = 8 Hit Points.
	hit := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, item.String()+"+lifedrinker-heal", f.target, 15, 4, 5, 6))
	if hit.Outcome != "hit" || hit.Lifedrinker == nil || hit.Lifedrinker.Damage != 5 || hit.Lifedrinker.DamageType != "necrotic" || hit.LifedrinkerHealed != 8 || hp() != before+8 || hitDice() == dice {
		t.Fatalf("hit: %+v hp %d -> %d hit dice %s -> %s", hit, before, hp(), dice, hitDice())
	}
	// A hit without the option deals no Lifedrinker damage.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 3)
	plain := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, item.String(), f.target, 15, 4))
	if plain.Lifedrinker != nil || plain.LifedrinkerHealed != 0 {
		t.Fatalf("plain: %+v", plain)
	}
	// With no Hit Die left the extra damage still lands and nothing heals.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 3)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,hit_dice}','0') WHERE id=$1`, f.actor)
	before = hp()
	dry := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, item.String()+"+lifedrinker-heal", f.target, 15, 4, 5))
	if dry.Lifedrinker == nil || dry.LifedrinkerHealed != 0 || hp() != before {
		t.Fatalf("no Hit Die: %+v hp %d -> %d", dry, before, hp())
	}
}

// #1526: Thirsting Blade lets the Attack action make two attacks with the
// bonded pact weapon, and only with it; a third attack and a second attack with
// another weapon are refused.
func TestIntegrationThirstingBladeAttacksTwiceWithThePactWeapon(t *testing.T) {
	f := newWarlockTable(t, 5, map[string]any{"invocations": []string{srd521.FeaturePactOfTheBlade, "thirsting-blade"}}, "eldritch-blast", "chill-touch")
	item := f.pactBonded()
	var dagger uuid.UUID
	f.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,'Dagger','weapon','common',true,'{"srd521_id":"dagger"}')RETURNING id`, f.campaign, f.actor).Scan(&dagger))
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, item.String(), f.target, 18, 1)
	attack := func(id uuid.UUID) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.MartialAttack, EntryID: id.String()}
	}
	budget := func() combat.TurnBudget {
		enc, err := game.ReadEncounter(context.Background(), testPool, f.campaign)
		f.must(err)
		return enc.Budget
	}
	f.act(srd521.MartialAttack, item.String(), f.target, 15, 4)
	if b := budget(); b.Attacks != 1 || !b.PactExtra || b.Action {
		t.Fatalf("after the first attack: %+v", b)
	}
	// The second attack of the action costs nothing more, and only with the pact weapon.
	f.refused(attack(dagger), "pact weapon only")
	f.refused(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: "damage"}, "pact weapon only")
	second := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, item.String(), f.target, 15, 4))
	if second.Outcome != "hit" || budget().Attacks != 0 || budget().PactExtra {
		t.Fatalf("second attack: %+v %+v", second, budget())
	}
	f.refused(attack(item), "")
	// A first attack with another weapon leaves no second attack.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 3)
	f.act(srd521.MartialAttack, dagger.String(), f.target, 15, 2)
	if b := budget(); b.Attacks != 0 || b.PactExtra {
		t.Fatalf("after a dagger: %+v", b)
	}
	f.refused(attack(item), "")
}
