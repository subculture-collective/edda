//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

var copyStages = [][2]string{{"items", "UPDATE"}, {"campaign_time", "UPDATE"}, {"srd521_coin_receipts", "INSERT"}, {"turn_attempts", "INSERT"}, {"session_logs", "INSERT"}, {"campaigns", "UPDATE"}}

func copyIntent(item uuid.UUID) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.SpellbookCopy, EntryID: item.String()}
}

// book is the spells the Wizard's saved spellbook holds.
func (f *featureTable) book() []string { return f.savedBuild().Features.Spellbook.Book }

func (f *featureTable) copper() int64 {
	f.t.Helper()
	holding, reason, err := game.ReadCoinHolding(f.t.Context(), testPool, f.campaign, f.actor, false)
	f.must(err)
	if holding == nil {
		f.t.Fatal(reason)
	}
	value, err := holding.Coins.ValueCP()
	f.must(err)
	return value
}

func (f *featureTable) quantity(item uuid.UUID) int {
	return f.number(`SELECT quantity FROM items WHERE id=$1`, item)
}

// I49: a Wizard copies a scroll's spell into its spellbook. The coins, the
// hours, the scroll and the spell commit together, once, under failure, a race
// and a replay. The Wizard can then prepare the spell.
func TestIntegrationCopyScrollIntoSpellbook(t *testing.T) {
	f := newWizardCastTable(t)
	f.pouch(40000)
	scroll := f.scrollOf("fireball", 3)
	f.exec(`UPDATE items SET quantity=2 WHERE id=$1`, scroll)
	wand := f.item("Wand of Magic Detection", `{"srd521_id":"wand-of-magic-detection","srd521_charges":0}`, false)
	// Dawn passes during the six hours, and so does a Concentration of ten minutes.
	f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second)VALUES($1,3,2,0,0) ON CONFLICT(campaign_id) DO UPDATE SET day=3,hour=2,minute=0,second=0`, f.campaign)
	now := f.clock()
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,concentration}',$2::jsonb) WHERE id=$1`, f.actor, f.encode(srd521.Concentration{ID: uuid.NewString(), Spell: srd521.DetectMagicID, StartedAt: now, ExpiresAt: now + 600}))

	pc, item := f.record(scroll)
	hint := game.SpellbookCopyHint(pc, item)
	if hint == nil || *hint != (srd521.ScrollCopy{Spell: "fireball", Name: "Fireball", Level: 3, DC: 13, Hours: 6, PriceCP: 15000}) {
		t.Fatalf("hint: %+v", hint)
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(copyIntent(scroll))
	options := strings.Join(p.Options, " ")
	if !p.Available || campaignSnapshot(t, f.campaign) != before || p.CostStatus != srd521.CoinCostStatus || p.Intent.Coins == nil ||
		!strings.Contains(options, "Copy Fireball (level 3) from the scroll into your spellbook: 6 hours and 150 GP.") || !strings.Contains(options, "against DC 13") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	modifier := f.sheet().Skills["arcana"].Value
	// The d20, then the wand's 1d3 at dawn.
	faces := []int{13 - modifier, 2}
	f.rollsBack(request, faces, append([][2]string{{"player_characters", "UPDATE"}}, copyStages...)...)
	request, result := f.races(request, faces...)
	receipt := receiptAs[srd521.EconomyReceipt](t, result)
	if c := receipt.Copy; c == nil || !c.Copied || c.Check.Total != 13 || c.Check.Skill != "arcana" || c.TimeAfter != now+6*3600 || len(c.Recharges) != 1 || c.Expired == "" ||
		!strings.Contains(receipt.Reason, "copies Fireball from the scroll into the spellbook: Intelligence (Arcana) check 13 against DC 13") || !strings.Contains(result.Narrative, "Dawn: the wand regains 2 charges") || !strings.Contains(result.Narrative, "expired.") {
		t.Fatalf("receipt: %+v %+v\n%s", receipt, receipt.Copy, result.Narrative)
	}
	f.replays(request, result)
	if book := f.book(); !slices.Equal(book, []string{"magic-missile", "shield", "sleep", "fireball"}) || f.quantity(scroll) != 1 || f.copper() != 25000 || f.clock() != now+6*3600 || f.concentrationOf() != nil || f.itemProperty(wand, "srd521_charges") != "2" {
		t.Fatalf("after: book %v, %d scrolls, %d CP, clock %d, concentration %+v", book, f.quantity(scroll), f.copper(), f.clock(), f.concentrationOf())
	}
	if n := f.number(`SELECT count(*) FROM srd521_coin_receipts WHERE campaign_id=$1 AND kind='spellbook-copy' AND operands->>'scroll_item_id'=$2`, f.campaign, scroll.String()); n != 1 {
		t.Fatalf("%d private receipts", n)
	}
	// The second scroll adds nothing, and the new spell can be prepared.
	f.refused(copyIntent(scroll), "Fireball is already in the book")
	if pc, item := f.record(scroll); game.SpellbookCopyHint(pc, item) != nil {
		t.Fatal("a spell of the book is still offered")
	}
	build := f.savedBuild()
	f.must(srd521.PrepareSpells(&build, 11, []string{"fireball"}))
}

// A failed check spends the scroll, the hours and the coins, and leaves the
// book as it was.
func TestIntegrationCopyScrollFails(t *testing.T) {
	f := newWizardCastTable(t)
	f.pouch(30000)
	scroll := f.scrollOf("cone-of-cold", 5)
	now := f.clock()
	request := f.request(f.previewIntent(copyIntent(scroll)), uuid.Nil)
	f.rollsBack(request, []int{2}, copyStages...)
	request, result := f.races(request, 2)
	f.replays(request, result)
	receipt := receiptAs[srd521.EconomyReceipt](t, result)
	if receipt.Copy == nil || receipt.Copy.Copied || !strings.Contains(receipt.Reason, "fails to copy Cone of Cold") || slices.Contains(f.book(), "cone-of-cold") || f.quantity(scroll) != 0 || f.copper() != 5000 || f.clock() != now+10*3600 {
		t.Fatalf("after a failure: %+v book %v, %d CP, clock %d", receipt, f.book(), f.copper(), f.clock())
	}
	f.refused(copyIntent(scroll), "Choose one of your Spell Scrolls")
}

func TestIntegrationCopyScrollRefusals(t *testing.T) {
	f := newWizardCastTable(t)
	fireball := f.scrollOf("fireball", 3)
	f.refused(copyIntent(fireball), "coin")
	pouch := f.pouch(14999)
	f.refused(copyIntent(fireball), "worth less than the price of 150 GP")
	f.exec(`UPDATE items SET properties=properties||'{"srd521_cp":90000}' WHERE id=$1`, pouch)
	if p := f.previewIntent(copyIntent(fireball)); !p.Available {
		t.Fatalf("copy: %+v", p)
	}
	for want, spell := range map[string]struct {
		id    string
		level int
	}{
		"only a level 1 or higher Wizard spell":            {"fire-bolt", 0},
		"level 1 or higher Wizard spell can be copied":     {"cure-wounds", 1},
		"a level 11 Wizard cannot prepare a level 7 spell": {"finger-of-death", 7},
		"Magic Missile is already in the book. ":           {"magic-missile", 1},
	} {
		f.refused(copyIntent(f.scrollOf(spell.id, spell.level)), strings.TrimSpace(want))
	}
	// A scroll that casts the spell at a higher level still holds a level 3 spell.
	if p := f.previewIntent(copyIntent(f.scrollOf("fireball", 5))); !p.Available || !strings.Contains(strings.Join(p.Options, " "), "6 hours and 150 GP") {
		t.Fatalf("a level 5 scroll of Fireball: %+v", p)
	}
	f.refused(copyIntent(f.item("Spell Scroll", `{"srd521_id":"spell-scroll"}`, false)), "doesn't say which spell")
	f.refused(copyIntent(pouch), "Choose one of your Spell Scrolls")
	f.refused(copyIntent(uuid.New()), "Choose one of your Spell Scrolls")
	f.refused(game.ActionIntent{Kind: srd521.SpellbookCopy, EntryID: "fireball"}, "Choose one of your Spell Scrolls")
	f.refused(game.ActionIntent{Kind: srd521.SpellbookCopy, EntryID: fireball.String(), Quantity: 1}, "supported coin action")
	f.refused(game.ActionIntent{Kind: srd521.SpellbookCopy, EntryID: fireball.String(), ItemID: fireball}, "Only a spell is cast from an item")
	// A preview that another change overtook commits nothing.
	stale := f.request(f.previewIntent(copyIntent(fireball)), uuid.Nil)
	f.exec(`UPDATE items SET quantity=2,updated_at=clock_timestamp() WHERE id=$1`, fireball)
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, stale); err == nil {
		t.Fatal("a stale preview was confirmed")
	}
	for condition, want := range map[string]string{srd521.ConditionBlinded: "You are Blinded", srd521.ConditionStunned: "You are Incapacitated"} {
		f.conditions(f.encode(srd521.Conditions{Instances: []srd521.ConditionInstance{{ID: "test", Condition: condition, Source: srd521.BlindnessDeafnessSource}}}))
		f.refused(copyIntent(fireball), want)
	}
	f.exec(`UPDATE player_characters SET stats=stats-'srd521_conditions' WHERE id=$1`, f.actor)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(copyIntent(fireball), "during an encounter")

	other := newResourceTable(t, "sorcerer", 11, 16)
	other.pouch(90000)
	other.refused(copyIntent(other.scrollOf("fireball", 3)), "only a Wizard can copy")
}

// record reads the actor's rows of itself and one item.
func (f *featureTable) record(item uuid.UUID) (statedb.PlayerCharacter, statedb.Item) {
	f.t.Helper()
	records, err := statedb.New(testPool).ListItemsByPlayer(f.t.Context(), statedb.ListItemsByPlayerParams{CampaignID: dbutil.ToPgtype(f.campaign), PlayerCharacterID: dbutil.ToPgtype(f.actor)})
	f.must(err)
	pcs, err := statedb.New(testPool).GetPlayerCharacterByCampaign(f.t.Context(), dbutil.ToPgtype(f.campaign))
	f.must(err)
	for _, row := range records {
		if row.ID == dbutil.ToPgtype(item) {
			return pcs[len(pcs)-1], row
		}
	}
	f.t.Fatal("no such item")
	return statedb.PlayerCharacter{}, statedb.Item{}
}
