package srd521

import (
	"encoding/json"
	"slices"
	"testing"
)

// The forms: exactly the 24 pinned Challenge Rating 0 Beasts, each with the
// three creature types, normal or as a Ritual (#1711).
func TestFamiliarChoices(t *testing.T) {
	forms := FamiliarForms()
	if len(forms) != 24 || !slices.Contains(forms, "bat") || !slices.Contains(forms, "giant-fire-beetle") || slices.Contains(forms, "imp") || slices.Contains(forms, "pseudodragon") {
		t.Fatalf("forms: %v", forms)
	}
	choices := FamiliarChoices()
	if len(choices) != 24*4*2 {
		t.Fatalf("%d choices", len(choices))
	}
	seen := map[string]bool{}
	for _, c := range choices {
		if seen[c.ID] || c.Label == "" || c.Slotless != (c.ID[:min(7, len(c.ID))] == CohortRitualPrefix) {
			t.Errorf("choice %+v", c)
		}
		seen[c.ID] = true
		if _, _, _, ok := ParseFamiliarChoice(c.ID); !ok {
			t.Errorf("%s does not parse", c.ID)
		}
		if _, _, ok := ParseCohortEntry(FindFamiliarSpell + ":" + c.ID); !ok {
			t.Errorf("%s is not a cohort entry", c.ID)
		}
	}
	for form, want := range map[string][3]any{"bat": {"bat", "", false}, "bat.fey": {"bat", "fey", false}, "ritual-owl.fiend": {"owl", "fiend", true}} {
		f, typ, ritual, ok := ParseFamiliarChoice(form)
		if !ok || f != want[0] || typ != want[1] || ritual != want[2] {
			t.Errorf("%s: %s %s %v %v", form, f, typ, ritual, ok)
		}
	}
	// An unpinned form, a Snake (Challenge Rating 1/8), a Humanoid type and a
	// Ritual that isn't spelled as one are refused.
	for _, bad := range []string{"", "snake", "wolf", "imp", "bat.humanoid", "bat.", ".fey", "ritual-", "ritual-snake", "Bat", "ritual-ritual-bat", "bat.fey.fiend"} {
		if _, _, _, ok := ParseFamiliarChoice(bad); ok {
			t.Errorf("accepted %q", bad)
		}
		if _, _, ok := ParseCohortEntry(FindFamiliarSpell + ":" + bad); ok && bad != "" {
			t.Errorf("entry accepted %q", bad)
		}
	}
	spell, _ := CohortSpellByID(FindFamiliarSpell)
	if !spell.ChoiceRequired() || !spell.Ritual || spell.Level != 1 || spell.Casting != CastingHour || !spell.Costly {
		t.Errorf("spell: %+v", spell)
	}
	for _, choice := range []string{CohortFamiliarSenses, CohortFamiliarDismiss, CohortFamiliarDismissForever, CohortFamiliarReappear} {
		if _, _, ok := ParseCohortEntry(FindFamiliarSpell + ":" + choice); !ok || !FollowUp(choice) {
			t.Errorf("follow-up %s", choice)
		}
	}
	if spell.CastingFor(CohortFamiliarSenses) != CastingBonusAction || spell.CastingFor(CohortFamiliarDismiss) != CastingAction || spell.CastingFor("bat") != CastingHour {
		t.Error("casting times")
	}
}

// The casting takes an hour, an hour and ten minutes as a Ritual with no slot,
// from a Wizard's book whether or not the spell is prepared (#1711).
func TestWizardCastsFindFamiliar(t *testing.T) {
	book := &WizardSpellbook{Cantrips: []string{FireBoltSpell, RayOfFrostSpell, ShockingGraspSpell, AcidSplashSpell}, Book: []string{BurningHandsSpell, FindFamiliarSpell}, Prepared: []string{BurningHandsSpell}}
	g := arcaneWizard(t, 5, book)
	sheet := g.sheet()
	s := spellNamed(sheet, FindFamiliarSpell)
	if s == nil || s.Prepared || !s.ChoiceRequired {
		t.Fatalf("book entry: %+v", s)
	}
	for _, c := range s.Choices {
		if !IsRitualChoice(c.ID) && !FamiliarFollowUp(c.ID) {
			t.Fatalf("an unprepared book spell offers %s", c.ID)
		}
	}
	b := g.fresh()
	r, err := BeginCohortCast(&b, sheet, FindFamiliarSpell+":ritual-bat.fey", 0, "cast", 100)
	if err != nil || r.SlotLevel != 0 || r.TimeAfter != 100+3600+RitualExtraSeconds || r.SlotsAfter != r.SlotsBefore || !slices.Contains(r.SourceIDs, ritualAdeptSource) {
		t.Fatalf("Ritual: %+v %v", r, err)
	}
	// Unprepared, it is no normal casting; a Ritual can't take a slot.
	for _, c := range []struct {
		entry string
		slot  int
	}{{FindFamiliarSpell + ":bat", 1}, {FindFamiliarSpell + ":ritual-bat", 1}, {FindFamiliarSpell, 1}, {FindFamiliarSpell + ":ritual-snake", 0}, {FindFamiliarSpell + ":" + CohortFamiliarSenses, 1}} {
		b = g.fresh()
		if _, err := BeginCohortCast(&b, sheet, c.entry, c.slot, "cast", 100); err == nil {
			t.Errorf("cast %+v", c)
		}
	}
	// Prepared, a level 1 slot casts it normally in an hour; a higher slot adds
	// nothing but is allowed.
	book.Prepared = append(book.Prepared, FindFamiliarSpell)
	g = arcaneWizard(t, 5, book)
	sheet = g.sheet()
	b = g.fresh()
	r, err = BeginCohortCast(&b, sheet, FindFamiliarSpell+":owl", 1, "cast", 100)
	if err != nil || r.SlotLevel != 1 || r.TimeAfter != 100+3600 || r.SlotsAfter != r.SlotsBefore-1 {
		t.Fatalf("normal: %+v %v", r, err)
	}
	// The follow-ups cast nothing: no slot, no time.
	b = g.fresh()
	r, err = BeginCohortCast(&b, sheet, FindFamiliarSpell+":"+CohortFamiliarDismiss, 0, "cast", 100)
	if err != nil || r.TimeAfter != 100 || r.SlotsAfter != r.SlotsBefore {
		t.Fatalf("dismiss: %+v %v", r, err)
	}
}

func newBat(t *testing.T) Summon {
	t.Helper()
	s, m, err := NewFamiliar("bat", "wizard", "cast-1")
	if err != nil || m.Name != "Bat" || m.HP.Average != 1 || s.Source != FindFamiliarSpell || s.ControlledUntil != 0 || s.Validate() != nil || s.CreatureType() != "beast" {
		t.Fatalf("bat: %+v %v", s, err)
	}
	return s
}

// The bond: one familiar of the chosen form and type; a recast adopts the new
// form without a second familiar; control never lapses with time (#1711,
// #1716).
func TestFamiliarBond(t *testing.T) {
	bat := newBat(t)
	fey, _, err := NewFamiliar("ritual-bat.fey", "wizard", "cast-2")
	if err != nil || fey.CreatureType() != "fey" || fey.Kind != "bat" {
		t.Fatalf("fey bat: %+v %v", fey, err)
	}
	for _, bad := range []string{"snake", "imp", "bat.humanoid", ""} {
		if _, _, err := NewFamiliar(bad, "wizard", "cast"); err == nil {
			t.Errorf("made a %q familiar", bad)
		}
	}
	if _, _, err := NewFamiliar("bat", "", "cast"); err == nil {
		t.Error("a familiar with no caster")
	}
	if !bat.Controls("wizard", 0) || !bat.Controls("wizard", 1<<30) || bat.Controls("other", 5) {
		t.Error("control")
	}
	// Bat to Owl: one identity, the new form's statistics, nothing of the old
	// type, and only the caster's own familiar.
	owl, m, err := fey.Adopt("owl", "wizard", "cast-3")
	if err != nil || owl.Kind != "owl" || owl.Type != "" || owl.CastID != "cast-3" || owl.CasterID != "wizard" || m.Name != "Owl" || owl.Validate() != nil {
		t.Fatalf("adopt: %+v %v", owl, err)
	}
	if owl.Version == fey.Version {
		t.Error("the old form's revision persisted")
	}
	if _, _, err := bat.Adopt("owl", "other", "cast"); err == nil {
		t.Error("another caster changed the familiar")
	}
	if _, _, err := bat.Adopt("wolf", "wizard", "cast"); err == nil {
		t.Error("adopted an unpinned form")
	}
	zombie := Summon{Profile: SummonProfile, Kind: SummonZombie, Source: AnimateDeadSpell, CasterID: "wizard", CastID: "c"}
	if _, _, err := zombie.Adopt("owl", "wizard", "cast"); err == nil {
		t.Error("an undead was adopted as a familiar")
	}

	// Strict storage: round trip, and every invalid shape fails closed.
	raw, _ := json.Marshal(fey)
	if got, err := DecodeSummon(raw); err != nil || *got != fey {
		t.Fatalf("decode: %+v %v", got, err)
	}
	cases := map[string]func(s *Summon){
		"timed":       func(s *Summon) { s.ControlledUntil = 100 },
		"stale":       func(s *Summon) { s.Version = "stale" },
		"type":        func(s *Summon) { s.Type = "humanoid" },
		"command":     func(s *Summon) { s.Command = SummonCommandAttack },
		"undead form": func(s *Summon) { s.Kind = SummonSkeleton },
		"unpinned":    func(s *Summon) { s.Kind = "imp" },
	}
	for name, edit := range cases {
		s := fey
		edit(&s)
		raw, _ := json.Marshal(s)
		if _, err := DecodeSummon(raw); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// An Animate Dead creature has no type and is never dismissed.
	for _, s := range []Summon{{Profile: SummonProfile, Kind: SummonZombie, Source: AnimateDeadSpell, CasterID: "w", CastID: "c", ControlledUntil: 5, Type: "fey"}, {Profile: SummonProfile, Kind: SummonZombie, Source: AnimateDeadSpell, CasterID: "w", CastID: "c", ControlledUntil: 5, Dismissed: true}} {
		zm, version, _ := ZombieRecord()
		_ = zm
		s.Version = version
		raw, _ := json.Marshal(s)
		if _, err := DecodeSummon(raw); err == nil {
			t.Errorf("accepted %+v", s)
		}
	}
	// Animate Dead alone reasserts control.
	if _, err := bat.Reassert("wizard", 5, 65); err == nil {
		t.Error("a familiar was reasserted")
	}
}

// A familiar can't attack; it takes other actions as normal (#1712), such as Help or
// Dodge beside a foe. A Bat's stat block has none of its own. It takes damage by its stat block.
func TestFamiliarActionsAndDefenses(t *testing.T) {
	bat := newBat(t)
	if orders := bat.FamiliarOrders(); len(orders) != 2 || orders[0].ID != FamiliarHelp || orders[1].ID != FamiliarStay {
		t.Errorf("a Bat's orders: %+v", orders)
	}
	// Only the Owl flies out of a foe's reach unharmed.
	if owl, _, err := NewFamiliar("owl", "wizard", "c"); err != nil || !owl.Flyby() || bat.Flyby() {
		t.Errorf("Flyby: owl %v, bat %v, %v", owl.Flyby(), bat.Flyby(), err)
	}
	if _, err := ResolveSummonAttack(bat, 10, IncomingAttack{}, &zombieDice{values: []int{14}}); err == nil {
		t.Error("a familiar attacked")
	}
	beetle, _, err := NewFamiliar("giant-fire-beetle", "wizard", "c")
	if err != nil || SummonDamage(beetle, "fire", 10) != 5 || SummonDamage(beetle, "slashing", 10) != 10 || SummonDamage(bat, "fire", 10) != 10 {
		t.Errorf("defenses: %+v %v", beetle, err)
	}
	if m, err := beetle.Record(); err != nil || m.Initiative.Modifier != 0 {
		t.Errorf("record: %+v %v", m, err)
	}
}

// Dismissal sends the familiar to a pocket dimension; Reappear needs an
// unoccupied space the caster sees within 30 feet (#1715).
func TestFamiliarDismissAndReappear(t *testing.T) {
	bat := newBat(t)
	gone, err := bat.Dismiss()
	if err != nil || !gone.Dismissed || gone.Controls("wizard", 0) || gone.Validate() != nil {
		t.Fatalf("dismiss: %+v %v", gone, err)
	}
	if _, err := gone.Dismiss(); err == nil {
		t.Error("dismissed twice")
	}
	if _, err := bat.Reappear(FamiliarSpace{DistanceFeet: 5, Unoccupied: true, Sight: true}); err == nil {
		t.Error("a familiar here reappeared")
	}
	for name, space := range map[string]FamiliarSpace{"31 feet": {DistanceFeet: 31, Unoccupied: true, Sight: true}, "occupied": {DistanceFeet: 5, Sight: true}, "unseen": {DistanceFeet: 5, Unoccupied: true}, "negative": {DistanceFeet: -1, Unoccupied: true, Sight: true}} {
		if _, err := gone.Reappear(space); err == nil {
			t.Errorf("%s reappeared", name)
		}
	}
	back, err := gone.Reappear(FamiliarSpace{DistanceFeet: 30, Unoccupied: true, Sight: true})
	if err != nil || back.Dismissed || !back.Controls("wizard", 0) {
		t.Fatalf("reappear: %+v %v", back, err)
	}
	// The cast's own space is 10 feet.
	if !(FamiliarSpace{DistanceFeet: 10, Unoccupied: true, Sight: true}).CanAppear(FamiliarRangeFeet) || (FamiliarSpace{DistanceFeet: 11, Unoccupied: true, Sight: true}).CanAppear(FamiliarRangeFeet) {
		t.Error("cast range")
	}
	if _, err := (Summon{Source: AnimateDeadSpell}).Dismiss(); err == nil {
		t.Error("dismissed an undead")
	}
}

// Telepathy reaches 100 feet. A Bonus Action shares the stat block's special
// senses until the start of the caster's next turn, and nothing else (#1713).
// A familiar delivers a Touch spell within 100 feet with its own Reaction
// (#1714).
func TestFamiliarTelepathySensesAndTouch(t *testing.T) {
	if !FamiliarTelepathy(100).Telepathy || FamiliarTelepathy(101).Telepathy || !FamiliarTelepathy(0).Telepathy || FamiliarTelepathy(-1).Telepathy {
		t.Error("telepathy range")
	}
	bat := newBat(t)
	got, err := bat.ShareSenses()
	if err != nil || got.Form != "Bat" || got.Special["blindsight"] != 60 || len(got.Special) != 1 || got.PassivePerception != 11 || got.UntilStartOf != "your next turn" {
		t.Fatalf("Bat senses: %+v %v", got, err)
	}
	hawk, _, _ := NewFamiliar("hawk", "wizard", "c")
	if got, err := hawk.ShareSenses(); err != nil || len(got.Special) != 0 || got.PassivePerception != 16 {
		t.Errorf("Hawk senses: %+v %v", got, err)
	}
	// The shared map is a copy of the record's.
	got.Special["blindsight"] = 1
	if again, _ := bat.ShareSenses(); again.Special["blindsight"] != 60 {
		t.Error("shared state")
	}
	gone, _ := bat.Dismiss()
	if _, err := gone.ShareSenses(); err == nil {
		t.Error("a dismissed familiar shared senses")
	}
	stale := bat
	stale.Version = "stale"
	if _, err := stale.ShareSenses(); err == nil {
		t.Error("a stale revision shared senses")
	}

	if d, err := DeliverTouch("touch", 100, true); err != nil || d.Reaction != "familiar" {
		t.Errorf("touch: %+v %v", d, err)
	}
	for name, c := range map[string]struct {
		rng      string
		distance int
		reaction bool
	}{"101 feet": {"touch", 101, true}, "no reaction": {"touch", 5, false}, "not touch": {"60 feet", 5, true}, "self": {"self", 0, true}, "negative": {"touch", -1, true}} {
		if _, err := DeliverTouch(c.rng, c.distance, c.reaction); err == nil {
			t.Errorf("%s delivered", name)
		}
	}
}
