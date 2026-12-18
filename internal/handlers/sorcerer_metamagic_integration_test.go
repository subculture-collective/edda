//go:build integration

package handlers_test

import (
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
	if m := receipt.Metamagic; m == nil || m.PointsBefore != 10 || m.PointsAfter != 8 || f.ledger().SorceryPointsSpent != 2 || f.sorceryPoints() != "8/10" {
		t.Fatalf("points: %+v ledger %d", receipt.Metamagic, f.ledger().SorceryPointsSpent)
	}
	f.replays(request, result)

	// A hit needs no Seeking Spell, so it costs nothing.
	hit := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("fire-bolt+seeking-spell", 0), f.target), 15, 4, 4))
	if hit.Metamagic == nil || hit.Metamagic.PointsAfter != 8 || f.sorceryPoints() != "8/10" || !strings.Contains(hit.Reason, "Seeking Spell was not needed") {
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
