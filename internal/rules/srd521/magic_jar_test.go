package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// jarred is a level 11 Wizard, in its own body and in the one of a host, and the stats of both.
func jarred(t *testing.T, block string, keys map[string]any) (f *featureBuild, own, inHost *CharacterSheet, before, after []byte, host *Host) {
	t.Helper()
	f = resourceBuild(t, "wizard", 11, 10)
	f.build.Features.ArmorClass = 0
	f.build.HitDice = 7
	before = f.statsWith(keys)
	bonus, lowered, err := maximumChanges(before)
	if err != nil {
		t.Fatal(err)
	}
	hp := f.hp + bonus - lowered
	if own, err = Project(before, f.level, hp-5, hp, f.xp); err != nil {
		t.Fatal(err)
	}
	b, err := StatBlockNamed(block)
	if err != nil {
		t.Fatal(err)
	}
	after, host, err = EnterHost(before, Host{CastID: "cast", Creature: "creature", Name: "Bram", Block: b.Slug, MaxHP: b.Monster.HP.Average}, hp-5, hp)
	if err != nil {
		t.Fatal(err)
	}
	if inHost, err = Project(after, f.level, host.MaxHP-2, host.MaxHP, f.xp); err != nil {
		t.Fatal(err)
	}
	return f, own, inHost, before, after, host
}

func TestHostGivesItsBody(t *testing.T) {
	f, own, sheet, _, after, _ := jarred(t, "spy", nil)
	spy, _ := StatBlockNamed("spy")
	for _, name := range abilityNames {
		want := own.Abilities[name].Score
		if slices.Contains(hostAbilities, name) {
			want = spy.Monster.Abilities[abilityKey(name)].Score
		}
		shift := abilityModifier(want) - own.Abilities[name].Modifier.Value
		if a := sheet.Abilities[name]; a.Score != want || a.Modifier.Value != abilityModifier(want) || sheet.Saves[name].Value != own.Saves[name].Value+shift {
			t.Errorf("%s: %d (%+d), save %d", name, a.Score, a.Modifier.Value, sheet.Saves[name].Value)
		}
	}
	if sheet.HP.Value != 25 || sheet.MaxHP.Value != 27 || sheet.WalkingSpeed() != 30 || sheet.ClimbSpeed != 30 {
		t.Errorf("%d of %d Hit Points, Speed %d, Climb Speed %d", sheet.HP.Value, sheet.MaxHP.Value, sheet.WalkingSpeed(), sheet.ClimbSpeed)
	}
	if got := sheet.Defenses["armor-class"].Value; got != 12 {
		t.Errorf("AC %d", got)
	}
	// Its Hit Point Dice are the body's, and everything that goes by level is its own.
	i := slices.IndexFunc(sheet.Resources, func(r Resource) bool { return r.ID == "hit-dice" })
	if r := sheet.Resources[i]; r.Current != 6 || r.Maximum != 6 || !strings.Contains(r.Label, "Bram (d8)") || CharacterLevel(sheet) != 11 || CharacterLevel(own) != 11 {
		t.Errorf("%+v at level %d", r, CharacterLevel(sheet))
	}
	if sheet.Proficiency.Value != own.Proficiency.Value || len(sheet.Resources) != len(own.Resources) || !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == MagicJarSpell+"-host" }) {
		t.Errorf("proficiency %d, resources %+v, capabilities %+v", sheet.Proficiency.Value, sheet.Resources, sheet.Capabilities)
	}
	if b := readBuild(after); b.HitDieSides() != 8 || f.build.HitDieSides() != 6 || b.Armor != "none" {
		t.Errorf("d%d, own d%d, armor %q", b.HitDieSides(), f.build.HitDieSides(), b.Armor)
	}
	if gives, changed, err := SettleItemMaximum(after, f.level, 25, 27, f.xp, 0); gives != 0 || changed != nil || err != nil {
		t.Errorf("items move the host's maximum: %d %+v %v", gives, changed, err)
	}
}

// What a spell or a wound did to the caster's own body waits there, and what
// happens to the host stays with the host.
func TestLeavingAHostRestoresTheBody(t *testing.T) {
	aid := map[string]any{"cast_id": "aid", "caster_id": "c", "bonus": 5, "expires_at": 99999}
	keys := map[string]any{AidKey: aid, ExhaustionKey: exhaustionLevels(2), StudiedKey: []Studied{{Item: "manual-of-gainful-exercise", Raised: 2, Level: 11}, {Item: "tome-of-clear-thought", Raised: 2, Level: 11}}}
	f, own, sheet, before, after, host := jarred(t, "knight", keys)
	if own.Abilities["strength"].Score != 18 || own.Abilities["intelligence"].Score != 12 || sheet.Abilities["strength"].Score != 16 || sheet.Abilities["intelligence"].Score != 12 {
		t.Errorf("Strength %d then %d, Intelligence %d then %d", own.Abilities["strength"].Score, sheet.Abilities["strength"].Score, own.Abilities["intelligence"].Score, sheet.Abilities["intelligence"].Score)
	}
	if own.Exhaustion != 2 || sheet.Exhaustion != 0 || sheet.MaxHP.Value != 52 || host.Own.MaxHP != f.hp+5 || host.Own.BaseHP != f.hp || host.Own.HP != f.hp {
		t.Errorf("Exhaustion %d then %d, maximum %d, left %+v", own.Exhaustion, sheet.Exhaustion, sheet.MaxHP.Value, host.Own)
	}
	// An Aid on the host raises the host's maximum, and is gone with it.
	var stats map[string]json.RawMessage
	if err := json.Unmarshal(after, &stats); err != nil {
		t.Fatal(err)
	}
	stats[AidKey], _ = json.Marshal(aid)
	stats[DeathWardKey] = json.RawMessage(`{"cast_id":"ward"}`)
	aided, _ := json.Marshal(stats)
	if s, err := Project(aided, f.level, 57, 57, f.xp); err != nil || s.MaxHP.Value != 57 {
		t.Fatalf("aided: %v", err)
	}
	back, left, err := LeaveHost(aided, 0)
	if err != nil {
		t.Fatal(err)
	}
	if left.HP != f.hp || left.MaxHP != f.hp+5 {
		t.Errorf("returns to %+v", left)
	}
	var want, got any
	if json.Unmarshal(before, &want) != nil || json.Unmarshal(back, &got) != nil {
		t.Fatal("unreadable stats")
	}
	a, _ := json.Marshal(want)
	b, _ := json.Marshal(got)
	if string(a) != string(b) {
		t.Errorf("before %s\nafter  %s", a, b)
	}
	if _, _, err := LeaveHost(back, 0); err == nil {
		t.Error("the soul left its own body")
	}
	if _, _, err := EnterHost(after, *host, 1, 1); err == nil {
		t.Error("the soul went from one host to another")
	}
}

// Every Humanoid with a stat block can be possessed, with the gear and the Armor Class it has.
func TestHostsAndTheirGear(t *testing.T) {
	blocks, err := StatBlocks()
	if err != nil {
		t.Fatal(err)
	}
	hosts := 0
	for _, b := range blocks {
		if !b.CanHost() {
			continue
		}
		hosts++
		gear, err := b.HostCarries()
		if err != nil || len(gear) != len(b.Monster.Gear) {
			t.Errorf("%s carries %+v: %v", b.Slug, gear, err)
		}
		f, _, _, _, after, host := jarred(t, b.Slug, nil)
		armor, shield := "none", false
		for _, g := range gear {
			if g.Worn && g.ID == "shield" {
				shield = true
			} else if g.Worn {
				armor = g.ID
			}
		}
		stats, err := WearInHost(after, armor, shield)
		if err != nil {
			t.Fatal(err)
		}
		sheet, err := Project(stats, f.level, host.MaxHP, host.MaxHP, f.xp)
		if err != nil {
			t.Errorf("%s: %v", b.Slug, err)
			continue
		}
		// The stat blocks of some are better than their armor, and a Wizard can't use a Shield.
		want := b.Monster.AC - map[string]int{"archmage": 5, "mage": 3, "vampire-familiar": 2, "pirate-captain": 3}[b.Slug]
		if shield {
			want -= 2
		}
		if got := sheet.Defenses["armor-class"].Value; got != want {
			t.Errorf("%s: AC %d, not %d", b.Slug, got, want)
		}
	}
	if hosts < 20 {
		t.Errorf("only %d hosts", hosts)
	}
	b, _ := StatBlockNamed("gladiator")
	gear, _ := b.HostCarries()
	if i := slices.IndexFunc(gear, func(g HostGear) bool { return g.ID == "spear" }); i < 0 || gear[i].Quantity != 3 || gear[i].Worn {
		t.Errorf("a gladiator carries %+v", gear)
	}
}

// A Long Rest in a host gives back the host's Hit Point Dice, and a Short Rest rolls them.
func TestRestsInAHost(t *testing.T) {
	f, _, _, _, after, host := jarred(t, "knight", nil)
	b := readBuild(after)
	b.HitDice = 3
	b.Features.LastLongRest = nil
	sheet, err := f.wearBuild(b, after, 40, host.MaxHP)
	if err != nil {
		t.Fatal(err)
	}
	r, err := FeatureShortRest(b, sheet, HitDiceEntry(1), "a", 0, &attackDice{values: []int{4}})
	if err != nil || r.HPAfter != 47 || b.HitDice != 2 {
		t.Fatalf("a d8 and Constitution +2: %+v, %v", r, err)
	}
	if sheet, err = f.wearBuild(b, after, 47, host.MaxHP); err != nil {
		t.Fatal(err)
	}
	if r, err = FeatureLongRest(b, sheet, "", "b", 100000); err != nil || r.HPAfter != 52 || b.HitDice != 8 {
		t.Fatalf("%+v, %d dice, %v", r, b.HitDice, err)
	}
}

// wearBuild projects the stats with b as their build.
func (f *featureBuild) wearBuild(b *Build, stats []byte, hp, maxHP int) (*CharacterSheet, error) {
	f.t.Helper()
	var envelope map[string]any
	if err := json.Unmarshal(stats, &envelope); err != nil {
		f.t.Fatal(err)
	}
	envelope["srd521"] = b
	raw, err := json.Marshal(envelope)
	if err != nil {
		f.t.Fatal(err)
	}
	return Project(raw, f.level, hp, maxHP, f.xp)
}

func TestMagicJarContract(t *testing.T) {
	s, ok := StorySpellByID(MagicJarSpell)
	if !ok || s.Level != 6 || s.Casting != CastingMinute || s.RangeFeet != 0 || !s.Dispelled || !s.Somatic || s.NoVerbal || !s.Costly || s.Concentration != 0 {
		t.Fatalf("%+v", s)
	}
	if needs := spellComponentNeeds[MagicJarSpell]; len(needs) != 1 || needs[0].gp != 500 || needs[0].count != 1 {
		t.Errorf("components %+v", needs)
	}
	var uses []string
	for _, u := range s.Uses(false) {
		if !u.Slotless || !JarUse(u.ID) || !StoryUse(u.ID) || s.StoryAsks(u.ID) {
			t.Errorf("use %+v", u)
		}
		uses = append(uses, u.ID)
	}
	if strings.Join(uses, " ") != "possess return-to-body return-to-container take-container leave-container" {
		t.Errorf("uses %v", uses)
	}
	if JarResisted([]byte(`{"srd521_magic_jar_resisted":{"me":100}}`), "me", 200) != 86300 || JarResisted([]byte(`{"srd521_magic_jar_resisted":{"me":100}}`), "me", 86500) != 0 || JarResisted([]byte(`{"srd521_magic_jar_resisted":{"me":100}}`), "you", 200) != 0 || JarResisted(nil, "me", 0) != 0 {
		t.Error("a creature that resisted is safe from its caster for 24 hours")
	}
}
