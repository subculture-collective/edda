package game

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestTheHandTakesDamageUntilItIsGone(t *testing.T) {
	first := StoryMagic{Spell: srd521.ArcaneHandSpell, Hand: &HandRecord{HP: 20, MaxHP: 30}}
	hand := first
	for _, c := range []struct {
		damage int
		kind   string
		takes  int
		breaks bool
		left   string
	}{
		{12, "psychic", 0, false, "20 of 30 Hit Points"},
		{12, "slashing", 12, false, "8 of 30 Hit Points"},
		{12, "force", 8, true, "0 of 30 Hit Points"},
	} {
		if takes, breaks := hand.StrikeHand(c.damage, c.kind); takes != c.takes || breaks != c.breaks {
			t.Errorf("%d %s: takes %d, breaks %v", c.damage, c.kind, takes, breaks)
		}
		if got := strings.Join(hand.handNotes(), ""); got != c.left {
			t.Errorf("%d %s: %q", c.damage, c.kind, got)
		}
	}
	if first.Hand.HP != 20 {
		t.Errorf("the record it was read from has %d", first.Hand.HP)
	}
	if other := (StoryMagic{Spell: srd521.WallOfForceSpell}); other.handLine() != "" || other.handNotes() != nil {
		t.Error("another spell has a hand")
	}
}
