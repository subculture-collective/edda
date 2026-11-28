//go:build integration

package handlers_test

import (
	"context"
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

// An equipped item that is neither a weapon, a Shield nor armor may be held
// (a torch) or worn (an amulet). Edda cannot tell, so it stays equipped and
// the receipt names it for the GM; dropping to 0 HP still makes the character
// Unconscious. Before, the whole damage confirmation failed.
func TestIntegrationUnconsciousKeepsUnclassifiedItems(t *testing.T) {
	for _, repair := range []bool{false, true} {
		t.Run(map[bool]string{false: "damage", true: "repair"}[repair], func(t *testing.T) {
			f := newZeroFixture(t)
			torch := equipItem(t, f.campaign, f.actor, "Torch", "misc", `{"srd521_id":"torch"}`)
			charm := equipItem(t, f.campaign, f.actor, "Lucky Charm", "quest", `{}`)
			want := []string{torch.String(), charm.String()}
			slices.Sort(want)
			zero := becomeUnconscious(t, f, repair, func(options string) {
				if !strings.Contains(options, "Lucky Charm and Torch stay equipped") {
					t.Fatalf("repair preview: %s", options)
				}
			})
			if zero == nil || zero.Condition == nil || !zero.Condition.After.Unconscious {
				t.Fatalf("receipt: %+v", zero)
			}
			if got := slices.Sorted(slices.Values(zero.Condition.Unclassified)); !slices.Equal(got, want) {
				t.Fatalf("unclassified %v, want %v", got, want)
			}
			if !slices.Equal(zero.Condition.Dropped, []string{f.weapon.String()}) || !strings.Contains(zero.Reason, "Lucky Charm and Torch stay equipped") {
				t.Fatalf("receipt: %+v", zero)
			}
			if itemEquipped(t, f.weapon) || !itemEquipped(t, torch) || !itemEquipped(t, charm) {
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
				if !strings.Contains(options, "drop Longsword and Wooden Shield,") {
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
		{"no Shield", "", false, "drop Longsword,"},
		{"build-only Shield", "", true, "drop Longsword and a Shield,"},
		{"Shield item", "Shield", true, "drop Longsword and Shield,"},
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
			if p := f.preview(srd521.DeathSave, "", ""); !strings.Contains(p.Options[0], "you fall Prone and Concentration ends") {
				t.Fatalf("nothing held: %+v", p)
			}
		})
	}
}
