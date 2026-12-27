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
	// The terminal's /fight rebuke previews the same cast.
	if q, err := e.engine().PreviewFight(t.Context(), e.campaign, game.ActionIntent{Kind: free.Kind, EntryID: free.EntryID, SlotLevel: free.SlotLevel}); err != nil || q.Intent != free || q.ExpectedRevision != p.ExpectedRevision {
		t.Fatalf("terminal preview: %+v %v", q, err)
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

// wolfForm puts a Druid in a Wolf's form for the campaign's first day.
func (e *circleEnv) wolfForm() {
	e.t.Helper()
	beast, err := srd521.BeastFormRecord("wolf")
	e.must(err)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features}',stats#>'{srd521,features}' || jsonb_build_object('known_forms',jsonb_build_array('wolf'),'wild_shape',jsonb_build_object('form','wolf','revision',$2::text,'started_at',0,'until',86400,'equipment','merge'))) WHERE id=$1`, e.mira, beast.Revision)
}

// #2099: a Resistance the species or the class gives halves the damage its
// character takes: Poison from the Lemure's Vile Slime.
// Draconic Resilience: while a Sorcerer wears no armor, its Armor Class is 10
// plus its Dexterity and Charisma modifiers, for a foe's attack as on the
// sheet, and its Hit Point maximum grows by 3 and then 1 a level.
func TestIntegrationDraconicResilienceTurnsAttacks(t *testing.T) {
	e := createdSpecies(t, "sorcerer", "acolyte", "b", "human", "")
	e.levelled(6, "sorcerer", 6)
	sheet := e.sheetOf(e.mira)
	ac := sheet.Defenses["armor-class"].Value
	if want := 10 + sheet.Abilities["dexterity"].Modifier.Value + sheet.Abilities["charisma"].Modifier.Value; ac != want || sheet.Abilities["charisma"].Modifier.Value < 1 {
		t.Fatalf("Armor Class %d, want %d", ac, want)
	}
	var maximum int
	e.must(testPool.QueryRow(t.Context(), `SELECT max_hp FROM player_characters WHERE id=$1`, e.mira).Scan(&maximum))
	// Hit Dice: 6 at level 1, then rolls of 3, 5 and 1 and the fixed 4 twice.
	if want := 6 + 3 + 4 + 5 + 4 + 1 + 6*sheet.Abilities["constitution"].Modifier.Value + 6; maximum != want {
		t.Fatalf("Hit Point maximum %d, want %d", maximum, want)
	}
	// The Lemure's Vile Slime has +2 to hit.
	e.startRoster("Lemure", srd521.FoeLemure, 21, 5)
	for _, swing := range []struct {
		total int
		hit   bool
	}{{ac - 1, false}, {ac, true}} {
		hp := e.playerHP()
		turn, narrative := e.turnWith(4, swing.total-2)
		if len(turn.NPC) != 1 || (e.playerHP() < hp) != swing.hit {
			t.Fatalf("a total of %d against AC %d: %d to %d; %s", swing.total, ac, hp, e.playerHP(), narrative)
		}
	}
}

func TestIntegrationOwnResistanceHalvesDamage(t *testing.T) {
	fiend := func(t *testing.T) *circleEnv {
		e := newWarlockEnv(t, "Fiendish Resilience", warlockOptions{level: srd521.FiendishResilienceLevel, charisma: 16, fiend: true}, "hold-person")
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,resilience}','"poison"') WHERE id=$1`, e.mira)
		return e
	}
	// A form's statistics replace the Dwarf's Resistance.
	shaped := func(t *testing.T) *circleEnv {
		e := createdSpecies(t, "druid", "acolyte", "b", "dwarf", "")
		e.levelled(2, "druid", 8)
		e.wolfForm()
		return e
	}
	affinity := func(t *testing.T) *circleEnv {
		e := createdSpecies(t, "sorcerer", "acolyte", "b", "human", "")
		e.levelled(6, "sorcerer", 6)
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,elemental_affinity}','"poison"') WHERE id=$1`, e.mira)
		return e
	}
	for _, tc := range []struct {
		name   string
		player func(*testing.T) *circleEnv
		took   int
	}{
		{"elemental affinity", affinity, 2},
		{"dwarf", func(t *testing.T) *circleEnv { return createdSpecies(t, "fighter", "soldier", "a", "dwarf", "") }, 2},
		{"human", func(t *testing.T) *circleEnv { return createdSpecies(t, "fighter", "soldier", "a", "human", "") }, 4},
		{"fiendish resilience", fiend, 2},
		{"dwarf in a Wild Shape form", shaped, 4},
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

// #2106, #2108: at level 5 each lineage or legacy casts its level 3 and level 5
// spells once without a slot, with the ability its player chose, in a class
// with no slots and in one that has them. Hellish Rebuke has its own test
// above; Darkness, Faerie Fire and Misty Step wait for a ruled place.
func TestIntegrationLineageSpellsCastWithoutASlot(t *testing.T) {
	for _, tc := range []struct {
		species, lineage, cantrip, third, fifth string
		// fight says the spells need a foe and an encounter.
		fight bool
	}{
		{"tiefling", "abyssal", srd521.PoisonSpraySpell, srd521.RayOfSicknessSpell, srd521.HoldPersonSpell, true},
		{"tiefling", "chthonic", srd521.ChillTouchSpell, srd521.FalseLifeSpell, srd521.RayOfEnfeeblementSpell, true},
		{"tiefling", "infernal", srd521.FireBoltSpell, "", "", true},
		{"elf", "high-elf", "", "detect-magic", "", false},
		{"elf", "wood-elf", "", srd521.LongstriderSpell, "pass-without-trace", false},
		{"gnome", "forest-gnome", "", srd521.SpeakWithAnimalsSpell, "", false},
	} {
		for _, class := range []string{"fighter", "cleric"} {
			t.Run(tc.lineage+" "+class, func(t *testing.T) {
				background, pack, die := "soldier", "a", 10
				if class == "cleric" {
					background, pack, die = "acolyte", "b", 8
				}
				e := createdSpecies(t, class, background, pack, tc.species, tc.lineage)
				e.levelled(5, class, die)
				slots := e.resource("spell-slot-1") + e.resource("spell-slot-2")
				target := e.mira
				if tc.fight {
					target = startWaveEncounter(t, e, true)
				}
				next := func() {
					if tc.fight {
						e.action(combat.EncounterEndTurn)
					}
				}
				if tc.cantrip != "" {
					e.cast(tc.cantrip, 0, target)
					next()
				}
				for _, id := range []string{tc.third, tc.fifth} {
					if id == "" {
						continue
					}
					on := target
					if id == srd521.FalseLifeSpell {
						on = e.mira
					}
					// A Forest Gnome has as many as its Proficiency Bonus.
					full, left := "1/1", "0/1"
					if tc.species == "gnome" {
						full, left = "3/3", "2/3"
					}
					if got := e.resource("species-spell-" + id); got != full {
						t.Fatalf("%s free casts %q", id, got)
					}
					cast := e.cast(id+":species", 0, on)
					if cast.SlotsAfter != cast.SlotsBefore || e.resource("species-spell-"+id) != left {
						t.Fatalf("%s: %+v, %s left", id, cast, e.resource("species-spell-"+id))
					}
					next()
					if tc.species == "gnome" {
						e.cast(id+":species", 0, on)
						e.cast(id+":species", 0, on)
					}
					e.unavailable(id+":species", 0, "Long Rest")
				}
				if got := e.resource("spell-slot-1") + e.resource("spell-slot-2"); got != slots {
					t.Fatalf("slots %s after %s", got, slots)
				}
				if tc.fight {
					return
				}
				// With a slot it casts the same spell again; without one it can't.
				if class == "fighter" {
					e.unavailable(tc.third, 1, "No level 1 spell slot remains.")
				} else if e.cast(tc.third, 1, e.mira); e.resource("spell-slot-1") != "3/4" {
					t.Fatalf("slot cast: %s", e.resource("spell-slot-1"))
				}
				e.rest("")
				if got := e.resource("species-spell-" + tc.third); got[:1] != got[2:] {
					t.Fatalf("after a Long Rest: %s", got)
				}
			})
		}
	}
}
