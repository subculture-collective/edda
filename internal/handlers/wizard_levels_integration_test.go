//go:build integration

package handlers_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// wizardRow is a row of the SRD's Wizard Features table (page 77). book is how
// many spells the level adds to the spellbook, with Evocation Savant's.
type wizardRow struct {
	level, proficiency, cantrips, prepared, book int
	slots                                        []int
	feature                                      string
}

var wizardRows = []wizardRow{
	{6, 3, 4, 10, 2, []int{4, 3, 3}, srd521.FeatureSculptSpells},
	{7, 3, 4, 11, 3, []int{4, 3, 3, 1}, ""},
	{8, 3, 4, 12, 2, []int{4, 3, 3, 2}, "feat"},
	{9, 4, 4, 14, 3, []int{4, 3, 3, 3, 1}, ""},
	{10, 4, 5, 15, 2, []int{4, 3, 3, 3, 2}, srd521.FeatureEmpoweredEvocation},
	{11, 4, 5, 16, 3, []int{4, 3, 3, 3, 2, 1}, ""},
	{12, 4, 5, 16, 2, []int{4, 3, 3, 3, 2, 1}, "feat"},
	{13, 5, 5, 17, 3, []int{4, 3, 3, 3, 2, 1, 1}, ""},
	{14, 5, 5, 18, 2, []int{4, 3, 3, 3, 2, 1, 1}, srd521.FeatureOverchannel},
	{15, 5, 5, 19, 3, []int{4, 3, 3, 3, 2, 1, 1, 1}, ""},
	{16, 5, 5, 21, 2, []int{4, 3, 3, 3, 2, 1, 1, 1}, "feat"},
	{17, 6, 5, 22, 3, []int{4, 3, 3, 3, 2, 1, 1, 1, 1}, ""},
	{18, 6, 5, 23, 2, []int{4, 3, 3, 3, 3, 1, 1, 1, 1}, "mastery"},
	{19, 6, 5, 24, 2, []int{4, 3, 3, 3, 3, 2, 1, 1, 1}, "feat"},
	{20, 6, 5, 25, 2, []int{4, 3, 3, 3, 3, 2, 2, 1, 1}, "signature"},
}

// #1804-#1818: a created Wizard takes each level from 6 to 20 through the
// shared confirmation. Every level needs its XP and all its choices, saves the
// table's row once, and rolls back whole.
func TestIntegrationWizardReachesEachLevel(t *testing.T) {
	table, _, _ := newSpeciesTable(t, "wizard", "gnome", "rock-gnome")
	p := &playthrough{classTable: table}
	p.confirm(p.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, uuid.Nil))
	p.toLevel(5, "wizard", 6)
	f := p.fighting()
	for _, row := range wizardRows {
		if !t.Run(fmt.Sprint(row.level), func(t *testing.T) {
			p.t, f.t = t, t
			method, faces, die := "fixed", []int(nil), 4
			if row.level%2 == 0 {
				method, faces, die = "roll", []int{2}, 2
			}
			experience := func(xp int) {
				p.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, p.actor, xp)
			}
			experience(classLevelXP[row.level])
			sheet := p.sheet()
			intent := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: p.levelEntry(method, sheet, row.level)}
			unavailable := func(what, entry string) {
				t.Helper()
				state := campaignSnapshot(t, p.campaign)
				if preview := f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry}); preview.Available || campaignSnapshot(t, p.campaign) != state {
					t.Fatalf("%s: %+v", what, preview)
				}
			}
			experience(classLevelXP[row.level] - 1)
			unavailable("advanced without the XP", intent.EntryID)
			experience(classLevelXP[row.level])
			unavailable("advanced without choices", method)
			choices := strings.Split(intent.EntryID, "+")
			unavailable("advanced with a choice missing", strings.Join(choices[:len(choices)-1], "+"))
			unavailable("learned a spell twice", intent.EntryID+"+"+choices[1])

			before := campaignSnapshot(t, p.campaign)
			preview := f.previewIntent(intent)
			if !preview.Available || !strings.Contains(strings.Join(preview.Options, " "), fmt.Sprintf("Wizard level %d requires %d XP", row.level, classLevelXP[row.level])) || !slices.Contains(preview.SourceIDs, fmt.Sprintf("srd-5.2.1:character/level/wizard/%d", row.level)) || campaignSnapshot(t, p.campaign) != before {
				t.Fatalf("preview: %+v", preview)
			}
			request := f.request(preview, uuid.Nil)
			f.rollsBack(request, faces, actionStages...)
			request, result := f.races(request, faces...)
			f.replays(request, result)

			after := p.sheet()
			receipt := receiptAs[srd521.AdvancementReceipt](t, result)
			gain := die + sheet.Abilities["constitution"].Modifier.Value
			if receipt.Class != "wizard" || receipt.LevelAfter != row.level || receipt.HPGain != gain || after.MaxHP.Value != sheet.MaxHP.Value+gain {
				t.Fatalf("receipt %+v; maximum HP %d after %d", receipt, after.MaxHP.Value, sheet.MaxHP.Value)
			}
			book := after.Spellbook
			if after.Proficiency.Value != row.proficiency || len(book.Cantrips) != row.cantrips || len(book.Prepared) != row.prepared || book.PreparedMax != row.prepared || len(book.Book) != len(sheet.Spellbook.Book)+row.book {
				t.Fatalf("proficiency %d, spellbook %+v", after.Proficiency.Value, book)
			}
			resources := f.resources(after)
			if got := resources["hit-dice"]; got != fmt.Sprintf("%d/%d", row.level, row.level) {
				t.Fatalf("Hit Dice %s", got)
			}
			for level := 1; level <= 9; level++ {
				want := ""
				if level <= len(row.slots) {
					want = fmt.Sprintf("%d/%d", row.slots[level-1], row.slots[level-1])
				}
				if got := resources[fmt.Sprintf("spell-slot-%d", level)]; got != want {
					t.Fatalf("level %d slots %q, want %q", level, got, want)
				}
			}
			has := func(sheet *srd521.CharacterSheet, id string) bool {
				switch id {
				case "feat":
					id = fmt.Sprintf("level-%d", row.level)
					return slices.ContainsFunc(sheet.FeatGrants, func(g srd521.FeatGrantStatus) bool { return g.Grant == id })
				case "mastery":
					return len(sheet.Spellbook.Mastery) == 2
				case "signature":
					return len(sheet.Spellbook.Signature) == 2
				}
				return slices.ContainsFunc(sheet.Capabilities, func(c srd521.Capability) bool { return c.ID == id && c.Playable })
			}
			if row.feature != "" && (has(sheet, row.feature) || !has(after, row.feature)) {
				t.Fatalf("%s did not come with this level: %+v", row.feature, after.Capabilities)
			}
			unavailable("advanced twice", intent.EntryID)
			grant := fmt.Sprintf("level-%d", row.level)
			// #1782: level 19 offers a boon or any other feat the Wizard qualifies
			// for, and the player's choice is what the sheet gets.
			offers := func(feat string) bool {
				return slices.ContainsFunc(p.sheet().CreationChoices, func(c srd521.CreationChoice) bool { return strings.HasPrefix(c.EntryID, grant+"/"+feat) })
			}
			if boon := offers(srd521.FeatBoonOfSpellRecall); row.feature == "feat" && !offers("ability-score-improvement") || boon != (row.level == 19) {
				t.Fatalf("level %d offers %+v", row.level, p.sheet().CreationChoices)
			}
			p.openChoices()
			if chosen := p.sheet(); row.feature == "feat" && !slices.ContainsFunc(chosen.FeatGrants, func(g srd521.FeatGrantStatus) bool {
				return g.Grant == grant && g.Feat != "" && srd521.HasFeat(chosen, g.Feat)
			}) {
				t.Fatalf("level %d gave no feat: %+v", row.level, chosen.FeatGrants)
			}
		}) {
			return
		}
	}
	p.t = t
	p.exec(`UPDATE player_characters SET experience=400000 WHERE id=$1`, p.actor)
	if p.prepare(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "fixed"}).Available {
		t.Fatal("advanced past level 20")
	}
}
