//go:build integration

package handlers_test

import (
	"fmt"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// A character whose starting equipment came from Edda casts through the focus it carries. With
// that gone, a Component Pouch supplies the same Material components, as long as it isn't
// packed away.
func TestIntegrationCastingFocusAndComponentPouch(t *testing.T) {
	for _, tc := range []struct {
		class, spell, focus string
		reason              string
	}{
		{"bard", "longstrider", "Lute|Bagpipes|Drum|Dulcimer|Flute|Horn|Lyre|Pan Flute|Shawm|Viol", "carry a Musical Instrument or a Component Pouch first."},
		{"cleric", "sanctuary", "Holy Symbol", "carry a Holy Symbol or a Component Pouch first."},
		{"druid", "longstrider", "Druidic Focus", "hold your Druidic Focus or carry a Component Pouch first."},
		{"paladin", "shield-of-faith", "Holy Symbol", "carry a Holy Symbol or a Component Pouch first."},
		{"ranger", "longstrider", "Druidic Focus", "carry a Druidic Focus or a Component Pouch first."},
		{"sorcerer", "mage-armor", "Arcane Focus", "carry an Arcane Focus or a Component Pouch first."},
		{"wizard", "mage-armor", "Arcane Focus|Spellbook", "hold your Arcane Focus or your spellbook, or carry a Component Pouch first."},
	} {
		t.Run(tc.class, func(t *testing.T) {
			p := newPlaythrough(t, tc.class)
			if tc.class == "wizard" {
				p.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,features,spellbook,book}',to_jsonb(ARRAY[$2::text])),'{srd521,features,spellbook,prepared}',to_jsonb(ARRAY[$2::text])) WHERE id=$1`, p.actor, tc.spell)
			} else {
				p.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,spells}',to_jsonb(ARRAY[$2::text])) WHERE id=$1`, p.actor, tc.spell)
			}
			cast := game.ActionIntent{Kind: srd521.SpellCast, EntryID: tc.spell, SlotLevel: 1}
			offers := func(want string) *game.ActionPreview {
				t.Helper()
				preview := p.prepare(cast)
				if said := preview.Reason + strings.Join(preview.Options, " "); preview.Available == (preview.Reason != "") || !strings.Contains(said, want) {
					t.Fatalf("want %q in %q (available %t)", want, said, preview.Available)
				}
				return preview
			}
			held := tc.class == "druid" || tc.class == "wizard"
			p.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, p.actor)
			if held {
				offers(tc.reason)
				p.exec(`UPDATE items SET equipped=true WHERE player_character_id=$1 AND name~$2 AND name!~'Spellbook'`, p.actor, tc.focus)
				offers("you hold is your Spellcasting Focus and replaces the unpriced Material component.")
			} else {
				offers("is your Spellcasting Focus and replaces the unpriced Material component.")
			}
			// Sold, the focus is gone, and the hands are full in the last step.
			p.exec(`DELETE FROM items WHERE player_character_id=$1 AND name~$2`, p.actor, tc.focus)
			offers(tc.reason)
			pouch := p.item("Component Pouch", "misc", bought(itemVariant("component-pouch", "standard")), false)
			bag := p.item("Sack", "misc", fmt.Sprintf(`{"srd521_item":%q,"srd521_backpack_contents":[%q]}`, itemVariant("sack", "standard"), pouch), false)
			offers(tc.reason)
			p.exec(`UPDATE items SET properties=properties-'srd521_backpack_contents' WHERE id=$1`, bag)
			preview := offers("Your Component Pouch holds the unpriced Material component.")
			if preview.SourceIDs[len(preview.SourceIDs)-1] == "" || !strings.Contains(strings.Join(preview.SourceIDs, " "), "component-pouch") {
				t.Fatalf("sources: %q", preview.SourceIDs)
			}
			blades := []uuid.UUID{p.item("Dagger", "weapon", `{"srd521_id":"dagger"}`, true), p.item("Dagger", "weapon", `{"srd521_id":"dagger"}`, true)}
			offers("This spell needs a free hand for its Somatic component.")
			p.exec(`DELETE FROM items WHERE id=ANY($1)`, blades)

			before := p.sheet()
			p.confirm(p.request(cast, p.actor))
			if saved := (&featureTable{spatialFixture: &spatialFixture{t: t, campaign: p.campaign, actor: p.actor}}).savedBuild(); saved.Casting.Focus == held {
				t.Fatalf("the cast saved the focus: %+v", saved.Casting)
			}
			if after := p.sheet(); srd521.CastSlotsLeft(after, 1) != srd521.CastSlotsLeft(before, 1)-1 {
				t.Fatal("the cast spent nothing")
			}
		})
	}
}
