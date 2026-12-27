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
)

// rosterRuling is a roster foe's srd521_target ruling at distance from actor.
func rosterRuling(t *testing.T, actor uuid.UUID, slug string, distance int) string {
	t.Helper()
	_, version, err := srd521.FoeRecord(slug)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf(`{"profile":%q,"actor_id":"%s","distance_feet":%d,"line_of_sight":true,"cover":"none","foe":{"slug":%q,"version":%q}}`, srd521.FoeProfile, actor, distance, slug, version)
}

// rosterFoe adds a known roster foe distance feet from Mira and starts the
// encounter against it with Mira's turn active.
func (e *circleEnv) rosterFoe(name, slug string, hp, distance int) uuid.UUID {
	e.t.Helper()
	id := e.creature(name, hp, distance, "none")
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, id, rosterRuling(e.t, e.mira, slug, distance))
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, id))
	if !e.encounter().Active().Player {
		e.t.Fatal("the foe went first")
	}
	return id
}

func (e *circleEnv) npcHP(id uuid.UUID) int {
	return e.parseHP(e.scalar(`SELECT hp::text FROM npcs WHERE id=$1`, id))
}

func (e *circleEnv) counterspell(slot int) game.ActionIntent {
	return game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterCounterspell, SlotLevel: slot}
}

// #1277, #1278: a Priest Acolyte missing Hit Points casts Healing Word on
// itself as its turn starts, and Mira, who sees it 30 feet away, may answer
// with Counterspell. Mira's spell save DC is 15; the Acolyte's Constitution
// save is +1 and its Radiant Flame +4 against Armor Class 11.
func TestIntegrationCounterspellAgainstAFoe(t *testing.T) {
	e := newCircleEnv(t, "Counterspell")
	e.entitle(srd521.CounterspellSpell)
	e.unavailable(srd521.CounterspellSpell, 3, "reaction window")
	priest := e.rosterFoe("Acolyte", srd521.FoePriestAcolyte, 5, 30)
	if a := e.actorOf(priest); a.MaxHP != 11 || a.HP != 5 {
		t.Fatalf("Acolyte: %+v", a)
	}
	if p := e.prepare(e.counterspell(3)); p.Available || !strings.Contains(p.Reason, "No eligible reaction is pending") {
		t.Fatalf("no window: %+v", p)
	}
	// Its turn starts with the cast, which waits: nothing heals or is spent.
	hp := e.playerHP()
	turn := e.hitPlayer(3)
	enc := e.encounter()
	if len(turn.NPC) != 0 || !enc.FoeSpellPending() || enc.Reaction.Pending.TargetID != priest || !enc.Reaction.Available || e.npcHP(priest) != 5 || !e.actorOf(priest).UseSpent(srd521.FoeHealingWord) {
		t.Fatalf("window: %+v %+v", turn.NPC, enc.Reaction)
	}
	if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEndTurn}); p.Available || !strings.Contains(p.Reason, "Choose or decline") {
		t.Fatalf("other action: %+v", p)
	}
	if p := e.prepare(e.counterspell(2)); p.Available {
		t.Fatalf("level 2 slot: %+v", p)
	}
	if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterShield, SlotLevel: 1}); p.Available {
		t.Fatalf("Shield: %+v", p)
	}
	before, calls := campaignSnapshot(t, e.campaign), e.dice.calls
	p := e.prepare(e.counterspell(3))
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "reaction", Amount: 1}) || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-3", Amount: 1}) || !strings.Contains(strings.Join(p.Options, " "), "spell save DC 15") || campaignSnapshot(t, e.campaign) != before || e.dice.calls != calls {
		t.Fatalf("preview: %+v", p)
	}
	// Constitution save 3 + 1 = 4 fails: the spell dissipates. The Acolyte's
	// turn goes on: Radiant Flame 3 + 4 = 7 misses.
	result := e.confirmTwice(e.request(e.counterspell(3)))
	cast := receiptAs[srd521.CohortCastReceipt](t, result)
	npc := payloadOf(t, result).NPC
	if cast.Spell != srd521.CounterspellSpell || cast.SlotLevel != 3 || e.slotsLeft() != "[4, 3, 2, 3, 2, 1, 0, 0, 0]" || len(cast.Results) != 1 || !strings.Contains(cast.Results[0].Outcome, "dissipates") || e.npcHP(priest) != 5 || !strings.Contains(result.Narrative, "fails (d20 3 +1 = 4 against DC 15)") {
		t.Fatalf("cast: %+v slots %s; %s", cast, e.slotsLeft(), result.Narrative)
	}
	if len(npc) != 1 || npc[0].Weapon != "Radiant Flame" || npc[0].Outcome != "miss" || e.playerHP() != hp || !e.encounter().Active().Player || e.encounter().Reaction.Pending != nil {
		t.Fatalf("turn: %+v", npc)
	}
	// Divine Aid is spent: its next turn casts nothing and opens no window.
	if turn := e.hitPlayer(3); e.encounter().FoeSpellPending() || len(turn.NPC) != 1 || e.npcHP(priest) != 5 {
		t.Fatalf("second turn: %+v", turn.NPC)
	}
}

// #1278: declined, or answered when the save succeeds, Healing Word takes
// effect once: 2d4 + 2. Without Counterspell it resolves at once.
func TestIntegrationFoeHealingWord(t *testing.T) {
	// Declined: no slot or Reaction spent; it heals 3 + 3 + 2, up to 11.
	e := newCircleEnv(t, "Healing Word declined")
	e.entitle(srd521.CounterspellSpell)
	priest := e.rosterFoe("Acolyte", srd521.FoePriestAcolyte, 5, 30)
	e.hitPlayer(3)
	declined := e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDecline}))
	if !strings.Contains(declined.Narrative, "Counterspell declined") || !strings.Contains(declined.Narrative, "regains 6 Hit Points") || e.npcHP(priest) != 11 || e.slotsLeft() != "[4, 3, 3, 3, 2, 1, 0, 0, 0]" || !e.encounter().Active().Player {
		t.Fatalf("decline: %s", declined.Narrative)
	}

	// The save succeeds, 14 + 1 = 15: the slot is spent and it heals.
	e = newCircleEnv(t, "Healing Word saved")
	e.entitle(srd521.CounterspellSpell)
	priest = e.rosterFoe("Acolyte", srd521.FoePriestAcolyte, 5, 30)
	e.hitPlayer(3)
	e.dice.face = 14
	result := e.confirm(e.request(e.counterspell(3)))
	e.dice.face = 3
	cast := receiptAs[srd521.CohortCastReceipt](t, result)
	if !strings.Contains(cast.Results[0].Outcome, "takes effect") || e.npcHP(priest) != 11 || e.slotsLeft() != "[4, 3, 2, 3, 2, 1, 0, 0, 0]" || !strings.Contains(result.Narrative, "succeeds") {
		t.Fatalf("saved: %+v; %s", cast, result.Narrative)
	}

	// A caster with no Counterspell sees the spell take effect at once.
	e = newCircleEnv(t, "Healing Word")
	priest = e.rosterFoe("Acolyte", srd521.FoePriestAcolyte, 5, 30)
	turn := e.hitPlayer(3)
	if e.encounter().FoeSpellPending() || e.npcHP(priest) != 11 || len(turn.NPC) != 1 || !e.encounter().Active().Player {
		t.Fatalf("no reactor: %+v", turn.NPC)
	}
}

// A Lemure is a Fiend: Protection from Evil and Good gives its attacks
// Disadvantage (#913), and its stat block's Fire Immunity stops Fire Bolt.
func TestIntegrationRosterFiendAndUndead(t *testing.T) {
	e := newCircleEnv(t, "Roster fiend")
	e.holyWater(25)
	e.cast("protection-from-evil-and-good", 1, e.mira)
	lemure := e.rosterFoe("Lemure", srd521.FoeLemure, 9, 5)
	if kind := game.ChannelCreatureType(e.encounter(), lemure); kind != "fiend" {
		t.Fatalf("type %q", kind)
	}
	turn := e.hitPlayer(3)
	if len(turn.NPC) != 1 || turn.NPC[0].Weapon != "Vile Slime" || !slices.Contains(turn.NPC[0].Disadvantage, srd521.EvilWardDisadvantage) {
		t.Fatalf("Vile Slime: %+v", turn.NPC)
	}
	if !slices.Contains(turn.NPC[0].SourceIDs, srd521.SourceID(srd521.ProtectionFromEvilAndGoodSpell)) || slices.Contains(turn.NPC[0].SourceIDs, srd521.SourceID(srd521.DispelEvilAndGoodSpell)) {
		t.Fatalf("Protection receipt must not claim an uncast ward: %v", turn.NPC[0].SourceIDs)
	}
	// Fire Bolt 3 + 7 = 10 hits Armor Class 9 and does nothing.
	e.cast("fire-bolt", 0, lemure)
	if e.npcHP(lemure) != 9 {
		t.Fatalf("Lemure HP %d", e.npcHP(lemure))
	}

	// A Skeleton is Undead and takes double Bludgeoning damage; the stat
	// block's Wisdom save (-1) replaces the ruled one.
	e = newCircleEnv(t, "Roster undead")
	skeleton := e.rosterFoe("Skeleton", srd521.FoeSkeleton, 13, 30)
	if kind := game.ChannelCreatureType(e.encounter(), skeleton); kind != "undead" {
		t.Fatalf("type %q", kind)
	}
	// At 30 feet it shoots: Shortbow 3 + 5 = 8 misses Armor Class 11.
	if turn := e.hitPlayer(3); len(turn.NPC) != 1 || turn.NPC[0].Weapon != "Shortbow" {
		t.Fatalf("Shortbow: %+v", turn.NPC)
	}
}

func TestIntegrationEvilWardAttackSources(t *testing.T) {
	protection := srd521.ProtectionFromEvilAndGoodSpell
	dispel := srd521.DispelEvilAndGoodSpell
	for _, c := range []struct {
		name, foe   string
		casts, want []string
	}{
		{"Dispel only", srd521.FoeLemure, []string{dispel}, []string{dispel}},
		{"both wards", srd521.FoeLemure, []string{protection, dispel}, []string{protection, dispel}},
		{"wrong creature type", srd521.FoePriestAcolyte, []string{protection, dispel}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newCircleEnv(t, c.name)
			for _, cast := range c.casts {
				if cast == dispel {
					e.cast(dispel, 5, e.mira)
					continue
				}
				// Separate known, owned caster, so these two real concentration
				// casts can overlap lawfully on the same recipient.
				recipient := e.mira
				stats := e.scalar(`SELECT stats::text FROM player_characters WHERE id=$1`, recipient)
				e.mira = e.character("Second Cleric", []byte(stats), 11, 80, 85000)
				e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, recipient, e.encode(e.targetRuling(5, "none", true)))
				e.holyWater(25)
				e.cast(protection, 1, recipient)
				e.mira = recipient
			}
			distance := 5
			if c.foe == srd521.FoePriestAcolyte {
				distance = 30 // Radiant Flame is ranged.
			}
			e.rosterFoe("Attacker", c.foe, 30, distance)
			result := e.hitPlayer(3)
			if len(result.NPC) != 1 {
				t.Fatalf("attacks: %+v", result.NPC)
			}
			attack := result.NPC[0]
			want := []string{}
			for _, source := range c.want {
				want = append(want, srd521.SourceID(source))
			}
			got := []string{}
			for _, source := range attack.SourceIDs {
				if source == srd521.SourceID(protection) || source == srd521.SourceID(dispel) {
					got = append(got, source)
				}
			}
			if !slices.Equal(got, want) {
				t.Fatalf("sources = %v, want %v", got, want)
			}
			if len(want) > 0 && (!slices.Equal(attack.Disadvantage, []string{srd521.EvilWardDisadvantage}) || len(attack.D20s) != 2) {
				t.Fatalf("both wards must still produce only one disadvantage: %+v", attack)
			}
			if len(want) == 0 && (slices.Contains(attack.Disadvantage, srd521.EvilWardDisadvantage) || len(attack.D20s) != 0) {
				t.Fatalf("wrong creature type was warded: %+v", attack)
			}
		})
	}
}

// A Priest Acolyte is a Humanoid, so Hold Person offers it without a ruled
// type, and a Lemure is not.
func TestIntegrationRosterTypesForHoldPerson(t *testing.T) {
	e := newCircleEnv(t, "Hold Person roster")
	priest := e.rosterFoe("Acolyte", srd521.FoePriestAcolyte, 11, 30)
	p := e.prepare(e.spell("hold-person", 2))
	if !p.Available || !slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == priest }) {
		t.Fatalf("Hold Person: %+v", p)
	}
}

// rosterFoe makes the table's target a roster foe 5 feet away.
func (f *featureTable) rosterFoe(slug string) {
	f.t.Helper()
	f.exec(`UPDATE npcs SET properties=$2::jsonb WHERE id=$1`, f.target, `{"srd521_target":`+rosterRuling(f.t, f.actor, slug, 5)+`}`)
}

// #911: against a Fiend, Divine Smite adds 1d8: a level 1 slot rolls 3d8 at
// a Lemure (Armor Class 9).
func TestIntegrationDivineSmiteOnARosterFiend(t *testing.T) {
	f := newResourceTable(t, "paladin", 5, 16)
	f.entitlePaladinCasting(srd521.DivineSmiteSpell)
	f.rosterFoe(srd521.FoeLemure)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	longsword := f.equip("longsword", "Longsword")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	if hit := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, longsword.String(), f.target, 15, 4)); hit.Outcome != "hit" {
		t.Fatalf("hit %+v", hit)
	}
	p := f.cast(srd521.DivineSmiteSpell, 1)
	receipt := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.target), 1, 1, 2))
	if len(receipt.Dice) != 3 || receipt.Total != 4 {
		t.Fatalf("receipt: %+v", receipt)
	}
}

// #564: Turn Undead chooses a roster Skeleton foe, which fails its Wisdom
// save (DC 12) and is Frightened and Incapacitated.
func TestIntegrationTurnUndeadOnARosterSkeleton(t *testing.T) {
	f := newResourceTable(t, "cleric", 7, 10)
	f.holySymbol()
	f.rosterFoe(srd521.FoeSkeleton)
	f.spellRuled(f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	p := f.previewIntent(channel("turn-undead"))
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.target {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{f.target}
	turn := receiptAs[srd521.ChannelReceipt](t, f.roll(request, 2))
	if len(turn.Results) != 1 || turn.Results[0].Saved == nil || *turn.Results[0].Saved {
		t.Fatalf("receipt: %+v", turn)
	}
	if held := f.actor2(f.target); !held.Conditions.HasFromSource(srd521.ConditionFrightened, srd521.TurnUndeadConditionSource) {
		t.Fatalf("conditions: %+v", held.Conditions)
	}
}
