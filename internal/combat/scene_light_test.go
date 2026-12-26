package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The scene's light feeds the sight rule between the player and a foe:
// Darkness hides a creature from an observer without Darkvision in range,
// Dim Light changes no attack, and Devil's Sight sees in both, magical
// Darkness included, which Darkvision can't.
func TestSceneLightFeedsSight(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	distance := 30
	e.Space.DistanceFeet = &distance
	if e.Unseen(n) {
		t.Fatal("no light ruling hides nothing")
	}
	e.Light = &SceneLight{Levels: map[uuid.UUID]string{p: LightBright, n: LightDark}, Darkvision: map[uuid.UUID]int{}}
	if !e.Unseen(n) || e.PlayerSees(n) {
		t.Fatal("a foe in Darkness is seen without Darkvision")
	}
	attack, _, err := e.PlayerAttack()
	if err != nil || len(attack.Disadvantage) != 1 || attack.Disadvantage[0] != srd521.TargetObscured {
		t.Fatalf("attack on an unseen foe: %+v", attack)
	}
	// The foe sees the lit player; its attack has Advantage.
	if incoming, _ := e.IncomingAttack(); len(incoming.Advantage) != 1 || incoming.Advantage[0] != srd521.AttackerObscured {
		t.Fatalf("the foe's attack: %+v", incoming)
	}
	// Darkvision out to 30 feet sees Darkness as Dim Light: seen, no attack effect.
	e.Light.Darkvision[p] = 30
	if e.Unseen(n) || !e.PlayerSees(n) {
		t.Fatal("Darkvision in range did not see the foe")
	}
	if attack, _, _ = e.PlayerAttack(); len(attack.Disadvantage)+len(attack.Advantage) != 0 {
		t.Fatalf("Dim Light changed the attack: %+v", attack)
	}
	// Out of its range it doesn't.
	e.Light.Darkvision[p] = 25
	if !e.Unseen(n) {
		t.Fatal("Darkvision reached beyond its range")
	}
	// Magical Darkness: Darkvision can't see through it; Devil's Sight can,
	// within 120 feet.
	e.Light.Darkvision[p] = 60
	e.Zone = &SpellZone{Spell: srd521.DarknessSpell, CasterID: p, Members: []uuid.UUID{n}}
	if !e.Unseen(n) {
		t.Fatal("Darkvision saw through magical Darkness")
	}
	e.Light.DevilsSight = []uuid.UUID{p}
	if e.Unseen(n) {
		t.Fatal("Devil's Sight did not see into magical Darkness")
	}
	far := 121
	e.Space.DistanceFeet = &far
	if !e.Unseen(n) {
		t.Fatal("Devil's Sight reached beyond 120 feet")
	}
	// A Fog Cloud is no Darkness: Devil's Sight does not see through it.
	near := 30
	e.Space.DistanceFeet = &near
	e.Zone = &SpellZone{Spell: srd521.FogCloudSpell, CasterID: p, Members: []uuid.UUID{n}}
	if !e.Unseen(n) {
		t.Fatal("Devil's Sight saw through fog")
	}
}

// See Invisibility and Truesight see an Invisible creature as if it were
// visible, Truesight within its range only, and Truesight also sees in
// Darkness and magical Darkness but not through fog. Blinded sees nothing.
func TestSeeInvisibleAndTruesight(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	distance := 30
	e.Space.DistanceFeet = &distance
	addInstance(t, npcActor(e), srd521.ConditionInstance{ID: "invisibility-1", Condition: srd521.ConditionInvisible})
	if e.PlayerSees(n) {
		t.Fatal("an Invisible foe is seen with no sense")
	}
	e.Light = &SceneLight{SeesInvisible: []uuid.UUID{p}}
	if attack, _, err := e.PlayerAttack(); err != nil || !e.PlayerSees(n) || len(attack.Disadvantage) != 0 || !npcActor(e).Has(srd521.ConditionInvisible) {
		t.Fatalf("See Invisibility: %+v %v", attack, err)
	}
	// Mind Spike shows the player the creature it tracks, and no other.
	e.Light = &SceneLight{Spiked: n}
	if attack, _, err := e.PlayerAttack(); err != nil || !e.PlayerSees(n) || len(attack.Disadvantage) != 0 {
		t.Fatalf("Mind Spike: %+v %v", attack, err)
	}
	e.Light = &SceneLight{Spiked: uuid.New()}
	if e.PlayerSees(n) {
		t.Fatal("Mind Spike on another creature showed this one")
	}
	e.Light = &SceneLight{SeesInvisible: []uuid.UUID{p}}
	// The foe's own attack on the player is unchanged: it has no such sense.
	if incoming, err := e.IncomingAttack(); err != nil || len(incoming.Advantage)+len(incoming.Disadvantage) != 0 {
		t.Fatalf("the foe's attack: %+v %v", incoming, err)
	}
	// Truesight reaches its range, 120 feet, and no farther.
	e.Light = &SceneLight{Truesight: map[uuid.UUID]int{p: 120}}
	far := 120
	e.Space.DistanceFeet = &far
	if !e.PlayerSees(n) {
		t.Fatal("Truesight did not reach 120 feet")
	}
	far = 121
	if e.PlayerSees(n) {
		t.Fatal("Truesight reached beyond 120 feet")
	}
	// A foe with Truesight sees an Invisible player.
	far = 60
	addInstance(t, player(e), srd521.ConditionInstance{ID: "invisibility-2", Condition: srd521.ConditionInvisible})
	if incoming, _ := e.IncomingAttack(); len(incoming.Disadvantage) == 0 {
		t.Fatalf("no sense: %+v", incoming)
	}
	e.Light = &SceneLight{Truesight: map[uuid.UUID]int{n: 60}}
	if incoming, _ := e.IncomingAttack(); len(incoming.Disadvantage) != 0 {
		t.Fatalf("the foe's Truesight: %+v", incoming)
	}
	// Truesight sees in Darkness and in magical Darkness, not in fog.
	e.Light = &SceneLight{Levels: map[uuid.UUID]string{n: LightDark}, Truesight: map[uuid.UUID]int{p: 60}}
	e.Zone = &SpellZone{Spell: srd521.DarknessSpell, CasterID: p, Members: []uuid.UUID{n}}
	if e.Unseen(n) {
		t.Fatal("Truesight did not see into magical Darkness")
	}
	e.Zone = &SpellZone{Spell: srd521.FogCloudSpell, CasterID: p, Members: []uuid.UUID{n}}
	if !e.Unseen(n) {
		t.Fatal("Truesight saw through fog")
	}
	// A Blinded observer sees nothing, whatever its sense.
	e.Zone = nil
	e.Light = &SceneLight{SeesInvisible: []uuid.UUID{p}}
	npcActor(e).Instances = nil
	addInstance(t, npcActor(e), srd521.ConditionInstance{ID: "invisibility-3", Condition: srd521.ConditionInvisible})
	addInstance(t, player(e), srd521.ConditionInstance{ID: "blind", Condition: srd521.ConditionBlinded})
	if e.PlayerSees(n) {
		t.Fatal("a Blinded observer saw")
	}
}
