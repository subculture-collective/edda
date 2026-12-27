package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Wild Shape (SRD 5.2.1 PDF pp. 42-43; adapted, see Attribution). The Druid's
// known forms are Beasts of the form library that Polymorph uses too
// (beast_forms.go), within the limits of the Druid's level.
//
// As a Bonus Action the Druid spends one use, takes a known form for half its
// Druid level in hours and gains Temporary Hit Points equal to its Druid
// level. The Beast's statistics, senses, traits and attacks replace the Druid's;
// Hit Points, Hit Point Dice, mental scores and class features stay. Using Wild
// Shape again replaces the form. A Bonus Action, the duration's end or the
// Incapacitated condition ends it, with no healing and no refund.
const (
	// WildShapeEndEntry leaves the form early with a Bonus Action.
	WildShapeEndEntry = "end"
	// EquipmentMerge, EquipmentFall and EquipmentWear are where the Druid's
	// equipment goes as it takes a form. Merged equipment has no effect while
	// shaped; fallen equipment is unequipped in the Druid's space and stays the
	// Druid's. A form can wear what the storyteller rules that it can (form_wear.go),
	// and the rest merges.
	EquipmentMerge = "merge"
	EquipmentFall  = "fall"
	EquipmentWear  = "wear"
)

// WildShapeLimits is the Beast Shapes table: how many forms a Druid of level
// knows, the highest Challenge Rating, and whether a form may have a Fly Speed.
func WildShapeLimits(level int) (forms int, rating string, fly bool) {
	switch {
	case level >= 8:
		return 8, "1", true
	case level >= 4:
		return 6, "1/2", false
	case level >= 2:
		return 4, "1/4", false
	}
	return 0, "0", false
}

// wildShapeEligible names why a Druid of level can't know form, or "".
func wildShapeEligible(form string, level int) string {
	f, err := BeastFormRecord(form)
	if err != nil {
		return err.Error()
	}
	_, limit, fly := WildShapeLimits(level)
	rating, _ := challengeEighths(f.Monster.CR)
	if most, _ := challengeEighths(limit); rating > most {
		return fmt.Sprintf("a Druid of level %d knows forms of Challenge Rating %s or lower", level, limit)
	}
	if f.Monster.Speeds["fly"] > 0 && !fly {
		return "forms with a Fly Speed need Druid level 8"
	}
	return ""
}

// openWildShapeForms are the forms a Druid of level may know besides the known ones,
// by name.
func openWildShapeForms(known []string, level int) []CreatureForm {
	_, rating, _ := WildShapeLimits(level)
	forms, err := BeastFormsUpTo(rating)
	if err != nil {
		return nil
	}
	forms = slices.DeleteFunc(forms, func(f CreatureForm) bool {
		return slices.Contains(known, f.Slug) || wildShapeEligible(f.Slug, level) != ""
	})
	slices.SortFunc(forms, func(a, b CreatureForm) int { return strings.Compare(a.Monster.Name, b.Monster.Name) })
	return forms
}

// WildShapeState is the Druid's current form, saved on its fixture. It is in
// force from StartedAt until Until, campaign seconds.
type WildShapeState struct {
	Form      string `json:"form"`
	Revision  string `json:"revision"`
	StartedAt int    `json:"started_at"`
	Until     int    `json:"until"`
	Equipment string `json:"equipment"`
	// Worn are the IDs of the items that the form wears.
	Worn []string `json:"worn,omitempty"`
}

// validateWildShape checks the saved known forms and form against the class
// and level. An expired form may stay saved; it is not in force.
func validateWildShape(class string, level int, f *FeatureFixture) error {
	if len(f.KnownForms) == 0 && f.WildShape == nil {
		return nil
	}
	invalid := fmt.Errorf("invalid Wild Shape forms")
	limit, _, _ := WildShapeLimits(level)
	if class != "druid" || len(f.KnownForms) > limit {
		return invalid
	}
	for i, form := range f.KnownForms {
		if wildShapeEligible(form, level) != "" || slices.Contains(f.KnownForms[:i], form) {
			return invalid
		}
	}
	if s := f.WildShape; s != nil && (!slices.Contains(f.KnownForms, s.Form) || s.StartedAt < 0 || s.Until <= s.StartedAt || (s.Equipment != EquipmentMerge && s.Equipment != EquipmentFall && s.Equipment != EquipmentWear) || (len(s.Worn) > 0) != (s.Equipment == EquipmentWear)) {
		return invalid
	}
	return nil
}

// projectWildShape makes Wild Shape playable once the Druid knows a form, and
// lists its forms and those it can learn instead. A Druid with no saved form keeps
// the capacity-only row.
func projectWildShape(sheet *CharacterSheet, f *FeatureFixture, level int) {
	if len(f.KnownForms) == 0 {
		return
	}
	names := []string{}
	for _, form := range f.KnownForms {
		beast, err := BeastFormRecord(form)
		if err != nil {
			return
		}
		names = append(names, beast.Monster.Name)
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
	for _, form := range openWildShapeForms(f.KnownForms, level) {
		sheet.WildShapeOptions = append(sheet.WildShapeOptions, SpellChoice{ID: form.Slug, Label: fmt.Sprintf("%s (CR %s)", form.Monster.Name, form.Monster.CR)})
	}
}

// ActiveWildShape is the Druid's form in force at now, or nil. A Polymorph covers
// it for as long as it lasts, and a form whose stat block has changed since is over.
func ActiveWildShape(b *Build, now int) *WildShapeState {
	if b == nil || b.Polymorph != nil || b.Features == nil || b.Features.WildShape == nil || now < b.Features.WildShape.StartedAt || now >= b.Features.WildShape.Until {
		return nil
	}
	s := b.Features.WildShape
	if f, err := BeastFormRecord(s.Form); err != nil || f.Revision != s.Revision {
		return nil
	}
	return s
}

// WornShape is the shape that isn't the character's own at campaign second now: the one
// that a spell gives it, or its Wild Shape form. It is nil for its own.
func WornShape(b *Build, now int) *Polymorphed {
	if b != nil && b.Polymorph != nil {
		return b.Polymorph
	}
	s := ActiveWildShape(b, now)
	if s == nil {
		return nil
	}
	return &Polymorphed{Spell: FeatureWildShape, Cast: fmt.Sprintf("%s:%d", FeatureWildShape, s.StartedAt), Form: s.Form, Revision: s.Revision, Until: s.Until}
}

// WildShaped reports a shape that is a Druid's own form: its mind, its class features and
// its speech stay.
func (p *Polymorphed) WildShaped() bool { return p != nil && p.Spell == FeatureWildShape }

// ParseWildShapeEntry reads a form entry: "<form>" merges the equipment,
// "<form>:fall" lets it fall and "<form>:wear" wears what the form can.
func ParseWildShapeEntry(entry string) (form, equipment string, ok bool) {
	form, equipment, found := strings.Cut(entry, ":")
	if !found {
		equipment = EquipmentMerge
	}
	if _, err := BeastFormRecord(form); err != nil || (equipment != EquipmentMerge && equipment != EquipmentFall && equipment != EquipmentWear) || (found && equipment == EquipmentMerge) {
		return "", "", false
	}
	return form, equipment, true
}

// WildShapeReason names why the Druid can't take form with entry at now, or
// "". The caller checks the turn and the Bonus Action.
func WildShapeReason(b *Build, sheet *CharacterSheet, entry string, now int) string {
	form, _, ok := ParseWildShapeEntry(entry)
	left, _ := resourceUses(sheet, FeatureWildShape)
	switch {
	case !HasFeature(sheet, FeatureWildShape) || b == nil || b.Features == nil:
		return "Wild Shape needs a Druid of level 2 or more with a known form."
	case !ok:
		return "Choose one of your known Beast forms."
	case !slices.Contains(b.Features.KnownForms, form):
		return "You don't know that Beast form."
	case left < 1:
		return "No Wild Shape use remains."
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
	Fallen []string `json:"fallen,omitempty"`
	// Worn names the magic items that the form wears.
	Worn      []string `json:"worn,omitempty"`
	SourceIDs []string `json:"source_ids"`
}

// Is names the form with its article: "a Wolf", "an Elk".
func (r *WildShapeReceipt) Is() string { return withArticle(r.FormName) }

// AssumeWildShape spends one use and takes the form entry names at now, for
// half the Druid level in hours. The Druid gains Temporary Hit Points equal
// to its Druid level; pools never add together, so a Druid that has some
// chooses which to keep (GrantTempHP). A form in force is replaced. worn are the items
// that the form keeps on, for an entry that asks for it.
func AssumeWildShape(b *Build, sheet *CharacterSheet, pool *TempHP, entry string, now int, worn ...WornThing) (*TempHP, *TempHP, *WildShapeReceipt, error) {
	if reason := WildShapeReason(b, sheet, entry, now); reason != "" {
		return nil, nil, nil, fmt.Errorf("Wild Shape unavailable: %s", reason)
	}
	form, equipment, _ := ParseWildShapeEntry(entry)
	if (len(worn) > 0) != (equipment == EquipmentWear) {
		return nil, nil, nil, fmt.Errorf("Wild Shape unavailable: nothing you wear fits that form")
	}
	beast, err := BeastFormRecord(form)
	if err != nil {
		return nil, nil, nil, err
	}
	m, revision := beast.Monster, beast.Revision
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
	for _, thing := range worn {
		b.Features.WildShape.Worn, r.Worn = append(b.Features.WildShape.Worn, thing.ID), append(r.Worn, thing.Name)
	}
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
	if f, err := BeastFormRecord(s.Form); err == nil {
		name = f.Monster.Name
	}
	b.Features.WildShape = nil
	return &WildShapeReceipt{RulesVersion: "srd-5.2.1", Kind: FeatureWildShape, Mode: "end", Form: s.Form, FormName: name, Equipment: s.Equipment, SourceIDs: []string{wildShapeSource}}, nil
}

// wildShapeActive is the capability that names the form in force.
const wildShapeActive = "wild-shape-active"

// applyWildShape projects the saved form onto the sheet: the Beast's Armor Class,
// Speeds, size, senses, Resistances, Strength, Dexterity and Constitution replace the
// Druid's, its proficiencies are added (wild_shape_stats.go), and its actions and traits
// are listed. Hit Points, mental scores and class features stay; the traits of the
// Druid's species wait until the form ends. A form whose time is over is no longer saved
// (db.SettlePolymorphs).
func applyWildShape(sheet *CharacterSheet, stats []byte) error {
	b := readBuild(stats)
	if b == nil || b.Features == nil || b.Features.WildShape == nil || !HasFeature(sheet, FeatureWildShape) {
		return nil
	}
	f := ShapeForm(b, b.Features.WildShape.StartedAt)
	if f == nil || b.Polymorph != nil {
		return nil
	}
	m := f.Monster
	setAsideWornItems(sheet)
	setAsideArmor(sheet)
	source := strings.TrimPrefix(m.ID, prefix)
	applyBeastStatistics(sheet, m, source, "Wild Shape")
	setAsideSpecies(sheet)
	applyBody(sheet, m, source, " (Wild Shape)")
	castNote := "you can't cast spells"
	if DruidLevel(sheet) >= BeastSpellsLevel {
		castNote = "Beast Spells let you cast spells without a costly or consumed Material component"
	}
	sheet.Capabilities = append(sheet.Capabilities, Capability{wildShapeActive, fmt.Sprintf("Wild Shape: you are %s; %s", f.WithArticle(), castNote), wildShapeSource, false})
	sheet.Capabilities = append(sheet.Capabilities, f.capabilities()...)
	if _, wears := formWears(b); wears {
		return applyWornItems(sheet, stats, true)
	}
	return nil
}

// ShowWildShapeTime adds how long the form in force at now still lasts to the sheet.
func ShowWildShapeTime(sheet *CharacterSheet, b *Build, now int) {
	s := ActiveWildShape(b, now)
	i := slices.IndexFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == wildShapeActive })
	if s != nil && i >= 0 {
		sheet.Capabilities[i].Label += "; " + TimeLeft(s.Until-now) + " left"
	}
}
