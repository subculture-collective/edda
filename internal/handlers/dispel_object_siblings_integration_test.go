//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Dispel targets one physical object, not every writing by its spellcaster.
// Use actual Wizard casts and the same own-level Paladin slot ledger as #965.
func TestIntegrationPaladinDispelKnownObjectPreservesSameCasterSibling(t *testing.T) {
	ctx := t.Context()
	f := newWizardCastTable(t, srd521.IllusoryScriptSpell)
	writer, scene := f.actor, f.location()
	p := newResourceTable(t, "paladin", 13, 16)
	p.entitlePaladinCasting(srd521.DispelMagicLow, srd521.CureWoundsSpell)
	var dispeller uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id)
        SELECT $2,user_id,'Known object dispeller',stats,max_hp-8,max_hp,experience,level,status,abilities,$3
        FROM player_characters WHERE id=$1 RETURNING id`, p.actor, f.campaign, scene).Scan(&dispeller))
	insert := func(actor uuid.UUID, name, props string) uuid.UUID {
		var item uuid.UUID
		f.must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties)
            VALUES($1,$2,$3,'misc','common',1,$4::jsonb) RETURNING id`, f.campaign, actor, name, props).Scan(&item))
		return item
	}
	first := insert(writer, "Known first parchment", `{"srd521_id":"parchment","unrelated":"physical-first"}`)
	second := insert(writer, "Known second parchment", `{"srd521_id":"parchment","unrelated":"physical-second"}`)
	wand := insert(dispeller, "Wand of Magic Missiles", `{"srd521_id":"wand-of-magic-missiles","srd521_charges":7}`)
	f.exec("UPDATE items SET rarity='uncommon' WHERE id=$1", wand)
	insert(writer, "First real ink bottle", `{"srd521_id":"ink","value_gp":10}`)
	insert(writer, "Second real ink bottle", `{"srd521_id":"ink","value_gp":10}`)

	yes, no := true, false
	en := f.featureEngine()
	firstText := "PRIVATE FIRST WRITING 966"
	secondText := "PRIVATE SECOND WRITING 966"
	write := func(item uuid.UUID, text string) uuid.UUID {
		ruling := srd521.ScriptDeclaration{Profile: "illusory-script-declaration-v1", Location: scene, Material: item,
			TouchSeconds: 60, Suitable: &yes, Original: text, Mode: "unintelligible"}
		f.must(en.SetScriptRuling(ctx, f.campaign, testUserID, writer, ruling))
		action := f.request(f.previewIntent(castIntent(srd521.IllusoryScriptSpell, 1)), item)
		receipt := receiptAs[srd521.CohortCastReceipt](t, f.roll(action))
		if receipt.SlotLevel != 1 || receipt.Spell != srd521.IllusoryScriptSpell || receipt.SlotsAfter != receipt.SlotsBefore-1 {
			t.Fatalf("not an actual paid Wizard spell: %+v", receipt)
		}
		return action.ActionID
	}
	firstCast, secondCast := write(first, firstText), write(second, secondText)
	read := func(item uuid.UUID) (string, *srd521.ScriptMark) {
		var properties string
		var holder uuid.UUID
		f.must(testPool.QueryRow(ctx, `SELECT properties::text,player_character_id FROM items WHERE id=$1 AND campaign_id=$2 AND quantity=1`, item, f.campaign).Scan(&properties, &holder))
		if item != wand && holder != writer || item == wand && holder != dispeller {
			t.Fatalf("physical custody changed: %s", holder)
		}
		mark, err := srd521.DecodeScriptMark([]byte(properties))
		f.must(err)
		return properties, mark
	}
	_, initialFirst := read(first)
	initialSecondRaw, initialSecond := read(second)
	initialWand, _ := read(wand)
	if initialFirst == nil || initialSecond == nil || initialFirst.CastID != firstCast || initialSecond.CastID != secondCast ||
		initialFirst.Caster != writer || initialSecond.Caster != writer {
		t.Fatal("fixture did not establish two independent live spell links from the same Wizard")
	}

	f.actor = dispeller
	preHeal := f.hp()
	f.roll(f.request(f.previewIntent(castIntent(srd521.CureWoundsSpell, 1)), dispeller), 4, 4)
	healed := f.hp()
	if healed <= preHeal {
		t.Fatal("instantaneous cure did not apply")
	}
	allow := func(item uuid.UUID, feet int, clear, known *bool) {
		f.must(en.SetScriptRead(ctx, f.campaign, testUserID, dispeller, srd521.ScriptReadRuling{Profile: "illusory-script-read-v1",
			Location: scene, Item: item, Readable: &yes, Distance: &feet, ClearPath: clear, EffectKnown: known}))
	}
	dispel := castIntent(srd521.DispelMagicLow, 3)
	has := func(preview *game.ActionPreview, item uuid.UUID) bool {
		return slices.ContainsFunc(preview.Targets, func(r game.ActionTarget) bool { return r.ID == item })
	}
	allow(first, 120, &yes, &no)
	if has(f.previewIntent(dispel), first) {
		t.Fatal("visibility alone exposed a private spell link")
	}
	allow(first, 121, &yes, &yes)
	if has(f.previewIntent(dispel), first) {
		t.Fatal("121-foot object offered")
	}
	allow(first, 120, &no, &yes)
	if has(f.previewIntent(dispel), first) {
		t.Fatal("object with blocked path offered")
	}
	allow(first, 120, &yes, &yes)
	before := campaignSnapshot(t, f.campaign)
	preview := f.previewIntent(dispel)
	if !preview.Available || !has(preview, first) || has(preview, second) || has(preview, wand) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("selection was not inert and limited to the exact known object: %+v", preview)
	}
	for _, other := range []uuid.UUID{second, wand, uuid.New()} {
		bad := f.request(preview, other)
		if _, err := en.ConfirmAction(ctx, f.campaign, bad); err == nil || campaignSnapshot(t, f.campaign) != before {
			t.Fatal("unselected sibling, nonspell magic, or unknown target was accepted")
		}
	}
	request := f.request(preview, first)
	f.rollsBack(request, nil, append(actionStages, [2]string{"items", "UPDATE"})...)
	request, saved := f.races(request)
	f.replays(request, saved)
	r := receiptAs[srd521.CohortCastReceipt](t, saved)
	if r.SlotLevel != 3 || r.SlotsAfter != r.SlotsBefore-1 || len(r.DispelChecks) != 0 ||
		!slices.Equal(r.Dispelled, []srd521.DispelledLink{{CastID: firstCast.String(), Spell: srd521.IllusoryScriptSpell, RecipientID: first.String()}}) {
		t.Fatalf("wrong Paladin cost or scope: %+v", r)
	}
	firstRaw, firstMark := read(first)
	secondRaw, secondMark := read(second)
	wandRaw, _ := read(wand)
	if firstMark != nil || !strings.Contains(firstRaw, "physical-first") || secondRaw != initialSecondRaw ||
		secondMark == nil || secondMark.CastID != secondCast || wandRaw != initialWand || f.hp() != healed {
		t.Fatal("physical object, sibling link, nonspell magic item, or instantaneous result changed incorrectly")
	}
	allow(second, 120, &yes, &yes)
	after := f.previewIntent(dispel)
	if !has(after, second) || has(after, first) || has(after, wand) {
		t.Fatalf("same writer's sibling is not a live independently targetable spell: %+v", after)
	}
	var history string
	f.must(testPool.QueryRow(ctx, `SELECT COALESCE(string_agg(llm_response||COALESCE(tool_calls::text,''),' '),'') FROM session_logs WHERE campaign_id=$1`, f.campaign).Scan(&history))
	rawReceipt, err := json.Marshal(r)
	f.must(err)
	for _, secret := range []string{firstText, secondText} {
		if strings.Contains(history, secret) || strings.Contains(string(rawReceipt), secret) {
			t.Fatal("private writing escaped through Dispel")
		}
	}
}
