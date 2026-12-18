//go:build integration

package handlers_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Each prior row is assembled independently of the resolver. Savant additions
// are separate from the two spells learned for gaining a Wizard level.
func wizardRowBook(level int) *srd521.WizardSpellbook {
	b := &srd521.WizardSpellbook{
		Cantrips: []string{"acid-splash", "fire-bolt", "light"},
		Book:     []string{"mage-armor", "feather-fall", "detect-magic", "sleep", "alarm", "shield"},
		Prepared: []string{"mage-armor", "feather-fall", "detect-magic", "sleep"},
	}
	if level >= 2 {
		b.Book = append(b.Book, "identify", "grease")
		b.Prepared = append(b.Prepared, "grease")
	}
	if level >= 3 {
		b.Savant = []string{"magic-missile", "burning-hands"}
		b.Book = append(b.Book, "invisibility", "misty-step", "magic-missile", "burning-hands")
		b.Prepared = append(b.Prepared, "magic-missile")
	}
	if level >= 4 {
		b.Cantrips = append(b.Cantrips, "ray-of-frost")
		b.Book = append(b.Book, "web", "mirror-image")
		b.Prepared = append(b.Prepared, "web")
	}
	if level >= 5 {
		b.Book = append(b.Book, "fly", "haste", "fireball")
		b.Savant = append(b.Savant, "fireball")
		b.Prepared = append(b.Prepared, "fly", "fireball")
	}
	return b
}

var wizardRowEntries = [...]string{
	2: "+learn-wizard-spell/identify+learn-wizard-spell/grease+prepare-wizard-spell/grease+scholar/arcana",
	3: "+learn-wizard-spell/invisibility+learn-wizard-spell/misty-step+prepare-wizard-spell/magic-missile+subclass/evoker+learn-savant/magic-missile+learn-savant/burning-hands",
	4: "+learn-wizard-spell/web+learn-wizard-spell/mirror-image+prepare-wizard-spell/web+learn-wizard-cantrip/ray-of-frost",
	5: "+learn-wizard-spell/fly+learn-wizard-spell/haste+prepare-wizard-spell/fly+prepare-wizard-spell/fireball+learn-savant/fireball",
}

func wizardAdvancementTable(t *testing.T, level int) *featureTable {
	t.Helper()
	f := newResourceTable(t, "wizard", level, 10)
	f.entitleCasting(nil, nil)
	fields := map[string]any{"spellbook": wizardRowBook(level), "slots_spent": []int{1}}
	if level >= 3 {
		fields["subclass"] = srd521.Evoker
	}
	f.spend(fields)
	if level >= 2 {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,expertise}','["arcana"]') WHERE id=$1`, f.actor)
	}
	f.exec(`UPDATE player_characters SET hp=1,experience=$2,stats=jsonb_set(stats,'{srd521,features,spellbook,other_metadata}','"kept"') WHERE id=$1`, f.actor, classLevelXP[level+1])
	return f
}

func confirmWizardRow(t *testing.T, f *featureTable, entry string, faces ...int) *srd521.AdvancementReceipt {
	t.Helper()
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry})
	terminal, err := f.featureEngine().PreviewAdvancement(t.Context(), f.campaign, entry)
	f.must(err)
	if !p.Available || !terminal.Available || !slices.Equal(p.Options, terminal.Options) || p.ExpectedRevision != terminal.ExpectedRevision || campaignSnapshot(t, f.campaign) != before || f.faces.calls != 0 {
		t.Fatalf("preview %q / %q", p.Reason, terminal.Reason)
	}
	req := f.request(p, uuid.Nil)
	f.rollsBack(req, faces, actionStages...)
	req, result := f.races(req, faces...)
	f.replays(req, result)
	r := receiptAs[srd521.AdvancementReceipt](t, result)
	if r.Class != "wizard" || r.WizardChoices == "" || !strings.Contains(p.Options[0], r.WizardChoices) || !slices.Equal(p.SourceIDs, r.SourceIDs) || f.previewIntent(req.Intent).Available || f.hp() != 1 {
		t.Fatalf("Wizard receipt %+v", r)
	}
	return &r
}

func TestIntegrationWizardProgression(t *testing.T) {
	for level := 2; level <= 5; level++ {
		for _, tc := range []struct {
			choice string
			faces  []int
			gain   int
		}{{"fixed", nil, 6}, {"roll", []int{3}, 5}} {
			t.Run(fmt.Sprintf("%d-%s", level, tc.choice), func(t *testing.T) {
				f := wizardAdvancementTable(t, level-1)
				r := confirmWizardRow(t, f, tc.choice+wizardRowEntries[level], tc.faces...)
				sheet := f.sheet()
				book := sheet.Spellbook
				want := wizardRowBook(level)
				if r.ClassLevel != level || r.HPGain != tc.gain || sheet.MaxHP.Value != 8+(level-2)*6+tc.gain || sheet.Proficiency.Value != srd521.ProficiencyBonus(level) || srd521.CastSlotsLeft(sheet, 1) != srd521.FullCasterSlots(level)[0]-1 ||
					!slices.Equal(book.Cantrips, want.Cantrips) || !slices.Equal(book.Book, want.Book) || !slices.Equal(book.Prepared, want.Prepared) || !slices.Equal(book.Savant, want.Savant) || !slices.Equal(f.savedBuild().Expertise, []string{"arcana"}) {
					t.Fatalf("level %d book %+v receipt %+v", level, book, r)
				}
				if f.number(`SELECT count(*) FROM player_characters WHERE id=$1 AND stats#>>'{srd521,features,spellbook,other_metadata}'='kept'`, f.actor) != 1 {
					t.Fatal("lost spellbook metadata")
				}
			})
		}
	}
}

func TestIntegrationWizardProgressionRejectsStaleBook(t *testing.T) {
	f := wizardAdvancementTable(t, 1)
	req := f.request(f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "roll" + wizardRowEntries[2]}), uuid.Nil)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,spellbook,book,4}','"identify"') WHERE id=$1`, f.actor)
	before := campaignSnapshot(t, f.campaign)
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, req); !errors.Is(err, engine.ErrActionRefresh) || f.faces.calls != 0 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("stale book %v", err)
	}
}

func TestIntegrationWizardFeatAlternatives(t *testing.T) {
	for _, entry := range []string{"level-4/ability-score-improvement/intelligence+2", "level-4/grappler/strength+1"} {
		c := newClassTable(t, "feat_selection.json", 4, 26, 2700, func(b map[string]any) {
			b["class"] = "wizard"
			f := b["feat_selection"].(map[string]any)
			delete(f, "background")
			delete(f, "species")
		})
		if c.prepare(featIntent("level-4/archery")).Available {
			t.Fatal("Wizard offered Fighting Style without a grant")
		}
		request := c.request(featIntent(entry), uuid.Nil)
		c.rollsBack(request, nil, actionStages...)
		receipt := choiceReceipt(t, c.confirm(request))
		if receipt.Feat == nil || receipt.Feat.Grant != "level-4" || c.sheet().FeatGrants[0].Feat != receipt.Feat.Feat {
			t.Fatalf("feat %s did not persist", entry)
		}
	}
}
