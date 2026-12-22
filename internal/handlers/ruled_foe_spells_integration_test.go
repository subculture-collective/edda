//go:build integration

package handlers_test

import (
	"context"
	"os"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// d20Dice rolls one face on every d20 and the highest face on every other die.
type d20Dice int

func (d d20Dice) Intn(n int) int {
	if n == 20 {
		return int(d) - 1
	}
	return n - 1
}

// confirm confirms request with every d20 showing face.
func (f ruledTable) confirm(request engine.PreparedAction, face int) *engine.TurnResult {
	f.t.Helper()
	e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(d20Dice(face)))
	f.must(err)
	result, err := e.ConfirmAction(context.Background(), f.campaign, request)
	f.must(err)
	return result
}

// cast previews a spell on the only target it offers that is npc, then
// confirms it with every d20 showing face.
func (f ruledTable) cast(spell string, slot int, npc uuid.UUID, face int) *engine.TurnResult {
	f.t.Helper()
	p := f.previewIntent(castIntent(spell, slot))
	return f.confirm(f.request(p, npc), face)
}

// ruled replaces the table's fixture creatures with disclosed, admitted ones
// of one stat block, 30 feet away, and returns them in order.
func (f ruledTable) ruled(slug string, feet int, names ...string) []uuid.UUID {
	f.t.Helper()
	f.exec(`DELETE FROM npcs WHERE campaign_id=$1`, f.campaign)
	ids := make([]uuid.UUID, len(names))
	for i, name := range names {
		ids[i] = f.creature(name)
		f.disclose(name)
		f.admit(slug, ids[i], feet, "none")
	}
	return ids
}

// fight starts an encounter with npc without naming a weapon. Every d20 shows
// 2, so a foe that wins Initiative misses its attacks.
func (f ruledTable) fight(npc uuid.UUID) {
	f.t.Helper()
	f.confirm(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart}), npc), 2)
	if enc := f.encounter(); !enc.Active().Player {
		f.t.Fatalf("the foe starts: %+v", enc.Actors)
	}
}

func (f ruledTable) hp(npc uuid.UUID) int {
	f.t.Helper()
	return f.number(`SELECT hp FROM npcs WHERE id=$1`, npc)
}

// area previews an area spell and confirms it on the one target it offers,
// which stands for the whole area.
func (f ruledTable) area(spell string, slot int) engine.PreparedAction {
	f.t.Helper()
	p := f.previewIntent(castIntent(spell, slot))
	if len(p.Targets) != 1 {
		f.t.Fatalf("area preview: %+v", p)
	}
	return f.request(p, p.Targets[0].ID)
}

// casterTable is a level 3 caster of class who knows the two spells.
func casterTable(t *testing.T, class string, spells ...string) ruledTable {
	t.Helper()
	switch class {
	case "wizard":
		f := newResourceTable(t, "wizard", 3, 10)
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,intelligence}','16') WHERE id=$1`, f.actor)
		f.spend(map[string]any{"spellbook": map[string]any{"cantrips": []string{"fire-bolt", "acid-splash", "chill-touch"}, "book": []string{"magic-missile", "shield", "sleep", spells[1]}, "prepared": []string{"magic-missile", spells[1]}}})
		f.entitleCasting([]string{}, nil)
		return ruledTable{f}
	case "sorcerer":
		f := newResourceTable(t, "sorcerer", 3, 16)
		f.entitleCasting(spells, nil)
		return ruledTable{f}
	case "bard":
		return ruledTable{newBardCastTable(t, 3, nil, spells...)}
	case "cleric":
		f := newClericTable(t, 3, map[string]any{}, spells...)
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,wisdom}','16') WHERE id=$1`, f.actor)
		return ruledTable{f}
	case "druid":
		f := newDruidChoiceTable(t, 3, map[string]any{}, spells...)
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,wisdom}','16') WHERE id=$1`, f.actor)
		return ruledTable{f}
	}
	return ruledTable{newWarlockTable(t, 3, map[string]any{}, spells...)}
}

// Every caster class hits a ruled foe with a spell attack and makes it fail a
// saving throw, with only the ruling and the stat block stating its facts.
func TestIntegrationRuledFoeSpellsByCasterClass(t *testing.T) {
	for _, c := range []struct {
		class, attack, save  string
		attackSlot, saveSlot int
	}{
		{"wizard", "fire-bolt", "mind-spike", 0, 2},
		{"sorcerer", "fire-bolt", "hold-person", 0, 2},
		{"bard", "starry-wisp", "vicious-mockery", 0, 0},
		{"cleric", "guiding-bolt", "sacred-flame", 1, 0},
		{"druid", "starry-wisp", "hold-person", 0, 2},
		{"warlock", "eldritch-blast", "mind-spike", 0, 2},
	} {
		// Hold Person needs a Humanoid; the other spells meet a tougher Wight.
		slug := "wight"
		if c.save == "hold-person" {
			slug = "bandit"
		}
		cast := func(t *testing.T, spell string, slot, face int) (ruledTable, uuid.UUID, int, string) {
			t.Helper()
			f := casterTable(t, c.class, c.attack, c.save)
			foe := f.ruled(slug, 30, "Zealot")[0]
			f.fight(foe)
			full := f.hp(foe)
			result := f.confirm(f.request(f.previewIntent(castIntent(spell, slot)), foe), face)
			if f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND properties ?| ARRAY['srd521_target','srd521_spell_target','srd521_spell_defense']`, foe) != 0 {
				t.Fatal("the cast wrote a ruling on the creature")
			}
			return f, foe, full, result.Narrative
		}
		t.Run(c.class+" attack", func(t *testing.T) {
			f, foe, full, narrative := cast(t, c.attack, c.attackSlot, 18)
			if f.hp(foe) >= full {
				t.Fatalf("%s dealt no damage: %s", c.attack, narrative)
			}
		})
		t.Run(c.class+" save", func(t *testing.T) {
			f, foe, full, narrative := cast(t, c.save, c.saveSlot, 2)
			switch c.save {
			case "hold-person":
				if a := f.foe(); a.ID != foe || !a.HasFromSource(srd521.ConditionParalyzed, srd521.HoldPersonSource) {
					t.Fatalf("%s: %s %+v", c.save, narrative, a.Conditions)
				}
			default:
				if f.hp(foe) >= full {
					t.Fatalf("%s dealt no damage: %s", c.save, narrative)
				}
			}
		})
	}
}

// A spell that drops a ruled foe defeats it and awards its XP once.
func TestIntegrationRuledFoeDefeatedBySpell(t *testing.T) {
	f := casterTable(t, "cleric", "guiding-bolt")
	foe := f.ruled("bandit", 30, "Thug")[0]
	f.fight(foe)
	before := f.number(`SELECT experience FROM player_characters WHERE id=$1`, f.actor)
	request := f.request(f.previewIntent(castIntent("guiding-bolt", 1)), foe)
	result := f.confirm(request, 18)
	earned := func() int {
		return f.number(`SELECT experience FROM player_characters WHERE id=$1`, f.actor) - before
	}
	if f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND NOT alive AND hp=0`, foe) != 1 || f.encounter().Status != "completed" || earned() != 25 {
		t.Fatalf("defeat: %d XP, %s", earned(), result.Narrative)
	}
	f.confirm(request, 18)
	if earned() != 25 {
		t.Fatalf("replay awarded %d XP", earned())
	}
}

// With only distances ruled, an area that could reach two creatures needs the
// caster's area ruling; with it, one casting reaches both ruled foes.
func TestIntegrationRuledFoesInOneArea(t *testing.T) {
	f := casterTable(t, "sorcerer", "burning-hands")
	foes := f.ruled("bandit", 5, "First", "Second")
	f.fight(foes[0])
	f.refused(castIntent("burning-hands", 1), "not its direction or how far the creatures are from each other")

	ruling := map[string]any{"burning-hands": map[string]any{"profile": "spell-area-v1", "location_id": f.location(), "hidden": false, "distance_feet": 0, "clear_path": true, "size_feet": 15, "creature_ids": foes, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, ruling))
	full := f.hp(foes[0])
	result := f.confirm(f.area("burning-hands", 1), 2)
	for _, foe := range foes {
		if f.hp(foe) >= full {
			t.Fatalf("not burned: %s", result.Narrative)
		}
	}
}

// Without an area ruling, the only creature in reach stands in the area.
func TestIntegrationRuledFoeAloneInAnArea(t *testing.T) {
	f := casterTable(t, "sorcerer", "burning-hands")
	foe := f.ruled("bandit", 5, "First")[0]
	f.fight(foe)
	full := f.hp(foe)
	result := f.confirm(f.area("burning-hands", 1), 2)
	if f.hp(foe) >= full {
		t.Fatalf("not burned: %s", result.Narrative)
	}
}

// Each class attacks a ruled foe with a weapon it trains with, and in another
// fight strikes it unarmed.
func TestIntegrationRuledFoeWeaponsByClass(t *testing.T) {
	for _, c := range []struct{ class, weapon string }{
		{"wizard", "quarterstaff"},
		{"sorcerer", "dagger"},
		{"bard", "dagger"},
		{"druid", "quarterstaff"},
		{"cleric", "mace"},
		{"rogue", "shortsword"},
		{"warlock", "mace"},
		{"monk", "shortsword"},
	} {
		table := func(t *testing.T) *featureTable {
			t.Helper()
			switch c.class {
			case "monk":
				return newMonkTable(t, 3, 900)
			case "bard":
				// A Bard's and a Sorcerer's training are read with their spells.
				return newBardCastTable(t, 3, map[string]any{"bard_instruments": []string{"lute", "lyre", "viol"}}, "vicious-mockery")
			}
			f := newResourceTable(t, c.class, 3, 16)
			switch c.class {
			case "sorcerer":
				f.spend(map[string]any{"sorcerer_training": true})
				f.entitleCasting([]string{"fire-bolt"}, nil)
			case "wizard":
				f.spend(map[string]any{"wizard_training": true})
			}
			return f
		}
		fight := func(t *testing.T) (ruledTable, uuid.UUID, uuid.UUID) {
			t.Helper()
			f := ruledTable{table(t)}
			foe := f.ruled("wight", 5, "Zealot")[0]
			weapon := f.equip(c.weapon, c.weapon)
			f.confirm(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart, EntryID: weapon.String()}), foe), 2)
			return f, foe, weapon
		}
		t.Run(c.class+" weapon", func(t *testing.T) {
			f, foe, weapon := fight(t)
			full := f.hp(foe)
			f.confirm(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: weapon.String()}), foe), 18)
			if f.hp(foe) >= full {
				t.Fatal("the weapon dealt no damage")
			}
		})
		t.Run(c.class+" unarmed", func(t *testing.T) {
			f, foe, _ := fight(t)
			full := f.hp(foe)
			result := f.confirm(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedDamage}), foe), 18)
			if f.hp(foe) >= full {
				t.Fatalf("the Unarmed Strike dealt no damage: %s", result.Narrative)
			}
		})
	}
}

// A ruled foe inside Spirit Guardians saves with its stat block's Wisdom.
func TestIntegrationRuledFoeSavesAgainstSpiritGuardians(t *testing.T) {
	f := ruledTable{newResourceTable(t, "cleric", 5, 10)}
	stats, err := os.ReadFile("../rules/srd521/testdata/cleric5_spirit_guardians.json")
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=$2 WHERE id=$1`, f.actor, stats)
	foe := f.ruled("bandit", 10, "Thug")[0]
	f.fight(foe)
	full := f.hp(foe)
	p := f.previewIntent(castIntent(srd521.SpiritGuardians, 3))
	f.confirm(f.request(p, uuid.Nil), 2)
	end := f.confirm(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 2)
	if f.hp(foe) >= full {
		t.Fatalf("the Bandit never saved: %s", end.Narrative)
	}
}

// The terminal starts a fight and ends a turn for a character who is no
// Champion. A level 1 Fighter needs a weapon to start one and gets the
// equipped weapon.
func TestIntegrationTerminalFightWithARuledFoe(t *testing.T) {
	ctx := context.Background()
	f := ruledTable{&featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}}
	foe := f.ruled("bandit", 5, "Thug")[0]
	preview := func(kind string) *game.ActionPreview {
		t.Helper()
		p, err := f.rulings().PreviewFight(ctx, f.campaign, kind, "")
		f.must(err)
		return p
	}
	start := preview(combat.EncounterStart)
	if start.Intent.EntryID != f.weapon.String() {
		t.Fatalf("start: %+v", start)
	}
	f.confirm(f.request(start, foe), 2)
	f.confirm(f.request(preview(combat.EncounterEndTurn), uuid.Nil), 2)
	if enc := f.encounter(); enc.Status != "active" || !enc.Active().Player {
		t.Fatalf("after ending the turn: %+v", enc.Actors)
	}
}
