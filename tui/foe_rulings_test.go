package tui

import (
	"context"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

type foeTUIFixture struct {
	rulingMock
	npc        uuid.UUID
	statBlocks []string
	disclosed  []game.BanditDisclosureDeclaration
	saved      []game.BanditAdmissionDeclaration
}

func (f *foeTUIFixture) PreviewBanditDisclosure(_ context.Context, _, _, actor uuid.UUID, name string) (*game.BanditDisclosureChoice, error) {
	return &game.BanditDisclosureChoice{ActorID: actor, LocationID: f.from, Name: name, Revision: "reviewed-name"}, nil
}
func (f *foeTUIFixture) ConfirmBanditDisclosure(_ context.Context, _, _ uuid.UUID, d game.BanditDisclosureDeclaration) error {
	f.disclosed = append(f.disclosed, d)
	return nil
}
func (f *foeTUIFixture) ListBanditAdmissions(_ context.Context, _, _, actor uuid.UUID, statBlock string) (*game.BanditAdmissionScene, error) {
	f.statBlocks = append(f.statBlocks, statBlock)
	return &game.BanditAdmissionScene{ActorID: actor, LocationID: f.from, Level: 5,
		Candidates: []game.BanditAdmissionChoice{{ID: f.npc, Name: "Old Bones", Revision: "reviewed-creature", NeedsFreshAttestation: true}},
		StatBlocks: []game.RuledStatBlock{{Slug: "skeleton", Name: "Skeleton", CR: "1/4", XP: 50}}}, nil
}
func (f *foeTUIFixture) SetBanditAdmission(_ context.Context, _, _ uuid.UUID, d game.BanditAdmissionDeclaration) error {
	f.saved = append(f.saved, d)
	return nil
}

func TestTUIOwnerRulesAFoe(t *testing.T) {
	f := &foeTUIFixture{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}, npc: uuid.New()}
	u := newExplorationTUI(t, &f.explorationMock)
	u.a.engine = f
	u.a.campaign.CreatedBy = db.ToPgUUID(f.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(uuid.New())
	u.send("/gm foes")
	if len(f.statBlocks) != 0 {
		t.Fatal("nonowner listed creatures")
	}
	u.a.enableRulings(f.owner)

	u.send("/gm foe-name Old Bones")
	if len(f.disclosed) != 0 {
		t.Fatal("disclosed without confirmation")
	}
	u.send("/confirm-gm")
	if len(f.disclosed) != 1 || f.disclosed[0].Name != "Old Bones" || f.disclosed[0].ActorID != f.actor {
		t.Fatalf("disclosure: %+v", f.disclosed)
	}

	u.send("/gm foe 1 skeleton 30 half dim visible-clear fresh-uninjured")
	u.send("/confirm-gm")
	if len(f.saved) != 0 {
		t.Fatal("admitted without a listing")
	}
	u.send("/gm foes goblin")
	if len(f.statBlocks) != 0 {
		t.Fatal("listed creatures for a stat block that doesn't exist")
	}
	u.send("/gm foes skeleton")
	// The listed creature has no Hit Points yet, so the attestation is required.
	u.send("/gm foe 1 skeleton 30 half dim visible-clear")
	u.send("/gm foe 1 skeleton 90 half dim visible-clear fresh-uninjured")
	u.send("/confirm-gm")
	if len(f.saved) != 0 {
		t.Fatalf("invalid admission saved: %+v", f.saved)
	}
	u.send("/gm foe 1 skeleton 30 half dim visible-clear fresh-uninjured")
	u.send("/confirm-gm")
	if len(f.statBlocks) != 1 || f.statBlocks[0] != "skeleton" || len(f.saved) != 1 {
		t.Fatalf("saved: %v %+v", f.statBlocks, f.saved)
	}
	d := f.saved[0]
	if !d.Valid() || !*d.Admit || d.Ally || d.StatBlock != "skeleton" || d.NPCID != f.npc || *d.Distance != 30 || d.Cover != "half" || d.Light != "dim" || d.FreshUninjured == nil {
		t.Fatalf("admission: %+v", d)
	}

	u.send("/gm foes skeleton")
	u.send("/gm ally 1 skeleton 5 none dim visible-clear fresh-uninjured")
	u.send("/confirm-gm")
	if len(f.saved) != 2 || !f.saved[1].Valid() || !f.saved[1].Ally || *f.saved[1].Distance != 5 {
		t.Fatalf("ally: %+v", f.saved)
	}
}
