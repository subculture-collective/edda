//go:build integration

package handlers_test

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The Wizard spell items of tracker #2153 that the cohort carries. The table is
// a level 11 Wizard (Intelligence 10: Proficiency Bonus 4, save DC 12, spell
// attack +4; slots 4, 3, 3, 3, 2 and 1) with these spells in its book, facing the
// spatial fixture's foe at 5 feet. The foe's Wisdom save is +1: a die shows its
// face minus one, so face 3 fails DC 12 and face 20 succeeds.

func newWizardCastTable(t *testing.T, spells ...string) *featureTable {
	t.Helper()
	f := newResourceTable(t, "wizard", 11, 10)
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	f.openFoe()
	book := append([]string{"magic-missile", "shield", "sleep"}, spells...)
	cantrips := []string{"acid-splash", "chill-touch", "dancing-lights", "fire-bolt", "light"}
	f.spend(map[string]any{"spellbook": map[string]any{"cantrips": cantrips, "book": book, "prepared": slices.Concat([]string{"magic-missile", "shield"}, spells)}})
	f.entitleCasting([]string{}, nil)
	f.spellRuled(f.target)
	return f
}

// #1896: Irresistible Dance's successful save. The foe dances until the end of
// its next turn and spends all its movement dancing in place (Speed 0 for that
// turn); a failed save's Charmed condition is not played, so it leaves no effect.
// The preview writes nothing; the cast commits once under failure, a race and a
// replay.
func TestIntegrationIrresistibleDanceSuccess(t *testing.T) {
	f := newWizardCastTable(t, srd521.IrresistibleDanceSpell)
	dance := castIntent(srd521.IrresistibleDanceSpell, 6)
	// A slot below the spell's level and a slot that is not there are refused.
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(castIntent(srd521.IrresistibleDanceSpell, 5), "level 6")
	f.refused(castIntent(srd521.IrresistibleDanceSpell+":attack", 6), "Choose one of your spells")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(dance)
	if !p.Available || campaignSnapshot(t, f.campaign) != before || !strings.Contains(strings.Join(p.Options, " "), "Replaces your current concentration") || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-6", Amount: 1}) {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{20}, actionStages...)
	request, result := f.races(request, 20)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(receipt.Results) != 1 || !strings.Contains(receipt.Results[0].Outcome, "dances comically until the end of its next turn") || receipt.SlotLevel != 6 {
		t.Fatalf("receipt: %+v", receipt)
	}
	f.replays(request, result)

	enc := f.encounter()
	if !enc.Dancing(f.target) || !f.foe().Dancing || f.concentrationOf() == nil || f.concentrationOf().Spell != srd521.IrresistibleDanceSpell {
		t.Fatalf("dance: %+v concentration %+v", enc.TurnEffectsOn(f.target), f.concentrationOf())
	}
	// Its next turn has no movement; it ends as that turn does.
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 3)
	if enc = f.encounter(); !enc.Active().Player || enc.Dancing(f.target) || f.foe().Dancing {
		t.Fatalf("after its turn: dancing %v", enc.Dancing(f.target))
	}
}

// #1897: a failed save leaves the source Charm, no movement, and the
// foe may use its action to repeat Wisdom. A success leaves unrelated Charm.
func TestIntegrationIrresistibleDanceFailureRepeat(t *testing.T) {
	f := newWizardCastTable(t, srd521.IrresistibleDanceSpell)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	// Live encounter distance and line of sight cannot be overridden by stale
	// spell-target facts. Independently violate each, then restore the scene.
	for _, bad := range []struct {
		distance int
		sight    bool
	}{{35, true}, {5, false}} {
		f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			e.Space.DistanceFeet = &bad.distance
			e.Space.LineOfSight = &bad.sight
			return nil
		})
		q := f.previewIntent(castIntent(srd521.IrresistibleDanceSpell, 6))
		if slices.ContainsFunc(q.Targets, func(t game.ActionTarget) bool { return t.ID == f.target }) {
			t.Fatal("out of range or unseen foe offered")
		}
	}
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		d := 5
		seen := true
		e.Space.DistanceFeet = &d
		e.Space.LineOfSight = &seen
		return nil
	})
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(castIntent(srd521.IrresistibleDanceSpell, 6))
	terminal, err := f.featureEngine().PreviewSpellCohort(engine.WithActor(context.Background(), f.actor), f.campaign, srd521.IrresistibleDanceSpell, 6)
	if err != nil || !terminal.Available || !reflect.DeepEqual(terminal.Intent, p.Intent) || !slices.Equal(terminal.Options, p.Options) || terminal.ExpectedRevision != p.ExpectedRevision || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("shared preview: terminal %+v, browser %+v, error %v", terminal, p, err)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{3}, actionStages...)
	request, result := f.races(request, 3)
	f.replays(request, result)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(receipt.Results) != 1 || !strings.Contains(receipt.Results[0].Outcome, "while Charmed") || receipt.SlotLevel != 6 {
		t.Fatalf("cast %+v", receipt)
	}
	source := srd521.SourceID(srd521.IrresistibleDanceSpell)
	if !f.encounter().Dancing(f.target) || !f.foe().HasFromSource(srd521.ConditionCharmed, source) || f.concentrationOf() == nil {
		t.Fatal("missing sourced charm")
	}
	e := f.encounter()
	attack, _, err := e.PlayerAttack()
	if err != nil || !slices.Contains(attack.Advantage, "Irresistible Dance") {
		t.Fatalf("incoming attack %+v %v", attack, err)
	}
	if f.foe().Conditions.SaveDisadvantage("dexterity") != "Irresistible Dance" || f.foe().Conditions.SaveDisadvantage("wisdom") != "" {
		t.Fatal("wrong saving throw rider")
	}
	// Two successive triggered NPC actions repeat the save, not an attack,
	// and do not move even if there is a clear path.
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { d := 15; e.Space.DistanceFeet = &d; return nil })
	p = f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn})
	turn := f.request(p, uuid.Nil)
	f.rollsBack(turn, []int{3}, actionStages[1:]...)
	turn, result = f.races(turn, 3)
	f.replays(turn, result)
	payload := payloadOf(t, result)
	if len(payload.Saves) != 1 || payload.Saves[0].Success || payload.Saves[0].Trigger != "action" || len(payload.NPC) != 0 || !f.encounter().Dancing(f.target) || *f.encounter().Space.DistanceFeet != 15 {
		t.Fatalf("failed repeat %+v", payload)
	}
	turn = f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil)
	result = f.roll(turn, 20)
	f.replays(turn, result)
	payload = payloadOf(t, result)
	if len(payload.Saves) != 1 || !payload.Saves[0].Success || payload.Saves[0].Trigger != "action" || len(payload.NPC) != 0 || f.encounter().Dancing(f.target) || f.foe().HasFromSource(srd521.ConditionCharmed, source) || *f.encounter().Space.DistanceFeet != 15 {
		t.Fatalf("successful repeat %+v", payload)
	}
}

func TestIntegrationIrresistibleDanceCharmImmune(t *testing.T) {
	f := newWizardCastTable(t, srd521.IrresistibleDanceSpell)
	f.rosterFoe(srd521.FoeAnimatedArmor)
	f.spellRuled(f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	p := f.previewIntent(castIntent(srd521.IrresistibleDanceSpell, 6))
	r := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.target), 3))
	if !strings.Contains(r.Results[0].Outcome, "immune to the Charmed condition") || f.encounter().Dancing(f.target) || len(f.encounter().TurnEffectsOn(f.target)) != 0 {
		t.Fatalf("immune %+v", r)
	}
}

func TestIntegrationIrresistibleDanceConcentrationReplacement(t *testing.T) {
	f := newWizardCastTable(t, srd521.IrresistibleDanceSpell, srd521.BlurSpell)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.roll(f.request(f.previewIntent(castIntent(srd521.IrresistibleDanceSpell, 6)), f.target), 3)
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 3)
	p := f.previewIntent(castIntent(srd521.BlurSpell, 2))
	req := f.request(p, f.actor)
	result := f.roll(req)
	f.replays(req, result)
	if f.concentrationOf() == nil || f.concentrationOf().Spell != srd521.BlurSpell || f.encounter().Dancing(f.target) || f.foe().HasFromSource(srd521.ConditionCharmed, srd521.IrresistibleDanceSource) {
		t.Fatal("source survived concentration replacement")
	}
}

// newMinorElementalsTable is a level 7 Druid (slots 4, 3, 3 and 1; Strength 16,
// Proficiency Bonus 3) with the Quarterstaff in hand and Conjure Minor Elementals
// prepared, facing the spatial fixture's foe at 5 feet.
func newMinorElementalsTable(t *testing.T) (*featureTable, uuid.UUID) {
	t.Helper()
	f := newDruidChoiceTable(t, 7, map[string]any{}, srd521.ConjureMinorElementalsSpell)
	f.openFoe()
	staff := f.equip("quarterstaff", "Quarterstaff")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	return f, staff
}

func (f *featureTable) foeHP() int { return f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) }

// #1853: Conjure Minor Elementals adds 2d8 of the chosen type to a weapon attack
// that hits a creature within 15 feet. Nothing is added without the live spell,
// a hit or a target in the Emanation. The cast spends the slot and
// the Concentration (saved with the slot level) once under failure, a race and a
// replay, and the preview writes nothing.
func TestIntegrationConjureMinorElementalsAddsChosenDamage(t *testing.T) {
	f, staff := newMinorElementalsTable(t)
	// Not live: the type is refused, and the plain attack offers no hint.
	f.refused(attackIntent(staff, "elemental-fire"), "needs the spell live")
	if p := f.previewIntent(attackIntent(staff)); !p.Available || strings.Contains(strings.Join(p.Options, " "), "Conjure Minor Elementals") {
		t.Fatalf("plain preview: %+v", p)
	}
	spell := castIntent(srd521.ConjureMinorElementalsSpell, 4)
	f.refused(castIntent(srd521.ConjureMinorElementalsSpell, 3), "level 4")
	f.refused(castIntent(srd521.ConjureMinorElementalsSpell+":fire", 4), "Choose one of your spells")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(spell)
	if !p.Available || campaignSnapshot(t, f.campaign) != before || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-4", Amount: 1}) {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.actor)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(receipt.Results) != 1 || !strings.Contains(receipt.Results[0].Outcome, "extra 2d8 Acid, Cold, Fire or Lightning damage") || receipt.SlotLevel != 4 {
		t.Fatalf("receipt: %+v", receipt)
	}
	f.replays(request, result)
	c := f.concentrationOf()
	now := f.clock()
	if c == nil || c.Spell != srd521.ConjureMinorElementalsSpell || c.Choice != "4" || c.ExpiresAt-c.StartedAt != 600 || srd521.MinorElementalsSlot(c, now) != 4 {
		t.Fatalf("concentration: %+v", c)
	}

	// Its action is spent; the attack waits for the next turn.
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 3)
	hint := f.previewIntent(attackIntent(staff))
	if options := strings.Join(hint.Options, " "); !hint.Available || !strings.Contains(options, "extra 2d8 fire damage") || !strings.Contains(options, "+elemental-fire") {
		t.Fatalf("hint: %+v", hint)
	}
	named := f.previewIntent(attackIntent(staff, "elemental-fire"))
	if !named.Available || !strings.Contains(strings.Join(named.Options, " "), "extra 2d8 fire damage") {
		t.Fatalf("named: %+v", named)
	}

	// A hit: d20 15, the staff's d6 3 (+3), then 2d8 of 5 and 6 in Fire.
	hp := f.foeHP()
	hit := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, staff.String()+"+elemental-fire", f.target, 15, 3, 5, 6))
	me := hit.MinorElementals
	if me == nil || me.Damage != 11 || me.DamageType != "fire" || !slices.Equal(me.Dice, []int{5, 6}) || me.Taken != 11 || hit.Damage != 6 || f.foeHP() != hp-17 {
		t.Fatalf("hit: %+v extra %+v hp %d -> %d", hit, me, hp, f.foeHP())
	}
	if !slices.Contains(hit.SourceIDs, srd521.MinorElementalsSource) {
		t.Fatalf("sources: %v", hit.SourceIDs)
	}
	// Without a type it is Fire, which the caster hasn't changed; a miss adds nothing.
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 3)
	hp = f.foeHP()
	plain := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, staff.String(), f.target, 15, 3, 1, 2))
	if me := plain.MinorElementals; me == nil || me.DamageType != "fire" || me.Taken != 3 || f.foeHP() != hp-9 {
		t.Fatalf("plain: %+v hp %d -> %d", plain, hp, f.foeHP())
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 3)
	missed := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, staff.String()+"+elemental-cold", f.target, 1))
	if missed.MinorElementals != nil || missed.Outcome == "hit" {
		t.Fatalf("miss: %+v", missed)
	}
}

// A foe outside the Emanation takes nothing extra, and ending the Concentration
// ends the effect (#1853).
func TestIntegrationConjureMinorElementalsEmanationAndConcentration(t *testing.T) {
	f, _ := newMinorElementalsTable(t)
	jav := f.equip("javelin", "Javelin")
	f.roll(f.request(f.previewIntent(castIntent(srd521.ConjureMinorElementalsSpell, 4)), f.actor))
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 3)
	// The foe stands 20 feet off, outside the 15-foot Emanation: a thrown
	// Javelin hits it and adds nothing.
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { d := 20; e.Space.DistanceFeet = &d; return nil })
	hp := f.foeHP()
	far := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, jav.String()+"+throw+elemental-acid", f.target, 15, 3))
	if far.MinorElementals != nil || f.foeHP() >= hp || f.foeHP() != hp-far.Damage {
		t.Fatalf("far: %+v hp %d -> %d", far, hp, f.foeHP())
	}
	// The Emanation reaches 15 feet exactly; the foe at 20 feet makes no attack.
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil))
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { d := 15; e.Space.DistanceFeet = &d; return nil })
	jav2 := f.alsoEquip("javelin", "Javelin")
	edge := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, jav2.String()+"+throw+elemental-lightning", f.target, 15, 3, 4, 4))
	if edge.MinorElementals == nil || edge.MinorElementals.Damage != 8 || edge.MinorElementals.DamageType != "lightning" {
		t.Fatalf("edge: %+v", edge)
	}
	// Ending the Concentration leaves the option unavailable.
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil))
	f.exec(`UPDATE player_characters SET stats=stats#-'{srd521,casting,concentration}' WHERE id=$1`, f.actor)
	spare := f.alsoEquip("quarterstaff", "Quarterstaff")
	f.refused(attackIntent(spare, "elemental-fire"), "needs the spell live")
}

// #1855: the already qualified weapon-hit owner uses the saved actual higher
// slot. Its damage increases 1d8 per slot above 4, including on a Critical Hit.
func TestIntegrationConjureMinorElementalsUpcast(t *testing.T) {
	f := newDruidChoiceTable(t, 9, map[string]any{}, srd521.ConjureMinorElementalsSpell)
	f.openFoe()
	staff := f.equip("quarterstaff", "Quarterstaff")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(castIntent(srd521.ConjureMinorElementalsSpell, 6), "slot")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(castIntent(srd521.ConjureMinorElementalsSpell, 5))
	if !p.Available || campaignSnapshot(t, f.campaign) != before || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-5", Amount: 1}) {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.actor)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if receipt.SlotLevel != 5 || f.concentrationOf().Choice != "5" || !strings.Contains(receipt.Results[0].Outcome, "extra 3d8") || f.resources(f.sheet())["spell-slot-5"] != "0/1" {
		t.Fatalf("upcast %+v %v", receipt, f.resources(f.sheet()))
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 3)
	a := attackIntent(staff, "elemental-fire")
	preview := f.previewIntent(a)
	terminal, err := f.engine().PreviewWeaponAttack(engine.WithActor(context.Background(), f.actor), f.campaign, staff, "elemental-fire")
	if err != nil || !terminal.Available || !reflect.DeepEqual(terminal.Intent, preview.Intent) || terminal.ExpectedRevision != preview.ExpectedRevision || !slices.Equal(terminal.Options, preview.Options) || !strings.Contains(strings.Join(preview.Options, " "), "extra 3d8 fire") {
		t.Fatalf("parity terminal %+v %v browser %+v", terminal, err, preview)
	}
	attack := f.request(preview, f.target)
	hp := f.foeHP()
	faces := []int{15, 3, 4, 5, 6}
	f.rollsBack(attack, faces, append(slices.Clone(actionStages[1:]), [2]string{"npcs", "UPDATE"})...)
	attack, res := f.races(attack, faces...)
	hit := receiptAs[srd521.AttackReceipt](t, res)
	if hit.MinorElementals == nil || !slices.Equal(hit.MinorElementals.Dice, []int{4, 5, 6}) || hit.MinorElementals.Taken != 15 || f.foeHP() != hp-hit.Damage-15 {
		t.Fatalf("upcast damage %+v", hit)
	}
	f.replays(attack, res)
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 3)
	missed := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, staff.String()+"+elemental-cold", f.target, 1))
	if missed.MinorElementals != nil {
		t.Fatalf("miss added damage %+v", missed)
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 3)
	critical := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, staff.String()+"+elemental-lightning", f.target, 20, 1, 1, 1, 1, 1, 1, 1, 1))
	if critical.MinorElementals == nil || len(critical.MinorElementals.Dice) != 6 || critical.MinorElementals.Damage != 6 {
		t.Fatalf("critical %+v", critical)
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 3)
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { d := 20; e.Space.DistanceFeet = &d; return nil })
	javelin := f.equip("javelin", "Javelin")
	far := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, javelin.String()+"+throw+elemental-acid", f.target, 15, 3))
	if far.MinorElementals != nil {
		t.Fatalf("outside the emanation: %+v", far)
	}
	// A Wizard's permitted higher-slot cast persists the same scale.
	w := newWizardCastTable(t, srd521.ConjureMinorElementalsSpell)
	w.act(combat.EncounterStart, "", w.target, 18, 1)
	wp := w.previewIntent(castIntent(srd521.ConjureMinorElementalsSpell, 6))
	if !wp.Available || !slices.Contains(wp.Costs, game.ActionCost{ResourceID: "spell-slot-6", Amount: 1}) {
		t.Fatalf("Wizard higher slot preview: %+v", wp)
	}
	wr := receiptAs[srd521.CohortCastReceipt](t, w.roll(w.request(wp, w.actor)))
	if wr.SlotLevel != 6 || w.concentrationOf().Choice != "6" || !strings.Contains(wr.Results[0].Outcome, "extra 4d8") {
		t.Fatalf("Wizard higher slot cast: %+v", wr)
	}
}

// Conjure Minor Elementals adds its damage to a spell attack roll and an Unarmed Strike
// too. The caster chooses the type for the attacks to come without an action.
func TestIntegrationConjureMinorElementalsEveryAttack(t *testing.T) {
	f := newWizardCastTable(t, srd521.ConjureMinorElementalsSpell)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	next := func() {
		t.Helper()
		f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 1)
	}
	cold := castIntent(srd521.ConjureMinorElementalsSpell+":strike-with-cold", 0)
	f.refused(cold, "concentration is required")
	f.roll(f.request(f.previewIntent(castIntent(srd521.ConjureMinorElementalsSpell, 5)), f.actor))
	// The action is spent, but choosing the type takes none, and no slot either.
	before, budget := f.resources(f.sheet()), f.encounter().Budget
	p := f.previewIntent(cold)
	if len(p.Costs) != 0 {
		t.Fatalf("the choice costs %+v", p.Costs)
	}
	request := f.request(p, f.actor)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	if got := f.concentrationOf(); got.Choice != "5:cold" || !reflect.DeepEqual(f.resources(f.sheet()), before) || f.encounter().Budget != budget {
		t.Fatalf("chosen: %+v, resources %v, budget %+v", got, f.resources(f.sheet()), f.encounter().Budget)
	}
	next()

	// Chill Touch: d20 15, 3d10 and then 3d8 Cold.
	touch := f.previewIntent(castIntent("chill-touch", 0))
	if !strings.Contains(strings.Join(touch.Options, " "), "extra 3d8 cold damage") {
		t.Fatalf("Chill Touch preview: %+v", touch.Options)
	}
	hp := f.foeHP()
	hit := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(touch, f.target), 15, 1, 2, 3, 4, 5, 6))
	if !strings.Contains(hit.Results[0].Outcome, "Conjure Minor Elementals adds 15 Cold: 4 + 5 + 6") || f.foeHP() != hp-21 {
		t.Fatalf("Chill Touch: %+v, hp %d -> %d", hit.Results, hp, f.foeHP())
	}
	next()
	hp = f.foeHP()
	missed := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(castIntent("chill-touch", 0)), f.target), 1))
	if strings.Contains(missed.Results[0].Outcome, "Elementals") || f.foeHP() != hp {
		t.Fatalf("missed: %+v", missed.Results)
	}
	next()

	// An Unarmed Strike with another type.
	f.roll(f.request(f.previewIntent(castIntent(srd521.ConjureMinorElementalsSpell+":strike-with-acid", 0)), f.actor))
	hp = f.foeHP()
	strike := receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, srd521.UnarmedDamage, f.target, 19, 7, 7, 7)).Attack
	if me := strike.MinorElementals; me == nil || me.DamageType != "acid" || me.Taken != 21 || f.foeHP() != hp-21-strike.Damage {
		t.Fatalf("Unarmed Strike: %+v %+v, hp %d -> %d", strike, me, hp, f.foeHP())
	}
	next()

	// A creature farther than 15 feet away isn't in the Emanation.
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { d := 20; e.Space.DistanceFeet = &d; return nil })
	bolt := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(castIntent("fire-bolt", 0)), f.target), 15, 1, 1, 1))
	if strings.Contains(bolt.Results[0].Outcome, "Elementals") {
		t.Fatalf("Fire Bolt from 20 feet: %+v", bolt.Results)
	}
}
