package engine

import (
	"context"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// A spell's damage meets the Immunities and Vulnerabilities of a summoned creature,
// as another creature's attack does (#1245).
func TestSummonedCreaturesMitigateSpellDamage(t *testing.T) {
	object, _, err := srd521.NewAnimatedObject(srd521.ObjectLarge, "bard", "cast", 5, 7, 3, 0)
	if err != nil {
		t.Fatal(err)
	}
	skeleton, _, err := srd521.NewAnimateDeadSummon(srd521.AnimateRemains{Profile: srd521.AnimateRemainsProfile, Remains: "bones", Type: "humanoid", Size: "medium"}, "wizard", "cast", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		summon srd521.Summon
		kind   string
		want   int
	}{
		{object, "poison", 0}, {object, "psychic", 0}, {object, "force", 9}, {object, "bludgeoning", 9},
		{skeleton, "poison", 0}, {skeleton, "bludgeoning", 18}, {skeleton, "cold", 9},
	} {
		target := &creatureDamageTarget{summon: &c.summon}
		part := srd521.DamagePart{Type: c.kind, Amount: 9}
		if got, _, err := target.mitigate(context.Background(), nil, uuid.New(), uuid.New(), part, &combat.Encounter{}); err != nil || got != c.want {
			t.Errorf("%s takes %d %s damage: %v", c.summon.Kind, got, c.kind, err)
		}
		// An attack that counted them already doesn't count them twice.
		if got, _, err := target.mitigate(withSummonTraits(context.Background()), nil, uuid.New(), uuid.New(), part, &combat.Encounter{}); err != nil || got != 9 {
			t.Errorf("%s takes %d of 9 %s damage: %v", c.summon.Kind, got, c.kind, err)
		}
	}
}

func TestGoneNote(t *testing.T) {
	object := func(name string, damage int) db.GoneSummon {
		return db.GoneSummon{Name: name, Source: srd521.AnimateObjectsSpell, Damage: damage}
	}
	insect := db.GoneSummon{Name: "Mira's giant wasp", Source: srd521.GiantInsectSpell}
	for want, objects := range map[string][]db.GoneSummon{
		"": nil,
		"Animated chair is an ordinary object again.":                                                                                                      {object("Animated chair", 0)},
		"Animated chair and Animated stool are ordinary objects again.":                                                                                    {object("Animated chair", 0), object("Animated stool", 0)},
		"Animated chair is an ordinary object again, and takes the 5 damage that was left.":                                                                {object("Animated chair", 5)},
		"Animated jug is an ordinary object again, and takes the 5 damage that was left. A, B and C are ordinary objects again.":                           {object("A", 0), object("B", 0), object("Animated jug", 5), object("C", 0)},
		"The spell that made Mira's phantom steed is over: the steed starts to fade, and is gone in a minute. Whoever rides it has that long to dismount.": {{Name: "Mira's phantom steed", Source: srd521.PhantomSteedSpell, FadesAt: 60}},
		"Mira's phantom steed is gone, and its gear with it.":                                                                                              {{Name: "Mira's phantom steed", Source: srd521.PhantomSteedSpell}},
		"Mira's giant wasp disappears.":                                             {insect},
		"Mira's giant wasp disappears. Animated chair is an ordinary object again.": {object("Animated chair", 0), insect},
	} {
		if got := goneNote(objects); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
