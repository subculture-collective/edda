//go:build integration

package handlers_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func fighterTacticalMaster(t *testing.T, level int) (*featureTable, uuid.UUID) {
	t.Helper()
	f := newFighterTable(t, level)
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.FighterMasteryChoice, EntryID: "Greatsword>Dagger>Longsword>Sickle"}), uuid.Nil))
	weapon := f.equip("greatsword", "Greatsword")
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, weapon.String(), f.target, 18, 1)
	return f, weapon
}

func TestIntegrationTacticalMasterEffectiveProperties(t *testing.T) {
	for _, property := range []string{"push", "sap", "slow"} {
		t.Run(property, func(t *testing.T) {
			f, weapon := fighterTacticalMaster(t, 9)
			i := game.ActionIntent{Kind: srd521.MartialAttack, EntryID: weapon.String() + "+tactical-" + property}
			before := campaignSnapshot(t, f.campaign)
			p := f.previewIntent(i)
			tui, err := f.featureEngine().PreviewWeaponAttack(t.Context(), f.campaign, weapon, "tactical-"+property)
			f.must(err)
			if !p.Available || !tui.Available || p.ExpectedRevision != tui.ExpectedRevision || !slices.Contains(p.SourceIDs, srd521.TacticalMasterSource) || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("inert preview mismatch: %+v %+v", p, tui)
			}
			base := f.previewIntent(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: weapon.String()})
			if !base.Available || base.ExpectedRevision == p.ExpectedRevision {
				t.Fatal("mode was not bound to preview")
			}
			r := f.request(p, f.target)
			stale := r
			stale.ActionID = uuid.New()
			stale.Intent.EntryID = weapon.String()
			if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) {
				t.Fatalf("changed property: %v", err)
			}
			foreign := r
			foreign.ActionID, foreign.TargetID = uuid.New(), uuid.New()
			if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, foreign); !errors.Is(err, engine.ErrActionRefresh) {
				t.Fatalf("foreign target: %v", err)
			}
			f.rollsBack(r, []int{15, 3, 4}, [2]string{"npcs", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
			r, result := f.races(r, 15, 3, 4)
			f.replays(r, result)
			a := receiptAs[srd521.AttackReceipt](t, result)
			if a.Mastery == nil || a.Mastery.Property != property || a.Mastery.OriginalProperty != "graze" || !a.Mastery.Applied || !slices.Contains(a.Mastery.SourceIDs, srd521.TacticalMasterSource) || a.Damage != 10 {
				t.Fatalf("attack: %+v %+v", a, a.Mastery)
			}
			enc := f.encounter()
			switch property {
			case "push":
				if *enc.Space.DistanceFeet != 15 {
					t.Fatalf("Push distance: %+v", enc.Space)
				}
			case "sap":
				if enc.Sapped == nil || *enc.Sapped != f.target {
					t.Fatal("Sap not persisted")
				}
			case "slow":
				if !strings.Contains(a.Mastery.Effect, "drops by 10 feet") {
					t.Fatal("Slow rule was not consumed")
				}
			}
			if f.number(`SELECT (stats#>>'{srd521_creation,weapon_mastery,0}'='Greatsword')::int FROM player_characters WHERE id=$1`, f.actor) != 1 {
				t.Fatal("permanent replacement")
			}
			if property != "push" {
				ordinary := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, weapon.String(), f.target, 1))
				if ordinary.Mastery == nil || ordinary.Mastery.Property != "graze" || !ordinary.Mastery.Applied || ordinary.Mastery.OriginalProperty != "" {
					t.Fatalf("original not restored on next attack: %+v", ordinary)
				}
			}
		})
	}
}

func TestIntegrationTacticalMasterRejectsAndKeepsDeferredOption(t *testing.T) {
	early, earlyWeapon := fighterTacticalMaster(t, 8)
	early.refused(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: earlyWeapon.String() + "+tactical-sap"}, "level 9")
	f, weapon := fighterTacticalMaster(t, 9)
	other := f.equip("warhammer", "Warhammer")
	f.refused(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: other.String() + "+tactical-sap"}, "mastered weapons")
	for _, suffix := range []string{"tactical-vex", "tactical-push+tactical-slow", "tactical-push+no-mastery", "tactical-push+nick", "tactical-push+cleave-" + uuid.NewString()} {
		if p := f.previewIntent(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: weapon.String() + "+" + suffix}); p.Available {
			t.Fatalf("conflicting mode %s available", suffix)
		}
	}
	f.exec(`UPDATE items SET equipped=(id=$1) WHERE player_character_id=$2 AND item_type='weapon'`, weapon, f.actor)
	f.exec(`UPDATE player_characters SET stats=stats||'{"srd521_heroic_inspiration":true}'::jsonb WHERE id=$1`, f.actor)
	f.act(srd521.MartialAttack, weapon.String()+"+tactical-sap", f.target, 1)
	w := f.encounter().Active().Roll
	if w == nil || !strings.HasSuffix(w.Entry, "+tactical-sap") {
		t.Fatalf("deferred entry: %+v", w)
	}
	req := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterRollChoice, EntryID: srd521.RollHeroic}), uuid.Nil)
	result := f.roll(req, 15, 3, 4)
	f.replays(req, result)
	a := receiptAs[srd521.AttackReceipt](t, result)
	if a.Mastery == nil || a.Mastery.Property != "sap" || a.Mastery.OriginalProperty != "graze" || !a.Mastery.Applied || a.RollChoice == nil || !a.RollChoice.Spent {
		t.Fatalf("deferred substitution: %+v %+v", a, a.Mastery)
	}
}
