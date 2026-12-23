//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

var traitHitDice = map[string]int{"druid": 8, "fighter": 10, "rogue": 8, "bard": 8, "wizard": 6}

// newTraitTable creates a character of a species with its class's first
// equipment pack, taken to a level with the choices its sheet offers.
func newTraitTable(t *testing.T, class, species, lineage string, level int) (*playthrough, *circleEnv) {
	t.Helper()
	table, _, _ := newSpeciesTable(t, class, species, lineage)
	p := &playthrough{classTable: table}
	pack := "a"
	if class == "fighter" {
		pack = "b"
	}
	p.confirm(p.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: pack}, uuid.Nil))
	p.openChoices()
	if level > 1 {
		p.toLevel(level, class, traitHitDice[class])
	}
	return p, &circleEnv{t: t, campaign: p.campaign, location: p.location, mira: p.actor, dice: &cohortDice{face: 3}}
}

// save rolls the character's own saving throw against nothing in particular.
func (e *circleEnv) save(ability string) srd521.CheckReceipt {
	e.t.Helper()
	return receiptAs[srd521.CheckReceipt](e.t, e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.SavingThrow, Ability: ability}, e.mira)))
}

func (e *circleEnv) trait(entry string) game.ActionIntent {
	return game.ActionIntent{ActorID: e.mira, Kind: srd521.SpeciesAction, EntryID: entry}
}

func (e *circleEnv) doTrait(entry string) srd521.SpeciesActionReceipt {
	e.t.Helper()
	return receiptAs[srd521.SpeciesActionReceipt](e.t, e.confirm(e.request(e.trait(entry))))
}

func (e *circleEnv) denied(intent game.ActionIntent, contains string) {
	e.t.Helper()
	if p := e.prepare(intent); p.Available || !strings.Contains(p.Reason, contains) {
		e.t.Fatalf("%s %s: want %q, got %+v", intent.Kind, intent.EntryID, contains, p)
	}
}

func (e *circleEnv) actions() []string {
	e.t.Helper()
	out := []string{}
	for _, c := range e.sheetOf(e.mira).SpeciesActions {
		out = append(out, c.EntryID)
	}
	return out
}

func (e *circleEnv) now() int {
	e.t.Helper()
	now, err := game.ReadSpellClock(context.Background(), testPool, e.campaign)
	e.must(err)
	return now
}

func (e *circleEnv) ground(mode string) {
	e.t.Helper()
	ctx := context.Background()
	scene, err := e.engine().RulingScene(ctx, e.campaign, testUserID, e.mira)
	e.must(err)
	_, err = e.engine().DeclareGround(ctx, e.campaign, testUserID, game.GroundDeclaration{Actor: e.mira, Location: e.location, Revision: scene.GroundRevision, Mode: mode})
	e.must(err)
}

// #2099: a Dwarf has one more Hit Point a level, resists Poison damage and has
// Advantage on saves against being Poisoned only.
func TestIntegrationDwarfToughnessAndPoison(t *testing.T) {
	p, _ := newTraitTable(t, "fighter", "dwarf", "", 1)
	// Hit Die 10, Constitution +2, Toughness 1; then 6 fixed, 2 and 1.
	if hp := p.sheet().MaxHP.Value; hp != 13 {
		t.Fatalf("level 1: %d HP", hp)
	}
	p.exec(`UPDATE player_characters SET experience=300 WHERE id=$1`, p.actor)
	p.confirm(p.request(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: p.levelEntry("fixed", p.sheet(), 2)}, uuid.Nil))
	sheet := p.sheet()
	if sheet.MaxHP.Value != 22 || !slices.ContainsFunc(sheet.Resistances, func(r srd521.ResistanceSource) bool { return r.DamageType == "poison" }) {
		t.Fatalf("level 2: %d HP, %+v", sheet.MaxHP.Value, sheet.Resistances)
	}
}

// #2099: a sting is a save to avoid the Poisoned condition, so a Dwarf has
// Advantage on it, and takes half its Poison damage. Another Constitution save
// is an ordinary one.
func TestIntegrationDwarvenResilienceInAFight(t *testing.T) {
	_, e := newTraitTable(t, "fighter", "dwarf", "", 1)
	if save := e.save("constitution"); save.Mode != "ordinary" {
		t.Fatalf("a Constitution save against nothing: %+v", save)
	}
	e.startRoster("Pseudodragon", srd521.FoePseudodragon, 10, 5)
	hp := e.playerHP()
	acts := creatureActionsOf(t, e.endTurnDice(4, 2, 3, 4))
	if len(acts) != 1 || acts[0].Save == nil || len(acts[0].Save.Dice) != 2 || acts[0].Outcome != "poisoned" || acts[0].Damage != 3 || e.playerHP() != hp-3 || !e.mira2().Has(srd521.ConditionPoisoned) {
		t.Fatalf("sting: %+v, %d of %d HP", acts, e.playerHP(), hp)
	}
}

// #2101: Gnomish Cunning gives Advantage on Intelligence, Wisdom and Charisma
// saving throws, and on no others.
func TestIntegrationGnomishCunning(t *testing.T) {
	_, e := newTraitTable(t, "fighter", "gnome", "rock-gnome", 1)
	for ability, mode := range map[string]string{"intelligence": "advantage", "wisdom": "advantage", "charisma": "advantage", "strength": "ordinary", "dexterity": "ordinary", "constitution": "ordinary"} {
		save := e.save(ability)
		if save.Mode != mode || slices.Contains(save.AdvantageFrom, "Gnomish Cunning") != (mode == "advantage") {
			t.Errorf("%s: %+v", ability, save)
		}
	}
	if check := e.checkOf(e.mira, srd521.AbilityCheck, "intelligence", ""); check.Mode != "ordinary" {
		t.Errorf("an Intelligence check: %+v", check)
	}
}

// #2100: Fey Ancestry gives an Elf Advantage on a save to avoid or end the
// Charmed condition, and on no other.
func TestIntegrationFeyAncestry(t *testing.T) {
	_, e := newTraitTable(t, "fighter", "elf", "wood-elf", 1)
	sheet := e.sheetOf(e.mira)
	for against, mode := range map[string]string{srd521.ConditionCharmed: "advantage", srd521.ConditionFrightened: "ordinary", srd521.ConditionPoisoned: "ordinary", "": "ordinary"} {
		check := srd521.Check{Kind: srd521.SavingThrow, Ability: "wisdom", Against: against}
		save, err := srd521.ResolveCheck(sheet, check, srd521.Difficulty{Value: 12, PlayerKnown: true}, &cohortDice{face: 10})
		if err != nil || save.PlayerReceipt().Mode != mode {
			t.Errorf("against %q: %+v %v", against, save, err)
		}
	}
}

// #2099: Stonecunning needs stone the GM ruled, a Bonus Action and a use; it
// gives Tremorsense for 10 minutes, which a Short Rest doesn't restore.
func TestIntegrationStonecunning(t *testing.T) {
	_, e := newTraitTable(t, "fighter", "dwarf", "", 1)
	ctx := context.Background()
	if !slices.Contains(e.actions(), srd521.StonecunningEntry) || e.resource(srd521.TraitStonecunning) != "2/2" {
		t.Fatalf("sheet: %v %s", e.actions(), e.resource(srd521.TraitStonecunning))
	}
	use := e.trait(srd521.StonecunningEntry)
	e.denied(use, "The GM hasn't said")

	// The owner's ruling: a bad one, a stale one and a stranger's are refused.
	scene, err := e.engine().RulingScene(ctx, e.campaign, testUserID, e.mira)
	e.must(err)
	d := game.GroundDeclaration{Actor: e.mira, Location: e.location, Revision: scene.GroundRevision, Mode: "lava"}
	before := campaignSnapshot(t, e.campaign)
	if _, err = e.engine().DeclareGround(ctx, e.campaign, testUserID, d); err == nil {
		t.Fatal("ruled the ground to be lava")
	}
	d.Mode = srd521.GroundStone
	if _, err = e.engine().DeclareGround(ctx, e.campaign, uuid.New(), d); err == nil {
		t.Fatal("a stranger ruled on the ground")
	}
	restore := rejectWrite(t, "session_logs", "INSERT")
	_, err = e.engine().DeclareGround(ctx, e.campaign, testUserID, d)
	restore()
	if err == nil || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("a refused ruling changed state: %v", err)
	}
	e.ground(srd521.GroundOther)
	if _, err = e.engine().DeclareGround(ctx, e.campaign, testUserID, d); err == nil {
		t.Fatal("a stale ruling was saved")
	}
	e.denied(use, "isn't stone")

	e.ground(srd521.GroundStone)
	stale := e.request(use)
	e.fly(flying30)
	e.denied(use, "you are flying")
	e.exec(`UPDATE player_characters SET stats=stats-'srd521_flight' WHERE id=$1`, e.mira)
	e.ground(srd521.GroundOther)
	e.refused(stale)
	e.ground(srd521.GroundStone)

	request := e.request(use)
	e.failsWhole(request, [2]string{"player_characters", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	start := e.now()
	r := receiptAs[srd521.SpeciesActionReceipt](t, e.confirmTwice(request))
	if r.ExpiresAt != start+600 || *r.UsesAfter != 1 || e.resource(srd521.TraitStonecunning) != "1/2" {
		t.Fatalf("receipt %+v, uses %s", r, e.resource(srd521.TraitStonecunning))
	}
	sense := func() string {
		for _, s := range e.sheetOf(e.mira).Senses {
			if s.ID == srd521.TremorsenseSense {
				return s.Label
			}
		}
		return ""
	}
	if sense() != "Tremorsense through stone, 10 minutes left" {
		t.Fatalf("sense %q", sense())
	}
	e.setClock(start + 599)
	if !strings.Contains(sense(), "1 second left") {
		t.Fatalf("sense %q", sense())
	}
	e.setClock(start + 600)
	if sense() != "" {
		t.Fatalf("after 10 minutes: %q", sense())
	}
	e.doTrait(srd521.StonecunningEntry)
	e.denied(use, "Every use")
	e.rest("stopped-after-2")
	e.denied(use, "Every use")
	e.rest("")
	if e.resource(srd521.TraitStonecunning) != "2/2" || !e.prepare(use).Available {
		t.Fatalf("after a Long Rest: %s", e.resource(srd521.TraitStonecunning))
	}

	// Someone who isn't a Dwarf gets neither the action nor the ruling.
	_, human := newTraitTable(t, "fighter", "human", "", 1)
	scene, err = human.engine().RulingScene(ctx, human.campaign, testUserID, human.mira)
	human.must(err)
	if scene.GroundRevision != "" || len(human.actions()) != 0 {
		t.Fatalf("Human: %q %v", scene.GroundRevision, human.actions())
	}
	human.denied(human.trait(srd521.StonecunningEntry), "needs a Dwarf")
}

// #2099: a Wild Shape form has neither Stonecunning nor the Tremorsense it
// started.
func TestIntegrationStonecunningWaitsOutAForm(t *testing.T) {
	_, e := newTraitTable(t, "druid", "dwarf", "", 2)
	e.ground(srd521.GroundStone)
	e.doTrait(srd521.StonecunningEntry)
	senses := func() bool {
		return slices.ContainsFunc(e.sheetOf(e.mira).Senses, func(s srd521.SheetSense) bool { return s.ID == srd521.TremorsenseSense })
	}
	if !senses() {
		t.Fatal("no Tremorsense before the form")
	}
	e.wolfForm()
	e.denied(e.trait(srd521.StonecunningEntry), "In a Wild Shape form")
	if senses() || len(e.actions()) != 0 {
		t.Fatalf("in a form: %v", e.actions())
	}
}

// #2099: in a fight on stone, Tremorsense locates a creature the Dwarf can't
// see on the same stone within 60 feet, and it isn't sight.
func TestIntegrationTremorsenseLocatesUnseenFoes(t *testing.T) {
	for _, tc := range []struct {
		name, slug string
		distance   int
		ground     string
		shared     bool
		located    bool
	}{
		{"on the same stone at 50 feet", "skeleton", 50, srd521.GroundStone, true, true},
		{"at 70 feet", "skeleton", 70, srd521.GroundStone, true, false},
		{"off the same surface", "skeleton", 50, srd521.GroundStone, false, false},
		{"a creature that can fly", "imp", 50, srd521.GroundStone, true, false},
		{"on wood", "skeleton", 50, srd521.GroundOther, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, e := newTraitTable(t, "fighter", "dwarf", "", 1)
			bow := p.ready()
			e.ground(srd521.GroundStone)
			foe := e.creature("Shape", 40, tc.distance, "none")
			ruling := map[string]any{}
			e.must(json.Unmarshal([]byte(rosterRuling(t, e.mira, tc.slug, tc.distance)), &ruling))
			ruling["light"], ruling["obscurement"], ruling["ground_path"] = "bright", "heavy", tc.shared
			e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, foe, e.encode(ruling))
			e.dice.queue = []int{18, 1}
			e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, foe))
			if !e.encounter().Active().Player {
				t.Fatal("the foe went first")
			}
			shoot := attackIntent(bow)
			shoot.ActorID = e.mira
			offered := func() (bool, string) {
				p := e.prepare(shoot)
				for _, target := range p.Targets {
					if target.ID == foe {
						return target.UnavailableReason == "", target.UnavailableReason + strings.Join(p.Options, " ")
					}
				}
				return false, p.Reason
			}
			if ok, why := offered(); ok || !strings.Contains(why, "can't see") {
				t.Fatalf("before Stonecunning: %t %s", ok, why)
			}
			e.doTrait(srd521.StonecunningEntry)
			if e.encounter().Budget.BonusAction || !e.encounter().Budget.Action {
				t.Fatal("Stonecunning takes a Bonus Action and nothing else")
			}
			e.denied(e.trait(srd521.StonecunningEntry), "onus action")
			if tc.ground != srd521.GroundStone {
				e.ground(tc.ground)
			}
			ok, why := offered()
			if ok != tc.located {
				t.Fatalf("located %t: %s", ok, why)
			}
			if !tc.located {
				return
			}
			e.dice.queue = []int{18, 17, 4}
			shot := receiptAs[srd521.AttackReceipt](t, e.confirm(e.request(shoot, foe)))
			if !slices.Contains(shot.Disadvantage, srd521.TremorsenseUnseen) || shot.Outcome != "hit" {
				t.Fatalf("shot %+v", shot)
			}
		})
	}
}

// #2099: outside a fight the Dwarf feels a creature it can't see, and still
// can't make a check that needs sight.
func TestIntegrationTremorsenseIsNotSight(t *testing.T) {
	_, e := newTraitTable(t, "fighter", "dwarf", "", 1)
	e.ground(srd521.GroundStone)
	e.doTrait(srd521.StonecunningEntry)
	for distance, felt := range map[int]bool{50: true, 70: false} {
		foe := e.creature("Shape", 40, distance, "none")
		ruling := map[string]any{}
		e.must(json.Unmarshal([]byte(rosterRuling(t, e.mira, "skeleton", distance)), &ruling))
		ruling["light"], ruling["obscurement"], ruling["ground_path"] = "bright", "heavy", true
		e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, foe, e.encode(ruling))
		look := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: srd521.AbilityCheck, EntryID: game.SightPerceptionEntryPrefix + foe.String()})
		if look.Available || strings.Contains(look.Reason, "Tremorsense isn't sight") != felt {
			t.Fatalf("%d feet: %+v", distance, look)
		}
	}
}

// #2100: an Elf finishes a Long Rest in 4 hours and magic can't put it to
// sleep; nobody else gets either.
func TestIntegrationTrance(t *testing.T) {
	_, elf := newTraitTable(t, "fighter", "elf", "wood-elf", 1)
	_, human := newTraitTable(t, "fighter", "human", "", 1)
	long := game.ActionIntent{ActorID: elf.mira, Kind: srd521.LongRest}
	if text := strings.Join(elf.prepare(long).Options, " "); !strings.Contains(text, "4 hours") || strings.Contains(text, "8 hours") {
		t.Fatalf("preview: %s", text)
	}
	stopped := long
	stopped.EntryID = "stopped-after-4"
	elf.denied(stopped, "takes 4 hours")
	start := elf.now()
	request := elf.request(long)
	elf.failsWhole(request, [2]string{"player_characters", "UPDATE"})
	elf.confirmTwice(request)
	if elf.now() != start+4*3600 {
		t.Fatalf("the Elf rested %d s", elf.now()-start)
	}
	elf.denied(long, "16 hours")
	start = human.now()
	human.rest("")
	if human.now() != start+8*3600 {
		t.Fatalf("the Human rested %d s", human.now()-start)
	}
	human.setClock(human.now() + 17*3600)
	stopped.ActorID = human.mira
	if !human.prepare(stopped).Available {
		t.Fatal("a Human's rest can stop after 4 hours")
	}

	apply := func(e *circleEnv, i srd521.ConditionInstance) (r *srd521.ConditionInstanceReceipt) {
		t.Helper()
		e.must(e.inTx(func(tx pgx.Tx) (err error) {
			r, err = engine.ApplyConditionInstance(context.Background(), tx, e.campaign, e.mira, nil, i, e.dice)
			return err
		}))
		return r
	}
	for _, e := range []*circleEnv{elf, human} {
		apply(e, srd521.ConditionInstance{ID: "down", Condition: srd521.ConditionProne, Source: "srd-5.2.1:content/monsters/wolf"})
	}
	asleep := srd521.ConditionInstance{ID: "sleep", Condition: srd521.ConditionUnconscious, Source: srd521.SleepSource}
	if r := apply(elf, asleep); r.Applied || !r.Immune {
		t.Fatalf("Sleep on an Elf: %+v", r)
	}
	if r := apply(human, asleep); !r.Applied {
		t.Fatalf("Sleep on a Human: %+v", r)
	}
	if r := apply(elf, srd521.ConditionInstance{ID: "sting", Condition: srd521.ConditionUnconscious, Source: "srd-5.2.1:content/monsters/pseudodragon"}); !r.Applied {
		t.Fatalf("poison isn't magic: %+v", r)
	}
}

// #2100: what each lineage has at level 1, and Keen Senses.
func TestIntegrationElfLineages(t *testing.T) {
	for _, tc := range []struct {
		lineage, cantrip string
		speed, sight     int
	}{{"drow", srd521.DancingLightsSpell, 30, 120}, {"high-elf", srd521.PrestidigitationSpell, 30, 60}, {"wood-elf", "druidcraft", 35, 60}} {
		t.Run(tc.lineage, func(t *testing.T) {
			p, _ := newTraitTable(t, "fighter", "elf", tc.lineage, 1)
			sheet := p.sheet()
			if sheet.Speed == nil || sheet.Speed.Value != tc.speed || !slices.ContainsFunc(sheet.Senses, func(s srd521.SheetSense) bool { return s.ID == "darkvision" && s.Feet == tc.sight }) {
				t.Fatalf("speed %+v senses %+v", sheet.Speed, sheet.Senses)
			}
			spells := []string{}
			for _, s := range sheet.Spellcasting.Spells {
				spells = append(spells, s.ID)
			}
			if !slices.Equal(spells, []string{tc.cantrip}) {
				t.Fatalf("spells %v", spells)
			}
		})
	}
}

// #2100: Keen Senses gives exactly one of Insight, Perception and Survival.
func TestIntegrationElfKeenSenses(t *testing.T) {
	for skill, want := range map[string]int{"insight": http.StatusOK, "perception": http.StatusOK, "survival": http.StatusOK, "arcana": http.StatusUnprocessableEntity, "": http.StatusUnprocessableEntity} {
		api := newCreationAPI(t)
		choices := firstPicks(api.options(), "elf", "drow", "fighter", "soldier")
		choices.SpeciesSkill = skill
		choices.ClassSkills = []string{"acrobatics", "history"}
		rec := api.create("Fighter", "Soldier", choices)
		if (rec.Code == http.StatusOK) != (want == http.StatusOK) {
			t.Fatalf("%q: %d %s", skill, rec.Code, rec.Body)
		}
		if rec.Code != http.StatusOK {
			continue
		}
		var response struct {
			Campaign struct {
				ID uuid.UUID `json:"id"`
			} `json:"campaign"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = testPool.Exec(context.Background(), "DELETE FROM campaigns WHERE id=$1", response.Campaign.ID)
		})
	}
}

// #2108: a High Elf that finishes a Long Rest can change its lineage cantrip
// once, to one Edda casts and it doesn't have.
func TestIntegrationHighElfCantrip(t *testing.T) {
	_, e := newTraitTable(t, "fighter", "elf", "high-elf", 1)
	rest := func(entry string) game.ActionIntent {
		return game.ActionIntent{ActorID: e.mira, Kind: srd521.LongRest, EntryID: entry}
	}
	const change = "+lineage-cantrip="
	for entry, reason := range map[string]string{
		change + "prestidigitation":                      "already know",
		change + "sacred-flame":                          "Choose a Wizard cantrip",
		change + "minor-illusion":                        "Edda can cast",
		"stopped-after-2" + change + "dancing-lights":    "finish a Long Rest",
		change + "dancing-lights" + change + "fire-bolt": "Choose one",
	} {
		e.denied(rest(entry), reason)
	}
	e.cast("prestidigitation:light", 0, e.mira)
	request := e.request(rest(change + "dancing-lights"))
	e.failsWhole(request, [2]string{"player_characters", "UPDATE"})
	result := e.confirmTwice(request)
	if !strings.Contains(e.encode(result), "Prestidigitation is replaced by Dancing Lights") {
		t.Fatalf("receipt: %s", e.encode(result))
	}
	e.unavailable("prestidigitation:light", 0, "")
	yes := true
	e.must(e.engine().DeclareDancingLights(context.Background(), e.campaign, testUserID, game.DancingLightsRuling{Actor: e.mira, Location: e.location, Mode: "lights", ClearPath: &yes, Lights: []int{5, 15, 25, 45}}))
	e.cast("dancing-lights:lights", 0, e.mira)
	// One change for each Long Rest, and the new cantrip can be replaced later.
	e.denied(rest(change+"fire-bolt"), "16 hours")
	e.setClock(e.now() + 17*3600)
	e.confirm(e.request(rest(change + "fire-bolt")))
	e.unavailable("dancing-lights:lights", 0, "")
	if p := e.prepare(e.spell("fire-bolt", 0)); strings.Contains(p.Reason, "not available") {
		t.Fatalf("Fire Bolt: %+v", p)
	}

	_, wood := newTraitTable(t, "fighter", "elf", "wood-elf", 1)
	wood.denied(game.ActionIntent{ActorID: wood.mira, Kind: srd521.LongRest, EntryID: change + "dancing-lights"}, "Only a High Elf")
}

// #2101: a Rock Gnome makes at most three devices in 10 minutes each; a touch
// sets one off, it lasts 8 hours, and only its maker dismantles it.
func TestIntegrationClockworkDevices(t *testing.T) {
	_, e := newTraitTable(t, "fighter", "gnome", "rock-gnome", 1)
	const lighter = "clockwork/make/" + srd521.PrestiLight
	for _, entry := range []string{"clockwork/make/", "clockwork/make/fireball", lighter + "+" + srd521.PrestiSnuff} {
		e.denied(e.trait(entry), "one Prestidigitation effect")
	}
	start := e.now()
	request := e.request(e.trait(lighter))
	e.failsWhole(request, [2]string{"player_characters", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	made := receiptAs[srd521.SpeciesActionReceipt](t, e.confirmTwice(request))
	if made.TimeAfter != start+600 || e.now() != start+600 || made.Device == nil || made.Device.Effect != srd521.PrestiLight {
		t.Fatalf("made %+v at %d", made, e.now())
	}
	use, dismantle := "clockwork/use/"+made.Device.ID, "clockwork/dismantle/"+made.Device.ID
	if got := e.actions(); !slices.Contains(got, use) || !slices.Contains(got, dismantle) {
		t.Fatalf("actions %v", got)
	}
	// It does its one effect: lighting, never putting out.
	touch := e.confirmTwice(e.request(e.trait(use)))
	if r := receiptAs[srd521.SpeciesActionReceipt](t, touch); !strings.Contains(r.Reason, "is lit") || strings.Contains(r.Reason, "snuffed") {
		t.Fatalf("touched: %s", r.Reason)
	}

	// Another creature in the same place touches it but can't dismantle it.
	friend := e.character("Bram", []byte(e.scalar(`SELECT (stats#-'{srd521,species,devices}')::text FROM player_characters WHERE id=$1`, e.mira)), 1, 12, 0)
	friendly := func(entry string) game.ActionIntent {
		return game.ActionIntent{ActorID: friend, Kind: srd521.SpeciesAction, EntryID: entry}
	}
	if r := receiptAs[srd521.SpeciesActionReceipt](t, e.confirm(e.request(friendly(use)))); !strings.Contains(r.Reason, "Bram touches ") || !strings.Contains(r.Reason, "'s clockwork device") {
		t.Fatalf("friend: %s", r.Reason)
	}
	e.denied(friendly(dismantle), "Only the Gnome who made")
	var elsewhere uuid.UUID
	e.must(testPool.QueryRow(context.Background(), `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Away','room') RETURNING id`, e.campaign).Scan(&elsewhere))
	e.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, friend, elsewhere)
	e.denied(friendly(use), "isn't here")
	e.exec(`DELETE FROM player_characters WHERE id=$1`, friend)

	// Three at most; a Long Rest doesn't break them, 8 hours does.
	second := e.doTrait("clockwork/make/" + srd521.PrestiSnuff)
	e.doTrait(lighter)
	e.denied(e.trait(lighter), "already have three")
	gone := e.request(e.trait(use))
	e.setClock(made.TimeAfter + 8*3600 - 1)
	if !e.prepare(e.trait(use)).Available {
		t.Fatal("stopped before 8 hours")
	}
	e.setClock(made.TimeAfter + 8*3600)
	e.denied(e.trait(use), "no longer works")
	e.refused(gone)
	other := "clockwork/dismantle/" + second.Device.ID
	request = e.request(e.trait(other))
	e.failsWhole(request, [2]string{"player_characters", "UPDATE"})
	e.confirmTwice(request)
	e.denied(e.trait("clockwork/use/"+second.Device.ID), "no longer works")
	if live := len(e.actions()); live != 2+11 {
		t.Fatalf("%d actions: %v", live, e.actions())
	}

	// In a fight: no making; a Bonus Action touches, a Utilize action dismantles.
	third := e.actions()[0]
	e.startRoster("Bones", "skeleton", 30, 5)
	e.denied(e.trait(lighter), "you are in a fight")
	e.doTrait(third)
	if b := e.encounter().Budget; b.BonusAction || !b.Action {
		t.Fatalf("touch: %+v", b)
	}
	e.denied(e.trait(third), "onus action")
	e.doTrait(strings.Replace(third, "/use/", "/dismantle/", 1))
	if e.encounter().Budget.Action {
		t.Fatal("dismantling took no action")
	}

	_, forest := newTraitTable(t, "fighter", "gnome", "forest-gnome", 1)
	forest.denied(forest.trait(lighter), "Only a Rock Gnome")
	if len(forest.actions()) != 0 {
		t.Fatalf("Forest Gnome: %v", forest.actions())
	}
}

// speciesSpellCase is one leveled spell a lineage gives.
type speciesSpellCase struct {
	species, lineage, spell string
	level, slot, uses       int
	// scene makes what the spell needs and returns its target.
	scene func(e *circleEnv) uuid.UUID
}

func selfScene(e *circleEnv) uuid.UUID { return e.mira }

var speciesSpellCases = []speciesSpellCase{
	{"elf", "drow", "faerie-fire", 3, 1, 1, func(e *circleEnv) uuid.UUID {
		e.area("faerie-fire", areaOptions{distance: 30, size: 20, creatures: []uuid.UUID{e.creature("Ogre", 100, 30, "none")}})
		return e.mira
	}},
	{"elf", "drow", "darkness", 5, 2, 1, func(e *circleEnv) uuid.UUID {
		e.area("darkness", areaOptions{distance: 30, size: 15})
		return e.mira
	}},
	{"elf", "high-elf", "detect-magic", 3, 1, 1, selfScene},
	{"elf", "high-elf", "misty-step", 5, 2, 1, func(e *circleEnv) uuid.UUID {
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_teleport}',$2::jsonb) WHERE id=$1`, e.mira, e.encode(map[string]any{"profile": "teleport-v1", "location_id": e.location, "hidden": false, "distance_feet": 30, "seen": true, "occupied": false, "foe_distance_feet": nil}))
		return e.mira
	}},
	{"elf", "wood-elf", "longstrider", 3, 1, 1, selfScene},
	{"elf", "wood-elf", "pass-without-trace", 5, 2, 1, selfScene},
	{"gnome", "forest-gnome", "speak-with-animals", 1, 1, 2, selfScene},
}

// #2101, #2108 and #2111: a lineage's spell arrives with its level, is cast
// free as often as the trait says, then only with a slot, and the free cast
// comes back with a Long Rest and not a Short Rest. A class with slots and one
// without have the same trait.
func TestIntegrationLineageSpells(t *testing.T) {
	for _, tc := range speciesSpellCases {
		for _, class := range []string{"fighter", "wizard"} {
			t.Run(tc.lineage+"/"+tc.spell+"/"+class, func(t *testing.T) {
				p, e := newTraitTable(t, class, tc.species, tc.lineage, max(1, tc.level-1))
				free := tc.spell + ":" + srd521.CohortSpecies
				if tc.level > 1 {
					e.unavailable(free, tc.slot, "")
					p.toLevel(tc.level, class, traitHitDice[class])
				}
				target := tc.scene(e)
				uses := srd521.ProficiencyBonus(tc.level)
				if tc.uses == 1 {
					uses = 1
				}
				cast := func(entry string, slot int) srd521.CohortCastReceipt {
					t.Helper()
					return receiptAs[srd521.CohortCastReceipt](t, e.confirmTwice(e.request(e.spell(entry, slot), target)))
				}
				spent := func() {
					t.Helper()
					e.unavailable(free, tc.slot, "Long Rest")
				}
				e.unavailable(free, tc.slot+1, "")
				e.failsWhole(e.request(e.spell(free, tc.slot), target), [2]string{"player_characters", "UPDATE"})
				for range uses {
					if r := cast(free, tc.slot); r.SlotsBefore != r.SlotsAfter {
						t.Fatalf("the free cast took a slot: %+v", r)
					}
				}
				spent()
				if class == "wizard" {
					if tc.slot > 1 {
						e.unavailable(tc.spell, tc.slot-1, "")
					}
					target = tc.scene(e)
					if r := cast(tc.spell, tc.slot); r.SlotsAfter != r.SlotsBefore-1 {
						t.Fatalf("slot cast: %+v", r)
					}
				} else {
					e.unavailable(tc.spell, tc.slot, "")
				}
				e.rest("stopped-after-2")
				spent()
				e.rest("")
				target = tc.scene(e)
				if r := cast(free, tc.slot); r.SlotsBefore != r.SlotsAfter {
					t.Fatalf("after a Long Rest: %+v", r)
				}
			})
		}
	}
}

// #2111: Faerie Fire and Darkness have separate free casts, and the save DC
// comes from the lineage's ability, not the class's.
func TestIntegrationDrowSpellsAreSeparateAndUseTheLineageAbility(t *testing.T) {
	_, e := newTraitTable(t, "wizard", "elf", "drow", 5)
	// A Wizard casts with Intelligence; this Drow chose Charisma for its lineage.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,species,ability}','"charisma"') WHERE id=$1`, e.mira)
	sheet := e.sheetOf(e.mira)
	dc := 8 + sheet.Proficiency.Value + sheet.Abilities["charisma"].Modifier.Value
	if class := 8 + sheet.Proficiency.Value + sheet.Abilities["intelligence"].Modifier.Value; dc >= class {
		t.Fatalf("lineage DC %d, class DC %d: the test needs them to differ", dc, class)
	}
	// The Ogre's Dexterity save is +1. It meets the lineage's DC exactly, then
	// misses it by one.
	for face, outcome := range map[int]string{dc - 1: "succeeds", dc - 2: "fails"} {
		ogre := e.creature("Ogre", 100, 30, "none")
		e.area("faerie-fire", areaOptions{distance: 30, size: 20, creatures: []uuid.UUID{ogre}})
		e.dice.face = face
		if r := e.cast("faerie-fire:"+srd521.CohortSpecies, 1, e.mira); !strings.Contains(r.Results[0].Outcome, outcome) {
			t.Fatalf("a d20 of %d against DC %d: %s", face, dc, r.Results[0].Outcome)
		}
		e.setClock(e.now() + 17*3600)
		e.rest("")
	}
	e.area("faerie-fire", areaOptions{distance: 30, size: 20, creatures: []uuid.UUID{e.creature("Ogre", 100, 30, "none")}})
	e.cast("faerie-fire:"+srd521.CohortSpecies, 1, e.mira)
	e.area("darkness", areaOptions{distance: 30, size: 15})
	e.cast("darkness:"+srd521.CohortSpecies, 2, e.mira)
	e.unavailable("faerie-fire:"+srd521.CohortSpecies, 1, "Long Rest")
	e.unavailable("darkness:"+srd521.CohortSpecies, 2, "Long Rest")
	e.unavailable("misty-step:"+srd521.CohortSpecies, 2, "")
}
