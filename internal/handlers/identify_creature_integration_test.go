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

// identifies casts Identify on somebody and returns what the caster learns.
func (s sceneTable) identifies(name string) string {
	s.t.Helper()
	s.refill()
	p := s.previewIntent(castIntent(srd521.IdentifySpell, 1))
	if !p.Available {
		s.t.Fatalf("Identify: %+v", p)
	}
	r := receiptAs[srd521.CohortCastReceipt](s.t, s.confirm(s.request(p, s.names[name]), 2))
	if r.Identified == nil || !r.Identified.Creature || len(r.Identified.Properties) != 0 {
		s.t.Fatalf("learned of %s: %+v", name, r.Identified)
	}
	return outcomes(r)
}

// Identify cast on a creature tells the ongoing spells on it and nothing else (#1614).
func TestIntegrationIdentifyCreature(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	for _, spell := range []string{srd521.IdentifySpell, srd521.MageArmorSpell, srd521.CharmPersonSpell, srd521.LongstriderSpell, srd521.NondetectionSpell} {
		s.hold(spell)
	}
	s.meets("Bram", "Ghost")
	s.party("Cade", 20, 20)
	offered := func(name string) bool { t.Helper(); return s.offers(srd521.IdentifySpell, 1, name) }
	s.refused(castIntent(srd521.IdentifySpell, 1), "pearl you own worth 100 GP")
	s.component(srd521.IdentifyPearlID, 100)
	if p := s.shown(castIntent(srd521.IdentifySpell, 1)); !p.Available || p.SceneForm == nil || p.SceneForm.Needed || !offered("me") || offered("Bram") || offered("Cade") {
		t.Fatalf("before anybody is said to be near: %+v", p)
	}
	has(t, s.identifies("me"), "No ongoing spell is affecting this creature")

	// Who isn't willing, or isn't in reach, can't be touched for a minute.
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {"Bram", "Ghost", "Cade"}, "distance_feet": {"5"}, "willing": {"Bram"}, s.block("Bram"): {"commoner"}, s.block("Ghost"): {"ghost"}}))
	if !offered("Bram") || !offered("Cade") || offered("Ghost") {
		t.Fatalf("offered: %+v", s.previewIntent(castIntent(srd521.IdentifySpell, 1)).Targets)
	}
	has(t, s.identifies("Bram"), "No ongoing spell")

	cast := func(entry string, slot int, name string, faces ...int) {
		t.Helper()
		s.refill()
		p := s.previewIntent(castIntent(entry, slot))
		if !p.Available {
			t.Fatalf("%s: %+v", entry, p)
		}
		request := s.request(p, s.names[name])
		if p.MaxTargets > 1 {
			request.TargetID, request.TargetIDs = uuid.Nil, []uuid.UUID{s.names[name]}
		}
		s.roll(request, faces...)
	}
	cast(srd521.MageArmorSpell, 1, "me")
	cast(srd521.LongstriderSpell, 1, "me")
	has(t, s.identifies("me"), "Ongoing spells affecting this creature: Longstrider, Mage Armor.")
	has(t, s.identifies("Cade"), "No ongoing spell")
	cast(srd521.CharmPersonSpell, 1, "Bram", 1)
	has(t, s.identifies("Bram"), "Ongoing spells affecting this creature: Charm Person.")

	// Another caster's Concentration counts, and a spell that ended doesn't.
	now := s.clock()
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,concentration}',$2::jsonb) WHERE id=$1`, s.names["Cade"], s.encode(srd521.Concentration{ID: uuid.NewString(), Spell: srd521.BlessSpell, CastSlotLevel: 1, BlessSlot: 1, RecipientIDs: []string{s.names["me"].String(), s.names["Cade"].String()}, StartedAt: now, ExpiresAt: now + 600}))
	has(t, s.identifies("me"), "Bless, Longstrider, Mage Armor.")
	s.later(3600)
	has(t, s.identifies("me"), "Ongoing spells affecting this creature: Mage Armor.")

	// No Divination spell can target a creature under Nondetection.
	s.component(srd521.RestorationDustID, 25)
	cast(srd521.NondetectionSpell, 3, "Cade")
	if offered("Cade") || !offered("me") {
		t.Fatal("Nondetection doesn't hide Cade")
	}
	if p := s.previewIntent(castIntent(srd521.IdentifySpell, 1)); !slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return strings.HasPrefix(t.Label, "Bram") }) {
		t.Fatalf("targets: %+v", p.Targets)
	}
}
