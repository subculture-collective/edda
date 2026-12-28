package tui

import (
	"context"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

type fightMock struct {
	packMock
	target uuid.UUID
	// foes offers two creatures to step toward or away from.
	foes bool
}

func (m *fightMock) PreviewFight(_ context.Context, _ uuid.UUID, intent game.ActionIntent) (*game.ActionPreview, error) {
	kind := intent.Kind
	if (kind == combat.EncounterApproach || kind == combat.EncounterRetreat) && m.foes {
		return &game.ActionPreview{Available: true, ExpectedRevision: "fight", Intent: intent, Options: []string{"Move."}, Targets: []game.ActionTarget{{ID: m.target, Label: "Known rival"}, {ID: uuid.New(), Label: "Second rival"}}}, nil
	}
	if kind != combat.EncounterStart && kind != combat.EncounterReact && kind != combat.EncounterGiantBoon && kind != combat.EncounterWildShape && kind != combat.EncounterFamiliarAttack && kind != combat.EncounterHelp && !srd521.FamiliarStands(intent.EntryID) {
		return &game.ActionPreview{Available: true, ExpectedRevision: "fight", Intent: intent}, nil
	}
	targets := []game.ActionTarget{{ID: m.target, Label: "Known rival"}, {ID: uuid.New(), Label: "Ineligible rival", UnavailableReason: "No line of sight"}}
	if kind == combat.EncounterReact {
		targets = targets[:1]
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "fight", Intent: intent, Options: []string{"Next step: " + kind}, Targets: targets}, nil
}

func TestTUIFight(t *testing.T) {
	m := &fightMock{target: uuid.New()}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 170, Height: 40})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/fight")
	view := a.narrativeView().View()
	if !strings.Contains(view, "Known rival") || strings.Contains(view, "Ineligible rival") || a.records.pack != nil {
		t.Fatal(view)
	}
	send("/fight " + uuid.NewString())
	if a.records.pack != nil || !strings.Contains(a.narrativeView().View(), "That target is unavailable.") {
		t.Fatal("an unlisted target was held")
	}
	weapon := uuid.NewString()
	send("/fight " + m.target.String() + " " + weapon)
	send("/confirm-fight")
	m.fail = false
	send("/confirm-fight")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].TargetID != m.target || m.requests[0].Intent.EntryID != weapon || a.records.pack != nil {
		t.Fatalf("sealed retry lost: %+v", m.requests)
	}
	for _, command := range []string{"/fight react", "/fight react " + weapon} {
		send(command)
		if p := a.records.pack; p == nil || p.Intent.Kind != combat.EncounterReact || p.TargetID != m.target || p.Intent.EntryID != strings.TrimSpace(strings.TrimPrefix(command, "/fight react")) {
			t.Fatalf("%s: %+v", command, p)
		}
		send("/cancel-fight")
	}
	for command, entry := range map[string]string{"/fight react unarmed": "damage", "/fight react unarmed+knock-out": "damage+knock-out"} {
		send(command)
		if p := a.records.pack; p == nil || p.Intent.Kind != combat.EncounterReact || p.Intent.EntryID != entry {
			t.Fatalf("%s: %+v", command, p)
		}
		send("/cancel-fight")
	}
	send("/fight react unarmed+flurry")
	if a.records.pack != nil {
		t.Fatal("a reaction took a Flurry of Blows")
	}
	send("/fight react now")
	if a.records.pack != nil {
		t.Fatal("a reaction took a malformed weapon")
	}
	send("/fight end-turn")
	send("/confirm-fight")
	if len(m.requests) != 3 || m.requests[2].Intent.Kind != combat.EncounterEndTurn || m.requests[2].TargetID != uuid.Nil {
		t.Fatalf("end turn: %+v", m.requests)
	}
	// Turns, reactions and species traits. A boon with one creature hit names it;
	// with more, it lists them.
	for command, want := range map[string]game.ActionIntent{
		"/fight boon " + m.target.String():                     {Kind: combat.EncounterGiantBoon},
		"/fight escape athletics":                              {Kind: combat.EncounterEscape, Skill: "athletics"},
		"/fight escape acrobatics strength":                    {Kind: combat.EncounterEscape, Skill: "acrobatics", Ability: "strength"},
		"/fight escape free":                                   {Kind: combat.EncounterEscape, Skill: srd521.FreeEscapeSkill},
		"/fight jaunt":                                         {Kind: combat.EncounterCloudsJaunt},
		"/fight large-form":                                    {Kind: combat.EncounterLargeForm},
		"/fight large-form end":                                {Kind: combat.EncounterLargeForm, EntryID: "end"},
		"/fight mist end":                                      {Kind: srd521.EndGaseousForm},
		"/fight shape end":                                     {Kind: srd521.EndAnimalShape},
		"/fight cloud turn":                                    {Kind: srd521.WindWalkTurn},
		"/fight cloud turn all":                                {Kind: srd521.WindWalkTurn, EntryID: "all"},
		"/fight stones-endurance":                              {Kind: combat.EncounterStonesEndurance},
		"/fight storms-thunder":                                {Kind: combat.EncounterStormsThunder},
		"/fight snare-missile":                                 {Kind: combat.EncounterSnare},
		"/fight absorb-spell":                                  {Kind: combat.EncounterAbsorb},
		"/fight catch-arrow":                                   {Kind: combat.EncounterCatchArrow},
		"/fight hide":                                          {Kind: combat.EncounterHide},
		"/fight rush":                                          {Kind: combat.EncounterDash, EntryID: "adrenaline-rush"},
		"/fight breath line":                                   {Kind: combat.EncounterBreathWeapon, EntryID: "line"},
		"/fight wings dismiss":                                 {Kind: combat.EncounterDraconicFlight, EntryID: "dismiss"},
		"/fight rebuke":                                        {Kind: combat.EncounterHellishRebuke, EntryID: "species", SlotLevel: 1},
		"/fight rebuke 2":                                      {Kind: combat.EncounterHellishRebuke, SlotLevel: 2},
		"/fight shield 1":                                      {Kind: combat.EncounterShield, SlotLevel: 1},
		"/fight counterspell 3":                                {Kind: combat.EncounterCounterspell, SlotLevel: 3},
		"/fight shield scroll:" + weapon:                       {Kind: combat.EncounterShield, ItemID: uuid.MustParse(weapon)},
		"/fight rebuke scroll:" + weapon:                       {Kind: combat.EncounterHellishRebuke, ItemID: uuid.MustParse(weapon)},
		"/fight countercharm":                                  {Kind: srd521.CountercharmAction},
		"/fight improve-fate":                                  {Kind: combat.EncounterFate, EntryID: "penalty"},
		"/fight cutting-words damage":                          {Kind: combat.EncounterCuttingWords, EntryID: "damage"},
		"/fight animate-dead attack":                           {Kind: combat.EncounterCommandUndead, EntryID: "attack"},
		"/fight create-undead dodge":                           {Kind: combat.EncounterCommandUndead, EntryID: "create-undead:dodge"},
		"/fight finger-of-death attack":                        {Kind: combat.EncounterCommandUndead, EntryID: "finger-of-death:attack"},
		"/fight simulacrum attack":                             {Kind: combat.EncounterCommandUndead, EntryID: "simulacrum:attack"},
		"/fight planar-ally attack":                            {Kind: combat.EncounterCommandUndead, EntryID: "planar-ally:attack"},
		"/fight giant-insect dodge":                            {Kind: combat.EncounterCommandUndead, EntryID: "giant-insect:dodge"},
		"/fight summon-dragon attack":                          {Kind: combat.EncounterCommandUndead, EntryID: "summon-dragon:attack"},
		"/fight planar-binding dodge":                          {Kind: combat.EncounterCommandUndead, EntryID: "planar-binding:dodge"},
		"/fight true-polymorph dodge":                          {Kind: combat.EncounterCommandUndead, EntryID: "true-polymorph:dodge"},
		"/fight animate-objects attack":                        {Kind: combat.EncounterCommandUndead, EntryID: "animate-objects:attack"},
		"/fight familiar sting":                                {Kind: combat.EncounterOrderFamiliar, EntryID: "sting"},
		"/fight familiar help":                                 {Kind: combat.EncounterOrderFamiliar, EntryID: "help"},
		"/fight familiar help " + m.target.String():            {Kind: combat.EncounterOrderFamiliar, EntryID: "help"},
		"/fight familiar stay " + m.target.String():            {Kind: combat.EncounterOrderFamiliar, EntryID: "stay"},
		"/fight help " + m.target.String():                     {Kind: combat.EncounterHelp},
		"/fight familiar dodge":                                {Kind: combat.EncounterOrderFamiliar, EntryID: "dodge"},
		"/fight familiar attack":                               {Kind: combat.EncounterCommandFamiliar, EntryID: "attack"},
		"/fight familiar attack radiant":                       {Kind: combat.EncounterCommandFamiliar, EntryID: "attack-radiant"},
		"/fight familiar ward":                                 {Kind: combat.EncounterFamiliarWard},
		"/fight familiar strike " + m.target.String():          {Kind: combat.EncounterFamiliarAttack, EntryID: "attack"},
		"/fight familiar strike necrotic " + m.target.String(): {Kind: combat.EncounterFamiliarAttack, EntryID: "attack-necrotic"},
		"/fight pick-lock":                                     {Kind: combat.EncounterSleight, EntryID: "pick-lock"},
		"/fight disarm-trap fast":                              {Kind: combat.EncounterSleight, EntryID: "disarm-trap:fast-hands"},
		"/fight pick-pocket fast":                              {Kind: combat.EncounterSleight, EntryID: "pick-pocket:fast-hands"},
		"/fight nimble hide":                                   {Kind: combat.EncounterHide, EntryID: "cunning-action"},
		"/fight form bite+knock-out " + m.target.String():      {Kind: combat.EncounterWildShape, EntryID: "form-attack:bite+knock-out"},
	} {
		send(command)
		p := a.records.pack
		if p == nil || p.Intent != want || (p.TargetID == m.target) != strings.Contains(command, m.target.String()) {
			t.Fatalf("%s: %+v", command, p)
		}
		send("/cancel-fight")
	}
	for _, command := range []string{"/fight boon", "/fight boon " + uuid.NewString(), "/fight boon now", "/fight jaunt now", "/fight large-form now", "/fight shield", "/fight shield 10", "/fight shield scroll:", "/fight react scroll:" + weapon, "/fight breath", "/fight wings now", "/fight animate-dead", "/fight create-undead hide", "/fight form", "/fight form bite now", "/fight react bite", "/fight familiar", "/fight familiar sting now", "/fight familiar help me", "/fight familiar sting " + m.target.String(), "/fight help " + uuid.NewString(), "/fight familiar attack " + m.target.String(), "/fight familiar strike now", "/fight familiar strike " + uuid.NewString()} {
		if send(command); a.records.pack != nil {
			t.Fatalf("%s was held", command)
		}
	}
	// Among several foes a step may name the one it is measured from.
	m.foes = true
	send("/fight retreat")
	if p := a.records.pack; p == nil || p.TargetID != uuid.Nil || !strings.Contains(a.narrativeView().View(), "Your foes: Known rival ("+m.target.String()+")") {
		t.Fatalf("retreat: %+v", p)
	}
	send("/cancel-fight")
	send("/fight approach " + m.target.String())
	if p := a.records.pack; p == nil || p.Intent.Kind != combat.EncounterApproach || p.TargetID != m.target {
		t.Fatalf("approach: %+v", p)
	}
	send("/cancel-fight")
	for _, command := range []string{"/fight approach " + uuid.NewString(), "/fight retreat now", "/fight escape", "/fight escape stealth"} {
		if send(command); a.records.pack != nil {
			t.Fatalf("%s was held", command)
		}
	}
	m.foes = false
	send("/fight boon")
	if view := a.narrativeView().View(); !strings.Contains(view, "Creatures you just hit: Known rival") {
		t.Fatal(view)
	}
	send("/fight form multiattack")
	if view := a.narrativeView().View(); a.records.pack != nil || !strings.Contains(view, "Creatures in its reach: Known rival") {
		t.Fatal(view)
	}
	send("/fight familiar strike")
	if view := a.narrativeView().View(); a.records.pack != nil || !strings.Contains(view, "Creatures your familiar can attack: Known rival") {
		t.Fatal(view)
	}
	// An Opportunity Attack of a Beast's shape names the shape's attack.
	send("/fight react form-attack:bite")
	if p := a.records.pack; p == nil || p.Intent.EntryID != "form-attack:bite" || p.TargetID != m.target {
		t.Fatalf("form reaction: %+v", p)
	}
}
