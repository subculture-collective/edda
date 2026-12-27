//go:build integration

package handlers_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// scrollReaction answers what waits with a scroll of a Reaction spell.
func (e *circleEnv) scrollReaction(kind string, scroll uuid.UUID) game.ActionIntent {
	return game.ActionIntent{ActorID: e.mira, Kind: kind, ItemID: scroll}
}

// scrollOffered previews the answer and checks its costs and that it changes
// nothing.
func (e *circleEnv) scrollOffered(intent game.ActionIntent, words ...string) {
	e.t.Helper()
	before, calls := campaignSnapshot(e.t, e.campaign), e.dice.calls
	p := e.prepare(intent)
	options := strings.Join(p.Options, " ")
	want := []game.ActionCost{{ResourceID: "reaction", Amount: 1}, {ResourceID: "item:" + intent.ItemID.String(), Amount: 1}}
	if !p.Available || !slices.Equal(p.Costs, want) || campaignSnapshot(e.t, e.campaign) != before || e.dice.calls != calls {
		e.t.Fatalf("preview: %+v", p)
	}
	for _, word := range words {
		if !strings.Contains(options, word) {
			e.t.Fatalf("preview lacks %q: %s", word, options)
		}
	}
}

// reactionStages are the writes of a Reaction read from a scroll.
var reactionStages = [][2]string{{"items", "UPDATE"}, {"player_characters", "UPDATE"}, {"session_logs", "INSERT"}}

// A Warlock who doesn't know Hellish Rebuke and has no Pact Magic slot answers a
// hit with a scroll of it, at the scroll's level and save DC. A scroll above
// their spell level needs a check, and a failed one spends the Reaction.
func TestIntegrationHellishRebukeFromAScroll(t *testing.T) {
	e := newWarlockEnv(t, "Hellish Rebuke scroll", warlockOptions{level: 5, charisma: 16}, "chill-touch")
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,pact_slots_spent}','2') WHERE id=$1`, e.mira)
	rival := startWaveEncounter(t, e, false)
	// Without the scroll the hit opens nothing.
	if e.hitPlayer(15); e.encounter().DamagedPending() {
		t.Fatal("a window opened with no way to answer")
	}
	scroll := e.scroll(e.mira, srd521.HellishRebukeSpell, 1, "")
	rebuke := e.scrollReaction(combat.EncounterHellishRebuke, scroll)
	e.denied(rebuke, "No eligible reaction is pending")
	if e.hitPlayer(15); !e.encounter().DamagedPending() {
		t.Fatalf("no window: %+v", e.encounter().Reaction)
	}
	e.denied(e.rebuke(1), "")
	e.denied(e.scrollReaction(combat.EncounterShield, scroll), "")
	e.denied(e.scrollReaction(combat.EncounterHellishRebuke, uuid.New()), "not one of your items")
	e.scrollOffered(rebuke, "2d10 Fire", "save DC 13", "used up")

	// 10 + 1 fails against 13: two 10s.
	e.dice.face = 10
	request := e.request(rebuke)
	e.failsWhole(request, reactionStages...)
	cast := e.confirmRaced(request)
	e.dice.face = 3
	if cast.Spell != srd521.HellishRebukeSpell || cast.SlotLevel != 1 || cast.Total != 20 || cast.Scroll == nil || !cast.Scroll.Cast || cast.Scroll.Check != nil || e.hp(rival) != "180" || e.quantityOf(scroll) != "0" || e.warlockLedger().PactSlotsSpent != 2 {
		t.Fatalf("cast: %+v hp %s", cast, e.hp(rival))
	}
	if enc := e.encounter(); enc.Reaction.Pending != nil || !enc.Active().Player {
		t.Fatalf("after: %+v", enc.Reaction)
	}

	// Level 4 is above a level 5 Warlock's level 3: a Charisma check, DC 14.
	high := e.scroll(e.mira, srd521.HellishRebukeSpell, 4, "")
	e.hitPlayer(15)
	e.scrollOffered(e.scrollReaction(combat.EncounterHellishRebuke, high), "5d10 Fire", "save DC 15", "DC 14")
	failed := e.confirmTwice(e.request(e.scrollReaction(combat.EncounterHellishRebuke, high)))
	cast = receiptAs[srd521.CohortCastReceipt](t, failed)
	if cast.Scroll == nil || cast.Scroll.Cast || cast.Total != 0 || e.hp(rival) != "180" || e.quantityOf(high) != "0" || !strings.Contains(failed.Narrative, "Your Reaction is spent") || !e.encounter().Active().Player {
		t.Fatalf("failed reading: %+v %s", cast.Scroll, failed.Narrative)
	}
	// The stale request of a scroll that changed is refused.
	high = e.scroll(e.mira, srd521.HellishRebukeSpell, 4, "")
	e.hitPlayer(15)
	stale := e.request(e.scrollReaction(combat.EncounterHellishRebuke, high))
	e.exec(`UPDATE items SET properties=jsonb_set(properties,'{srd521_scroll,level}','5') WHERE id=$1`, high)
	e.refused(stale)
	e.exec(`UPDATE items SET properties=jsonb_set(properties,'{srd521_scroll,level}','4') WHERE id=$1`, high)
	// A check of 15 + 3 reads it; the foe's 15 + 1 then saves for half of 5d10.
	e.dice.face = 15
	e.dice.queue = []int{15, 15, 10, 10, 10, 10, 10}
	cast = receiptAs[srd521.CohortCastReceipt](t, e.confirm(e.request(e.scrollReaction(combat.EncounterHellishRebuke, high))))
	e.dice.face = 3
	if !cast.Scroll.Cast || cast.Scroll.Check == nil || cast.SlotLevel != 4 || e.hp(rival) != "155" {
		t.Fatalf("read with a check: %+v hp %s", cast, e.hp(rival))
	}
}

// Counterspell from a scroll uses the scroll's save DC, 15 at level 3. When the
// reading fails, the foe's spell takes effect.
func TestIntegrationCounterspellFromAScroll(t *testing.T) {
	e := newWarlockEnv(t, "Counterspell scroll", warlockOptions{level: 5, charisma: 10}, "chill-touch")
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,pact_slots_spent}','2') WHERE id=$1`, e.mira)
	scroll := e.scroll(e.mira, srd521.CounterspellSpell, 3, "")
	priest := e.rosterFoe("Acolyte", srd521.FoePriestAcolyte, 5, 30)
	if e.hitPlayer(3); !e.encounter().FoeSpellPending() || e.npcHP(priest) != 5 {
		t.Fatalf("no window: %+v", e.encounter().Reaction)
	}
	counter := e.scrollReaction(combat.EncounterCounterspell, scroll)
	e.scrollOffered(counter, "DC 15", "used up")
	request := e.request(counter)
	e.failsWhole(request, reactionStages...)
	result := e.confirmTwice(request)
	cast := receiptAs[srd521.CohortCastReceipt](t, result)
	if cast.Spell != srd521.CounterspellSpell || cast.SlotLevel != 3 || cast.Scroll == nil || !cast.Scroll.Cast || e.npcHP(priest) != 5 || e.quantityOf(scroll) != "0" || e.warlockLedger().PactSlotsSpent != 2 || !strings.Contains(result.Narrative, "= 4 against DC 15)") || !e.encounter().Active().Player {
		t.Fatalf("cast: %+v; %s", cast, result.Narrative)
	}

	// A level 5 scroll needs a check against 15; 3 fails.
	e = newWarlockEnv(t, "Counterspell scroll failed", warlockOptions{level: 5, charisma: 10}, "chill-touch")
	high := e.scroll(e.mira, srd521.CounterspellSpell, 5, "")
	priest = e.rosterFoe("Acolyte", srd521.FoePriestAcolyte, 5, 30)
	e.hitPlayer(3)
	failed := e.confirmTwice(e.request(e.scrollReaction(combat.EncounterCounterspell, high)))
	cast = receiptAs[srd521.CohortCastReceipt](t, failed)
	if cast.Scroll == nil || cast.Scroll.Cast || e.npcHP(priest) != 11 || e.quantityOf(high) != "0" || e.warlockLedger().PactSlotsSpent != 0 || !strings.Contains(failed.Narrative, "Your Reaction is spent") || !strings.Contains(failed.Narrative, "regains 6 Hit Points") {
		t.Fatalf("failed reading: %+v hp %d; %s", cast.Scroll, e.npcHP(priest), failed.Narrative)
	}
}

// Shield from a scroll turns the hit that waits into a miss and spends none of
// the Wizard's slots. When the reading fails, the hit lands.
func TestIntegrationShieldFromAScroll(t *testing.T) {
	f := newWizardCastTable(t)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,spellbook,prepared}','["magic-missile"]') WHERE id=$1`, f.actor)
	e := &circleEnv{t: t, campaign: f.campaign, location: f.location(), mira: f.actor, dice: &cohortDice{face: 3}}
	scroll := e.scroll(e.mira, srd521.ShieldSpell, 1, "")
	startWaveEncounter(t, e, false)
	resources := e.encode(e.sheetOf(e.mira).Resources)
	hp := e.playerHP()
	if e.hitPlayer(12); !e.encounter().ShieldPending() {
		t.Fatalf("no window: %+v", e.encounter().Reaction)
	}
	e.denied(e.shieldIntent(1), "")
	shield := e.scrollReaction(combat.EncounterShield, scroll)
	e.scrollOffered(shield, "the hit becomes a miss", "used up")
	// The terminal prepares the same answer.
	if p, err := e.engine().PreviewFight(t.Context(), e.campaign, game.ActionIntent{Kind: combat.EncounterShield, ItemID: scroll}); err != nil || !reflect.DeepEqual(p, e.prepare(shield)) {
		t.Fatalf("terminal: %+v %v", p, err)
	}
	request := e.request(shield)
	e.failsWhole(request, reactionStages...)
	cast := e.confirmRaced(request)
	if cast.Spell != srd521.ShieldSpell || cast.Scroll == nil || !cast.Scroll.Cast || e.playerHP() != hp || e.quantityOf(scroll) != "0" || e.encode(e.sheetOf(e.mira).Resources) != resources {
		t.Fatalf("cast: %+v hp %d", cast, e.playerHP())
	}

	// Level 7 is above the Wizard's level 6: an Intelligence check, DC 17.
	high := e.scroll(e.mira, srd521.ShieldSpell, 7, "")
	e.hitPlayer(12)
	failed := e.confirmTwice(e.request(e.scrollReaction(combat.EncounterShield, high)))
	receipt := receiptAs[srd521.CohortCastReceipt](t, failed)
	if receipt.Scroll == nil || receipt.Scroll.Cast || e.playerHP() != hp-1 || e.quantityOf(high) != "0" || !strings.Contains(failed.Narrative, "the attack still hits") || e.encounter().Shielded(e.mira) || !e.encounter().Active().Player || e.encode(e.sheetOf(e.mira).Resources) != resources {
		t.Fatalf("failed reading: %+v hp %d; %s", receipt.Scroll, e.playerHP(), failed.Narrative)
	}
}

// Feather Fall from a scroll answers a declared fall outside a fight.
func TestIntegrationFeatherFallFromAScroll(t *testing.T) {
	f := newWizardCastTable(t)
	e := &circleEnv{t: t, campaign: f.campaign, location: f.location(), mira: f.actor, dice: &cohortDice{face: 3}}
	scroll := e.scroll(e.mira, srd521.FeatherFallSpell, 1, "")
	intent := scrollIntent(srd521.FeatherFallSpell, scroll)
	intent.ActorID = e.mira
	e.denied(intent, "falling")
	fall := e.declareFall(e.mira, 200)
	e.scrollOffered(intent, "used up")
	cast := e.confirmRaced(e.request(intent, e.mira))
	if cast.Scroll == nil || !cast.Scroll.Cast || cast.SlotLevel != 1 || e.quantityOf(scroll) != "0" {
		t.Fatalf("cast: %+v", cast)
	}
	landed := receiptAs[srd521.FallReceipt](t, e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.FallResolve, EntryID: fall})))
	if !landed.FeatherFall || landed.Damage != 0 || landed.ProneAfter {
		t.Fatalf("landing: %+v", landed)
	}
}

// True Strike from a scroll is the reader's own weapon attack. A found scroll's
// Radiant dice are a level 11 Wizard's, a scribed one's its scribe's.
func TestIntegrationTrueStrikeFromAScroll(t *testing.T) {
	f := newWizardCastTable(t)
	scroll := f.scrollOf(srd521.TrueStrikeSpell, 0)
	sword := attackIntent(f.equip("longsword", "Longsword"), "true-strike-normal")
	sword.ItemID = scroll
	f.refused(sword, "proficiency")
	staff := f.equip("quarterstaff", "Quarterstaff")
	intent := attackIntent(staff, "true-strike-normal")
	f.refused(intent, "don't have the True Strike cantrip")
	intent.ItemID = scroll
	plain := attackIntent(staff)
	plain.ItemID = scroll
	f.refused(plain, "Only a spell")
	other := attackIntent(staff, "true-strike-normal")
	other.ItemID = f.scrollOf("fire-bolt", 0)
	f.refused(other, "does not hold True Strike")
	f.act(combat.EncounterStart, "", f.target, 18, 1)

	resources := f.encode(f.sheet().Resources)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(intent)
	options := strings.Join(p.Options, " ")
	if !p.Available || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: "magic-action", Amount: 1}, {ResourceID: "item:" + scroll.String(), Amount: 1}}) || p.Modifier.Value != 4 || !strings.Contains(options, "+2d6 Radiant") || !strings.Contains(options, "Read the Spell Scroll of True Strike") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	// The terminal offers the same attack as the API.
	if terminal, err := f.featureEngine().PreviewWeaponAttack(t.Context(), f.campaign, staff, "true-strike-normal+scroll:"+scroll.String()); err != nil || !reflect.DeepEqual(terminal, f.offered(intent)) {
		t.Fatalf("terminal: %+v %v", terminal, err)
	}
	request := f.request(p, f.target)
	faces := []int{15, 5, 4, 3}
	f.rollsBack(request, faces, [2]string{"items", "UPDATE"}, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	hp := f.foeHP()
	request, result := f.races(request, faces...)
	f.replays(request, result)
	hit := receiptAs[srd521.AttackReceipt](t, result)
	if hit.Outcome != "hit" || hit.TrueStrike == nil || hit.Scroll == nil || !hit.Scroll.Cast || hp-f.foeHP() != 12 || f.number(`SELECT quantity FROM items WHERE id=$1`, scroll) != 0 || f.encode(f.sheet().Resources) != resources || !strings.Contains(result.Narrative, "Cast from a Spell Scroll, which is used up.") {
		t.Fatalf("hit: %+v; %s", hit, result.Narrative)
	}
	f.refused(intent, "not one of your items")

	// A level 1 Wizard's scroll adds no Radiant dice.
	f.passTurn(1)
	scribed := f.item("Spell Scroll", `{"srd521_id":"spell-scroll","srd521_scroll":{"spell":"true-strike","level":0},"srd521_scroll_scribe":{"spell":"true-strike","class":"wizard","character_level":1,"save_dc":13,"attack_bonus":5}}`, false)
	intent.ItemID = scribed
	p = f.previewIntent(intent)
	if options := strings.Join(p.Options, " "); !p.Available || p.Modifier.Value != 4 || strings.Contains(options, "d6 Radiant") || !strings.Contains(options, "its level 1 scribe") {
		t.Fatalf("scribed: %+v", p)
	}
	hp = f.foeHP()
	if hit := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(p, f.target), 15, 5)); hit.Outcome != "hit" || hp-f.foeHP() != 5 {
		t.Fatalf("scribed hit: %+v", hit)
	}
}
