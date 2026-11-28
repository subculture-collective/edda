//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// equipArmor adds an equipped SRD armor item record, shaped like the ones
// character creation saves.
func equipArmor(t *testing.T, campaign, actor uuid.UUID, name, key string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,quantity,properties) VALUES($1,$2,$3,'armor','common',true,1,jsonb_build_object('srd521_id',$4::text)) RETURNING id`, campaign, actor, name, key).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func itemEquipped(t *testing.T, id uuid.UUID) bool {
	t.Helper()
	var equipped bool
	if err := testPool.QueryRow(context.Background(), `SELECT equipped FROM items WHERE id=$1`, id).Scan(&equipped); err != nil {
		t.Fatal(err)
	}
	return equipped
}

// sheetAC is the Armor Class on the sheet the web character route projects,
// with the labels of its terms.
func sheetAC(t *testing.T, campaign uuid.UUID) (int, string) {
	t.Helper()
	h := &handlers.CharacterHandlers{Queries: statedb.New(testPool), Logger: log.New(io.Discard)}
	r := chi.NewRouter()
	r.Get("/campaigns/{id}/character", h.GetCharacter)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("GET", "/campaigns/"+campaign.String()+"/character", nil))
	var response api.CharacterResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); rec.Code != 200 || err != nil || response.Sheet == nil {
		t.Fatalf("sheet %d %v %s", rec.Code, err, rec.Body.String())
	}
	ac := response.Sheet.Defenses["armor-class"]
	labels := make([]string, len(ac.Derivation))
	for i, term := range ac.Derivation {
		labels[i] = term.Label
	}
	return ac.Value, strings.Join(labels, ", ")
}

// Becoming Unconscious drops a held Shield, so the sheet's AC falls from 19 to
// 17 (Chain Mail 16 and Defense 1), whether the character reaches 0 HP now or
// is repaired. The sheet derives the Shield bonus from the build, so it must
// go even for a build whose Shield has no item record.
func TestIntegrationUnconsciousDropsShieldFromAC(t *testing.T) {
	for _, tc := range []struct {
		name           string
		record, repair bool
	}{
		{"damage with a Shield item", true, false},
		{"repair with a Shield item", true, true},
		{"damage with a build-only Shield", false, false},
		{"repair with a build-only Shield", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newZeroFixture(t)
			mail := equipArmor(t, f.campaign, f.actor, "Chain Mail", "chain-mail")
			held := []string{f.weapon.String()}
			var shield uuid.UUID
			if tc.record {
				shield = equipArmor(t, f.campaign, f.actor, "Shield", "shield")
				held = append(held, shield.String())
			}
			slices.Sort(held)
			if ac, terms := sheetAC(t, f.campaign); ac != 19 || terms != "Chain mail, Defense fighting style, Shield" {
				t.Fatalf("before: AC %d (%s)", ac, terms)
			}

			var zero *srd521.ZeroHPReceipt
			if tc.repair {
				// An older build left the character at 0 HP without Unconscious.
				f.setHP(0)
				p := f.preview(srd521.DeathSave, "", "")
				want := map[bool]string{true: "drop Longsword and Shield,", false: "drop Longsword and a Shield,"}[tc.record]
				if !p.Available || !strings.Contains(p.Options[0], want) {
					t.Fatalf("repair preview: %+v", p)
				}
				if ac, _ := sheetAC(t, f.campaign); ac != 19 {
					t.Fatalf("the preview changed AC to %d", ac)
				}
				_, result, err := f.confirmWith(p)
				f.must(err)
				r := deathSaveReceipt(t, result)
				zero = &r
			} else {
				zero = fallReceipt(t, f.dropByFall("s1")).ZeroHP
			}
			if zero == nil || zero.Condition == nil || !zero.Condition.After.Unconscious {
				t.Fatalf("receipt: %+v", zero)
			}
			// The receipt lists the dropped item records.
			if dropped := slices.Sorted(slices.Values(zero.Condition.Dropped)); !slices.Equal(dropped, held) {
				t.Fatalf("dropped %v, want %v", dropped, held)
			}
			if itemEquipped(t, f.weapon) || !itemEquipped(t, mail) || (tc.record && itemEquipped(t, shield)) {
				t.Fatal("held items stayed equipped, or worn Chain Mail did not")
			}
			if ac, terms := sheetAC(t, f.campaign); ac != 17 || terms != "Chain mail, Defense fighting style" {
				t.Fatalf("after: AC %d (%s)", ac, terms)
			}
		})
	}
}

// A Multiattack's later attacks roll against the AC the player has then: the
// Bite drops the player and the Shield, so the Claw's 17 hits.
func TestIntegrationMultiattackUsesACAfterShieldDrops(t *testing.T) {
	f := newBeastFixture(t, "brown-bear-v1", "multiattack", "")
	equipArmor(t, f.campaign, f.actor, "Chain Mail", "chain-mail")
	shield := equipArmor(t, f.campaign, f.actor, "Shield", "shield")
	f.confirm(f.request(f.prepare(combat.EncounterStart, f.weapon.String()), f.target), 18, 0)
	_, err := testPool.Exec(f.ctx, `UPDATE player_characters SET hp=1 WHERE id=$1`, f.actor)
	f.must(err)
	// The player won Initiative, so it is the first actor.
	_, err = testPool.Exec(f.ctx, `UPDATE session_logs SET tool_calls=jsonb_set(tool_calls,'{0,Result,encounter,actors,0,hp}','1') WHERE campaign_id=$1 AND turn_number=(SELECT MAX(turn_number) FROM session_logs WHERE campaign_id=$1)`, f.campaign)
	f.must(err)

	// Bite: d20 16 hits, 7 damage, 1 HP to 0. Claw: Advantage with two 12s,
	// +5 = 17, against AC 17; an automatic Critical Hit for 5. Then the death
	// save: 10.
	result := f.confirm(f.request(f.prepare(combat.EncounterEndTurn, ""), uuid.Nil), 15, 3, 11, 11, 0, 0, 9)
	r := npcReceipts(t, result)
	if len(r) != 2 || r[0].ZeroHP == nil || r[0].ZeroHP.Event != srd521.ZeroHPDropped || r[0].ZeroHP.Condition == nil || !slices.Contains(r[0].ZeroHP.Condition.Dropped, shield.String()) {
		t.Fatalf("bite: %+v", r)
	}
	if r[1].Total != 17 || r[1].Outcome != "critical-hit" || r[1].Damage != 5 {
		t.Fatalf("claw: %+v", r[1])
	}
	if ac, terms := sheetAC(t, f.campaign); ac != 17 || itemEquipped(t, shield) {
		t.Fatalf("after: AC %d (%s)", ac, terms)
	}
}
