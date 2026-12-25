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

// staff gives the character a staff in hand that it is attuned to.
func (f *featureTable) staff(id string, charges int) uuid.UUID {
	f.t.Helper()
	staff := f.magic(srd521.ItemLabel(id), "weapon", "rare", fmt.Sprintf(`{"srd521_id":%q,"srd521_attuned":true,"srd521_charges":%d}`, id, charges))
	f.exec(`UPDATE items SET equipped=true WHERE id=$1`, staff)
	return staff
}

// #2357 I25: the Staff of Fire casts with its user's own save DC, gives its
// Resistance while it is held, and strikes as a Quarterstaff.
func TestIntegrationStaffOfFire(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, true, map[string]int{"Bones": 20, "Rattle": 25})
	bones, rattle := s.names["Bones"], s.names["Rattle"]
	s.fight(bones)
	loose := s.magic("Staff of Fire", "weapon", "very_rare", boughtMagic(srd521.StaffOfFireID, "standard", ""))
	s.refused(chargeIntent("fireball", loose, 0), "attuned")
	s.exec(`DELETE FROM items WHERE id=$1`, loose)
	staff := s.staff(srd521.StaffOfFireID, 10)
	fire := func() bool {
		return slices.ContainsFunc(s.sheet().Resistances, func(r srd521.ResistanceSource) bool { return r.DamageType == "fire" && r.Name == "Staff of Fire" })
	}
	if !fire() {
		t.Errorf("held: %+v", s.sheet().Resistances)
	}
	slots, dc := s.resources(), srd521.SpellSaveDC(s.sheet())
	intent := chargeIntent("fireball", staff, 0)
	s.must(s.answer(s.form(game.SceneFormSubject(s.previewIntent(intent).Intent)), game.SceneAnswers{"inside": {"Bones", "Rattle"}}))
	p := s.previewIntent(intent)
	if options := strings.Join(p.Options, " "); !p.Available || !strings.Contains(options, "at level 3. It takes 3 charges of the 10 left") || strings.Contains(options, "component; save DC") {
		t.Fatalf("preview: %+v", p)
	}
	// 8d6 of 1 each and an Evoker's +3. A skeleton has +3: one misses the
	// Wizard's own DC by one, and one meets it.
	s.roll(s.request(p, s.actor), 1, 1, 1, 1, 1, 1, 1, 1, dc-3-1, dc-3)
	hp := func(id uuid.UUID) int { return s.number(`SELECT hp FROM npcs WHERE id=$1`, id) }
	if hp(bones) != 13-11 || hp(rattle) != 13-5 || s.charges(staff) != 7 || s.resources() != slots {
		t.Fatalf("DC %d: Bones %d, Rattle %d, %d charges", dc, hp(bones), hp(rattle), s.charges(staff))
	}
	s.refused(chargeIntent("fireball", staff, 4), "at that level")
	s.exec(`UPDATE items SET equipped=false WHERE id=$1`, staff)
	if fire() {
		t.Error("the staff resists from the pack")
	}
}

// #2357 I25: a Druid's Staff of the Woodlands strikes with +2, and a 1 after its
// last charge leaves an ordinary Quarterstaff in the hand.
func TestIntegrationStaffOfTheWoodlands(t *testing.T) {
	f := newDruidChoiceTable(t, 11, map[string]any{}, "guidance")
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	f.openFoe()
	staff := f.staff(srd521.StaffOfWoodlandsID, 2)
	attack := f.previewIntent(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: staff.String()})
	if !attack.Available || attack.Modifier == nil || !slices.ContainsFunc(attack.Modifier.Derivation, func(term srd521.Term) bool { return term.Label == "Magic item" && term.Value == 2 }) {
		t.Fatalf("attack: %s %+v", attack.Reason, attack.Modifier)
	}
	request := f.request(f.previewIntent(chargeIntent("barkskin", staff, 0)), f.actor)
	f.rollsBack(request, []int{1}, append(slices.Clone(itemStages), [2]string{"player_characters", "UPDATE"})...)
	request, result := f.races(request, 1)
	f.replays(request, result)
	if !strings.Contains(result.Narrative, "loses its magic and is an ordinary Quarterstaff") || f.number(`SELECT count(*) FROM items WHERE id=$1 AND name='Quarterstaff' AND rarity='common' AND equipped AND properties='{"srd521_id":"quarterstaff"}'`, staff) != 1 {
		t.Fatalf("after the last charge: %s", result.Narrative)
	}
	plain := f.previewIntent(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: staff.String()})
	if !plain.Available || plain.Modifier.Value != attack.Modifier.Value-2 {
		t.Errorf("the plain staff attacks at %+v, the magic one at %+v", plain.Modifier, attack.Modifier)
	}
	f.refused(chargeIntent("barkskin", staff, 0), "casts no spell from that item")
}

// #2357 I25: the Staff of Healing heals with its user's own modifier, one level
// for each charge up to four.
func TestIntegrationStaffOfHealing(t *testing.T) {
	f := newClericTable(t, 5, map[string]any{}, "guidance")
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	f.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, f.actor)
	staff := f.staff(srd521.StaffOfHealingID, 6)
	modifier := f.sheet().Spellcasting.Modifier.Value
	f.roll(f.request(f.previewIntent(chargeIntent("cure-wounds", staff, 3)), f.actor), 1, 1, 1, 1, 1, 1)
	if f.hp() != 1+6+modifier || f.charges(staff) != 3 {
		t.Fatalf("%d HP with %+d, %d charges", f.hp(), modifier, f.charges(staff))
	}
	f.refused(chargeIntent("cure-wounds", staff, 5), "at that level")
	f.refused(chargeIntent("cure-wounds", staff, 4), "has 3 charges left, and this takes 4")
}

// #2357 I24, I25: only the printed classes attune to a staff, and the storyteller
// hears who can't.
func TestIntegrationStaffsNeedTheirClasses(t *testing.T) {
	for class, want := range map[string]string{"fighter": "", "cleric": "charming healing insects", "druid": "charming fire frost healing insects woodlands", "wizard": "charming fire frost insects"} {
		f := newResourceTable(t, class, 5, 10)
		var got []string
		for _, s := range []struct{ name, id string }{{"charming", srd521.StaffOfCharmingID}, {"fire", srd521.StaffOfFireID}, {"frost", srd521.StaffOfFrostID}, {"healing", srd521.StaffOfHealingID}, {"insects", srd521.StaffOfInsectsID}, {"woodlands", srd521.StaffOfWoodlandsID}} {
			staff := f.magic(srd521.ItemLabel(s.id), "weapon", "rare", fmt.Sprintf(`{"srd521_id":%q}`, s.id))
			if p := f.previewIntent(game.ActionIntent{Kind: srd521.ItemAttune, EntryID: staff.String()}); p.Available {
				got = append(got, s.name)
			} else if !strings.Contains(p.Reason, "Only a ") {
				t.Errorf("a %s and the %s: %s", class, s.name, p.Reason)
			}
		}
		if strings.Join(got, " ") != want {
			t.Errorf("a %s attunes to %q", class, strings.Join(got, " "))
		}
	}
}

// #2357 I24: a held Wand of the War Mage adds its bonus to a spell attack and
// passes Half Cover, and no more than Half Cover.
func TestIntegrationWandOfTheWarMage(t *testing.T) {
	f := newWizardCastTable(t)
	wand := f.magic("+2 Wand of the War Mage", "misc", "rare", boughtMagic(srd521.WandOfTheWarMageID, "plus-2", ""))
	f.exec(`UPDATE items SET equipped=true,properties=properties||'{"srd521_attuned":true}' WHERE id=$1`, wand)
	// The foe's Armor Class is 14. The Wizard's own +4 and the wand's +2 meet it
	// with an 8, also behind Half Cover, and Three-Quarters Cover adds 5.
	for _, tc := range []struct {
		cover string
		face  int
		hits  bool
	}{{"none", 8, true}, {"none", 7, false}, {"half", 8, true}, {"half", 7, false}, {"three-quarters", 13, true}, {"three-quarters", 12, false}} {
		f.exec(`UPDATE npcs SET hp=100,properties=jsonb_set(jsonb_set(properties,'{srd521_spell_target,cover}',to_jsonb($2::text)),'{srd521_spell_target,distance_feet}','30') WHERE id=$1`, f.target, tc.cover)
		faces := []int{tc.face}
		if tc.hits {
			faces = append(faces, 1, 1, 1)
		}
		f.roll(f.request(f.previewIntent(castIntent("fire-bolt", 0)), f.target), faces...)
		if hit := f.foeHP() == 97; hit != tc.hits {
			t.Errorf("a %d against %s cover leaves %d HP", tc.face, tc.cover, f.foeHP())
		}
	}
}

// #2357 I25: each staff offers what its charges pay for, and casts it.
func TestIntegrationStaffsOfferTheirSpells(t *testing.T) {
	f := newWizardCastTable(t)
	for id, want := range map[string]struct{ full, one string }{
		srd521.StaffOfCharmingID: {"charm-person command comprehend-languages", "charm-person command comprehend-languages"},
		srd521.StaffOfFrostID:    {"cone-of-cold fog-cloud ice-storm wall-of-ice", "fog-cloud"},
		srd521.StaffOfInsectsID:  {"giant-insect insect-plague", ""},
	} {
		staff := f.staff(id, 10)
		full := strings.Join(f.casts(staff), " ")
		f.exec(`UPDATE items SET properties=jsonb_set(properties,'{srd521_charges}','1') WHERE id=$1`, staff)
		if one := strings.Join(f.casts(staff), " "); full != want.full || one != want.one {
			t.Errorf("the %s offers %q, and %q for its last charge", srd521.ItemLabel(id), full, one)
		}
		if id != srd521.StaffOfCharmingID {
			continue
		}
		r := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(chargeIntent("comprehend-languages", staff, 0)), f.actor), 1))
		if f.charges(staff) != -1 || !strings.Contains(r.Reason, "crumbles to dust and is gone") {
			t.Errorf("the last charge: %d left, %s", f.charges(staff), r.Reason)
		}
	}
}
