//go:build integration

package handlers_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// newMetamagicTable is a level 10 Sorcerer (Charisma 16: spell attack +7, save
// DC 15, 10 Sorcery Points) that knows these four Metamagic options and can
// cast spells, with the foe ruled for spells at 5 feet. Burning Hands' ruled
// area holds the foe.
func newMetamagicTable(t *testing.T, known []string, spells ...string) *featureTable {
	t.Helper()
	f := newSorcererTable(t, 10)
	f.entitleCasting(spells, nil)
	f.spend(map[string]any{"metamagic": known})
	f.spellRuled(f.target)
	area := map[string]any{"profile": "spell-area-v1", "location_id": f.location(), "hidden": false, "distance_feet": 0, "clear_path": true, "size_feet": 15, "creature_ids": []uuid.UUID{f.target}, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, map[string]any{"burning-hands": area}))
	return f
}

func (f *featureTable) sorceryPoints() string {
	f.t.Helper()
	return f.resources(f.sheet())["sorcery-points"]
}

func castIntent(entry string, slot int) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.SpellCast, EntryID: entry, SlotLevel: slot}
}

// #1191: the Sorcerer chooses its level's two Metamagic options through the
// Sorcerer choice action: an inert preview, one commit under rollback, races
// and replay, and no more than the table gives.
func TestIntegrationSorcererLearnsMetamagic(t *testing.T) {
	f := newSorcererTable(t, 5)
	f.entitleCasting([]string{"fire-bolt"}, nil)
	f.spellRuled(f.target)
	f.refused(sorcererChoice("learn-metamagic/seeking-spell"), "A Sorcerer choice is")
	f.refused(sorcererChoice("learn-metamagic/seeking-spell/seeking-spell"), "distinct printed option")
	// Nothing known yet: a cast with an option is refused.
	f.refused(castIntent("fire-bolt+seeking-spell", 0), "not one you know")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(sorcererChoice("learn-metamagic/seeking-spell/empowered-spell"))
	if !p.Available || campaignSnapshot(t, f.campaign) != before || !strings.Contains(strings.Join(p.Options, " "), "Metamagic options seeking-spell, empowered-spell") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, choiceStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.CreationChoiceReceipt](t, result)
	if receipt.Sorcerer == nil || !slices.Equal(receipt.Sorcerer.Added, []string{"seeking-spell", "empowered-spell"}) {
		t.Fatalf("receipt: %+v", receipt.Sorcerer)
	}
	f.replays(request, result)
	if got := f.ledger().Metamagic; !slices.Equal(got, []string{"seeking-spell", "empowered-spell"}) {
		t.Fatalf("saved %v", got)
	}
	f.refused(sorcererChoice("learn-metamagic/careful-spell/subtle-spell"), "table gives 2 and you know 2")
	if p := f.cast("fire-bolt+seeking-spell", 0); !p.Available {
		t.Fatalf("a known option: %+v", p)
	}
}

// #1191: Seeking Spell rerolls a missed Fire Bolt and spends its point only
// then; Empowered Spell rerolls the low damage die. The preview prices the
// options and writes nothing; the points go with the cast in one commit.
func TestIntegrationSeekingAndEmpoweredFireBolt(t *testing.T) {
	f := newMetamagicTable(t, []string{"seeking-spell", "empowered-spell", "distant-spell", "quickened-spell"}, "fire-bolt", "shocking-grasp")
	entry := "fire-bolt+seeking-spell+empowered-spell"

	before := campaignSnapshot(t, f.campaign)
	p := f.cast(entry, 0)
	options := strings.Join(p.Options, " ")
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.ResourceSorceryPoints, Amount: 1}) || !strings.Contains(options, "Empowered Spell (1)") || !strings.Contains(options, "Seeking Spell: if the attack roll misses") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	// d20 2 + 7 misses AC 14; Seeking rolls 12 (19 hits); 2d10 show 1 and 9,
	// and Empowered rolls the 1 again: 7. 7 + 9 = 16.
	faces := []int{2, 12, 1, 9, 7}
	request := f.request(p, f.target)
	f.rollsBack(request, faces, actionStages...)
	request, result := f.races(request, faces...)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(receipt.Results) != 1 || receipt.Total != 16 || !slices.Equal(receipt.Dice, []int{7, 9}) {
		t.Fatalf("receipt: %+v", receipt)
	}
	outcome := receipt.Results[0].Outcome
	if !strings.Contains(outcome, "Seeking Spell rolls the miss, d20 2, again") || !strings.Contains(outcome, "Empowered Spell rolls 1 again: 7") || !strings.HasPrefix(outcome, "hit (d20 12") {
		t.Fatalf("outcome: %s", outcome)
	}
	if m := receipt.Metamagic; m == nil || m.SeekingRoll == nil || m.SeekingRoll.NewFace != 12 || m.SeekingRoll.BeforeDie != 2 || m.PointsBefore != 10 || m.PointsAfter != 8 || f.ledger().SorceryPointsSpent != 2 || f.sorceryPoints() != "8/10" {
		t.Fatalf("points: %+v ledger %d", receipt.Metamagic, f.ledger().SorceryPointsSpent)
	}
	f.replays(request, result)

	// A hit needs no Seeking Spell, so it costs nothing.
	hit := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("fire-bolt+seeking-spell", 0), f.target), 15, 4, 4))
	if hit.Metamagic == nil || hit.Metamagic.SeekingRoll != nil || hit.Metamagic.PointsAfter != 8 || f.sorceryPoints() != "8/10" || !strings.Contains(hit.Reason, "Seeking Spell was not needed") {
		t.Fatalf("hit: %+v", hit)
	}

	// Distant Spell: Shocking Grasp (Touch) reaches the foe 20 feet away.
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,distance_feet}','20') WHERE id=$1`, f.target)
	f.refused(castIntent("shocking-grasp", 0), "No eligible known target")
	grasp := f.cast("shocking-grasp+distant-spell", 0)
	if !grasp.Available || len(grasp.Targets) != 1 || grasp.Targets[0].ID != f.target {
		t.Fatalf("Distant Shocking Grasp: %+v", grasp)
	}
	f.roll(f.request(grasp, f.target), 15, 3, 3)
	if f.sorceryPoints() != "7/10" {
		t.Fatalf("Distant cost: %s", f.sorceryPoints())
	}

	// Refusals: an unknown option, two ordinary options, a misspelling,
	// Quickened outside an encounter and too few points.
	for entry, want := range map[string]string{
		"fire-bolt+careful-spell=" + f.target.String(): "not one you know",
		"fire-bolt+distant-spell+quickened-spell":      "one Metamagic option",
		"fire-bolt+bogus-spell":                        "Choose one of the entitled spells",
		"fire-bolt+quickened-spell":                    "only an active encounter",
	} {
		f.refused(castIntent(entry, 0), want)
	}
	f.spend(map[string]any{"sorcery_points_spent": 9})
	f.refused(castIntent(entry, 0), "cost 2 Sorcery Points and you have 1")
}

// #1191: Careful Spell spares the named creature in Burning Hands' area;
// Heightened Spell gives it Disadvantage on the save; Empowered Spell rerolls
// the low damage dice. One ordinary option per spell.
func TestIntegrationCarefulHeightenedAndEmpoweredBurningHands(t *testing.T) {
	f := newMetamagicTable(t, []string{"careful-spell", "heightened-spell", "empowered-spell", "subtle-spell"}, "burning-hands")
	hp := func() int { return f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) }
	start := hp()
	foe := f.target.String()

	for entry, want := range map[string]string{
		"burning-hands+careful-spell":                                          "names 1 to 3 creatures",
		"burning-hands+careful-spell=" + f.actor.String():                      "not in the spell's area",
		"burning-hands+heightened-spell=" + foe + "," + f.actor.String():       "names 1 to 1 creatures",
		"burning-hands+careful-spell=" + foe + "+heightened-spell=" + foe:      "one Metamagic option",
		"burning-hands+careful-spell=" + foe + "+careful-spell=" + foe:         "Choose one of the entitled spells",
		"burning-hands+empowered-spell+seeking-spell":                          "not one you know",
		"burning-hands+careful-spell=" + uuid.NewString() + "+empowered-spell": "not in the spell's area",
	} {
		f.refused(castIntent(entry, 1), want)
	}

	// Careful: no save is rolled and no damage taken; 1 point.
	before := campaignSnapshot(t, f.campaign)
	p := f.cast("burning-hands+careful-spell="+foe, 1)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.ResourceSorceryPoints, Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("Careful preview: %+v", p)
	}
	request := f.request(p, f.actor)
	f.rollsBack(request, []int{2, 2, 2}, actionStages...)
	request, result := f.races(request, 2, 2, 2)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(receipt.Results) != 1 || !strings.Contains(receipt.Results[0].Outcome, "succeeds on the Dexterity save (Careful Spell): no damage") || hp() != start || f.sorceryPoints() != "9/10" {
		t.Fatalf("Careful: %+v hp %d", receipt.Results, hp())
	}
	f.replays(request, result)

	// Heightened: two d20s (18 and 3), the lower kept: 3 + 1 fails DC 15;
	// 3d6 of 2s is 6 Fire damage. 2 points.
	heightened := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("burning-hands+heightened-spell="+foe, 1), f.actor), 2, 2, 2, 18, 3))
	if !strings.Contains(heightened.Results[0].Outcome, "fails the Dexterity save (Heightened Spell, with Disadvantage): takes 6") || hp() != start-6 || f.sorceryPoints() != "7/10" {
		t.Fatalf("Heightened: %+v hp %d", heightened.Results, hp())
	}

	// Empowered: 1, 2 and 6 rolled; the 1 and 2 are rolled again (5 and 5),
	// 16 in all; a save of 18 + 1 halves it to 8. 1 point.
	empowered := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("burning-hands+empowered-spell", 1), f.actor), 1, 2, 6, 5, 5, 18))
	if empowered.Total != 16 || !slices.Equal(empowered.Dice, []int{5, 5, 6}) || hp() != start-6-8 || f.sorceryPoints() != "6/10" || !slices.ContainsFunc(empowered.Results, func(r srd521.CohortResult) bool {
		return r.Target == "Empowered Spell" && r.Outcome == "rolls 1, 2 again: 5, 5"
	}) {
		t.Fatalf("Empowered: %+v hp %d", empowered, hp())
	}
}

// #1191: Quickened Spell makes Fire Bolt a Bonus Action in an encounter and
// locks out a level 1 or higher spell for the turn; Subtle Spell casts without
// components; Extended Spell doubles Blur's concentration.
func TestIntegrationQuickenedSubtleAndExtended(t *testing.T) {
	f := newMetamagicTable(t, []string{"quickened-spell", "subtle-spell", "extended-spell", "distant-spell"}, "fire-bolt", "burning-hands", "blur")

	// Subtle: with no Verbal or Somatic component available, only the Subtle
	// cast is offered.
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(jsonb_set(stats,'{srd521,casting,verbal}','false'),'{srd521,casting,somatic}','false'),'{srd521,casting,focus}','false') WHERE id=$1`, f.actor)
	if p := f.cast("blur", 2); p.Available {
		t.Fatalf("Blur without components: %+v", p)
	}
	// Extended Blur, cast subtly is two ordinary options: refused.
	f.refused(castIntent("blur+subtle-spell+extended-spell", 2), "one Metamagic option")
	f.roll(f.request(f.cast("fire-bolt+subtle-spell", 0), f.target), 15, 3, 3)
	if f.sorceryPoints() != "9/10" {
		t.Fatalf("Subtle cost: %s", f.sorceryPoints())
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(jsonb_set(stats,'{srd521,casting,verbal}','true'),'{srd521,casting,somatic}','true'),'{srd521,casting,focus}','true') WHERE id=$1`, f.actor)

	// Extended: 1 minute becomes 2, with Advantage on the concentration saves.
	now := f.clock()
	p := f.cast("blur+extended-spell", 2)
	request := f.request(p, f.actor)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	if c := f.savedBuild().Casting.Concentration; c == nil || c.Spell != "blur" || c.ExpiresAt != now+120 || !c.Extended || f.sorceryPoints() != "8/10" {
		t.Fatalf("Extended Blur: %+v", c)
	}

	// Quickened: a Bonus Action in an encounter, then no level 1 spell.
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	quick := f.cast("fire-bolt+quickened-spell", 0)
	if !quick.Available || !slices.Contains(quick.Costs, game.ActionCost{ResourceID: "bonus-action", Amount: 1}) || !slices.Contains(quick.Costs, game.ActionCost{ResourceID: srd521.ResourceSorceryPoints, Amount: 2}) {
		t.Fatalf("Quickened preview: %+v", quick)
	}
	request = f.request(quick, f.target)
	f.rollsBack(request, []int{15, 3, 3}, actionStages...)
	request, result = f.races(request, 15, 3, 3)
	f.replays(request, result)
	budget := f.encounter().Budget
	if budget.BonusAction || !budget.Action || !budget.Quickened || f.sorceryPoints() != "6/10" {
		t.Fatalf("Quickened budget: %+v points %s", budget, f.sorceryPoints())
	}
	f.refused(castIntent("burning-hands", 1), "Quickened Spell this turn")
	f.refused(castIntent("fire-bolt+quickened-spell", 0), "bonus action already spent")
	if p := f.cast("fire-bolt", 0); !p.Available {
		t.Fatalf("a cantrip with the Action after Quickened: %+v", p)
	}
}

func TestIntegrationSubtleSpellComponentBoundaries(t *testing.T) {
	f := newMetamagicTable(t, []string{"subtle-spell", "distant-spell", "careful-spell", "heightened-spell"}, "invisibility", "chromatic-orb", "stoneskin")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(jsonb_set(stats,'{srd521,casting,verbal}','false'),'{srd521,casting,somatic}','false'),'{srd521,casting,focus}','false') WHERE id=$1`, f.actor)
	f.refused(castIntent("chromatic-orb:fire+subtle-spell", 1), "Material component")
	f.refused(castIntent("stoneskin+subtle-spell", 4), "Material component")
	f.refused(castIntent("invisibility+subtle-spell", 1), "level 2")
	f.refused(castIntent("invisibility", 2), "verbal")
	before := campaignSnapshot(t, f.campaign)
	p := f.cast("invisibility+subtle-spell", 2)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.ResourceSorceryPoints, Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	terminal, err := f.engine().PreviewSpellCohort(engine.WithActor(t.Context(), f.actor), f.campaign, "invisibility+subtle-spell", 2)
	f.must(err)
	if terminal == nil || !terminal.Available || terminal.ExpectedRevision != p.ExpectedRevision {
		t.Fatalf("terminal preview: %+v", terminal)
	}
	request := f.request(p, f.actor)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if receipt.Metamagic == nil || receipt.Metamagic.Total != 1 || receipt.After == nil || receipt.After.Spell != "invisibility" || f.sorceryPoints() != "9/10" {
		t.Fatalf("receipt: %+v, points %s", receipt, f.sorceryPoints())
	}
}

func TestIntegrationDistantSpellTypedRange(t *testing.T) {
	f := newMetamagicTable(t, []string{"distant-spell", "subtle-spell", "careful-spell", "heightened-spell"}, "ray-of-frost", "shocking-grasp", "blur", "vampiric-touch")
	const ranged = "ray-of-frost+distant-spell"
	const touch = "shocking-grasp+distant-spell"
	distance := func(feet int) {
		f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,distance_feet}',to_jsonb($2::int)) WHERE id=$1`, f.target, feet)
	}
	f.refused(castIntent("blur+distant-spell", 2), "has no qualified Touch")
	f.refused(castIntent("vampiric-touch+distant-spell", 3), "has no qualified Touch")
	distance(121)
	f.refused(castIntent(ranged, 0), "No eligible known target")
	distance(120)
	f.refused(castIntent("ray-of-frost", 0), "No eligible known target")
	before := campaignSnapshot(t, f.campaign)
	p := f.cast(ranged, 0)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.target || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.ResourceSorceryPoints, Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("distance preview: %+v", p)
	}
	terminal, err := f.engine().PreviewSpellCohort(engine.WithActor(t.Context(), f.actor), f.campaign, ranged, 0)
	f.must(err)
	if terminal == nil || !terminal.Available || terminal.ExpectedRevision != p.ExpectedRevision {
		t.Fatalf("terminal: %+v", terminal)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{15, 3, 3}, actionStages...)
	request, result := f.races(request, 15, 3, 3)
	f.replays(request, result)
	if receipt := receiptAs[srd521.CohortCastReceipt](t, result); receipt.Metamagic == nil || receipt.Metamagic.Total != 1 || f.sorceryPoints() != "9/10" {
		t.Fatalf("ranged receipt: %+v", receipt)
	}
	distance(31)
	f.refused(castIntent(touch, 0), "No eligible known target")
	distance(30)
	f.refused(castIntent("shocking-grasp", 0), "No eligible known target")
	if p := f.cast(touch, 0); !p.Available || len(p.Targets) != 1 {
		t.Fatalf("Touch at 30: %+v", p)
	}
}

func TestIntegrationCarefulSpellProjectsOnlyVisibleRecipients(t *testing.T) {
	f := newMetamagicTable(t, []string{"careful-spell", "subtle-spell", "distant-spell", "heightened-spell"}, "fireball")
	f.entitleCasting([]string{"fireball"}, map[string]int{"fireball": 5})
	const bare = "fireball+careful-spell"
	add := func(name string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(t.Context(), `INSERT INTO npcs(campaign_id,name,hp,alive,location_id,properties)
			VALUES($1,$2,60,true,$3,'{}') RETURNING id`, f.campaign, name, f.location()).Scan(&id))
		f.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved)
			SELECT $1::uuid,MAX(turn_number)+1,'Arrive','game_action','A creature waits.',$2::uuid[] FROM session_logs WHERE campaign_id=$1`, f.campaign, []uuid.UUID{id})
		f.spellRuled(id)
		return id
	}
	second, third, unseen := add("Second"), add("Third"), add("Unseen member")
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,line_of_sight}','false') WHERE id=$1`, unseen)
	area := func(ids ...uuid.UUID) {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas,fireball,creature_ids}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, ids))
	}
	area(f.target, second, third, unseen)
	before := campaignSnapshot(t, f.campaign)
	p := f.cast(bare, 3)
	if p.Available || p.CarefulRecipients == nil || p.CarefulRecipients.Limit != 3 || len(p.CarefulRecipients.Targets) != 3 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	for _, candidate := range p.CarefulRecipients.Targets {
		if candidate.ID == unseen || candidate.Label == "Unseen member" {
			t.Fatalf("invisible target disclosed: %+v", candidate)
		}
	}
	for _, target := range p.Targets {
		if strings.Contains(target.Label, "Unseen member") {
			t.Fatalf("invisible target disclosed in area label: %+v", target)
		}
	}
	f.refused(castIntent(bare+"="+unseen.String(), 3), "not visible")
	f.refused(castIntent(bare+"="+strings.Join([]string{f.target.String(), second.String(), third.String(), unseen.String()}, ","), 3), "names 1 to 3")
	area(f.target, second, third)
	entry := bare + "=" + strings.Join([]string{f.target.String(), second.String(), third.String()}, ",")
	terminal, err := f.engine().PreviewSpellCohort(engine.WithActor(t.Context(), f.actor), f.campaign, entry, 3)
	f.must(err)
	if terminal == nil || !terminal.Available {
		t.Fatalf("terminal final: %+v", terminal)
	}
	request := f.request(terminal, f.actor)
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,line_of_sight}','false') WHERE id=$1`, second)
	if _, err = f.engine().ConfirmAction(t.Context(), f.campaign, request); err == nil {
		t.Fatal("stale sight was accepted")
	}
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,line_of_sight}','true') WHERE id=$1`, second)
	request = f.request(f.cast(entry, 3), f.actor)
	f.rollsBack(request, []int{2, 2, 2, 2, 2, 2, 2, 2}, actionStages...)
	request, result := f.races(request, 2, 2, 2, 2, 2, 2, 2, 2)
	f.replays(request, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(r.Results) != 3 || r.Metamagic == nil || r.Metamagic.Total != 1 || f.sorceryPoints() != "9/10" || r.SlotsAfter != r.SlotsBefore-1 {
		t.Fatalf("receipt: %+v", r)
	}
	for _, affected := range r.Results {
		if !strings.Contains(affected.Outcome, "Careful Spell): no damage") {
			t.Fatalf("not protected: %+v", affected)
		}
	}
}

func TestIntegrationIncarnateCarefulAndHeightened(t *testing.T) {
	f := newMetamagicTable(t, []string{"careful-spell", "heightened-spell", "subtle-spell", "quickened-spell"}, "burning-hands", "fire-bolt")
	var second uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO npcs(campaign_id,name,hp,alive,location_id,properties) VALUES($1,'Second',60,true,$2,'{}') RETURNING id`, f.campaign, f.location()).Scan(&second))
	f.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) SELECT $1::uuid,MAX(turn_number)+1,'Arrive','game_action','A creature waits.',$2::uuid[] FROM session_logs WHERE campaign_id=$1`, f.campaign, []uuid.UUID{second})
	f.spellRuled(second)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas,burning-hands,creature_ids}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, []uuid.UUID{f.target, second}))
	pair := "burning-hands+careful-spell=" + f.target.String() + "+heightened-spell=" + second.String()
	f.refused(castIntent(pair, 1), "one Metamagic option")
	f.spend(map[string]any{"innate_sorcery_until": f.clock() + 60})
	before := campaignSnapshot(t, f.campaign)
	bare := f.cast("burning-hands+careful-spell+heightened-spell", 1)
	if bare.Available || bare.CarefulRecipients == nil || len(bare.CarefulRecipients.Targets) != 2 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("paired discovery: %+v", bare)
	}
	f.refused(castIntent(pair+"+subtle-spell", 1), "two Metamagic options")
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,line_of_sight}','false') WHERE id=$1`, second)
	f.refused(castIntent(pair, 1), "not visible")
	f.spellRuled(second)
	p := f.cast(pair, 1)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.ResourceSorceryPoints, Amount: 3}) {
		t.Fatalf("combined preview: %+v", p)
	}
	hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	req := f.request(p, f.actor)
	f.rollsBack(req, []int{2, 2, 2, 18, 3}, actionStages...)
	req, result := f.races(req, 2, 2, 2, 18, 3)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if r.Metamagic == nil || !r.Metamagic.Incarnate || r.Metamagic.Total != 3 || !slices.Equal(r.Metamagic.Charges, []srd521.MetamagicCharge{{Option: "careful-spell", Points: 1}, {Option: "heightened-spell", Points: 2}}) || f.sorceryPoints() != "7/10" ||
		!slices.ContainsFunc(r.Results, func(x srd521.CohortResult) bool { return strings.Contains(x.Outcome, "Careful Spell") }) ||
		!slices.ContainsFunc(r.Results, func(x srd521.CohortResult) bool {
			return strings.Contains(x.Outcome, "Heightened Spell, with Disadvantage")
		}) ||
		f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp || f.number(`SELECT hp FROM npcs WHERE id=$1`, second) != 54 {
		t.Fatalf("paired effects/point receipt: %+v", r)
	}
	f.replays(req, result)
}

func TestIntegrationIncarnateDoesNotBypassQuickenedTurn(t *testing.T) {
	f := newMetamagicTable(t, []string{"quickened-spell", "subtle-spell", "distant-spell", "careful-spell"}, "fire-bolt", "burning-hands")
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	w := f.item("Wand of Magic Missiles", `{"srd521_id":"wand-of-magic-missiles","srd521_charges":7}`, true)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.spend(map[string]any{"innate_sorcery_until": f.clock() + 60})
	pair := "fire-bolt+quickened-spell+subtle-spell"
	if p := f.cast(pair, 0); !p.Available {
		t.Fatalf("active Incarnate: %+v", p)
	}
	req := f.request(f.previewIntent(wandIntent(w, 1)), uuid.Nil)
	req.TargetIDs = []uuid.UUID{f.target}
	f.roll(req, 1, 1, 1)
	f.refused(castIntent(pair, 0), "cast a level 1")
}

func TestIntegrationArcaneApotheosisOwnTurnWaiver(t *testing.T) {
	f := newSorcererTable(t, 20)
	f.entitleCasting([]string{"burning-hands", "fire-bolt"}, nil)
	f.spend(map[string]any{"metamagic": []string{"careful-spell", "heightened-spell", "subtle-spell", "quickened-spell", "distant-spell", "empowered-spell"}, "innate_sorcery_until": f.clock() + 60})
	f.spellRuled(f.target)
	area := map[string]any{"profile": "spell-area-v1", "location_id": f.location(), "hidden": false, "distance_feet": 0, "clear_path": true, "size_feet": 15, "creature_ids": []uuid.UUID{f.target}, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, map[string]any{"burning-hands": area}))
	const quick = "fire-bolt+free-subtle-spell"
	pair := "burning-hands+careful-spell=" + f.target.String() + "+free-heightened-spell=" + f.target.String()
	f.refused(castIntent(quick, 0), "own turn")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.spend(map[string]any{"innate_sorcery_until": f.clock()})
	f.refused(castIntent(quick, 0), "active Innate Sorcery")
	f.spend(map[string]any{"innate_sorcery_until": f.clock() + 60})
	own := f.encounter().Turn
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Turn = (own + 1) % len(e.Actors); return nil })
	f.refused(castIntent(quick, 0), "own turn")
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Turn = own; return nil })
	f.refused(castIntent("fire-bolt+free-subtle-spell+free-quickened-spell", 0), "entitled spells")
	before := campaignSnapshot(t, f.campaign)
	p := f.cast(pair, 1)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.ResourceSorceryPoints, Amount: 1}) || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-1", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("waiver preview: %+v", p)
	}
	req := f.request(p, f.actor)
	f.rollsBack(req, []int{2, 2, 2}, actionStages...)
	req, res := f.races(req, 2, 2, 2)
	r := receiptAs[srd521.CohortCastReceipt](t, res)
	if r.Metamagic == nil || r.Metamagic.Waived != "heightened-spell" || r.Metamagic.Total != 1 ||
		!slices.Equal(r.Metamagic.Charges, []srd521.MetamagicCharge{{Option: "careful-spell", Points: 1}, {Option: "heightened-spell", Points: 0}}) ||
		!f.encounter().Budget.ApotheosisUsed || f.sorceryPoints() != "19/20" {
		t.Fatalf("waived receipt %+v; points %s", r.Metamagic, f.sorceryPoints())
	}
	f.replays(req, res)
	f.refused(castIntent(quick, 0), "unused waiver")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if p := f.cast(quick, 0); !p.Available || f.encounter().Budget.ApotheosisUsed {
		t.Fatalf("next turn waiver: %+v", p)
	}
}

func TestIntegrationTransmutedSpellChangesOnlyDamageTypeAndPaysPoint(t *testing.T) {
	f := newMetamagicTable(t, []string{"transmuted-spell", "seeking-spell", "distant-spell", "quickened-spell"}, "burning-hands", "fire-bolt", "ice-storm", "magic-missile")
	f.exec(`UPDATE npcs SET hp=200 WHERE id=$1`, f.target)
	f.resist("cold-hide", "cold")
	area := map[string]any{"profile": "spell-area-v1", "location_id": f.location(), "hidden": false, "distance_feet": 5, "clear_path": true, "size_feet": 20, "creature_ids": []uuid.UUID{f.target}, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas,ice-storm}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, area))
	for _, bad := range []struct {
		entry  string
		slot   int
		reason string
	}{
		{"fire-bolt+transmuted-spell=fire>fire", 0, "Choose one of the entitled spells"},
		{"fire-bolt+transmuted-spell=fire>force", 0, "Choose one of the entitled spells"},
		{"fire-bolt+transmuted-spell=acid>cold", 0, "does not deal"},
		{"ice-storm+transmuted-spell=bludgeoning>cold", 4, "Choose one of the entitled spells"},
		{"magic-missile+transmuted-spell=fire>cold", 1, "unavailable"},
		{"fire-bolt+free-transmuted-spell=fire>cold", 0, "Arcane Apotheosis"},
	} {
		f.refused(castIntent(bad.entry, bad.slot), bad.reason)
	}
	entry := "burning-hands+transmuted-spell=fire>cold"
	hp := func() int { return f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) }
	before := campaignSnapshot(t, f.campaign)
	p := f.cast(entry, 1)
	if !p.Available || !containsCost(p.Costs, srd521.ResourceSorceryPoints, 1) || !strings.Contains(strings.Join(p.Options, " "), "changes fire damage to cold only") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview %+v", p)
	}
	req := f.request(p, f.actor)
	faces := []int{4, 4, 4, 3}
	f.rollsBack(req, faces, actionStages...)
	req, result := f.races(req, faces...)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if receipt.Metamagic == nil || receipt.Metamagic.Transmutation == nil || receipt.Metamagic.Transmutation.From != "fire" || receipt.Metamagic.Transmutation.To != "cold" || receipt.Metamagic.PointsAfter != 9 || receipt.Total != 12 || hp() != 194 || f.sorceryPoints() != "9/10" || !strings.Contains(receipt.Results[0].Outcome, "12 cold") {
		t.Fatalf("receipt %+v hp %d", receipt, hp())
	}
	f.replays(req, result)
	// A direct attack goes through the same type conversion before resistance.
	attack := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("fire-bolt+transmuted-spell=fire>cold", 0), f.target), 15, 4, 4))
	if attack.Total != 8 || hp() != 190 || f.sorceryPoints() != "8/10" || !strings.Contains(attack.Results[0].Outcome, "4 cold") {
		t.Fatalf("attack %+v hp %d", attack, hp())
	}
	// Mixed Ice Storm: its Bludgeoning part is not converted along with Cold.
	storm := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("ice-storm+transmuted-spell=cold>fire", 4), f.actor), 4, 4, 3, 3, 3, 3, 3))
	if storm.Total != 20 || hp() != 170 || f.sorceryPoints() != "7/10" || !strings.Contains(storm.Results[0].Outcome, "8 bludgeoning and 12 fire") {
		t.Fatalf("mixed %+v hp %d", storm, hp())
	}
	f.spend(map[string]any{"sorcery_points_spent": 10})
	f.refused(castIntent("fire-bolt+transmuted-spell=fire>cold", 0), "cost 1 Sorcery Points and you have 0")
}

func TestIntegrationSeekingPreservesActualBlessAndAdvantage(t *testing.T) {
	f := newMetamagicTable(t, []string{"seeking-spell", "empowered-spell", "distant-spell", "quickened-spell"}, "shocking-grasp")
	ctx := context.Background()
	// Another actual isolated Cleric casts Bless onto the Sorcerer. The
	// priced component, target fact, normal spell slot and concentration owner
	// are exactly the same as the ordinary Bless fixture.
	cleric, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	f.must(err)
	stats, err := cleric.Stats()
	f.must(err)
	pc, err := statedb.New(testPool).CreatePlayerCharacter(ctx, statedb.CreatePlayerCharacterParams{CampaignID: dbutil.ToPgtype(f.campaign), UserID: dbutil.ToPgtype(testUserID), Name: "Blessed ally", Stats: stats, Hp: 10, MaxHp: 10, Level: 1, Status: "active", Abilities: []byte("[]")})
	f.must(err)
	caster := dbutil.FromPgtype(pc.ID)
	f.exec(`UPDATE player_characters SET current_location_id=$2,stats=jsonb_set(stats,'{srd521,casting,isolated_bless}','true') WHERE id=$1`, caster, f.location())
	f.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties) VALUES($1,$2,'Holy Symbol','misc','common',false,'{"srd521_id":"holy-symbol","value_gp":5}')`, f.campaign, caster)
	facts := map[string]any{"profile": "bless-isolated-v1", "actor_ids": []uuid.UUID{caster}, "location_id": f.location(), "hidden": false, "distance_feet": 5, "line_of_sight": true, "cover": "none"}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_bless}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, facts))
	campaign, actor, err := game.ReadActionSnapshot(ctx, testPool, f.campaign, caster, testUserID, false)
	f.must(err)
	bless, err := game.PrepareStoredAction(ctx, testPool, campaign, actor, game.ActionIntent{ActorID: caster, Kind: srd521.SpellCast, EntryID: srd521.BlessSpell, SlotLevel: 1}, false)
	f.must(err)
	if !bless.Preview.Available || !slices.ContainsFunc(bless.Preview.Targets, func(t game.ActionTarget) bool { return t.ID == f.actor }) {
		t.Fatalf("Bless preview %+v", bless.Preview)
	}
	f.roll(engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: bless.Preview.ExpectedRevision, Intent: bless.Preview.Intent, TargetIDs: []uuid.UUID{f.actor}})
	if effect, err := game.ReadBlessEffect(ctx, testPool, f.campaign, f.actor, f.clock()); err != nil || effect == nil || effect.CasterID != caster {
		t.Fatalf("Bless effect %+v %v", effect, err)
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.act(combat.EncounterInnateSorcery, "", uuid.Nil)
	p := f.cast("shocking-grasp+seeking-spell", 0)
	if !p.Available {
		t.Fatalf("Seeking preview %+v", p)
	}
	req := f.request(p, f.target)
	// Innate Advantage: 2,3, Bless 2 (=12, miss); replace only retained d20
	// with 12. Keep Bless 2 and the first die. Damage 4+4 once.
	faces := []int{2, 3, 2, 12, 4, 4}
	f.rollsBack(req, faces, actionStages...)
	req, result := f.races(req, faces...)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if receipt.Metamagic == nil || receipt.Metamagic.SeekingRoll == nil {
		t.Fatalf("no Seeking receipt %+v", receipt)
	}
	r := receipt.Metamagic.SeekingRoll
	if !slices.Equal(r.Before, []int{2, 3}) || !slices.Equal(r.After, []int{2, 12}) || r.Bless != 2 || r.NewFace != 12 || r.BeforeTotal != 12 || r.AfterTotal != 21 || receipt.Total != 8 || receipt.Metamagic.PointsAfter != 9 || f.ledger().SorceryPointsSpent != 1 {
		t.Fatalf("receipt %+v roll %+v", receipt, r)
	}
	f.replays(req, result)
}

func TestIntegrationSeekingDisadvantageOneReplacement(t *testing.T) {
	f := newMetamagicTable(t, []string{"seeking-spell", "empowered-spell", "distant-spell", "quickened-spell"}, "fire-bolt")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	// Ranged attack at five feet has Disadvantage; 2 and 18 retain 2 (miss).
	// Replace only 2 with 12, retain 18. The lower 12 hits, then 2d10 damage.
	p := f.cast("fire-bolt+seeking-spell", 0)
	receipt := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.target), 2, 18, 12, 4, 4))
	if receipt.Metamagic == nil || receipt.Metamagic.SeekingRoll == nil {
		t.Fatalf("no Seeking roll %+v", receipt)
	}
	r := receipt.Metamagic.SeekingRoll
	if !slices.Equal(r.Before, []int{2, 18}) || !slices.Equal(r.After, []int{12, 18}) || r.Counted != 12 || receipt.Total != 8 || f.sorceryPoints() != "9/10" {
		t.Fatalf("disadvantage %+v roll %+v", receipt, r)
	}
}

func TestIntegrationSeekingWorseReplacementStands(t *testing.T) {
	f := newMetamagicTable(t, []string{"seeking-spell", "empowered-spell", "distant-spell", "quickened-spell"}, "fire-bolt")
	before := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	p := f.cast("fire-bolt+seeking-spell", 0)
	req := f.request(p, f.target)
	req, result := f.races(req, 5, 1)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if receipt.Metamagic == nil || receipt.Metamagic.SeekingRoll == nil || receipt.Metamagic.SeekingRoll.BeforeDie != 5 || receipt.Metamagic.SeekingRoll.NewFace != 1 || receipt.Metamagic.SeekingRoll.Counted != 1 || receipt.Total != 0 || len(receipt.Dice) != 0 || f.sorceryPoints() != "9/10" || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != before {
		t.Fatalf("miss receipt %+v", receipt)
	}
	f.replays(req, result)
}

func TestIntegrationSeekingPostMissDecision(t *testing.T) {
	for _, decision := range []string{srd521.RollAccept, srd521.SeekingFirst, srd521.SeekingSecond} {
		t.Run(decision, func(t *testing.T) {
			f := newMetamagicTable(t, []string{"seeking-spell", "subtle-spell", "distant-spell", "quickened-spell"}, "ray-of-sickness")
			f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			before := campaignSnapshot(t, f.campaign)
			p := f.cast("ray-of-sickness+subtle-spell", 1)
			if !p.Available || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("cast preview %+v", p)
			}
			original := f.request(p, f.target)
			f.rollsBack(original, []int{2, 18}, actionStages...)
			original, castResult := f.races(original, 2, 18)
			cast := receiptAs[srd521.CohortCastReceipt](t, castResult)
			if cast.SlotLevel != 1 || cast.SlotsAfter != cast.SlotsBefore-1 || cast.Total != 0 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 100 || f.ledger().SorceryPointsSpent != 1 || len(f.ledger().SlotsSpent) != 1 || f.ledger().SlotsSpent[0] != 1 {
				t.Fatalf("held cast %+v ledger %+v", cast, f.ledger())
			}
			window := f.encounter().RollWindowOpen()
			if window == nil || window.Seeking == nil || window.Seeking.CastID != original.ActionID.String() || window.Seeking.Slot != 1 || !slices.Equal(window.Attack.D20s, []int{2, 18}) || !slices.Equal(window.Options, []string{srd521.SeekingFirst, srd521.SeekingSecond, srd521.RollAccept}) {
				t.Fatalf("window %+v", window)
			}
			f.replays(original, castResult)
			f.refused(game.ActionIntent{Kind: combat.EncounterEndTurn}, combat.RollWaitingReason)
			choice := game.ActionIntent{Kind: combat.EncounterRollChoice, EntryID: decision}
			before = campaignSnapshot(t, f.campaign)
			p = f.previewIntent(choice)
			if !p.Available || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("decision preview %+v", p)
			}
			if decision != srd521.RollAccept && !containsCost(p.Costs, srd521.ResourceSorceryPoints, 1) {
				t.Fatalf("cost %+v", p.Costs)
			}
			req := f.request(p, uuid.Nil)
			faces := []int{}
			switch decision {
			case srd521.SeekingFirst:
				faces = []int{12, 4, 4}
			case srd521.SeekingSecond:
				faces = []int{20}
			}
			f.rollsBack(req, faces, actionStages[1:]...)
			req, result := f.races(req, faces...)
			r := receiptAs[engine.SeekingDecisionReceipt](t, result)
			if r.CastID != original.ActionID.String() || r.Choice != decision || f.encounter().RollWindowOpen() != nil || f.ledger().SlotsSpent[0] != 1 {
				t.Fatalf("decision %+v", r)
			}
			if decision == srd521.SeekingFirst {
				if r.Reroll == nil || !slices.Equal(r.Reroll.After, []int{12, 18}) || r.Attack.Damage != 8 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 92 || f.ledger().SorceryPointsSpent != 2 || !f.encounter().FocusFoe().Has(srd521.ConditionPoisoned) {
					t.Fatalf("rerolled %+v ledger %+v", r, f.ledger())
				}
			} else if decision == srd521.SeekingSecond {
				if r.Reroll == nil || !slices.Equal(r.Reroll.After, []int{2, 20}) || r.Attack.Outcome != "miss" || f.ledger().SorceryPointsSpent != 2 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 100 {
					t.Fatalf("second die %+v", r)
				}
			} else if r.Reroll != nil || f.ledger().SorceryPointsSpent != 1 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 100 {
				t.Fatalf("decline %+v", r)
			}
			f.replays(req, result)
			f.refused(choice, "No failed roll")
		})
	}
}

func TestIntegrationSeekingPostMissHiddenTargetCanOnlyDecline(t *testing.T) {
	f := newMetamagicTable(t, []string{"seeking-spell", "subtle-spell", "distant-spell", "quickened-spell"}, "fire-bolt")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.roll(f.request(f.cast("fire-bolt", 0), f.target), 2, 18)
	choice := game.ActionIntent{Kind: combat.EncounterRollChoice, EntryID: srd521.SeekingFirst}
	p := f.previewIntent(choice)
	if !p.Available {
		t.Fatalf("choice %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,hidden}','true') WHERE id=$1`, f.target)
	f.refused(choice, "original known target is no longer available")
	before := campaignSnapshot(t, f.campaign)
	if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, request); err == nil || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("stale hidden decision accepted %v", err)
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterRollChoice, EntryID: srd521.RollAccept}), uuid.Nil))
	if f.encounter().RollWindowOpen() != nil || f.ledger().SorceryPointsSpent != 0 {
		t.Fatal("decline failed")
	}
}

func TestIntegrationEmpoweredPostDamageDecision(t *testing.T) {
	for _, choice := range []string{srd521.EmpoweredAccept, "empowered-spell:1,2"} {
		t.Run(choice, func(t *testing.T) {
			f := newMetamagicTable(t, []string{"empowered-spell", "subtle-spell", "distant-spell", "quickened-spell"}, "ray-of-sickness")
			f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,charisma}','14') WHERE id=$1`, f.actor)
			f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			if f.sheet().Abilities["charisma"].Modifier.Value != 2 {
				t.Fatal("fixture must have CHA modifier +2")
			}
			before := campaignSnapshot(t, f.campaign)
			p := f.cast("ray-of-sickness+subtle-spell", 2)
			if !p.Available || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("cast preview %+v", p)
			}
			original := f.request(p, f.target)
			faces := []int{18, 16, 8, 7, 3}
			f.rollsBack(original, faces, actionStages...)
			original, result := f.races(original, faces...)
			cast := receiptAs[srd521.CohortCastReceipt](t, result)
			if cast.SlotsAfter != cast.SlotsBefore-1 || cast.Total != 0 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 100 || f.ledger().SorceryPointsSpent != 1 || len(f.ledger().SlotsSpent) < 2 || f.ledger().SlotsSpent[1] != 1 {
				t.Fatalf("held cast %+v ledger %+v", cast, f.ledger())
			}
			w := f.encounter().RollWindowOpen()
			if w == nil || w.Empowered == nil || w.Empowered.CastID != original.ActionID.String() || w.Empowered.Limit != 2 || w.Empowered.Sides != 8 || !slices.Equal(w.Attack.DamageDice, []int{8, 7, 3}) || w.Attack.DamageType != "poison" || f.encounter().FocusFoe().Has(srd521.ConditionPoisoned) {
				t.Fatalf("held %+v", w)
			}
			f.replays(original, result)
			f.refused(game.ActionIntent{Kind: combat.EncounterEndTurn}, combat.RollWaitingReason)
			for _, bad := range []string{"empowered-spell:1,2,3", "empowered-spell:1,1", "empowered-spell:4", "empowered-spell:0", "empowered-spell:2,1", "seeking-first", srd521.RollAccept} {
				f.refused(game.ActionIntent{Kind: combat.EncounterRollChoice, EntryID: bad}, "distinct original damage dice")
			}
			intent := game.ActionIntent{Kind: combat.EncounterRollChoice, EntryID: choice}
			before = campaignSnapshot(t, f.campaign)
			p = f.previewIntent(intent)
			if !p.Available || campaignSnapshot(t, f.campaign) != before || (choice != srd521.EmpoweredAccept && !containsCost(p.Costs, srd521.ResourceSorceryPoints, 1)) {
				t.Fatalf("preview %+v", p)
			}
			req := f.request(p, uuid.Nil)
			// A target revision changes after preparing, then is restored before retry.
			f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,hidden}','true') WHERE id=$1`, f.target)
			f.refused(intent, "original known target is no longer available")
			stale := campaignSnapshot(t, f.campaign)
			if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, req); err == nil || campaignSnapshot(t, f.campaign) != stale {
				t.Fatalf("stale decision accepted: %v", err)
			}
			f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,hidden}','false') WHERE id=$1`, f.target)
			req = f.request(f.previewIntent(intent), uuid.Nil)
			faces = nil
			wantDamage, wantSpent := 18, 1
			if choice != srd521.EmpoweredAccept {
				faces = []int{1, 2}
				wantDamage, wantSpent = 6, 2
			}
			f.rollsBack(req, faces, actionStages[1:]...)
			req, result = f.races(req, faces...)
			r := receiptAs[engine.EmpoweredDecisionReceipt](t, result)
			if r.CastID != original.ActionID.String() || r.Choice != choice || r.Attack.Damage != wantDamage || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 100-wantDamage || f.ledger().SorceryPointsSpent != wantSpent || f.ledger().SlotsSpent[1] != 1 || f.encounter().RollWindowOpen() != nil || !f.encounter().FocusFoe().Has(srd521.ConditionPoisoned) {
				t.Fatalf("settlement %+v ledger %+v", r, f.ledger())
			}
			if choice != srd521.EmpoweredAccept {
				if r.Reroll == nil || !slices.Equal(r.Reroll.Before, []int{8, 7, 3}) || !slices.Equal(r.Reroll.After, []int{1, 2, 3}) || r.PointsBefore != 9 || r.PointsAfter != 8 {
					t.Fatalf("must use replacements %+v", r)
				}
			} else if r.Reroll != nil || r.PointsBefore != 9 || r.PointsAfter != 9 {
				t.Fatalf("decline %+v", r)
			}
			f.replays(req, result)
			f.refused(intent, "No failed roll")
		})
	}
}
