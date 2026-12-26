//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
	"github.com/google/uuid"
)

// #578 is preparation, not blanket spell-effect enablement. Exercise the
// persisted subclass, cohort inputs and shared clients rather than the catalogue.
func TestIntegrationLifeDomainSpellSchedule(t *testing.T) {
	domainSchedule := []string{srd521.AidSpell, srd521.BlessSpell, srd521.CureWoundsSpell, srd521.LesserRestoration,
		srd521.MassHealingWord, srd521.RevivifySpell, srd521.AuraOfLifeSpell, srd521.DeathWardSpell, srd521.GreaterRestoration, srd521.MassCureWoundsSpell}
	for _, tc := range []struct{ level, n int }{{2, 0}, {3, 4}, {4, 4}, {5, 6}, {6, 6}, {7, 8}, {8, 8}, {9, 10}, {20, 10}} {
		t.Run(fmt.Sprint(tc.level), func(t *testing.T) {
			subclass := srd521.LifeDomain
			if tc.level == 2 {
				subclass = ""
			}
			e := newClericEnv(t, "Life Domain schedule", clericOptions{level: tc.level, wisdom: 16, subclass: subclass})
			c := &coinFixture{t: t, ctx: t.Context(), campaign: e.campaign, actor: e.mira}
			c.bindCoinRoutes()
			var response api.CharacterResponse
			res := c.call(c.router, "GET", "/character", "")
			if res.Code != 200 {
				t.Fatalf("sheet %d: %s", res.Code, res.Body.String())
			}
			e.must(json.Unmarshal(res.Body.Bytes(), &response))
			if response.Sheet == nil || response.Sheet.Spellcasting == nil || response.Sheet.Spellcasting.Ability != "wisdom" || response.Sheet.Spellcasting.Modifier.Value != 3 {
				t.Fatalf("sheet: %+v", response)
			}
			exactSource := slices.ContainsFunc(response.Sheet.Capabilities, func(cap srd521.Capability) bool {
				return cap.ID == "life-domain-spells" && cap.SourceID == "srd-5.2.1:character/feature/cleric/life-domain/life-domain-spells"
			})
			if exactSource != (tc.n > 0) {
				t.Fatal("Life Domain preparation provenance did not follow the saved class level")
			}
			var actual []string
			for _, spell := range response.Sheet.Spellcasting.Spells {
				id := spell.ID
				if spell.GrantedAction && id == srd521.WishSpell && tc.level == 20 {
					// Greater Divine Intervention casts it; it isn't prepared.
					continue
				}
				if id == srd521.ClericBlessEntry {
					// A class record casts Bless through its own entry.
					id = srd521.BlessSpell
					if !spell.Playable || len(spell.SlotLevels) == 0 || !spell.ComponentsAvailable {
						t.Fatalf("Bless is not playable: %+v", spell)
					}
				}
				if !spell.Prepared || !spell.Known || spell.SourceID != "srd-5.2.1:content/spells/"+id {
					t.Fatalf("invalid prepared row %+v", spell)
				}
				actual = append(actual, id)
			}
			if !slices.Equal(actual, domainSchedule[:tc.n]) {
				t.Fatalf("got %v want %v", actual, domainSchedule[:tc.n])
			}
			saved := e.scalar(`SELECT COALESCE(jsonb_array_length(NULLIF(stats#>'{srd521,casting,spell_cohort,spells}','null'::jsonb)),0)::text FROM player_characters WHERE id=$1`, e.mira)
			if saved != "0" {
				t.Fatal("always-prepared spells were stored as regular choices")
			}
			if tc.n == 0 {
				e.unavailable("cure-wounds", 1, "not available")
			} else {
				e.unavailable("bless", 1, "one of your spells")
			}
			if tc.n > 0 && tc.n < 10 {
				p := e.prepare(e.spell(domainSchedule[tc.n], 5))
				if p.Available {
					t.Fatalf("future tier admitted %+v", p)
				}
			}
		})
	}

	e := newClericEnv(t, "Life Domain counts and Aid", clericOptions{level: 5, wisdom: 16, subclass: srd521.LifeDomain})
	regular := []string{srd521.CommandSpell, srd521.DetectMagicID, srd521.DetectEvilGoodSpell, srd521.DetectPoisonSpell, srd521.ProtectionFromEvilAndGoodSpell, srd521.PurifyFoodAndDrinkSpell, srd521.BlindnessDeafnessSpell, srd521.ContinualFlameSpell, srd521.EnhanceAbilitySpell}
	ready := append(slices.Clone(regular), srd521.CureWoundsSpell)
	set := func(list []string) {
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,spells}',$2::jsonb) WHERE id=$1`, e.mira, e.encode(list))
	}
	set(append(slices.Clone(ready), srd521.HoldPersonSpell))
	if p := e.prepare(e.spell(srd521.AidSpell, 2)); p.Available {
		t.Fatal("tenth ordinary spell did not invalidate fixture")
	}
	set(ready)
	sheet := e.sheetOf(e.mira)
	if sheet.Spellcasting == nil || len(sheet.Spellcasting.Spells) != 9+6 {
		t.Fatalf("ordinary max + always prepared: %+v", sheet.Spellcasting)
	}
	c := &classTable{t: t, campaign: e.campaign, actor: e.mira, queries: statedb.New(testPool), dice: &lifecycleIntegrationDice{}}
	call := campaignActionHTTP(t, c)
	before := campaignSnapshot(t, e.campaign)
	var web game.ActionPreview
	e.must(json.Unmarshal([]byte(call("GET", "/character/action-preview?actor_id="+e.mira.String()+"&kind=spell-cast&entry_id=aid&slot_level=2", "", 200)), &web))
	term, err := e.engine().PreviewSpellCohort(engine.WithActor(t.Context(), e.mira), e.campaign, srd521.AidSpell, 2)
	e.must(err)
	if !web.Available || term == nil || term.ExpectedRevision != web.ExpectedRevision || campaignSnapshot(t, e.campaign) != before || e.dice.calls > 0 {
		t.Fatalf("preview %+v / %+v", web, term)
	}
	req := e.request(e.spell(srd521.AidSpell, 2), e.mira)
	bad := req
	bad.ActionID = uuid.New()
	bad.Intent.ActorID = e.bram
	if _, err := e.engine().ConfirmAction(t.Context(), e.campaign, bad); err == nil {
		t.Fatal("foreign actor used always prepared spell")
	}
	// Losing the chosen subclass removes the implicit spell and invalidates the
	// old action. No slot or effect is spent by the old preview.
	e.exec(`UPDATE player_characters SET stats=stats #- '{srd521,features,subclass}' WHERE id=$1`, e.mira)
	set(regular)
	e.unavailable(srd521.AidSpell, 2, "not available")
	if _, err := e.engine().ConfirmAction(t.Context(), e.campaign, req); err == nil {
		t.Fatal("lost subclass did not stale the action")
	}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,subclass}','"life-domain"') WHERE id=$1`, e.mira)
	set(ready)
	req = e.request(e.spell(srd521.AidSpell, 2), e.mira)
	before = campaignSnapshot(t, e.campaign)
	restore := rejectHistory(t, "Aid")
	_, err = e.engine().ConfirmAction(t.Context(), e.campaign, req)
	restore()
	if err == nil || campaignSnapshot(t, e.campaign) != before {
		t.Fatal("domain spell history failure mutated")
	}
	f := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: e.campaign, actor: e.mira}}
	winner, first := f.races(req)
	replay := e.confirmTwice(winner)
	if replay.TurnNumber != first.TurnNumber {
		t.Fatal("the domain spell did not replay the saved turn")
	}
	receipt := receiptAs[srd521.CohortCastReceipt](t, first)
	if receipt.Spell != srd521.AidSpell || receipt.SlotsBefore-receipt.SlotsAfter != 1 || !strings.Contains(e.slotsSpent(), "[0, 1]") || e.sheetOf(e.mira).MaxHP.Value != 43 {
		t.Fatalf("Aid %+v slots=%s", receipt, e.slotsSpent())
	}
}
