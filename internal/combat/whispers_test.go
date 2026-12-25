package combat

import (
	"encoding/json"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestWouldFleeChangesNothing(t *testing.T) {
	e, _, n := meleeEncounter(t, 30)
	npcActor(e).Speed = 30
	other := uuid.New()
	near, sight := 5, true
	npcActor(e).Foe = &FoeFacts{Space: e.Space}
	e.Actors = append(e.Actors, EncounterActor{ID: other, HP: 20, MaxHP: 20, Speed: 30, Foe: &FoeFacts{Space: &Space{DistanceFeet: &near, LineOfSight: &sight, Cover: "none"}}})
	if err := e.FocusOn(n); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(e)
	if !e.WouldFlee() {
		t.Fatal("nothing keeps it here")
	}
	if after, _ := json.Marshal(e); string(after) != string(before) {
		t.Fatalf("the question moved it:\n%s\n%s", before, after)
	}
	if feet, reacts := e.FleeByReaction(n); feet != 30 || !reacts || e.DistanceTo(n) != 35 || e.DistanceTo(other) != 5 {
		t.Fatalf("%d feet, %t: at %d", feet, reacts, e.DistanceTo(n))
	}
	if e.WouldFlee() {
		t.Fatal("its Reaction is spent")
	}
}

func TestWhispersOfferAnOpportunityAttackOnTheOwnTurn(t *testing.T) {
	e, _, n := meleeEncounter(t, 30)
	trigger := func(whispers bool) {
		e.Reaction = &ReactionState{Available: true, Pending: &ReactionTrigger{ID: uuid.New(), TargetID: n, WeaponID: uuid.New(), SpaceRevision: e.Space.Revision, Whispers: whispers}}
	}
	trigger(false)
	if e.WhispersPending() || e.SpendReaction() == nil {
		t.Fatal("an Opportunity Attack on the own turn for a creature that doesn't flee")
	}
	trigger(true)
	if !e.WhispersPending() || e.SpendReaction() != nil || e.Reaction.Available {
		t.Fatalf("%+v", e.Reaction)
	}
}

func TestIndifferenceOfTheOwnSideEndsWhenTheCasterIsHurt(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	ally := uuid.New()
	e.Actors = append(e.Actors, EncounterActor{ID: ally, HP: 20, MaxHP: 20, Ally: true})
	for _, id := range []uuid.UUID{n, ally} {
		e.StartAffliction(Affliction{CastID: "cast-1", Spell: srd521.CalmEmotionsSpell, CasterID: p, TargetID: id, DamageEnds: true, Concentration: true, Order: srd521.CalmIndifferent}, srd521.EncounterRoundsPerMinute)
	}
	if ended := e.Witnessed(p); len(ended) != 1 || ended[0].TargetID != ally {
		t.Fatalf("ended: %+v", ended)
	}
	if ended := (*Encounter)(nil).Witnessed(p); ended != nil {
		t.Fatalf("outside a fight: %+v", ended)
	}
}
