package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestMummyGlareRequiresLiveSightAndOneNormalAction(t *testing.T) {
	_, v, err := srd521.FoeRecord(srd521.FoeMummy)
	if err != nil {
		t.Fatal(err)
	}
	player, mummy := uuid.New(), uuid.New()
	e, err := NewEncounter(EncounterActor{ID: player, Name: "Target", HP: 10}, EncounterActor{ID: mummy, Name: "Mummy", HP: 58}, 0, &queueEncounterDice{3, 15})
	if err != nil {
		t.Fatal(err)
	}
	e.Foe = &srd521.FoeStatBlock{Slug: srd521.FoeMummy, Version: v, Size: "medium"}
	if e.Active().ID != mummy {
		e.Advance()
	}
	e.Space = foeSpace(60)
	e.Light = &SceneLight{Levels: map[uuid.UUID]string{player: LightDark}, Darkvision: map[uuid.UUID]int{mummy: 60}}
	if e.MummyGlareTarget() != player {
		t.Fatal("actual Darkvision at 60 feet should see the target")
	}
	e.Space = foeSpace(61)
	if e.MummyGlareTarget() != uuid.Nil {
		t.Fatal("61 feet")
	}
	e.Space = foeSpace(60)
	e.Space.Cover = "total"
	if e.MummyGlareTarget() != uuid.Nil {
		t.Fatal("total cover")
	}
	e.Space = foeSpace(60)
	e.player().SpellInvisible = "invisibility"
	if e.MummyGlareTarget() != uuid.Nil {
		t.Fatal("Invisible target offered")
	}
	e.player().SpellInvisible = ""
	if err := e.SpendMummyGlare(player); err != nil || e.Budget.Action || !e.Budget.Acted {
		t.Fatalf("first Action: %v %+v", err, e.Budget)
	}
	if err := e.SpendMummyGlare(player); err == nil {
		t.Fatal("same Action used twice")
	}
}
