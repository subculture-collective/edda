//go:build integration

package handlers_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The class-list spells that make a zone, a bolt or an attack run through the
// cohort. Mira is level 11: spell save DC 15, spell attack +7. The Rival has
// 200 Hit Points, AC 14 and +1 to Dexterity and Wisdom saves, +2 to
// Constitution. Every die shows 3 unless a test says otherwise.

func newListSpellEnv(t *testing.T, name string, spells ...string) (*circleEnv, uuid.UUID) {
	t.Helper()
	e := newCircleEnv(t, name)
	e.entitle(spells...)
	return e, startWaveEncounter(t, e, false)
}

func (e *circleEnv) wantHP(id uuid.UUID, want string) {
	e.t.Helper()
	if hp := e.hp(id); hp != want {
		e.t.Fatalf("Hit Points %s, want %s", hp, want)
	}
}

func TestIntegrationCloudkill(t *testing.T) {
	e, rival := newListSpellEnv(t, "Cloudkill", srd521.CloudkillSpell)
	inside := areaOptions{distance: 120, size: 20, creatures: []uuid.UUID{rival}}
	e.area(srd521.CloudkillSpell, areaOptions{distance: 125, size: 20, creatures: []uuid.UUID{rival}})
	if p := e.prepare(e.spell(srd521.CloudkillSpell, 5)); p.Available {
		t.Fatal("cast beyond 120 feet")
	}
	e.area(srd521.CloudkillSpell, inside)
	// Constitution 3 + 2 fails: 5d8.
	cast := e.cast(srd521.CloudkillSpell, 5, e.mira)
	if cast.Total != 15 || !strings.Contains(e.encode(cast.Results), "poisonous fog") {
		t.Fatalf("cast: %+v", cast)
	}
	e.wantHP(rival, "185")
	if e.encounter().Obscurement(rival) != srd521.ObscurementHeavy || e.encounter().Zone.Saved[rival.String()] == "" {
		t.Fatalf("zone: %+v", e.encounter().Zone)
	}
	// Ending its turn there it saves again, and the cloud rolls on at the start
	// of the caster's turn.
	e.dice.face = 3
	result := e.action(combat.EncounterEndTurn)
	if turn := payloadOf(t, result); len(turn.Saves) != 1 || turn.Saves[0].Trigger != srd521.ZoneTurnEnd || turn.Saves[0].Damage != 15 || !strings.Contains(result.Narrative, "Cloudkill rolls 10 feet away from you") {
		t.Fatalf("turn end: %+v %s", turn.Saves, result.Narrative)
	}
	e.wantHP(rival, "170")
	// The cloud leaves the creature behind, beyond the casting range, and later
	// rolls over it: that is entering, once on a turn.
	e.area(srd521.CloudkillSpell, areaOptions{distance: 130, size: 20})
	e.syncAction(combat.EncounterDodge)
	if z := e.encounter().Zone; z == nil || len(z.Members) != 0 {
		t.Fatalf("the cloud did not roll: %+v", z)
	}
	inside.distance = 130
	e.area(srd521.CloudkillSpell, inside)
	if moved := e.syncAction(combat.EncounterMove); len(moved.Saves) != 1 || moved.Saves[0].Trigger != srd521.ZoneEnters {
		t.Fatalf("entry: %+v", moved.Saves)
	}
	e.wantHP(rival, "155")
}

func TestIntegrationWallOfFire(t *testing.T) {
	e, rival := newListSpellEnv(t, "Wall of Fire", srd521.WallOfFireSpell)
	e.area(srd521.WallOfFireSpell, areaOptions{distance: 10, size: 60, creatures: []uuid.UUID{rival}})
	e.unavailable(srd521.WallOfFireSpell, 4, "hot side")
	e.area(srd521.WallOfFireSpell, areaOptions{distance: 10, size: 60, creatures: []uuid.UUID{rival}, near: []uuid.UUID{}})
	if cast := e.cast(srd521.WallOfFireSpell, 5, e.mira); cast.Total != 18 {
		t.Fatalf("cast: %+v", cast)
	}
	e.wantHP(rival, "182")
	// It burns again at the end of the turn with no save: a 20 doesn't help.
	turn := e.endTurnWith(3)
	if len(turn.Saves) != 1 || turn.Saves[0].Damage != 18 || !strings.Contains(turn.Saves[0].Reason, "ends its turn in Wall of Fire and takes 18 fire damage; it makes no saving throw") {
		t.Fatalf("turn end: %+v", turn.Saves)
	}
	e.wantHP(rival, "164")
	// Beside the hot side it burns only at the end of its turn.
	e.area(srd521.WallOfFireSpell, areaOptions{distance: 10, size: 60, near: []uuid.UUID{rival}})
	if beside := e.syncAction(combat.EncounterDodge); len(beside.Saves) != 0 {
		t.Fatalf("standing beside the wall: %+v", beside.Saves)
	}
	if turn = e.endTurnWith(3); len(turn.Saves) != 1 || !strings.Contains(turn.Saves[0].Reason, "by the hot side of Wall of Fire") {
		t.Fatalf("hot side: %+v", turn.Saves)
	}
	e.wantHP(rival, "146")
	// On the far side it is safe, until it goes in.
	e.area(srd521.WallOfFireSpell, areaOptions{distance: 10, size: 60, near: []uuid.UUID{}})
	if turn = e.endTurnWith(3); len(turn.Saves) != 0 {
		t.Fatalf("cool side: %+v", turn.Saves)
	}
	e.area(srd521.WallOfFireSpell, areaOptions{distance: 10, size: 60, creatures: []uuid.UUID{rival}, near: []uuid.UUID{}})
	if in := e.syncAction(combat.EncounterDodge); len(in.Saves) != 1 || !strings.Contains(in.Saves[0].Reason, "enters Wall of Fire") {
		t.Fatalf("entry: %+v", in.Saves)
	}
	e.wantHP(rival, "128")
}

func TestIntegrationBladeBarrierAndWallOfThorns(t *testing.T) {
	e, rival := newListSpellEnv(t, "Blades and thorns", srd521.BladeBarrierSpell, srd521.WallOfThornsSpell)
	e.area(srd521.BladeBarrierSpell, areaOptions{distance: 90, size: 100, creatures: []uuid.UUID{rival}})
	if cast := e.cast(srd521.BladeBarrierSpell, 6, e.mira); cast.Total != 18 {
		t.Fatalf("Blade Barrier: %+v", cast)
	}
	e.wantHP(rival, "182")
	if !e.encounter().Difficult(rival) {
		t.Fatal("the blades are not Difficult Terrain")
	}
	if turn := e.endTurnWith(3); len(turn.Saves) != 1 || turn.Saves[0].Damage != 18 || !strings.Contains(turn.Saves[0].Reason, "force damage") {
		t.Fatalf("Blade Barrier: %+v", turn.Saves)
	}
	e.wantHP(rival, "164")

	e.refill()
	e.area(srd521.WallOfThornsSpell, areaOptions{distance: 10, size: 60, creatures: []uuid.UUID{rival}})
	if cast := e.cast(srd521.WallOfThornsSpell, 6, e.mira); cast.Total != 21 || !strings.Contains(e.encode(cast.Results), "21 piercing") {
		t.Fatalf("Wall of Thorns: %+v", cast)
	}
	if z := e.encounter().Zone; z.Spell != srd521.WallOfThornsSpell || e.encounter().Difficult(rival) || !e.encounter().Thickets(rival) {
		t.Fatalf("one concentration at a time: %+v", z)
	}
	if turn := e.endTurnWith(3); len(turn.Saves) != 1 || !strings.Contains(turn.Saves[0].Reason, "21 slashing damage") {
		t.Fatalf("Wall of Thorns: %+v", turn.Saves)
	}
	e.wantHP(rival, "122")
	// Each foot through the thorns costs the caster 4 feet as well.
	e.area(srd521.WallOfThornsSpell, areaOptions{distance: 0, size: 60, creatures: []uuid.UUID{e.mira}})
	e.dice.face = 20
	e.syncAction(combat.EncounterDodge)
	e.dice.face = 3
	p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterMove})
	if e.encounter().MoveCost() != 20 || !strings.Contains(strings.Join(p.Options, " "), "A wall of thorns: this 5-foot step costs 20 feet") {
		t.Fatalf("cost %d: %v", e.encounter().MoveCost(), p.Options)
	}
}

func TestIntegrationClassSpiritGuardians(t *testing.T) {
	e, rival := newListSpellEnv(t, "Class Spirit Guardians", srd521.SpiritGuardiansSpell)
	cast := e.cast(srd521.SpiritGuardiansSpell, 4, e.mira)
	if len(cast.Results) != 1 || !strings.Contains(cast.Results[0].Outcome, "radiant damage") || e.concentrating() != srd521.SpiritGuardiansSpell {
		t.Fatalf("cast: %+v", cast)
	}
	// The spirits appearing around a creature isn't it entering.
	e.wantHP(rival, "200")
	turn := e.endTurnWith(3)
	if len(turn.Saves) != 1 || turn.Saves[0].Trigger != srd521.ZoneTurnEnd || turn.Saves[0].Damage != 12 || !strings.Contains(turn.Saves[0].Reason, "radiant damage") {
		t.Fatalf("turn end: %+v", turn.Saves)
	}
	e.wantHP(rival, "188")
	if halved, err := e.encounter().Halved(rival); err != nil || !halved {
		t.Fatalf("Speed not halved: %v", err)
	}
	if halved, _ := e.encounter().Halved(e.mira); halved {
		t.Fatal("the caster is slowed")
	}
	// Out of the Emanation it is free, and coming back is entering.
	place := func(feet int) {
		e.mutateEncounter(func(enc *combat.Encounter) {
			space := *enc.SpaceOf(rival)
			space.DistanceFeet = &feet
			enc.SetFoeSpace(rival, space)
		})
	}
	place(20)
	e.syncAction(combat.EncounterDodge)
	if halved, _ := e.encounter().Halved(rival); halved || len(e.encounter().Zone.Members) != 0 {
		t.Fatalf("20 feet away: %+v", e.encounter().Zone)
	}
	place(10)
	if in := e.syncAction(combat.EncounterMove); len(in.Saves) != 1 || in.Saves[0].Trigger != srd521.ZoneEnters {
		t.Fatalf("entry: %+v", in.Saves)
	}
	e.wantHP(rival, "176")
	// An evil caster's spirits deal Necrotic damage.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_cleric_admission}','{"origin":{"alignment":"Lawful Evil"}}') WHERE id=$1`, e.mira)
	if turn = e.endTurnWith(3); len(turn.Saves) != 1 || !strings.Contains(turn.Saves[0].Reason, "necrotic damage") {
		t.Fatalf("evil caster: %+v", turn.Saves)
	}
	e.action(srd521.EndConcentration)
	if e.encounter().Zone != nil {
		t.Fatal("the spirits outlived the concentration")
	}
}

// A Cleric can designate foes as unaffected when it casts the spell.
func TestIntegrationSpiritGuardiansSparesAFoe(t *testing.T) {
	e, rival := newListSpellEnv(t, "Sparing Spirit Guardians", srd521.SpiritGuardiansSpell)
	entry := srd521.SpiritGuardiansSpell + ":" + srd521.GuardiansSpare
	if p := e.prepare(e.spell(entry, 3)); !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != rival {
		t.Fatalf("offer: %+v", p)
	}
	cast := e.cast(entry, 3, rival)
	if len(cast.Results) != 2 || cast.Results[0].TargetID != e.mira.String() || cast.Results[1].TargetID != rival.String() || !strings.Contains(cast.Results[1].Outcome, "is spared") {
		t.Fatalf("cast: %+v", cast.Results)
	}
	if turn := e.endTurnWith(3); len(turn.Saves) != 0 {
		t.Fatalf("a spared foe saves: %+v", turn.Saves)
	}
	e.wantHP(rival, "200")
	if halved, err := e.encounter().Halved(rival); err != nil || halved {
		t.Fatalf("a spared foe is slowed: %v", err)
	}
	// Casting it again without the option spares nobody.
	e.cast(srd521.SpiritGuardiansSpell, 3, e.mira)
	if turn := e.endTurnWith(3); len(turn.Saves) != 1 {
		t.Fatalf("a new cast: %+v", turn.Saves)
	}
}

func TestIntegrationCallLightning(t *testing.T) {
	e, rival := newListSpellEnv(t, "Call Lightning", srd521.CallLightningSpell)
	e.area(srd521.CallLightningSpell, areaOptions{distance: 120, size: 5, creatures: []uuid.UUID{rival}})
	e.unavailable("call-lightning:repeat", 0, "")
	if cast := e.cast(srd521.CallLightningSpell, 4, e.mira); cast.Total != 12 || cast.SlotsBefore == cast.SlotsAfter {
		t.Fatalf("cast: %+v", cast)
	}
	e.wantHP(rival, "188")
	if turn := e.endTurnWith(3); len(turn.Saves) != 0 {
		t.Fatalf("the cloud is no zone: %+v", turn.Saves)
	}
	// The second bolt keeps the cast's level and takes a Magic action and no slot.
	again := e.cast("call-lightning:repeat", 0, e.mira)
	if again.Total != 12 || again.SlotsBefore != again.SlotsAfter || e.encounter().Budget.Action {
		t.Fatalf("repeat: %+v", again)
	}
	e.wantHP(rival, "176")
	e.unavailable("call-lightning:repeat", 0, "")
}

func TestIntegrationDissonantWhispers(t *testing.T) {
	e, rival := newListSpellEnv(t, "Dissonant Whispers", srd521.DissonantWhispersSpell)
	e.dice.face = 20
	saved := e.cast(srd521.DissonantWhispersSpell, 1, rival)
	if saved.Total != 18 || strings.Contains(saved.Results[0].Outcome, "Reaction") {
		t.Fatalf("saved: %+v", saved)
	}
	e.wantHP(rival, "191")
	e.endTurnWith(3)
	from := e.encounter().DistanceTo(rival)
	failed := e.cast(srd521.DissonantWhispersSpell, 2, rival)
	if failed.Total != 12 || !strings.Contains(failed.Results[0].Outcome, "it uses its Reaction to move 30 feet away from you") || e.encounter().DistanceTo(rival) != from+30 || !e.actorOf(rival).ReactionSpent {
		t.Fatalf("failed: %+v at %d", failed, e.encounter().DistanceTo(rival))
	}
	e.wantHP(rival, "179")
}

// A creature that flees from the whispers provokes the caster's Opportunity
// Attack, on the caster's own turn, which goes on afterwards.
func TestIntegrationDissonantWhispersOpportunityAttack(t *testing.T) {
	for _, decline := range []bool{false, true} {
		e, rival := newListSpellEnv(t, "Whispers and a sword", srd521.DissonantWhispersSpell)
		sword := e.rangerWeapon("shortsword", "Shortsword")
		cast := e.cast(srd521.DissonantWhispersSpell, 1, rival)
		if enc := e.encounter(); !enc.WhispersPending() || enc.DistanceTo(rival) != 5 || !strings.HasSuffix(cast.Results[0].Outcome, "it uses its Reaction to flee from you") {
			t.Fatalf("no decision: %+v", cast.Results)
		}
		if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEndTurn}); p.Available {
			t.Fatal("the turn ended before the decision")
		}
		react := game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterReact, EntryID: sword.String()}
		p := e.prepare(react)
		if !p.Available || !strings.Contains(e.encode(p.Options), "before the creature flees from your Dissonant Whispers") {
			t.Fatalf("offer: %+v", p)
		}
		want := "191"
		var text string
		if decline {
			text = e.action(combat.EncounterDecline).Narrative
		} else {
			e.dice.queue = []int{15, 4}
			attack := receiptAs[srd521.AttackReceipt](t, e.confirm(e.request(react, rival)))
			if want = strconv.Itoa(191 - attack.Damage); attack.Outcome != "hit" || attack.Damage == 0 {
				t.Fatalf("attack: %+v", attack)
			}
		}
		enc := e.encounter()
		if enc.DistanceTo(rival) != 35 || enc.WhispersPending() || !enc.Active().Player || enc.Round != 1 || !enc.Budget.BonusAction || enc.Budget.Action || enc.Reaction.Available != decline || !e.actorOf(rival).ReactionSpent {
			t.Fatalf("afterwards at %d, %+v %+v: %s", enc.DistanceTo(rival), enc.Budget, enc.Reaction, text)
		}
		if decline && !strings.Contains(text, "Rival uses its Reaction to move 30 feet away from you.") {
			t.Fatal(text)
		}
		e.wantHP(rival, want)
	}
}

// The one it flees from is aimed at, though the caster fights another as well.
func TestIntegrationDissonantWhispersAmongSeveral(t *testing.T) {
	e, pair := startSavePair(t, "Whispers to one of two", srd521.FoeSkeleton, 5, srd521.DissonantWhispersSpell)
	e.rangerWeapon("shortsword", "Shortsword")
	e.cast(srd521.DissonantWhispersSpell, 1, pair[1])
	if enc := e.encounter(); !enc.WhispersPending() || enc.Reaction.Pending.TargetID != pair[1] || enc.DistanceTo(pair[1]) != 5 {
		t.Fatalf("no decision: %+v", enc.Reaction)
	}
	e.action(combat.EncounterDecline)
	if enc := e.encounter(); enc.DistanceTo(pair[0]) != 5 || enc.DistanceTo(pair[1]) != 35 || e.actorOf(pair[0]).ReactionSpent {
		t.Fatalf("at %d and %d", enc.DistanceTo(pair[0]), enc.DistanceTo(pair[1]))
	}
}

func TestIntegrationSuggestions(t *testing.T) {
	e, rival := newListSpellEnv(t, "Suggestions", srd521.SuggestionSpell, srd521.MassSuggestionSpell)
	at := e.encounter().DistanceTo(rival)
	// A single d20: nothing gives this save Advantage in a fight.
	e.dice.queue = []int{3, 20}
	wait := e.cast(srd521.SuggestionSpell+":"+srd521.SuggestWait, 2, rival)
	e.dice.queue = nil
	if !strings.Contains(wait.Results[0].Outcome, "fails") || !e.actorOf(rival).Has(srd521.ConditionCharmed) || e.concentrating() != srd521.SuggestionSpell {
		t.Fatalf("cast: %+v", wait)
	}
	for range 2 {
		result := e.action(combat.EncounterEndTurn)
		if turn := payloadOf(t, result); len(turn.NPC) != 0 || !strings.Contains(result.Narrative, "stands down as you suggested") || e.encounter().DistanceTo(rival) != at {
			t.Fatalf("standing down: %s", result.Narrative)
		}
	}
	// The caster's damage ends it.
	e.dice.face = 15
	e.cast("fire-bolt", 0, rival)
	e.dice.face = 3
	if e.actorOf(rival).Has(srd521.ConditionCharmed) {
		t.Fatal("damage did not end the suggestion")
	}
	if turn := e.endTurnWith(3); len(turn.NPC) != 1 {
		t.Fatalf("the freed creature doesn't fight: %+v", turn.NPC)
	}

	request := e.request(e.spell(srd521.MassSuggestionSpell+":"+srd521.SuggestLeave, 6), rival)
	leave := receiptAs[srd521.CohortCastReceipt](t, e.confirm(request))
	if !strings.Contains(leave.Results[0].Outcome, "fails") || e.concentrating() == srd521.MassSuggestionSpell {
		t.Fatalf("Mass Suggestion: %+v", leave)
	}
	result := e.action(combat.EncounterEndTurn)
	if !e.encounter().Active().Player {
		// Leaving the caster's reach waits for its Opportunity Attack.
		result = e.action(combat.EncounterDecline)
	}
	if e.encounter().DistanceTo(rival) <= at {
		t.Fatalf("it stayed at %d: %s", e.encounter().DistanceTo(rival), result.Narrative)
	}
}

func TestIntegrationSpiritualWeapon(t *testing.T) {
	e, rival := newListSpellEnv(t, "Spiritual Weapon", srd521.SpiritualWeaponSpell)
	// 10 + 7 hits AC 14: 2d8 + 3 with a level 3 slot. It is a Bonus Action.
	e.dice.queue = []int{10}
	cast := e.cast(srd521.SpiritualWeaponSpell, 3, rival)
	if cast.Total != 9 || !e.encounter().Budget.Action || e.encounter().Budget.BonusAction {
		t.Fatalf("cast: %+v %+v", cast, e.encounter().Budget)
	}
	e.wantHP(rival, "191")
	e.unavailable("spiritual-weapon:repeat", 0, "")
	e.endTurnWith(3)
	// Nobody has moved, so the weapon still floats beside the Rival.
	e.dice.queue = []int{10}
	if again := e.cast("spiritual-weapon:repeat", 0, rival); again.Total != 9 || again.SlotsBefore != again.SlotsAfter {
		t.Fatalf("repeat: %+v", again)
	}
	e.wantHP(rival, "182")
	e.endTurnWith(3)
	// Once somebody has, the owner says whom it can reach.
	e.mutateEncounter(func(enc *combat.Encounter) {
		far, space := 40, *enc.SpaceOf(rival)
		space.DistanceFeet = &far
		enc.SetFoeSpace(rival, space)
	})
	e.unavailable("spiritual-weapon:repeat", 0, "The GM has to say which creatures your weapon can reach now.")
}

// The owner answers for the cloud and the weapon, and every class that has one
// of these spells on its list can cast it.
func TestIntegrationListSpellsByClass(t *testing.T) {
	for _, class := range []struct {
		id    string
		die   int
		cases []sceneCase
	}{
		{"cleric", 8, []sceneCase{
			{entry: "blade-barrier", slot: 6, values: game.SceneAnswers{"inside": {"Bones"}, "size_feet": {"40"}}},
			{entry: "spirit-guardians", slot: 3},
			{entry: "spiritual-weapon", slot: 2},
		}},
		{"druid", 8, []sceneCase{
			{entry: "call-lightning", slot: 3, values: game.SceneAnswers{"inside": {"Bones"}, "storm": {"no"}}},
			{entry: "wall-of-fire", slot: 4, values: game.SceneAnswers{"inside": {"Bones"}, "size_feet": {"60"}, "near": {"Rattle"}}},
			{entry: "wall-of-thorns", slot: 6, values: game.SceneAnswers{"inside": {"Bones"}, "size_feet": {"60"}}},
			{entry: "incendiary-cloud", slot: 8, values: game.SceneAnswers{"inside": {"Bones"}}},
		}},
		{"sorcerer", 6, []sceneCase{
			{entry: "cloudkill", slot: 5, values: game.SceneAnswers{"inside": {"Bones"}}},
			{entry: "suggestion:suggest-leave", slot: 2},
			{entry: "mass-suggestion:suggest-wait", slot: 6},
		}},
		{"bard", 8, []sceneCase{
			{entry: "dissonant-whispers", slot: 1},
		}},
	} {
		t.Run(class.id, func(t *testing.T) {
			s := newSceneTable(t, class.id, class.die, true, map[string]int{"Bones": 20, "Rattle": 25})
			for _, tc := range class.cases {
				id, _, _ := strings.Cut(tc.entry, ":")
				s.hold(id)
			}
			// A Somatic component needs a free hand; the Druid's is its focus.
			if class.id == "sorcerer" {
				s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1 AND item_type='weapon'`, s.actor)
			}
			s.fight(s.names["Bones"])
			for _, tc := range class.cases {
				preview := s.previewIntent(castIntent(tc.entry, tc.slot))
				if tc.values != nil {
					form := s.form(game.SceneFormSubject(preview.Intent))
					if preview.Available || form == nil || !form.Needed {
						t.Errorf("%s before the ruling: %+v %+v", tc.entry, preview, form)
						continue
					}
					if err := s.answer(form, tc.values); err != nil {
						t.Errorf("%s: %v (%s)", tc.entry, err, s.encode(form.Fields))
						continue
					}
					preview = s.previewIntent(castIntent(tc.entry, tc.slot))
				}
				if !preview.Available || len(preview.Targets) == 0 {
					t.Errorf("%s: %t %s", tc.entry, preview.Available, preview.Reason)
				}
			}
		})
	}
}

// A drifting cloud, a wall's hot side and a floating weapon ask the owner again
// while they last.
func TestIntegrationListSpellsKeepAsking(t *testing.T) {
	s := newSceneTable(t, "cleric", 8, true, map[string]int{"Bones": 20, "Rattle": 25})
	bones, rattle := s.names["Bones"], s.names["Rattle"]
	s.hold("spiritual-weapon")
	s.fight(bones)
	p := s.previewIntent(castIntent("spiritual-weapon", 2))
	s.confirm(s.request(p, bones), 2)
	s.moves("Bones", 15, "none")
	form := s.form(game.SceneFormSubject(castIntent("spiritual-weapon:repeat", 0)))
	if form == nil || !form.Needed {
		t.Fatalf("no question about the weapon: %+v", form)
	}
	s.mustRefuse(form, game.SceneAnswers{"inside": {}}, "Choose at least one creature")
	s.must(s.answer(form, game.SceneAnswers{"inside": {"Rattle"}}))
	repeat := s.previewIntent(castIntent("spiritual-weapon:repeat", 0))
	if slices.ContainsFunc(repeat.Targets, func(x game.ActionTarget) bool { return x.ID == bones }) || repeat.Available && !slices.ContainsFunc(repeat.Targets, func(x game.ActionTarget) bool { return x.ID == rattle }) {
		t.Fatalf("repeat: %+v", repeat)
	}
}
