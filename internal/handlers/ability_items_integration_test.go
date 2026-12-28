//go:build integration

package handlers_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func (f *featureTable) maxHP() int {
	f.t.Helper()
	return f.number(`SELECT max_hp FROM player_characters WHERE id=$1`, f.actor)
}

// #2357 I16: an Amulet of Health raises its wearer's Hit Point maximum for every
// level once they are attuned to it, and takes it back when it comes off.
func TestIntegrationAmuletOfHealth(t *testing.T) {
	f := newThiefTable(t, 5, false)
	own := f.sheet().Abilities["constitution"]
	hp, maximum := f.hp(), f.maxHP()
	more := 5 * (4 - own.Modifier.Value)
	if own.Score >= 18 || more < 5 {
		t.Fatalf("constitution %+v", own)
	}
	id := f.magic("Amulet of Health", "misc", "rare", boughtMagic(srd521.AmuletOfHealthID, "standard", ""))
	f.act(srd521.EquipmentEquip, id.String(), uuid.Nil)
	if f.maxHP() != maximum || f.sheet().Abilities["constitution"].Score != own.Score {
		t.Fatalf("not attuned: maximum %d of %d", f.maxHP(), maximum)
	}
	rises := fmt.Sprintf("maximum rises from %d to %d. Your current Hit Points stay the same.", maximum, maximum+more)
	p := f.previewIntent(game.ActionIntent{Kind: srd521.ItemAttune, EntryID: id.String()})
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), rises) {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, append([][2]string{{"items", "UPDATE"}, {"campaign_time", "UPDATE"}}, actionStages...)...)
	request, result := f.races(request)
	if f.maxHP() != maximum+more || f.hp() != hp || !strings.Contains(result.Narrative, fmt.Sprintf("rises from %d to %d with the Constitution that magic gives.", maximum, maximum+more)) {
		t.Fatalf("maximum %d, hp %d: %s", f.maxHP(), f.hp(), result.Narrative)
	}
	if s := f.sheet(); s.Abilities["constitution"].Score != 19 || s.MaxHP.Value != maximum+more {
		t.Fatalf("sheet: %+v, %+v", s.Abilities["constitution"], s.MaxHP)
	}
	f.replays(request, result)
	// Another action moves nothing again.
	f.act(srd521.LongRest, "", uuid.Nil)
	if f.maxHP() != maximum+more || f.hp() != maximum+more {
		t.Fatalf("after a rest: %d of %d", f.hp(), f.maxHP())
	}
	p = f.previewIntent(game.ActionIntent{Kind: srd521.EquipmentRemove, EntryID: id.String()})
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), fmt.Sprintf("maximum falls from %d to %d.", maximum+more, maximum)) {
		t.Fatalf("taking it off: %+v", p)
	}
	f.roll(f.request(p, uuid.Nil))
	if f.maxHP() != maximum || f.hp() != maximum || f.text(`SELECT (stats ? 'srd521_item_hp')::text FROM player_characters WHERE id=$1`, f.actor) != "false" {
		t.Fatalf("without it: %d of %d", f.hp(), f.maxHP())
	}
	if s := f.sheet(); s.Abilities["constitution"].Score != own.Score || s.MaxHP.Value != maximum {
		t.Fatalf("sheet: %+v, %+v", s.Abilities["constitution"], s.MaxHP)
	}
}

// #2357 I16: a Manual of Bodily Health takes 48 hours within six days, raises
// Constitution for good and is spent.
func TestIntegrationAbilityBook(t *testing.T) {
	f := newThiefTable(t, 5, false)
	own, maximum := f.sheet().Abilities["constitution"], f.maxHP()
	id := f.magic("Manual of Bodily Health", "misc", "very_rare", boughtMagic("manual-of-bodily-health", "standard", ""))
	intent := game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String()}
	started := f.clock()
	for session := range 6 {
		p := f.previewIntent(intent)
		if !p.Available || len(p.Costs) != 1 || p.Costs[0] != (game.ActionCost{ResourceID: "campaign-minute", Amount: 480}) {
			t.Fatalf("session %d: %+v", session, p)
		}
		if session < 5 && !strings.Contains(p.Options[0], fmt.Sprintf("%d of the 48 hours", 8*(session+1))) {
			t.Fatalf("session %d: %v", session, p.Options)
		}
		request := f.request(p, uuid.Nil)
		if session == 5 {
			if !strings.Contains(p.Options[0], fmt.Sprintf("your Constitution rises from %d to %d for good", own.Score, own.Score+2)) || !strings.Contains(p.Options[1], fmt.Sprintf("from %d to %d", maximum, maximum+5)) {
				t.Fatalf("last session: %v", p.Options)
			}
			f.rollsBack(request, nil, append([][2]string{{"items", "UPDATE"}, {"campaign_time", "UPDATE"}}, actionStages...)...)
		}
		request, result := f.races(request)
		r := receiptAs[srd521.ItemReceipt](t, result)
		if r.Study == nil || r.Study.Hours != 8*(session+1) || r.TimeAfter != r.TimeBefore+8*3600 || f.clock() != started+8*3600*(session+1) || (r.Study.ScoreAfter > own.Score) != (session == 5) {
			t.Fatalf("session %d: %+v", session, r)
		}
		f.replays(request, result)
	}
	s := f.sheet()
	if s.Abilities["constitution"].Score != own.Score+2 || f.maxHP() != maximum+5 || s.MaxHP.Value != maximum+5 {
		t.Fatalf("constitution %+v, maximum %d of %d", s.Abilities["constitution"], f.maxHP(), maximum)
	}
	if p := f.previewIntent(intent); p.Available || !strings.Contains(p.Reason, "magic is spent") {
		t.Fatalf("a spent book: %+v", p)
	}
	if body := f.characterBody(); strings.Contains(body, srd521.BookStudyKey+`"`) || strings.Contains(body, srd521.BookSpentKey) {
		t.Fatal("the book's own record is shown")
	}
	// Whoever holds it next finds nothing in it, and what was learned stays.
	f.exec(`DELETE FROM items WHERE id=$1`, id)
	f.act(srd521.LongRest, "", uuid.Nil)
	if f.sheet().Abilities["constitution"].Score != own.Score+2 || f.maxHP() != maximum+5 || f.hp() != maximum+5 {
		t.Fatalf("later: %d of %d", f.hp(), f.maxHP())
	}
}

// #2357 I48: an Ioun Stone of Regeneration gives 15 Hit Points at the end of each
// hour, beside a Ring of Regeneration's dice.
func TestIntegrationIounRegeneration(t *testing.T) {
	f := newThiefTable(t, 5, false)
	f.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, f.actor)
	stone := f.magic("Ioun Stone", "misc", "legendary", boughtMagic(srd521.IounStoneID, "regeneration", ""))
	// Attuning takes an hour, but the stone gives nothing for it: it doesn't orbit yet.
	f.act(srd521.ItemAttune, stone.String(), uuid.Nil)
	f.act(srd521.EquipmentEquip, stone.String(), uuid.Nil)
	if f.hp() != 1 {
		t.Fatalf("hp %d", f.hp())
	}
	ring := f.magic("Ring of Regeneration", "misc", "very_rare", boughtMagic(srd521.RingOfRegenerationID, "standard", ""))
	f.act(srd521.EquipmentEquip, ring.String(), uuid.Nil)
	result := f.act(srd521.ItemAttune, ring.String(), uuid.Nil)
	if f.hp() != 16 || !strings.Contains(result.Narrative, "regains 15 Hit Points from the Ioun Stone of Regeneration (15 at the end of an hour), 1 to 16.") {
		t.Fatalf("hp %d: %s", f.hp(), result.Narrative)
	}
	// Both pay for the next hour, whichever comes first: six 1s and 15.
	f.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, f.actor)
	other := f.magic("Ring of Protection", "misc", "rare", boughtMagic(srd521.RingOfProtectionID, "standard", ""))
	result = f.act(srd521.ItemAttune, other.String(), uuid.Nil, 1, 1, 1, 1, 1, 1)
	if f.hp() != 22 || strings.Count(result.Narrative, "Hit Points from the") != 2 {
		t.Fatalf("hp %d: %s", f.hp(), result.Narrative)
	}
}
