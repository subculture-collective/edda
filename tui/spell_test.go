package tui

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type spellMock struct {
	tacticalMock
	targets []game.ActionTarget
	max     int
	entry   string
	slot    int
	item    uuid.UUID // the scroll a caster's preview names
	careful *game.CarefulRecipients
	evoker  *game.EvokerChoices
}

func (m *spellMock) PreviewSpellCohort(_ context.Context, _ uuid.UUID, entry string, slot int) (*game.ActionPreview, error) {
	m.entry, m.slot = entry, slot
	canonical := strings.ReplaceAll(entry, "+free-", "+")
	if m.careful != nil && (strings.HasSuffix(canonical, "+careful-spell") || strings.HasSuffix(canonical, "+careful-spell+heightened-spell")) {
		return &game.ActionPreview{Reason: "Choose visible creatures.", Intent: game.ActionIntent{EntryID: entry}, CarefulRecipients: m.careful}, nil
	}

	if strings.HasSuffix(entry, "+heightened-spell") {
		return &game.ActionPreview{Reason: game.HeightenedHoldTargetReason, Targets: m.targets}, nil
	}
	if strings.HasPrefix(entry, "wand:") {
		return &game.ActionPreview{Available: true, ExpectedRevision: "wand", Intent: game.ActionIntent{Kind: srd521.ItemUse, EntryID: strings.Split(entry, ":")[1] + ":missiles-1"}, Targets: m.targets, MaxTargets: 3}, nil
	}
	if scroll, ok := strings.CutPrefix(entry, "scroll:"); ok {
		p := &game.ActionPreview{Intent: game.ActionIntent{Kind: srd521.ItemUse, EntryID: scroll}, Options: []string{"save DC 14, attack bonus +6, saved from its level 5 scribe."}}
		if len(m.targets) == 0 {
			p.Reason = "Edda does not play that spell's effect yet."
			return p, nil
		}
		p.Available, p.ExpectedRevision, p.Targets = true, "scroll", m.targets
		if m.item != uuid.Nil {
			p.Intent = game.ActionIntent{Kind: srd521.SpellCast, EntryID: "fireball", SlotLevel: 3, ItemID: m.item}
		}
		return p, nil
	}
	if strings.HasSuffix(entry, "+"+srd521.SculptOption) {
		return &game.ActionPreview{Reason: "Choose the creatures Sculpt Spells protects.", Intent: game.ActionIntent{EntryID: entry}, Evoker: m.evoker}, nil
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "spell", Evoker: m.evoker, Intent: game.ActionIntent{Kind: srd521.SpellCast, EntryID: entry, SlotLevel: slot}, Targets: m.targets, MaxTargets: m.max, Options: []string{"Aid."}}, nil
}

func TestTUISpellSelectCancelConfirmAndRetry(t *testing.T) {
	m := &spellMock{max: 3}
	for _, label := range []string{"Mira (self)", "Bram", "Guard", "Iona"} {
		m.targets = append(m.targets, game.ActionTarget{ID: uuid.New(), Label: label})
	}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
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
	shows := func(want string) {
		t.Helper()
		if !strings.Contains(a.narrativeView().View(), want) {
			t.Fatalf("missing %q:\n%s", want, a.narrativeView().View())
		}
	}
	send("/confirm-spell")
	send("/spell aid slot=2")
	shows("3. Guard")
	if m.entry != "aid" || m.slot != 2 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	for _, bad := range []string{"/spell", "/spell aid 1 2 3 4", "/spell aid 1 1", "/spell aid 0", "/spell aid 9", "/spell aid slot=10", "/spell aid mira"} {
		send(bad)
		if a.spellRequest != nil {
			t.Fatalf("%q prepared a cast", bad)
		}
	}
	send("/spell aid slot=2 1 3")
	shows("Targets: Mira (self), Guard.")
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/spell aid slot=2 1 2")
	send("/confirm-spell")
	if a.spellRequest == nil || len(m.requests) != 1 {
		t.Fatal("uncertain request lost")
	}
	want := []uuid.UUID{m.targets[0].ID, m.targets[1].ID}
	if !reflect.DeepEqual(m.requests[0].TargetIDs, want) || m.requests[0].TargetID != uuid.Nil {
		t.Fatalf("targets: %+v", m.requests[0])
	}
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatal("retry identity changed")
	}
	m.max = 1
	send("/spell enlarge-reduce:reduce slot=2 1")
	if a.spellRequest == nil || a.spellRequest.Intent.EntryID != "enlarge-reduce:reduce" ||
		a.spellRequest.Intent.SlotLevel != 2 || a.spellRequest.TargetID != m.targets[0].ID {
		t.Fatalf("Reduce request: %+v", a.spellRequest)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 2 {
		t.Fatal("Reduce cancellation committed")
	}
	m.max = 3
	wand := "/spell wand:" + uuid.NewString() + ":1"
	send(wand + " 1 2")
	if a.spellRequest != nil {
		t.Fatal("incomplete distribution")
	}
	send(wand + " 1 2 1")
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 2 {
		t.Fatal("wand cancellation")
	}
	send(wand + " 1 2 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 4 || !reflect.DeepEqual(m.requests[2], m.requests[3]) || !reflect.DeepEqual(m.requests[2].TargetIDs, append(want, want[0])) {
		t.Fatal("wand retry")
	}
	m.requests = m.requests[:2]
	// Find Familiar reform keeps the exact ritual form, no slot, and one target.
	m.max = 0
	send("/spell find-familiar:ritual-owl 1")
	if m.entry != "find-familiar:ritual-owl" || m.slot != 0 || a.spellRequest == nil {
		t.Fatal("missing slotless Owl reform preview")
	}
	send("/cancel-spell")
	if len(m.requests) != 2 {
		t.Fatal("familiar cancel committed")
	}
	send("/spell find-familiar:ritual-owl 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 4 || !reflect.DeepEqual(m.requests[2], m.requests[3]) || m.requests[2].TargetID != m.targets[0].ID {
		t.Fatal("familiar reform retry changed")
	}
	// A single-target spell sends one target.
	m.max = 0
	send("/spell guidance:athletics 2")
	send("/confirm-spell")
	if last := m.requests[len(m.requests)-1]; last.TargetID != m.targets[1].ID || last.TargetIDs != nil {
		t.Fatalf("single target: %+v", last)
	}
}

// #2118: /spell scroll:<item> reads a scroll at one creature, and says what an
// unreadable one holds.
func TestTUIScribedScrollCancelConfirmAndRetry(t *testing.T) {
	foe, scroll := uuid.New(), uuid.NewString()
	m := &spellMock{targets: []game.ActionTarget{{ID: foe, Label: "Ghoul"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	a = model.(App)
	send := func(input, want string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
		if view := a.narrativeView().View(); !strings.Contains(view, want) {
			t.Fatalf("%s: missing %q:\n%s", input, want, view)
		}
	}
	send("/spell scroll:"+scroll, "1. Ghoul")
	if m.entry != "scroll:"+scroll || m.slot != 0 || a.spellRequest != nil {
		t.Fatalf("listing: %s %d", m.entry, m.slot)
	}
	send("/spell scroll:"+scroll+" 1", "saved from its level 5 scribe")
	send("/cancel-spell", "")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel read the scroll")
	}
	send("/spell scroll:"+scroll+" 1", "")
	m.fail = true
	send("/confirm-spell", "")
	m.fail = false
	send("/confirm-spell", "")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent != (game.ActionIntent{Kind: srd521.ItemUse, EntryID: scroll}) || got.TargetID != foe || got.TargetIDs != nil {
		t.Fatalf("request: %+v", got)
	}
	m.targets = nil
	send("/spell scroll:"+scroll+" 1", "Edda does not play that spell's effect yet.")
	if a.spellRequest != nil || strings.Count(a.narrativeView().View(), "saved from its level 5 scribe") < 2 {
		t.Fatalf("an unavailable scroll hides its values:\n%s", a.narrativeView().View())
	}
}

// A caster's scroll shows its values with the target list and confirms the spell
// with the item it is cast from.
func TestTUICasterScroll(t *testing.T) {
	foe, scroll := uuid.New(), uuid.New()
	m := &spellMock{targets: []game.ActionTarget{{ID: foe, Label: "Ghoul"}}, item: scroll}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/spell scroll:" + scroll.String())
	if view := a.narrativeView().View(); !strings.Contains(view, "saved from its level 5 scribe") || !strings.Contains(view, "1. Ghoul") {
		t.Fatalf("listing:\n%s", view)
	}
	send("/spell scroll:" + scroll.String() + " 1")
	send("/confirm-spell")
	if len(m.requests) != 1 || m.requests[0].Intent != (game.ActionIntent{Kind: srd521.SpellCast, EntryID: "fireball", SlotLevel: 3, ItemID: scroll}) || m.requests[0].TargetID != foe {
		t.Fatalf("request: %+v", m.requests)
	}
}

func TestTUIIrresistibleDanceCancelAndRetry(t *testing.T) {
	foe := uuid.New()
	m := &spellMock{targets: []game.ActionTarget{{ID: foe, Label: "Known foe"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/spell irresistible-dance slot=6 2")
	if a.spellRequest != nil {
		t.Fatal("unknown target admitted")
	}
	send("/spell irresistible-dance slot=6 1")
	if a.spellRequest == nil || m.entry != "irresistible-dance" || m.slot != 6 {
		t.Fatal("preview missing")
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/spell irresistible-dance slot=6 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if a.spellRequest != nil || len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].TargetID != foe {
		t.Fatal("retry changed")
	}
}

func TestTUIGiftOfTheDepthsCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.WaterBreathingSpell + ":" + srd521.CohortDepths
	command := "/spell " + entry + " slot=3 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 3 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 3 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIMetamagicCancelAndRetry(t *testing.T) {
	for _, entry := range []string{"invisibility+subtle-spell", "blur+quickened-spell", "hold-person+twinned-spell", "detect-thoughts:read", "fog-cloud+extended-spell"} {
		t.Run(entry, func(t *testing.T) {
			self := uuid.New()
			m := &spellMock{max: 2, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
			a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
			send := func(input string) {
				t.Helper()
				model, cmd := a.Update(narrative.SubmitMsg{Input: input})
				a = model.(App)
				if cmd != nil {
					model, _ = a.Update(cmd())
					a = model.(App)
				}
			}

			cmd := "/spell " + entry + " slot=2 1"
			want := []uuid.UUID{self}
			if strings.Contains(entry, "twinned-spell") {
				second := uuid.New()
				m.targets = append(m.targets, game.ActionTarget{ID: second, Label: "Other creature"})
				want = append(want, second)
				cmd += " 2"
			}
			send(cmd)
			send("/cancel-spell")
			if len(m.requests) != 0 || a.spellRequest != nil {
				t.Fatal("cancel committed cast")
			}
			send(cmd)
			m.fail = true
			send("/confirm-spell")
			m.fail = false
			send("/confirm-spell")
			if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
				t.Fatalf("retry changed action: %+v", m.requests)
			}
			if r := m.requests[0]; r.Intent.EntryID != entry || r.Intent.SlotLevel != 2 || !reflect.DeepEqual(r.TargetIDs, want) {
				t.Fatalf("cast intent: %+v", r)
			}
		})
	}
}

func TestTUICarefulSpellUsesVisibleRosterAndRetries(t *testing.T) {
	ally, area := uuid.New(), uuid.New()
	m := &spellMock{targets: []game.ActionTarget{{ID: area, Label: "Ruled area"}}, careful: &game.CarefulRecipients{Limit: 1, Targets: []game.CarefulRecipient{{ID: ally, Label: "Visible ally"}}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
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
	const bare = "/spell burning-hands+careful-spell slot=1"
	send(bare)
	if a.spellRequest != nil || !strings.Contains(a.narrativeView().View(), "Visible ally") {
		t.Fatal("discovery failed or prepared commit")
	}
	send(bare + " protect=2 1")
	if a.spellRequest != nil {
		t.Fatal("unknown selection was prepared")
	}
	send(bare + " protect=1 1")
	if a.spellRequest == nil || a.spellRequest.TargetID != area || a.spellRequest.Intent.EntryID != "burning-hands+careful-spell="+ally.String() {
		t.Fatalf("mapped action: %+v", a.spellRequest)
	}
	send("/cancel-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send(bare + " protect=1 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry: %+v", m.requests)
	}
}

func TestTUIEvokerSculptsAndOverchannels(t *testing.T) {
	ash, bram, area := uuid.New(), uuid.New(), uuid.New()
	m := &spellMock{targets: []game.ActionTarget{{ID: area, Label: "Ruled area"}}, evoker: &game.EvokerChoices{
		Sculpt:      &game.CarefulRecipients{Limit: 4, Targets: []game.CarefulRecipient{{ID: ash, Label: "Ash"}, {ID: bram, Label: "Bram"}}},
		Overchannel: "Overchannel: every damage die on this turn shows its highest face.",
	}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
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
	send("/spell fireball slot=3")
	for _, want := range []string{"protect up to 4 of these with sculpt=1,2", "2. Bram", "Add overchannel to use it."} {
		if !strings.Contains(a.narrativeView().View(), want) {
			t.Errorf("the options lack %q: %s", want, a.narrativeView().View())
		}
	}
	send("/spell fireball slot=3 sculpt=3 1")
	if a.spellRequest != nil || !strings.Contains(a.narrativeView().View(), "Choose the creatures Sculpt Spells protects.") {
		t.Fatalf("an unlisted number: %+v", a.spellRequest)
	}
	for _, bad := range []string{"sculpt=1,1", "sculpt=", "sculpt=0", "overchannel overchannel"} {
		if send("/spell fireball slot=3 " + bad + " 1"); a.spellRequest != nil {
			t.Fatalf("%s was prepared", bad)
		}
	}
	for args, entry := range map[string]string{
		"overchannel":            "fireball+overchannel",
		"sculpt=2":               "fireball+sculpt-spells=" + bram.String(),
		"overchannel sculpt=2,1": "fireball+sculpt-spells=" + bram.String() + "," + ash.String() + "+overchannel",
	} {
		send("/spell fireball slot=3 " + args + " 1")
		if a.spellRequest == nil || a.spellRequest.TargetID != area || a.spellRequest.Intent.EntryID != entry || a.spellRequest.Intent.SlotLevel != 3 {
			t.Fatalf("%s: %+v", args, a.spellRequest)
		}
		send("/cancel-spell")
	}
	if len(m.requests) != 0 {
		t.Fatal("a preview committed")
	}
}

func TestTUIIncarnateChoosesTwoVisibilityScopedRecipients(t *testing.T) {
	ally, foe, area := uuid.New(), uuid.New(), uuid.New()
	m := &spellMock{targets: []game.ActionTarget{{ID: area, Label: "Ruled area"}}, careful: &game.CarefulRecipients{Limit: 1, Targets: []game.CarefulRecipient{{ID: ally, Label: "Visible ally"}, {ID: foe, Label: "Visible foe"}}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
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
	const bare = "/spell burning-hands+careful-spell+heightened-spell slot=1"
	send(bare)
	if a.spellRequest != nil || !strings.Contains(a.narrativeView().View(), "Visible ally") {
		t.Fatal("discovery failed or prepared commit")
	}
	send(bare + " protect=1 heighten=3 1")
	if a.spellRequest != nil {
		t.Fatal("unknown selection was prepared")
	}
	send(bare + " protect=1 heighten=2 1")
	if a.spellRequest == nil || a.spellRequest.TargetID != area || a.spellRequest.Intent.EntryID != "burning-hands+careful-spell="+ally.String()+"+heightened-spell="+foe.String() {
		t.Fatalf("mapped action: %+v", a.spellRequest)
	}
	send("/cancel-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send(bare + " protect=1 heighten=2 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry: %+v", m.requests)
	}
}

func TestTUIApotheosisMapsExplicitWaiverAndRetries(t *testing.T) {
	ally, foe, area := uuid.New(), uuid.New(), uuid.New()
	m := &spellMock{targets: []game.ActionTarget{{ID: area, Label: "Ruled area"}}, careful: &game.CarefulRecipients{Limit: 1, Targets: []game.CarefulRecipient{{ID: ally, Label: "Visible ally"}, {ID: foe, Label: "Visible foe"}}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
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
	const bare = "/spell burning-hands+careful-spell+free-heightened-spell slot=1"
	send(bare)
	if a.spellRequest != nil || !strings.Contains(a.narrativeView().View(), "Visible ally") {
		t.Fatal("discovery failed or prepared commit")
	}
	send(bare + " protect=1 heighten=3 1")
	if a.spellRequest != nil {
		t.Fatal("unknown selection was prepared")
	}
	send(bare + " protect=1 heighten=2 1")
	if a.spellRequest == nil || a.spellRequest.TargetID != area || a.spellRequest.Intent.EntryID != "burning-hands+careful-spell="+ally.String()+"+free-heightened-spell="+foe.String() {
		t.Fatalf("mapped action: %+v", a.spellRequest)
	}
	send("/cancel-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send(bare + " protect=1 heighten=2 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry: %+v", m.requests)
	}
}

func TestTUICommuneNatureRitualConfirmation(t *testing.T) {
	m := &spellMock{targets: []game.ActionTarget{{ID: uuid.New(), Label: "Mira (self)"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	const entry = "commune-with-nature:ritual-settlements,creature,water"
	send("/spell " + entry + " 1")
	if m.entry != entry || m.slot != 0 || a.spellRequest == nil {
		t.Fatal("ritual choice not prepared")
	}
	send("/cancel-spell")
	if len(m.requests) != 0 || a.spellRequest != nil {
		t.Fatal("cancel committed")
	}
	send("/spell " + entry + " 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) {
		t.Fatal("retry identity changed")
	}
}

func TestTUILegendLoreNamedSubject(t *testing.T) {
	m := &spellMock{targets: []game.ActionTarget{{ID: uuid.New(), Label: "Mira (self)"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := "legend-lore:subject-" + uuid.NewString()
	send("/spell " + entry + " slot=5 1")
	if m.entry != entry || m.slot != 5 || a.spellRequest == nil {
		t.Fatal("named subject preview")
	}
	send("/cancel-spell")
	if len(m.requests) != 0 || a.spellRequest != nil {
		t.Fatal("cancel committed")
	}
	send("/spell " + entry + " slot=5 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) {
		t.Fatal("retry identity changed")
	}
}

func TestTUIIdentifyObjectRitual(t *testing.T) {
	m := &spellMock{targets: []game.ActionTarget{{ID: uuid.New(), Label: "A wand"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/spell identify:ritual 1")
	if m.entry != "identify:ritual" || m.slot != 0 || a.spellRequest == nil {
		t.Fatal("ritual preview")
	}
	send("/cancel-spell")
	if len(m.requests) != 0 || a.spellRequest != nil {
		t.Fatal("cancel committed")
	}
	send("/spell identify:ritual 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) {
		t.Fatal("retry identity changed")
	}
}

func TestTUIContactOtherPlaneQuestion(t *testing.T) {
	m := &spellMock{targets: []game.ActionTarget{{ID: uuid.New(), Label: "Mira (self)"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := "contact-other-plane:ask-" + uuid.NewString()
	send("/spell " + entry + " 1")
	if m.entry != entry || m.slot != 0 || a.spellRequest == nil {
		t.Fatal("question preview")
	}
	send("/cancel-spell")
	if len(m.requests) != 0 || a.spellRequest != nil {
		t.Fatal("cancel committed")
	}
	send("/spell " + entry + " 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) {
		t.Fatal("retry identity changed")
	}
}

func TestTUIPaladinBlessUsesFourRecipientIDs(t *testing.T) {
	m := &spellMock{max: 4}
	for _, label := range []string{"Self", "Known one", "Known two", "Known three", "Known four"} {
		m.targets = append(m.targets, game.ActionTarget{ID: uuid.New(), Label: label})
	}
	model, _ := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil).Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	a := model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	const cmd = "/spell paladin-bless slot=2 1 2 3 4"
	send("/spell paladin-bless slot=2 1 2 3 4 5")
	if a.spellRequest != nil {
		t.Fatal("five-recipient choice bound")
	}
	send(cmd)
	send("/cancel-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send(cmd)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) ||
		m.requests[0].Intent.EntryID != srd521.PaladinBlessEntry || m.requests[0].Intent.SlotLevel != 2 || len(m.requests[0].TargetIDs) != 4 {
		t.Fatalf("Bless retry: %+v", m.requests)
	}
}

func TestTUIPrivateViciousMockeryToken(t *testing.T) {
	token := uuid.New()
	m := &spellMock{targets: []game.ActionTarget{{ID: token, Label: "Audible contact (5 ft)"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/spell vicious-mockery 2")
	if a.spellRequest != nil {
		t.Fatal("unoffered contact selected")
	}
	send("/spell vicious-mockery 1")
	if a.spellRequest == nil || m.entry != "vicious-mockery" || m.slot != 0 {
		t.Fatal("missing private preview")
	}
	send("/cancel-spell")
	if len(m.requests) != 0 || a.spellRequest != nil {
		t.Fatal("private cancel committed")
	}
	send("/spell vicious-mockery 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].TargetID != token || a.spellRequest != nil {
		t.Fatal("private token changed on retry")
	}
}

func TestTUIContactPatronCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.ContactOtherPlaneSpell + ":" + srd521.ContactPatronChoice
	command := "/spell " + entry + " 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 0 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 0 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUISpeakDeadQuestion(t *testing.T) {
	m := &spellMock{targets: []game.ActionTarget{{ID: uuid.New(), Label: "Mira (self)"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := "speak-with-dead:dead-ask-" + uuid.NewString()
	send("/spell " + entry + " 1")
	if m.entry != entry || m.slot != 0 || a.spellRequest == nil {
		t.Fatal("question preview")
	}
	send("/cancel-spell")
	if len(m.requests) != 0 || a.spellRequest != nil {
		t.Fatal("cancel committed")
	}
	send("/spell " + entry + " 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) {
		t.Fatal("retry identity changed")
	}
}

func TestTUIWhispersGraveCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.SpeakDeadSpell + ":" + srd521.CohortWhispersGrave
	command := "/spell " + entry + " 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 0 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 0 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIHeightenedHoldUsesVisibleRosterAndRetries(t *testing.T) {
	first, second := uuid.New(), uuid.New()
	m := &spellMock{max: 2, targets: []game.ActionTarget{{ID: first, Label: "First foe"}, {ID: second, Label: "Second foe"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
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
	const bare = "/spell hold-person+heightened-spell slot=3"
	send(bare)
	if a.spellRequest != nil || !strings.Contains(a.narrativeView().View(), "First foe") {
		t.Fatal("discovery failed or prepared commit")
	}
	send(bare + " heighten=3 1")
	if a.spellRequest != nil {
		t.Fatal("unknown selection was prepared")
	}
	send(bare + " heighten=2 1 2")
	if a.spellRequest == nil || !reflect.DeepEqual(a.spellRequest.TargetIDs, []uuid.UUID{first, second}) || a.spellRequest.Intent.EntryID != "hold-person+heightened-spell="+second.String() {
		t.Fatalf("mapped action: %+v", a.spellRequest)
	}
	send("/cancel-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send(bare + " heighten=2 1 2")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry: %+v", m.requests)
	}
}

func TestTUIGlibnessChoiceCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.GlibnessSpell + ":" + srd521.GlibnessReplace
	command := "/spell " + entry + " 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 0 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 0 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIInstantSummonsMarkCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.InstantSummonsSpell + ":ritual"
	command := "/spell " + entry + " 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 0 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 0 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIMagicMouthImplantCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.MagicMouthSpell + ":ritual"
	command := "/spell " + entry + " 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 0 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 0 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIPactMagic1487CancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.CharmPersonSpell
	command := "/spell " + entry + " slot=3 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 3 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 3 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIScryingSaveCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.ScryingSpell
	command := "/spell " + entry + " slot=5 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 5 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 5 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIMessagePrivateReplyRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/spell message:read-reply 1")
	send("/cancel-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/spell message:read-reply 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != "message:read-reply" || m.requests[0].Intent.SlotLevel != 0 {
		t.Fatalf("private reply %+v", m.requests)
	}
}

func TestTUIWordsOfCreationPairCancelAndRetry(t *testing.T) {
	first, second := uuid.New(), uuid.New()
	m := &spellMock{max: 2, targets: []game.ActionTarget{{ID: first, Label: "Mira"}, {ID: second, Label: "Bram"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/spell power-word-heal slot=9 1 2")
	send("/cancel-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/spell power-word-heal slot=9 1 2")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || !reflect.DeepEqual(m.requests[0].TargetIDs, []uuid.UUID{first, second}) || m.requests[0].Intent.SlotLevel != 9 {
		t.Fatalf("pair/recovery %+v", m.requests)
	}
}

func TestTUITransmutedSpellChoiceCancelAndRetry(t *testing.T) {
	m := &spellMock{targets: []game.ActionTarget{{ID: uuid.New(), Label: "Mira"}}, max: 1}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := "fireball+transmuted-spell=fire>cold"
	send("/spell " + entry + " slot=3 1")
	if m.entry != entry || m.slot != 3 || a.spellRequest == nil {
		t.Fatalf("cast preview %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/spell " + entry + " slot=3 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != entry || m.requests[0].Intent.SlotLevel != 3 {
		t.Fatal("transmuted choice changed during retry")
	}
}

func TestTUISeekingConditionalEntryAndRetry(t *testing.T) {
	m := &spellMock{targets: []game.ActionTarget{{ID: uuid.New(), Label: "Known foe"}}, max: 1}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := "fire-bolt+seeking-spell"
	send("/spell " + entry + " 1")
	if m.entry != entry || m.slot != 0 || a.spellRequest == nil {
		t.Fatalf("Seeking preview %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/spell " + entry + " 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != entry {
		t.Fatal("conditional choice changed during retry")
	}
}

type seekingDecisionMock struct {
	spellMock
	choice string
}

func (m *seekingDecisionMock) PreviewSeekingDecision(_ context.Context, _ uuid.UUID, choice string) (*game.ActionPreview, error) {
	m.choice = choice
	return &game.ActionPreview{Available: true, ExpectedRevision: "held-spell", Intent: game.ActionIntent{Kind: combat.EncounterRollChoice, EntryID: choice}, Options: []string{"Seeking choice"}}, nil
}
func TestTUISeekingPostMissChoiceAndDecline(t *testing.T) {
	m := &seekingDecisionMock{}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/seeking-reroll first")
	if m.choice != srd521.SeekingFirst || a.spellRequest == nil || a.spellRequest.TargetID != uuid.Nil {
		t.Fatalf("choice %s request %+v", m.choice, a.spellRequest)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/seeking-decline")
	if m.choice != srd521.RollAccept || a.spellRequest == nil {
		t.Fatal("decline not prepared")
	}
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.Kind != combat.EncounterRollChoice || m.requests[0].Intent.EntryID != srd521.RollAccept {
		t.Fatal("decline retry changed")
	}
}

func TestTUIEmpoweredPostDamageChoiceAndDecline(t *testing.T) {
	m := &seekingDecisionMock{}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/empowered-reroll 1,2")
	if m.choice != "empowered-spell:1,2" || a.spellRequest == nil || a.spellRequest.TargetID != uuid.Nil {
		t.Fatalf("choice %s request %+v", m.choice, a.spellRequest)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/empowered-decline")
	if m.choice != srd521.EmpoweredAccept || a.spellRequest == nil {
		t.Fatal("decline not prepared")
	}
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.Kind != combat.EncounterRollChoice || m.requests[0].Intent.EntryID != srd521.EmpoweredAccept {
		t.Fatal("decline retry changed")
	}
}

func TestTUIMagicAuraTouchCancelAndRetry(t *testing.T) {
	jar := uuid.New()
	m := &spellMock{targets: []game.ActionTarget{{ID: jar, Label: "Rain jar (object)"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/spell arcanists-magic-aura:appear-transmutation slot=2 1")
	send("/cancel-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/spell arcanists-magic-aura:appear-transmutation slot=2 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].TargetID != jar || m.requests[0].Intent.SlotLevel != 2 || m.requests[0].Intent.EntryID != "arcanists-magic-aura:appear-transmutation" {
		t.Fatalf("magic aura recovery %+v", m.requests)
	}
}

func TestTUIChainCastCancelConfirmAndRetry(t *testing.T) {
	for _, choice := range []string{"chain-bat.fey", "chain-venomous-snake"} {
		t.Run(choice, func(t *testing.T) {
			self := uuid.New()
			m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
			a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
			send := func(input string) {
				t.Helper()
				model, cmd := a.Update(narrative.SubmitMsg{Input: input})
				a = model.(App)
				if cmd != nil {
					model, _ = a.Update(cmd())
					a = model.(App)
				}
			}
			entry := srd521.FindFamiliarSpell + ":" + choice
			command := "/spell " + entry + " 1"
			send(command)
			if a.spellRequest == nil || m.entry != entry || m.slot != 0 {
				t.Fatalf("preview: %s %d", m.entry, m.slot)
			}
			send("/cancel-spell")
			if a.spellRequest != nil || len(m.requests) != 0 {
				t.Fatal("cancel sent a cast")
			}
			send(command)
			m.fail = true
			send("/confirm-spell")
			m.fail = false
			send("/confirm-spell")
			if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
				t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
			}
			if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 0 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
				t.Fatalf("source entry or targets changed: %+v", got)
			}
		})
	}
}

func TestTUIWizardSendingPrivateReplyRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/spell sending:read-reply 1")
	send("/cancel-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/spell sending:read-reply 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != "sending:read-reply" || m.requests[0].Intent.SlotLevel != 0 {
		t.Fatalf("private reply %+v", m.requests)
	}
}

func TestTUIWizardSendingPlaneRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/spell sending slot=3 1")
	send("/cancel-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/spell sending slot=3 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != "sending" || m.requests[0].Intent.SlotLevel != 3 {
		t.Fatalf("cross-plane cast %+v", m.requests)
	}
}

func TestTUIMagicMouthObservedTriggerCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.MagicMouthSpell + ":" + srd521.MagicMouthTrigger
	command := "/spell " + entry + " 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 0 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 0 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIIllusoryScriptRitualCancelAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Paper"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.IllusoryScriptSpell + ":ritual"
	send("/spell " + entry + " 1")
	if a.spellRequest == nil || m.entry != entry || m.slot != 0 {
		t.Fatal("preview")
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent")
	}
	send("/spell " + entry + " 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatal("retry changed identity")
	}
}

func TestTUIBefuddlementArcanumSelectCancelRetry(t *testing.T) {
	m := &spellMock{targets: []game.ActionTarget{{ID: uuid.New(), Label: "Known Cultist Fanatic"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/spell befuddlement:arcanum slot=8 1")
	if m.entry != "befuddlement:arcanum" || m.slot != 8 || a.spellRequest == nil || a.spellRequest.TargetID != m.targets[0].ID {
		t.Fatalf("selection %+v", a.spellRequest)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/spell befuddlement:arcanum slot=8 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatal("retry identity changed")
	}
}

func TestTUIMinorElementalsGroundCastCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.ConjureMinorElementalsSpell
	command := "/spell " + entry + " slot=4 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 4 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 4 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIPrivateSanctumCubeCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.PrivateSanctumSpell
	command := "/spell " + entry + " slot=4 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 4 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 4 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIFamiliarTouchSpellRetry(t *testing.T) {
	ally := uuid.New()
	m := &spellMock{max: 1, targets: []game.ActionTarget{{ID: ally, Label: "Willing ally"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	const entry = "protection-from-energy:familiar-touch-fire"
	send("/spell " + entry + " slot=3 1")
	if a.spellRequest == nil || m.entry != entry || m.slot != 3 {
		t.Fatalf("preview %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/spell " + entry + " slot=3 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry %+v", m.requests)
	}
}

func TestTUIPrivateSanctumExpansionCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.PrivateSanctumSpell + ":" + srd521.PrivateSanctumExpand
	command := "/spell " + entry + " slot=6 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 6 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 6 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIProgrammedIllusionTriggerCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.ProgrammedIllusionSpell + ":" + srd521.ProgrammedIllusionTrigger
	command := "/spell " + entry + " 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 0 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 0 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

type potentAttackMock struct{ spellMock }

func (m *potentAttackMock) PreviewSpellCohort(ctx context.Context, campaign uuid.UUID, entry string, slot int) (*game.ActionPreview, error) {
	p, err := m.spellMock.PreviewSpellCohort(ctx, campaign, entry, slot)
	if p != nil && entry == "ray-of-frost" {
		p.Options = []string{"Potent Cantrip: missed attacks against creatures deal half damage and no rider."}
	}
	return p, err
}
func TestTUIPotentRayMissPreviewCancelRetry(t *testing.T) {
	m := &potentAttackMock{spellMock: spellMock{targets: []game.ActionTarget{{ID: uuid.New(), Label: "Known rival"}}}}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 240, Height: 60})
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
	send("/spell ray-of-frost 1")
	if !strings.Contains(a.narrativeView().View(), "half damage and no rider") {
		t.Fatal("source note missing")
	}
	send("/cancel-spell")
	send("/confirm-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancel wrote")
	}
	send("/spell ray-of-frost 1")
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].TargetID != m.targets[0].ID {
		t.Fatalf("retry changed the cast: %+v", m.requests)
	}
}

func TestTUIMisleadCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	for _, mode := range []struct {
		entry string
		slot  int
	}{{srd521.MisleadSpell, 5}, {srd521.MisleadSpell + ":" + srd521.MisleadReview, 0}, {srd521.MisleadSpell + ":" + srd521.MisleadMove, 0}, {srd521.MisleadSpell + ":" + srd521.MisleadSense, 0}} {
		entry := mode.entry
		command := "/spell " + entry
		if mode.slot > 0 {
			command += fmt.Sprintf(" slot=%d", mode.slot)
		}
		command += " 1"
		m.requests = nil
		send(command)
		if a.spellRequest == nil || m.entry != entry || m.slot != mode.slot {
			t.Fatalf("preview: %s %d", m.entry, m.slot)
		}
		send("/cancel-spell")
		if a.spellRequest != nil || len(m.requests) != 0 {
			t.Fatal("cancel sent a cast")
		}
		send(command)
		m.fail = true
		send("/confirm-spell")
		m.fail = false
		send("/confirm-spell")
		if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
			t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
		}
		if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != mode.slot || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
			t.Fatalf("source entry or targets changed: %+v", got)
		}
	}
}

func TestTUIThoughtProbeRetry(t *testing.T) {
	ally := uuid.New()
	m := &spellMock{max: 1, targets: []game.ActionTarget{{ID: ally, Label: "Known creature"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	const entry = "detect-thoughts:probe"
	send("/spell " + entry + " 1")
	if a.spellRequest == nil || m.entry != entry || m.slot != 0 {
		t.Fatalf("preview %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/spell " + entry + " 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry %+v", m.requests)
	}
}

type potentSaveMock struct{ spellMock }

func (m *potentSaveMock) PreviewSpellCohort(ctx context.Context, campaign uuid.UUID, entry string, slot int) (*game.ActionPreview, error) {
	p, err := m.spellMock.PreviewSpellCohort(ctx, campaign, entry, slot)
	if p != nil && entry == "acid-splash" {
		p.Options = []string{"Potent Cantrip: successful Acid Splash saves take half damage and no rider."}
	}
	return p, err
}
func TestTUIPotentAcidSavePreviewCancelRetry(t *testing.T) {
	m := &potentSaveMock{spellMock: spellMock{targets: []game.ActionTarget{{ID: uuid.New(), Label: "Known rival"}}}}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 240, Height: 60})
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
	send("/spell acid-splash 1")
	if !strings.Contains(a.narrativeView().View(), "half damage and no rider") {
		t.Fatal("source note missing")
	}
	send("/cancel-spell")
	send("/confirm-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancel wrote")
	}
	send("/spell acid-splash 1")
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].TargetID != m.targets[0].ID {
		t.Fatalf("retry changed the cast: %+v", m.requests)
	}
}

func TestTUIClairvoyanceSensorCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.ClairvoyanceSpell + ":seeing"
	command := "/spell " + entry + " slot=3 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 3 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 3 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
	}
}

func TestTUIArcaneSwordCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.ArcaneSwordSpell
	command := "/spell " + entry + " slot=7 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 7 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 7 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIArcaneSwordRepeatCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.ArcaneSwordSpell + ":" + srd521.ArcaneSwordRepeat
	command := "/spell " + entry + " 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 0 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 0 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIScriptDirectDispelCancelAndRetry(t *testing.T) {
	paper := uuid.New()
	distance := 120
	m := &spellMock{max: 1, targets: []game.ActionTarget{{ID: paper, Label: "Paper (Illusory Script effect)", DistanceFeet: &distance, ReachFeet: 120}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/spell dispel-magic slot=3 1")
	if a.spellRequest == nil || m.entry != "dispel-magic" || m.slot != 3 {
		t.Fatal("preview")
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent")
	}
	send("/spell dispel-magic slot=3 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].TargetID != paper || a.spellRequest != nil {
		t.Fatal("retry changed identity")
	}
}

func TestTUIClairvoyanceSwitchCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.ClairvoyanceSpell + ":switch-sense"
	command := "/spell " + entry + " 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 0 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 0 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIPrayerHitDiceCancelAndRetry(t *testing.T) {
	ser := uuid.New()
	m := &spellMock{max: 5, targets: []game.ActionTarget{
		{ID: uuid.New(), Label: "Mira"},
		{ID: ser, Label: "Ser", PrayerHitDice: 3},
	}}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/spell prayer-of-healing slot=2")
	if !strings.Contains(a.narrativeView().View(), "3 Hit Dice available") {
		t.Fatal("source choices not listed")
	}
	send("/spell prayer-of-healing slot=2 2:4")
	if a.spellRequest != nil {
		t.Fatal("excess spend offered")
	}
	send("/spell prayer-of-healing slot=2 1 2:2")
	if a.spellRequest == nil || a.spellRequest.PrayerHitDice[ser] != 2 {
		t.Fatal("exact choice not prepared")
	}
	send("/cancel-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/spell prayer-of-healing slot=2 1 2:2")
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) {
		t.Fatalf("retry lost choices: %+v", m.requests)
	}
}

func TestTUIHallucinatoryWitnessCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.HallucinatoryTerrainSpell + ":" + srd521.HallucinatoryWitness
	command := "/spell " + entry + " 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 0 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 0 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIResilientSphereAdmission(t *testing.T) {
	jar := uuid.New()
	m := &spellMock{targets: []game.ActionTarget{{ID: jar, Label: "Known jar"}}}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/spell resilient-sphere slot=4")
	if !strings.Contains(a.narrativeView().View(), "Known jar") {
		t.Fatal("known scoped object unavailable")
	}
	send("/spell resilient-sphere slot=4 1")
	send("/cancel-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/spell resilient-sphere slot=4 1")
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || m.requests[0].TargetID != jar || !reflect.DeepEqual(m.requests[0], m.requests[1]) {
		t.Fatalf("invalid cancel/retry %+v", m.requests)
	}
}

func TestTUIScryingObservationCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.ScryingSpell + ":observe"
	command := "/spell " + entry + " 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 0 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 0 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUISunburstOverlapSpellCancelAndRetry(t *testing.T) {
	area := uuid.New()
	m := &spellMock{max: 1, targets: []game.ActionTarget{{ID: area, Label: "Ruled Sunburst area"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/spell sunburst slot=9 1")
	if a.spellRequest == nil || m.entry != "sunburst" || m.slot != 9 {
		t.Fatal("preview")
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent")
	}
	send("/spell sunburst slot=9 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].TargetID != area || a.spellRequest != nil {
		t.Fatal("retry changed identity")
	}
}

func TestTUIScryingFixedLocationCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.ScryingSpell + ":location"
	command := "/spell " + entry + " slot=5 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 5 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 5 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
	}
}

func TestTUISummonDragonLevelSixCancelConfirmAndRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.SummonDragonSpell
	command := "/spell " + entry + " slot=6 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 6 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 6 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUISummonDragonElementChoicesRemainInTheEntry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 1, targets: []game.ActionTarget{{ID: self, Label: "Authorized Large space"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.SummonDragonSpell + ":cold-fire"
	send("/spell " + entry + " slot=5 1")
	if a.spellRequest == nil || m.entry != entry || m.slot != 5 {
		t.Fatalf("preview %q slot %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send("/spell " + entry + " slot=5 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != entry {
		t.Fatalf("choice or retry changed %+v", m.requests)
	}
}

func TestTUIWizardCantripChoices(t *testing.T) {
	for _, entry := range []string{"dancing-lights:lights", "dancing-lights:form", "dancing-lights:move-lights", "mage-hand:manifest", "mage-hand:use", "mage-hand:control-hand"} {
		testSingleSpellChoice(t, entry, 0)
	}
}

func TestTUIDraconicSpells(t *testing.T) {
	for _, choice := range []string{"appearance", "aquatic", "claws", "fangs", "horns", "hooves"} {
		testSingleSpellChoice(t, "alter-self:"+choice, 2)
		testSingleSpellChoice(t, "alter-self:change-"+choice, 0)
	}
	testSingleSpellChoice(t, "arcane-eye", 4)
	testSingleSpellChoice(t, "arcane-eye:move-eye", 0)
	testSingleSpellChoice(t, "arcane-eye:perceive", 0)
	testSingleSpellChoice(t, "dragons-breath:repeat", 0)
}

func testSingleSpellChoice(t *testing.T, entry string, slot int) {
	t.Helper()
	t.Run(entry, func(t *testing.T) {
		self := uuid.New()
		m := &spellMock{targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
		a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
		send := func(input string) {
			model, cmd := a.Update(narrative.SubmitMsg{Input: input})
			a = model.(App)
			if cmd != nil {
				model, _ = a.Update(cmd())
				a = model.(App)
			}
		}
		command := "/spell " + entry
		if slot != 0 {
			command += fmt.Sprintf(" slot=%d", slot)
		}
		command += " 1"
		send(command)
		if a.spellRequest == nil || m.entry != entry || m.slot != slot {
			t.Fatalf("preview %s slot %d", m.entry, m.slot)
		}
		send("/cancel-spell")
		if a.spellRequest != nil || len(m.requests) != 0 {
			t.Fatal("cancel committed a spell")
		}
		send(command)
		m.fail = true
		send("/confirm-spell")
		m.fail = false
		send("/confirm-spell")
		if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
			t.Fatalf("retry changed %+v", m.requests)
		}
		if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != slot || got.TargetID != self {
			t.Fatalf("wrong request %+v", got)
		}
	})
}

func TestTUIDragonCompanion(t *testing.T) {
	testSingleSpellChoice(t, "summon-dragon:brief-cold-fire", 6)
	testSingleSpellChoice(t, "summon-dragon:free-cold-fire", 0)
	testSingleSpellChoice(t, "summon-dragon:free-brief-cold-fire", 0)
}

func TestTUIEyebite(t *testing.T) {
	for _, mode := range []string{"asleep", "panicked", "sickened"} {
		testSingleSpellChoice(t, "eyebite:"+mode, 6)
		testSingleSpellChoice(t, "eyebite:retarget-"+mode, 0)
	}
	testSingleSpellChoice(t, "eyebite:shake", 0)
}

// #625, #626, #937, #946: the curse spells and the declared Geas act.
func TestTUICurseChoices(t *testing.T) {
	testSingleSpellChoice(t, "greater-restoration:curse", 5)
	testSingleSpellChoice(t, "greater-restoration:ability-score", 5)
	testSingleSpellChoice(t, "remove-curse", 3)
	testSingleSpellChoice(t, "geas:disobeyed", 0)
}

func TestTUITeleportCircleStudyCancelConfirmRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.TeleportCircleSpell + ":" + srd521.TeleportCircleStudy
	command := "/spell " + entry + " 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 0 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 0 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIEnthrallSelectsKnownRecipients(t *testing.T) {
	m := &spellMock{max: 16}
	for _, label := range []string{"Self", "Known one", "Known two", "Known three", "Known four"} {
		m.targets = append(m.targets, game.ActionTarget{ID: uuid.New(), Label: label})
	}
	model, _ := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil).Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	a := model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	const cmd = "/spell enthrall slot=2 1 2"
	send("/spell enthrall slot=2 1 1")
	if a.spellRequest != nil {
		t.Fatal("duplicate recipient choice bound")
	}
	send(cmd)
	send("/cancel-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send(cmd)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) ||
		m.requests[0].Intent.EntryID != srd521.EnthrallSpell || m.requests[0].Intent.SlotLevel != 2 || len(m.requests[0].TargetIDs) != 2 {
		t.Fatalf("Enthrall retry: %+v", m.requests)
	}
}

func TestTUIMaskOfManyFacesCancelConfirmRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.DisguiseSelfSpell + ":" + srd521.CohortMaskOfManyFaces
	command := "/spell " + entry + " 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 0 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 0 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIMistyVisionsCancelConfirmRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.SilentImageSpell + ":" + srd521.CohortMistyVisions
	command := "/spell " + entry + " 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 0 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 0 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIMyriadFormsCancelConfirmRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.AlterSelfSpell + ":" + srd521.AlterSelfAquatic
	command := "/spell " + entry + " 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 0 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 0 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIDistantRealmsCancelConfirmRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.ArcaneEyeSpell + ":" + srd521.CohortDistantRealms
	command := "/spell " + entry + " 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 0 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 0 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIOtherworldlyLeapCancelAndRetry(t *testing.T) {
	m := &spellMock{max: 1}
	for _, label := range []string{"Mira (self)"} {
		m.targets = append(m.targets, game.ActionTarget{ID: uuid.New(), Label: label})
	}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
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
	shows := func(want string) {
		t.Helper()
		if !strings.Contains(a.narrativeView().View(), want) {
			t.Fatalf("missing %q:\n%s", want, a.narrativeView().View())
		}
	}
	send("/spell jump:otherworldly-leap 1")
	shows("Mira (self)")
	send("/cancel-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancel spent an invocation")
	}
	send("/spell jump:otherworldly-leap 1")
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.entry != "jump:otherworldly-leap" || m.requests[0].TargetID != m.targets[0].ID {
		t.Fatal(m.requests)
	}
}

func TestTUIMagicAuraMaskCancelConfirmRetry(t *testing.T) {
	self := uuid.New()
	m := &spellMock{max: 10, targets: []game.ActionTarget{{ID: self, Label: "Self"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	entry := srd521.MagicAuraSpell + ":mask-as-humanoid"
	command := "/spell " + entry + " slot=2 1"
	send(command)
	if a.spellRequest == nil || m.entry != entry || m.slot != 2 {
		t.Fatalf("preview: %s %d", m.entry, m.slot)
	}
	send("/cancel-spell")
	if a.spellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent a cast")
	}
	send(command)
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.spellRequest != nil {
		t.Fatalf("retry changed intent or receipt identity: %+v", m.requests)
	}
	if got := m.requests[0]; got.Intent.EntryID != entry || got.Intent.SlotLevel != 2 || !reflect.DeepEqual(got.TargetIDs, []uuid.UUID{self}) {
		t.Fatalf("source entry or targets changed: %+v", got)
	}
}

func TestTUIKnock(t *testing.T) {
	testSingleSpellChoice(t, "knock", 2)
}

func TestTUIPrismaticSpray(t *testing.T) {
	testSingleSpellChoice(t, "prismatic-spray", 7)
}
