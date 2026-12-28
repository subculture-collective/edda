package tui

import (
	"context"
	"reflect"
	"strings"

	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type packMock struct {
	tacticalMock
	advancementClass string
}

func (m *packMock) PreviewPack(_ context.Context, _, id uuid.UUID) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "revision", Intent: game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String() + ":unpack"}}, nil
}
func (m *packMock) PreviewItemUse(_ context.Context, _, id uuid.UUID) (*game.ActionPreview, error) {
	if id == sharpness {
		return &game.ActionPreview{Available: true, ExpectedRevision: "oil", Intent: game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String()},
			SourceIDs: []string{srd521.OilOfSharpnessSource}, Targets: []game.ActionTarget{{ID: blade, Label: "Longsword"}}, Options: []string{"Coat a weapon."}}, nil
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "ring", Intent: game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String()}}, nil
}

// PreviewFight previews an item's use in the way that its entry names.
func (m *packMock) PreviewFight(_ context.Context, _ uuid.UUID, intent game.ActionIntent) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "way", Intent: intent}, nil
}

func (m *packMock) PreviewAttune(_ context.Context, _, id uuid.UUID, end bool) (*game.ActionPreview, error) {
	kind := srd521.ItemAttune
	if end {
		kind = srd521.ItemUnattune
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "attune", Intent: game.ActionIntent{Kind: kind, EntryID: id.String()}}, nil
}

var drinker, ally = uuid.New(), uuid.New()

// sharpness is an Oil of Sharpness, and blade the weapon it can coat.
var sharpness, blade = uuid.New(), uuid.New()

func (m *packMock) PreviewPotion(_ context.Context, _, id uuid.UUID) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "potion", Intent: game.ActionIntent{ActorID: drinker, Kind: srd521.ConsumableUse, EntryID: id.String()},
		Targets: []game.ActionTarget{{ID: drinker, Label: "Mira (self)"}, {ID: ally, Label: "Bran"}}}, nil
}

func TestTUIMagicItems(t *testing.T) {
	m := &packMock{}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	id := uuid.New().String()
	for _, c := range []struct {
		send, confirm, kind string
		target              uuid.UUID
	}{
		{"/attune " + id, "/confirm-attune", srd521.ItemAttune, uuid.Nil},
		{"/unattune " + id, "/confirm-attune", srd521.ItemUnattune, uuid.Nil},
		{"/drink " + id, "/confirm-drink", srd521.ConsumableUse, drinker},
		{"/drink " + id + " " + ally.String(), "/confirm-drink", srd521.ConsumableUse, ally},
		{"/item " + id, "/confirm-item", srd521.ItemUse, uuid.Nil},
		{"/item " + id + " laden", "/confirm-item", srd521.ItemUse, uuid.Nil},
		{"/item " + id + " fast-hands", "/confirm-item", srd521.ItemUse, uuid.Nil},
		{"/item " + sharpness.String() + " " + blade.String(), "/confirm-item", srd521.ItemUse, blade},
	} {
		m.requests = nil
		for _, input := range []string{c.send, c.confirm} {
			model, cmd := a.Update(narrative.SubmitMsg{Input: input})
			a = model.(App)
			if cmd != nil {
				model, _ = a.Update(cmd())
				a = model.(App)
			}
		}
		entry := strings.Fields(c.send)[1]
		if words := strings.Fields(c.send); len(words) == 3 && c.target == uuid.Nil {
			entry += ":" + words[2]
		}
		if len(m.requests) != 1 || m.requests[0].Intent.Kind != c.kind || m.requests[0].Intent.EntryID != entry || m.requests[0].TargetID != c.target || a.records.pack != nil {
			t.Fatalf("%s: %+v", c.send, m.requests)
		}
	}
	// An Oil of Sharpness lists the weapons it can coat before it asks.
	model, cmd := a.Update(narrative.SubmitMsg{Input: "/item " + sharpness.String()})
	a = model.(App)
	model, _ = a.Update(cmd())
	if a = model.(App); a.records.pack != nil || !strings.Contains(a.View(), "Known weapon targets: Longsword ("+blade.String()+")") {
		t.Fatalf("no weapon chosen: %+v", a.records.pack)
	}
}

func TestTUIUnpack(t *testing.T)        { testItemConfirmation(t, "unpack", ":unpack") }
func TestTUIRingOfJumping(t *testing.T) { testItemConfirmation(t, "item", "") }

func testItemConfirmation(t *testing.T, command, suffix string) {
	t.Helper()
	m := &packMock{}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}

	id := uuid.New().String()
	send("/" + command + " " + id)
	send("/cancel-" + command)
	send("/confirm-" + command)
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/" + command + " " + id)
	send("/confirm-" + command)
	m.fail = false
	send("/confirm-" + command)
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != id+suffix || a.records.pack != nil {
		t.Fatal(command+" retry", m.requests)
	}
}

func (m *packMock) PreviewTool(_ context.Context, _, id uuid.UUID, n int) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: n == 2, ExpectedRevision: "tool", Intent: game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String() + ":utilize-2"}}, nil
}
func TestTUIUtilize(t *testing.T) {
	m := &packMock{}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}

	id := uuid.New().String()
	send("/utilize " + id + " 2")
	send("/cancel-utilize")
	send("/confirm-utilize")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/utilize " + id + " 2")
	send("/confirm-utilize")
	m.fail = false
	send("/confirm-utilize")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != id+":utilize-2" || a.records.pack != nil {
		t.Fatal("unpack retry", m.requests)
	}
}

func (m *packMock) PreviewAdvancement(_ context.Context, _ uuid.UUID, choice string) (*game.ActionPreview, error) {
	if m.advancementClass == "several" {
		if choice == "sorcerer:" {
			return &game.ActionPreview{Reason: "Sorcerer level 1: choose fixed or rolled Hit Points.\nCantrips (cantrip; choose 4): fire-bolt, light, mending, message.", Intent: game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: choice}}, nil
		}
		return &game.ActionPreview{Available: true, ExpectedRevision: "several-advancement", Options: []string{"Sorcerer level 1. Character level 4 to 5."}, Intent: game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: choice}}, nil
	}
	if m.advancementClass == "bard" {
		return &game.ActionPreview{Available: true, ExpectedRevision: "bard-advancement", Options: []string{"Bard 5 to 6. Magical Discoveries."}, Intent: game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: choice}}, nil
	}
	if m.advancementClass == "sorcerer" {
		return &game.ActionPreview{Available: true, ExpectedRevision: "sorcerer-advancement", Options: []string{"Sorcerer 9 to 10. Metamagic."}, Intent: game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: choice}}, nil
	}
	if m.advancementClass == "sorcerer-18" {
		return &game.ActionPreview{Available: true, ExpectedRevision: "sorcerer-18-advancement", Options: []string{"Sorcerer 17 to 18. New prepared spell — misty step. Dragon Companion."}, Intent: game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: choice}}, nil
	}
	if m.advancementClass == "wizard" {
		return &game.ActionPreview{Available: true, ExpectedRevision: "wizard-advancement", Options: []string{"Wizard 1 to 2. Scholar."}, Intent: game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: choice}}, nil
	}
	if m.advancementClass == "cleric" {
		return &game.ActionPreview{Available: true, ExpectedRevision: "cleric-advancement", Options: []string{"Cleric 6 to 7. Blessed Strikes."}, Intent: game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: choice}}, nil
	}
	if m.advancementClass == "fighter" {
		return &game.ActionPreview{Available: true, ExpectedRevision: "fighter-advancement", Options: []string{"Fighter 6 to 7", "Replace defense with archery. Additional Fighting Style: two-weapon-fighting."}, Intent: game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: choice}}, nil
	}
	if m.advancementClass == "barbarian" {
		return &game.ActionPreview{Available: true, ExpectedRevision: "barbarian-advancement", Options: []string{"Barbarian 19 to 20", "Primal Champion raises Strength and Constitution by 4, to a maximum of 25.", map[string]string{"fixed": "Fixed HP: 7 + Constitution", "roll": "Roll d12 HP"}[choice]}, Intent: game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: choice}}, nil
	}
	if m.advancementClass == "rogue" {
		return &game.ActionPreview{Available: true, ExpectedRevision: "rogue-advancement", Options: []string{"Raise Rogue from class level 4 to 5", "Roll d8 HP"}, Intent: game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: choice}}, nil
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "monk-advancement", Options: []string{"Raise Monk from class level 8 to 9", map[string]string{"fixed": "Fixed HP: 5 + Constitution", "roll": "Roll d8 HP"}[choice]}, Intent: game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: choice}}, nil
}
func TestTUIFighterStyles(t *testing.T) {
	testTUIAdvancement(t, "fixed+keep+champion", "fighter-advancement", "fighter")
	testTUIAdvancement(t, "roll+keep+light_crossbow", "fighter-advancement", "fighter")
	for _, hp := range []string{"fixed", "roll"} {
		testTUIAdvancement(t, hp+"+archery+two-weapon-fighting", "fighter-advancement", "fighter")
	}
}
func TestTUIBardAdvancement(t *testing.T) {
	testTUIAdvancement(t, "roll+learn-bard-spell/lesser-restoration+learn-discovery/fire-bolt+learn-discovery/entangle+swap-bard-cantrip/mending/true-strike", "bard-advancement", "bard")
}

func TestTUISorcererAdvancement(t *testing.T) {
	testTUIAdvancement(t, "fixed+subclass/draconic-sorcery+learn-sorcerer-spell/blur+learn-sorcerer-spell/fog-cloud", "sorcerer-advancement", "sorcerer")
	testTUIAdvancement(t, "roll+learn-sorcerer-cantrip/true-strike+learn-sorcerer-spell/shield+learn-metamagic/careful-spell/extended-spell+swap-sorcerer-cantrip/fire-bolt/ray-of-frost", "sorcerer-advancement", "sorcerer")
	testTUIAdvancement(t, "fixed+learn-sorcerer-spell/misty-step", "sorcerer-18-advancement", "sorcerer-18")
}

func TestTUIClericAdvancement(t *testing.T) {
	testTUIAdvancement(t, "roll+blessed-strikes/potent-spellcasting+learn-spell/freedom-of-movement+swap-cantrip/guidance/resistance", "cleric-advancement", "cleric")
}

func TestTUIMonkAdvancement(t *testing.T) {
	for _, choice := range []string{"fixed", "roll"} {
		t.Run(choice, func(t *testing.T) { testTUIAdvancement(t, choice, "monk-advancement", "monk") })
	}
}
func TestTUIRogueAdvancement(t *testing.T) {
	testTUIAdvancement(t, "roll", "rogue-advancement", "rogue")
}
func TestTUIBarbarianPrimalChampionAdvancement(t *testing.T) {
	for _, choice := range []string{"fixed", "roll"} {
		t.Run(choice, func(t *testing.T) { testTUIAdvancement(t, choice, "barbarian-advancement", "barbarian") })
	}
}

func TestTUIWizardAdvancement(t *testing.T) {
	testTUIAdvancement(t, "roll+learn-wizard-spell/shield+learn-wizard-spell/alarm+prepare-wizard-spell/shield+scholar/arcana", "wizard-advancement", "wizard")
}

// A class's name before the choices takes the level in that class; alone it lists
// what the class asks for.
func TestTUIAdvancementInAnotherClass(t *testing.T) {
	m := &packMock{advancementClass: "several"}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/advance sorcerer")
	if view := a.View(); !strings.Contains(view, "Cantrips (cantrip; choose 4): fire-bolt") {
		t.Fatalf("the class's choices aren't shown: %s", view)
	}
	send("/confirm-advance")
	if len(m.requests) != 0 {
		t.Fatalf("a list was confirmed: %+v", m.requests)
	}
	send("/advance sorcerer fixed cantrip/fire-bolt/light/mending/message prepared/shield/sleep")
	send("/confirm-advance")
	if len(m.requests) != 1 || m.requests[0].Intent.EntryID != "sorcerer:fixed+cantrip/fire-bolt/light/mending/message+prepared/shield/sleep" {
		t.Fatalf("requests %+v", m.requests)
	}
}

func testTUIAdvancement(t *testing.T, choice, revision, class string) {
	t.Helper()
	m := &packMock{advancementClass: class}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}

	send("/advance " + strings.ReplaceAll(choice, "+", " "))
	send("/cancel-advance")
	send("/confirm-advance")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/advance " + strings.ReplaceAll(choice, "+", " "))
	send("/confirm-advance")
	m.fail = false
	send("/confirm-advance")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != choice || m.requests[0].ExpectedRevision != revision || m.requests[0].Intent.Kind != srd521.AdvanceLevel || a.records.pack != nil {
		t.Fatal("advancement retry", m.requests)
	}
}

var terminalAttackTarget = uuid.New()

func (m *packMock) PreviewWeaponAttack(_ context.Context, _ uuid.UUID, item uuid.UUID, mode string) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "light", Targets: []game.ActionTarget{{ID: terminalAttackTarget, Label: "Known wolf"}}, Intent: game.ActionIntent{Kind: srd521.MartialAttack, EntryID: item.String() + "+" + mode}}, nil
}
func TestTUIWeaponLightAttack(t *testing.T) {
	m := &packMock{}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}

	id := uuid.New().String()
	target := terminalAttackTarget
	send("/weapon-attack " + id + " light")
	send("/confirm-weapon-attack")
	send("/weapon-attack " + id + " " + uuid.NewString() + " light")
	send("/confirm-weapon-attack")
	send("/weapon-attack " + id + " " + target.String() + " light")
	send("/cancel-weapon-attack")
	send("/confirm-weapon-attack")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/weapon-attack " + id + " " + target.String() + " light")
	send("/confirm-weapon-attack")
	m.fail = false
	send("/confirm-weapon-attack")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != id+"+light" || m.requests[0].TargetID != target || a.records.pack != nil {
		t.Fatal("attack retry", m.requests)
	}
}

func (m *packMock) PreviewWriting(_ context.Context, _, id uuid.UUID, pages int) (*game.ActionPreview, error) {
	if pages != 10 {
		return &game.ActionPreview{}, nil
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "writing", Intent: game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String() + ":write-10"}}, nil
}
func TestTUIWriting(t *testing.T) {
	m := &packMock{}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}

	id := uuid.New().String()
	send("/write-pages " + id + " 10")
	send("/cancel-write-pages")
	send("/confirm-write-pages")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/write-pages " + id + " 10")
	send("/confirm-write-pages")
	m.fail = false
	send("/confirm-write-pages")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != id+":write-10" || a.records.pack != nil {
		t.Fatal("unpack retry", m.requests)
	}
}

func (m *packMock) PreviewConsult(_ context.Context, _, id uuid.UUID) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "book", Intent: game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String() + ":consult"}}, nil
}
func TestTUIConsult(t *testing.T) {
	m := &packMock{}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}

	id := uuid.New().String()
	send("/consult " + id)
	send("/cancel-consult")
	send("/confirm-consult")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/consult " + id)
	send("/confirm-consult")
	m.fail = false
	send("/confirm-consult")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != id+":consult" || a.records.pack != nil {
		t.Fatal("consult retry", m.requests)
	}
}

func (m *packMock) PreviewArmor(_ context.Context, _, id uuid.UUID, remove bool) (*game.ActionPreview, error) {
	kind := srd521.EquipmentEquip
	if remove {
		kind = srd521.EquipmentRemove
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "leather", Intent: game.ActionIntent{Kind: kind, EntryID: id.String()}}, nil
}
func TestTUIArmor(t *testing.T) {
	m := &packMock{}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}

	id := uuid.New().String()
	send("/don " + id)
	send("/cancel-equipment")
	send("/confirm-equipment")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/don " + id)
	send("/confirm-equipment")
	m.fail = false
	send("/confirm-equipment")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != id || a.records.pack != nil {
		t.Fatal("armor retry", m.requests)
	}
	for command, kind := range map[string]string{"/don": srd521.EquipmentEquip, "/hold": srd521.EquipmentEquip, "/doff": srd521.EquipmentRemove, "/stow": srd521.EquipmentRemove} {
		send(command + " " + id)
		if p := a.records.pack; p == nil || p.Intent.Kind != kind || p.Intent.EntryID != id {
			t.Fatalf("%s: %+v", command, p)
		}
		send("/cancel-equipment")
	}
}

func TestTUIDaggerExplicitThrow(t *testing.T) {
	m := &packMock{}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}

	id := uuid.New().String()
	target := terminalAttackTarget
	send("/weapon-attack " + id + " throw+finesse-dexterity")
	send("/confirm-weapon-attack")
	send("/weapon-attack " + id + " " + uuid.NewString() + " throw+finesse-dexterity")
	send("/confirm-weapon-attack")
	send("/weapon-attack " + id + " " + target.String() + " throw+finesse-dexterity")
	send("/cancel-weapon-attack")
	send("/confirm-weapon-attack")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/weapon-attack " + id + " " + target.String() + " throw+finesse-dexterity")
	send("/confirm-weapon-attack")
	m.fail = false
	send("/confirm-weapon-attack")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != id+"+throw+finesse-dexterity" || m.requests[0].TargetID != target || a.records.pack != nil {
		t.Fatal("attack retry", m.requests)
	}
}

type championInitiativeMock struct {
	packMock
	target uuid.UUID
}

func (m *championInitiativeMock) PreviewChampionInitiative(context.Context, uuid.UUID) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "champion", Intent: game.ActionIntent{Kind: "combat-start"}, Options: []string{"Remarkable Athlete grants Advantage"}, Targets: []game.ActionTarget{{ID: m.target, Label: "Known rival"}, {ID: uuid.New(), Label: "Ineligible rival", UnavailableReason: "No line of sight"}}}, nil
}

func TestTUIChampionInitiative(t *testing.T) {
	m := &championInitiativeMock{target: uuid.New()}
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
	send("/champion-initiative")
	view := a.narrativeView().View()
	if !strings.Contains(view, "Known rival") || strings.Contains(view, "Ineligible rival") {
		t.Fatal(view)
	}
	send("/champion-initiative " + m.target.String())
	if !strings.Contains(a.narrativeView().View(), "Remarkable Athlete grants Advantage") {
		t.Fatal("preview missing")
	}
	send("/cancel-champion-initiative")
	if len(m.requests) != 0 || a.records.pack != nil {
		t.Fatal("cancel committed")
	}
	send("/champion-initiative " + m.target.String())
	send("/confirm-champion-initiative")
	m.fail = false
	send("/confirm-champion-initiative")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].TargetID != m.target || a.records.pack != nil {
		t.Fatal("sealed retry lost")
	}
}

type championUnarmedMock struct {
	packMock
	target uuid.UUID
}

func (m *championUnarmedMock) PreviewUnarmed(_ context.Context, _ uuid.UUID, entry string) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "champion", Intent: game.ActionIntent{Kind: "combat-unarmed-strike", EntryID: entry}, Options: []string{"Superior Critical"}, Targets: []game.ActionTarget{{ID: m.target, Label: "Known rival"}, {ID: uuid.New(), Label: "Ineligible rival", UnavailableReason: "No line of sight"}}}, nil
}
func TestTUIChampionUnarmed(t *testing.T) {
	m := &championUnarmedMock{target: uuid.New()}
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
	send("/unarmed")
	view := a.narrativeView().View()
	if !strings.Contains(view, "Known rival") || strings.Contains(view, "Ineligible rival") {
		t.Fatal(view)
	}
	send("/unarmed " + m.target.String())
	if !strings.Contains(a.narrativeView().View(), "Superior Critical") {
		t.Fatal("preview missing")
	}
	send("/cancel-unarmed")
	if len(m.requests) != 0 || a.records.pack != nil {
		t.Fatal("cancel committed")
	}
	send("/unarmed " + m.target.String() + " knock-out")
	if a.records.pack == nil || a.records.pack.Intent.EntryID != "damage+knock-out" || a.records.pack.TargetID != m.target {
		t.Fatalf("knock-out choice lost: %+v", a.records.pack)
	}
	send("/cancel-unarmed")
	// Every other option of the strike goes through as it is typed.
	for _, entry := range []string{"martial-arts+dex+flurry+stun", "grapple+dex", "damage-reckless+brutal-forceful-blow+follow-10"} {
		send("/unarmed " + m.target.String() + " " + entry)
		if a.records.pack == nil || a.records.pack.Intent.EntryID != entry || a.records.pack.TargetID != m.target {
			t.Fatalf("%s: %+v", entry, a.records.pack)
		}
		send("/cancel-unarmed")
	}
	send("/unarmed " + m.target.String() + " headbutt")
	if a.records.pack != nil || !strings.Contains(a.narrativeView().View(), "martial-arts+dex+bonus") {
		t.Fatal("an unknown option was previewed, or the usage is missing")
	}
	send("/unarmed " + m.target.String())
	send("/confirm-unarmed")
	m.fail = false
	send("/confirm-unarmed")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].TargetID != m.target || a.records.pack != nil {
		t.Fatal("sealed retry lost")
	}
}

type championRallyMock struct{ packMock }

type championCriticalMoveMock struct{ packMock }

func (m *championCriticalMoveMock) PreviewChampionCriticalMove(_ context.Context, _ uuid.UUID, entry string) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "critical-move", Intent: game.ActionIntent{Kind: combat.EncounterChampionCriticalMove, EntryID: entry}, Options: []string{"Remarkable Athlete: immediately after your Critical Hit."}}, nil
}

func TestTUIChampionCriticalMove(t *testing.T) {
	m := &championCriticalMoveMock{}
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
	send("/champion-critical-move away 10")
	send("/confirm-champion-critical-move")
	if len(m.requests) != 1 || m.requests[0].Intent.EntryID != "critical-move-away-10" {
		t.Fatalf("request: %+v", m.requests)
	}
	send("/champion-critical-move decline")
	send("/confirm-champion-critical-move")
	if len(m.requests) != 2 || m.requests[1].Intent.EntryID != "" {
		t.Fatalf("decline: %+v", m.requests)
	}
	send("/champion-critical-move sideways 10")
	if len(m.requests) != 2 {
		t.Fatalf("invalid command committed: %+v", m.requests)
	}
}

func (m *championRallyMock) PreviewChampionEndTurn(context.Context, uuid.UUID) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "rally", Intent: game.ActionIntent{Kind: "combat-end-turn"}, Options: []string{"End your turn"}}, nil
}
func (m *championRallyMock) ConfirmAction(ctx context.Context, c uuid.UUID, request engine.PreparedAction) (*engine.TurnResult, error) {
	result, err := m.packMock.ConfirmAction(ctx, c, request)
	if err == nil {
		result.Narrative = "Heroic Rally restores 7 Hit Points at the start of your turn."
	}
	return result, err
}

func TestTUIChampionRallyTurn(t *testing.T) {
	m := &championRallyMock{}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 170, Height: 55})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/champion-end-turn")
	if !strings.Contains(a.narrativeView().View(), "End your turn") {
		t.Fatal("end-turn preview missing")
	}
	send("/cancel-champion-end-turn")
	if len(m.requests) != 0 || a.records.pack != nil {
		t.Fatal("cancel wrote a turn")
	}
	send("/champion-end-turn")
	send("/confirm-champion-end-turn")
	m.fail = false
	send("/confirm-champion-end-turn")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.records.pack != nil {
		t.Fatal("lost receipt retry changed")
	}
	if !strings.Contains(a.narrativeView().View(), "Heroic Rally restores 7 Hit Points") {
		t.Fatal("missing Heroic Rally receipt")
	}
}

func TestTerminalElementalsAttackRetry(t *testing.T) {
	m := &packMock{}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}

	id := uuid.New().String()
	target := terminalAttackTarget
	send("/weapon-attack " + id + " elemental-fire")
	send("/confirm-weapon-attack")
	send("/weapon-attack " + id + " " + uuid.NewString() + " elemental-fire")
	send("/confirm-weapon-attack")
	send("/weapon-attack " + id + " " + target.String() + " elemental-fire")
	send("/cancel-weapon-attack")
	send("/confirm-weapon-attack")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/weapon-attack " + id + " " + target.String() + " elemental-fire")
	send("/confirm-weapon-attack")
	m.fail = false
	send("/confirm-weapon-attack")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != id+"+elemental-fire" || m.requests[0].TargetID != target || a.records.pack != nil {
		t.Fatal("attack retry", m.requests)
	}
}

type heroicWarriorMock struct{ packMock }

func (m *heroicWarriorMock) PreviewHeroicWarrior(_ context.Context, _ uuid.UUID, choice string) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "heroic-start", Intent: game.ActionIntent{Kind: srd521.HeroicWarrior, EntryID: choice}, Options: []string{"Heroic Warrior at the start of this turn."}}, nil
}
func TestTUIHeroicWarriorChoice(t *testing.T) {
	m := &heroicWarriorMock{}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 170, Height: 55})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/heroic-warrior decline")
	if a.records.pack == nil || a.records.pack.Intent.EntryID != srd521.HeroicWarriorDecline {
		t.Fatal("decline preview missing")
	}
	send("/cancel-heroic-warrior")
	if len(m.requests) != 0 || a.records.pack != nil {
		t.Fatal("cancel committed decline")
	}
	send("/heroic-warrior gain")
	send("/confirm-heroic-warrior")
	m.fail = false
	send("/confirm-heroic-warrior")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != srd521.HeroicWarriorGain || a.records.pack != nil {
		t.Fatal("gain retry changed")
	}
}

// /weapon-attack takes every option that the rules know for an attack.
func TestTUIWeaponOptions(t *testing.T) {
	other := uuid.NewString()
	for mode, want := range map[string]bool{
		"cunning-trip": true, "cunning-trip+cunning-poison": true, "cunning-stealth-attack": true, "divine-radiant": true, "sacred-radiant": true,
		"eldritch-smite-prone": true, "pact-necrotic+two-hands": true, "no-mastery": true, "cleave-" + other: true, "horde-" + other: true,
		"true-strike-radiant+scroll:" + other: true, "": false, "cunning-tickle": false, "light+nick": false, "throw+throw": false, "scroll:" + other: false,
	} {
		if got := validTerminalWeaponMode(mode); got != want {
			t.Errorf("%q: %v, want %v", mode, got, want)
		}
	}
}

func TestTUITacticalMasterWeapons(t *testing.T) {
	m := &packMock{}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 140, Height: 60})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	item := uuid.NewString()
	send("/weapon-attack " + item + " tactical-sap")
	if a.records.pack != nil {
		t.Fatal("target list bound a request")
	}
	target := terminalAttackTarget
	send("/weapon-attack " + item + " " + target.String() + " tactical-sap")
	if a.records.pack == nil || !strings.HasSuffix(a.records.pack.Intent.EntryID, "+tactical-sap") {
		t.Fatalf("option: %+v", a.records.pack)
	}
	send("/cancel-weapon-attack")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/weapon-attack " + item + " " + target.String() + " tactical-sap")
	send("/confirm-weapon-attack")
	m.fail = false
	send("/confirm-weapon-attack")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.records.pack != nil {
		t.Fatal("substitution retry changed")
	}
}

func (m *packMock) PreviewLamp(_ context.Context, _, id uuid.UUID, ignite bool) (*game.ActionPreview, error) {
	mode := "extinguish"
	if ignite {
		mode = "ignite"
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "lamp", Intent: game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String() + ":lamp-" + mode}}, nil
}
func TestTUILamp(t *testing.T) {
	m := &packMock{}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	id := uuid.New().String()
	send("/lamp " + id + " ignite")
	send("/cancel-lamp")
	send("/confirm-lamp")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/lamp " + id + " ignite")
	send("/confirm-lamp")
	m.fail = false
	send("/confirm-lamp")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != id+":lamp-ignite" || a.records.pack != nil {
		t.Fatal("lamp retry", m.requests)
	}
}

type berryMock struct {
	packMock
	recipient uuid.UUID
}

func (m *berryMock) PreviewGoodberry(_ context.Context, _, id uuid.UUID, give bool) (*game.ActionPreview, error) {
	entry := id.String() + ":eat"
	var targets []game.ActionTarget
	if give {
		entry = id.String() + ":give"
		targets = []game.ActionTarget{{ID: m.recipient, Label: "Known recipient"}}
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "berry-live", Intent: game.ActionIntent{Kind: srd521.ItemUse, EntryID: entry}, Targets: targets, Options: []string{"Actual Goodberry"}}, nil
}
func TestTUIGoodberry(t *testing.T) {
	m := &berryMock{recipient: uuid.New()}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		var cmd tea.Cmd
		model, cmd = a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	id := uuid.New().String()
	send("/berry-give " + id)
	send("/confirm-berry")
	if len(m.requests) != 0 {
		t.Fatal("give listed target but confirmed")
	}
	send("/berry-give " + id + " " + m.recipient.String())
	send("/cancel-berry")
	send("/confirm-berry")
	if len(m.requests) != 0 {
		t.Fatal("cancel gave item")
	}
	send("/berry-give " + id + " " + m.recipient.String())
	send("/confirm-berry")
	m.fail = false
	send("/confirm-berry")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].TargetID != m.recipient || m.requests[0].Intent.EntryID != id+":give" {
		t.Fatal("give retry", m.requests)
	}
	send("/berry-eat " + id)
	send("/confirm-berry")
	if len(m.requests) != 3 || m.requests[2].Intent.EntryID != id+":eat" || m.requests[2].TargetID != uuid.Nil {
		t.Fatal("eat target or action", m.requests)
	}
}

var oilDouseTestTarget = uuid.New()

func (m *packMock) PreviewOilDouse(_ context.Context, _ uuid.UUID, id uuid.UUID) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, Intent: game.ActionIntent{Kind: srd521.OilDouse, EntryID: id.String()}, ExpectedRevision: "oil", Options: []string{"One attack, DC12 Dex save."}, Targets: []game.ActionTarget{{ID: oilDouseTestTarget, Label: "Agreed Glass Bottle (object)"}}}, nil
}
func TestTUIOilDouseTargetRetry(t *testing.T) {
	m := &packMock{}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	id := uuid.NewString()
	send("/oil-douse " + id)
	if a.records.pack != nil {
		t.Fatal("listing committed")
	}
	send("/oil-douse " + id + " " + oilDouseTestTarget.String())
	send("/cancel-oil-douse")
	if len(m.requests) != 0 {
		t.Fatal(m.requests)
	}
	send("/oil-douse " + id + " " + oilDouseTestTarget.String())
	m.fail = true
	send("/confirm-oil-douse")
	m.fail = false
	send("/confirm-oil-douse")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != id || m.requests[0].TargetID != oilDouseTestTarget {
		t.Fatal(m.requests)
	}
}

func (m *packMock) PreviewHeldSummons(_ context.Context, _, gem uuid.UUID) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "marked-gem", Intent: game.ActionIntent{Kind: srd521.ItemUse, EntryID: gem.String() + game.InstantSummonsCrushSuffix}, Options: []string{"Carrier findings are private."}}, nil
}
func TestTUICrushSummonsCancelAndRetry(t *testing.T) {
	m := &packMock{}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 300, Height: 70})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	gem := uuid.New()
	send("/crush-summons " + gem.String())
	send("/cancel-crush-summons")
	send("/confirm-crush-summons")
	if len(m.requests) != 0 {
		t.Fatal("cancel spent gem")
	}
	send("/crush-summons " + gem.String())
	send("/confirm-crush-summons")
	m.fail = false
	send("/confirm-crush-summons")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != gem.String()+game.InstantSummonsCrushSuffix {
		t.Fatalf("changed replay: %+v", m.requests)
	}
}

func (m *packMock) PreviewOilSquare(_ context.Context, _, id uuid.UUID, ignite bool) (*game.ActionPreview, error) {
	suffix := srd521.OilSquarePour
	if ignite {
		suffix = srd521.OilSquareIgnite
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "square", Intent: game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String() + suffix}, Options: []string{"Actual ruled square"}}, nil
}
func TestTUIOilSquare(t *testing.T) {
	m := &packMock{}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		var cmd tea.Cmd
		model, cmd = a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	id := uuid.NewString()
	send("/oil-space " + id + " pour")
	send("/cancel-oil-space")
	send("/confirm-oil-space")
	if len(m.requests) != 0 {
		t.Fatal("cancel")
	}
	send("/oil-space " + id + " ignite")
	send("/confirm-oil-space")
	m.fail = false
	send("/confirm-oil-space")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != id+srd521.OilSquareIgnite {
		t.Fatal(m.requests)
	}
}

func TestTUITrueStrikeWeapon(t *testing.T) {
	m := &packMock{}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 140, Height: 60})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	item := uuid.NewString()
	send("/weapon-attack " + item + " true-strike-radiant")
	if a.records.pack != nil {
		t.Fatal("target list bound a request")
	}
	target := terminalAttackTarget
	send("/weapon-attack " + item + " " + target.String() + " true-strike-radiant")
	if a.records.pack == nil || !strings.HasSuffix(a.records.pack.Intent.EntryID, "+true-strike-radiant") {
		t.Fatalf("option: %+v", a.records.pack)
	}
	send("/cancel-weapon-attack")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/weapon-attack " + item + " " + target.String() + " true-strike-radiant")
	send("/confirm-weapon-attack")
	m.fail = false
	send("/confirm-weapon-attack")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.records.pack != nil {
		t.Fatal("True Strike retry changed")
	}
	// A scroll goes with True Strike only.
	scroll := "scroll:" + uuid.NewString()
	send("/weapon-attack " + item + " " + target.String() + " true-strike-normal+" + scroll)
	if a.records.pack == nil || !strings.HasSuffix(a.records.pack.Intent.EntryID, "+true-strike-normal+"+scroll) {
		t.Fatalf("scroll: %+v", a.records.pack)
	}
	send("/cancel-weapon-attack")
	for _, mode := range []string{scroll, "light+" + scroll, "true-strike-normal+scroll:", "true-strike-normal+" + scroll + "+" + scroll} {
		if send("/weapon-attack " + item + " " + target.String() + " " + mode); a.records.pack != nil {
			t.Fatalf("%s bound a request", mode)
		}
	}
}

func (m *packMock) PreviewTinderboxFire(_ context.Context, _, id uuid.UUID) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "fire", Intent: game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String() + game.TinderboxFireSuffix}, Options: []string{"One uninterrupted minute"}}, nil
}
func TestTUITinderboxFire(t *testing.T) {
	m := &packMock{}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	id := uuid.NewString()
	send("/tinderbox-fire " + id)
	send("/cancel-tinderbox-fire")
	send("/confirm-tinderbox-fire")
	if len(m.requests) != 0 {
		t.Fatal("cancel")
	}
	send("/tinderbox-fire " + id)
	send("/confirm-tinderbox-fire")
	m.fail = false
	send("/confirm-tinderbox-fire")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != id+game.TinderboxFireSuffix {
		t.Fatal(m.requests)
	}
}

func (m *packMock) PreviewAmmoAction(_ context.Context, _ uuid.UUID, entry string, recover bool) (*game.ActionPreview, error) {
	kind := srd521.AmmoStoreAction
	if recover {
		kind = srd521.AmmoRecoverAction
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "ammo", Intent: game.ActionIntent{Kind: kind, EntryID: entry}}, nil
}
func TestTUIAmmoRecoveryAndStore(t *testing.T) {
	m := &packMock{}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	id, store := uuid.NewString(), uuid.NewString()
	send("/ammo-store " + id + " " + store)
	send("/cancel-ammo")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/ammo-store " + id + " " + store)
	send("/confirm-ammo")
	m.fail = false
	send("/confirm-ammo")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.Kind != srd521.AmmoStoreAction || m.requests[0].Intent.EntryID != id+":"+store {
		t.Fatal(m.requests)
	}
	send("/recover-ammo")
	send("/confirm-ammo")
	if len(m.requests) != 3 || m.requests[2].Intent.Kind != srd521.AmmoRecoverAction || m.requests[2].Intent.EntryID != "" {
		t.Fatal(m.requests)
	}
}

type healersKitPackMock struct {
	packMock
	ally uuid.UUID
}

func (m *healersKitPackMock) PreviewHealersKitAid(_ context.Context, _ uuid.UUID, kit uuid.UUID) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "healers-kit-revision", Intent: game.ActionIntent{Kind: srd521.AllyAid, EntryID: kit.String() + game.HealersKitSuffix}, Targets: []game.ActionTarget{{ID: m.ally, Label: "Rowan (trusted ally)"}}, Options: []string{"Utilize one kit use and become Stable without a roll."}}, nil
}
func TestTUIHealersKitAidSharesTargetedReceipt(t *testing.T) {
	m := &healersKitPackMock{ally: uuid.New()}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(s string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: s})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	kit := uuid.NewString()
	send("/healers-kit " + kit)
	send("/healers-kit " + kit + " " + uuid.NewString())
	if len(m.requests) != 0 || a.records.pack != nil {
		t.Fatal("unselected or unknown helper queued")
	}
	send("/healers-kit " + kit + " " + m.ally.String())
	send("/cancel-healers-kit")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/healers-kit " + kit + " " + m.ally.String())
	m.fail = true
	send("/confirm-healers-kit")
	m.fail = false
	send("/confirm-healers-kit")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].ExpectedRevision != "healers-kit-revision" || m.requests[0].Intent.EntryID != kit+game.HealersKitSuffix || m.requests[0].TargetID != m.ally {
		t.Fatal(m.requests)
	}
}

// The attack names the other stacks it can shoot, by the option that chooses each.
func TestOtherShots(t *testing.T) {
	arrow := uuid.NewString()
	p := &game.ActionPreview{Choices: []srd521.CreationChoice{{EntryID: "bow", Label: "Arrow"}, {EntryID: "bow+shot-" + arrow, Label: "Arrow, +1"}}}
	if got, want := otherShots(p), " Other ammunition: shot-"+arrow+" (Arrow, +1)."; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if got := otherShots(&game.ActionPreview{}); got != "" {
		t.Error(got)
	}
	if !validTerminalWeaponMode("shot-" + arrow) {
		t.Error("the option is refused")
	}
}
