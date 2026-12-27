package game

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Every class feature either works outside a fight or says why it doesn't.
func TestClassFeaturesOutsideAFight(t *testing.T) {
	channel := func(entry string) ActionIntent {
		return ActionIntent{Kind: combat.EncounterChannelDivinity, EntryID: entry}
	}
	for _, tc := range []struct {
		intent ActionIntent
		feet   int
		sight  bool
	}{
		{ActionIntent{Kind: combat.EncounterSecondWind}, 0, false},
		{ActionIntent{Kind: combat.EncounterWholeness}, 0, false},
		{ActionIntent{Kind: combat.EncounterHolyNimbus}, 0, false},
		{ActionIntent{Kind: combat.EncounterDragonWings}, 0, false},
		{ActionIntent{Kind: combat.EncounterInnateSorcery}, 0, false},
		{ActionIntent{Kind: combat.EncounterLayOnHands}, 5, false},
		{ActionIntent{Kind: combat.EncounterLandsAid}, 60, false},
		{channel(srd521.ChannelDivineSense), 0, false},
		{channel(srd521.DivineSenseLook), 0, false},
		{channel(srd521.SacredWeaponEnd), 0, false},
		{channel("divine-spark:heal"), 30, true},
	} {
		if feet, sight, ok := gathersWithin(tc.intent); !ok || feet != tc.feet || sight != tc.sight {
			t.Errorf("%s %s: %d feet, sight %v, %v", tc.intent.Kind, tc.intent.EntryID, feet, sight, ok)
		}
	}
	if feet, _, ok := gathersWithin(channel("preserve-life")); !ok || feet != 30 {
		t.Errorf("Preserve Life: %d feet, %v", feet, ok)
	}
	for _, intent := range []ActionIntent{
		{Kind: combat.EncounterRage}, {Kind: combat.EncounterPresence}, {Kind: combat.EncounterNaturesVeil}, {Kind: combat.EncounterSanctuary},
		channel("divine-spark:radiant"), channel("divine-spark:necrotic"), channel(srd521.ChannelTurnUndead), channel(srd521.ChannelAbjureFoes), channel(srd521.ChannelSacredWeapon + ":" + uuid.NewString()),
	} {
		if _, _, ok := gathersWithin(intent); ok || !strings.HasSuffix(fightOnly(intent), " works only in a fight.") {
			t.Errorf("%s %s outside a fight: %v, %q", intent.Kind, intent.EntryID, ok, fightOnly(intent))
		}
	}
	if fightOnly(ActionIntent{Kind: combat.EncounterDash}) != "" {
		t.Error("a Dash has a reason of its own")
	}
}

func TestDivineSenseFinds(t *testing.T) {
	for want, tc := range map[string]struct {
		known  []string
		ruling *DivineSenseRuling
	}{
		"you sense a wight (undead, 20 feet). Whether a place":                                              {[]string{"a wight (undead, 20 feet)"}, nil},
		"no Celestial, Fiend or Undead is within 60 feet. Nothing here has been consecrated or desecrated.": {nil, &DivineSenseRuling{}},
		"you sense an imp above. Consecrated or desecrated: the crypt.":                                     {nil, &DivineSenseRuling{Beings: "an imp above.", Hallowed: "the crypt."}},
	} {
		if got := DivineSenseFinds(tc.known, tc.ruling); !strings.HasPrefix(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// The preview leads on to every amount the pool allows and to each condition in reach.
func TestLayOnHandsChoices(t *testing.T) {
	sheet := &srd521.CharacterSheet{Scope: "paladin-14-features-isolated-fixture",
		Capabilities: []srd521.Capability{{ID: srd521.FeatureLayOnHands, Playable: true}, {ID: srd521.FeatureRestoringTouch, Playable: true}},
		Resources:    []srd521.Resource{{ID: srd521.FeatureLayOnHands, Current: 12, Maximum: 70}}}
	near := []touched{{"Bram", srd521.Conditions{Instances: []srd521.ConditionInstance{
		{ID: "a", Condition: srd521.ConditionStunned}, {ID: "b", Condition: srd521.ConditionRestrained}, {ID: "c", Condition: srd521.ConditionPoisoned}}}}}
	read := func(entry string) map[string]string {
		out := map[string]string{}
		for _, c := range layOnHandsChoices(ActionIntent{Kind: combat.EncounterLayOnHands, EntryID: entry}, sheet, near) {
			out[c.Label] = c.EntryID
		}
		return out
	}
	first := read("heal-5")
	for _, want := range []string{"Heal 5 Hit Points", "Heal 10 Hit Points", "Heal yourself as much as the pool allows", "Also remove Poisoned (5 points)", "Also end Stunned (5 points): Bram"} {
		if first[want] == "" {
			t.Errorf("no choice %q in %v", want, first)
		}
	}
	if first["Heal 15 Hit Points"] != "" || first["Also end Restrained (5 points): Bram"] != "" {
		t.Errorf("too much is offered: %v", first)
	}
	// With a condition chosen the pool heals less, and the choice can be taken back.
	second := read(first["Also end Stunned (5 points): Bram"])
	if second["Heal nothing and end what you chose (5 points)"] == "" || second["Heal 10 Hit Points and end what you chose (5 points)"] != "" || second["Don't end Stunned: Bram"] != "heal-5" {
		t.Errorf("after a condition: %v", second)
	}
	sheet.Capabilities = sheet.Capabilities[:1]
	if read("heal-5")["Also end Stunned (5 points): Bram"] != "" {
		t.Error("Restoring Touch without the feature")
	}
}
