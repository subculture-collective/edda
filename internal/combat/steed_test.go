package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// A steed carries only its own caster (#869, #920), and only as an ally.
func TestSteedCarriesOnlyItsCaster(t *testing.T) {
	caster := uuid.New()
	summon, _, err := srd521.NewSteed("celestial", caster.String(), "cast", 2, 5, 13)
	if err != nil {
		t.Fatal(err)
	}
	steed := EncounterActor{ID: uuid.New(), Ally: true, HP: 25, Speed: 60, Size: "large", Foe: &FoeFacts{Summon: &summon}}
	if !steed.mounts(caster) || steed.mounts(uuid.New()) {
		t.Fatal("the steed must carry its caster and no one else")
	}
	steed.Ally = false
	if steed.mounts(caster) {
		t.Fatal("a hostile steed carried its caster")
	}
}
