//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// #862: Blessed Warrior saves two Charisma Cleric cantrips through preview and
// confirmation, casts them, and replaces one with each Paladin level.
func TestIntegrationPaladinBlessedWarriorCantrips(t *testing.T) {
	intent := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.ChoosePaladinStyle, EntryID: "paladin-style/" + entry}
	}
	f := newResourceTable(t, "paladin", 2, 16)
	f.refused(intent("blessed-cantrips/guidance/sacred-flame"), "No open")
	f.roll(f.request(f.previewIntent(intent("blessed-warrior")), uuid.Nil))
	f.refused(intent("blessed-cantrips/guidance/fire-bolt"), "exactly two")
	f.refused(intent("blessed-cantrips/guidance/sacred-flame/mending"), "exactly two")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(intent("blessed-cantrips/guidance/sacred-flame"))
	if !p.Available || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, choiceStages...)
	request, result := f.races(request)
	f.replays(request, result)
	if got := f.savedBuild().Features; !slices.Equal(got.BlessedCantrips, []string{"guidance", "sacred-flame"}) || got.BlessedCantripReplacedAt != 2 || got.PaladinStyle != "blessed-warrior" {
		t.Fatalf("saved %+v", got)
	}
	f.refused(intent("swap-cantrip/guidance/mending"), "once for each Paladin level")

	f.entitlePaladinCasting()
	sheet := f.sheet()
	if sheet.Spellcasting == nil || sheet.Spellcasting.Ability != "charisma" || len(sheet.Spellcasting.Spells) != 3 { // two cantrips and Paladin's Smite's Divine Smite
		t.Fatalf("sheet %+v", sheet.Spellcasting)
	}
	cast := f.previewIntent(game.ActionIntent{Kind: srd521.SpellCast, EntryID: "guidance:stealth"})
	if !cast.Available || len(cast.Costs) != 1 {
		t.Fatalf("Guidance %+v", cast)
	}

	// The next Paladin level replaces one cantrip, once.
	f.exec(`UPDATE player_characters SET level=3,hp=28,max_hp=28,experience=900,stats=jsonb_set(stats,'{srd521,hit_dice}','3') WHERE id=$1`, f.actor)
	swap := f.request(f.previewIntent(intent("swap-cantrip/guidance/mending")), uuid.Nil)
	f.rollsBack(swap, nil, choiceStages...)
	swap, swapped := f.races(swap)
	f.replays(swap, swapped)
	if got := f.savedBuild().Features; !slices.Equal(got.BlessedCantrips, []string{"mending", "sacred-flame"}) || got.BlessedCantripReplacedAt != 3 {
		t.Fatalf("saved %+v", got)
	}
	if !strings.Contains(swapped.Narrative, "Mending") {
		t.Fatalf("receipt %q", swapped.Narrative)
	}
	f.refused(intent("swap-cantrip/mending/resistance"), "once for each Paladin level")
}
