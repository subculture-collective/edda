//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// paladin adds a level 11 Paladin class feature fixture as another character of
// the owner, within 5 feet, with spent Channel Divinity uses and Lay On Hands
// points.
func (e *circleEnv) paladin(name string, channelSpent, laySpent int) uuid.UUID {
	e.t.Helper()
	stats := e.encode(map[string]any{"srd521": map[string]any{
		"class": "paladin", "fighting_style": "", "skills": []string{"athletics", "insight"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": 11,
		"abilities": map[string]int{"strength": 16, "dexterity": 14, "constitution": 14, "intelligence": 10, "wisdom": 12, "charisma": 16},
		"features":  map[string]any{"profile": srd521.FeatureFixtureProfile, "isolated_entitlement": true, "armor_class": 14, "channel_divinity_spent": channelSpent, "lay_on_hands_spent": laySpent},
	}, "custom": map[string]int{"keep": 7}})
	id := e.character(name, []byte(stats), 11, 92, 85000)
	e.exec(`UPDATE player_characters SET hp=30,stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, id, e.encode(e.targetRuling(5, "none", true)))
	return id
}

func (e *circleEnv) features(id uuid.UUID) srd521.FeatureFixture {
	e.t.Helper()
	var raw []byte
	e.must(testPool.QueryRow(context.Background(), `SELECT stats#>'{srd521,features}' FROM player_characters WHERE id=$1`, id).Scan(&raw))
	var f srd521.FeatureFixture
	e.must(json.Unmarshal(raw, &f))
	return f
}

// #926: Prayer of Healing gives each recipient the Short Rest benefit from the
// spell's own event: one Channel Divinity use comes back, not all of them,
// no hour passes beyond the 10 minute casting, and no other rest state moves.
func TestIntegrationPrayerOfHealingShortRestBenefit(t *testing.T) {
	e := newCircleEnv(t, "Prayer short rest")
	ser := e.paladin("Ser", 3, 7)
	// The Fighter fixture is not a class feature fixture: it heals and gets no rest.
	e.exec(`UPDATE player_characters SET hp=3 WHERE id=$1`, e.bram)
	full := e.paladin("Full", 1, 7)
	e.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, full)
	before := campaignSnapshot(t, e.campaign)
	p := e.prepare(e.spell("prayer-of-healing", 2))
	spend := map[uuid.UUID]int{ser: 2, full: 1}
	for _, target := range p.Targets {
		if spend[target.ID] > 0 && target.PrayerHitDice != 11 {
			t.Fatalf("actual available dice weren't offered: %+v", target)
		}
	}
	if !p.Available || e.dice.calls != 0 || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("preview wrote or rolled: %+v", p)
	}
	// A failed history write leaves everything as it was.
	req := e.request(e.spell("prayer-of-healing", 2), ser, e.bram, e.mira, full)
	for _, invalid := range []map[uuid.UUID]int{{uuid.New(): 1}, {ser: 12}, {e.bram: 1}, {ser: 0}} {
		req.PrayerHitDice = invalid
		if _, err := e.engine().ConfirmAction(context.Background(), e.campaign, req); !errors.Is(err, engine.ErrActionRefresh) || campaignSnapshot(t, e.campaign) != before {
			t.Fatalf("invalid spend committed: %v", err)
		}
	}
	fresh := req
	fresh.PrayerHitDice = spend
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,hit_dice}','10') WHERE id=$1`, ser)
	if _, err := e.engine().ConfirmAction(context.Background(), e.campaign, fresh); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale spend preview: %v", err)
	}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,hit_dice}','11') WHERE id=$1`, ser)
	before = campaignSnapshot(t, e.campaign)
	req = e.request(e.spell("prayer-of-healing", 2), ser, e.bram, e.mira, full)
	req.PrayerHitDice = spend
	for _, stage := range []uuid.UUID{e.mira, ser} {
		restore := rejectWriteTo(t, stage)
		_, failure := e.engine().ConfirmAction(context.Background(), e.campaign, req)
		restore()
		if failure == nil || campaignSnapshot(t, e.campaign) != before {
			t.Fatalf("cost/recipient write failure partially committed: %v", failure)
		}
	}
	restore := rejectHistory(t, "Prayer of Healing")
	_, failure := e.engine().ConfirmAction(context.Background(), e.campaign, req)
	restore()
	if failure == nil || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("history failure partially committed: %v", failure)
	}
	if got := e.features(ser); got.ChannelDivinitySpent != 3 {
		t.Fatalf("rollback kept a recovered use: %+v", got)
	}
	type raced struct {
		result *engine.TurnResult
		err    error
	}
	results := make(chan raced, 2)
	sameEngine := e.engine()
	for range 2 {
		go func() {
			result, err := sameEngine.ConfirmAction(context.Background(), e.campaign, req)
			results <- raced{result, err}
		}()
	}
	one, two := <-results, <-results
	if one.err != nil {
		one, two = two, one
	}
	if one.err != nil || (two.err != nil && !errors.Is(two.err, engine.ErrTurnInProgress)) ||
		(two.err == nil && !sameTurnResult(one.result, two.result)) {
		t.Fatalf("same-ID concurrent cast: %v / %v", one.err, two.err)
	}
	cast := receiptAs[srd521.CohortCastReceipt](t, one.result)
	got := e.features(ser)
	if got.ChannelDivinitySpent != 2 || got.LayOnHandsSpent != 7 {
		t.Fatalf("Short Rest benefit: %+v", got)
	}
	serEntry := ""
	for _, r := range cast.Results {
		if r.TargetID == ser.String() {
			serEntry = r.Outcome
			dice := r.PrayerHitDice
			if dice == nil || dice.Chosen != 2 || dice.Sides != 10 || len(dice.Rolls) != 2 || dice.Rolls[0] != 3 || dice.After != 9 || dice.HPBefore != 39 || dice.HPAfter != 49 {
				t.Fatalf("Hit Dice: %+v", dice)
			}
		}
		if r.TargetID == full.String() && (r.PrayerHitDice == nil || r.PrayerHitDice.After != 11 || len(r.PrayerHitDice.Rolls) != 0) {
			t.Fatalf("full target spent dice: %+v", r.PrayerHitDice)
		}
	}
	if e.scalar(`SELECT hp::text || ':' || (stats#>>'{srd521,hit_dice}') FROM player_characters WHERE id=$1`, ser) != "49:9" {
		t.Fatal("Hit Dice spend did not persist")
	}
	if !strings.Contains(serEntry, "Short Rest") || !strings.Contains(serEntry, "Channel Divinity 0 to 1") {
		t.Fatalf("result: %+v", cast.Results)
	}
	if e.scalar(`SELECT (stats#>'{srd521,features}' IS NULL)::text FROM player_characters WHERE id=$1`, e.bram) != "true" {
		t.Fatal("the Fighter fixture was changed")
	}
	// Casting time is 10 minutes only; no Long Rest is recorded.
	if cast.TimeAfter-cast.TimeBefore != 600 || got.LastLongRest != nil ||
		e.scalar(`SELECT ((day-1)*86400+hour*3600+minute*60+second)::text FROM campaign_time WHERE campaign_id=$1`, e.campaign) != strconv.Itoa(cast.TimeAfter) {
		t.Fatalf("clock: %+v", cast)
	}
	// A replay returns the committed result and recovers nothing more.
	again := e.confirm(req)
	if !sameTurnResult(e.confirm(req), again) || e.features(ser).ChannelDivinitySpent != 2 {
		t.Fatalf("replay recovered again: %+v", e.features(ser))
	}
	if !sameTurnResult(one.result, again) {
		t.Fatal("durable cast receipt changed")
	}
	changed := req
	changed.PrayerHitDice = map[uuid.UUID]int{ser: 1, full: 1}
	if _, err := e.engine().ConfirmAction(context.Background(), e.campaign, changed); !errors.Is(err, engine.ErrActionIDConflict) {
		t.Fatalf("changed same-ID request: %v", err)
	}
	// The lock keeps the same character from benefiting twice before a Long Rest.
	e.unavailable("prayer-of-healing", 2, "No eligible known target")
}

// locateRuling declares the GM's ruling of a creature for Locate Creature.
func (f *featureTable) locateRuling(id uuid.UUID, kind string, familiar, seen bool, distance int, direction, heading string, lead, different bool) {
	f.t.Helper()
	ruling := map[string]any{"profile": "locate-creature-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "kind": kind, "familiar": familiar, "seen_within_30_feet": seen, "distance_feet": distance, "direction": direction, "moving": heading != "", "heading": heading, "lead_in_path": lead, "different_form": different}
	raw, err := json.Marshal(ruling)
	f.must(err)
	f.exec(`UPDATE npcs SET properties=jsonb_set(COALESCE(properties,'{}'::jsonb),'{srd521_locate_creature}',$2::jsonb) WHERE id=$1`, id, string(raw))
}

// #941: Locate Creature senses a familiar creature, or the nearest of a kind
// seen up close, within 1,000 feet and tells only its direction and movement.
func TestIntegrationLocateCreature(t *testing.T) {
	f := newResourceTable(t, "paladin", 17, 16)
	f.entitlePaladinCasting(srd521.LocateCreatureSpell)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,focus}','true'::jsonb) WHERE id=$1`, f.actor)
	hound := f.target
	f.exec(`UPDATE npcs SET name='Warden' WHERE id=$1`, hound)
	f.locateRuling(hound, "humanoid", true, true, 999, "east", "north", false, false)
	stranger := f.sceneNPC("Secret")
	f.locateRuling(stranger, "fiend", false, false, 100, "south", "", false, false)
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.LocateCreatureSpell, SlotLevel: 4}, "hoose")

	// The preview names only the familiar creature; the unfamiliar is not listed,
	// and the storyteller answers for a kind that no ruling says was seen up close.
	before := campaignSnapshot(t, f.campaign)
	specific := f.cast(srd521.LocateCreatureSpell+":specific", 4)
	if !specific.Available || len(specific.Targets) != 1 || specific.Targets[0].ID != hound || strings.Contains(specific.Targets[0].Label, "Secret") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", specific)
	}
	// The SHA-256 clock revision and UUIDs can contain "999" by chance.
	// Verify those fields independently and scan every other field for leaks.
	if specific.Intent.ActorID != f.actor || !regexp.MustCompile(`^clock-v1:[0-9a-f]{64}$`).MatchString(specific.ExpectedRevision) {
		t.Fatal("unexpected preview actor or clock revision")
	}
	visible := *specific
	visible.ExpectedRevision = ""
	visible.Intent.ActorID = uuid.Nil
	visible.Targets = slices.Clone(specific.Targets)
	visible.Targets[0].ID = uuid.Nil // checked against hound above
	if raw := strings.ToLower(f.encode(visible)); strings.Contains(raw, "999") || strings.Contains(raw, "east") || strings.Contains(raw, "north") || strings.Contains(raw, "secret") || strings.Contains(raw, stranger.String()) || strings.Contains(raw, "distance_feet") {
		t.Fatalf("preview disclosed the ruling: %s", raw)
	}
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.LocateCreatureSpell + ":nearest-fiend", SlotLevel: 4}, "Ask the storyteller")
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.LocateCreatureSpell + ":specific", SlotLevel: 3}, "level 4")
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.LocateCreatureSpell + ":sense"}, "concentration")

	request := f.request(specific, hound)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	cast := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(cast.Results) != 1 || cast.Results[0].Target != "Warden" || cast.Results[0].Outcome != "to the east, moving north" || cast.After == nil || cast.After.ExpiresAt-cast.After.StartedAt != 3600 {
		t.Fatalf("cast: %+v", cast)
	}
	f.replays(request, result)

	// Sense again is free and reads the current ruling; 1,001 feet, lead and
	// another form each find nothing.
	sense := func() string {
		return receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(srd521.LocateCreatureSpell+":sense", 0), f.actor))).Results[0].Outcome
	}
	for name, c := range map[string]struct {
		distance        int
		lead, different bool
	}{"1001 feet": {1001, false, false}, "lead": {999, true, false}, "polymorphed": {999, false, true}} {
		f.locateRuling(hound, "humanoid", true, true, c.distance, "east", "north", c.lead, c.different)
		if got := sense(); got != "nothing is sensed within 1,000 feet" {
			t.Fatalf("%s: %s", name, got)
		}
	}
	f.locateRuling(hound, "humanoid", true, true, 1000, "west", "", false, false)
	if got := sense(); got != "to the west, not moving" {
		t.Fatalf("1,000 feet: %s", got)
	}
	// A kind seen up close can be searched: the nearest wins, by kind only.
	near := f.sceneNPC("Nearer")
	f.locateRuling(near, "humanoid", false, false, 200, "up", "", false, false)
	nearest := f.cast(srd521.LocateCreatureSpell+":nearest-humanoid", 4)
	if !nearest.Available {
		t.Fatalf("nearest: %+v", nearest)
	}
	got := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(nearest, f.actor)))
	if got.Results[0].Target != "Nearest creature of type humanoid" || got.Results[0].Outcome != "to the up, not moving" || strings.Contains(f.encode(got), "Nearer") {
		t.Fatalf("nearest result: %+v", got.Results)
	}
	// A familiar creature that is dead or unfamiliar is not named.
	f.locateRuling(hound, "humanoid", false, true, 10, "east", "", false, false)
	if p := f.cast(srd521.LocateCreatureSpell+":specific", 4); p.Available {
		t.Fatalf("an unfamiliar creature was offered: %+v", p)
	}
}

func (f *featureTable) encode(v any) string {
	f.t.Helper()
	raw, err := json.Marshal(v)
	f.must(err)
	return string(raw)
}

// sceneNPC adds a living creature at the actor's location with no history.
func (f *featureTable) sceneNPC(name string) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	f.must(testPool.QueryRow(context.Background(), `INSERT INTO npcs(campaign_id,name,hp,alive,location_id) VALUES($1,$2,5,true,$3) RETURNING id`, f.campaign, name, f.location()).Scan(&id))
	return id
}

// applyCharm gives the player a Charmed or Frightened instance from creator.
func (f *featureTable) applyInstance(id, condition, creator string) {
	f.t.Helper()
	f.trusted(func(tx pgx.Tx, encounter *combat.Encounter) error {
		_, err := engine.ApplyConditionInstance(context.Background(), tx, f.campaign, f.actor, encounter, srd521.ConditionInstance{ID: id, Condition: condition, Source: "srd-5.2.1:content/spells/test-source", Creator: creator}, f.faces)
		return err
	})
}

func (f *featureTable) playerConditions() []string {
	f.t.Helper()
	var out []string
	for _, c := range f.playerActor().Conditions.Instances {
		out = append(out, c.ID)
	}
	return out
}

// #943: Dispel Evil and Good's Break Enchantment ends the Charmed and
// Frightened conditions a Fiend (here a Lemure) gave the caster, leaves the one
// from a creature of no listed type, and then ends the spell.
func TestIntegrationDispelEvilAndGoodBreakEnchantment(t *testing.T) {
	f := newResourceTable(t, "paladin", 17, 16)
	f.entitlePaladinCasting(srd521.DispelEvilAndGoodSpell)
	f.rosterFoe(srd521.FoeLemure)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	breakEntry := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.DispelEvilAndGoodSpell + ":" + srd521.CohortBreak}

	// Without the live spell there is nothing to use.
	f.refused(breakEntry, "concentration is required")
	f.roll(f.request(f.cast(srd521.DispelEvilAndGoodSpell, 5), f.actor))
	if f.sheet().Concentration == nil {
		t.Fatal("no concentration")
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1)
	// A charm from a creature of no known type is not the spell's to break.
	other := uuid.NewString()
	f.applyInstance("charm-other", srd521.ConditionCharmed, other)
	f.refused(breakEntry, "No creature within reach")
	f.applyInstance("charm-fiend", srd521.ConditionCharmed, f.target.String())
	f.applyInstance("charm-fiend-2", srd521.ConditionCharmed, f.target.String())

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(breakEntry)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.actor || !containsCost(p.Costs, "magic-action", 1) || campaignSnapshot(t, f.campaign) != before || len(p.Options) == 0 {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.actor)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result := f.races(request)
	cast := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(cast.Results) != 1 || !strings.Contains(cast.Results[0].Outcome, "2 Charmed or Frightened") || cast.After != nil {
		t.Fatalf("cast: %+v", cast)
	}
	if got := f.playerConditions(); len(got) != 1 || got[0] != "charm-other" {
		t.Fatalf("conditions: %v", got)
	}
	if f.sheet().Concentration != nil {
		t.Fatal("the spell did not end")
	}
	f.replays(request, result)
	// It ended with the spell: a second use is refused, and a fresh charm from a
	// Fiend is not broken without a new cast.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.applyInstance("charm-again", srd521.ConditionCharmed, f.target.String())
	f.refused(breakEntry, "concentration is required")
}

func sacredEntry(item uuid.UUID) string { return srd521.SacredWeaponEntry(item.String()) }

func (f *featureTable) itemHas(item uuid.UUID, key string) bool {
	f.t.Helper()
	var has bool
	f.must(testPool.QueryRow(context.Background(), `SELECT properties ? $2 FROM items WHERE id=$1`, item, key).Scan(&has))
	return has
}

// #878: Sacred Weapon imbues one held Melee weapon as part of the Attack action
// for one Channel Divinity use and no action of its own: the Charisma modifier
// (at least +1) on its attack rolls, never its damage, and each hit's normal
// damage type or Radiant.
func TestIntegrationSacredWeapon(t *testing.T) {
	f := newResourceTable(t, "paladin", 5, 16)
	f.rosterFoe(srd521.FoeLemure)
	f.exec(`UPDATE npcs SET hp=200 WHERE id=$1`, f.target)
	sword := f.equip("longsword", "Longsword")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	attack := func(options string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.MartialAttack, EntryID: sword.String() + options}
	}
	// Without the Oath of Devotion there is no Sacred Weapon, and Radiant
	// damage is refused without a live imbuement.
	f.refused(channel(sacredEntry(sword)), "Oath of Devotion")
	f.spend(map[string]any{"subclass": srd521.OathOfDevotion})
	f.refused(attack("+"+srd521.SacredRadiantOption), "live Sacred Weapon")
	// It names one equipped Melee weapon of its own: not a ranged or an unheld
	// one, nor another character's item, nor a choice left out.
	bow := f.sceneItem("Shortbow", "shortbow", true)
	idle := f.sceneItem("Dagger", "dagger", false)
	f.refused(channel(sacredEntry(bow)), "equipped Melee weapon")
	f.refused(channel(sacredEntry(idle)), "equipped Melee weapon")
	f.refused(channel(sacredEntry(uuid.New())), "equipped Melee weapon")
	f.refused(channel("sacred-weapon"), "Choose sacred-weapon")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(channel(sacredEntry(sword)))
	if !p.Available || !containsCost(p.Costs, srd521.FeatureChannelDivinity, 1) || containsCost(p.Costs, "magic-action", 1) || containsCost(p.Costs, "bonus-action", 1) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	if text := strings.Join(p.Options, " "); !strings.Contains(text, "+3") || !strings.Contains(text, "Bright Light in a 20-foot radius") || !strings.Contains(text, "Dim Light for 20 feet") {
		t.Fatalf("options: %s", text)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.ChannelReceipt](t, result)
	if receipt.UsesBefore-receipt.UsesAfter != 1 || len(receipt.Results) != 1 || receipt.Results[0].Target != "Longsword" || f.channelSpent() != 1 || !f.itemHas(sword, srd521.SacredWeaponKey) {
		t.Fatalf("receipt: %+v spent %d", receipt, f.channelSpent())
	}
	f.replays(request, result)
	if e := f.encounter(); !e.Budget.Action || e.Budget.Attacks != 0 {
		t.Fatalf("activation spent an action: %+v", e.Budget)
	}

	// The attack roll adds Charisma +3 once; the damage does not.
	ap := f.previewIntent(attack(""))
	if text := strings.Join(ap.Options, " "); !strings.Contains(text, "Sacred Weapon: +3") || ap.Modifier == nil || ap.Modifier.Value != 9 {
		t.Fatalf("attack preview: %+v %v", ap.Options, ap.Modifier)
	}
	// d20 15 + Strength 3 + Proficiency 3 + Sacred Weapon 3 = 24; 1d8 showing 4, plus Strength 3.
	hit := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, sword.String(), f.target, 15, 4))
	if hit.Total != 24 || hit.Modifier.Value != 9 || hit.Damage != 7 || hit.DamageModifier != 3 || hit.DamageType != "slashing" {
		t.Fatalf("normal hit: %+v", hit)
	}
	// Each hit may deal Radiant instead, chosen with that attack.
	if e := f.encounter(); e.Budget.Attacks != 1 {
		t.Fatalf("budget: %+v", e.Budget)
	}
	radiant := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, sword.String()+"+"+srd521.SacredRadiantOption, f.target, 15, 4))
	if radiant.DamageType != "radiant" || radiant.Damage != 7 || radiant.Total != 24 {
		t.Fatalf("radiant hit: %+v", radiant)
	}
	// The Attack action is over: a second activation would be an extra one.
	f.refused(channel(sacredEntry(sword)), "Attack action")
}

// A second imbuement ends the first; ten minutes, or the weapon unequipped,
// end it too.
func TestIntegrationSacredWeaponEnds(t *testing.T) {
	f := newResourceTable(t, "paladin", 5, 16)
	f.spend(map[string]any{"subclass": srd521.OathOfDevotion})
	f.rosterFoe(srd521.FoeLemure)
	f.exec(`UPDATE npcs SET hp=200 WHERE id=$1`, f.target)
	sword := f.equip("longsword", "Longsword")
	hammer := f.sceneItem("Warhammer", "warhammer", true)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.roll(f.request(f.previewIntent(channel(sacredEntry(sword))), uuid.Nil))
	if !f.itemHas(sword, srd521.SacredWeaponKey) {
		t.Fatal("not imbued")
	}
	// Another weapon takes it over: only one at a time.
	f.roll(f.request(f.previewIntent(channel(sacredEntry(hammer))), uuid.Nil))
	if f.itemHas(sword, srd521.SacredWeaponKey) || !f.itemHas(hammer, srd521.SacredWeaponKey) || f.channelSpent() != 2 {
		t.Fatalf("sword %v hammer %v spent %d", f.itemHas(sword, srd521.SacredWeaponKey), f.itemHas(hammer, srd521.SacredWeaponKey), f.channelSpent())
	}
	attack := game.ActionIntent{Kind: srd521.MartialAttack, EntryID: hammer.String() + "+" + srd521.SacredRadiantOption}
	if p := f.previewIntent(attack); !p.Available {
		t.Fatalf("hammer: %+v", p)
	}
	f.refused(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: sword.String() + "+" + srd521.SacredRadiantOption}, "live Sacred Weapon")
	// Ten minutes later it is gone.
	f.exec(`UPDATE campaign_time SET hour=hour+1 WHERE campaign_id=$1`, f.campaign)
	f.refused(attack, "live Sacred Weapon")
}

// sceneItem adds a weapon item of the actor, equipped or not, without
// unequipping its others.
func (f *featureTable) sceneItem(name, id string, equipped bool) uuid.UUID {
	f.t.Helper()
	var item uuid.UUID
	f.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,$3,'weapon','common',$5,jsonb_build_object('srd521_id',$4::text))RETURNING id`, f.campaign, f.actor, name, id, equipped).Scan(&item))
	return item
}
