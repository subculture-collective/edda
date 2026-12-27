//go:build integration

package handlers_test

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// offered is the preview that the web app and the terminal get.
func (f *featureTable) offered(intent game.ActionIntent) *game.ActionPreview {
	f.t.Helper()
	c, pc, err := game.ReadActionSnapshot(f.t.Context(), testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	intent.ActorID = f.actor
	a, err := game.PreviewStoredAction(f.t.Context(), testPool, c, pc, intent)
	f.must(err)
	return a.Preview
}

// needsClass is a refusal for a character without the class.
var needsClass = regexp.MustCompile(`(needs?|requires) an? ([a-z]+ )*(Barbarian|Bard|Berserker|Cleric|Druid|Fighter|Monk|Oath|Circle|Paladin|Ranger|Rogue|Sorcerer|Warlock|Wizard)`)

// classActions previews every class action on the sheet: what each is, whether
// it can be taken now and how many targets it names.
func (f *featureTable) classActions() (lines []string) {
	f.t.Helper()
	actions := f.sheet().ClassActions
	// The terminal numbers the same list.
	terminal, err := f.featureEngine().ClassActions(f.t.Context(), f.campaign)
	f.must(err)
	if !slices.Equal(terminal, actions) {
		f.t.Errorf("terminal %+v, sheet %+v", terminal, actions)
	}
	for _, a := range actions {
		p := f.offered(game.ActionIntent{Kind: a.Kind, EntryID: a.EntryID, SlotLevel: a.SlotLevel})
		line := strings.TrimPrefix(a.Kind, "combat-")
		if a.EntryID != "" {
			line += ":" + strings.ReplaceAll(a.EntryID, f.weapon.String(), "WEAPON")
		}
		if a.SlotLevel > 0 {
			line += fmt.Sprintf("/%d", a.SlotLevel)
		}
		switch {
		case !p.Available:
			line += " no"
			// The character has the feature, so nothing may say otherwise.
			if needsClass.MatchString(p.Reason) {
				f.t.Errorf("%s: %s", line, p.Reason)
			}
		case p.TargetChoice != "" && p.MaxTargets > 0:
			line += fmt.Sprintf(" %s up to %d", p.TargetChoice, p.MaxTargets)
		case p.TargetChoice != "":
			line += " " + p.TargetChoice
		default:
			line += " yes"
		}
		if a.Label == "" {
			f.t.Errorf("%s has no label", line)
		}
		lines = append(lines, line)
	}
	return lines
}

// Every action that a sheet lists for a class feature is one the rules know, and
// its preview says how many targets the confirmation names.
func TestIntegrationClassActions(t *testing.T) {
	channelled := func(class, subclass string, features map[string]any) func(*testing.T) *featureTable {
		return func(t *testing.T) *featureTable {
			f, _ := channelTable(t, class, 20, 16, subclass)
			if features != nil {
				f.spend(features)
			}
			return f
		}
	}
	for class, want := range map[string]struct {
		setup func(*testing.T) *featureTable
		lines []string
	}{
		"barbarian": {func(t *testing.T) *featureTable {
			f := newFeatureTable(t, "barbarian18")
			f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,subclass}','"berserker"') WHERE id=$1`, f.actor)
			f.openFoe()
			f.act(combat.EncounterStart, "", f.target, 18, 2, 2)
			return f
		}, []string{"rage yes", "rage:pounce-5 no", "rage:pounce-10 no", "rage:pounce-15 no", "start:persistent-rage no", "intimidating-presence required up to 1", "intimidating-presence:restore no"}},
		"bard": {channelled("bard", "college-of-lore", map[string]any{"inspiration_spent": 1}), []string{"bardic-inspiration required",
			"font-of-inspiration/1 yes", "font-of-inspiration/2 yes", "font-of-inspiration/3 yes", "font-of-inspiration/4 yes", "font-of-inspiration/5 yes", "font-of-inspiration/6 yes", "font-of-inspiration/7 yes", "font-of-inspiration/8 yes", "font-of-inspiration/9 yes"}},
		"cleric": {channelled("cleric", "life-domain", nil), []string{"channel-divinity:divine-spark:heal required", "channel-divinity:divine-spark:necrotic required", "channel-divinity:divine-spark:radiant required",
			"channel-divinity:turn-undead required up to 2", "channel-divinity:turn-undead:sear required up to 2", "channel-divinity:preserve-life no"}},
		"paladin": {func(t *testing.T) *featureTable {
			f, _ := channelTable(t, "paladin", 20, 16, srd521.OathOfDevotion)
			f.exec(`UPDATE player_characters SET hp=20 WHERE id=$1`, f.actor)
			f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(f.actor, 20); return nil })
			return f
		}, []string{"lay-on-hands:heal-max required", "lay-on-hands:heal-5 required", "lay-on-hands:poison no", "lay-on-hands:heal-max+poison no",
			"channel-divinity:divine-sense yes", "channel-divinity:sacred-weapon:WEAPON yes", "channel-divinity:abjure-foes required up to 1", "holy-nimbus yes"}},
		"druid": {channelled("druid", srd521.CircleOfTheLand, map[string]any{"land": "arid", "known_forms": []string{"wolf"}}), []string{"wild-shape:wolf yes", "wild-shape:wolf:fall yes",
			"wild-resurgence-use/1 no", "wild-resurgence-use/2 no", "wild-resurgence-use/3 no", "wild-resurgence-use/4 no", "wild-resurgence-use/5 no", "wild-resurgence-use/6 no", "wild-resurgence-use/7 no", "wild-resurgence-use/8 no", "wild-resurgence-use/9 no",
			"wild-resurgence-slot yes", "nature-magician/2 yes", "nature-magician/4 yes", "nature-magician/6 yes", "nature-magician/8 yes",
			"lands-aid required up to 2", "natures-sanctuary no", "move-natures-sanctuary no"}},
		"fighter": {func(t *testing.T) *featureTable {
			f := newResourceTable(t, "fighter", 5, 10)
			f.openFoe()
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			return f
		}, []string{"second-wind yes", "second-wind:shift-toward-5 no", "second-wind:shift-toward-10 no", "second-wind:shift-toward-15 no", "second-wind:shift-away-5 yes", "second-wind:shift-away-10 yes", "second-wind:shift-away-15 yes", "action-surge yes"}},
		"monk": {func(t *testing.T) *featureTable {
			f := newMonkTable(t, 18, classLevelXP[18])
			f.openHand()
			f.vibrate(100)
			f.monkWolfFoe(5)
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			return f
		}, []string{"start:uncanny-metabolism no", "dash:step-of-the-wind yes", "dash:step-of-the-wind-focus yes", "disengage:patient-defense yes", "disengage:patient-defense-focus yes",
			"wholeness-of-body yes", "superior-defense yes", "end-quivering-palm yes", "end-quivering-palm:detonate required", "end-quivering-palm:detonate-attack required"}},
		"ranger": {channelled("ranger", srd521.Hunter, nil), []string{"ranger-tireless yes", "natures-veil yes"}},
		"rogue": {channelled("rogue", srd521.Thief, nil), []string{"dash:cunning-action yes", "disengage:cunning-action yes", "hide:cunning-action no",
			"sleight-of-hand:pick-lock:fast-hands no", "sleight-of-hand:disarm-trap:fast-hands no", "sleight-of-hand:pick-pocket:fast-hands no", "steady-aim yes"}},
		"sorcerer": {channelled("sorcerer", srd521.DraconicSorcery, map[string]any{"sorcery_points_spent": 10}), []string{"innate-sorcery yes",
			"flexible-casting-points/1 yes", "flexible-casting-points/2 yes", "flexible-casting-points/3 yes", "flexible-casting-points/4 yes", "flexible-casting-points/5 yes", "flexible-casting-points/6 yes", "flexible-casting-points/7 yes", "flexible-casting-points/8 yes", "flexible-casting-points/9 yes",
			"flexible-casting-slot/1 yes", "flexible-casting-slot/2 yes", "flexible-casting-slot/3 yes", "flexible-casting-slot/4 yes", "flexible-casting-slot/5 yes", "dragon-wings yes"}},
		"warlock": {channelled("warlock", "fiend-patron", nil), []string{"magical-cunning no"}},
		"wizard":  {channelled("wizard", srd521.Evoker, nil), nil},
	} {
		t.Run(class, func(t *testing.T) {
			if got := want.setup(t).classActions(); !slices.Equal(got, want.lines) {
				t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want.lines, "\n"))
			}
		})
	}
}

// Preserve Life names the Hit Points to divide, and Land's Aid whom it can heal.
func TestIntegrationClassActionChoices(t *testing.T) {
	f, skeleton := channelTable(t, "cleric", 20, 16, "life-domain")
	p := f.offered(channel("preserve-life"))
	if p.Available || p.SharePool != 100 || len(p.Targets) != 1 || p.Targets[0].ID != skeleton || p.TargetChoice != "" {
		t.Fatalf("Preserve Life: %+v", p)
	}
	if p = f.offered(channel("preserve-life:" + skeleton.String() + "=1")); !p.Available || p.TargetChoice != "" || p.SharePool != 100 {
		t.Fatalf("shared: %+v", p)
	}

	f, skeleton = channelTable(t, "druid", 5, 10, srd521.CircleOfTheLand)
	aid := game.ActionIntent{Kind: combat.EncounterLandsAid}
	p = f.offered(aid)
	heals := []string{"", srd521.LandsAidHealPrefix + f.actor.String(), srd521.LandsAidHealPrefix + f.target.String(), srd521.LandsAidHealPrefix + skeleton.String()}
	var got []string
	for _, c := range p.Choices {
		got = append(got, c.EntryID)
		aid.EntryID = c.EntryID
		want := game.TargetOptional
		if c.EntryID == "" {
			want = game.TargetRequired
		}
		if p := f.offered(aid); !p.Available || p.TargetChoice != want || p.MaxTargets != 2 {
			t.Fatalf("%s: %+v", c.Label, p)
		}
	}
	slices.Sort(got)
	slices.Sort(heals)
	if !slices.Equal(got, heals) {
		t.Fatalf("heals %v, want %v", got, heals)
	}
	// Healing alone names no other creature.
	aid.EntryID = srd521.LandsAidHealPrefix + skeleton.String()
	if r := receiptAs[srd521.LandsAidReceipt](t, f.roll(f.request(f.offered(aid), uuid.Nil), 3, 4, 5, 6)); r.Healing != 11 || len(r.Results) != 1 {
		t.Fatalf("receipt: %+v", r)
	}
}

// With several foes a step names the one it goes toward or away from.
func TestIntegrationAimedMoveOffersFoes(t *testing.T) {
	f, _ := newPackTable(t)
	for _, kind := range []string{combat.EncounterRetreat, combat.EncounterApproach} {
		p := f.offered(game.ActionIntent{Kind: kind})
		if !p.Available || p.TargetChoice != game.TargetOptional || p.MaxTargets != 0 || len(p.Targets) != 2 || !strings.Contains(strings.Join(p.Options, " "), "unless you name another foe") {
			t.Fatalf("%s: %+v", kind, p)
		}
		if kind == combat.EncounterRetreat {
			f.roll(f.request(p, f.target), 1, 1)
		}
	}
	if p := f.offered(game.ActionIntent{Kind: combat.EncounterMove}); p.TargetChoice != "" || len(p.Targets) != 0 {
		t.Fatalf("a plain step names a foe: %+v", p)
	}
}
