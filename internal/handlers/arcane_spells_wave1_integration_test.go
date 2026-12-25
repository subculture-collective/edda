//go:build integration

package handlers_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The first wave of Sorcerer and Wizard spells runs through the same cohort
// path as every Circle spell, so these tests use the isolated Cleric fixture
// and entitle it to the new spells. Mira is level 11 (spell save DC 15, spell
// attack +7).

func (e *circleEnv) entitle(spells ...string) {
	e.t.Helper()
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,spells}',(stats#>'{srd521,casting,spell_cohort,spells}')||$2::jsonb) WHERE id=$1`, e.mira, e.encode(spells))
}

// promote makes Mira a level 13 Cleric, which has a level 7 slot.
func (e *circleEnv) promote() {
	e.t.Helper()
	e.exec(`UPDATE player_characters SET level=13,hp=94,max_hp=94,experience=120000,stats=jsonb_set(stats,'{srd521,casting,spell_cohort,slots}','[4,3,3,3,2,1,1,0,0]') WHERE id=$1`, e.mira)
}

func (e *circleEnv) give(owner uuid.UUID, name string, quantity int, properties string) {
	e.t.Helper()
	e.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,$3,'misc','common',$4,$5::jsonb)`, e.campaign, owner, name, quantity, properties)
}

func (e *circleEnv) quantity(name string) string {
	return e.scalar(`SELECT quantity::text FROM items WHERE campaign_id=$1 AND name=$2`, e.campaign, name)
}

func (e *circleEnv) chain(links map[uuid.UUID][]uuid.UUID) {
	e.t.Helper()
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_chain}',$2::jsonb) WHERE id=$1`, e.mira, e.encode(map[string]any{"profile": "spell-chain-v1", "location_id": e.location, "links": links}))
}

func (e *circleEnv) refused(request engine.PreparedAction) {
	e.t.Helper()
	if _, err := e.engine().ConfirmAction(context.Background(), e.campaign, request); !errors.Is(err, engine.ErrActionRefresh) {
		e.t.Fatalf("confirmed: %v", err)
	}
}

func TestIntegrationCircleOfDeath(t *testing.T) {
	e := newCircleEnv(t, "Circle of Death")
	e.entitle("circle-of-death")
	e.promote()
	a := e.creature("Ghoul A", 200, 40, "none")
	b := e.creature("Ghoul B", 200, 90, "none")
	e.area("circle-of-death", areaOptions{distance: 150, size: 60, creatures: []uuid.UUID{a, b}})

	// The powder is a priced component the cast needs and doesn't use up.
	e.unavailable("circle-of-death", 6, "black pearl")
	e.give(e.mira, "Black pearl powder", 1, `{"srd521_id":"black-pearl-powder","value_gp":499}`)
	e.unavailable("circle-of-death", 6, "500 GP")
	e.exec(`UPDATE items SET properties=jsonb_set(properties,'{value_gp}','500') WHERE campaign_id=$1`, e.campaign)
	e.unavailable("circle-of-death", 5, "level 6")
	for name, o := range map[string]areaOptions{
		"151 feet":  {distance: 151, size: 60, creatures: []uuid.UUID{a}},
		"radius 50": {distance: 150, size: 50, creatures: []uuid.UUID{a}},
	} {
		e.area("circle-of-death", o)
		if p := e.prepare(e.spell("circle-of-death", 6)); p.Available {
			t.Fatalf("%s: offered", name)
		}
	}
	e.area("circle-of-death", areaOptions{distance: 150, size: 60, creatures: []uuid.UUID{a, b}})

	// d20 3 + Constitution 2 fails DC 15: all of 8d8 (3 each), to every creature
	// ruled inside, enemy or not. The powder stays.
	spell := e.cast("circle-of-death", 6, e.mira)
	if spell.Total != 24 || len(spell.Dice) != 8 || e.hp(a) != "176" || e.hp(b) != "176" || e.quantity("Black pearl powder") != "1" || !strings.Contains(spell.Results[0].Outcome, "Constitution") {
		t.Fatalf("Circle of Death: %+v a=%s b=%s", spell, e.hp(a), e.hp(b))
	}
	// A level 7 slot adds 2d8 (10d8); a success takes half of the 8s.
	if up := e.cast("circle-of-death", 7, e.mira); up.Total != 30 || len(up.Dice) != 10 || e.hp(a) != "146" {
		t.Fatalf("slot 7: %+v hp=%s", up, e.hp(a))
	}
	e.promote()
	e.dice.face = 20
	if saved := e.cast("circle-of-death", 6, e.mira); saved.Total != 64 || e.hp(a) != "114" || !strings.Contains(saved.Results[0].Outcome, "succeeds") {
		t.Fatalf("saved: %+v hp=%s", saved, e.hp(a))
	}
}

func TestIntegrationColorSpray(t *testing.T) {
	e := newCircleEnv(t, "Color Spray")
	e.entitle("color-spray")
	rival := startWaveEncounter(t, e, false)

	e.area("color-spray", areaOptions{distance: 0, size: 16, creatures: []uuid.UUID{rival}})
	e.unavailable("color-spray", 1, "ruled cone")
	e.area("color-spray", areaOptions{distance: 0, size: 15, creatures: []uuid.UUID{rival}})
	spray := e.cast("color-spray", 1, e.mira)
	if strings.Contains(e.encode(spray), "damage") || e.hp(rival) != "200" || !strings.Contains(spray.Results[0].Outcome, "blinded condition until the end of your next turn") || !e.actorOf(rival).Has(srd521.ConditionBlinded) {
		t.Fatalf("Color Spray: %+v", spray)
	}
	// It lasts through the creature's turn and ends at the end of the caster's
	// next turn, not the one it was cast on.
	e.endTurnWith(3)
	if !e.actorOf(rival).Has(srd521.ConditionBlinded) {
		t.Fatal("the condition ended with the turn it was cast on")
	}
	e.endTurnWith(3)
	if e.actorOf(rival).Has(srd521.ConditionBlinded) || len(e.encounter().Timed) != 0 {
		t.Fatalf("the condition outlived the caster's next turn: %+v", e.actorOf(rival).Instances)
	}
	// A success leaves nothing.
	e.refill()
	e.dice.face = 20
	if ok := e.cast("color-spray", 1, e.mira); !strings.Contains(ok.Results[0].Outcome, "no effect") || e.actorOf(rival).Has(srd521.ConditionBlinded) {
		t.Fatalf("success: %+v", ok)
	}
}

func TestIntegrationChillTouchBlocksHealing(t *testing.T) {
	e := newCircleEnv(t, "Chill Touch")
	e.entitle("chill-touch", "cure-wounds")
	rival := startWaveEncounter(t, e, false)

	// A miss does neither damage nor the rider (d20 3 + 7 against Armor Class 14).
	if miss := e.cast("chill-touch", 0, rival); e.hp(rival) != "200" || strings.Contains(e.encode(miss), "regain") {
		t.Fatalf("miss: %+v", miss)
	}
	e.endTurnWith(3)
	e.dice.face = 20
	hit := e.cast("chill-touch", 0, rival)
	// A critical hit rolls the three cantrip dice twice: 6d10.
	if len(hit.Dice) != 6 || hit.Total != 60 || e.hp(rival) != "140" || !strings.Contains(hit.Results[0].Outcome, "can't regain Hit Points until the end of your next turn") || !e.encounter().HealingBlocked(rival) {
		t.Fatalf("hit: %+v hp=%s", hit, e.hp(rival))
	}
	e.dice.face = 3
	e.endTurnWith(3)

	// Healing is refused during the caster's next turn and works after it.
	blocked := e.cast("cure-wounds", 1, rival)
	if e.hp(rival) != "140" || !strings.Contains(blocked.Results[0].Outcome, "can't regain Hit Points") {
		t.Fatalf("blocked: %+v hp=%s", blocked, e.hp(rival))
	}
	e.refill()
	e.endTurnWith(3)
	if e.encounter().HealingBlocked(rival) {
		t.Fatal("the block outlived the caster's next turn")
	}
	if healed := e.cast("cure-wounds", 1, rival); e.hp(rival) != "149" || !strings.Contains(healed.Results[0].Outcome, "regains") {
		t.Fatalf("healed: %+v hp=%s", healed, e.hp(rival))
	}
}

func TestIntegrationChromaticOrb(t *testing.T) {
	e := newCircleEnv(t, "Chromatic Orb")
	e.entitle("chromatic-orb")
	a := e.creature("Ghoul A", 200, 40, "none")
	b := e.creature("Ghoul B", 200, 60, "none")
	c := e.creature("Ghoul C", 200, 80, "none")

	// The damage type is a required choice; the diamond is a priced component
	// the cast keeps.
	e.unavailable("chromatic-orb", 1, "Choose")
	e.unavailable("chromatic-orb:fire", 1, "diamond")
	e.give(e.mira, "Diamond", 1, `{"srd521_id":"diamond","value_gp":49}`)
	e.unavailable("chromatic-orb:fire", 1, "50 GP")
	e.exec(`UPDATE items SET properties=jsonb_set(properties,'{value_gp}','50') WHERE campaign_id=$1`, e.campaign)
	if p := e.prepare(e.spell("chromatic-orb:psychic", 1)); p.Available {
		t.Fatalf("Psychic offered: %+v", p)
	}
	if p := e.prepare(e.spell("chromatic-orb:fire", 0)); p.Available {
		t.Fatalf("a cantrip casting: %+v", p)
	}

	// Without a ruling of who stands within 30 feet of whom, only one creature
	// can be named. A hit takes 3d8 of the chosen type; a critical hit doubles
	// the dice.
	if p := e.prepare(e.spell("chromatic-orb:fire", 1)); p.MaxTargets > 1 {
		t.Fatalf("leaps offered without a ruling: %+v", p)
	}
	e.dice.face = 20
	orb := e.cast("chromatic-orb:fire", 1, a)
	if len(orb.Dice) != 6 || orb.Total != 48 || e.hp(a) != "152" || !strings.Contains(orb.Results[0].Outcome, "fire damage") || e.quantity("Diamond") != "1" {
		t.Fatalf("Chromatic Orb: %+v hp=%s", orb, e.hp(a))
	}
	e.refill()

	// With the ruling a level 1 slot allows one leap, to a creature within 30
	// feet of the one hit. Two dice show the same number, so the orb leaps with
	// its own attack and damage roll.
	links := map[uuid.UUID][]uuid.UUID{a: {b}, b: {a, c}, c: {b}}
	e.chain(links)
	if p := e.prepare(e.spell("chromatic-orb:fire", 1)); p.MaxTargets != 2 {
		t.Fatalf("slot 1: %+v", p)
	}
	leap := e.cast("chromatic-orb:cold", 1, a, b)
	if len(leap.Results) != 3 || e.hp(a) != "104" || e.hp(b) != "152" || len(leap.Dice) != 12 || !strings.Contains(leap.Results[1].Outcome, "leaps to Ghoul B") || !strings.Contains(leap.Results[2].Outcome, "cold damage") {
		t.Fatalf("leap: %+v a=%s b=%s", leap, e.hp(a), e.hp(b))
	}
	e.refill()
	// Each cast uses its ruling up.
	if p := e.prepare(e.spell("chromatic-orb:fire", 1)); p.MaxTargets > 1 {
		t.Fatalf("a used ruling still allows a leap: %+v", p)
	}
	e.chain(links)
	// A miss ends the chain; the creature named after it is untouched.
	e.dice.face = 3
	miss := e.cast("chromatic-orb:cold", 1, a, b)
	if e.hp(b) != "152" || !strings.Contains(miss.Results[1].Outcome, "does not leap") {
		t.Fatalf("miss: %+v", miss)
	}
	e.refill()
	e.chain(links)
	e.dice.face = 20

	// A level 2 slot allows two leaps, each from the prior creature. A creature
	// that is not within 30 feet of the prior one, a repeat and a third leap
	// from a level 1 slot are refused.
	request := e.request(e.spell("chromatic-orb:fire", 2), a, b, c)
	for _, targets := range [][]uuid.UUID{{a, c}, {a, b, a}, {b, c, a}, {a, b, c, b}} {
		bad := request
		bad.ActionID, bad.TargetIDs = uuid.New(), targets
		e.refused(bad)
	}
	three := e.confirm(request)
	if receipt := receiptAs[srd521.CohortCastReceipt](t, three); e.hp(c) != "136" || len(receipt.Results) != 5 {
		t.Fatalf("two leaps: %+v c=%s", receipt, e.hp(c))
	}
	e.chain(links)
	one := e.request(e.spell("chromatic-orb:fire", 1), a, b)
	bad := one
	bad.ActionID, bad.TargetIDs = uuid.New(), []uuid.UUID{a, b, c}
	e.refill()
	e.refused(bad)
}

// #2349 F03: a leap needs only the 30 feet from the target before. It reaches beyond the
// caster's range, and distances that leave no doubt need no ruling.
func TestIntegrationChromaticOrbLeapsBeyondItsRange(t *testing.T) {
	e := newCircleEnv(t, "Chromatic Leap")
	e.entitle("chromatic-orb")
	e.give(e.mira, "Diamond", 1, `{"srd521_id":"diamond","value_gp":50}`)
	a := e.creature("Ghoul A", 200, 10, "none")
	b := e.creature("Ghoul B", 200, 20, "none")
	edge := e.creature("Edge", 200, 90, "none")
	far := e.creature("Far", 200, 115, "total")
	farther := e.creature("Farther", 200, 140, "none")
	offered := func(p *game.ActionPreview, id uuid.UUID) *game.ActionTarget {
		for i := range p.Targets {
			if p.Targets[i].ID == id {
				return &p.Targets[i]
			}
		}
		return nil
	}
	e.dice.face = 20

	// 10 and 20 feet from the caster are at most 30 feet apart. 20 and 90 aren't.
	p := e.prepare(e.spell("chromatic-orb:fire", 1))
	if !p.Available || p.MaxTargets != 2 || offered(p, edge) == nil || offered(p, far) != nil {
		t.Fatalf("without a ruling: %+v", p)
	}
	sure := e.request(e.spell("chromatic-orb:fire", 1), a, b)
	bad := sure
	bad.ActionID, bad.TargetIDs = uuid.New(), []uuid.UUID{b, edge}
	e.refused(bad)
	if r := receiptAs[srd521.CohortCastReceipt](t, e.confirm(sure)); len(r.Results) != 3 || e.hp(b) != "152" {
		t.Fatalf("sure leap: %+v b=%s", r, e.hp(b))
	}
	e.refill()

	// The storyteller says that the two creatures out of range follow each other.
	links := map[uuid.UUID][]uuid.UUID{edge: {far}, far: {edge, farther}, farther: {far}}
	e.chain(links)
	p = e.prepare(e.spell("chromatic-orb:fire", 1))
	if one := offered(p, far); one == nil || !strings.Contains(one.Label, "only a leap reaches it") || one.ReachFeet != 0 || offered(p, farther) != nil {
		t.Fatalf("one leap: %+v", p.Targets)
	}
	two := e.request(e.spell("chromatic-orb:fire", 2), edge, far, farther)
	bad = two
	bad.ActionID, bad.TargetIDs = uuid.New(), []uuid.UUID{far, edge}
	e.refused(bad)
	if r := receiptAs[srd521.CohortCastReceipt](t, e.confirm(two)); len(r.Results) != 5 || e.hp(far) != "136" || e.hp(farther) != "136" {
		t.Fatalf("two leaps: %+v far=%s farther=%s", r, e.hp(far), e.hp(farther))
	}
}

func TestIntegrationChainLightning(t *testing.T) {
	e := newCircleEnv(t, "Chain Lightning")
	e.entitle("chain-lightning")
	e.promote()
	first := e.creature("First", 200, 150, "none")
	var near []uuid.UUID
	for _, name := range []string{"Near A", "Near B", "Near C", "Near D"} {
		near = append(near, e.creature(name, 200, 100, "none"))
	}
	far := e.creature("Far", 200, 151, "none")
	farNear := e.creature("Far from first", 200, 120, "none")
	links := map[uuid.UUID][]uuid.UUID{first: near, near[0]: {farNear}}
	e.chain(links)

	// The first creature must be within 150 feet; one at 151 isn't offered.
	p := e.prepare(e.spell("chain-lightning", 6))
	if !p.Available || p.MaxTargets != 4 || slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == far }) {
		t.Fatalf("preview: %+v", p)
	}
	// A level 6 slot names the first and three others, each within 30 feet of
	// the first, once.
	request := e.request(e.spell("chain-lightning", 6), first, near[0], near[1], near[2])
	for _, targets := range [][]uuid.UUID{
		// Five at slot 6, a creature near the second but not the first, a
		// duplicate bolt, and a first target that isn't the ruled first.
		{first, near[0], near[1], near[2], near[3]},
		{first, near[0], farNear},
		{first, near[0], near[0]},
		{near[0], first},
	} {
		bad := request
		bad.ActionID, bad.TargetIDs = uuid.New(), targets
		e.refused(bad)
	}
	// 10d8 once for all: d20 3 + Dexterity 1 fails DC 15, so each takes 30.
	bolt := receiptAs[srd521.CohortCastReceipt](t, e.confirm(request))
	if bolt.Total != 30 || len(bolt.Dice) != 10 || len(bolt.Results) != 4 || e.hp(first) != "170" || e.hp(near[2]) != "170" || e.hp(near[3]) != "200" || !strings.Contains(bolt.Results[0].Outcome, "Dexterity") {
		t.Fatalf("Chain Lightning: %+v", bolt)
	}
	// A level 7 slot adds a leaping bolt, not damage; a success takes half.
	e.dice.face = 20
	e.chain(links)
	up := e.request(e.spell("chain-lightning", 7), first, near[0], near[1], near[2], near[3])
	if r := receiptAs[srd521.CohortCastReceipt](t, e.confirm(up)); r.Total != 80 || len(r.Dice) != 10 || len(r.Results) != 5 || e.hp(near[3]) != "160" || !strings.Contains(r.Results[0].Outcome, "succeeds") {
		t.Fatalf("slot 7: %+v hp=%s", r, e.hp(near[3]))
	}
	// #2349 F03: the others need only stand within 30 feet of the first. A creature at 151
	// feet can be struck, but not first.
	e.refill()
	e.promote()
	e.chain(map[uuid.UUID][]uuid.UUID{first: {far}, far: {first}})
	reach := e.request(e.spell("chain-lightning", 6), first, far)
	bad := reach
	bad.ActionID, bad.TargetIDs = uuid.New(), []uuid.UUID{far, first}
	e.refused(bad)
	if r := receiptAs[srd521.CohortCastReceipt](t, e.confirm(reach)); len(r.Results) != 2 || e.hp(far) != "160" {
		t.Fatalf("out of range: %+v hp=%s", r, e.hp(far))
	}
}

// #2349 F03: a Chain Lightning target can be an object (PDF p. 114). It has no
// Dexterity score, so it fails the save without a roll and takes the whole roll.
func TestIntegrationChainLightningObjects(t *testing.T) {
	e := newCircleEnv(t, "Chain Lightning")
	e.entitle("chain-lightning")
	e.promote()
	first := e.creature("First", 200, 100, "none")
	other := e.creature("Other", 200, 110, "none")
	crate := e.object("Crate", 120, false, false)
	farCrate := e.object("Far crate", 151, false, false)
	links := map[uuid.UUID][]uuid.UUID{first: {crate, other}, crate: {first, other}}
	e.chain(links)

	// Only an object within 150 feet is offered, as a creature is.
	p := e.prepare(e.spell("chain-lightning", 6))
	offered := func(id uuid.UUID) bool {
		return slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == id })
	}
	if !p.Available || !offered(crate) || offered(farCrate) {
		t.Fatalf("preview: %+v", p.Targets)
	}
	// A bolt leaps to the object from the first creature. 10d8 shows 3 on each
	// die: the object takes all 30 with no save, the creatures fail their saves.
	bolt := receiptAs[srd521.CohortCastReceipt](t, e.confirm(e.request(e.spell("chain-lightning", 6), first, crate, other)))
	if bolt.Total != 30 || len(bolt.Results) != 3 || e.hp(first) != "170" || e.hp(other) != "170" || !strings.Contains(bolt.Results[1].Outcome, "no Dexterity score and fails the save without a roll: takes 30 lightning damage") {
		t.Fatalf("object leap: %+v", bolt)
	}
	// The first bolt may strike an object too; later targets still need the
	// first target's link, and the object can be targeted only once.
	e.refill()
	e.chain(links)
	e.dice.face = 20
	for _, targets := range [][]uuid.UUID{{crate, first, farCrate}, {first, crate, crate}} {
		bad := e.request(e.spell("chain-lightning", 6), targets...)
		bad.ActionID = uuid.New()
		e.refused(bad)
	}
	first4 := receiptAs[srd521.CohortCastReceipt](t, e.confirm(e.request(e.spell("chain-lightning", 6), crate, first, other)))
	if first4.Total != 80 || !strings.Contains(first4.Results[0].Outcome, "takes 80 lightning damage") || !strings.Contains(first4.Results[1].Outcome, "succeeds") || e.hp(first) != "130" {
		t.Fatalf("first bolt on an object: %+v hp=%s", first4, e.hp(first))
	}
}

func TestIntegrationBlindnessDeafness(t *testing.T) {
	e := newCircleEnv(t, "Blindness Deafness")
	e.entitle("blindness-deafness")
	// The spell tracks the target's turns, so it needs an encounter.
	e.unavailable("blindness-deafness:blinded", 2, "No eligible known target")
	rival := startWaveEncounter(t, e, false)

	e.unavailable("blindness-deafness", 2, "Choose")
	e.unavailable("blindness-deafness:blinded", 1, "level 2")
	// One condition only, chosen when casting.
	if p := e.prepare(e.spell("blindness-deafness:blinded,deafened", 2)); p.Available {
		t.Fatalf("both conditions: %+v", p)
	}
	spell := e.cast("blindness-deafness:blinded", 2, rival)
	if !strings.Contains(spell.Results[0].Outcome, "fails the Constitution save") || !strings.Contains(spell.Results[0].Outcome, "is blinded for up to 1 minute") || spell.After != nil || e.concentrating() != "" {
		t.Fatalf("Blindness: %+v", spell)
	}
	if got := e.actorOf(rival); !got.Has(srd521.ConditionBlinded) || len(e.encounter().Afflictions) != 1 {
		t.Fatalf("applied: %+v", got.Instances)
	}

	// The caster's turn forces no save. At the end of its own turn it saves
	// again: a failure keeps the spell.
	turn := e.endTurnWith(3)
	if len(turn.Saves) != 1 || turn.Saves[0].Trigger != "repeat" || turn.Saves[0].Success || turn.Saves[0].CreatureID != rival.String() || !e.actorOf(rival).Has(srd521.ConditionBlinded) {
		t.Fatalf("failed repeat: %+v", turn.Saves)
	}
	// Another source of Blinded stays when its own save succeeds.
	e.mutateEncounter(func(enc *combat.Encounter) {
		for i := range enc.Actors {
			if enc.Actors[i].ID == rival {
				enc.Actors[i].Conditions, _ = enc.Actors[i].WithInstance(srd521.ConditionInstance{ID: "other", Condition: srd521.ConditionBlinded, Source: "srd-5.2.1:content/test/other"})
			}
		}
	})
	turn = e.endTurnWith(20)
	got := e.actorOf(rival)
	if len(turn.Saves) != 1 || !turn.Saves[0].Success || len(e.encounter().Afflictions) != 0 || !got.Has(srd521.ConditionBlinded) || got.HasFromSource(srd521.ConditionBlinded, srd521.BlindnessDeafnessSource) {
		t.Fatalf("successful repeat: %+v %+v", turn.Saves, got.Instances)
	}
	e.refill()

	// A success on the first save leaves nothing; Deafened is its own choice.
	e.dice.face = 20
	if ok := e.cast("blindness-deafness:deafened", 2, rival); !strings.Contains(ok.Results[0].Outcome, "succeeds on the Constitution save") || len(e.encounter().Afflictions) != 0 {
		t.Fatalf("success: %+v", ok)
	}
	e.dice.face = 3
	e.endTurnWith(3)
	e.refill()
	deaf := e.cast("blindness-deafness:deafened", 2, rival)
	if !strings.Contains(deaf.Results[0].Outcome, "is deafened") || !e.actorOf(rival).Has(srd521.ConditionDeafened) {
		t.Fatalf("Deafness: %+v", deaf)
	}
}

func TestIntegrationCharmPersonAndMonster(t *testing.T) {
	e := newCircleEnv(t, "Charms")
	e.entitle("charm-person", "charm-monster")
	rival := startWaveEncounter(t, e, false)

	// Charm Person needs a creature ruled Humanoid; an unstated type isn't
	// offered, and a ruled non-Humanoid looks like a successful save.
	e.unavailable("charm-person", 1, "No eligible")
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,humanoid}','false') WHERE id=$1`, rival)
	beast := e.cast("charm-person", 1, rival)
	if !strings.Contains(beast.Results[0].Outcome, "succeeds") || e.actorOf(rival).Has(srd521.ConditionCharmed) {
		t.Fatalf("non-Humanoid: %+v", beast)
	}
	e.refill()
	e.endTurnWith(3)

	// Charm Monster takes any creature: d20 3 + Wisdom 1 fails DC 15 even with
	// Advantage, and the creature can't attack its charmer.
	monster := e.cast("charm-monster", 4, rival)
	if !strings.Contains(monster.Results[0].Outcome, "Charmed by you") || !e.actorOf(rival).HasFrom(srd521.ConditionCharmed, e.mira.String()) {
		t.Fatalf("Charm Monster: %+v", monster)
	}
	e.refill()
	if turn := e.endTurnWith(3); len(turn.NPC) != 0 || len(turn.Saves) != 0 {
		t.Fatalf("a charmed creature attacked or saved: %+v", turn)
	}
	if e.scalar(`SELECT (properties ? 'srd521_charm_aware')::text FROM npcs WHERE id=$1`, rival) != "false" {
		t.Fatal("the creature knew before the charm ended")
	}

	// The caster's damage ends the charm, and only then does the creature know
	// who charmed it. No receipt names the fact.
	e.dice.face = 20
	bolt := e.cast("fire-bolt", 0, rival)
	if e.actorOf(rival).Has(srd521.ConditionCharmed) || len(e.encounter().Afflictions) != 0 {
		t.Fatalf("damage didn't end the charm: %+v", bolt)
	}
	if aware := e.scalar(`SELECT properties->'srd521_charm_aware'->>'caster_id' FROM npcs WHERE id=$1`, rival); aware != e.mira.String() || strings.Contains(e.encode(bolt), "charm_aware") || strings.Contains(e.encode(bolt), e.mira.String()) {
		t.Fatalf("awareness %q receipt %s", aware, e.encode(bolt))
	}

	// A Humanoid is charmed by Charm Person, which has no condition other
	// than Charmed, and a success on the save leaves nothing.
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,humanoid}','true') WHERE id=$1`, rival)
	e.dice.face = 3
	e.refill()
	e.endTurnWith(3)
	if charm := e.cast("charm-person", 1, rival); !strings.Contains(charm.Results[0].Outcome, "friendly acquaintance") || !e.actorOf(rival).HasFromSource(srd521.ConditionCharmed, srd521.CharmPersonSource) {
		t.Fatalf("Charm Person: %+v", charm)
	}
}

func TestIntegrationAcidArrowHigherSlot(t *testing.T) {
	e := newCircleEnv(t, "Acid Arrow")
	e.entitle("acid-arrow")
	// The second damage waits for the target's turn, so it needs an encounter.
	e.unavailable("acid-arrow", 2, "active encounter")
	rival := startWaveEncounter(t, e, false)
	e.unavailable("acid-arrow", 1, "level 2")

	// A level 3 slot rolls 5d4 (a critical hit doubles it) now and 3d4 at the
	// end of the target's next turn: every die shows 4.
	e.dice.face = 20
	hit := e.cast("acid-arrow", 3, rival)
	if len(hit.Dice) != 10 || hit.Total != 40 || e.hp(rival) != "160" || !strings.Contains(hit.Results[0].Outcome, "3d4 more Acid damage waits for the end of its next turn") {
		t.Fatalf("hit: %+v hp=%s", hit, e.hp(rival))
	}
	if d := e.encounter().Delayed; len(d) != 1 || d[0].Slot != 3 || d[0].Status != srd521.DelayedPending {
		t.Fatalf("delayed: %+v", d)
	}
	e.refill()
	e.endTurnWith(20)
	if d := e.encounter().Delayed; len(d) != 1 || d[0].Status != srd521.DelayedResolved || len(d[0].Dice) != 3 || e.hp(rival) != "148" {
		t.Fatalf("tick: %+v hp=%s", d, e.hp(rival))
	}

	// A miss splashes for half of 5d4 (15, so 7), and nothing follows.
	e.dice.face = 3
	miss := e.cast("acid-arrow", 3, rival)
	if !strings.Contains(miss.Results[0].Outcome, "splashes") || e.hp(rival) != "141" || len(e.encounter().Delayed) != 1 {
		t.Fatalf("miss: %+v hp=%s", miss, e.hp(rival))
	}
}

// defense sets one optional fact of a creature's trusted defense ruling.
func (e *circleEnv) defense(id uuid.UUID, key string, value any) {
	e.t.Helper()
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,ARRAY['srd521_spell_defense',$2]::text[],$3::jsonb) WHERE id=$1`, id, key, e.encode(value))
}
