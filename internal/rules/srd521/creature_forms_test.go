package srd521

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// unreadHits are the attacks whose text says more than Edda plays. Each is named to the
// owner and the storyteller as "part of" the attack.
var unreadHits = []string{
	"animated-rug-of-smothering smother", "balor flame-whip", "balor lightning-blade", "bearded-devil beard", "bearded-devil infernal-glaive",
	"black-pudding dissolving-pseudopod", "bone-devil infernal-sting", "clay-golem slam", "cloaker attach", "cockatrice petrifying-bite",
	"darkmantle crush", "death-dog bite", "ettin morningstar", "fire-elemental burn", "fire-giant hammer-throw", "frost-giant great-bow",
	"ghast claw", "ghoul claw", "gibbering-mouther bite", "gray-ooze pseudopod", "half-dragon claw", "homunculus bite", "ice-devil ice-spear",
	"incubus restless-touch", "magmin touch", "merfolk-skirmisher ocean-spear", "merrow harpoon", "mimic pseudopod", "mummy rotting-fist",
	"mummy-lord rotting-fist", "otyugh bite", "phase-spider bite", "pirate-captain rapier", "pit-fiend bite", "rakshasa cursed-touch",
	"satyr hooves", "shadow draining-swipe", "shambling-mound charged-tendril", "stirge proboscis", "tarrasque bite", "tough-boss warhammer",
	"vampire-familiar umbral-dagger", "werebear bite", "wereboar gore", "wererat bite", "weretiger bite", "werewolf bite",
}

// Every stat block of the source can attack a creature beside it, except the two that
// have no attack.
func TestEveryStatBlockCanFight(t *testing.T) {
	blocks, err := StatBlocks()
	if err != nil {
		t.Fatal(err)
	}
	var unread []string
	for _, b := range blocks {
		f, err := CreatureFormRecord(b.Slug)
		if err != nil {
			t.Fatal(err)
		}
		if f.Revision != b.Version || f.Monster.Name != b.Monster.Name {
			t.Errorf("%s: %s %s", b.Slug, f.Monster.Name, f.Revision)
		}
		for _, a := range f.Monster.Actions {
			if f.Rider(a.ID).Rest != "" && WeaponOf(a.ID) == a.ID {
				unread = append(unread, b.Slug+" "+a.ID)
			}
			if a.ID == formMultiattack && len(f.routines) == 0 {
				t.Errorf("%s: its Multiattack isn't read: %s", b.Slug, a.Text)
			}
		}
		p := foeProfile(t, b.Slug)
		if b.Slug == "seahorse" || b.Slug == "shrieker-fungus" {
			if len(p.Attacks()) > 0 {
				t.Errorf("%s attacks", b.Slug)
			}
			continue
		}
		if !slices.ContainsFunc(p.Attacks(), func(id string) bool {
			_, a, err := p.FoeAttack(id)
			return err == nil && a.Attack.Reach >= 5
		}) && b.Slug != FoePriestAcolyte {
			t.Errorf("%s has no attack beside it: %v", b.Slug, p.Attacks())
		}
	}
	if !slices.Equal(unread, unreadHits) {
		t.Errorf("unread hits: %q", unread)
	}
}

func TestMultiattackRoutines(t *testing.T) {
	for slug, want := range map[string][][]string{
		"ogre":              nil,
		"goblin-boss":       {{"scimitar", "scimitar"}, {"shortbow", "shortbow"}},
		"ettin":             {{"battleaxe", "morningstar"}},
		"chimera":           {{"ram", "bite", "claw"}},
		"hydra":             {{"bite", "bite", "bite", "bite", "bite"}},
		"vampire":           {{"grave-strike", "grave-strike"}},
		"mage":              {{"arcane-burst", "arcane-burst", "arcane-burst"}, {"arcane-burst-ranged", "arcane-burst-ranged", "arcane-burst-ranged"}},
		"adult-red-dragon":  {{"rend", "rend", "rend"}},
		"giant-scorpion":    {{"claw", "claw", "sting"}},
		"hobgoblin-captain": {{"greatsword", "greatsword"}, {"longbow", "longbow"}},
	} {
		f, err := CreatureFormRecord(slug)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(f.routines, want) {
			t.Errorf("%s: %v", slug, f.routines)
		}
	}
	// A Knight hits better with its sword, so it comes close.
	if p := (FoeStatBlock{Slug: "knight"}); !slices.Equal(p.Attacks(), []string{"greatsword", "heavy-crossbow"}) {
		t.Errorf("a Knight tries %v", p.Attacks())
	}
}

func TestCreatureHits(t *testing.T) {
	die := func(average, count, sides int) MonsterHP {
		return MonsterHP{Average: average, Dice: count, Sides: sides}
	}
	for _, x := range []struct {
		slug, attack string
		want         FormRider
	}{
		{"ogre", "greatclub", FormRider{}},
		{"goblin-warrior", "shortbow", FormRider{Edge: die(2, 1, 4)}},
		{"chimera", "bite", FormRider{Edge: die(7, 2, 6)}},
		{"hobgoblin-warrior", "longbow", FormRider{Pack: true, Plus: []FoeDamageSpec{{Type: "poison", Dice: die(7, 3, 4)}}}},
		{"specter", "life-drain", FormRider{Drain: true}},
		{"assassin", "shortsword", FormRider{Conditions: []string{"poisoned"}, AtStart: true, Plus: []FoeDamageSpec{{Type: "poison", Dice: die(17, 5, 6)}}}},
		{"bugbear-warrior", "light-hammer", FormRider{Grip: true}},
		{"doppelganger", "slam", FormRider{Opening: true}},
		{"swarm-of-bats", "bites", FormRider{Waned: die(2, 1, 4)}},
		{"vampire-spawn", "claw", FormRider{Size: "medium", Grapple: 13}},
	} {
		f, err := CreatureFormRecord(x.slug)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Rider(x.attack); !reflect.DeepEqual(got, x.want) {
			t.Errorf("%s %s:\n got %+v\nwant %+v", x.slug, x.attack, got, x.want)
		}
	}
}

// What a target's state and the roll change about a hit.
func TestCreatureHitsAnswerTheirTarget(t *testing.T) {
	for _, x := range []struct {
		slug, attack string
		faces        []int
		target       IncomingAttack
		damage       int
		advantage    string
	}{
		{"goblin-warrior", "scimitar", []int{15, 3}, IncomingAttack{}, 5, ""},
		{"goblin-warrior", "scimitar", []int{15, 2, 3, 4}, IncomingAttack{Advantage: []string{"it hides"}}, 9, "it hides"},
		{"goblin-warrior", "scimitar", []int{15, 3}, IncomingAttack{Advantage: []string{"it hides"}, Disadvantage: []string{"Poisoned"}}, 5, "it hides"},
		{"doppelganger", "slam", []int{15, 2, 3, 4}, IncomingAttack{Struck: StruckCreature{Opening: true}}, 11, FirstRoundAdvantage},
		{"doppelganger", "slam", []int{15, 3, 4}, IncomingAttack{}, 11, ""},
		{"bugbear-warrior", "light-hammer", []int{2, 15, 1, 2, 3}, IncomingAttack{Struck: StruckCreature{Held: true}}, 8, HeldTargetAdvantage},
		{"swarm-of-bats", "bites", []int{15, 3}, IncomingAttack{Struck: StruckCreature{Waned: true}}, 3, ""},
		{"hobgoblin-warrior", "longsword", []int{15, 2, 9, 9}, IncomingAttack{Struck: StruckCreature{Beset: true}}, 19, FormPackTactics},
	} {
		p := foeProfile(t, x.slug)
		_, a, err := p.FoeAttack(x.attack)
		if err != nil {
			t.Fatal(err)
		}
		r, err := ResolveFoeAttack(p, x.attack, 12, max(a.Attack.Reach, a.Attack.Range), x.target, &waveDice{faces: x.faces})
		if err != nil || r.Outcome != "hit" || r.Damage != x.damage || strings.Join(r.Advantage, "") != x.advantage {
			t.Errorf("%s %s: %+v, %v", x.slug, x.attack, r, err)
		}
	}
	drain, err := ResolveFoeAttack(foeProfile(t, "specter"), "life-drain", 12, 5, IncomingAttack{}, &waveDice{faces: []int{15, 3, 4}})
	if err != nil || drain.FormHit == nil || !drain.FormHit.Drain || drain.DamageType != "necrotic" {
		t.Errorf("Life Drain: %+v, %v", drain, err)
	}
}

func TestUnplayedNamesWhatIsLeftOut(t *testing.T) {
	for slug, want := range map[string][]string{
		"ogre":              nil,
		"ogre-zombie":       nil,
		"hobgoblin-captain": {"Aura of Authority"},
		"adult-red-dragon":  {"Fire Breath", "Spellcasting", "legendary actions", "Legendary Resistance"},
		"ettin":             {"part of Morningstar"},
		"merrow":            {"part of Harpoon"},
		"troll":             {"Charge", "Loathsome Limbs", "Regeneration"},
		"octopus":           nil,
		"giant-octopus":     {"Ink Cloud"},
	} {
		f, err := CreatureFormRecord(slug)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Unplayed(); !slices.Equal(got, want) {
			t.Errorf("%s leaves out %q", slug, got)
		}
	}
	for slug, want := range map[string]bool{"ogre-zombie": true, FoeZombie: true, "ogre": false} {
		if p := foeProfile(t, slug); p.UndeadFortitude() != want {
			t.Errorf("%s: Undead Fortitude isn't %v", slug, want)
		}
	}
}

func TestUnknownStatBlockNamesOthers(t *testing.T) {
	for name, want := range map[string]string{
		"Goblin":  "Edda has no stat block called Goblin. It has these: Goblin Boss, Goblin Minion, Goblin Warrior.",
		"Wyvrn":   "Edda has no stat block called Wyvrn.",
		"red one": "Edda has no stat block called red one. It has these: Adult Red Dragon, Ancient Red Dragon, Red Dragon Wyrmling, Young Red Dragon.",
	} {
		if _, err := StatBlockNamed(name); err == nil || err.Error() != want {
			t.Errorf("%s: %v", name, err)
		}
	}
	if b, err := StatBlockNamed("will-o'-wisp"); err != nil || b.Monster.Name != "Will-o’-Wisp" {
		t.Errorf("%+v, %v", b, err)
	}
}

func TestPace(t *testing.T) {
	for slug, want := range map[string]int{"ogre": 40, "will-o-wisp": 50, "adult-red-dragon": 40, "bat": 30} {
		b, err := StatBlockNamed(slug)
		if err != nil {
			t.Error(err)
			continue
		}
		if got := b.Monster.Pace(); got != want {
			t.Errorf("%s closes in at %d feet", slug, got)
		}
	}
}
