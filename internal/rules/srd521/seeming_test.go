package srd521

import (
	"github.com/google/uuid"
	"testing"
)

func TestSeemingSource(t *testing.T) {
	scene, actor, other := uuid.New(), uuid.New(), uuid.New()
	d := DisguiseRuling{Scene: scene, Actual: DisguiseBody{HeightInches: 66, Arrangement: "two-arms-two-legs"}, Apparent: DisguiseBody{HeightInches: 78, Arrangement: "two-arms-two-legs"}, Appearance: "Merchant", Build: "same"}
	r := SeemingRuling{Scene: scene, Recipients: []SeemingRecipient{{Recipient: actor, Disguise: d}, {Recipient: other, Disguise: d}}}
	if !r.Valid() {
		t.Fatal("two distinct recipients")
	}
	r.Recipients[1].Recipient = actor
	if r.Valid() {
		t.Fatal("duplicate")
	}
	r.Recipients[1].Recipient = other
	r.Recipients[1].Disguise.Scene = uuid.New()
	if r.Valid() {
		t.Fatal("foreign scene")
	}
	m := SeemingMark{Cast: uuid.New(), Caster: actor, Recipient: other, Start: 7, DC: 15, Slot: 5, Ruling: d}
	if !m.Live(28806) || m.Live(28807) || m.Live(6) {
		t.Fatal("eight hours")
	}
	m.Slot = 4
	if m.Live(7) {
		t.Fatal("wrong slot")
	}
}
