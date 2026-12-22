//go:build integration

package handlers_test

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// newStyleRanger is a level 5 cohort Ranger (Wisdom 16) with no Fighting Style.
func newStyleRanger(t *testing.T) *featureTable {
	t.Helper()
	f := newResourceTable(t, "ranger", 5, 10)
	f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=44,max_hp=44,experience=6500 WHERE id=$1`, f.actor,
		`{"srd521":{"class":"ranger","abilities":{"strength":10,"dexterity":14,"constitution":14,"intelligence":10,"wisdom":16,"charisma":10},"skills":["survival","stealth","perception"],"armor":"none","hit_dice":5,"casting":{"verbal":true,"somatic":true,"focus":true,"prepared":false,"shield_prepared":false,"slots":0,"spell_cohort":{"profile":"ranger-spell-cohort-isolated-v1","isolated_entitlement":true,"spells":["cure-wounds"],"slots":[4,2,0,0,0,0,0,0,0]}}},"custom":{"keep":7}}`)
	return f
}

// #988, #1004: the Ranger's Fighting Style choice saves two Wisdom Druid
// cantrips and replaces one with each Ranger level, or saves a feat.
func TestIntegrationRangerFightingStyleAndDruidicWarrior(t *testing.T) {
	intent := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.ChooseRangerStyle, EntryID: "ranger-style/" + entry}
	}
	t.Run("druidic warrior", func(t *testing.T) {
		f := newStyleRanger(t)
		f.refused(intent("druidic-warrior/guidance/sacred-flame"), "exactly two")
		f.refused(intent("swap-cantrip/guidance/mending"), "to replace")
		before := campaignSnapshot(t, f.campaign)
		p := f.previewIntent(intent("druidic-warrior/guidance/starry-wisp"))
		if !p.Available || campaignSnapshot(t, f.campaign) != before {
			t.Fatalf("preview %+v", p)
		}
		request := f.request(p, uuid.Nil)
		f.rollsBack(request, nil, choiceStages...)
		request, result := f.races(request)
		f.replays(request, result)
		saved := f.savedBuild().Casting.SpellCohort
		if saved.FightingStyle != "druidic-warrior" || !saved.DruidicWarrior || saved.CantripReplacedAt != 5 || !slices.Equal(saved.Spells, []string{"cure-wounds", "guidance", "starry-wisp"}) {
			t.Fatalf("saved %+v", saved)
		}
		sheet := f.sheet()
		if sheet.Spellcasting.Ability != "wisdom" || len(sheet.Spellcasting.Spells) != 3 {
			t.Fatalf("sheet %+v", sheet.Spellcasting)
		}
		if cast := f.previewIntent(game.ActionIntent{Kind: srd521.SpellCast, EntryID: "guidance:stealth"}); !cast.Available {
			t.Fatalf("Guidance %+v", cast)
		}
		f.refused(intent("defense"), "Choose one Fighting Style")
		f.refused(intent("swap-cantrip/guidance/mending"), "once for each Ranger level")

		f.exec(`UPDATE player_characters SET level=6,hp=52,max_hp=52,experience=14000,stats=jsonb_set(stats,'{srd521,hit_dice}','6') WHERE id=$1`, f.actor)
		swap := f.request(f.previewIntent(intent("swap-cantrip/guidance/mending")), uuid.Nil)
		f.rollsBack(swap, nil, choiceStages...)
		swap, swapped := f.races(swap)
		f.replays(swap, swapped)
		saved = f.savedBuild().Casting.SpellCohort
		if saved.CantripReplacedAt != 6 || !slices.Equal(saved.Spells, []string{"cure-wounds", "mending", "starry-wisp"}) {
			t.Fatalf("saved %+v", saved)
		}
		f.refused(intent("swap-cantrip/mending/resistance"), "once for each Ranger level")
	})
	t.Run("feat", func(t *testing.T) {
		f := newStyleRanger(t)
		f.refused(intent("alert"), "Choose one Fighting Style")
		request := f.request(f.previewIntent(intent("archery")), uuid.Nil)
		f.rollsBack(request, nil, choiceStages...)
		request, result := f.races(request)
		f.replays(request, result)
		if saved := f.savedBuild().Casting.SpellCohort; saved.FightingStyle != "archery" || saved.DruidicWarrior || len(saved.Spells) != 1 {
			t.Fatalf("saved %+v", saved)
		}
		if !srd521.HasFeat(f.sheet(), "archery") {
			t.Fatal("Archery not on the sheet")
		}
		f.refused(intent("druidic-warrior/guidance/mending"), "choice is open")
	})
}
