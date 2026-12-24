//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// effect is the target that names a lasting spell for Dispel Magic.
func (s sceneTable) effect(slot int, name string) (*game.ActionPreview, *game.ActionTarget) {
	s.t.Helper()
	p := s.previewIntent(castIntent(srd521.DispelMagicLow, slot))
	i := slices.IndexFunc(p.Targets, func(t game.ActionTarget) bool { return strings.HasPrefix(t.Label, name) })
	if i < 0 {
		return p, nil
	}
	return p, &p.Targets[i]
}

func (s sceneTable) dispels(slot int, name string, face int) string {
	s.t.Helper()
	s.refill()
	p, target := s.effect(slot, name)
	if target == nil || target.UnavailableReason != "" {
		s.t.Fatalf("no %s to dispel among %+v", name, p.Targets)
	}
	return outcomes(receiptAs[srd521.CohortCastReceipt](s.t, s.confirm(s.request(p, target.ID), face)))
}

func (s sceneTable) lasting() []string {
	out := []string{}
	for _, m := range s.storyMagic() {
		out = append(out, m.Spell)
	}
	return out
}

func TestIntegrationDispelMagicEndsLastingSpells(t *testing.T) {
	s := heldTable(t, "wizard", "Wight", []string{srd521.DispelMagicLow, srd521.UnseenServantSpell, srd521.CharmMonsterSpell, srd521.SuggestionSpell, srd521.ImprisonmentSpell}, []string{"Bones", "Rattle"})
	// One hand holds the focus, and the other is free.
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1 AND properties->>'srd521_id'=ANY('{dagger,spellbook}')`, s.actor)
	if _, target := s.effect(3, "Unseen Servant"); target != nil {
		t.Fatalf("nothing works here: %+v", target)
	}
	p := s.previewIntent(castIntent(srd521.UnseenServantSpell, 1))
	s.confirm(s.request(p, p.Targets[0].ID), 3)
	has(t, s.dispels(3, "Unseen Servant", 1), "Unseen Servant: the spell ends")
	if got := s.lasting(); len(got) != 0 {
		t.Fatalf("still working: %v", got)
	}

	// A charm cast with a level 5 slot takes a check, for each creature.
	has(t, s.held(srd521.CharmMonsterSpell, 5, 1, "Bones", "Rattle"), "Bones: fails", "Rattle: fails")
	has(t, s.dispels(3, "Bones", 20), "Charm Monster: Intelligence check total", "Charm Monster: ends on Bones")
	if got := s.holding(); got != "charm-monster Rattle" {
		t.Fatalf("holding %q", got)
	}
	s.mustTell("once charmed Bones with Charm Monster. Bones knows it")
	if got := s.dispels(3, "Rattle", 1); strings.Contains(got, "ends on") || s.holding() != "charm-monster Rattle" {
		t.Fatalf("a failed check: %s, holding %q", got, s.holding())
	}
	if got := s.dispels(5, "Rattle", 1); !strings.Contains(got, "Charm Monster: ends on Rattle") || strings.Contains(got, "check") || s.holding() != "" {
		t.Fatalf("a level 5 slot: %s, holding %q", got, s.holding())
	}

	// The caster stops concentrating on a spell that has nobody left.
	s.refill()
	fetch := game.SceneAnswers{"who": {"Bones"}, "what": {"Fetch the key to the vault"}, "possible": {"yes"}, "does": {"goes"}}
	has(t, s.asked(srd521.SuggestionSpell+":"+srd521.SuggestWords, 2, fetch, 1, "Bones"), "Bones: fails")
	has(t, s.dispels(3, "Bones", 1), "Suggestion: ends on Bones")
	if s.holding() != "" || s.concentrationOf() != nil {
		t.Fatalf("holding %q, concentrating on %+v", s.holding(), s.concentrationOf())
	}

	// Imprisonment takes a level 9 slot and the statuette.
	s.refill()
	s.component(srd521.StatuetteID, srd521.StatuetteMinGP)
	terms := game.SceneAnswers{"who": {"Bones"}, "what": {"The bell of Hallow Hill rings"}, "possible": {"yes"}}
	has(t, s.asked(prison(srd521.PrisonBurial), 9, terms, 1, "Bones"), "entombed beneath the earth")
	s.refill()
	if _, target := s.effect(8, "Imprisonment"); target == nil || !strings.Contains(target.Label, "(the statuette)") || !strings.Contains(target.UnavailableReason, "level 9 slot") {
		t.Fatalf("a level 8 slot: %+v", target)
	}
	s.exec(`UPDATE items SET quantity=0 WHERE properties->>'srd521_id'=$1`, srd521.StatuetteID)
	if _, target := s.effect(9, "Imprisonment"); target != nil {
		t.Fatalf("without the statuette: %+v", target)
	}
	s.exec(`UPDATE items SET quantity=1 WHERE properties->>'srd521_id'=$1`, srd521.StatuetteID)
	has(t, s.dispels(9, "Imprisonment", 1), "Imprisonment: the spell ends")
	if s.holding() != "" {
		t.Fatalf("holding %q", s.holding())
	}
}

func TestIntegrationDispelMagicFreesACreatureInAFight(t *testing.T) {
	s := heldTable(t, "wizard", "Wight", []string{srd521.DispelMagicLow, srd521.CharmMonsterSpell}, []string{"Bones"})
	s.emptyHands()
	has(t, s.held(srd521.CharmMonsterSpell, 4, 1, "Bones"), "Bones: fails")
	s.joins("Bones", "wight")
	s.fight(s.names["Bones"])
	if enc := s.encounter(); len(enc.Afflictions) != 1 || enc.Afflictions[0].Slot != 4 {
		t.Fatalf("in the fight: %+v", enc.Afflictions)
	}
	p := s.previewIntent(castIntent(srd521.DispelMagicLow, 4))
	has(t, outcomes(receiptAs[srd521.CohortCastReceipt](t, s.confirm(s.request(p, s.names["Bones"]), 1))), "Charm Monster: ends on Bones")
	enc := s.encounter()
	if len(enc.Afflictions) != 0 || enc.AtPeace() || enc.FocusFoe().Has(srd521.ConditionCharmed) {
		t.Fatalf("after it: %+v", enc.Afflictions)
	}
	if got := s.previewIntent(game.ActionIntent{Kind: combat.EncounterStandDown}); got.Available {
		t.Fatalf("Bones fights again: %+v", got)
	}
	s.mustTell("once charmed Bones with Charm Monster. Bones knows it")
}
