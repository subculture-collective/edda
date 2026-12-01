//go:build integration

package handlers_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// openFoe gives the encounter's foe the ordinary 5-foot facts.
func (f *featureTable) openFoe() {
	f.exec(`UPDATE npcs SET properties=$2 WHERE id=$1`, f.target, fmt.Sprintf(`{"srd521_target":{"profile":"ordinary-spatial-fixture-v1","actor_id":"%s","distance_feet":5,"line_of_sight":true,"cover":"none","size":"medium","actor_size":"medium"}}`, f.actor))
}

func TestIntegrationMonkMartialArtsAndEmpoweredStrikes(t *testing.T) {
	f := newMonkTable(t, 6, 14000)
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	strike := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: entry}
	}
	hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)

	// Preview rolls and writes nothing, and names the die and the modifier once.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(strike(srd521.UnarmedMartialArts))
	options := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(options, "1d8 +1 (Strength) Bludgeoning") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{15, 6}, actionStages[1:]...)
	request, result := f.races(request, 15, 6)
	hit := receiptAs[srd521.UnarmedReceipt](t, result)
	// Monk level 6: d8 face 6 replaces the 1, plus Strength +1 once.
	if hit.Attack == nil || hit.Attack.Damage != 7 || hit.Attack.DamageType != "bludgeoning" || len(hit.Attack.DamageDice) != 1 || hit.Attack.DamageModifier != 1 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-7 {
		t.Fatalf("Martial Arts: %+v", hit.Attack)
	}
	f.replays(request, result)

	// Extra Attack: the second strike chooses Force and adds no damage.
	forced := receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, srd521.UnarmedMartialArtsForce, f.target, 15, 3))
	if forced.Attack.Damage != 4 || forced.Attack.DamageType != "force" || !strings.Contains(forced.Effect, "4 force damage") || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-11 {
		t.Fatalf("Force: %+v %s", forced.Attack, forced.Effect)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)

	// Plain Force keeps the ordinary 1 + Strength with no die.
	plain := receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, srd521.UnarmedForce, f.target, 15))
	if plain.Attack.Damage != 2 || plain.Attack.DamageType != "force" || len(plain.Attack.DamageDice) != 0 {
		t.Fatalf("plain Force: %+v", plain.Attack)
	}

	// A Shield withholds Martial Arts but not Empowered Strikes, and an equipped
	// weapon blocks it until its Monk eligibility is known.
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,shield}','true') WHERE id=$1`, f.actor)
	f.refused(strike(srd521.UnarmedMartialArts), "no armor and no Shield")
	if p := f.previewIntent(strike(srd521.UnarmedForce)); !p.Available {
		t.Fatalf("Force with a Shield: %+v", p)
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,shield}','false') WHERE id=$1`, f.actor)
	f.refused(strike("damage-fire"), "Choose Unarmed Strike")
}

func TestIntegrationMonkBelowLevelSixHasNoForceAndPlainCharactersHaveNoMartialArts(t *testing.T) {
	young := newMonkTable(t, 5, 6500)
	young.openFoe()
	young.act(combat.EncounterStart, "", young.target, 18, 1)
	young.refused(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedForce}, "Empowered Strikes needs Monk level 6")
	if p := young.previewIntent(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedMartialArts}); !p.Available {
		t.Fatalf("level 5 Martial Arts: %+v", p)
	}

	// The spatial campaign's Fighter is no Monk: it gets neither entry.
	fighter := &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
	fighter.openFoe()
	fighter.act(combat.EncounterStart, fighter.weapon.String(), fighter.target, 18, 2)
	fighter.refused(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedMartialArts}, "Martial Arts needs a Monk")
	fighter.refused(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedForce}, "Empowered Strikes needs Monk level 6")
}

func TestIntegrationMonkSelfRestoration(t *testing.T) {
	ctx := context.Background()
	f := newMonkTable(t, 10, 85000)
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	apply := func(i srd521.ConditionInstance) {
		f.trusted(func(tx pgx.Tx, encounter *combat.Encounter) error {
			_, err := engine.ApplyConditionInstance(ctx, tx, f.campaign, f.actor, encounter, i, f.faces)
			return err
		})
	}
	apply(srd521.ConditionInstance{ID: "venom", Condition: srd521.ConditionPoisoned, Source: unarmedTestSource})
	apply(srd521.ConditionInstance{ID: "charm", Condition: srd521.ConditionCharmed, Source: unarmedTestSource, Creator: f.target.String()})
	end := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: combat.EncounterEndTurn, EntryID: entry}
	}

	// It cannot remove a condition the Monk lacks, or one that isn't listed.
	f.refused(end("frightened"), "Self-Restoration needs")
	f.refused(end("stunned"), "Self-Restoration needs")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(end("poisoned"))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "remove the poisoned condition") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{1}, actionStages[1:]...)
	request, result := f.races(request, 1)
	removed := receiptAs[srd521.ConditionEndReceipt](t, result)
	if len(removed.Ended) != 1 || removed.Ended[0].Condition != srd521.ConditionPoisoned || !removed.After.Has(srd521.ConditionCharmed) || removed.After.Has(srd521.ConditionPoisoned) {
		t.Fatalf("receipt: %+v", removed)
	}
	f.replays(request, result)
	player := f.encounter().Actors[0]
	if !player.Player || player.Conditions.Has(srd521.ConditionPoisoned) || !player.Conditions.Has(srd521.ConditionCharmed) {
		t.Fatalf("saved conditions: %+v", player.Conditions)
	}

	// Plain End turn removes nothing, and a level 9 Monk has no entry.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if !f.encounter().Actors[0].Conditions.Has(srd521.ConditionCharmed) {
		t.Fatal("a plain end of turn removed Charmed")
	}
	young := newMonkTable(t, 9, 64000)
	young.openFoe()
	young.act(combat.EncounterStart, "", young.target, 18, 1)
	young.trusted(func(tx pgx.Tx, encounter *combat.Encounter) error {
		_, err := engine.ApplyConditionInstance(ctx, tx, young.campaign, young.actor, encounter, srd521.ConditionInstance{ID: "venom", Condition: srd521.ConditionPoisoned, Source: unarmedTestSource}, young.faces)
		return err
	})
	young.refused(end("poisoned"), "Self-Restoration needs")
}
