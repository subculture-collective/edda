//go:build integration

package handlers_test

import (
	"github.com/google/uuid"
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/world"
)

func newNativeWarlock(t *testing.T) *classTable {
	t.Helper()
	ctx := t.Context()
	q := statedb.New(testPool)
	profile := &world.CharacterProfile{Name: "Native Warlock", Concept: "Human Warlock", Background: "Soldier", RulesChoices: &world.RulesChoices{Origin: "Human", Class: "Warlock", Background: "Soldier", Warlock: &srd521.WarlockStartingChoices{ClassSkills: []string{"arcana", "deception"}, Invocation: "armor-of-shadows", Cantrips: []string{"eldritch-blast", "mage-hand"}, Prepared: []string{"expeditious-retreat", "charm-person"}}}}
	build, err := world.ValidateRulesCharacter(profile)
	if err != nil {
		t.Fatal(err)
	}
	campaign, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: "Native Warlock", RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
	if err != nil {
		t.Fatal(err)
	}
	c := &classTable{t: t, campaign: dbutil.FromPgtype(campaign.ID), dice: &lifecycleIntegrationDice{}, queries: q}
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, "DELETE FROM campaigns WHERE id=$1", c.campaign) })
	c.must(testPool.QueryRow(ctx, "INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Yard','room') RETURNING id", c.campaign).Scan(&c.location))
	tx, err := testPool.Begin(ctx)
	c.must(err)
	defer tx.Rollback(ctx)
	pc, err := world.PersistSupportedCharacter(ctx, statedb.New(tx), c.campaign, testUserID, profile, build, &c.location)
	c.must(err)
	c.must(tx.Commit(ctx))
	c.actor = dbutil.FromPgtype(pc.ID)
	// An unrelated saved note must survive confirmation and replay.
	c.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{custom}','{"keep":7}') WHERE id=$1`, c.actor)
	return c
}

func TestIntegrationNativeWarlockLanding1480(t *testing.T) {
	for _, packageID := range []string{"a", "b"} {
		t.Run(packageID, func(t *testing.T) {
			c := newNativeWarlock(t)
			if c.sheet().Spellcasting != nil {
				t.Fatal("pending creation cast before equipment")
			}
			var original int
			c.must(testPool.QueryRow(t.Context(), "SELECT COUNT(*) FROM items WHERE player_character_id=$1", c.actor).Scan(&original))
			if original != 0 {
				t.Fatalf("pending equipment %d", original)
			}
			intent := game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: packageID}
			preview := c.prepare(intent)
			if !preview.Available {
				t.Fatalf("equipment preview %+v", preview)
			}
			receipt := confirmChoiceOnce(t, c, intent, [2]string{"items", "INSERT"})
			sheet := c.sheet()
			if sheet.Spellcasting == nil || sheet.Spellcasting.Ability != "charisma" || sheet.Proficiency.Value != 2 || sheet.MaxHP.Value != 10 || !srd521.HasFeature(sheet, srd521.FeatureArmorOfShadows) {
				t.Fatalf("native sheet %+v", sheet)
			}
			if c.prepare(intent).Available {
				t.Fatal("equipment allowed a second time")
			}
			var daggers, books, oil, held, total int
			c.must(testPool.QueryRow(t.Context(), `SELECT coalesce(sum(quantity) filter(where properties->>'srd521_id'='dagger'),0),coalesce(sum(quantity) filter(where properties->>'srd521_id' IN ('book','book-occult-lore')),0),coalesce(sum(quantity) filter(where properties->>'srd521_id'='oil'),0),count(*) filter(where equipped),count(*) FROM items WHERE player_character_id=$1`, c.actor).Scan(&daggers, &books, &oil, &held, &total))
			if held != 0 || packageID == "a" && (daggers != 2 || books != 2 || oil != 10 || receipt.GoldPieces != 15 || total != 15) || packageID == "b" && (total != 1 || receipt.GoldPieces != 100) {
				t.Fatalf("equipment %+v, counted %d/%d/%d, held %d, total %d", receipt, daggers, books, oil, held, total)
			}
			foe := c.foe(60, "none")
			c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart}, foe), 14, 0)
			spend := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.ExpeditiousRetreatSpell, SlotLevel: 1}
			if p := c.prepare(spend); !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-1", Amount: 1}) {
				t.Fatalf("native paid cast preview %+v", p)
			}
			c.confirm(c.request(spend, c.actor))
			var used int
			c.must(testPool.QueryRow(t.Context(), `SELECT (stats#>>'{srd521,features,pact_slots_spent}')::int FROM player_characters WHERE id=$1`, c.actor).Scan(&used))
			if used != 1 {
				t.Fatalf("Pact slot used %d", used)
			}
			if c.prepare(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "b"}).Available {
				t.Fatal("re-entry allowed")
			}
		})
	}
}

func TestIntegrationNativeWarlockEquipmentRace1480(t *testing.T) {
	c := newNativeWarlock(t)
	intent := game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}
	chosen := c.request(intent, uuid.Nil)
	f := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: c.campaign, actor: c.actor}, faces: &fallFaces{}}
	won, saved := f.races(chosen)
	f.replays(won, saved)
	var coins int
	c.must(testPool.QueryRow(t.Context(), `SELECT COUNT(*) from items WHERE player_character_id=$1 and (properties->>'srd521_gold')::int=15`, c.actor).Scan(&coins))
	if coins != 1 {
		t.Fatalf("race produced %d coin grants", coins)
	}
}
