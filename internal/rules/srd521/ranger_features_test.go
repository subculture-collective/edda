package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// rangerCohortWith is the spell cohort Ranger of level holding Hunter's Mark,
// with extra fixture JSON fields (for example `"favored_enemy_spent":1`), and
// its detached build.
func rangerCohortWith(t *testing.T, level int, extra string) (*Build, *CharacterSheet, error) {
	t.Helper()
	if extra != "" {
		extra += ","
	}
	stats := []byte(fmt.Sprintf(`{"srd521":{"class":"ranger","abilities":{"strength":10,"dexterity":14,"constitution":14,"intelligence":10,"wisdom":16,"charisma":10},"skills":["survival","stealth","perception"],"armor":"none","hit_dice":%d,"casting":{"verbal":true,"somatic":true,"focus":true,"prepared":false,"shield_prepared":false,"slots":0,"spell_cohort":{"profile":"ranger-spell-cohort-isolated-v1","isolated_entitlement":true,%s"spells":["hunters-mark"],"slots":%v}}}}`, level, extra, rangerSlotsJSON(level)))
	var envelope struct {
		Build Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		t.Fatal(err)
	}
	hp := 10 + 2 + (level-1)*8
	sheet, err := Project(stats, level, hp, hp, clericLevelXP[level])
	return &envelope.Build, sheet, err
}

// #985: Favored Enemy casts Hunter's Mark at level 1 with no slot, 2/3/4/5/6
// uses at Ranger levels 1/5/9/13/17.
func TestFavoredEnemyUsesFollowTheRangerTable(t *testing.T) {
	for level, want := range map[int]int{1: 2, 4: 2, 5: 3, 8: 3, 9: 4, 12: 4, 13: 5, 16: 5, 17: 6, 20: 6} {
		if got := FavoredEnemyUses(level); got != want {
			t.Errorf("level %d: %d uses, want %d", level, got, want)
		}
		b, sheet, err := rangerCohortWith(t, level, "")
		if err != nil {
			t.Fatal(err)
		}
		if left, max := resourceUses(sheet, FeatureFavoredEnemy); left != want || max != want {
			t.Errorf("level %d resource %d/%d", level, left, max)
		}
		if reason := FavoredEnemyReason(b, level, rangerCohortSpell(t), 1); reason != "" {
			t.Errorf("level %d: %s", level, reason)
		}
	}
}

func rangerCohortSpell(t *testing.T) CohortSpell {
	t.Helper()
	spell, ok := CohortSpellByID(HuntersMarkSpell)
	if !ok {
		t.Fatal("no Hunter's Mark")
	}
	return spell
}

func TestFavoredEnemyCastSpendsAUseAndNoSlot(t *testing.T) {
	b, sheet, err := rangerCohortWith(t, 5, "")
	if err != nil {
		t.Fatal(err)
	}
	entry := HuntersMarkSpell + ":" + CohortFavoredEnemy
	r, err := BeginCohortCast(b, sheet, entry, 1, "cast-1", 100)
	if err != nil {
		t.Fatal(err)
	}
	f := b.Casting.SpellCohort
	if f.FavoredEnemySpent != 1 || f.Slots[0] != 4 || r.SlotLevel != 1 || r.SlotsAfter != r.SlotsBefore {
		t.Fatalf("use %d slots %v receipt %+v", f.FavoredEnemySpent, f.Slots, r)
	}
	// The mark lasts the base hour, never a higher slot's duration.
	if c := b.Casting.Concentration; c == nil || c.Spell != HuntersMarkSpell || c.ExpiresAt-c.StartedAt != HuntersMarkSeconds(1) {
		t.Fatalf("concentration: %+v", b.Casting.Concentration)
	}
	if !strings.Contains(r.Reason, "Favored Enemy") || !slices.Contains(r.SourceIDs, favoredEnemySource) {
		t.Fatalf("receipt: %s %v", r.Reason, r.SourceIDs)
	}
	// A cast with a slot still spends the slot and no use.
	b2, sheet2, _ := rangerCohortWith(t, 5, "")
	if _, err := BeginCohortCast(b2, sheet2, HuntersMarkSpell, 1, "cast-2", 100); err != nil {
		t.Fatal(err)
	}
	if f := b2.Casting.SpellCohort; f.FavoredEnemySpent != 0 || f.Slots[0] != 3 {
		t.Fatalf("slot cast: use %d slots %v", f.FavoredEnemySpent, f.Slots)
	}
}

func TestFavoredEnemyRefusesEveryOtherCast(t *testing.T) {
	// A level 5 Ranger with every use spent, and one with a use left.
	spent, spentSheet, err := rangerCohortWith(t, 5, `"favored_enemy_spent":3`)
	if err != nil {
		t.Fatal(err)
	}
	entry := HuntersMarkSpell + ":" + CohortFavoredEnemy
	if _, err := BeginCohortCast(spent, spentSheet, entry, 1, "cast", 100); err == nil {
		t.Error("a cast with no use left")
	}
	if f := spent.Casting.SpellCohort; f.FavoredEnemySpent != 3 {
		t.Errorf("a refused cast changed the use count: %d", f.FavoredEnemySpent)
	}
	b, sheet, _ := rangerCohortWith(t, 5, "")
	// Never upcast: a higher slot level is a different, slot-paid casting.
	for _, slot := range []int{0, 2, 3, 5} {
		if _, err := BeginCohortCast(b, sheet, entry, slot, "cast", 100); err == nil {
			t.Errorf("Favored Enemy at slot level %d", slot)
		}
	}
	if f := b.Casting.SpellCohort; f.FavoredEnemySpent != 0 {
		t.Errorf("refused casts spent a use: %d", f.FavoredEnemySpent)
	}
}

func TestFavoredEnemyIsRangerOnlyAndHunterMarkOnly(t *testing.T) {
	// A saved count above the table, a negative one, and the count on a Cleric
	// are refused.
	for name, extra := range map[string]string{"above the table": `"favored_enemy_spent":3`, "negative": `"favored_enemy_spent":-1`} {
		if _, _, err := rangerCohortWith(t, 4, extra); err == nil {
			t.Errorf("%s projected", name)
		}
	}
	cleric := []byte(`{"srd521":{"class":"cleric","abilities":{"strength":10,"dexterity":10,"constitution":14,"intelligence":10,"wisdom":16,"charisma":10},"skills":["insight"],"armor":"none","hit_dice":5,"casting":{"verbal":true,"somatic":true,"focus":true,"prepared":false,"shield_prepared":false,"slots":0,"spell_cohort":{"profile":"cleric-spell-cohort-isolated-v1","isolated_entitlement":true,"favored_enemy_spent":1,"spells":["bless"],"slots":[4,2,0,0,0,0,0,0,0]}}}}`)
	if _, err := Project(cleric, 5, 44, 44, 6500); err == nil {
		t.Error("a Cleric with Favored Enemy uses projected")
	}
	// Another spell is not cast with a Favored Enemy use.
	b, _, _ := rangerCohortWith(t, 5, "")
	bless, _ := CohortSpellByID("cure-wounds")
	if reason := FavoredEnemyReason(b, 5, bless, bless.Level); reason == "" {
		t.Error("Favored Enemy cast another spell")
	}
	// Only the Ranger's own level counts: a total level that is not Ranger is none.
	if FavoredEnemyReason(b, 0, rangerCohortSpell(t), 1) == "" {
		t.Error("Favored Enemy at no Ranger level")
	}
}

func TestFavoredEnemyRecoversOnALongRestOnly(t *testing.T) {
	b, _, err := rangerCohortWith(t, 5, `"favored_enemy_spent":2`)
	if err != nil {
		t.Fatal(err)
	}
	for name, event := range map[string]*RechargeEvent{"nil": nil, "short rest": {Event: RestCompleted}, "unknown": {Event: "preview"}} {
		if RecoverFavoredEnemy(b, 5, event) != nil || b.Casting.SpellCohort.FavoredEnemySpent != 2 {
			t.Errorf("%s recovered a use", name)
		}
	}
	change := RecoverFavoredEnemy(b, 5, &RechargeEvent{Event: LongRestCompleted})
	if change == nil || change.Before != 1 || change.After != 3 || b.Casting.SpellCohort.FavoredEnemySpent != 0 {
		t.Fatalf("Long Rest: %+v", change)
	}
	if RecoverFavoredEnemy(b, 5, &RechargeEvent{Event: LongRestCompleted}) != nil {
		t.Error("an unspent Ranger recovered")
	}
}

// #987: Deft Explorer's two languages come from the creation tables, with
// provenance, once, at Ranger level 2.
func TestDeftExplorerLanguagesComeFromTheCreationTables(t *testing.T) {
	f := rangerBuild(t, 2)
	grants, err := ChooseDeftExplorerLanguages(&f.build, 2, []string{"Elvish", "Sylvan"}, []string{"Common"})
	if err != nil {
		t.Fatal(err)
	}
	if len(grants) != 2 || grants[0] != (LanguageProvenance{"Elvish", LanguageFromClass, languageTableSource}) || grants[1].Language != "Sylvan" {
		t.Fatalf("grants: %+v", grants)
	}
	if !slices.Equal(f.build.Features.DeftLanguages, []string{"Elvish", "Sylvan"}) {
		t.Fatalf("saved: %v", f.build.Features.DeftLanguages)
	}
	if _, err := f.project(); err != nil {
		t.Fatalf("a Ranger with its languages: %v", err)
	}
	// Once only.
	if _, err := ChooseDeftExplorerLanguages(&f.build, 2, []string{"Giant", "Orc"}, nil); err == nil {
		t.Error("languages chosen twice")
	}
	// Every refusal changes nothing.
	for name, c := range map[string]struct {
		level            int
		languages, known []string
	}{
		"level 1":        {1, []string{"Elvish", "Sylvan"}, nil},
		"one language":   {2, []string{"Elvish"}, nil},
		"three":          {2, []string{"Elvish", "Sylvan", "Orc"}, nil},
		"the same twice": {2, []string{"Elvish", "Elvish"}, nil},
		"Common":         {2, []string{"Common", "Elvish"}, nil},
		"not a table":    {2, []string{"Elvish", "Klingon"}, nil},
		"already known":  {2, []string{"Elvish", "Sylvan"}, []string{"Common", "Sylvan"}},
	} {
		g := rangerBuild(t, c.level)
		if _, err := ChooseDeftExplorerLanguages(&g.build, c.level, c.languages, c.known); err == nil || len(g.build.Features.DeftLanguages) != 0 {
			t.Errorf("%s: %v %v", name, err, g.build.Features.DeftLanguages)
		}
	}
	// Only a Ranger of level 2 or more holds them.
	g := rangerBuild(t, 1)
	g.build.Features.DeftLanguages = []string{"Elvish", "Sylvan"}
	if _, err := g.project(); err == nil {
		t.Error("a level 1 Ranger with Deft Explorer languages projected")
	}
	h := resourceBuild(t, "fighter", 5, 10)
	h.build.Features.DeftLanguages = []string{"Elvish", "Sylvan"}
	if _, err := h.project(); err == nil {
		t.Error("a Fighter with Deft Explorer languages projected")
	}
}

// #987 keeps the Expertise rules: a proficient skill without Expertise, once.
func TestDeftExplorerExpertiseNeedsAProficientSkillOnce(t *testing.T) {
	f := rangerBuild(t, 2)
	if err := ChooseDeftExplorerExpertise(&f.build, 2, "history"); err == nil {
		t.Error("Expertise in an unproficient skill")
	}
	if err := ChooseDeftExplorerExpertise(&f.build, 2, "stealth"); err != nil {
		t.Fatal(err)
	}
	if err := ChooseDeftExplorerExpertise(&f.build, 2, "survival"); err == nil || !slices.Equal(f.build.Expertise, []string{"stealth"}) {
		t.Errorf("a second Deft Explorer Expertise: %v %v", err, f.build.Expertise)
	}
	if err := ChooseDeftExplorerExpertise(&rangerBuild(t, 1).build, 1, "stealth"); err == nil {
		t.Error("Expertise at Ranger level 1")
	}
}

// #994: Relentless Hunter keeps damage from breaking the Ranger's own Hunter's
// Mark Concentration, and nothing else.
func TestRelentlessHunterProtectsOnlyHuntersMarkFromDamage(t *testing.T) {
	for level := 1; level <= 20; level++ {
		_, sheet, err := rangerCohortWith(t, level, "")
		if err != nil {
			t.Fatal(err)
		}
		mark := markedBy("goblin", 100)
		if got := RelentlessHunterProtects(sheet, mark, 100); got != (level >= RelentlessHunterLevel) {
			t.Errorf("level %d protects %v", level, got)
		}
	}
	_, sheet, _ := rangerCohortWith(t, 13, "")
	mark := markedBy("goblin", 100)
	hex := &Concentration{ID: "h", Spell: HexSpell, StartedAt: 100, ExpiresAt: 700, RecipientIDs: []string{"goblin"}}
	if RelentlessHunterProtects(sheet, hex, 100) || RelentlessHunterProtects(sheet, nil, 100) {
		t.Error("Relentless Hunter protected a Hex or nothing")
	}
	if RelentlessHunterProtects(sheet, mark, mark.ExpiresAt) || RelentlessHunterProtects(sheet, mark, 89) {
		t.Error("Relentless Hunter protected an expired or future mark")
	}
	// A Fighter sheet and a nil sheet have none.
	if RelentlessHunterProtects(resourceBuild(t, "fighter", 13, 10).sheet(), mark, 100) || RelentlessHunterProtects(nil, mark, 100) {
		t.Error("another sheet is protected")
	}
}

func TestRelentlessHunterSkipsTheSaveButNotIncapacitationOrZeroHP(t *testing.T) {
	cast := func(level int) (*Build, *CharacterSheet) {
		b, sheet, err := rangerCohortWith(t, level, "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := BeginCohortCast(b, sheet, HuntersMarkSpell, 1, "mark", 100); err != nil {
			t.Fatal(err)
		}
		b.Casting.Concentration.RecipientIDs = []string{"goblin"}
		sheet, err = Project(mustStats(t, b), level, sheet.HP.Value, sheet.MaxHP.Value, clericLevelXP[level])
		if err != nil {
			t.Fatal(err)
		}
		return b, sheet
	}
	// Level 13: a hit that would drop Concentration on a roll of 1 never rolls.
	b, sheet := cast(13)
	dice := &queueDice{}
	receipts, err := ResolveConcentrationEvents(b, sheet, []ConcentrationEvent{{Kind: ConcentrationDamageSource, SourceID: "hit", Damage: 40, HPAfter: sheet.HP.Value - 40}}, 105, dice)
	if err != nil {
		t.Fatal(err)
	}
	if len(receipts) != 1 || receipts[0].Check != nil || b.Casting.Concentration == nil || dice.calls != 0 || !strings.Contains(receipts[0].Reason, "Relentless Hunter") {
		t.Fatalf("receipts %+v concentration %+v rolls %d", receipts, b.Casting.Concentration, dice.calls)
	}
	// Level 12 has no such feature: the same hit rolls the Constitution save.
	b, sheet = cast(12)
	dice = &queueDice{values: []int{0}}
	receipts, err = ResolveConcentrationEvents(b, sheet, []ConcentrationEvent{{Kind: ConcentrationDamageSource, SourceID: "hit", Damage: 40, HPAfter: sheet.HP.Value - 40}}, 105, dice)
	if err != nil || len(receipts) != 1 || receipts[0].Check == nil || b.Casting.Concentration != nil {
		t.Fatalf("level 12: %+v %v", receipts, err)
	}
	// Level 13: dropping to 0 HP, Incapacitated and Unconscious still end it.
	for name, event := range map[string]ConcentrationEvent{
		"zero HP":       {Kind: ConcentrationDamageSource, SourceID: "hit", Damage: 5, HPAfter: 0},
		"incapacitated": {Kind: ConcentrationIncapacitated},
		"unconscious":   {Kind: ConcentrationUnconscious},
	} {
		b, sheet := cast(13)
		if _, err := ResolveConcentrationEvents(b, sheet, []ConcentrationEvent{event}, 105, &queueDice{values: []int{19}}); err != nil || b.Casting.Concentration != nil {
			t.Errorf("%s: %v %+v", name, err, b.Casting.Concentration)
		}
	}
	// Another Concentration spell is unchanged: the save is rolled for it.
	b, sheet = cast(13)
	b.Casting.Concentration = &Concentration{ID: "bless", Spell: "bless", StartedAt: 100, ExpiresAt: 700}
	dice = &queueDice{values: []int{0}}
	if _, err := ResolveConcentrationEvents(b, sheet, []ConcentrationEvent{{Kind: ConcentrationDamageSource, SourceID: "hit", Damage: 40, HPAfter: sheet.HP.Value - 40}}, 105, dice); err != nil || dice.calls == 0 {
		t.Errorf("another spell's concentration: %v rolls %d", err, dice.calls)
	}
}

// #997: Feral Senses' Blindsight is 30 feet from Ranger level 18.
func TestFeralSensesIsThirtyFeetOfBlindsightFromRangerLevelEighteen(t *testing.T) {
	for level := 1; level <= 20; level++ {
		for name, sheet := range map[string]*CharacterSheet{"class": rangerBuild(t, level).sheet(), "cohort": mustSheet(t, level)} {
			feet := BlindsightFeet(sheet)
			if want := map[bool]int{true: FeralSensesFeet, false: 0}[level >= FeralSensesLevel]; feet != want {
				t.Errorf("%s level %d: %d feet, want %d", name, level, feet, want)
			}
			if slices.Contains(capabilityIDs(sheet), FeatureFeralSenses) != (level >= FeralSensesLevel) {
				t.Errorf("%s level %d: %v", name, level, capabilityIDs(sheet))
			}
		}
	}
	if BlindsightFeet(nil) != 0 || BlindsightFeet(resourceBuild(t, "fighter", 18, 10).sheet()) != 0 {
		t.Error("another sheet has Blindsight")
	}
}

func mustSheet(t *testing.T, level int) *CharacterSheet {
	t.Helper()
	_, sheet, err := rangerCohortWith(t, level, "")
	if err != nil {
		t.Fatal(err)
	}
	return sheet
}

func mustStats(t *testing.T, b *Build) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"srd521": b})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// #995: Nature's Veil is level 14, Wisdom-modifier uses (at least one), and
// lasts until the end of the Ranger's next turn.
func TestNaturesVeilSpendsAUseForInvisibleUntilTheEndOfTheNextTurn(t *testing.T) {
	for level := 1; level <= 20; level++ {
		if has := HasFeature(rangerBuild(t, level).sheet(), FeatureNaturesVeil); has != (level >= NaturesVeilLevel) {
			t.Errorf("level %d has %v", level, has)
		}
	}
	for wisdom, want := range map[int]int{-1: 1, 0: 1, 1: 1, 3: 3, 5: 5} {
		if got := NaturesVeilUses(wisdom); got != want {
			t.Errorf("Wisdom %+d: %d uses, want %d", wisdom, got, want)
		}
	}
	f := rangerBuild(t, 14)
	sheet := f.sheet()
	state, r, err := UseNaturesVeil(&f.build, sheet, 3)
	if err != nil {
		t.Fatal(err)
	}
	if state.StartRound != 3 || state.EndsRound != 4 || r.UsesBefore != 1 || r.UsesAfter != 0 || f.build.Features.NaturesVeilSpent != 1 {
		t.Fatalf("veil %+v receipt %+v spent %d", state, r, f.build.Features.NaturesVeilSpent)
	}
	// Spent: the next sheet has no use, and a Long Rest restores it.
	spentSheet := f.sheet()
	if reason := NaturesVeilReason(spentSheet); !strings.Contains(reason, "No Nature's Veil use remains") {
		t.Fatalf("spent: %q", reason)
	}
	if _, _, err := UseNaturesVeil(&f.build, spentSheet, 3); err == nil || f.build.Features.NaturesVeilSpent != 1 {
		t.Errorf("a spent use was used again: %v", err)
	}
	if got := RecoverClassResources(&f.build, spentSheet, &RechargeEvent{Event: RestCompleted}); got != nil || f.build.Features.NaturesVeilSpent != 1 {
		t.Errorf("a Short Rest restored a use: %v", got)
	}
	if got := RecoverClassResources(&f.build, spentSheet, &RechargeEvent{Event: LongRestCompleted}); len(got) == 0 || f.build.Features.NaturesVeilSpent != 0 {
		t.Errorf("a Long Rest: %v spent %d", got, f.build.Features.NaturesVeilSpent)
	}
	// Level 13 has none.
	g := rangerBuild(t, 13)
	if _, _, err := UseNaturesVeil(&g.build, g.sheet(), 1); err == nil || g.build.Features.NaturesVeilSpent != 0 {
		t.Errorf("level 13: %v", err)
	}
}

func TestNaturesVeilEndsWithTheNextTurn(t *testing.T) {
	// The Ranger acts at index 1 of three; it used the Veil in round 3, so it
	// holds until that turn ends in round 4.
	veil := &NaturesVeilState{StartRound: 3, EndsRound: 4}
	for _, c := range []struct {
		round, turn int
		want        bool
	}{{3, 1, true}, {3, 2, true}, {4, 0, true}, {4, 1, true}, {4, 2, false}, {5, 0, false}} {
		if got := NaturesVeilLive(veil, c.round, c.turn, 1); got != c.want {
			t.Errorf("round %d turn %d: %v, want %v", c.round, c.turn, got, c.want)
		}
	}
	if NaturesVeilLive(nil, 3, 1, 1) {
		t.Error("no Veil is live")
	}
	if i := NaturesVeilInstance(); i.Condition != ConditionInvisible || i.Source != naturesVeilSource {
		t.Errorf("instance %+v", i)
	}
}

// #1009 and #1010: the chosen Defensive Tactics option only.
func TestDefensiveTacticsIsTheOneChosenOptionOfAHunterOfLevelSeven(t *testing.T) {
	for level := 1; level <= 20; level++ {
		for _, option := range DefensiveTacticsOptions() {
			sheet, err := hunterBuild(t, level, Hunter, "").withTactics(option).project()
			if level < DefensiveTacticsLevel {
				if err == nil {
					t.Errorf("level %d %s projected", level, option)
				}
				continue
			}
			if err != nil {
				t.Fatalf("level %d %s: %v", level, option, err)
			}
			ids := capabilityIDs(sheet)
			other := FeatureMultiattackDefense
			if option == other {
				other = FeatureEscapeTheHorde
			}
			if !slices.Contains(ids, option) || slices.Contains(ids, other) {
				t.Errorf("level %d %s: %v", level, option, ids)
			}
		}
	}
	for name, build := range map[string]*featureBuild{
		"no subclass":    hunterBuild(t, 9, "", "").withTactics(FeatureEscapeTheHorde),
		"unknown":        hunterBuild(t, 9, Hunter, "").withTactics("superior-hunters-defense"),
		"both":           hunterBuild(t, 9, Hunter, "").withTactics(FeatureEscapeTheHorde + "," + FeatureMultiattackDefense),
		"a Fighter":      resourceBuild(t, "fighter", 9, 10).withTactics(FeatureEscapeTheHorde),
		"level 6 Hunter": hunterBuild(t, 6, Hunter, "").withTactics(FeatureEscapeTheHorde),
	} {
		if _, err := build.project(); err == nil {
			t.Errorf("%s projected", name)
		}
	}
	// An unchosen Hunter has neither option.
	ids := capabilityIDs(hunterBuild(t, 9, Hunter, "").sheet())
	if slices.Contains(ids, FeatureEscapeTheHorde) || slices.Contains(ids, FeatureMultiattackDefense) {
		t.Errorf("unchosen: %v", ids)
	}
}

func (f *featureBuild) withTactics(option string) *featureBuild {
	f.build.Features.DefensiveTactics = option
	return f
}

func TestEscapeTheHordeAndMultiattackDefenseApplyOnlyToTheirOwnAttacks(t *testing.T) {
	escape := hunterBuild(t, 9, Hunter, "").withTactics(FeatureEscapeTheHorde).sheet()
	multi := hunterBuild(t, 9, Hunter, "").withTactics(FeatureMultiattackDefense).sheet()
	none := hunterBuild(t, 9, Hunter, "").sheet()
	for name, c := range map[string]struct {
		sheet                 *CharacterSheet
		opportunity, hitYou   bool
		wantEscape, wantMulti bool
	}{
		"escape, opportunity":     {escape, true, false, true, false},
		"escape, ordinary attack": {escape, false, false, false, false},
		"escape, already hit":     {escape, false, true, false, false},
		"multi, already hit":      {multi, false, true, false, true},
		"multi, opportunity":      {multi, true, false, false, false},
		"multi, another creature": {multi, false, false, false, false},
		"no option, opportunity":  {none, true, true, false, false},
		"nil sheet":               {nil, true, true, false, false},
	} {
		if got := EscapeTheHordeApplies(c.sheet, c.opportunity); got != c.wantEscape {
			t.Errorf("%s: Escape the Horde %v", name, got)
		}
		if got := MultiattackDefenseApplies(c.sheet, c.hitYou); got != c.wantMulti {
			t.Errorf("%s: Multiattack Defense %v", name, got)
		}
	}
	// The cohort Hunter has them too, and only at the Ranger's own level 7.
	for level := 3; level <= 8; level++ {
		_, sheet, err := rangerCohortWith(t, level, `"subclass":"hunter","defensive_tactics":"escape-the-horde"`)
		if level < DefensiveTacticsLevel {
			if err == nil {
				t.Errorf("cohort level %d projected", level)
			}
			continue
		}
		if err != nil || !EscapeTheHordeApplies(sheet, true) || MultiattackDefenseApplies(sheet, true) {
			t.Errorf("cohort level %d: %v", level, err)
		}
	}
}

// #1012: Superior Hunter's Defense is a Hunter's level 15 row.
func TestSuperiorHuntersDefenseFollowsTheHuntersOwnLevelFifteen(t *testing.T) {
	for level := 3; level <= 20; level++ {
		if got := HasSuperiorDefense(hunterCohort(t, level, Hunter, FeatureHordeBreaker)); got != (level >= SuperiorDefenseLevel) {
			t.Errorf("level %d: %v", level, got)
		}
	}
	if HasSuperiorDefense(hunterCohort(t, 20, "", "")) {
		t.Error("an unchosen Hunter has Superior Hunter's Defense")
	}
}

func TestOnlyARangerCohortHoldsADefensiveTacticsOption(t *testing.T) {
	cleric := []byte(`{"srd521":{"class":"cleric","abilities":{"strength":10,"dexterity":10,"constitution":14,"intelligence":10,"wisdom":16,"charisma":10},"skills":["insight"],"armor":"none","hit_dice":9,"casting":{"verbal":true,"somatic":true,"focus":true,"prepared":false,"shield_prepared":false,"slots":0,"spell_cohort":{"profile":"cleric-spell-cohort-isolated-v1","isolated_entitlement":true,"defensive_tactics":"escape-the-horde","spells":["bless"],"slots":[4,3,3,3,1,0,0,0,0]}}}}`)
	if _, err := Project(cleric, 9, 76, 76, 48000); err == nil {
		t.Error("a Cleric with a Defensive Tactics option projected")
	}
	// A Ranger cohort option needs the Hunter and the level.
	for name, extra := range map[string]string{"no subclass": `"defensive_tactics":"escape-the-horde"`, "unknown": `"subclass":"hunter","defensive_tactics":"superior-hunters-defense"`} {
		if _, _, err := rangerCohortWith(t, 9, extra); err == nil {
			t.Errorf("%s projected", name)
		}
	}
}

// Half the hit is worked out again from the start: Temporary Hit Points stay
// spent, and a hit that Death Ward or Relentless Endurance held at 1 Hit Point
// gives back only what half of it would have left.
func TestHuntersDefenseGivesBackWhatHalfTheHitLeaves(t *testing.T) {
	for _, tc := range []struct {
		name                          string
		taken, lost, absorbed, expect int
	}{
		{"an ordinary hit", 9, 9, 0, 5},
		{"some Temporary Hit Points", 9, 5, 4, 5},
		{"mostly Temporary Hit Points", 9, 2, 7, 2},
		{"held at 1, half drops it too", 8, 3, 0, 0},
		{"held at 1, half takes all but 1", 8, 4, 0, 0},
		{"held at 1, half leaves 3", 8, 6, 0, 2},
		{"held at 1 after Temporary Hit Points", 10, 5, 3, 3},
	} {
		if got := HuntersDefenseRestores(tc.taken, tc.lost, tc.absorbed); got != tc.expect {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.expect)
		}
	}
}
