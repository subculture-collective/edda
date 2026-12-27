//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

const skilledEntry = "versatile/skilled/stealth+perception+thieves-tools"

func TestIntegrationSkilledComposedSelection(t *testing.T) {
	c := newFeatTable(t, nil)
	c.confirm(c.request(featIntent("background/savage-attacker"), uuid.Nil))
	before := c.sheet()

	// The entry is composed by the player: bad ones are unavailable with their
	// rule, and previewing writes nothing.
	for entry, want := range map[string]string{
		"versatile/skilled/stealth+perception":             "exactly 3",
		"versatile/skilled/athletics+perception+arcana":    "already proficient",
		"versatile/skilled/stealth+perception+juggling":    "not a skill or tool",
		"versatile/skilled":                                "needs its choices",
		"level-4/skilled/stealth+perception+thieves-tools": "choose the earlier open feat first",
		"background/skilled/stealth+perception+arcana":     "no open feat grant",
	} {
		if p := c.prepare(featIntent(entry)); p.Available || !strings.Contains(p.Reason, want) {
			t.Fatalf("%s: available=%v reason %q, want %q", entry, p.Available, p.Reason, want)
		}
	}
	// The terminal's preview takes the composed entry the same way.
	if p, err := c.engine().PreviewCreationChoice(context.Background(), c.campaign, skilledEntry); err != nil || p == nil || !p.Available {
		t.Fatalf("terminal preview: %+v %v", p, err)
	}
	if p, err := c.engine().PreviewCreationChoice(context.Background(), c.campaign, "versatile/skilled/stealth+perception"); err != nil || p == nil || p.Available || !strings.Contains(p.Reason, "exactly 3") {
		t.Fatalf("terminal refusal: %+v %v", p, err)
	}
	if p, err := c.engine().PreviewCreationChoice(context.Background(), c.campaign, "versatile/alert/stealth"); err != nil || p != nil {
		t.Fatalf("an unlisted simple entry previewed: %+v %v", p, err)
	}
	untouched := campaignSnapshot(t, c.campaign)
	intent := featIntent(skilledEntry)
	request := c.request(intent, uuid.Nil)
	if campaignSnapshot(t, c.campaign) != untouched {
		t.Fatal("the preview wrote")
	}
	c.rollsBack(request, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
	result := c.confirm(request)
	receipt := choiceReceipt(t, result)
	if receipt.Feat == nil || !slices.Equal(receipt.Feat.Proficiencies, []string{"stealth", "perception", "thieves-tools"}) || !strings.Contains(receipt.Reason, "proficiency in Stealth, Perception, Thieves Tools") {
		t.Fatalf("receipt: %+v", receipt)
	}
	// Replay returns the same receipt; a conflicting reuse and a second use of
	// the grant are refused without a change.
	saved := campaignSnapshot(t, c.campaign)
	replay := c.confirm(request)
	if replay.TurnNumber != result.TurnNumber || campaignSnapshot(t, c.campaign) != saved {
		t.Fatalf("replay: %+v", replay)
	}
	conflict := request
	conflict.Intent.EntryID = "versatile/skilled/arcana+history+nature"
	c.refused(conflict, engine.ErrActionIDConflict)
	again := request
	again.ActionID = uuid.New()
	c.refused(again, engine.ErrActionRefresh)

	// A reload shows each proficiency once, and the Fighting Style grant is
	// next, so a second Skilled waits for it.
	sheet := c.sheet()
	for _, skill := range []string{"stealth", "perception"} {
		if sheet.Skills[skill].Value != before.Skills[skill].Value+2 {
			t.Fatalf("%s: %+v then %+v", skill, before.Skills[skill], sheet.Skills[skill])
		}
	}
	if sheet.PassivePerception.Value.Value != before.PassivePerception.Value.Value+2 || sheet.FeatGrants[1].Detail != "proficiency in Stealth, Perception, Thieves Tools" {
		t.Fatalf("sheet: %+v %+v", sheet.PassivePerception, sheet.FeatGrants[1])
	}
	if p := c.prepare(featIntent("level-4/skilled/acrobatics+history+smiths-tools")); p.Available || !strings.Contains(p.Reason, "earlier open feat") {
		t.Fatalf("out of order: %+v", p)
	}
	c.confirm(c.request(featIntent("fighting-style/archery"), uuid.Nil))
	c.confirm(c.request(featIntent("level-4/skilled/acrobatics+history+smiths-tools"), uuid.Nil))
	if got := c.sheet(); got.Skills["acrobatics"].Value != before.Skills["acrobatics"].Value+2 || got.Skills["stealth"].Value != sheet.Skills["stealth"].Value {
		t.Fatalf("repeat: %+v", got.Skills["acrobatics"])
	}
}

func TestIntegrationMagicInitiateComposedSelection(t *testing.T) {
	// A level 1 Acolyte Human Cleric: the background grant is Magic Initiate
	// (Cleric); Versatile may take it again with another list.
	c := newClassTable(t, "feat_selection.json", 1, 10, 0, func(b map[string]any) {
		b["class"] = "cleric"
		b["feat_selection"].(map[string]any)["background"] = "acolyte"
	})
	const first = "background/magic-initiate/list=cleric+ability=wisdom+cantrips=guidance,sacred-flame+spell=bless"
	for entry, want := range map[string]string{
		"background/magic-initiate/list=wizard+ability=intelligence+cantrips=fire-bolt,mage-hand+spell=shield": "requires the cleric spell list",
		"background/magic-initiate/list=cleric+ability=wisdom+cantrips=guidance,fire-bolt+spell=bless":         "not a cleric cantrip",
		"background/magic-initiate/list=cleric+ability=wisdom+cantrips=guidance,light+spell=sleep":             "not a level 1 cleric spell",
		"background/magic-initiate/list=cleric+ability=wisdom+cantrips=guidance,light":                         "needs list",
		"versatile/magic-initiate/list=cleric+ability=wisdom+cantrips=guidance,light+spell=bless":              "earlier open feat",
	} {
		if p := c.prepare(featIntent(entry)); p.Available || !strings.Contains(p.Reason, want) {
			t.Fatalf("%s: available=%v reason %q, want %q", entry, p.Available, p.Reason, want)
		}
	}
	request := c.request(featIntent(first), uuid.Nil)
	c.rollsBack(request, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
	// Two racing confirmations of the same grant commit once.
	other := c.request(featIntent(first), uuid.Nil)
	engines := []*engine.Engine{c.engine(), c.engine()}
	errs := make([]error, 2)
	var wait sync.WaitGroup
	for i, r := range []engine.PreparedAction{request, other} {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, errs[i] = engines[i].ConfirmAction(context.Background(), c.campaign, r)
		}()
	}
	wait.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("errors: %v", errs)
	}
	sheet := c.sheet()
	grant := sheet.FeatGrants[0]
	if grant.Feat != "magic-initiate" || grant.Detail != "Cleric list, Wisdom; cantrips Guidance and Sacred Flame; level 1 Bless; always prepared" || sheet.Spellcasting != nil {
		t.Fatalf("sheet: %+v", sheet.FeatGrants)
	}
	// The same list is refused, another list is saved, and the spells are not
	// castable: Magic Initiate gives no playable spell yet.
	if p := c.prepare(featIntent("versatile/magic-initiate/list=cleric+ability=charisma+cantrips=light,mending+spell=bane")); p.Available || !strings.Contains(p.Reason, "different spell list") {
		t.Fatalf("repeated list: %+v", p)
	}
	result := c.confirm(c.request(featIntent("versatile/magic-initiate/list=druid+ability=wisdom+cantrips=druidcraft,shillelagh+spell=goodberry"), uuid.Nil))
	if r := choiceReceipt(t, result); r.Feat.Spells == nil || r.Feat.Spells.List != "druid" {
		t.Fatalf("receipt: %+v", r)
	}
	if p := c.prepare(game.ActionIntent{Kind: srd521.SpellCast, EntryID: "bless", SlotLevel: 1}); p.Available {
		t.Fatalf("a Magic Initiate spell was castable: %+v", p)
	}
}

// newFeatEncounter stores a level 4 Fighter with the saved feats, a Wolf and a
// longbow, as the weapon attack tables do.
func newFeatEncounter(t *testing.T, feats []map[string]any, edit func(map[string]any)) *featureTable {
	t.Helper()
	f := &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
	build := map[string]any{
		"class": "fighter", "fighting_style": "", "skills": []string{"athletics", "intimidation"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": 4,
		"abilities":      map[string]int{"strength": 16, "dexterity": 12, "constitution": 15, "intelligence": 10, "wisdom": 10, "charisma": 8},
		"feat_selection": map[string]any{"profile": srd521.FeatSelectionFixtureProfile, "isolated_entitlement": true, "background": "criminal", "species": "human", "feats": feats},
	}
	if edit != nil {
		edit(build["feat_selection"].(map[string]any))
	}
	stats, err := json.Marshal(map[string]any{"srd521": build})
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=36,max_hp=36,level=4,experience=2700 WHERE id=$1`, f.actor, stats)
	f.monkWolfFoe(30)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	return f
}

func TestIntegrationAlertAddsProficiencyBonusToInitiative(t *testing.T) {
	alert := []map[string]any{{"grant": "background", "feat": "alert"}}
	for name, feats := range map[string][]map[string]any{"with Alert": alert, "without": nil} {
		f := newFeatEncounter(t, feats, nil)
		p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
		if !p.Available {
			t.Fatalf("%s: %+v", name, p)
		}
		// d20 7, then the Wolf's d20 4: Dexterity +1, plus Alert's +2.
		result := f.roll(f.request(p, f.target), 7, 4)
		player := 7 + 1
		if feats != nil {
			player += 2
		}
		var got int
		for _, a := range f.encounter().Actors {
			if a.Player {
				got = a.Initiative
			}
		}
		if got != player || !strings.Contains(result.Narrative, "Initiative") {
			t.Fatalf("%s: initiative %d, want %d: %s %+v", name, got, player, result.Narrative, f.encounter().Actors)
		}
	}
}

// #392: Defense adds 1 to the Armor Class that a foe's attack must meet while
// armor is worn. The Wolf's d20 12 + 4 = 16 hits Chain Mail and misses it with
// Defense.
func TestIntegrationDefenseRaisesArmorClass(t *testing.T) {
	for _, defense := range []bool{true, false} {
		style := "archery"
		if defense {
			style = "defense"
		}
		feats := []map[string]any{{"grant": "background", "feat": "alert"}, {"grant": "fighting-style", "feat": style}}
		f := newFeatEncounter(t, feats, func(selection map[string]any) { selection["armor"] = "chain-mail" })
		f.monkWolfFoe(5)
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		want, hp, faces := 16, f.hp(), []int{12, 3}
		if defense {
			want, faces = 17, []int{12}
		}
		if ac := f.sheet().Defenses["armor-class"].Value; ac != want {
			t.Fatalf("defense %t: Armor Class %d", defense, ac)
		}
		result := f.act(combat.EncounterEndTurn, "", uuid.Nil, faces...)
		if missed := f.hp() == hp; missed != defense {
			t.Fatalf("defense %t: %d of %d Hit Points: %s", defense, f.hp(), hp, result.Narrative)
		}
	}
}

// #394: Two-Weapon Fighting adds Strength +3 to the damage of the Light
// property's extra attack, which has none without it.
func TestIntegrationTwoWeaponFightingOnTheLightAttack(t *testing.T) {
	for style, modifier := range map[string]int{"two-weapon-fighting": 3, "archery": 0} {
		f := newFeatEncounter(t, []map[string]any{{"grant": "background", "feat": "alert"}, {"grant": "fighting-style", "feat": style}}, nil)
		f.monkWolfFoe(5)
		f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		first, second := f.equip("dagger", "Dagger"), f.equip("dagger", "Second Dagger")
		f.act(srd521.MartialAttack, first.String(), f.target, 15, 2)
		if wolfHP(f) != 100-2-3 {
			t.Fatalf("%s: the first attack left %d", style, wolfHP(f))
		}
		extra := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(f.previewIntent(attackIntent(second, "light")), f.target), 15, 2))
		if extra.DamageModifier != modifier || wolfHP(f) != 95-2-modifier {
			t.Fatalf("%s: %+v, %d left", style, extra, wolfHP(f))
		}
	}
}

func TestIntegrationArcheryAddsToRangedAttackRolls(t *testing.T) {
	archery := []map[string]any{{"grant": "background", "feat": "alert"}, {"grant": "fighting-style", "feat": "archery"}}
	f := newFeatEncounter(t, archery, nil)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	bow := f.equip("shortbow", "Shortbow")
	f.ammunition("arrows", "Arrows", 20)
	// Dexterity +1, Proficiency Bonus 2 and Archery 2.
	p := f.previewIntent(attackIntent(bow))
	if !p.Available || p.Modifier.Value != 5 || !slices.ContainsFunc(p.Modifier.Derivation, func(term srd521.Term) bool { return term.Label == "Archery" }) {
		t.Fatalf("bow preview: %+v", p)
	}
	r := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(p, f.target), 9, 3))
	if r.Total != 14 || r.Outcome != "hit" {
		t.Fatalf("bow: %+v", r)
	}
}

// #385: Alert's Initiative Swap. The Fighter (d20 7 + 1 + Alert's 2 = 10)
// rolls after the foe (15 + 2) and before the friendly Hound (1 + 2). The
// window holds the foe's first turn until the swap; then the foe and the Hound
// act before the Fighter.
func TestIntegrationAlertInitiativeSwap(t *testing.T) {
	f := newFeatEncounter(t, []map[string]any{{"grant": "background", "feat": "alert"}}, nil)
	ally := f.addNPC("Hound", 30)
	f.wolfFacts(f.target, 100, 30, "foe", ally)
	f.wolfFacts(ally, 30, 10, "ally")
	start := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	result := f.roll(f.request(start, f.target), 7, 15, 1)
	e := f.encounter()
	if !e.AlertSwap || e.Active().Player || e.Active().Ally || len(npcReceipts(t, result)) != 0 || !strings.Contains(result.Narrative, "Alert: before the first turn") {
		t.Fatalf("start: %+v %s", e.Actors, result.Narrative)
	}

	// Nothing else is available while the window waits, and the window
	// refuses a foe, an unknown ID and an Incapacitated ally.
	if p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}); p.Available || !strings.Contains(p.Reason, "Alert") {
		t.Fatalf("end turn: %+v", p)
	}
	for _, entry := range []string{f.target.String(), uuid.NewString(), "", "first"} {
		if p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterAlertSwap, EntryID: entry}); p.Available {
			t.Fatalf("swap with %q: %+v", entry, p)
		}
	}
	setIncapacitated := func(on bool) {
		f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			for i := range e.Actors {
				if e.Actors[i].Ally {
					e.Actors[i].Incapacitated = on
				}
			}
			return nil
		})
	}
	setIncapacitated(true)
	if p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterAlertSwap, EntryID: ally.String()}); p.Available {
		t.Fatalf("incapacitated ally: %+v", p)
	}
	setIncapacitated(false)

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterAlertSwap, EntryID: ally.String()})
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != ally || !strings.Contains(p.Options[0], "you take 3 and Hound takes 10") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	// The foe bites the Hound it is engaged with (d20 15, d6 4) and the Hound
	// bites back (d20 15, d6 6).
	faces := []int{15, 4, 15, 6}
	f.rollsBack(request, faces, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"}, [2]string{"campaigns", "UPDATE"})
	request, result = f.races(request, faces...)
	f.replays(request, result)
	e = f.encounter()
	order := []int{}
	for _, a := range e.Actors {
		order = append(order, a.Initiative)
	}
	if e.AlertSwap || !e.Active().Player || !slices.Equal(order, []int{17, 10, 3}) || !e.Actors[1].Ally || len(npcReceipts(t, result)) != 2 || !strings.Contains(result.Narrative, "swap Initiative with Hound (10 and 3)") {
		t.Fatalf("swap: %+v %s", e.Actors, result.Narrative)
	}
	if p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterAlertSwap, EntryID: combat.AlertKeep}); p.Available {
		t.Fatal("a second swap")
	}

	// Without an ally, or without Alert, no window opens.
	for name, feats := range map[string][]map[string]any{"no ally": {{"grant": "background", "feat": "alert"}}, "no Alert": nil} {
		g := newFeatEncounter(t, feats, nil)
		if name == "no Alert" {
			hound := g.addNPC("Hound", 30)
			g.wolfFacts(g.target, 100, 30, "foe", hound)
			g.wolfFacts(hound, 30, 10, "ally")
			g.roll(g.request(g.previewIntent(game.ActionIntent{Kind: combat.EncounterStart}), g.target), 7, 1, 1)
		} else {
			g.roll(g.request(g.previewIntent(game.ActionIntent{Kind: combat.EncounterStart}), g.target), 7, 1)
		}
		if g.encounter().AlertSwap {
			t.Fatalf("%s: window opened", name)
		}
	}

	// Keeping the order lets the waiting foe act.
	k := newFeatEncounter(t, []map[string]any{{"grant": "background", "feat": "alert"}}, nil)
	hound := k.addNPC("Hound", 30)
	k.wolfFacts(k.target, 100, 30, "foe", hound)
	k.wolfFacts(hound, 30, 10, "ally")
	k.roll(k.request(k.previewIntent(game.ActionIntent{Kind: combat.EncounterStart}), k.target), 7, 15, 1)
	kept := k.roll(k.request(k.previewIntent(game.ActionIntent{Kind: combat.EncounterAlertSwap, EntryID: combat.AlertKeep}), uuid.Nil), 15, 4)
	if e := k.encounter(); e.AlertSwap || !e.Active().Player || !strings.Contains(kept.Narrative, "keep the rolled Initiative order") || len(npcReceipts(t, kept)) != 1 {
		t.Fatalf("keep: %+v %s", e.Actors, kept.Narrative)
	}
}

// #390: Grappler. The level 4 Fighter takes Grappler with Strength +1 (17):
// attack +5, damage 4, Grapple DC 13. Punch and Grab hits (d20 15) and the
// target fails its Strength save (d20 5), once per turn; later attack rolls
// against it have Advantage, and dragging the same-size creature costs no
// extra movement.
func TestIntegrationGrapplerPunchAndGrab(t *testing.T) {
	grappler := []map[string]any{{"grant": "background", "feat": "alert"}, {"grant": "versatile", "feat": srd521.FeatSavageAttacker}, {"grant": "fighting-style", "feat": "archery"}, {"grant": "level-4", "feat": "grappler", "increases": map[string]int{"strength": 1}}}
	setup := func(feats []map[string]any) *featureTable {
		f := newFeatEncounter(t, feats, nil)
		f.exec(`UPDATE npcs SET hp=100,properties=$2 WHERE id=$1`, f.target, fmt.Sprintf(`{"srd521_target":{"profile":"ordinary-spatial-fixture-v1","actor_id":"%s","distance_feet":5,"line_of_sight":true,"cover":"none","size":"medium","actor_size":"medium"},"srd521_physical_saves":{"profile":"physical-saves-v1","strength":0,"dexterity":0}}`, f.actor))
		f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart}), f.target), 18, 2)
		return f
	}
	strike := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: entry}
	}
	punch := srd521.UnarmedDamage + "+" + srd521.UnarmedGrab

	// Without the feat, Punch and Grab is refused.
	f := setup(nil)
	f.refused(strike(punch), "Grappler feat")
	f.refused(strike(srd521.UnarmedDamage+"+bonus+grab"), "Choose Unarmed Strike")

	f = setup(grappler)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(strike(punch))
	if !p.Available || p.Modifier == nil || p.Modifier.Value != 5 || !strings.Contains(strings.Join(p.Options, " "), "Punch and Grab (Grappler, once per turn)") || !strings.Contains(strings.Join(p.Options, " "), "DC 13") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{15, 5}, actionStages[1:]...)
	request, result := f.races(request, 15, 5)
	f.replays(request, result)
	r := receiptAs[srd521.UnarmedReceipt](t, result)
	if r.Attack == nil || r.Attack.Damage != 4 || !r.Grabbed || r.DC != 13 || r.Save == nil || r.Save.Outcome != "failure" || !slices.Contains(r.SourceIDs, srd521.GrapplerSource) || !strings.Contains(r.Effect, "Punch and Grab") {
		t.Fatalf("punch and grab: %+v", r)
	}
	foe := f.foe()
	if len(foe.Instances) != 1 || foe.Instances[0].Condition != srd521.ConditionGrappled || foe.Instances[0].Creator != f.actor.String() || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 96 {
		t.Fatalf("grapple: %+v", foe.Instances)
	}
	// Once per turn, even with another Action.
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Budget.Action = true; return nil })
	f.refused(strike(punch), "already used Punch and Grab")

	// Fast Wrestler: dragging the same-size creature costs 5 feet a step.
	if move := f.previewIntent(game.ActionIntent{Kind: combat.EncounterMove}); !move.Available || move.Costs[0].Amount != 5 {
		t.Fatalf("drag: %+v", move)
	}
	// Attack Advantage against the creature Grappled by you.
	p = f.previewIntent(strike(srd521.UnarmedDamage))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), srd521.GrapplerAdvantage) || !slices.Contains(p.SourceIDs, srd521.GrapplerSource) {
		t.Fatalf("advantage: %+v", p)
	}
}

// #401: the level 19 Fighter's Boon of Truesight sees a foe in ruled Darkness
// 60 feet away; at 61 feet, or without the boon, it does not.
func TestIntegrationBoonOfTruesight(t *testing.T) {
	for name, feats := range map[string][]map[string]any{"boon": {{"grant": "level-19", "feat": srd521.FeatBoonOfTruesight, "increases": map[string]int{"wisdom": 1}}}, "none": nil} {
		f := newFeatEncounter(t, feats, nil)
		f.exec(`UPDATE player_characters SET level=19,hp=156,max_hp=156,experience=305000,stats=jsonb_set(stats,'{srd521,hit_dice}','19') WHERE id=$1`, f.actor)
		f.monkWolfFoe(60)
		f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_scene_light}',jsonb_build_object('profile','scene-light-v1','location_id',current_location_id,'light',jsonb_build_object($2::text,'dark',$1::text,'bright'))) WHERE id=$1`, f.actor, f.target.String())
		f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart}), f.target), 18, 1)
		e := f.encounter()
		if e.Light == nil || e.Unseen(f.target) != (name == "none") || (name == "boon" && e.Light.Truesight[f.actor] != srd521.BoonTruesightFeet) {
			t.Fatalf("%s: light %+v", name, e.Light)
		}
		if name == "boon" {
			e.Space.DistanceFeet = new(61)
			if !e.Unseen(f.target) {
				t.Fatal("Truesight reached 61 feet")
			}
		}
	}
}

func TestIntegrationSageBackgroundList(t *testing.T) {
	c := newClassTable(t, "feat_selection.json", 1, 10, 0, func(b map[string]any) {
		b["class"] = "cleric"
		b["feat_selection"].(map[string]any)["background"] = "sage"
	})
	const cleric = "magic-initiate/list=cleric+ability=wisdom+cantrips=guidance,sacred-flame+spell=bless"
	const wizard = "magic-initiate/list=wizard+ability=intelligence+cantrips=fire-bolt,mage-hand+spell=shield"
	if p := c.prepare(featIntent("background/" + cleric)); p.Available || !strings.Contains(p.Reason, "requires the wizard spell list") {
		t.Fatal(p.Reason)
	}
	if entries := c.sheet().FeatGrants[0].Compose; len(entries) != 1 || !strings.HasPrefix(entries[0], "background/magic-initiate/list=wizard+") {
		t.Fatal(entries)
	}
	req := c.request(featIntent("background/"+wizard), uuid.Nil)
	if c.confirm(req).TurnNumber != c.confirm(req).TurnNumber {
		t.Fatal("repeated grant")
	}
	if !strings.Contains(c.sheet().FeatGrants[0].Detail, "Wizard list") {
		t.Fatal("lost list")
	}
	if p := c.prepare(featIntent("versatile/" + cleric)); !p.Available {
		t.Fatal(p.Reason)
	}
}
