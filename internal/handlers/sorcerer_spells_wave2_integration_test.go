//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The Sorcerer spell items of tracker #2151 that the cohort carries: Detect
// Thoughts (#1288), Enlarge (#1307) and a Slowed player's turn limits (#1402).
// The table is a level 5 Sorcerer (Charisma 16: Proficiency Bonus 3, spell
// attack +6, save DC 14; slots 4, 3 and 2). A die shows its face minus one, so
// face 15 hits Armor Class 14 and face 3 misses it.

func newCoverage5Table(t *testing.T, spells ...string) *featureTable {
	t.Helper()
	f := newSorcererTable(t, 5)
	f.entitleCasting(spells, nil)
	f.spellRuled(f.target)
	return f
}

// pouch gives the Sorcerer one record of coins.
func (f *featureTable) pouch(cp int) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	f.must(testPool.QueryRow(f.t.Context(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties,quantity)VALUES($1,$2,'Pouch','misc','common',jsonb_build_object('srd521_gold',0,'srd521_cp',$3::int),1)RETURNING id`, f.campaign, f.actor, cp).Scan(&id))
	return id
}

// thoughts adds one known creature with a Sense Thoughts ruling.
func (f *featureTable) thoughts(name, kind, barrier string, distance int) uuid.UUID {
	f.t.Helper()
	sense := map[string]any{"profile": "sense-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": false, "distance_feet": distance, "direction": "east", "barrier": barrier, "sense": "thoughts", "kind": kind}
	var id uuid.UUID
	f.must(testPool.QueryRow(f.t.Context(), `INSERT INTO npcs(campaign_id,name,hp,location_id,properties)VALUES($1,$2,10,$3,jsonb_build_object('srd521_sense',$4::jsonb))RETURNING id`, f.campaign, name, f.location(), encodeJSON(f.t, sense)).Scan(&id))
	f.exec(`UPDATE session_logs SET npcs_involved=array_append(npcs_involved,$2) WHERE campaign_id=$1 AND turn_number=1`, f.campaign, id)
	return id
}

// endConcentration ends the Sorcerer's Concentration as the server does when it
// is broken: the fixture has no end-of-concentration action.
func (f *featureTable) endConcentration() {
	f.t.Helper()
	f.exec(`UPDATE player_characters SET stats=stats#-'{srd521,casting,concentration}' WHERE id=$1`, f.actor)
}

func (f *featureTable) concentrationOf() *srd521.Concentration {
	f.t.Helper()
	return f.sheet().Concentration
}

// #1288: Sense Thoughts senses only the presence of thoughts of creatures that
// know a language or are telepathic, within 30 feet and past no blocking
// barrier, and never discloses a name, a place or a thought. The preview writes
// nothing; the cast and its Concentration commit once under failure, a race and
// a replay; the later Magic action senses again; the spell ending removes the
// sensing and nothing else.
func TestIntegrationDetectThoughtsSensesPresenceOnly(t *testing.T) {
	f := newCoverage5Table(t, "detect-thoughts")
	cast := func(entry string, slot int) *game.ActionPreview { return f.cast(entry, slot) }

	// No Copper Piece in the recorded coins, no cast. Reading a mind and probing
	// it are unavailable, and the spell needs a slot of level 2 or more.
	f.refused(castIntent("detect-thoughts", 2), "Copper Piece")
	pouch := f.pouch(1)
	for entry, want := range map[string]string{"detect-thoughts:read": "Choose one of the entitled spells", "detect-thoughts:probe": "Choose one of the entitled spells"} {
		f.refused(castIntent(entry, 2), want)
	}
	f.refused(castIntent("detect-thoughts", 1), "level 2")
	f.refused(castIntent("detect-thoughts:sense", 0), "concentration is required")

	language := f.thoughts("Alder", "language", "none", 20)
	f.thoughts("Birch", "telepathy", "none", 30)
	f.thoughts("Cedar", "language", "wood:1", 10) // 1 inch of wood does not block
	f.thoughts("Dogwood", "none", "none", 10)     // no language, no telepathy
	f.thoughts("Elm", "language", "none", 31)     // 31 feet
	stone := f.thoughts("Fir", "language", "stone:12", 10)
	f.thoughts("Gum", "telepathy", "lead:1", 10)
	f.thoughts("Hazel", "telepathy", "steel", 10) // an unreadable barrier is not guessed

	before := campaignSnapshot(t, f.campaign)
	p := cast("detect-thoughts", 2)
	disclosed := encodeJSON(t, p)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-2", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	for _, secret := range []string{"Alder", "Birch", "Cedar", "Dogwood", "Fir", "east"} {
		if strings.Contains(disclosed, secret) {
			t.Fatalf("the preview discloses %q: %s", secret, disclosed)
		}
	}
	request := f.request(p, f.actor)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	outcome := encodeJSON(t, receipt)
	if receipt.SlotLevel != 2 || len(receipt.Results) != 1 || receipt.Results[0].Outcome != "thoughts of 3 creatures are sensed within 30 feet; their content is not read" {
		t.Fatalf("receipt: %+v", receipt)
	}
	for _, secret := range []string{"Alder", "Birch", "Cedar", "Dogwood", "Fir", "Gum", "Hazel", "east"} {
		if strings.Contains(outcome, secret) || strings.Contains(result.Narrative, secret) {
			t.Fatalf("the receipt discloses %q: %s", secret, outcome)
		}
	}
	f.replays(request, result)
	c := f.concentrationOf()
	if c == nil || c.Spell != "detect-thoughts" || c.ExpiresAt-c.StartedAt != 60 || !slices.Equal(f.ledger().SlotsSpent, []int{0, 1}) {
		t.Fatalf("concentration %+v, slots %v", c, f.ledger().SlotsSpent)
	}
	// The Copper Piece is not used up.
	if got := f.number(`SELECT (properties->>'srd521_cp')::int FROM items WHERE id=$1`, pouch); got != 1 {
		t.Fatalf("copper left: %d", got)
	}

	// Sensing again is a Magic action with no slot, while concentrating, and
	// reads the rulings as they are now: one more foot of stone, one fewer creature.
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_sense,barrier}','"metal:1"') WHERE id=$1`, language)
	again := cast("detect-thoughts:sense", 0)
	if !again.Available || !slices.Equal(again.Costs, []game.ActionCost{{ResourceID: "magic-action", Amount: 1}}) {
		t.Fatalf("sense again preview: %+v", again)
	}
	second := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(again, f.actor)))
	if second.SlotLevel != 0 || second.Results[0].Outcome != "thoughts of 2 creatures are sensed within 30 feet; their content is not read" || !slices.Equal(f.ledger().SlotsSpent, []int{0, 1}) {
		t.Fatalf("sense again: %+v", second)
	}
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_sense,barrier}','"stone:11"') WHERE id=$1`, stone)
	if r := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(cast("detect-thoughts:sense", 0), f.actor))); r.Results[0].Outcome != "thoughts of 3 creatures are sensed within 30 feet; their content is not read" {
		t.Fatalf("a thinner barrier: %+v", r.Results)
	}

	// A single creature is named as one, and none is not a proof of absence.
	f.exec(`DELETE FROM npcs WHERE properties ? 'srd521_sense' AND id<>$1`, language)
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_sense,barrier}','"none"') WHERE id=$1`, language)
	if r := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(cast("detect-thoughts:sense", 0), f.actor))); r.Results[0].Outcome != "thoughts of a creature are sensed within 30 feet; their content is not read" {
		t.Fatalf("one creature: %+v", r.Results)
	}
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_sense,kind}','"none"') WHERE id=$1`, language)
	if r := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(cast("detect-thoughts:sense", 0), f.actor))); !strings.Contains(r.Results[0].Outcome, "does not establish that none are present") {
		t.Fatalf("no creature: %+v", r.Results)
	}

	// Ending the Concentration ends the sensing only: nothing else the spell
	// had touched (the coins, the ruled creature) changes, and sensing again is
	// refused.
	snapshot := f.number(`SELECT count(*) FROM npcs WHERE campaign_id=$1`, f.campaign)
	f.endConcentration()
	if f.concentrationOf() != nil || f.number(`SELECT (properties->>'srd521_cp')::int FROM items WHERE id=$1`, pouch) != 1 || f.number(`SELECT count(*) FROM npcs WHERE campaign_id=$1`, f.campaign) != snapshot {
		t.Fatal("ending the spell changed more than the sensing")
	}
	f.refused(castIntent("detect-thoughts:sense", 0), "concentration is required")

	// It is cast outside an encounter.
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(castIntent("detect-thoughts", 2), "outside encounters only")
}

// #1307: Enlarge grows a willing character one size category for a minute of
// Concentration. It has Advantage on Strength checks and Strength saving
// throws and deals an extra 1d4 with its weapons and Unarmed Strikes on a hit;
// a miss, a spell attack and the other abilities get nothing.
func TestIntegrationEnlargeAdvantageAndDamage(t *testing.T) {
	// The Sorcerer fixture makes no weapon attacks, and the Druid also holds
	// Enlarge on its printed list, so the Druid fixture plays this one.
	f := newResourceTable(t, "druid", 5, 16)
	casting := map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{"profile": srd521.DruidCastProfile, "isolated_entitlement": true, "spells": []string{"enlarge-reduce"}, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, casting))
	f.openFoe()
	f.spellRuled(f.target)
	enlarge := castIntent("enlarge-reduce:enlarge", 2)

	// A character with no stated size, or one that cannot grow, is not offered:
	// size is never inferred. Reduce is unavailable.
	f.refused(enlarge, "No eligible")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_size}','"gargantuan"') WHERE id=$1`, f.actor)
	f.refused(enlarge, "No eligible")
	f.refused(castIntent("enlarge-reduce:reduce", 2), "Choose one of the entitled spells")
	f.refused(castIntent("enlarge-reduce", 2), "Choose one of the entitled spells")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_size}','"medium"') WHERE id=$1`, f.actor)
	if s := f.sheet(); s.Size != "medium" || s.EnlargedBy != "" {
		t.Fatalf("before: %q %q", s.Size, s.EnlargedBy)
	}
	dagger := f.equip("dagger", "Dagger")
	hp := func() int { return f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) }
	strength := game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "strength"}
	dexteritySave := game.ActionIntent{Kind: srd521.SavingThrow, Ability: "dexterity"}
	strengthSave := game.ActionIntent{Kind: srd521.SavingThrow, Ability: "strength"}
	rolledMode := func(intent game.ActionIntent, faces ...int) string {
		t.Helper()
		target := uuid.Nil
		if intent.Kind == srd521.SavingThrow {
			target = f.actor
		}
		r := receiptAs[srd521.CheckReceipt](t, f.roll(f.request(f.previewIntent(intent), target), faces...))
		return r.Mode
	}
	if rolledMode(strength, 9) != "ordinary" {
		t.Fatal("a plain Strength check has Advantage")
	}

	// The cast: only the character is offered; a foe is refused.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(enlarge)
	if !p.Available || p.MaxTargets > 1 || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-2", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	for _, target := range p.Targets {
		if target.ID != f.actor {
			t.Fatalf("a creature other than a willing character is offered: %+v", target)
		}
	}
	foe := f.request(p, f.target)
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, foe); err == nil {
		t.Fatal("Enlarge was confirmed on a foe")
	}
	strengthBefore := f.sheet().Abilities["strength"]
	request := f.request(p, f.actor)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if receipt.SlotLevel != 2 || len(receipt.Results) != 1 || !strings.Contains(receipt.Results[0].Outcome, "grows to large") {
		t.Fatalf("receipt: %+v", receipt)
	}
	f.replays(request, result)
	c := f.concentrationOf()
	if c == nil || c.Spell != "enlarge-reduce" || c.Choice != "enlarge" || !slices.Equal(c.RecipientIDs, []string{f.actor.String()}) || c.ExpiresAt-c.StartedAt != 60 {
		t.Fatalf("concentration: %+v", c)
	}
	if s := f.sheet(); s.Size != "large" || s.EnlargedBy == "" || s.Abilities["strength"].Score != strengthBefore.Score {
		t.Fatalf("after: size %q by %q", s.Size, s.EnlargedBy)
	}

	// Strength checks and saves have Advantage, announced by the preview; the
	// other abilities do not.
	if p := f.previewIntent(strength); !strings.Contains(strings.Join(p.Options, " "), "Enlarge: Advantage") {
		t.Fatalf("Strength preview: %+v", p.Options)
	}
	if p := f.previewIntent(dexteritySave); strings.Contains(strings.Join(p.Options, " "), "Enlarge") {
		t.Fatalf("Dexterity preview: %+v", p.Options)
	}
	if got := rolledMode(strength, 3, 14); got != "advantage" {
		t.Fatalf("Strength check: %s", got)
	}
	if got := rolledMode(dexteritySave, 9); got != "ordinary" {
		t.Fatalf("Dexterity save: %s", got)
	}
	if got := rolledMode(strengthSave, 3, 14); got != "advantage" {
		t.Fatalf("Strength save: %s", got)
	}

	// The effect goes on into an encounter, where weapons are used.
	f.act(combat.EncounterStart, "", f.target, 18, 1)

	// A weapon hit adds 1d4: d20 15 hits Armor Class 14, the Dagger's d4 shows 3,
	// Enlarge's shows 2. The extra die is a separate part that the foe takes.
	start := hp()
	hit := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, dagger.String(), f.target, 15, 3, 2))
	if hit.Outcome != "hit" || hit.Enlarge == nil || hit.Enlarge.Damage != 2 || hit.Enlarge.Taken != 2 || hit.Enlarge.DamageType != hit.DamageType || start-hp() != hit.Damage+2 || !slices.Contains(hit.SourceIDs, srd521.EnlargeSource) {
		t.Fatalf("hit: %+v extra %+v hp %d to %d", hit, hit.Enlarge, start, hp())
	}
	// A miss deals nothing extra and rolls no extra die.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	miss := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, dagger.String(), f.target, 3))
	if miss.Outcome != "miss" || miss.Enlarge != nil {
		t.Fatalf("miss: %+v", miss)
	}
	// An Unarmed Strike adds it too: d20 15, no damage die, Enlarge's d4 shows 4.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	start = hp()
	unarmed := receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, "damage", f.target, 15, 4))
	strike := unarmed.Attack
	if strike == nil || strike.Outcome != "hit" || strike.Enlarge == nil || strike.Enlarge.Damage != 4 || start-hp() != strike.Damage+4 {
		t.Fatalf("unarmed: %+v", strike)
	}
	// The Concentration ending ends the size and the Advantage.
	f.endConcentration()
	if s := f.sheet(); s.Size != "medium" || s.EnlargedBy != "" {
		t.Fatalf("after the spell: %q %q", s.Size, s.EnlargedBy)
	}
}

// slowPlayer puts a live Slow, cast by the foe, on the player.
func (f *featureTable) slowPlayer() {
	f.t.Helper()
	f.trusted(func(_ pgx.Tx, encounter *combat.Encounter) error {
		encounter.AddTurnEffect(combat.TurnEffect{ID: "slow-1", Kind: combat.TurnEffectSlow, Spell: srd521.SlowSpell, CasterID: f.target, TargetID: f.actor}, srd521.EncounterRoundsPerMinute)
		return nil
	})
}

// #1402: no player action slows the player (a foe casts no Slow), so this puts
// the effect on the player directly and plays its turn limits: an action or a
// Bonus Action, not both, and a 25 percent failure of a spell with a Somatic
// component that spends its costs and refunds nothing.
func TestIntegrationSlowedPlayerTurnLimits(t *testing.T) {
	f := newCoverage5Table(t, "fire-bolt", "enlarge-reduce")
	f.spend(map[string]any{"metamagic": []string{"subtle-spell", "seeking-spell"}})
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_size}','"medium"') WHERE id=$1`, f.actor)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.slowPlayer()
	innate := game.ActionIntent{Kind: combat.EncounterInnateSorcery}

	// A Bonus Action first leaves no action, and the reverse.
	f.act(combat.EncounterInnateSorcery, "", uuid.Nil)
	f.refused(castIntent("fire-bolt", 0), srd521.SlowTurnRefusal)
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)

	// A d100 of 26 passes; the cast resolves as usual (the draw, then the attack
	// d20 and the damage dice) and the receipt keeps the draw.
	before := campaignSnapshot(t, f.campaign)
	p := f.cast("fire-bolt", 0)
	if !p.Available || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{26, 15, 4, 4}, actionStages...)
	request, result := f.races(request, 26, 15, 4, 4)
	kept := receiptAs[srd521.CohortCastReceipt](t, result)
	if kept.SlowCast == nil || kept.SlowCast.Failed || kept.SlowCast.Percent != 26 || kept.Total != 8 {
		t.Fatalf("passed: %+v slow %+v", kept, kept.SlowCast)
	}
	f.replays(request, result)
	// The action is spent, so no Bonus Action follows (the first Innate Sorcery
	// has run out).
	f.spend(map[string]any{"innate_sorcery_until": 0})
	f.refused(innate, srd521.SlowTurnRefusal)

	// The injected 25 fails: the slot-free cantrip's action is spent, nothing
	// is dealt and nothing is refunded.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	failed := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("fire-bolt", 0), f.target), 25))
	if failed.SlowCast == nil || !failed.SlowCast.Failed || failed.SlowCast.Percent != 25 || !failed.SlowCast.CostSpent || failed.Total != 0 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp || !strings.Contains(failed.Results[0].Outcome, "too slow") {
		t.Fatalf("failed: %+v slow %+v", failed, failed.SlowCast)
	}
	f.refused(castIntent("fire-bolt", 0), "no eligible action")

	// A spell with a slot: the failed Enlarge spends its slot, starts no
	// Concentration and changes no size.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	slots := slices.Clone(f.ledger().SlotsSpent)
	lost := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("enlarge-reduce:enlarge", 2), f.actor), 1))
	if lost.SlowCast == nil || !lost.SlowCast.Failed || lost.After != nil || f.concentrationOf() != nil || f.sheet().EnlargedBy != "" || slices.Equal(f.ledger().SlotsSpent, slots) || lost.SlotsAfter != lost.SlotsBefore-1 {
		t.Fatalf("failed Enlarge: %+v slots %v to %v", lost, slots, f.ledger().SlotsSpent)
	}

	// Subtle Spell takes the Somatic component away: no draw, no failure.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	subtle := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("fire-bolt+subtle-spell", 0), f.target), 15, 15, 4, 4))
	if subtle.SlowCast == nil || subtle.SlowCast.Somatic || subtle.SlowCast.Failed || subtle.SlowCast.Percent != 0 || subtle.Total != 8 {
		t.Fatalf("Subtle: %+v", subtle.SlowCast)
	}

	// Without Slow the turn is not limited and no draw is made.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.trusted(func(_ pgx.Tx, encounter *combat.Encounter) error {
		encounter.TurnEffects = nil
		return nil
	})
	free := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("fire-bolt", 0), f.target), 15, 15, 4, 4))
	if free.SlowCast != nil || free.Total != 8 {
		t.Fatalf("free: %+v", free)
	}
	f.act(combat.EncounterInnateSorcery, "", uuid.Nil)
}
