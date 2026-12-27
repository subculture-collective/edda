//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// hides puts the character behind cover from the foe and has them take the Hide
// action with a d20 of face.
func (f *featureTable) hides(cover string, sight bool, face int) {
	f.t.Helper()
	f.behind(cover, sight)
	f.act(combat.EncounterHide, "", uuid.Nil, face)
	if f.playerActor().Hidden == nil {
		f.t.Fatal("not hidden")
	}
}

// behind sets the cover and the line of sight between the character and the foe.
func (f *featureTable) behind(cover string, sight bool) {
	f.t.Helper()
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.Space.Cover, e.Space.LineOfSight = cover, &sight
		return nil
	})
}

// #1137: a foe that a hidden Rogue is out of sight of spends its action on a search,
// a Wisdom (Perception) check against the Stealth total, and Hide ends when it finds
// them.
func TestIntegrationFoesSearchForAHiddenCharacter(t *testing.T) {
	f, _ := newRogueTable(t, 5)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.hides("total", false, 15)
	dc := f.playerActor().Hidden.DiscoveryDC
	f.waitsFor("It takes the Search action: a Wisdom (Perception) check against your Stealth total")

	// The Wolf's Perception is +5: one below the DC finds nobody, and it does nothing
	// else.
	end := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil)
	f.rollsBack(end, []int{dc - 5}, actionStages[2:]...)
	end, missed := f.races(end, dc-6)
	f.replays(end, missed)
	if !strings.Contains(missed.Narrative, "It doesn't find") || f.playerActor().Hidden == nil || strings.Contains(missed.Narrative, "Bite") {
		t.Fatalf("one too low: %s", missed.Narrative)
	}
	hp := f.hp()
	found := f.act(combat.EncounterEndTurn, "", uuid.Nil, dc-5)
	if !strings.Contains(found.Narrative, "who is no longer hidden") || f.playerActor().Hidden != nil || f.playerActor().Conditions.Has(srd521.ConditionInvisible) || f.hp() != hp {
		t.Fatalf("the DC itself: %s", found.Narrative)
	}

	// Once nothing hides the Rogue, the Wolf sees them and bites.
	f.hides("total", false, 15)
	f.behind("none", true)
	f.waitsFor("sees")
	if bite := f.act(combat.EncounterEndTurn, "", uuid.Nil, 1); !strings.Contains(bite.Narrative, "who is no longer hidden") || f.playerActor().Hidden != nil {
		t.Fatalf("in the open: %s", bite.Narrative)
	}
}

// waitsFor checks what the preview of the end of the turn says.
func (f *featureTable) waitsFor(want string) {
	f.t.Helper()
	p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn})
	if text := strings.Join(p.Options, " "); !p.Available || !strings.Contains(text, want) {
		f.t.Fatalf("no %q in: %s", want, text)
	}
}

// #1137: a Signal Whistle gives a hidden character away.
func TestIntegrationNoiseEndsHide(t *testing.T) {
	f, _ := newRogueTable(t, 5)
	whistle := f.item("Signal Whistle", `{"srd521_id":"signal-whistle"}`, true)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.behind("total", false)
	f.act(combat.EncounterHide, combat.CunningActionEntry, uuid.Nil, 15)
	if f.playerActor().Hidden == nil {
		t.Fatal("not hidden")
	}
	blown := f.act(srd521.ItemUse, whistle.String(), uuid.Nil)
	if !strings.Contains(blown.Narrative, "The sound gives you away") || f.playerActor().Hidden != nil || f.playerActor().Conditions.Has(srd521.ConditionInvisible) {
		t.Fatalf("the whistle: %s", blown.Narrative)
	}
}
