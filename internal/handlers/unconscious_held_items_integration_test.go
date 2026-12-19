//go:build integration

package handlers_test

import (
	"context"
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// equipItem adds an equipped item record with the given type and properties.
func equipItem(t *testing.T, campaign, actor uuid.UUID, name, kind, properties string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,quantity,properties) VALUES($1,$2,$3,$4,'common',true,1,$5::jsonb) RETURNING id`, campaign, actor, name, kind, properties).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// becomeUnconscious drops the fixture's fighter to 0 HP by a fall, or
// repairs a character an older build left at 0 HP, and returns the receipt.
func becomeUnconscious(t *testing.T, f *fallFixture, repair bool, preview func(options string)) *srd521.ZeroHPReceipt {
	t.Helper()
	if !repair {
		return fallReceipt(t, f.dropByFall("u1")).ZeroHP
	}
	f.setHP(0)
	p := f.preview(srd521.DeathSave, "", "")
	if !p.Available {
		t.Fatalf("repair preview: %+v", p)
	}
	preview(p.Options[0])
	_, result, err := f.confirmWith(p)
	f.must(err)
	r := deathSaveReceipt(t, result)
	return &r
}

// Older snapshots can contain more equipped items than free hands. Resolve
// each saved identity independently. A label alone never proves a held Torch.
func TestIntegrationUnconsciousKeepsUnclassifiedItems(t *testing.T) {
	for _, repair := range []bool{false, true} {
		t.Run(map[bool]string{false: "damage", true: "repair"}[repair], func(t *testing.T) {
			f := newZeroFixture(t)
			torch := equipItem(t, f.campaign, f.actor, "Torch", "misc", `{"srd521_id":"torch"}`)
			charm := equipItem(t, f.campaign, f.actor, "Lucky Charm", "quest", `{}`)
			unknown := equipItem(t, f.campaign, f.actor, "Torch", "misc", `{}`)
			want := []string{unknown.String(), charm.String()}
			dropped := []string{f.weapon.String(), torch.String()}
			slices.Sort(dropped)
			slices.Sort(want)
			zero := becomeUnconscious(t, f, repair, func(options string) {
				if !strings.Contains(options, "drop Longsword, Torch and a Shield.") || !strings.Contains(options, "Lucky Charm and Torch stay equipped") {
					t.Fatalf("repair preview: %s", options)
				}
			})
			if zero == nil || zero.Condition == nil || !zero.Condition.After.Unconscious {
				t.Fatalf("receipt: %+v", zero)
			}
			if got := slices.Sorted(slices.Values(zero.Condition.Unclassified)); !slices.Equal(got, want) {
				t.Fatalf("unclassified %v, want %v", got, want)
			}
			if !slices.Equal(slices.Sorted(slices.Values(zero.Condition.Dropped)), dropped) || !strings.Contains(zero.Reason, "Lucky Charm and Torch stay equipped") {
				t.Fatalf("receipt: %+v", zero)
			}
			if itemEquipped(t, f.weapon) || itemEquipped(t, torch) || !itemEquipped(t, unknown) || !itemEquipped(t, charm) {
				t.Fatal("the weapon stayed equipped, or an unclassified item was unequipped")
			}
		})
	}
}

// An armor record without srd521_id, as older or hand-made rows have, is a
// Shield when its name says so. Other unkeyed armor counts as worn.
func TestIntegrationUnconsciousDropsUnkeyedShield(t *testing.T) {
	for _, repair := range []bool{false, true} {
		t.Run(map[bool]string{false: "damage", true: "repair"}[repair], func(t *testing.T) {
			f := newZeroFixture(t)
			shield := equipItem(t, f.campaign, f.actor, "Wooden Shield", "armor", `{}`)
			leather := equipItem(t, f.campaign, f.actor, "Leather Armor", "armor", `{}`)
			want := []string{f.weapon.String(), shield.String()}
			slices.Sort(want)
			zero := becomeUnconscious(t, f, repair, func(options string) {
				if !strings.Contains(options, "drop Longsword and Wooden Shield.") {
					t.Fatalf("repair preview: %s", options)
				}
			})
			if got := slices.Sorted(slices.Values(zero.Condition.Dropped)); !slices.Equal(got, want) || zero.Condition.Unclassified != nil {
				t.Fatalf("receipt: %+v", zero.Condition)
			}
			if itemEquipped(t, shield) || !itemEquipped(t, leather) {
				t.Fatal("the Shield stayed equipped, or worn armor did not")
			}
		})
	}
}

// The repair preview names what drops: a Shield only when the character has
// one, from an item record or the build alone.
func TestIntegrationRepairPreviewNamesHeldItems(t *testing.T) {
	for _, tc := range []struct {
		name, record string
		build        bool
		want         string
	}{
		{"no Shield", "", false, "drop Longsword."},
		{"build-only Shield", "", true, "drop Longsword and a Shield."},
		{"Shield item", "Shield", true, "drop Longsword and Shield."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newZeroFixture(t)
			_, err := testPool.Exec(context.Background(), `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,shield}',to_jsonb($2::boolean)) WHERE id=$1`, f.actor, tc.build)
			f.must(err)
			if tc.record != "" {
				equipArmor(t, f.campaign, f.actor, tc.record, "shield")
			}
			f.setHP(0)
			p := f.preview(srd521.DeathSave, "", "")
			if !p.Available || !strings.Contains(p.Options[0], tc.want) || (!tc.build && strings.Contains(p.Options[0], "Shield")) {
				t.Fatalf("want %q: %+v", tc.want, p)
			}
			// With no held weapon either, nothing drops.
			_, err = testPool.Exec(context.Background(), `UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
			f.must(err)
			_, err = testPool.Exec(context.Background(), `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,shield}','false') WHERE id=$1`, f.actor)
			f.must(err)
			if p := f.preview(srd521.DeathSave, "", ""); !strings.Contains(p.Options[0], "you fall Prone.") || strings.Contains(p.Options[0], "Concentration ends") {
				t.Fatalf("nothing held: %+v", p)
			}
		})
	}
}

func TestIntegrationUnconsciousKnownPositions(t *testing.T) {
	for _, repair := range []bool{true, false} {
		f := newZeroFixture(t)
		wand := equipItem(t, f.campaign, f.actor, "Oak", "misc", `{"srd521_id":"wand-of-magic-missiles","srd521_charges":2,"custom":"keep"}`)
		ring := equipItem(t, f.campaign, f.actor, "Silver", "misc", `{"srd521_id":"ring-of-jumping"}`)
		unknown := equipItem(t, f.campaign, f.actor, "Wand", "misc", `{"held":true}`)
		foreign := newZeroFixture(t)
		other := equipItem(t, foreign.campaign, foreign.actor, "Elsewhere", "misc", `{"srd521_id":"wand-of-magic-detection"}`)
		r := becomeUnconscious(t, f, repair, func(options string) {
			if !strings.Contains(options, "drop Longsword, Oak and a Shield.") || strings.Contains(options, "Silver") || strings.Contains(options, "Elsewhere") || strings.Contains(options, "Concentration ends") || !itemEquipped(t, wand) {
				t.Fatal(options)
			}
		})
		if !slices.Equal(r.Condition.Dropped, []string{f.weapon.String(), wand.String()}) || !slices.Equal(r.Condition.Unclassified, []string{unknown.String()}) || itemEquipped(t, wand) || !itemEquipped(t, ring) || !itemEquipped(t, unknown) || !itemEquipped(t, other) {
			t.Fatal(r.Condition)
		}
		var kept bool
		f.must(testPool.QueryRow(context.Background(), `SELECT properties->>'custom'='keep' AND properties->>'srd521_charges'='2' AND player_character_id=$2 FROM items WHERE id=$1`, wand, f.actor).Scan(&kept))
		if !kept {
			t.Fatal("drop changed ownership or properties")
		}
	}
}

func TestIntegrationRepairIdentity(t *testing.T) {
	ctx := context.Background()
	f := newZeroFixture(t)
	f.setHP(0)
	first := equipItem(t, f.campaign, f.actor, "Oak", "misc", `{"srd521_id":"wand-of-magic-detection"}`)
	p := f.preview(srd521.DeathSave, "", "")
	_, err := testPool.Exec(ctx, `UPDATE items SET equipped=false WHERE id=$1`, first)
	f.must(err)
	second := equipItem(t, f.campaign, f.actor, "Oak", "misc", `{"srd521_id":"wand-of-magic-detection"}`)
	if _, _, err = f.confirmWith(p); !errors.Is(err, engine.ErrActionRefresh) || !itemEquipped(t, second) || !itemEquipped(t, f.weapon) || f.zero().conditions.Unconscious {
		t.Fatalf("stale repair: %v", err)
	}
	request, result, err := f.confirmWith(f.preview(srd521.DeathSave, "", ""))
	f.must(err)
	_, err = testPool.Exec(ctx, `UPDATE items SET equipped=true WHERE id=$1`, second)
	f.must(err)
	replay, err := f.replayEngine().ConfirmAction(ctx, f.campaign, request)
	f.must(err)
	if !itemEquipped(t, second) || replay.Narrative != result.Narrative || f.faces.calls != 0 {
		t.Fatal("replay applied a second drop")
	}
}

func TestIntegrationRepairLiveConcentration(t *testing.T) {
	c := newConcentrationFixture(t)
	f := &fallFixture{spatialFixture: &spatialFixture{t: t, campaign: c.campaign, actor: c.caster}, faces: &fallFaces{}}
	f.setHP(0)
	p := f.preview(srd521.DeathSave, "", "")
	if !p.Available || !strings.Contains(p.Options[0], "Concentration ends.") {
		t.Fatal(p)
	}
	if _, cast, links, _, _ := c.state(); cast == "" || links != 1 {
		t.Fatal("preview ended cast")
	}
	_, result, err := f.confirmWith(p)
	f.must(err)
	r := deathSaveReceipt(t, result)
	if _, cast, links, other, _ := c.state(); cast != "" || links != 0 || other != 1 || len(r.Condition.Concentration) != 1 || f.faces.calls != 0 {
		t.Fatal(r)
	}
}

func TestIntegrationRepairExpiredConcentration(t *testing.T) {
	c := newConcentrationFixture(t)
	f := &fallFixture{spatialFixture: &spatialFixture{t: t, campaign: c.campaign, actor: c.caster}, faces: &fallFaces{}}
	f.setHP(0)
	_, err := testPool.Exec(context.Background(), `INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,8,10,0) ON CONFLICT(campaign_id) DO UPDATE SET day=1,hour=8,minute=10,second=0`, c.campaign)
	f.must(err)
	p := f.preview(srd521.DeathSave, "", "")
	if !p.Available || strings.Contains(p.Options[0], "Concentration ends") {
		t.Fatal(p)
	}
}

func TestIntegrationUnconsciousAmbiguousWands(t *testing.T) {
	f := newZeroFixture(t)
	stack := equipItem(t, f.campaign, f.actor, "Stack", "misc", `{"srd521_id":"wand-of-magic-detection"}`)
	_, err := testPool.Exec(context.Background(), `UPDATE items SET quantity=2 WHERE id=$1`, stack)
	f.must(err)
	bad := equipItem(t, f.campaign, f.actor, "Broken", "misc", `{"srd521_id":"wand-of-magic-missiles","srd521_charges":"unknown"}`)
	r := becomeUnconscious(t, f, false, nil)
	if !slices.Equal(r.Condition.Unclassified, []string{bad.String(), stack.String()}) || !itemEquipped(t, bad) || !itemEquipped(t, stack) {
		t.Fatal(r.Condition)
	}
}

func TestIntegrationUnconsciousHeldTorchFuel(t *testing.T) {
	f := newZeroFixture(t)
	ctx := t.Context()
	torch := equipItem(t, f.campaign, f.actor, "Torch", "misc", `{"srd521_id":"torch"}`)
	equipItem(t, f.campaign, f.actor, "Tinderbox", "misc", `{"srd521_id":"tinderbox"}`)
	_, err := testPool.Exec(ctx, `UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	f.must(err)
	for _, mode := range []string{"hold", "ignite"} {
		p := f.preview(srd521.ItemUse, torch.String()+":lamp-"+mode, "")
		if !p.Available {
			t.Fatal(p)
		}
		req, _, err := f.confirmWith(p)
		f.must(err)
		_, err = f.replayEngine().ConfirmAction(ctx, f.campaign, req)
		f.must(err)
	}
	light := func(now int) *game.LightEmitter {
		_, pc, err := game.ReadActionSnapshot(ctx, testPool, f.campaign, f.actor, testUserID, false)
		f.must(err)
		e, err := game.ReadCarriedIllumination(ctx, testPool, f.campaign, pc, now, false)
		f.must(err)
		return e
	}
	now := f.zero().clock
	before := light(now)
	if before == nil || before.ItemID != torch.String() || !itemEquipped(t, torch) {
		t.Fatal(before)
	}
	r := fallReceipt(t, f.dropByFall("u1")).ZeroHP
	if r == nil || r.Condition == nil || !slices.Equal(r.Condition.Dropped, []string{torch.String()}) || itemEquipped(t, torch) {
		t.Fatal(r)
	}
	_, _, err = f.confirmWith(f.preview(srd521.DeathSave, "", ""), 20)
	f.must(err)
	if f.zero().hp != 1 {
		t.Fatal("recovery failed")
	}
	// Edda retains dropped equipment in inventory. Move the recovered actor
	// to a second fixture location without writing the item or its fuel.
	_, err = testPool.Exec(ctx, `WITH dest AS (INSERT INTO locations(campaign_id,name) VALUES($1,'Road') RETURNING id) UPDATE player_characters SET current_location_id=dest.id FROM dest WHERE player_characters.id=$2`, f.campaign, f.actor)
	f.must(err)
	if after := light(now + 3599); after == nil || after.EffectID != before.EffectID || itemEquipped(t, torch) || light(now+3600) != nil {
		t.Fatal(after)
	}
}
