package srd521

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// sidesDice records the sides of each die. A d20 shows 10 and any other die 1.
type sidesDice []int

func (d *sidesDice) Intn(n int) int {
	*d = append(*d, n)
	if n == 20 {
		return 9
	}
	return 0
}

// objectBySize is a row of a table in the source of Animate Objects.
type objectBySize struct {
	Size      string `json:"size"`
	Count     int    `json:"count"`
	DiceCount int    `json:"dice_count"`
	DieSides  int    `json:"die_sides"`
	Bonus     int    `json:"bonus"`
	Modifier  bool   `json:"add_spellcasting_modifier"`
}

// animateObjectsSource is what the complete source record of the spell says of the
// objects and their stat block.
type animateObjectsSource struct {
	SizeCosts    []objectBySize `json:"size_costs"`
	SlotDamage   []objectBySize `json:"slot_damage"`
	CommandRange int            `json:"command_range_feet"`
	Object       struct {
		AC        int            `json:"armor_class"`
		HP        []objectBySize `json:"hit_points"`
		Speed     int            `json:"speed_feet"`
		Abilities []struct {
			Ability  string `json:"ability"`
			Score    int    `json:"score"`
			Modifier int    `json:"modifier"`
			Save     int    `json:"save"`
		} `json:"abilities"`
		Damage     []string `json:"damage_immunities"`
		Conditions []string `json:"condition_immunities"`
		Blindsight int      `json:"blindsight_feet"`
		Perception int      `json:"passive_perception"`
		Slam       struct {
			Type   string         `json:"damage_type"`
			Damage []objectBySize `json:"damage"`
		} `json:"slam"`
	} `json:"animated_object"`
}

// The Animated Object is the stat block printed with the spell (#1243, #1245): the
// repository's complete source record says the same of each size and slot.
func TestAnimatedObjectMatchesTheSource(t *testing.T) {
	raw, err := os.ReadFile("testdata/spells_196.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Records []struct {
			Name     string `json:"name"`
			Level    int    `json:"level"`
			Duration int    `json:"duration_seconds"`
			Range    struct {
				Feet int `json:"feet"`
			} `json:"range"`
			Details struct {
				Objects *animateObjectsSource `json:"objects"`
			} `json:"source_details"`
		} `json:"records"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	var source *animateObjectsSource
	spell, _ := CohortSpellByID(AnimateObjectsSpell)
	for _, r := range file.Records {
		if r.Name != "Animate Objects" {
			continue
		}
		source = r.Details.Objects
		if spell.Level != r.Level || spell.Concentration != r.Duration || spell.RangeFeet != r.Range.Feet || CommandFeet(spell.ID) != source.CommandRange {
			t.Fatalf("spell %+v", spell)
		}
	}
	if source == nil {
		t.Fatal("no source record")
	}
	const caster = 4
	sizes := map[string]string{"medium-or-smaller": ObjectMedium, "large": ObjectLarge, "huge": ObjectHuge}
	want := func(rows []objectBySize, size string) objectBySize {
		t.Helper()
		i := slices.IndexFunc(rows, func(r objectBySize) bool { return sizes[r.Size] == size })
		if i < 0 {
			t.Fatalf("no row for %s", size)
		}
		return rows[i]
	}
	object := source.Object
	for _, size := range sizes {
		if got := ObjectCount(size); got != want(source.SizeCosts, size).Count {
			t.Errorf("a %s object counts as %d", size, got)
		}
		hit, more := want(object.Slam.Damage, size), want(source.SlotDamage, size)
		for slot := 5; slot <= 9; slot++ {
			s, m, err := NewAnimatedObject(size, "bard", "cast", slot, 9, caster, 100)
			if err != nil || s.ControlledUntil != 100+AnimateObjectsSeconds || !s.Animated() || !s.Commanded() || !s.SharesInitiative() || s.Raised() || s.Steed() || s.Roster() != nil {
				t.Fatalf("%s in slot %d: %+v %v", size, slot, s, err)
			}
			if m.AC != object.AC || m.HP.Average != want(object.HP, size).Count || m.Speeds["walk"] != object.Speed || m.Type != "construct" || m.Senses.PassivePerception != object.Perception || m.Senses.Special["blindsight"] != object.Blindsight ||
				!slices.Equal(m.Immunities, object.Damage) || !slices.Equal(m.ConditionImmunities, object.Conditions) {
				t.Fatalf("%s: %+v", size, m)
			}
			for _, a := range object.Abilities {
				if got := m.Abilities[a.Ability[:3]]; got != (MonsterAbility{Score: a.Score, Modifier: a.Modifier, Save: a.Save}) {
					t.Errorf("%s %+v", a.Ability, got)
				}
			}
			// The d20 shows 10 and every damage die 1.
			n := hit.DiceCount + more.DiceCount*(slot-5)
			total := n + hit.Bonus
			if hit.Modifier {
				total += caster
			}
			var dice sidesDice
			r, err := ResolveSummonAttack(s, 15, IncomingAttack{}, &dice)
			if err != nil || r.Weapon != "Slam" || r.DamageType != object.Slam.Type || r.Total != 19 || r.Damage != total {
				t.Fatalf("%s in slot %d: %+v %v, want %d damage", size, slot, r, err, total)
			}
			if rolled := append([]int{20}, slices.Repeat([]int{hit.DieSides}, n)...); !slices.Equal(dice, rolled) {
				t.Fatalf("%s in slot %d rolls %v, want %v", size, slot, dice, rolled)
			}
			raw, _ := json.Marshal(s)
			if got, err := DecodeSummon(raw); err != nil || *got != s {
				t.Fatalf("decode: %+v %v", got, err)
			}
		}
	}
}

func TestAnimatedObjectRefuses(t *testing.T) {
	good, _, err := NewAnimatedObject(ObjectLarge, "bard", "cast", 6, 7, 3, 100)
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Summon){
		"a Gargantuan object":  func(s *Summon) { s.Size = "gargantuan" },
		"no size":              func(s *Summon) { s.Size = "" },
		"a level 4 slot":       func(s *Summon) { s.Slot = 4 },
		"no modifier":          func(s *Summon) { s.Modifier = 0 },
		"another stat block":   func(s *Summon) { s.Version = "stale" },
		"another creature":     func(s *Summon) { s.Kind = SummonZombie },
		"nobody's object":      func(s *Summon) { s.CasterID = "" },
		"an object of no cast": func(s *Summon) { s.CastID = "" },
	} {
		s := good
		change(&s)
		if s.Validate() == nil {
			t.Errorf("accepted %s", name)
		}
	}
	for _, size := range []string{"small", "gargantuan", ""} {
		if ObjectCount(size) != 0 {
			t.Errorf("%q can be animated", size)
		}
	}
	// It is immune to Poison and Psychic damage, and to nothing else.
	for kind, want := range map[string]int{"poison": 0, "Psychic": 0, "force": 7, "fire": 7} {
		if got := SummonDamage(good, kind, 7); got != want {
			t.Errorf("%s: %d damage", kind, got)
		}
	}
}
