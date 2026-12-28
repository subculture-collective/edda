package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
)

// Potions and oils (SRD 5.2.1 PDF pp. 205 and 220-236; adapted, see
// Attribution). Drinking a potion takes a Bonus Action and an oil the time its
// description gives; either is used up. One that gives a spell's effect needs no
// Concentration, so its live record is the drinker's own and not a caster's.
const (
	// PotionsKey holds the live effects of the potions a character drank, in its
	// stats. The campaign clock takes each one out when it wears off
	// (internal/db's ExpirePotions).
	PotionsKey = "srd521_potions"

	PotionOfClimbingID        = "potion-of-climbing"
	PotionOfDiminutionID      = "potion-of-diminution"
	PotionOfFlyingID          = "potion-of-flying"
	PotionOfGaseousFormID     = "potion-of-gaseous-form"
	PotionOfGiantStrengthID   = "potion-of-giant-strength"
	PotionOfGrowthID          = "potion-of-growth"
	PotionOfHeroismID         = "potion-of-heroism"
	PotionOfInvisibilityID    = "potion-of-invisibility"
	PotionOfInvulnerabilityID = "potion-of-invulnerability"
	PotionOfLongevityID       = "potion-of-longevity"
	PhilterOfLoveID           = "philter-of-love"
	PotionOfResistanceID      = "potion-of-resistance"
	PotionOfSpeedID           = "potion-of-speed"
	PotionOfVitalityID        = "potion-of-vitality"
	PotionOfWaterBreathingID  = "potion-of-water-breathing"
	ElixirOfHealthID          = "elixir-of-health"
	OilOfSharpnessID          = "oil-of-sharpness"
	OilOfSlipperinessID       = "oil-of-slipperiness"

	// PotionOfHeroismSource is the source of that potion's Temporary Hit Points,
	// which end with it.
	PotionOfHeroismSource = itemIdentityPrefix + PotionOfHeroismID
	// PhilterOfLoveSource is the source of that potion's Charmed condition.
	PhilterOfLoveSource = itemIdentityPrefix + PhilterOfLoveID
	// OilOfSharpnessSource marks the one item use that chooses a weapon.
	OilOfSharpnessSource = itemIdentityPrefix + OilOfSharpnessID
	// PotionHeroismHP is how many Temporary Hit Points it gives.
	PotionHeroismHP = 10

	// UsingPotionsSource is the rule for drinking a potion and applying an oil.
	UsingPotionsSource = prefix + "magic-items/magic-item-categories"

	potionHour = 3600
)

// Potion is one potion or oil Edda plays.
type Potion struct {
	// ID is the catalogue family, and Key the family or family/variant that
	// decides what it does.
	ID, Key string
	Name    string
	// Seconds is how long its effect lasts, or 0 for one that acts at once.
	// HoursDie is the die that says how many hours it lasts instead.
	Seconds, HoursDie int
	// Spell is the spell whose effect it gives, and Choice that spell's choice
	// or the damage type of a Potion of Resistance.
	Spell, Choice string
	// Apply is how many seconds an oil takes to apply. A potion has none: it is
	// drunk with a Bonus Action.
	Apply int

	strength int
	gives    string
}

// potions are the potions and oils Edda plays, by family or family/variant.
var potions = map[string]Potion{
	PotionOfClimbingID:                          {Seconds: potionHour, gives: "a Climb Speed equal to your Speed and Advantage on Strength (Athletics) checks to climb, for 1 hour"},
	PotionOfDiminutionID:                        {HoursDie: 4, Spell: EnlargeReduceSpell, Choice: ReduceChoice, gives: "the effect of Reduce for 1d4 hours, with no Concentration"},
	PotionOfFlyingID:                            {Seconds: potionHour, Spell: FlySpell, gives: "a Fly Speed equal to your Speed for 1 hour, with which you can hover; if you are in the air when it wears off, you fall"},
	PotionOfGaseousFormID:                       {Seconds: potionHour, Spell: GaseousFormSpell, gives: "the effect of Gaseous Form for 1 hour, with no Concentration, until you end it with a Bonus Action"},
	PotionOfGiantStrengthID + "/hill":           {Seconds: potionHour, strength: 21},
	PotionOfGiantStrengthID + "/frost-or-stone": {Seconds: potionHour, strength: 23},
	PotionOfGiantStrengthID + "/fire":           {Seconds: potionHour, strength: 25},
	PotionOfGiantStrengthID + "/cloud":          {Seconds: potionHour, strength: 27},
	PotionOfGiantStrengthID + "/storm":          {Seconds: potionHour, strength: 29},
	PotionOfGrowthID:                            {Seconds: 600, Spell: EnlargeReduceSpell, Choice: EnlargeChoice, gives: "the effect of Enlarge for 10 minutes, with no Concentration"},
	PotionOfHeroismID:                           {Seconds: potionHour, Spell: BlessSpell, gives: fmt.Sprintf("%d Temporary Hit Points and the effect of Bless, both for 1 hour, with no Concentration", PotionHeroismHP)},
	PotionOfInvisibilityID:                      {Seconds: potionHour, Spell: InvisibilitySpell, gives: "the Invisible condition for 1 hour; it ends early if you make an attack roll, deal damage or cast a spell"},
	PotionOfInvulnerabilityID:                   {Seconds: 60, gives: "Resistance to all damage for 1 minute"},
	PotionOfLongevityID:                         {gives: "a body 1d6 + 6 years younger, though never younger than 13; each one after the first has a 10 percent greater chance to age it by as much instead"},
	PhilterOfLoveID:                             {Seconds: 600, gives: "the Charmed condition for 1 hour from the next creature you see within 10 minutes"},
	PotionOfResistanceID:                        {Seconds: potionHour},
	PotionOfSpeedID:                             {Seconds: 60, Spell: HasteSpell, gives: "the effect of Haste for 1 minute, with no Concentration and no lethargy afterwards"},
	PotionOfVitalityID:                          {Seconds: 24 * potionHour, gives: "an end to your Exhaustion and to the Poisoned condition, and for 24 hours each Hit Point Die you spend gives its maximum"},
	PotionOfWaterBreathingID:                    {Seconds: 24 * potionHour, Spell: WaterBreathingSpell, gives: "the ability to breathe underwater for 24 hours"},
	ElixirOfHealthID:                            {gives: "an end to every magical contagion and to the Blinded, Deafened, Paralyzed and Poisoned conditions"},
	OilOfSharpnessID:                            {Apply: 60, gives: "it becomes a +3 weapon, or +3 ammunition, for good"},
	AntitoxinID:                                 {Seconds: potionHour, gives: "Advantage on saving throws to avoid or end the Poisoned condition for 1 hour"},
	PerfumeID:                                   {Seconds: potionHour, gives: "Advantage on Charisma (Persuasion) checks to influence an Indifferent Humanoid within 5 feet for 1 hour"},
	OilOfSlipperinessID:                         {Apply: 600, Seconds: 8 * potionHour, Spell: FreedomOfMovementSpell, gives: "the effect of Freedom of Movement for 8 hours, for a creature no larger than Medium"},
}

func init() {
	endingEffects[itemIdentityPrefix+PotionOfVitalityID] = []string{ConditionPoisoned}
	endingEffects[itemIdentityPrefix+ElixirOfHealthID] = []string{ConditionBlinded, ConditionDeafened, ConditionParalyzed, ConditionPoisoned}
}

// potion is what the item does when it is drunk or applied. It is false for
// anything that is no potion Edda plays this way.
func (m MagicItem) potion() (Potion, bool) {
	key := m.Family
	p, ok := potions[key]
	if !ok {
		key += "/" + m.Variant
		p, ok = potions[key]
	}
	if !ok || m.Resistance != "" && (m.Family != PotionOfResistanceID || !slices.Contains(itemResistances, m.Resistance)) {
		return Potion{}, false
	}
	p.ID, p.Key, p.Name = m.Family, key, m.Name
	if m.Family == PotionOfResistanceID {
		p.Choice = m.Resistance
	}
	return p, true
}

// ReadPotion reads the potion or oil an item record is.
func ReadPotion(properties []byte) (Potion, bool) {
	m, ok := ReadMagicItem(properties)
	if !ok {
		return Potion{}, false
	}
	return m.potion()
}

// Gives says what the potion does.
func (p Potion) Gives() string {
	switch {
	case p.strength > 0:
		return fmt.Sprintf("a Strength of %d for 1 hour, unless your own is as high", p.strength)
	case p.ID == PotionOfResistanceID && p.Choice == "":
		return "Resistance to one type of damage for 1 hour; the type is rolled when it is drunk"
	case p.ID == PotionOfResistanceID:
		return "Resistance to " + titleWord(p.Choice) + " damage for 1 hour"
	}
	return p.gives
}

// Source is the potion's SRD identity.
func (p Potion) Source() string { return itemIdentityPrefix + p.ID }

// SourceIDs are the potion's rules in receipts and previews.
func (p Potion) SourceIDs() []string {
	ids := []string{p.Source(), UsingPotionsSource}
	if p.Spell != "" {
		ids = append(ids, SourceID(p.Spell))
	}
	return ids
}

// Reason says why the potion would do nothing for the character, or "".
func (p Potion) Reason(sheet *CharacterSheet) string {
	if own := sheet.Abilities["strength"].Score; p.strength > 0 && own >= p.strength {
		return fmt.Sprintf("Your Strength is already %d, so the %s would have no effect.", own, p.Name)
	}
	return ""
}

// kept says the potion's effect is in the drinker's own list: the others have a
// record of their own or act at once.
func (p Potion) kept() bool {
	switch p.ID {
	case PotionOfSpeedID, PotionOfWaterBreathingID, OilOfSlipperinessID:
		return false
	}
	return p.Seconds > 0 || p.HoursDie > 0
}

// PotionEffect is one live potion on the character that drank it, the live effect of an
// item it wears, or that of a spell from its own glyph (WardStrike.StoredEffect).
type PotionEffect struct {
	// ID is the action that drank it.
	ID     string `json:"id"`
	Potion string `json:"potion"`
	// Item is the record of the worn item that gives the effect instead of a
	// potion, and Potion then its family (worn_powers.go).
	Item   string `json:"item,omitempty"`
	Spell  string `json:"spell,omitempty"`
	Choice string `json:"choice,omitempty"`
	// Slot is the slot of a spell from a glyph.
	Slot int `json:"slot,omitempty"`
	// StartedAt and ExpiresAt are campaign seconds.
	StartedAt int `json:"started_at"`
	ExpiresAt int `json:"expires_at"`
}

// Drink rolls what the potion leaves to chance and returns its effect from
// campaign second now, or nil for a potion that leaves no record in the list.
func (p Potion) Drink(actionID string, now int, dice Dice) (*PotionEffect, error) {
	if !p.kept() {
		return nil, nil
	}
	e := &PotionEffect{ID: actionID, Potion: p.Key, Spell: p.Spell, Choice: p.Choice, StartedAt: now, ExpiresAt: now + p.Seconds}
	if p.HoursDie > 0 {
		roll, _, err := RollCohortDice(1, p.HoursDie, dice)
		if err != nil {
			return nil, err
		}
		e.ExpiresAt += roll[0] * potionHour
	}
	if p.ID == PotionOfResistanceID && p.Choice == "" {
		roll, _, err := RollCohortDice(1, len(itemResistances), dice)
		if err != nil {
			return nil, err
		}
		e.Choice = itemResistances[roll[0]-1]
	}
	return e, nil
}

// Stored reports the effect of a spell that a glyph held, and not of a potion or an item.
func (e PotionEffect) Stored() bool { return e.Potion == GlyphSpell }

// Plain reports the effect of something that isn't magic: Antitoxin or Perfume.
func (e PotionEffect) Plain() bool { return e.Potion == AntitoxinID || e.Potion == PerfumeID }

// potion is the catalogue's record of a live potion.
func (e PotionEffect) potion() (Potion, bool) {
	family, variant, _ := strings.Cut(e.Potion, "/")
	return MagicItem{Family: family, Variant: variant, Resistance: e.resistance(), Name: potionName(family, variant, e.resistance())}.potion()
}

func (e PotionEffect) resistance() string {
	if e.Potion == PotionOfResistanceID {
		return e.Choice
	}
	return ""
}

func (e PotionEffect) valid() bool {
	_, err := uuid.Parse(e.ID)
	if e.Stored() {
		held := HeldSpell{ID: e.Spell, Choice: e.Choice, Slot: e.Slot}
		return err == nil && e.Item == "" && GiftOnCaster(e.Spell) == GiftLasts && held.GlyphHolds(9) && e.StartedAt >= 0 && e.ExpiresAt > e.StartedAt
	}
	if e.Item != "" {
		power, ok := e.Power()
		return ok && err == nil && e.Spell == power.Spell && e.StartedAt >= 0 && e.ExpiresAt > e.StartedAt
	}
	if e.Dusted() {
		return err == nil && e.Spell == InvisibilitySpell && e.Choice == "" && e.StartedAt >= 0 && e.ExpiresAt > e.StartedAt
	}
	if e.shrunk() {
		return err == nil && e.Spell == EnlargeReduceSpell && e.Choice == ReduceChoice && e.StartedAt >= 0 && e.ExpiresAt > e.StartedAt
	}
	p, ok := e.potion()
	return ok && err == nil && p.kept() && e.Spell == p.Spell && e.Choice == p.Choice && (p.ID != PotionOfResistanceID || p.Choice != "") && e.StartedAt >= 0 && e.ExpiresAt > e.StartedAt
}

// Cast is the potion's spell effect in the shape of a caster's saved
// Concentration, which is what reads a spell's effect on a creature.
func (e PotionEffect) Cast(drinker string) Concentration {
	return Concentration{ID: e.ID, Spell: e.Spell, Choice: e.Choice, StartedAt: e.StartedAt, ExpiresAt: e.ExpiresAt, RecipientIDs: []string{drinker}}
}

// DecodePotionEffects reads a character's live potions; missing is none.
func DecodePotionEffects(stats []byte) ([]PotionEffect, error) {
	var envelope struct {
		Potions []PotionEffect `json:"srd521_potions"`
	}
	if len(stats) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, fmt.Errorf("invalid saved potion effects")
	}
	for _, e := range envelope.Potions {
		if !e.valid() {
			return nil, fmt.Errorf("invalid saved potion effects")
		}
	}
	return envelope.Potions, nil
}

// AddPotionEffect adds a potion's effect to the live ones. The same potion drunk
// again starts over, and so does the same spell from another glyph: equal effects don't
// add up.
func AddPotionEffect(live []PotionEffect, e PotionEffect) []PotionEffect {
	return append(slices.DeleteFunc(slices.Clone(live), func(o PotionEffect) bool {
		return o.Potion == e.Potion && (o.Choice == e.Choice && !e.Stored() || e.Stored() && o.Spell == e.Spell)
	}), e)
}

// potionName is what players call the potion.
func potionName(family, variant, resistance string) string {
	switch {
	case family == PotionOfGiantStrengthID:
		return "Potion of " + giantName(variant) + " Giant Strength"
	case family == PotionOfResistanceID && resistance != "":
		return "Potion of " + titleWord(resistance) + " Resistance"
	case family == AntitoxinID || family == PerfumeID:
		return titleWord(family)
	}
	if listing, err := MagicListingFor(itemIdentityPrefix + family + "/variant/standard"); err == nil {
		return listing.Name
	}
	return ""
}

// giantName is the giants a belt or potion variant is named for: "Frost or
// Stone".
func giantName(variant string) string {
	words := strings.Split(variant, "-")
	for i, word := range words {
		if word != "or" {
			words[i] = titleWord(word)
		}
	}
	return strings.Join(words, " ")
}

// applyPotions adds the character's live potions to its sheet. What a spell's
// effect gives is read with that spell (internal/game's ReadCohortEffects).
func applyPotions(sheet *CharacterSheet, stats []byte) error {
	live, err := DecodePotionEffects(stats)
	if err != nil {
		return err
	}
	if age := ReadLongevity(stats); age.Drunk > 0 {
		sheet.Capabilities = append(sheet.Capabilities, Capability{ID: PotionOfLongevityID, Label: "Potion of Longevity: " + age.Text(), SourceID: itemIdentityPrefix + PotionOfLongevityID})
	}
	for _, e := range live {
		if power, worn := e.Power(); worn {
			if e.WornStill(stats) {
				if power.Guards > 0 {
					guard := Term{Label: power.Name, Value: power.Guards, SourceID: power.Source()}
					if ac, ok := sheet.Defenses["armor-class"]; ok {
						sheet.Defenses["armor-class"] = derived(append(slices.Clone(ac.Derivation), guard)...)
					}
					for name, save := range sheet.Saves {
						sheet.Saves[name] = derived(append(slices.Clone(save.Derivation), guard)...)
					}
				}
				if power.Truesight > 0 {
					sheet.Senses = append(sheet.Senses, SheetSense{ID: TruesightSense, Label: "Truesight (" + power.Name + ")", Feet: power.Truesight, Source: power.Source()})
				}
				sheet.Capabilities = append(sheet.Capabilities, Capability{ID: "worn-power:" + e.Potion, Label: power.Name + " in use: " + power.lasts(), SourceID: power.Source()})
			}
			continue
		}
		if e.Stored() {
			sheet.Capabilities = append(sheet.Capabilities, Capability{ID: "stored:" + e.Spell, Label: e.Name(), SourceID: SourceID(e.Spell)})
			continue
		}
		if e.Dusted() {
			sheet.Capabilities = append(sheet.Capabilities, Capability{ID: "dust:" + e.Potion, Label: e.Name() + ": you are Invisible until you make an attack roll, deal damage or cast a spell", SourceID: SourceID(e.Potion)})
			continue
		}
		p, _ := e.potion()
		source := itemIdentityPrefix + p.ID
		sheet.Capabilities = append(sheet.Capabilities, Capability{ID: "potion:" + e.Potion, Label: p.Name + ": " + p.Gives(), SourceID: source})
		if p.strength > 0 {
			sheet.setScore("strength", p.strength, p.Name, source)
		}
		types := []string{e.resistance()}
		if p.ID == PotionOfInvulnerabilityID {
			types = strings.Fields(damageTypeNames)
		}
		for _, t := range types {
			if t != "" {
				sheet.Resistances = append(sheet.Resistances, ResistanceSource{ID: "potion:" + e.ID + ":" + t, DamageType: t, Name: p.Name, Origin: "magic item", Ends: "when the potion wears off"})
			}
		}
		sheet.fullHitDice = sheet.fullHitDice || p.ID == PotionOfVitalityID
		if p.ID == AntitoxinID {
			if sheet.itemSave == nil {
				sheet.itemSave = map[string]Term{}
			}
			if _, has := sheet.itemSave[ConditionPoisoned]; !has {
				sheet.itemSave[ConditionPoisoned] = Term{Label: p.Name, SourceID: source}
			}
		}
	}
	return nil
}

// setScore sets an ability to score if the character's own is lower.
func (s *CharacterSheet) setScore(ability string, score int, name, source string) {
	own := s.Abilities[ability]
	if score <= own.Score {
		return
	}
	if s.ownScores == nil {
		s.ownScores = map[string]int{}
	}
	if _, set := s.ownScores[ability]; !set {
		s.ownScores[ability] = own.Score
	}
	shiftAbility(s, ability, score, fmt.Sprintf("%s: %s %d", name, abilityLabels[ability], score), source)
}

// HitDice is the dice source for the Hit Point Dice the character spends: a
// Potion of Vitality or a Beacon of Hope gives each its maximum.
func (s *CharacterSheet) HitDice(dice Dice) Dice {
	return BeaconDice(s.fullHitDice || s.BeaconOfHope, dice)
}

// Coatable reports a nonmagical Melee weapon record that deals Slashing or
// Piercing damage: what an Oil of Sharpness works on.
func Coatable(properties []byte) bool {
	if _, magic := ReadMagicItem(properties); magic {
		return false
	}
	weapon, ok := HandWeapon(properties)
	return ok && !weapon.Ranged() && (weapon.Damage.Type == "slashing" || weapon.Damage.Type == "piercing")
}

// CoatedPieces is how much ammunition one vial of Oil of Sharpness coats.
const CoatedPieces = 20

// CoatedAmmunition is what an Oil of Sharpness writes on ordinary ammunition of a kind, which
// must pierce or cut: the record of +3 ammunition.
func CoatedAmmunition(slug string) (map[string]any, bool) {
	LookupWeapon("") // fills the table
	for _, w := range weaponsTable {
		if slices.Contains(AmmunitionIDs(w), slug) && (w.Damage.Type == "slashing" || w.Damage.Type == "piercing") {
			return map[string]any{"srd521_item": itemIdentityPrefix + AmmunitionBonusID + "/variant/plus-3", "srd521_base": AmmunitionVariantPrefix + slug}, true
		}
	}
	return nil, false
}

// OilVials is how many vials of an oil cover a creature of the size: one up to Medium, and
// one more for each size above.
func OilVials(size string) int {
	return max(1, slices.Index([]string{"medium", "large", "huge", "gargantuan"}, size)+1)
}

// SharpenedKeys are what an Oil of Sharpness writes on the weapon it coats: the
// record of a +3 weapon of that kind.
func SharpenedKeys(properties []byte) (map[string]any, bool) {
	weapon, _ := HandWeapon(properties)
	if !Coatable(properties) {
		return nil, false
	}
	return map[string]any{"srd521_item": itemIdentityPrefix + MagicWeaponFamily + "/variant/plus-3", "srd521_base": EquipmentIdentityForSlug(weapon.ID)}, true
}

// PotionSpell reports a concentration spell whose effect a potion or a glyph can give.
// Bless has its own reader.
func PotionSpell(spell string) bool {
	return FlightSpell(spell) || spell == InvisibilitySpell || spell == EnlargeReduceSpell || GiftOnCaster(spell) == GiftLasts
}
