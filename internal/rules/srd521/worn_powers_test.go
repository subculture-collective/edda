package srd521

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// #2357 I29, I34, I38: when a worn item's lasting effect can start, what it is
// while it is live, and what ends it.
func TestWornPowers(t *testing.T) {
	f := resourceBuild(t, "fighter", 5, 10)
	const now = 1000
	sheet, down := f.sheet(), f.sheet()
	down.HP.Value = 0
	record := func(family string, keys map[string]any) ItemRecord {
		t.Helper()
		all := map[string]any{}
		_ = json.Unmarshal(magicRecord(t, family, "standard", "", true), &all)
		for k, v := range keys {
			all[k] = v
		}
		raw, _ := json.Marshal(all)
		r, ok := DecodeItemRecord("item-0", raw, true, false)
		if !ok {
			t.Fatal(family)
		}
		r.Worn = true
		return r
	}
	// wearing is the character with the item on and an effect of it from now.
	wearing := func(family string, attuned bool) []byte {
		t.Helper()
		power, ok := WornPowerOf(family)
		if !ok || power.Name != ItemLabel(family) || ItemActivation(family) != ActionMagic {
			t.Fatalf("%s: %+v", family, power)
		}
		var stats map[string]any
		_ = json.Unmarshal(f.wearingStats(magicRecord(t, family, "standard", "", attuned)), &stats)
		stats[PotionsKey] = []PotionEffect{power.Start(uuid.NewString(), ItemRecord{ItemFacts: ItemFacts{Instance: "item-0"}}, now, false)}
		raw, _ := json.Marshal(stats)
		return raw
	}

	for family, want := range map[string]struct {
		feet, lasts, charges int
		says                 string
	}{
		WingedBootsID:         {30, 3600, 4, "a Fly Speed of 30 feet, until its hour is over"},
		WingsOfFlyingID:       {60, 3600, 0, "until you end it with a Magic action"},
		CloakOfInvisibilityID: {0, 3600, 3, "Invisible, until you end it, which takes no action"},
		RingOfInvisibilityID:  {0, math.MaxInt32 - now, 0, "Invisible, until you end it with a Bonus Action"},
	} {
		power, _ := WornPowerOf(family)
		stats := wearing(family, true)
		live := LiveWornPower(stats, "item-0", now)
		if power.Feet != want.feet || live == nil || live.ExpiresAt-now != want.lasts || MaxCharges(family) != want.charges || LiveWornPower(stats, "item-1", now) != nil || LiveWornPower(stats, "item-0", now+want.lasts) != nil {
			t.Errorf("%s: %+v, live %+v, %d charges", family, power, live, MaxCharges(family))
		}
		on, err := Project(stats, f.level, f.hp, f.hp, f.xp)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(on.Capabilities, func(c Capability) bool {
			return c.ID == "worn-power:"+family && strings.Contains(c.Label, want.says) && c.SourceID == power.Source()
		}) {
			t.Errorf("%s: the sheet says %+v", family, on.Capabilities)
		}
		if ended := EndedWornPowers(stats, now, false); len(ended) != 0 {
			t.Errorf("%s ended while it is worn: %+v", family, ended)
		}
		if ended := EndedWornPowers(wearing(family, false), now, false); len(ended) != 1 {
			t.Errorf("%s goes on without the attunement", family)
		}
	}

	stats := wearing(WingsOfFlyingID, true)
	idle := f.wearingStats(magicRecord(t, WingsOfFlyingID, "standard", "", true))
	unattuned, off := record(WingsOfFlyingID, nil), record(WingsOfFlyingID, nil)
	unattuned.Attuned, off.Worn = false, false
	for name, tc := range map[string]struct {
		sheet *CharacterSheet
		stats []byte
		item  ItemRecord
		want  string
	}{
		"ready":                 {sheet, idle, record(WingsOfFlyingID, nil), ""},
		"ready again":           {sheet, idle, record(WingsOfFlyingID, map[string]any{ItemReadyKey: now}), ""},
		"resting":               {sheet, idle, record(WingsOfFlyingID, map[string]any{ItemReadyKey: now + 3601}), "at most 2 more hours"},
		"live, so it can end":   {sheet, stats, record(WingsOfFlyingID, map[string]any{ItemReadyKey: now + 7200}), ""},
		"no charges":            {sheet, idle, record(WingedBootsID, map[string]any{ItemChargesKey: 0}), "no charges left"},
		"a live cloak, no more": {sheet, wearing(CloakOfInvisibilityID, true), record(CloakOfInvisibilityID, map[string]any{ItemChargesKey: 0}), ""},
		"not attuned":           {sheet, idle, unattuned, "Attune"},
		"not worn":              {sheet, idle, off, "Put on"},
		"at 0":                  {down, idle, record(WingsOfFlyingID, nil), "at least 1 Hit Point"},
		"another item":          {sheet, idle, record(PeriaptOfHealthID, nil), "not an item"},
	} {
		if got := WornPowerReason(tc.sheet, tc.stats, tc.item, now); (got == "") != (tc.want == "") || !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q", name, got)
		}
	}

	// A record nobody could have saved is refused, not read as a potion.
	broken, _ := json.Marshal(map[string]any{PotionsKey: []PotionEffect{{ID: uuid.NewString(), Potion: PotionOfFlyingID, Item: "item-0", Spell: FlySpell, StartedAt: 1, ExpiresAt: 2}}})
	if _, err := DecodePotionEffects(broken); err == nil {
		t.Error("a potion read as a worn item")
	}
}

// A Wild Shape form ends what a worn item did, because the item merges into it.
func TestWornPowersEndInWildShape(t *testing.T) {
	f := resourceBuild(t, "druid", 5, 10)
	power, _ := WornPowerOf(RingOfInvisibilityID)
	item := magicRecord(t, RingOfInvisibilityID, "standard", "", true)
	stats := func() []byte {
		var all map[string]any
		_ = json.Unmarshal(f.wearingStats(item), &all)
		all[PotionsKey] = []PotionEffect{power.Start(uuid.NewString(), ItemRecord{ItemFacts: ItemFacts{Instance: "item-0"}}, 10, false)}
		raw, _ := json.Marshal(all)
		return raw
	}
	if ended := EndedWornPowers(stats(), 20, false); len(ended) != 0 {
		t.Fatalf("ended: %+v", ended)
	}
	f.build.Features.KnownForms = []string{"wolf"}
	f.build.Features.WildShape = &WildShapeState{Form: "wolf", Revision: beastRevision(t, "wolf"), StartedAt: 15, Until: 7215, Equipment: EquipmentMerge}
	record, _ := DecodeItemRecord("item-0", item, true, false)
	record.Worn = true
	if ended := EndedWornPowers(stats(), 20, false); len(ended) != 1 || !strings.Contains(WornPowerReason(f.sheet(), stats(), record, 20), "merged") {
		t.Fatalf("in the form: %+v", ended)
	}
}
