package srd521

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Wild Shape (SRD 5.2.1 PDF pp. 42-43; adapted, see Attribution) on the
// isolated Druid fixture. The Druid's saved known forms come only from the
// Beast stat blocks Edda already runs: the Wolf and Brown Bear encounter
// profiles (beasts.go) and the Riding Horse form (consumed_forms.go). Any
// other Beast stays unavailable until its actions are qualified.
//
// As a Bonus Action the Druid spends one use, takes a known form for half its
// Druid level in hours and gains Temporary Hit Points equal to its Druid
// level. The form's Armor Class, Speed and attacks replace the Druid's; Hit
// Points, Hit Point Dice, mental scores and class features stay. Using Wild
// Shape again replaces the form. A Bonus Action, the duration's end or the
// Incapacitated condition ends it, with no healing and no refund.
const (
	// WildShapeEndEntry leaves the form early with a Bonus Action.
	WildShapeEndEntry = "end"
	// WildShapeAttackPrefix names an attack entry: "attack:<action id>".
	WildShapeAttackPrefix = "attack:"
	// EquipmentMerge and EquipmentFall are where the Druid's equipment goes as
	// it takes a form. Merged equipment has no effect while shaped; fallen
	// equipment is unequipped in the Druid's space and stays the Druid's.
	EquipmentMerge = "merge"
	EquipmentFall  = "fall"
	equipmentWear  = "wear"
)

// wildShapeForm is one Beast form Edda can run: its pinned profile and the
// Challenge Rating, as a fraction, that the known-form limits compare.
type wildShapeForm struct {
	beast    string // beastFixtures profile, or "" for a consumed form
	num, den int
	fly      bool
}

var wildShapeForms = map[string]wildShapeForm{
	"wolf":          {beast: "wolf-v1", num: 1, den: 4},
	RidingHorseForm: {num: 1, den: 4},
	"brown-bear":    {beast: "brown-bear-v1", num: 1, den: 1},
}

// WildShapeLimits is the Beast Shapes table: how many forms a Druid of level
// knows, the highest Challenge Rating as a fraction, and whether a form may
// have a Fly Speed.
func WildShapeLimits(level int) (forms, num, den int, fly bool) {
	switch {
	case level >= 8:
		return 8, 1, 1, true
	case level >= 4:
		return 6, 1, 2, false
	case level >= 2:
		return 4, 1, 4, false
	}
	return 0, 0, 1, false
}

// WildShapeRecord returns a form's pinned stat block and content revision.
func WildShapeRecord(form string) (Monster, string, error) {
	f, ok := wildShapeForms[form]
	if !ok {
		return Monster{}, "", fmt.Errorf("unsupported Wild Shape form %q", form)
	}
	var (
		m        Monster
		revision string
		err      error
	)
	if f.beast != "" {
		m, revision, err = BeastRecord(f.beast)
	} else {
		m, revision, err = FormRecord(form)
	}
	if err != nil {
		return Monster{}, "", err
	}
	if m.Type != "beast" || m.CR != crText(f.num, f.den) || (m.Speeds["fly"] > 0) != f.fly {
		return Monster{}, "", fmt.Errorf("%s is not a Beast form Edda knows", m.Name)
	}
	return m, revision, nil
}

func crText(num, den int) string {
	if den == 1 {
		return strconv.Itoa(num)
	}
	return fmt.Sprintf("%d/%d", num, den)
}

// wildShapeEligible names why a Druid of level can't know form, or "".
func wildShapeEligible(form string, level int) string {
	f, ok := wildShapeForms[form]
	if !ok {
		return fmt.Sprintf("%q is not a Beast form Edda can run", form)
	}
	_, num, den, fly := WildShapeLimits(level)
	if f.num*den > num*f.den {
		return fmt.Sprintf("a Druid of level %d knows forms of Challenge Rating %s or lower", level, crText(num, den))
	}
	if f.fly && !fly {
		return "forms with a Fly Speed need Druid level 8"
	}
	return ""
}

// WildShapeState is the Druid's current form, saved on its fixture. It is in
// force from StartedAt until Until, campaign seconds.
type WildShapeState struct {
	Form      string `json:"form"`
	Revision  string `json:"revision"`
	StartedAt int    `json:"started_at"`
	Until     int    `json:"until"`
	Equipment string `json:"equipment"`
}

// validateWildShape checks the saved known forms and form against the class
// and level. An expired form may stay saved; it is not in force.
func validateWildShape(class string, level int, f *FeatureFixture) error {
	if len(f.KnownForms) == 0 && f.WildShape == nil {
		return nil
	}
	invalid := fmt.Errorf("invalid Wild Shape forms")
	limit, _, _, _ := WildShapeLimits(level)
	if class != "druid" || len(f.KnownForms) > limit {
		return invalid
	}
	for i, form := range f.KnownForms {
		if wildShapeEligible(form, level) != "" || slices.Contains(f.KnownForms[:i], form) {
			return invalid
		}
	}
	if s := f.WildShape; s != nil && (!slices.Contains(f.KnownForms, s.Form) || s.StartedAt < 0 || s.Until <= s.StartedAt || (s.Equipment != EquipmentMerge && s.Equipment != EquipmentFall)) {
		return invalid
	}
	return nil
}

// projectWildShape makes Wild Shape playable once the Druid knows a form, and
// lists the forms. A Druid with no saved form keeps the capacity-only row.
func projectWildShape(sheet *CharacterSheet, f *FeatureFixture) {
	if len(f.KnownForms) == 0 {
		return
	}
	names := []string{}
	for _, form := range f.KnownForms {
		m, _, err := WildShapeRecord(form)
		if err != nil {
			return
		}
		names = append(names, m.Name)
	}
	for i, c := range sheet.Capabilities {
		if c.ID == FeatureWildShape {
			sheet.Capabilities[i].Label = "Wild Shape (Bonus Action; known forms: " + strings.Join(names, ", ") + ")"
			sheet.Capabilities[i].Playable = true
		}
	}
	for i, form := range f.KnownForms {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"wild-shape-form:" + form, "Wild Shape form: " + names[i], wildShapeSource, true})
	}
}

// ActiveWildShape is the Druid's form in force at now, or nil. A Polymorph covers
// it for as long as it lasts.
func ActiveWildShape(b *Build, now int) *WildShapeState {
	if b == nil || b.Polymorph != nil || b.Features == nil || b.Features.WildShape == nil || now < b.Features.WildShape.StartedAt || now >= b.Features.WildShape.Until {
		return nil
	}
	return b.Features.WildShape
}

// ParseWildShapeAttackEntry reads an attack entry, "attack:<action id>",
// optionally followed by "+primal-<type>" for Primal Strike's damage type and
// by "+knock-out", which KnockOutEntry reads.
func ParseWildShapeAttackEntry(entry string) (actionID, primal string, ok bool) {
	rest, found := strings.CutPrefix(entry, WildShapeAttackPrefix)
	if !found {
		return "", "", false
	}
	parts := strings.Split(rest, "+")
	knockOut := false
	for _, option := range parts[1:] {
		if option == KnockOutOption && !knockOut {
			knockOut = true
			continue
		}
		kind, found := strings.CutPrefix(option, "primal-")
		if !found || primal != "" || !slices.Contains(PrimalStrikeTypes, kind) {
			return "", "", false
		}
		primal = kind
	}
	return parts[0], primal, parts[0] != ""
}

// ParseWildShapeEntry reads a form entry: "<form>" merges the equipment,
// "<form>:fall" lets it fall and "<form>:wear" asks to wear it.
func ParseWildShapeEntry(entry string) (form, equipment string, ok bool) {
	form, equipment, found := strings.Cut(entry, ":")
	if !found {
		equipment = EquipmentMerge
	}
	if _, known := wildShapeForms[form]; !known || (equipment != EquipmentMerge && equipment != EquipmentFall && equipment != equipmentWear) || (found && equipment == EquipmentMerge) {
		return "", "", false
	}
	return form, equipment, true
}

// WildShapeReason names why the Druid can't take form with entry at now, or
// "". The caller checks the turn and the Bonus Action.
func WildShapeReason(b *Build, sheet *CharacterSheet, entry string, now int) string {
	form, equipment, ok := ParseWildShapeEntry(entry)
	left, _ := resourceUses(sheet, FeatureWildShape)
	switch {
	case !HasFeature(sheet, FeatureWildShape) || b == nil || b.Features == nil:
		return "Wild Shape needs a Druid of level 2 or more with a known form."
	case !ok:
		return "Choose one of your known Beast forms."
	case !slices.Contains(b.Features.KnownForms, form):
		return "You don't know that Beast form."
	case equipment == equipmentWear:
		return "Whether a form can wear a piece of equipment is the GM's ruling, which Edda does not record; let the equipment merge or fall."
	case left < 1:
		return "No Wild Shape use remains."
	}
	if s := ActiveWildShape(b, now); s != nil && s.Form == form {
		return "You are already in that form."
	}
	if _, _, err := WildShapeRecord(form); err != nil {
		return err.Error()
	}
	return ""
}

// WildShapeTerms are the hours a form lasts, half the Druid level rounded
// down, and the Temporary Hit Points it gives, the Druid level.
func WildShapeTerms(sheet *CharacterSheet) (hours, tempHP int) {
	_, level := hitDiceResource(sheet)
	return level / 2, level
}

// WildShapeReceipt is the public account of taking, replacing or leaving a
// form.
type WildShapeReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	// Mode is "assume", "replace" or "end".
	Mode       string         `json:"mode"`
	Form       string         `json:"form"`
	FormName   string         `json:"form_name"`
	Revision   string         `json:"revision,omitempty"`
	PriorForm  string         `json:"prior_form,omitempty"`
	UsesBefore int            `json:"uses_before"`
	UsesAfter  int            `json:"uses_after"`
	TempHP     *TempHPReceipt `json:"temp_hp,omitempty"`
	StartedAt  int            `json:"started_at,omitempty"`
	EndsAt     int            `json:"ends_at,omitempty"`
	ArmorClass int            `json:"armor_class,omitempty"`
	SpeedFeet  int            `json:"speed_feet,omitempty"`
	Equipment  string         `json:"equipment,omitempty"`
	// Fallen lists the item IDs that fell in the Druid's space.
	Fallen    []string `json:"fallen,omitempty"`
	SourceIDs []string `json:"source_ids"`
}

// AssumeWildShape spends one use and takes the form entry names at now, for
// half the Druid level in hours. The Druid gains Temporary Hit Points equal
// to its Druid level; pools never add together, so a Druid that has some
// chooses which to keep (GrantTempHP). A form in force is replaced.
func AssumeWildShape(b *Build, sheet *CharacterSheet, pool *TempHP, entry string, now int) (*TempHP, *TempHP, *WildShapeReceipt, error) {
	if reason := WildShapeReason(b, sheet, entry, now); reason != "" {
		return nil, nil, nil, fmt.Errorf("Wild Shape unavailable: %s", reason)
	}
	form, equipment, _ := ParseWildShapeEntry(entry)
	m, revision, err := WildShapeRecord(form)
	if err != nil {
		return nil, nil, nil, err
	}
	hours, level := WildShapeTerms(sheet)
	after, offer, grant, err := GrantTempHP(pool, level, wildShapeSource, now)
	if err != nil {
		return nil, nil, nil, err
	}
	left, _ := resourceUses(sheet, FeatureWildShape)
	r := &WildShapeReceipt{RulesVersion: "srd-5.2.1", Kind: FeatureWildShape, Mode: "assume", Form: form, FormName: m.Name, Revision: revision, UsesBefore: left, UsesAfter: left - 1, TempHP: &grant, StartedAt: now, EndsAt: now + hours*3600, ArmorClass: m.AC, SpeedFeet: m.Speeds["walk"], Equipment: equipment, SourceIDs: []string{wildShapeSource, TempHPSource, m.ID}}
	if prior := ActiveWildShape(b, now); prior != nil {
		r.Mode, r.PriorForm = "replace", prior.Form
	}
	// Armor and a Shield that fall are no longer worn.
	if equipment == EquipmentFall {
		b.Armor, b.Shield = "none", false
	}
	b.Features.WildShapeSpent++
	b.Features.WildShape = &WildShapeState{Form: form, Revision: revision, StartedAt: now, Until: r.EndsAt, Equipment: equipment}
	return after, offer, r, nil
}

// LeaveWildShape ends the form in force at now: with a Bonus Action, or when
// the Druid has the Incapacitated condition. Hit Points stay as they are and
// no use comes back.
func LeaveWildShape(b *Build, now int) (*WildShapeReceipt, error) {
	s := ActiveWildShape(b, now)
	if s == nil {
		return nil, fmt.Errorf("You are not in a Wild Shape form.")
	}
	name := s.Form
	if m, _, err := WildShapeRecord(s.Form); err == nil {
		name = m.Name
	}
	b.Features.WildShape = nil
	return &WildShapeReceipt{RulesVersion: "srd-5.2.1", Kind: FeatureWildShape, Mode: "end", Form: s.Form, FormName: name, Equipment: s.Equipment, SourceIDs: []string{wildShapeSource}}, nil
}

// ApplyWildShape projects the form in force at now onto the sheet: the
// form's Armor Class, Speeds, Strength, Dexterity and Constitution replace the
// Druid's, its proficiencies are added (wild_shape_stats.go), and its attacks
// are listed. Hit Points, mental scores and class features stay; the traits of
// the Druid's species wait until the form ends.
func ApplyWildShape(b *Build, sheet *CharacterSheet, now int) {
	s := ActiveWildShape(b, now)
	if s == nil || !HasFeature(sheet, FeatureWildShape) {
		return
	}
	m, revision, err := WildShapeRecord(s.Form)
	if err != nil || revision != s.Revision {
		return
	}
	setAsideWornItems(sheet)
	setAsideArmor(sheet)
	source := strings.TrimPrefix(m.ID, prefix)
	sheet.Defenses["armor-class"] = derived(term(m.Name+" Armor Class (Wild Shape)", m.AC, source))
	speed := derived(term(m.Name+" Speed (Wild Shape)", m.Speeds["walk"], source))
	sheet.Speed = &speed
	sheet.ClimbSpeed, sheet.SwimSpeed, sheet.FlySpeed = m.Speeds["climb"], m.Speeds["swim"], m.Speeds["fly"]
	applyBeastStatistics(sheet, m, source, "Wild Shape")
	setAsideSpecies(sheet)
	castNote := "you can't cast spells"
	if DruidLevel(sheet) >= BeastSpellsLevel {
		castNote = "Beast Spells let you cast spells without a costly or consumed Material component"
	}
	sheet.Capabilities = append(sheet.Capabilities, Capability{"wild-shape-active", fmt.Sprintf("Wild Shape: %s until campaign second %d (%d seconds left); %s", m.Name, s.Until, s.Until-now, castNote), wildShapeSource, false})
	for _, a := range wildShapeActions(m) {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"wild-shape-attack:" + a.ID, m.Name + ": " + a.Name, m.ID, true})
	}
}

// wildShapeActions are the form's actions a Druid can take: the configured
// action of a beast profile, or a consumed form's one attack.
func wildShapeActions(m Monster) []MonsterAction {
	for _, f := range beastFixtures {
		if f.id == m.ID {
			return []MonsterAction{beastAction(m, f.action)}
		}
	}
	return m.Actions[:1]
}

// WildShapeAttacks returns the form's action named actionID and the ordered
// attacks it makes. A stale revision or another action is refused.
func WildShapeAttacks(s *WildShapeState, actionID string) (MonsterAction, []MonsterAction, error) {
	if s == nil {
		return MonsterAction{}, nil, fmt.Errorf("You are not in a Wild Shape form.")
	}
	m, revision, err := WildShapeRecord(s.Form)
	if err != nil {
		return MonsterAction{}, nil, err
	}
	if revision != s.Revision {
		return MonsterAction{}, nil, fmt.Errorf("The %s record changed since you took the form.", m.Name)
	}
	for _, a := range wildShapeActions(m) {
		if a.ID != actionID {
			continue
		}
		if f := wildShapeForms[s.Form]; f.beast != "" {
			attacks := []MonsterAction{}
			for _, id := range beastFixtures[f.beast].attacks {
				attacks = append(attacks, beastAction(m, id))
			}
			return a, attacks, nil
		}
		return a, []MonsterAction{a}, nil
	}
	return MonsterAction{}, nil, fmt.Errorf("%s has no %q action.", m.Name, actionID)
}

// ResolveWildShapeAttack rolls one attack of the form's action against an
// actual target with the stat block's printed bonus and damage. A Wolf bite
// or a Brown Bear hit on a target within the size gate applies Prone. Pack
// Tactics is not applied: Edda declares no ally of the Druid next to the
// target.
func ResolveWildShapeAttack(s *WildShapeState, actionID, attackID, targetSize string, armorClass int, facts IncomingAttack, targetProne bool, dice Dice) (*AttackReceipt, error) {
	if _, attacks, err := WildShapeAttacks(s, actionID); err != nil || !slices.ContainsFunc(attacks, func(a MonsterAction) bool { return a.ID == attackID }) {
		return nil, fmt.Errorf("unsupported Wild Shape attack")
	}
	var (
		r   *AttackReceipt
		err error
	)
	if f := wildShapeForms[s.Form]; f.beast != "" {
		p := BeastProfile{Version: s.Revision, ActionID: actionID, TargetSize: targetSize}
		r, err = ResolveBeastAttack(p, BeastAttack{ActionID: attackID, ArmorClass: armorClass, Advantage: facts.Advantage, Disadvantage: facts.Disadvantage, TargetProne: targetProne, CriticalOnHit: facts.CriticalOnHit, AttackerBless: facts.AttackerBless, Sundering: facts.Sundering}, dice)
	} else {
		r, err = ResolveFormAttack(FormProfile{Form: s.Form, Version: s.Revision, ActionID: attackID}, armorClass, facts, dice)
	}
	if err != nil {
		return nil, err
	}
	r.SourceIDs = append(r.SourceIDs, wildShapeSource)
	return r, nil
}

// WildShapeAttackReceipt is the public account of a form's action: each
// attack it made against the target, in order.
type WildShapeAttackReceipt struct {
	RulesVersion string           `json:"rules_version"`
	Kind         string           `json:"kind"`
	Form         string           `json:"form"`
	Action       string           `json:"action"`
	TargetID     string           `json:"target_id"`
	Target       string           `json:"target"`
	Attacks      []*AttackReceipt `json:"attacks"`
	Effect       string           `json:"effect"`
	SourceIDs    []string         `json:"source_ids"`
}
