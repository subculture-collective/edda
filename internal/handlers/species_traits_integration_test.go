//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// levelled takes a created character to a level with the choices its sheet
// offers.
func (e *circleEnv) levelled(level int, class string, die int) {
	e.t.Helper()
	p := &playthrough{classTable: &classTable{t: e.t, campaign: e.campaign, actor: e.mira, location: e.location, dice: &lifecycleIntegrationDice{}, queries: statedb.New(testPool)}}
	p.toLevel(level, class, die)
}

// #2106: an Infernal Tiefling of level 3 answers a hit with Hellish Rebuke
// once per Long Rest without a spell slot, whatever its class.
func TestIntegrationTieflingRebukesWithoutASlot(t *testing.T) {
	e := createdSpecies(t, "fighter", "soldier", "a", "tiefling", "infernal")
	free := game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterHellishRebuke, EntryID: srd521.CohortSpecies, SlotLevel: 1}
	e.levelled(3, "fighter", 10)
	if got := e.resource("species-spell-hellish-rebuke"); got != "1/1" {
		t.Fatalf("free cast %q", got)
	}
	rival := startWaveEncounter(t, e, false)
	hp := e.playerHP()
	e.hitPlayer(20)
	pending := e.encounter().Reaction.Pending
	if e.playerHP() >= hp || pending == nil || pending.Damaged == nil || !pending.Damaged.Rebuke {
		t.Fatalf("window: %+v hp %d of %d", pending, e.playerHP(), hp)
	}
	// A Fighter has no slots, and the free cast is a level 1 cast.
	for _, bad := range []game.ActionIntent{e.rebuke(1), {ActorID: e.mira, Kind: combat.EncounterHellishRebuke, EntryID: srd521.CohortSpecies, SlotLevel: 2}, {ActorID: e.mira, Kind: combat.EncounterHellishRebuke, EntryID: "initiate-wizard", SlotLevel: 1}} {
		if p := e.prepare(bad); p.Available {
			t.Fatalf("%+v: %+v", bad, p)
		}
	}
	p := e.prepare(free)
	if !p.Available || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: "reaction", Amount: 1}, {ResourceID: "species-spell-hellish-rebuke", Amount: 1}}) || !strings.Contains(strings.Join(p.Options, " "), "2d10 Fire") {
		t.Fatalf("preview: %+v", p)
	}
	// A failed save (1 + 1) takes two 10s, which kills the foe and ends the fight.
	e.exec(`UPDATE npcs SET hp=20 WHERE id=$1`, rival)
	rebuke := func() (srd521.CohortCastReceipt, string) {
		e.dice.queue, e.dice.face = []int{1}, 10
		defer func() { e.dice.queue, e.dice.face = nil, 3 }()
		result := e.confirmTwice(e.request(free))
		return receiptAs[srd521.CohortCastReceipt](t, result), result.Narrative
	}
	cast, text := rebuke()
	if cast.Total != 20 || e.hp(rival) != "0" || !strings.Contains(text, "no slot") || e.resource("species-spell-hellish-rebuke") != "0/1" {
		t.Fatalf("cast: %+v hp %s, %s; %s", cast, e.hp(rival), e.resource("species-spell-hellish-rebuke"), text)
	}
	e.rest("")
	if got := e.resource("species-spell-hellish-rebuke"); got != "1/1" {
		t.Fatalf("after the rest %q", got)
	}
	// Once it is spent, the next hit opens no window.
	startWaveEncounter(t, e, false)
	e.hitPlayer(20)
	rebuke()
	hp = e.playerHP()
	e.hitPlayer(20)
	if pending := e.encounter().Reaction.Pending; e.playerHP() >= hp || pending != nil || !e.encounter().Active().Player {
		t.Fatalf("spent: %+v", pending)
	}
}

// #2099: a Resistance the species or the class gives halves the damage its
// character takes: Poison from the Lemure's Vile Slime.
func TestIntegrationOwnResistanceHalvesDamage(t *testing.T) {
	fiend := func(t *testing.T) *circleEnv {
		e := newWarlockEnv(t, "Fiendish Resilience", warlockOptions{level: srd521.FiendishResilienceLevel, charisma: 16, fiend: true}, "hold-person")
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,resilience}','"poison"') WHERE id=$1`, e.mira)
		return e
	}
	for _, tc := range []struct {
		name   string
		player func(*testing.T) *circleEnv
		took   int
	}{
		{"dwarf", func(t *testing.T) *circleEnv { return createdSpecies(t, "fighter", "soldier", "a", "dwarf", "") }, 2},
		{"human", func(t *testing.T) *circleEnv { return createdSpecies(t, "fighter", "soldier", "a", "human", "") }, 4},
		{"fiendish resilience", fiend, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := tc.player(t)
			e.startRoster("Lemure", srd521.FoeLemure, 21, 5)
			hp := e.playerHP()
			turn, narrative := e.turnWith(4, 19)
			if len(turn.NPC) != 1 || turn.NPC[0].DamageType != "poison" || hp-e.playerHP() != tc.took || strings.Contains(narrative, "halves 4 to 2") != (tc.took == 2) {
				t.Fatalf("took %d, want %d; %s", hp-e.playerHP(), tc.took, narrative)
			}
		})
	}
}

// #2104: a Human's finished Long Rest grants Heroic Inspiration, once held it
// adds none, and other species gain none.
func TestIntegrationHumanLongRestGrantsHeroicInspiration(t *testing.T) {
	for _, class := range []string{"fighter", "monk", "wizard"} {
		t.Run(class, func(t *testing.T) {
			e := createdSpecies(t, class, "acolyte", "a", "human", "")
			held := func() bool { return e.sheetOf(e.mira).HeroicInspiration }
			p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: srd521.LongRest})
			if held() || !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Resourceful grants Heroic Inspiration") {
				t.Fatalf("before: %v %+v", held(), p)
			}
			if text := e.rest("").Narrative; !held() || !strings.Contains(text, "You gain Heroic Inspiration (Resourceful).") {
				t.Fatalf("rest: %v; %s", held(), text)
			}
		})
	}
	e := createdSpecies(t, "fighter", "acolyte", "a", "orc", "")
	if text := e.rest("").Narrative; e.sheetOf(e.mira).HeroicInspiration || strings.Contains(text, "Heroic Inspiration") {
		t.Fatalf("an Orc: %s", text)
	}
}
