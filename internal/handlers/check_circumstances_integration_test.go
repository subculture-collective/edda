//go:build integration

package handlers_test

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
)

// asks has the storyteller ask for a check.
func (f *storyFixture) asks(args map[string]any) {
	f.t.Helper()
	args = maps.Clone(args)
	args["dc"], args["reason"] = 12, "Get past it"
	if turn := f.say("I try it.", tells("You set about it.", uses(tools.RequestCheckToolName, args))); !slices.Contains(applied(turn), tools.RequestCheckToolName) {
		f.t.Fatalf("applied %v; the storyteller heard: %q", applied(turn), f.model.heard)
	}
}

func (f *storyFixture) stats() []byte {
	f.t.Helper()
	var stats []byte
	f.must(testPool.QueryRow(f.t.Context(), `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&stats))
	return stats
}

func (f *storyFixture) plainCheck(kind, ability, skill string) *game.ActionPreview {
	f.t.Helper()
	c, pc, err := game.ReadActionSnapshot(f.t.Context(), testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	a, err := game.PrepareStoredAction(f.t.Context(), testPool, c, pc, game.ActionIntent{ActorID: f.actor, Kind: kind, Ability: ability, Skill: skill}, false)
	f.must(err)
	if !a.Preview.Available {
		f.t.Fatalf("%s %s%s: %s", kind, ability, skill, a.Preview.Reason)
	}
	return a.Preview
}

func (f *storyFixture) carries(name, slug string) uuid.UUID {
	f.t.Helper()
	id := uuid.New()
	f.exec(`INSERT INTO items(id,campaign_id,player_character_id,name,item_type,rarity,equipped,properties) VALUES($1,$2,$3,$4,'misc','common',false,jsonb_build_object('srd521_id',$5::text))`, id, f.campaign, f.actor, name, slug)
	return id
}

// The roll a story asks for counts what the character wears, drank and uses,
// and the reasons the storyteller gives (#2357 I12, I32, I34, I36).
func TestIntegrationStoryCheckKnowsItsCircumstances(t *testing.T) {
	f := newStoryFixture(t)
	noted := func(p *game.ActionPreview, want string) bool {
		return slices.ContainsFunc(p.Options, func(o string) bool { return strings.HasPrefix(o, want) })
	}
	plain := f.plainCheck(srd521.AbilityCheck, "", "athletics").Modifier.Value

	gloves := uuid.New()
	f.exec(`UPDATE player_characters SET stats=stats||jsonb_build_object('srd521_worn',jsonb_build_array(jsonb_build_object('id',$2::text,'srd521_id',$3::text,'srd521_attuned',true))) WHERE id=$1`, f.actor, gloves.String(), srd521.GlovesOfSwimmingID)
	if got := f.plainCheck(srd521.AbilityCheck, "", "athletics").Modifier.Value; got != plain {
		t.Fatalf("the gloves changed every Athletics check: %d from %d", got, plain)
	}
	climb := map[string]any{"kind": "ability-check", "skill": "athletics", "involves": []any{"climbing"}, "advantage": "a friend's steady hands on the rope"}
	f.asks(climb)
	if shown := f.shown(t); shown == nil || !slices.Equal(shown.Circumstances, []string{"Advantage: a friend's steady hands on the rope"}) {
		t.Fatalf("shown: %+v", shown)
	}
	p := f.plainCheck(srd521.AbilityCheck, "", "athletics")
	if p.Modifier.Value != plain+5 || !noted(p, "Advantage on this roll (a friend's steady hands on the rope)") {
		t.Fatalf("climb: %+v, %q", p.Modifier, p.Options)
	}
	// Another check has nothing to do with it.
	if other := f.plainCheck(srd521.AbilityCheck, "", "acrobatics"); noted(other, "Advantage on this roll (") {
		t.Fatalf("Acrobatics: %q", other.Options)
	}
	rolled := f.roll(srd521.AbilityCheck, "", "athletics", 3, 9)
	receipt := receiptAs[srd521.CheckReceipt](t, rolled)
	if receipt.Mode != "advantage" || receipt.Total != 9+plain+5 || !strings.Contains(rolled.Narrative, "Advantage from a friend's steady hands on the rope.") {
		t.Fatalf("%+v: %s", receipt, rolled.Narrative)
	}
	if a := f.asked(); a == nil || !a.Rolled || a.Total != receipt.Total {
		t.Fatalf("answered: %+v", a)
	}
	// The next roll is an ordinary one again.
	if again := f.plainCheck(srd521.AbilityCheck, "", "athletics"); again.Modifier.Value != plain || noted(again, "Advantage on this roll (") {
		t.Fatalf("after the roll: %+v, %q", again.Modifier, again.Options)
	}

	// A Potion of Climbing helps while it lasts, and the wet wall cancels it.
	f.exec(`UPDATE player_characters SET stats=stats||jsonb_build_object($2::text,jsonb_build_array(jsonb_build_object('id',$3::text,'potion',$4::text,'started_at',0,'expires_at',2000000000))) WHERE id=$1`, f.actor, srd521.PotionsKey, uuid.NewString(), srd521.PotionOfClimbingID)
	f.asks(map[string]any{"kind": "ability-check", "skill": "athletics", "involves": []any{"climbing"}, "disadvantage": "the wet wall"})
	if p := f.plainCheck(srd521.AbilityCheck, "", "athletics"); !noted(p, "Advantage on this roll (Potion of Climbing)") || !noted(p, "Disadvantage on this roll (the wet wall)") {
		t.Fatalf("potion: %q", p.Options)
	}
	rolled = f.roll(srd521.AbilityCheck, "", "athletics", 11)
	if r := receiptAs[srd521.CheckReceipt](t, rolled); r.Mode != "ordinary" || !strings.Contains(rolled.Narrative, "Disadvantage from the wet wall.") || !slices.Contains(r.DisadvantageFrom, "the wet wall") {
		t.Fatalf("both: %+v, %s", r, rolled.Narrative)
	}

	// Gear counts only while the character has it.
	crowbar := f.carries("Old Crowbar", "crowbar")
	f.asks(map[string]any{"kind": "ability-check", "ability": "strength", "gear": "crowbar"})
	if shown := f.shown(t); !slices.Equal(shown.Circumstances, []string{"You use: crowbar"}) {
		t.Fatalf("shown: %+v", shown)
	}
	p = f.plainCheck(srd521.AbilityCheck, "strength", "")
	if !noted(p, "Advantage on this roll (Old Crowbar)") {
		t.Fatalf("crowbar: %q", p.Options)
	}
	f.exec(`UPDATE items SET player_character_id=NULL WHERE id=$1`, crowbar)
	if lost := f.plainCheck(srd521.AbilityCheck, "strength", ""); noted(lost, "Advantage on this roll (") || !noted(lost, "Not applied: the character has nothing called") {
		t.Fatalf("without it: %q", lost.Options)
	}
	if _, err := f.storyEngine().ConfirmAction(t.Context(), f.campaign, engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent}); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("the old preview was confirmed: %v", err)
	}

	// Perfume counts for the hour after it was put on, when its vial is empty.
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$2,'0','potion'],to_jsonb($3::text)) WHERE id=$1`, f.actor, srd521.PotionsKey, srd521.PerfumeID)
	f.asks(map[string]any{"kind": "ability-check", "skill": "persuasion", "gear": "Perfume"})
	if p := f.plainCheck(srd521.AbilityCheck, "", "persuasion"); !noted(p, "Advantage on this roll (Perfume)") {
		t.Fatalf("perfume: %q", p.Options)
	}

	// Eyes of Minute Seeing help only with what is within a foot.
	f.exec(`UPDATE player_characters SET stats=stats||jsonb_build_object('srd521_worn',jsonb_build_array(jsonb_build_object('id',$2::text,'srd521_id',$3::text))) WHERE id=$1`, f.actor, uuid.NewString(), srd521.EyesOfMinuteSeeingID)
	for near, want := range map[string]bool{"examining-within-1-foot": true, "sight": false} {
		f.asks(map[string]any{"kind": "ability-check", "skill": "investigation", "involves": []any{near}})
		if p := f.plainCheck(srd521.AbilityCheck, "", "investigation"); noted(p, "Advantage on this roll (Eyes of Minute Seeing)") != want {
			t.Fatalf("%s: %q", near, p.Options)
		}
	}

	// A Mantle of Spell Resistance helps against a spell, and only then.
	f.exec(`UPDATE player_characters SET stats=stats||jsonb_build_object('srd521_worn',jsonb_build_array(jsonb_build_object('id',$2::text,'srd521_id',$3::text,'srd521_attuned',true))) WHERE id=$1`, f.actor, uuid.NewString(), srd521.MantleOfResistanceID)
	for _, spell := range []bool{true, false} {
		f.asks(map[string]any{"kind": "saving-throw", "ability": "wisdom", "against": "frightened", "spell": spell})
		if p := f.plainCheck(srd521.SavingThrow, "wisdom", ""); noted(p, "Advantage on this roll (Mantle of Spell Resistance)") != spell {
			t.Fatalf("spell %v: %q", spell, p.Options)
		}
		if shown := f.shown(t); slices.Contains(shown.Circumstances, "It is against a spell") != spell {
			t.Fatalf("shown: %+v", shown)
		}
	}
	// Extreme heat weighs on whoever wears heavy armor.
	f.asks(map[string]any{"kind": "saving-throw", "ability": "constitution", "against": "extreme-heat"})
	if shown := f.shown(t); !slices.Contains(shown.Circumstances, "It is against extreme heat") {
		t.Fatalf("shown: %+v", shown)
	}
	if p := f.plainCheck(srd521.SavingThrow, "constitution", ""); noted(p, "Disadvantage on this roll (") != (srd521.HotArmor(f.stats()) != "") {
		t.Fatalf("heat: %q", p.Options)
	}

	// A check that needs a sense fails without it.
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}','{"instances":[{"id":"b","condition":"blinded","source":"srd-5.2.1:content/spells/blindness-deafness"}]}') WHERE id=$1`, f.actor)
	f.asks(map[string]any{"kind": "ability-check", "skill": "perception", "involves": []any{"sight"}})
	if r := receiptAs[srd521.CheckReceipt](t, f.roll(srd521.AbilityCheck, "", "perception")); r.AutomaticFailure == "" || len(r.Dice) != 0 {
		t.Fatalf("blinded: %+v", r)
	}
}

// The storyteller is told what the character's records don't allow, and the
// player sees no such check.
func TestIntegrationStoryCheckRefusesWhatIsntSo(t *testing.T) {
	f := newStoryFixture(t)
	f.carries("Map", "map")
	f.carries("Torch", "torch")
	f.carries("Perfume", "perfume")
	f.carries("Bedroll", "bedroll")
	f.exec(`UPDATE player_characters SET stats=stats||jsonb_build_object('srd521_worn',jsonb_build_array(jsonb_build_object('id',$2::text,'srd521_id',$3::text,'srd521_attuned',true),jsonb_build_object('id',$4::text,'srd521_id',$5::text,'srd521_attuned',true))) WHERE id=$1`, f.actor, uuid.NewString(), srd521.PeriaptAgainstPoison, uuid.NewString(), srd521.BootsOfWinterlandsID)
	for name, tc := range map[string]struct {
		args map[string]any
		want string
	}{
		"gear nobody has":     {map[string]any{"kind": "ability-check", "ability": "strength", "gear": "Crowbar"}, "nothing called"},
		"gear with no rule":   {map[string]any{"kind": "ability-check", "ability": "strength", "gear": "Torch"}, "no rule of its own"},
		"gear for another":    {map[string]any{"kind": "ability-check", "skill": "athletics", "gear": "Map"}, "Map helps with Wisdom (Survival)"},
		"perfume in its vial": {map[string]any{"kind": "ability-check", "skill": "persuasion", "gear": "Perfume"}, "isn't wearing its Perfume"},
		"cold in a bedroll":   {map[string]any{"kind": "saving-throw", "ability": "constitution", "gear": "Bedroll"}, "succeeds automatically on saving throws against extreme cold"},
		"no quarry":           {map[string]any{"kind": "ability-check", "skill": "survival", "involves": []any{"finding-marked-quarry"}}, "Hunter's Mark"},
		"an immune character": {map[string]any{"kind": "saving-throw", "ability": "constitution", "against": "poisoned"}, "immune to the poisoned condition"},
		"cold in warm boots":  {map[string]any{"kind": "saving-throw", "ability": "constitution", "against": "extreme-cold"}, "succeeds against extreme cold without a roll (Boots of the Winterlands)"},
		"a spell for a check": {map[string]any{"kind": "ability-check", "ability": "strength", "spell": true}, "spell is for a saving throw"},
		"a sense for a save":  {map[string]any{"kind": "saving-throw", "ability": "constitution", "involves": []any{"sight"}}, "involves is for an ability check"},
	} {
		t.Run(name, func(t *testing.T) {
			tc.args["dc"], tc.args["reason"] = 12, "Get past it"
			f.refused(uses(tools.RequestCheckToolName, tc.args))
			if !slices.ContainsFunc(f.model.heard, func(said string) bool { return strings.Contains(said, tc.want) }) {
				t.Errorf("the storyteller heard %q", f.model.heard)
			}
			if f.asked() != nil {
				t.Error("the check is open")
			}
		})
	}
}

// #2357 I36: Eyes of the Eagle roll with Advantage on a sheet check that relies on
// sight, as its preview says.
func TestIntegrationSightCheckUsesEyes(t *testing.T) {
	f := newSpatialFixture(t)
	f.facts(`"distance_feet":30,"line_of_sight":true,"cover":"none","light":"bright","obscurement":"none"`)
	f.senses(`{"darkvision_feet":0}`)
	_, err := testPool.Exec(t.Context(), `UPDATE player_characters SET stats=stats||jsonb_build_object('srd521_worn',jsonb_build_array(jsonb_build_object('id',$2::text,'srd521_id',$3::text))) WHERE id=$1`, f.actor, uuid.NewString(), srd521.EyesOfTheEagleID)
	f.must(err)
	p := f.sight(f.target)
	if !p.Available || !slices.Contains(p.Options, "Advantage on this roll (Eyes of the Eagle): roll two d20s and keep the higher.") {
		t.Fatalf("preview: %+v", p)
	}
	f.dice.d20 = []int{4, 15}
	_, result := f.confirm(p)
	if r := receiptAs[srd521.CheckReceipt](t, result); r.Mode != "advantage" || !slices.Contains(r.AdvantageFrom, "Eyes of the Eagle") {
		t.Fatalf("receipt: %+v", r)
	}
}
