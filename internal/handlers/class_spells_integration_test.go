//go:build integration

package handlers_test

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// printedList is the class's printed spells that Edda can cast.
func printedList(class string) []srd521.CohortSpell {
	out := []srd521.CohortSpell{}
	for _, listed := range srd521.ClassSpellList(class) {
		if s, ok := srd521.CohortSpellByID(listed.ID); ok {
			out = append(out, s)
		}
	}
	return out
}

// firstLevel is the first class level that can hold a spell of this level.
func firstLevel(class string, spell int) int {
	switch class {
	case "paladin", "ranger":
		return max(1, 4*spell-3)
	case "warlock":
		if spell == 5 {
			return 9
		}
	}
	return max(1, 2*spell-1)
}

// hold gives the character the spells as a record of this class level holds
// them.
func (f *featureTable) hold(class string, level int, spells ...srd521.CohortSpell) {
	f.t.Helper()
	profile := map[string]string{"bard": srd521.BardCastProfile, "cleric": srd521.ClericCastProfile, "druid": srd521.DruidCastProfile, "paladin": srd521.PaladinCastProfile, "ranger": srd521.RangerCastProfile, "sorcerer": srd521.ArcaneCastProfile, "warlock": srd521.WarlockCastProfile, "wizard": srd521.ArcaneCastProfile}[class]
	cantrips, prepared, arcana := []string{}, []string{}, []string{}
	for _, s := range spells {
		switch {
		case s.Level == 0:
			cantrips = append(cantrips, s.ID)
		case class == "warlock" && s.Level > 5:
			arcana = append(arcana, s.ID)
		default:
			prepared = append(prepared, s.ID)
		}
	}
	held := slices.Concat(cantrips, prepared)
	switch class {
	case "wizard":
		held = []string{}
		for _, id := range []string{"acid-splash", "chill-touch", "fire-bolt", "light", "mending"} {
			if len(cantrips) < srd521.WizardCantripCount(level) && !slices.Contains(cantrips, id) {
				cantrips = append(cantrips, id)
			}
		}
		if len(prepared) == 0 {
			prepared = []string{"shield"}
		}
		f.spend(map[string]any{"spellbook": map[string]any{"cantrips": cantrips, "book": prepared, "prepared": prepared}})
	case "warlock":
		// An Arcanum of each lower level comes first.
		if len(arcana) == 1 {
			for _, id := range []string{srd521.CircleOfDeathSpell, srd521.FingerOfDeathSpell, srd521.PowerWordStunSpell} {
				if lower, _ := srd521.CohortSpellByID(id); lower.Level < spells[0].Level {
					arcana = append(arcana, id)
				}
			}
			slices.SortFunc(arcana, func(a, b string) int {
				x, _ := srd521.CohortSpellByID(a)
				y, _ := srd521.CohortSpellByID(b)
				return x.Level - y.Level
			})
		}
		f.spend(map[string]any{"mystic_arcanum": arcana})
	case "ranger":
		// Hunter's Mark is always prepared and never on the saved list.
		held = slices.DeleteFunc(held, func(id string) bool { return id == srd521.HuntersMarkSpell })
	}
	casting := map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{"profile": profile, "isolated_entitlement": true, "spells": held, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(f.t, casting))
}

// castings are the entries that cast the spell in each way its choices allow,
// from the first slot that can.
func castings(class string, level int, s srd521.CohortSpell) []game.ActionIntent {
	slot, arcanum := s.Level, class == "warlock" && s.Level > 5
	if class == "warlock" && s.Level > 0 && !arcanum {
		slot = srd521.PactSlotLevel(level)
	}
	out := []game.ActionIntent{}
	switch {
	case s.ChoiceRequired():
	case arcanum:
		out = append(out, castIntent(s.ID+":"+srd521.CohortArcanum, slot))
	default:
		out = append(out, castIntent(s.ID, slot))
	}
	for _, c := range s.Choices() {
		at := slot
		if c.Slotless {
			at = 0
		}
		out = append(out, castIntent(s.ID+":"+c.ID, at))
	}
	return out
}

// classRefusal matches a refusal that blames the caster's class or level, or a
// record that can't act at all.
var classRefusal = regexp.MustCompile(`(?i)isolated|fixture|qualified|not available to this caster|for this character build|entitled|choose that casting|\b(bard|cleric|druid|paladin|ranger|sorcerer|warlock|wizard)\b`)

func (f *featureTable) refusesForClass(class string, level int, spells []srd521.CohortSpell, hold func(srd521.CohortSpell)) {
	f.t.Helper()
	for _, s := range spells {
		if hold(s); s.ID == srd521.TrueStrikeSpell {
			if p := f.previewIntent(attackIntent(f.equip("dagger", "Dagger"), "true-strike-radiant")); !p.Available && classRefusal.MatchString(p.Reason) {
				f.t.Errorf("level %d True Strike: %s", level, p.Reason)
			}
			continue
		}
		for _, intent := range castings(class, level, s) {
			if p := f.previewIntent(intent); !p.Available && classRefusal.MatchString(p.Reason) {
				f.t.Errorf("level %d %s slot %d: %s", level, intent.EntryID, intent.SlotLevel, p.Reason)
			}
		}
	}
}

// Every class can preview each spell on its printed list, in every way the
// spell can be cast, from the first level that can hold it.
func TestIntegrationEveryClassPreviewsItsPrintedSpells(t *testing.T) {
	for _, class := range []string{"bard", "cleric", "druid", "paladin", "ranger", "sorcerer", "warlock", "wizard"} {
		t.Run(class, func(t *testing.T) {
			levels := map[int][]srd521.CohortSpell{}
			for _, s := range printedList(class) {
				levels[firstLevel(class, s.Level)] = append(levels[firstLevel(class, s.Level)], s)
				levels[20] = append(levels[20], s)
			}
			for _, level := range slices.Sorted(maps.Keys(levels)) {
				f := newResourceTable(t, class, level, 16)
				f.refusesForClass(class, level, levels[level], func(s srd521.CohortSpell) { f.hold(class, level, s) })
			}
		})
	}
}

// A class also holds spells from other lists: Magical Secrets, a Book of
// Shadows, and the Fighting Styles that give cantrips.
func TestIntegrationBorrowedSpellsPreviewForTheirHolder(t *testing.T) {
	borrowed := func(class string, keep func(srd521.CohortSpell) bool, lists ...string) []srd521.CohortSpell {
		out := []srd521.CohortSpell{}
		for _, list := range lists {
			for _, s := range printedList(list) {
				if keep(s) && !srd521.SpellOnClassList(class, s.ID) && !slices.ContainsFunc(out, func(o srd521.CohortSpell) bool { return o.ID == s.ID }) {
					out = append(out, s)
				}
			}
		}
		return out
	}
	cantrip := func(s srd521.CohortSpell) bool { return s.Level == 0 }
	leveled := func(s srd521.CohortSpell) bool { return s.Level > 0 }
	t.Run("Magical Secrets", func(t *testing.T) {
		f := newResourceTable(t, "bard", 20, 16)
		f.refusesForClass("bard", 20, borrowed("bard", leveled, "cleric", "druid", "wizard"), func(s srd521.CohortSpell) { f.hold("bard", 20, s) })
	})
	t.Run("Book of Shadows", func(t *testing.T) {
		f := newResourceTable(t, "warlock", 5, 16)
		book := borrowed("warlock", func(s srd521.CohortSpell) bool { return srd521.TomeSpellKind(s.ID) == "cantrip" }, "bard", "cleric", "druid", "sorcerer", "wizard")
		f.refusesForClass("warlock", 5, book, func(s srd521.CohortSpell) {
			f.hold("warlock", 5)
			cantrips := []string{s.ID}
			for _, other := range book {
				if len(cantrips) < 3 && other.ID != s.ID {
					cantrips = append(cantrips, other.ID)
				}
			}
			f.spend(map[string]any{"invocations": []string{srd521.FeaturePactOfTheTome + ":" + strings.Join(cantrips, ",") + "+alarm,detect-magic"}})
		})
	})
	t.Run("Druidic Warrior", func(t *testing.T) {
		f := newResourceTable(t, "ranger", 2, 16)
		cantrips := borrowed("ranger", cantrip, "druid")
		f.refusesForClass("ranger", 2, cantrips, func(s srd521.CohortSpell) {
			other := cantrips[0]
			if other.ID == s.ID {
				other = cantrips[1]
			}
			f.hold("ranger", 2, s, other)
			f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,druidic_warrior}','true') WHERE id=$1`, f.actor)
		})
	})
}

// Each spell once cast by a single class is confirmed here by another class
// that has it.
func TestIntegrationSpellsConfirmForNewlyAllowedClasses(t *testing.T) {
	yes := true
	type table struct {
		*featureTable
		*testing.T
	}
	// ruled is the spell's own GM ruling; costly adds the component it needs.
	stages := stagedSpells()
	ruled := func(spell string) func(table) { return func(f table) { stages[spell].rule(f.featureTable) } }
	costly := func(spell, item string, worth int) func(table) {
		return func(f table) { ruled(spell)(f); f.component(item, worth) }
	}
	for _, c := range []struct {
		spell, class string
		level        int
		entry        string // after the spell's ID
		slot         int
		stage        func(table)
		foe          bool // the cast takes the foe, not the caster or a point
		faces        []int
		check        func(table, srd521.CohortCastReceipt) bool
	}{
		{srd521.DancingLightsSpell, "bard", 1, ":lights", 0, ruled(srd521.DancingLightsSpell), false, nil, func(_ table, r srd521.CohortCastReceipt) bool { return r.DancingLights != nil && r.After != nil }},
		{srd521.MageHandSpell, "warlock", 1, ":manifest", 0, ruled(srd521.MageHandSpell), false, nil, func(_ table, r srd521.CohortCastReceipt) bool { return r.MageHand != nil }},
		{srd521.MinorIllusionSpell, "bard", 1, ":" + srd521.MinorIllusionSound, 0, ruled(srd521.MinorIllusionSpell), false, nil, nil},
		{srd521.MessageSpell, "druid", 1, "", 0, ruled(srd521.MessageSpell), true, nil, nil},
		{srd521.DisguiseSelfSpell, "bard", 1, "", 1, ruled(srd521.DisguiseSelfSpell), false, nil, nil},
		{srd521.SilentImageSpell, "wizard", 1, "", 1, ruled(srd521.SilentImageSpell), false, nil, func(f table, r srd521.CohortCastReceipt) bool {
			p := f.previewIntent(game.ActionIntent{Kind: srd521.EndConcentration})
			return r.After != nil && p.Available
		}},
		{srd521.EnthrallSpell, "bard", 3, "", 2, func(f table) { f.watcher() }, false, []int{1}, func(_ table, r srd521.CohortCastReceipt) bool {
			return len(r.EnthrallSaves) == 1 && !r.EnthrallSaves[0].Success
		}},
		{srd521.FlamingSphereSpell, "druid", 5, "", 3, ruled(srd521.FlamingSphereSpell), false, nil, func(_ table, r srd521.CohortCastReceipt) bool { return r.FlamingSphere != nil }},
		{srd521.ConjureAnimalsSpell, "druid", 5, "", 3, ruled(srd521.ConjureAnimalsSpell), false, nil, func(_ table, r srd521.CohortCastReceipt) bool { return r.ConjureAnimals != nil }},
		{srd521.SendingSpell, "cleric", 5, "", 3, ruled(srd521.SendingSpell), true, nil, nil},
		{srd521.MajorImageSpell, "warlock", 5, "", 3, ruled(srd521.MajorImageSpell), false, nil, func(f table, r srd521.CohortCastReceipt) bool {
			p := f.previewIntent(game.ActionIntent{Kind: srd521.EndConcentration})
			return r.After != nil && p.Available
		}},
		{srd521.DimensionDoorSpell, "warlock", 7, "", 4, ruled(srd521.DimensionDoorSpell), false, nil, func(f table, _ srd521.CohortCastReceipt) bool {
			return f.number(`SELECT count(*) FROM player_characters p JOIN locations l ON l.id=p.current_location_id WHERE p.id=$1 AND l.name='Mapped point'`, f.actor) == 1
		}},
		{srd521.SeemingSpell, "bard", 9, "", 5, ruled(srd521.SeemingSpell), false, nil, nil},
		{srd521.TeleportCircleSpell, "warlock", 9, "", 5, costly(srd521.TeleportCircleSpell, srd521.TeleportCircleInk, 50), false, nil, nil},
		{srd521.SummonDragonSpell, "wizard", 9, ":cold-fire", 5, costly(srd521.SummonDragonSpell, srd521.SummonDragonComponentID, 500), false, nil, nil},
		{srd521.ResilientSphereSpell, "bard", 10, "", 4, func(f table) {
			f.spellRuled(f.target)
			f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,size}','"large"') WHERE id=$1`, f.target)
		}, true, []int{1}, nil},
		{srd521.EyebiteSpell, "warlock", 11, ":asleep", 6, func(f table) {
			f.spellRuled(f.target)
			f.act(combat.EncounterStart, "", f.target, 18, 1)
		}, true, []int{3}, func(f table, _ srd521.CohortCastReceipt) bool {
			again := f.cast(srd521.EyebiteSpell+":panicked", 6)
			return f.foe().IsUnconscious() && f.ledger().ArcanumSixSpent == 1 && f.ledger().PactSlotsSpent == 0 && !again.Available && strings.Contains(again.Reason, "Long Rest")
		}},
	} {
		t.Run(c.spell+" "+c.class, func(t *testing.T) {
			f := table{newResourceTable(t, c.class, c.level, 16), t}
			spell, _ := srd521.CohortSpellByID(c.spell)
			f.hold(c.class, c.level, spell)
			c.stage(f)
			p := f.previewIntent(castIntent(c.spell+c.entry, c.slot))
			if !p.Available || len(p.Targets) == 0 {
				t.Fatalf("preview: %s %+v", p.Reason, p.Targets)
			}
			target := p.Targets[0].ID
			if c.foe {
				target = f.target
			}
			request := f.request(p, target)
			if p.MaxTargets > 1 {
				request.TargetID, request.TargetIDs = uuid.Nil, []uuid.UUID{target}
			}
			r := receiptAs[srd521.CohortCastReceipt](t, f.roll(request, c.faces...))
			if r.Spell != c.spell || r.SlotLevel != c.slot || c.check != nil && !c.check(f, r) {
				t.Fatalf("receipt: %+v", r)
			}
		})
	}
	t.Run("true-strike wizard", func(t *testing.T) {
		f := newResourceTable(t, "wizard", 5, 10)
		spell, _ := srd521.CohortSpellByID(srd521.TrueStrikeSpell)
		f.hold("wizard", 5, spell)
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,intelligence}','18') WHERE id=$1`, f.actor)
		f.openFoe()
		f.refused(attackIntent(f.equip("longsword", "Longsword"), "true-strike-radiant"), "proficiency")
		p := f.previewIntent(attackIntent(f.equip("dagger", "Dagger"), "true-strike-radiant"))
		hit := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(p, f.target), 15, 3, 2))
		if p.Modifier.Value != 7 || p.Modifier.Derivation[1].Label != "Wizard simple weapon proficiency" || hit.DamageModifier != 4 || hit.TrueStrike == nil {
			t.Fatalf("Intelligence attack: %+v %+v", p.Modifier, hit)
		}
	})
	// A level 4 image against a level 3 slot needs the caster's own check.
	t.Run("dispel-magic wizard", func(t *testing.T) {
		f := table{newResourceTable(t, "wizard", 7, 10), t}
		dispel, _ := srd521.CohortSpellByID(srd521.DispelMagicLow)
		major, _ := srd521.CohortSpellByID(srd521.MajorImageSpell)
		f.hold("wizard", 7, dispel, major)
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,intelligence}','18') WHERE id=$1`, f.actor)
		e := f.featureEngine()
		f.must(e.SetMajorImageRuling(t.Context(), f.campaign, testUserID, f.actor, f.stageImage("")))
		cast := f.request(f.cast(srd521.MajorImageSpell, 4), f.actor)
		f.roll(cast)
		f.must(e.DeclareDispelDepiction(t.Context(), f.campaign, testUserID, game.DispelDepictionRuling{Actor: f.actor, Source: f.actor, Cast: cast.ActionID, Scene: f.location(), Feet: stageFeet(30), Clear: &yes}))
		p := f.cast(srd521.DispelMagicLow, 3)
		r := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, cast.ActionID), 10))
		if len(r.DispelChecks) != 1 || r.DispelChecks[0].Check.Ability != "intelligence" || r.DispelChecks[0].Check.Total != 14 || len(r.Dispelled) != 1 {
			t.Fatalf("dispel: %+v", r)
		}
	})
}

// Opening a spell to a class does not open another class's way to cast it.
func TestIntegrationClassExtrasStayWithTheirClass(t *testing.T) {
	f := newResourceTable(t, "bard", 20, 16)
	for _, c := range []struct {
		spell, entry string
		slot         int
	}{
		{srd521.DisguiseSelfSpell, ":" + srd521.CohortMaskOfManyFaces, 0},
		{srd521.SilentImageSpell, ":" + srd521.CohortMistyVisions, 0},
		{srd521.SummonDragonSpell, ":free-cold-fire", 0},
		{srd521.SummonDragonSpell, ":free-brief-cold-fire", 0},
		{srd521.EyebiteSpell, ":" + srd521.CohortArcanum, 6},
		{srd521.MajorImageSpell, "+extended-spell", 3},
		{srd521.EnthrallSpell, "+subtle-spell", 2},
	} {
		spell, _ := srd521.CohortSpellByID(c.spell)
		f.hold("bard", 20, spell)
		if p := f.previewIntent(castIntent(c.spell+c.entry, c.slot)); p.Available {
			t.Errorf("a Bard cast %s%s", c.spell, c.entry)
		}
	}
}
