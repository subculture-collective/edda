//go:build integration

package handlers_test

import (
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"strings"
	"testing"
)

func TestIntegrationWarlockLeather(t *testing.T) {
	for _, dex := range []int{14, 18} {
		f := newResourceTable(t, "warlock", 1, 16)
		f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,abilities,dexterity}',to_jsonb($2::int)),'{srd521,abilities,strength}','8') WHERE id=$1`, f.actor, dex)
		id, other := uuid.New(), uuid.New()
		intent := game.ActionIntent{Kind: srd521.EquipmentEquip, EntryID: id.String()}
		f.refused(intent, "")
		for _, item := range []uuid.UUID{id, other} {
			f.exec(`INSERT INTO items(id,campaign_id,player_character_id,name,item_type,rarity,equipped,quantity,properties) VALUES($1,$2,$3,'Leather Armor','armor','common',false,1,'{"srd521_id":"leather-armor"}')`, item, f.campaign, f.actor)
		}
		c := &classTable{t: t, campaign: f.campaign, actor: f.actor, queries: statedb.New(testPool), dice: &lifecycleIntegrationDice{}}
		call := campaignActionHTTP(t, c)
		stale := f.request(f.previewIntent(intent), uuid.Nil)
		f.exec(`UPDATE items SET updated_at=updated_at+interval '1 second' WHERE id=$1`, id)
		c.refused(stale, engine.ErrActionRefresh)
		for _, remove := range []bool{false, true} {
			if remove {
				intent.Kind = srd521.EquipmentRemove
			}
			before := campaignSnapshot(t, f.campaign)
			var pweb game.ActionPreview
			c.must(json.Unmarshal([]byte(call("GET", "/character/action-preview?actor_id="+f.actor.String()+"&kind="+intent.Kind+"&entry_id="+id.String(), "", 200)), &pweb))
			if !pweb.Available || !strings.Contains(call("GET", "/character/inventory", "", 200), `"can_change_leather":true`) {
				t.Fatal("web armor", pweb.Reason)
			}
			p := f.previewIntent(intent)
			if p.ExpectedRevision != pweb.ExpectedRevision {
				t.Fatal("HTTP revision")
			}
			term, err := f.featureEngine().PreviewArmor(t.Context(), f.campaign, id, remove)
			if err != nil || term == nil || !term.Available || term.ExpectedRevision != p.ExpectedRevision || !strings.Contains(strings.Join(p.Options, " "), "60 seconds") || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("preview %s %v %+v", p.Reason, err, term)
			}
			req := f.request(p, uuid.Nil)
			f.rollsBack(req, nil, actionStages...)
			req, result := f.races(req)
			f.replays(req, result)
			r := receiptAs[srd521.EquipmentReceipt](t, result)
			base := 10 + (dex-10)/2
			a, b := base, base+1
			if remove {
				a, b = b, a
			}
			sheet := f.sheet()
			if sheet.Defenses["armor-class"].Value != b || sheet.UntrainedArmorBlocks("strength") != "" || sheet.UntrainedArmorBlocks("dexterity") != "" {
				t.Fatal("reloaded armor")
			}
			if r.ACBefore != a || r.ACAfter != b || r.TimeAfter-r.TimeBefore != 60 || r.SpeedBefore != r.SpeedAfter || r.EquippedAfter == remove || len(r.SourceIDs) < 2 {
				t.Fatalf("receipt %+v", r)
			}
			if !remove {
				f.refused(game.ActionIntent{Kind: srd521.EquipmentEquip, EntryID: other.String()}, "")
			}
		}
	}
}
