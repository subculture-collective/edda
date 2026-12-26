package srd521

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// wisher is a Human Criminal of a class at level 19 who has taken a feat wherever one was
// offered, starting with the turn-th option, and has spent every use that an ability gives.
type wisher struct {
	featTaker
	keys map[string]any
}

func newWisher(t *testing.T, class string, turn int) *wisher {
	t.Helper()
	const level = 19
	var f *featureBuild
	switch class {
	case "fighter":
		f = fighterAdvancer(t, level)
		f.build.HitDice = level
		f.build.Features.FighterChoices.Replacement, f.build.Features.FighterChoices.NextMastery = "", ""
	case "barbarian":
		f = barbarianAdvancer(t, level)
		f.build.HitDice = level
	case "monk":
		f = classAdvancer(t, class, level)
		f.build.Monk.Subclass, f.build.Monk.WholenessSpent = OpenHand, 2
	default:
		f = resourceBuild(t, class, level, 16)
	}
	switch class {
	case "bard":
		f.build.Features.InspirationSpent = 3
	case "paladin":
		f.build.Features.PaladinStyle, f.build.Features.ArmorClass, f.build.Armor = "defense", 0, "chain-mail"
	case "ranger":
		f.build.Abilities["wisdom"] = 16
		f.build.Features.TirelessSpent, f.build.Features.NaturesVeilSpent = 3, 3
		arcaneCaster(f)
		f.build.Casting.SpellCohort.Profile = RangerCastProfile
		f.build.Casting.SpellCohort.FightingStyle = "archery"
	case "warlock":
		f.build.Features.Subclass, f.build.Features.OwnLuckSpent = FiendPatron, 3
	}
	for _, skill := range []string{"insight", "medicine", "nature", "survival"} {
		if !slices.Contains(f.build.Skills, skill) {
			f.build.Skills = append(f.build.Skills, skill)
		}
	}
	w := &wisher{featTaker: featTaker{f}, keys: map[string]any{
		"species":                        "human",
		"srd521_creation":                map[string]any{"origin": "Human", "background": "Criminal"},
		"srd521_" + class + "_admission": map[string]any{"class": ClassOrigin{Class: class, Species: "human", Background: "criminal", SpeciesSkill: "insight", SkilledFeat: []string{"medicine", "nature", "survival"}}},
	}}
	for i := range classLevelFeatGrants(class, level) {
		options := slices.DeleteFunc(w.offered(), func(entry string) bool { return strings.HasSuffix(entry, "/alert") })
		entry := options[(turn*31+i*17)%len(options)]
		grant, id, _ := strings.Cut(entry, "/")
		switch id {
		case skilledFeat:
			entry += "/" + strings.Join(w.untrained(3), "+")
		case magicInitiateFeat:
			grants := w.sheet().FeatGrants
			offers := grants[slices.IndexFunc(grants, func(g FeatGrantStatus) bool { return g.Grant == grant })].InitiateSpells
			offer := offers[turn%len(offers)]
			entry += "/list=" + offer.List + "+ability=wisdom+cantrips=" + offer.Cantrips[0].ID + "," + offer.Cantrips[1].ID + "+spell=" + offer.Spells[0].ID
		}
		w.take(entry)
	}
	// An older record doesn't save the feat of its background.
	if record := classFeats(&f.build); turn > 0 {
		record.Feats = slices.Insert(record.Feats, 0, SelectedFeat{Grant: "background", Feat: "alert"})
	}
	return w
}

func (w *wisher) stats() []byte { return w.featureBuild.stats(w.keys) }

func (w *wisher) feats() []HeldFeat {
	w.t.Helper()
	held, err := HeldFeats(w.stats(), w.level)
	if err != nil {
		w.t.Fatal(err)
	}
	return held
}

func (w *wisher) learnable() []LearnableFeat {
	w.t.Helper()
	feats, err := LearnableFeats(w.stats(), w.level)
	if err != nil {
		w.t.Fatal(err)
	}
	return feats
}

// choices are some ways to take a feat.
func (f LearnableFeat) choices() []SelectedFeat {
	var out []SelectedFeat
	switch {
	case len(f.Raises) > 0:
		for _, raise := range f.Raises {
			increases, _ := ParseIncreases(raise.ID)
			out = append(out, SelectedFeat{Feat: f.ID, Increases: increases})
		}
	case len(f.Skills) > 0:
		for i := range len(f.Skills) - 2 {
			out = append(out, SelectedFeat{Feat: f.ID, Proficiencies: []string{f.Skills[i].ID, f.Skills[i+1].ID, f.Skills[i+2].ID}})
		}
	case len(f.Lists) > 0:
		for _, l := range f.Lists {
			for i := range len(l.Cantrips) - 1 {
				out = append(out, SelectedFeat{Feat: f.ID, Spells: &MagicInitiateChoice{List: l.List, Ability: "charisma", Cantrips: []string{l.Cantrips[i].ID, l.Cantrips[i+1].ID}, Spell: l.Spells[i%len(l.Spells)].ID}})
			}
		}
	default:
		out = append(out, SelectedFeat{Feat: f.ID})
	}
	return out
}

// learn takes the feat instead of the one of a grant, and gives the character after it.
func (w *wisher) learn(old string, next SelectedFeat) (*wisher, *LearnedFeat) {
	w.t.Helper()
	after, err := LearnFeat(w.stats(), w.level, w.hp, w.hp, w.xp, 0, FeatSwap{Old: old, New: next})
	if err != nil {
		w.t.Fatalf("%s to %+v: %v", old, next, err)
	}
	b := *w.featureBuild
	b.build, b.hp = *readBuild(after.Stats), after.MaxHP
	return &wisher{featTaker: featTaker{&b}, keys: w.keys}, after
}

func (w *wisher) cannot(old string, next SelectedFeat, want string) {
	w.t.Helper()
	if _, err := LearnFeat(w.stats(), w.level, w.hp, w.hp, w.xp, 0, FeatSwap{Old: old, New: next}); err == nil || !strings.Contains(err.Error(), want) {
		w.t.Fatalf("%s to %+v: %v, want %q", old, next, err, want)
	}
}

func (w *wisher) whole() *CharacterSheet {
	w.t.Helper()
	sheet, err := Project(w.stats(), w.level, w.hp, w.hp, w.xp)
	if err != nil {
		w.t.Fatal(err)
	}
	return sheet
}

// Every feat of every class can become every other one that the character is eligible for,
// and the character still works afterwards.
func TestSuddenLearningSwapsEveryFeat(t *testing.T) {
	turns := 0
	for turn, class := range CreationOptions().Classes {
		w := newWisher(t, class.ID, turn%4)
		held, feats := w.feats(), w.learnable()
		if len(held) != len(classLevelFeatGrants(class.ID, w.level))+2+len(heldStyles(&w.build, w.level)) || len(feats) < 8 {
			t.Fatalf("%s: %+v, %+v", class.ID, held, feats)
		}
		for _, old := range held {
			if old.Stays != "" {
				t.Errorf("%s: %+v", class.ID, old)
				continue
			}
			for _, feat := range feats {
				turns++
				choices := feat.choices()
				next := choices[turns*7%len(choices)]
				after, err := LearnFeat(w.stats(), w.level, w.hp, w.hp, w.xp, 0, FeatSwap{Old: old.Grant, New: next})
				switch {
				case next.Feat == old.Feat && err != nil && err.Error() == "Choose another feat than the one that goes.",
					err != nil && strings.HasSuffix(err.Error(), " does not allow those ability score increases."):
					continue
				case err != nil:
					t.Fatalf("%s: %+v to %+v: %v", class.ID, old, next, err)
				}
				now, err := HeldFeats(after.Stats, w.level)
				if err != nil {
					t.Fatal(err)
				}
				i := slices.IndexFunc(now, func(h HeldFeat) bool { return h.Grant == old.Grant })
				if len(now) != len(held) || i < 0 || now[i].Feat != next.Feat || now[i].Wished != w.level {
					t.Fatalf("%s: %+v to %+v: %+v", class.ID, old, next, now)
				}
			}
		}
	}
}

func TestSuddenLearningTakesTheOldFeatAway(t *testing.T) {
	alert, savage := SelectedFeat{Feat: "alert"}, SelectedFeat{Feat: "savage-attacker"}
	for turn := range 2 {
		// The Alert of a Criminal, saved or not.
		w := newWisher(t, "wizard", turn)
		before := w.whole()
		after, learned := w.learn("background", savage)
		sheet := after.whole()
		if !HasFeat(before, "alert") || HasFeat(sheet, "alert") || !HasFeat(sheet, "savage-attacker") {
			t.Fatalf("%+v", sheet.FeatGrants)
		}
		if learned.Text != "You lose Alert with all that it gave you, and have Savage Attacker instead. "+effectOf("savage-attacker") {
			t.Fatal(learned.Text)
		}
		i := slices.IndexFunc(sheet.FeatGrants, func(g FeatGrantStatus) bool { return g.Grant == "background" })
		if g := sheet.FeatGrants[i]; g.Feat != "savage-attacker" || g.Label != "Background origin feat (Criminal), replaced by a Wish" {
			t.Fatalf("%+v", g)
		}
		// It can go again, and the first one come back.
		back, _ := after.learn("background", alert)
		if !HasFeat(back.whole(), "alert") {
			t.Fatal("Alert didn't come back")
		}
	}
	// The skills of a Human's Skilled go with it.
	w := newWisher(t, "wizard", 1)
	after, _ := w.learn("versatile", savage)
	if left := after.build.Skills; !slices.Contains(left, "insight") || slices.Contains(left, "medicine") || slices.Contains(left, "nature") || slices.Contains(left, "survival") {
		t.Fatalf("%v", left)
	}
	if sheet := after.whole(); sheet.Skills["medicine"].Value != sheet.Abilities["wisdom"].Modifier.Value || !HasFeat(sheet, "savage-attacker") {
		t.Fatalf("%+v", sheet.Skills["medicine"])
	}
	// A new body then only changes what the species still gives.
	orc, err := bodyOf("orc", "").Reincarnate(after.stats(), w.level, "orc")
	if err != nil || !slices.Equal(orc.Lost, []string{"insight"}) {
		t.Fatalf("%+v: %v", orc, err)
	}
	human, err := bodyOf("human", "").Reincarnate(orc.Stats, w.level, "human")
	if err != nil || len(human.Gained) != 1 {
		t.Fatalf("%+v: %v", human, err)
	}
}

func effectOf(id string) string {
	f, _ := featByID(id)
	return f.effect
}

// The Fighting Style of a class's own feature is a feat too.
func TestSuddenLearningAndFightingStyles(t *testing.T) {
	strong := SelectedFeat{Feat: "ability-score-improvement", Increases: map[string]int{"wisdom": 2}}
	for class, style := range map[string]string{"fighter": "defense", "paladin": "defense", "ranger": "archery"} {
		w := newWisher(t, class, 1)
		before := w.whole()
		after, _ := w.learn("fighting-style", strong)
		sheet := after.whole()
		if !HasFeat(before, style) || HasFeat(sheet, style) || sheet.Abilities["wisdom"].Score != before.Abilities["wisdom"].Score+2 {
			t.Fatalf("%s: %+v", class, sheet.FeatGrants)
		}
		if lost := before.Defenses["armor-class"].Value - sheet.Defenses["armor-class"].Value; lost != map[bool]int{true: 1}[style == "defense"] {
			t.Errorf("%s: Armor Class falls by %d", class, lost)
		}
		if slices.ContainsFunc(sheet.CreationChoices, func(c CreationChoice) bool { return c.Kind == ChoosePaladinStyle || c.Kind == ChooseRangerStyle }) {
			t.Errorf("%s may choose a style again", class)
		}
		// Another feat can become a style.
		styled, _ := after.learn("background", SelectedFeat{Feat: "defense"})
		if sheet := styled.whole(); !HasFeat(sheet, "defense") || styled.build.Armor != "none" && sheet.Defenses["armor-class"].Value != after.whole().Defenses["armor-class"].Value+1 {
			t.Errorf("%s: no Defense", class)
		}
	}
	w := newWisher(t, "fighter", 1)
	w.cannot("background", SelectedFeat{Feat: "two-weapon-fighting"}, "Two-Weapon Fighting can be taken only once.")
	after, _ := w.learn("additional-fighting-style", SelectedFeat{Feat: "savage-attacker"})
	if sheet := after.whole(); HasFeat(sheet, "two-weapon-fighting") || !HasFeat(sheet, "defense") {
		t.Fatalf("%+v", sheet.FeatGrants)
	}
	newWisher(t, "wizard", 1).cannot("background", SelectedFeat{Feat: "defense"}, "Defense requires the Fighting Style feature.")
}

func TestSuddenLearningRules(t *testing.T) {
	alert := SelectedFeat{Feat: "alert"}
	w := newWisher(t, "wizard", 1)
	w.build.Features.Feats = []SelectedFeat{{Grant: "background", Feat: "alert"}}
	take := func(grant, feat string, increases map[string]int, proficiencies ...string) {
		t.Helper()
		if err := SaveClassFeat(&w.build, SelectedFeat{Grant: grant, Feat: feat, Increases: increases, Proficiencies: proficiencies}); err != nil {
			t.Fatal(err)
		}
	}
	w.build.Abilities = map[string]int{"strength": 12, "dexterity": 10, "constitution": 14, "intelligence": 17, "wisdom": 10, "charisma": 10}
	w.build.Skills = []string{"arcana", "history", "insight", "medicine", "nature", "survival"}
	take("level-4", "ability-score-improvement", map[string]int{"strength": 1, "constitution": 1})
	take("level-8", "grappler", map[string]int{"dexterity": 1})
	take("level-12", "skilled", nil, "investigation", "perception", "deception")
	take("level-16", "ability-score-improvement", map[string]int{"constitution": 1, "wisdom": 1})
	w.build.Expertise = []string{"investigation"}
	w.hp = resourceHP("wizard", w.level) + 19 // The Constitution is 16 now.
	stays := map[string]string{}
	for _, h := range w.feats() {
		stays[h.Grant] = h.Stays
	}
	want := map[string]string{"versatile": "", "background": "", "level-4": "Another feat needs Ability Score Improvement: Grappler requires Strength or Dexterity 13.",
		"level-8": "", "level-12": "Your Expertise in Investigation needs Skilled.", "level-16": ""}
	if !maps.Equal(stays, want) {
		t.Fatalf("%v", stays)
	}
	w.cannot("level-4", SelectedFeat{Feat: "savage-attacker"}, "Another feat needs Ability Score Improvement")
	w.cannot("level-12", SelectedFeat{Feat: "savage-attacker"}, "Your Expertise in Investigation needs Skilled.")
	w.cannot("level-16", alert, "Alert can be taken only once.")
	w.cannot("level-16", SelectedFeat{Feat: "ability-score-improvement", Increases: map[string]int{"wisdom": 2}}, "Choose another feat than the one that goes.")
	w.cannot("level-19", alert, "You don't have the feat that goes any more.")
	w.cannot("level-16", SelectedFeat{Feat: "skilled", Proficiencies: []string{"arcana", "religion", "athletics"}}, "You are already proficient in Arcana")
	w.cannot("level-16", SelectedFeat{Feat: "boon-of-fate"}, "Boon of Fate does not allow those ability score increases.")
	w.whole()
	// Losing the Constitution takes a Hit Point for every level.
	_, learned := w.learn("level-16", SelectedFeat{Feat: "savage-attacker"})
	if learned.MaxHP != w.hp-19 || !strings.HasSuffix(learned.Text, "Constitution 16 to 15, Wisdom 11 to 10, Hit Point maximum "+fmt.Sprintf("%d to %d.", w.hp, w.hp-19)) {
		t.Fatalf("%+v", learned)
	}
	// An Amulet of Health sets the Constitution to 19, whatever the feats give.
	const gives = 19
	worn := withKey(t, w.featureBuild.statsWith(w.keys, magicRecord(t, AmuletOfHealthID, "standard", "", true)), ItemHitPointsKey, gives)
	amulet, err := LearnFeat(worn, w.level, w.hp+gives, w.hp+gives, w.xp, 0, FeatSwap{Old: "level-16", New: SelectedFeat{Feat: "savage-attacker"}})
	if err != nil || amulet.MaxHP != w.hp+gives || amulet.HP != w.hp+gives {
		t.Fatalf("%+v: %v", amulet, err)
	}
	// Nothing of this reaches a body that isn't the character's own.
	if _, err := LearnFeat(withKey(t, w.stats(), AstralFormKey, map[string]any{}), w.level, w.hp, w.hp, w.xp, 0, FeatSwap{Old: "level-16", New: SelectedFeat{Feat: "savage-attacker"}}); err == nil || !strings.Contains(err.Error(), "This is your astral form.") {
		t.Error(err)
	}
}

// The level of the Wish is the one that Magic Initiate counts from, and a Fighter who
// gains a level can't change a style that a Wish replaced.
func TestLevelsAfterSuddenLearning(t *testing.T) {
	for _, class := range CreationOptions().Classes {
		w := newWisher(t, class.ID, 1)
		if slices.ContainsFunc(w.feats(), func(h HeldFeat) bool { return h.Feat == magicInitiateFeat }) {
			w = newWisher(t, class.ID, 2)
		}
		feats := w.learnable()
		next := feats[slices.IndexFunc(feats, func(f LearnableFeat) bool { return f.ID == magicInitiateFeat })].choices()[1]
		after, _ := w.learn("background", next)
		sheet := after.whole()
		// The builds of the other casters here have no Spellcasting of their own.
		if caster := slices.Contains(spellcastingClasses, class.ID) || class.ID == "warlock"; !caster && (sheet.Spellcasting == nil || spellNamed(sheet, next.Spells.Spell) == nil) {
			t.Fatalf("%s can't cast %s", class.ID, next.Spells.Spell)
		}
		i := slices.IndexFunc(savedFeats(&after.build), func(t SelectedFeat) bool { return t.Grant == "background" })
		if reason := initiateReplaceReason(savedFeats(&after.build)[i], 19); !strings.Contains(reason, "only when you gain a new level") {
			t.Errorf("%s: %q", class.ID, reason)
		}
		if reason := initiateReplaceReason(savedFeats(&after.build)[i], 20); reason != "" {
			t.Errorf("%s: %q", class.ID, reason)
		}
		// Without the feat, the character casts only what the class casts.
		gone, _ := after.learn("background", SelectedFeat{Feat: "alert"})
		if s := gone.whole(); s.Spellcasting != nil && spellNamed(s, next.Spells.Spell) != nil && spellNamed(w.whole(), next.Spells.Spell) == nil {
			t.Errorf("%s still casts %s", class.ID, next.Spells.Spell)
		}
	}
	w := newWisher(t, "fighter", 1)
	after, _ := w.learn("fighting-style", SelectedFeat{Feat: "savage-attacker"})
	b := &after.build
	c := *b.Features.FighterChoices
	c.Replacement = "archery"
	if reason := wishedStyleReason(b, &c); reason != "A Wish replaced your Fighting Style feat, so there is none to change. Keep it as it is." {
		t.Fatal(reason)
	}
	styled, _ := w.learn("background", SelectedFeat{Feat: "archery"})
	if reason := wishedStyleReason(&styled.build, &c); reason != "You already have Archery, which can be taken only once." {
		t.Fatal(reason)
	}
	if c.Replacement = ""; wishedStyleReason(b, &c) != "" {
		t.Fatal("keeping the style is refused")
	}
}

func withKey(t *testing.T, stats []byte, key string, value any) []byte {
	t.Helper()
	var saved map[string]any
	if err := json.Unmarshal(stats, &saved); err != nil {
		t.Fatal(err)
	}
	saved[key] = value
	out, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
