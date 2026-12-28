package game

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// WishSource and InterventionSource name the caster's own Wish where an action names the
// item that casts its spell: the Wish casts the spell that it duplicates as an item does. A
// level 9 slot pays for it, or a level 20 Cleric's Divine Intervention.
var (
	WishSource         = uuid.NewSHA1(uuid.NameSpaceOID, []byte(srd521.SourceID(srd521.WishSpell)))
	InterventionSource = uuid.NewSHA1(uuid.NameSpaceOID, []byte("srd-5.2.1:greater-divine-intervention"))
)

const (
	wishLost = "You can never cast Wish again."
	// wishStrain is the stress as a preview names it.
	wishStrain = "Stress: until you finish a Long Rest, each spell you cast then deals you 1d10 Necrotic damage for each of its levels, and nothing reduces it. Your Strength drops to 3 for 2d4 days. There is a 33 percent chance that you can never cast Wish again."
)

func init() {
	cohortRules[srd521.WishSpell] = "Duplicate any other spell of level 8 or lower without its requirements, or wish for something else, which puts you under stress."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.WishSpell)
}

// Own reports the caster's own Wish, which their spell slot or Divine Intervention pays for.
func (c *ItemCast) Own() bool { return c != nil && c.Casting.Own() }

// slotted reports the caster's own Wish that a spell slot pays for.
func (c *ItemCast) slotted() bool { return c != nil && c.Casting.PaidSlot > 0 }

// OwnWish is what an action names as the item for this character's own Wish: WishSource,
// InterventionSource, or nothing for a character without one.
func OwnWish(pc domain.PlayerCharacter) uuid.UUID {
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || !srd521.IsSpellCohortFixture(sheet) {
		return uuid.Nil
	}
	switch slot, intervention := srd521.CastsWish(&envelope.Build, srd521.CasterClassLevel(sheet)); {
	case slot:
		return WishSource
	case intervention:
		return InterventionSource
	}
	return uuid.Nil
}

// readWishCast is the caster's own Wish as what casts the spell that it duplicates, or why
// it can't. With Divine Intervention it also casts the Wish itself.
func readWishCast(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, build *srd521.Build, sheet *srd521.CharacterSheet, spell srd521.CohortSpell, source uuid.UUID) (*ItemCast, string, error) {
	now, err := ReadSpellClock(ctx, database, campaign)
	if err != nil {
		return nil, "", err
	}
	reason := wishReason(pc.Stats, spell)
	if source == InterventionSource {
		level := srd521.CasterClassLevel(sheet)
		if _, intervention := srd521.CastsWish(build, level); intervention && spell.ID == srd521.WishSpell && reason != wishLost {
			reason = ""
		}
		if reason = cmp.Or(reason, srd521.GreaterInterventionReason(build, level)); reason != "" {
			return nil, reason, nil
		}
		return &ItemCast{ID: InterventionSource, Quantity: 1, Casting: srd521.InterventionCasting(sheet, spell)}, "", nil
	}
	switch {
	case sheet.Spellcasting == nil || !srd521.CohortEntitledAt(build, srd521.CasterClassLevel(sheet), srd521.WishSpell):
		return nil, "Wish is not available to this caster.", nil
	case reason != "":
		return nil, reason, nil
	case srd521.CastSlotsLeft(sheet, srd521.WishLevel) < 1:
		return nil, "No level 9 spell slot remains.", nil
	}
	// The preparation applies Innate Sorcery to the sheet later.
	own := *sheet
	own.Capabilities = slices.Clone(sheet.Capabilities)
	srd521.ApplyInnateSorcery(build, &own, now)
	return &ItemCast{ID: WishSource, Quantity: 1, Casting: srd521.WishCasting(&own, spell, srd521.WishLevel)}, "", nil
}

// wishReason says why no Wish of this character duplicates the spell, or "".
func wishReason(stats []byte, spell srd521.CohortSpell) string {
	if stress, err := srd521.DecodeWishStress(stats); err != nil || stress != nil && stress.Lost {
		return wishLost
	}
	if !srd521.WishDuplicates(spell.ID) {
		return "A Wish can't duplicate " + spell.Label + " in Edda."
	}
	return ""
}

// castsByWish reports a spell that a Spell Scroll of Wish casts by duplicating it.
func castsByWish(scroll, spell string) bool {
	return scroll == srd521.WishSpell && spell != srd521.WishSpell && srd521.WishDuplicates(spell)
}

// WishSpells are the spells that the character's Wish can duplicate, with the item that
// an action names for them: OwnWish for their own Wish, or the item that they can cast Wish
// from. There are none without a Wish.
func WishSpells(ctx context.Context, database statedb.DBTX, pc domain.PlayerCharacter, item uuid.UUID) ([]srd521.Spell, error) {
	stress, err := srd521.DecodeWishStress(pc.Stats)
	if err != nil || stress != nil && stress.Lost {
		return nil, err
	}
	if item == uuid.Nil {
		return nil, nil
	}
	if item != OwnWish(pc) {
		held, err := ReadItemSpells(ctx, database, pc, item)
		if err != nil || !slices.ContainsFunc(held, func(s srd521.Spell) bool { return s.ID == srd521.WishSpell }) {
			return nil, err
		}
	}
	spells := srd521.WishedSpells()
	for i := range spells {
		if r := readLoreRuling(pc.Stats, pc.CurrentLocationID); spells[i].ID == srd521.LegendLoreSpell && r != nil {
			spells[i].Choices = r.Choices()
		}
	}
	return spells, nil
}

// prepareWish prepares a use of Wish that duplicates no spell, or the day of rest that
// helps against its stress.
func prepareWish(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget, now int, lock bool) (string, error) {
	stress, err := srd521.DecodeWishStress(pc.Stats)
	if err != nil {
		return "", err
	}
	if plan.Choice == srd521.WishRestDay {
		plan.Targets = []CohortTarget{self}
		if stress == nil || !stress.Weakened() {
			return "Your Strength isn't lowered by the stress of Wish.", nil
		}
		return waitsForPeace(ctx, database, campaign.ID)
	}
	if stress != nil && stress.Lost {
		return wishLost, nil
	}
	if _, asks := srd521.AskedSpellByID(srd521.WishSpell, plan.Choice); asks {
		blocked, err := prepareStory(ctx, database, campaign, pc, plan, self, srd521.WishLevel, now, lock)
		if plan.Choice != srd521.WishRedoOther || blocked != "" || err != nil {
			return blocked, err
		}
		encounter, err := activeEncounter(ctx, database, campaign.ID)
		if err != nil {
			return "", err
		}
		return prepareRedoTold(ctx, database, campaign, pc, plan, encounter, now, lock)
	}
	blocked := ""
	if plan.Choice == srd521.WishImmunity {
		blocked = prepareImmunity(pc, plan)
	}
	if plan.Choice == srd521.WishLearning {
		plan.Targets = []CohortTarget{self}
		return prepareLearning(pc, plan, now), nil
	}
	encounter, err := activeEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	if plan.Choice == srd521.WishRedo {
		plan.Targets = []CohortTarget{self}
		return prepareRedo(ctx, database, pc, plan, encounter)
	}
	if encounter != nil {
		plan.Targets = slices.DeleteFunc(fightSide(encounter, self, math.MaxInt), func(t CohortTarget) bool {
			space := encounter.SpaceOf(t.ID)
			return t.ID != self.ID && (!*space.LineOfSight || encounter.Unseen(t.ID))
		})
	} else {
		needs := cohortNeeds{rangeFeet: math.MaxInt, visible: true}
		characters, err := readCohortCharacters(ctx, database, campaign, pc, needs, lock)
		if err != nil {
			return "", err
		}
		creatures, err := readCohortCreatures(ctx, database, campaign, pc, needs, lock)
		if err != nil {
			return "", err
		}
		plan.Targets = slices.Concat([]CohortTarget{self}, living(characters), creatures)
	}
	most := srd521.WishResistanceTargets
	if plan.Choice == srd521.WishHealth {
		most = srd521.WishHealthOthers + 1
		plan.Curses = map[uuid.UUID]CreatureCurses{}
		for _, t := range plan.Targets {
			if t.Kind != "creature" {
				continue
			}
			if plan.Curses[t.ID], err = readCreatureCurses(ctx, database, campaign.ID, t.ID, encounter, now); err != nil {
				return "", err
			}
		}
	}
	// MaxTargets above one selects a list, even when only one is offered.
	plan.MaxTargets = max(2, min(most, len(plan.Targets)))
	return blocked, nil
}

// WishReaches says whether a Wish reaches the chosen creatures: Instant Health heals its
// caster and up to twenty others, and the caster is one of them whether or not the player
// named them.
func WishReaches(caster uuid.UUID, choice string, targets []CohortTarget) bool {
	if choice != srd521.WishHealth {
		// Resistance and Spell Immunity reach the same number.
		return len(targets) <= srd521.WishResistanceTargets
	}
	others := slices.DeleteFunc(slices.Clone(targets), func(t CohortTarget) bool { return t.ID == caster })
	return len(others) <= srd521.WishHealthOthers
}

// wishRules say what a use of Wish does that asks the storyteller nothing.
func wishRules(plan *CohortPlan, caster uuid.UUID) string {
	choice := plan.Choice
	damageType, resists := srd521.WishedResistance(choice)
	switch {
	case choice == srd521.WishImmunity:
		return immunityRules(plan.Immunity)
	case choice == srd521.WishLearning:
		return learningRules(plan.Learning)
	case choice == srd521.WishRedo:
		return redoRules(plan, caster)
	case choice == srd521.WishRestDay:
		return "A day of rest and nothing more than light activity. It takes 2 days off the time that your Strength stays lowered."
	case choice == srd521.WishHealth:
		return "You and up to 20 creatures that you see regain all their Hit Points, and everything that Greater Restoration can end ends on them."
	case resists:
		return "Up to 10 creatures that you see have Resistance to " + strings.ToUpper(damageType[:1]) + damageType[1:] + " damage from now on."
	}
	return cohortRules[srd521.WishSpell]
}

// wishRuling is what the storyteller decides of a wish besides whether it can be.
type wishRuling struct {
	// Item is what the wished object is called in the caster's inventory, or "" for one
	// that nobody carries.
	Item string `json:"item"`
	// Outcome is what comes of a wish for something else (srd521.WishOutcomes).
	Outcome string `json:"outcome"`
	// Redo is the roll that is made again.
	Redo *redoRuling `json:"redo,omitempty"`
}

func (r *wishRuling) valid(choice string, possible bool) bool {
	if r == nil || choice == srd521.WishRedoOther && r.Redo == nil {
		return false
	}
	return !possible || (choice != srd521.WishReality || wishOutcome(r.Outcome) != "") && (choice != srd521.WishRedoOther || r.Redo.check() == nil)
}

// wishOutcome is an outcome of a wish as the storyteller reads it, or "".
func wishOutcome(id string) string {
	for _, o := range srd521.WishOutcomes() {
		if o.ID == id {
			return o.Label
		}
	}
	return ""
}

// wishFields are the questions that a wish asks besides: what an object is in the
// inventory, which roll is made again, or what comes of the wish. The latter stays the
// storyteller's secret.
func (b *sceneBuilder) wishFields(choice string, now *storyRuling) ([]SceneField, error) {
	if choice == srd521.WishRedoOther {
		return b.redoFields(now)
	}
	return []SceneField{wishField(choice, now)}, nil
}

func wishField(choice string, now *storyRuling) SceneField {
	possible := &SceneWhen{Field: "possible", Option: yes}
	if choice == srd521.WishReality {
		f := SceneField{ID: "outcome", about: "what", When: possible, Label: "How the wish turns out. The greater the wish, the likelier that something goes wrong. The player learns it only when the spell is cast", Kind: SceneOne}
		for _, o := range srd521.WishOutcomes() {
			f.Options = append(f.Options, SceneOption{ID: o.ID, Label: o.Label})
		}
		return f
	}
	f := SceneField{ID: "item", about: "what", When: possible, Optional: true, Kind: SceneText, Max: 80,
		Label: "If the character can carry it: its name on the equipment list, a spell component with its worth, such as “a diamond worth 5,000 GP”, or a short name. The object is then in their inventory. Leave it empty for one that is too large"}
	if now != nil && now.Wish != nil && now.Wish.Item != "" {
		f.Value = []string{now.Wish.Item}
	}
	return f
}

// wishAnswers is what a wish's own question settled.
func (b *sceneBuilder) wishAnswers(choice string, v SceneAnswers) (*wishRuling, error) {
	r := &wishRuling{Item: v.one("item"), Outcome: v.one("outcome")}
	if choice == srd521.WishRedoOther {
		var err error
		r.Redo, err = b.redoAnswers(v)
		return r, err
	}
	if choice == srd521.WishObject && r.Item != "" {
		if _, err := NewWishedObject(r.Item, ""); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// WishedObject is an object that a Wish made, as an inventory holds it.
type WishedObject struct {
	Name, Type  string
	Description *string
	Properties  map[string]any
}

// NewWishedObject is the object with this name: ordinary equipment, a spell component with
// its worth, or something of its own that matters only to the story. A Wish makes nothing
// magical, and nothing worth more than 25,000 GP.
func NewWishedObject(name, description string) (*WishedObject, error) {
	if magic, found, err := srd521.MagicGiftNamed(name); found || err != nil {
		if found {
			name = magic.Item.Name
		}
		return nil, fmt.Errorf("%s is a magic item. A Wish makes only an object without magic.", name)
	}
	if reason := srd521.ComponentWorthReason(name); reason != "" {
		return nil, errors.New(reason + ".")
	}
	listed, err := srd521.StoryGiftNamed(name)
	if err != nil {
		return &WishedObject{Name: name, Type: string(domain.ItemTypeQuest), Description: &description, Properties: map[string]any{StoryItemKey: true}}, nil
	}
	if listed.ID == "potion-of-healing" {
		return nil, errors.New("A Potion of Healing is a magic item. A Wish makes only an object without magic.")
	}
	if worth := listed.PriceCP / int64(max(1, listed.Pieces)); worth > srd521.WishObjectMaxGP*srd521.GoldValueCP {
		return nil, fmt.Errorf("%s is worth %s. A Wish makes only an object worth up to 25,000 GP.", listed.Name, srd521.FormatCoinValue(worth))
	}
	o := &WishedObject{Name: listed.Name, Type: listed.ItemType, Properties: map[string]any{"srd521_id": listed.ID}}
	if listed.ComponentGP > 0 {
		o.Properties["value_gp"] = listed.ComponentGP
	}
	return o, nil
}

// wishNote is what the preview of a wish says besides the player's words.
func (p *StoryPlan) wishNote() string {
	if p.Ruling == nil || !p.Ruling.Possible || p.Ruling.Wish == nil {
		return ""
	}
	if p.Ruling.Wish.Item == "" {
		return p.Ruling.Wish.Redo.note()
	}
	return " Your inventory then holds: " + p.Ruling.Wish.Item + "."
}

// WishedItem is what the wished object is called in the caster's inventory, or "".
func (p *StoryPlan) WishedItem() string {
	if p.Ruling == nil || p.Ruling.Wish == nil {
		return ""
	}
	return p.Ruling.Wish.Item
}

// WishTurnsOut is how a wish for something else turns out, and what comes of it.
func (p *StoryPlan) WishTurnsOut() (outcome, tells string) {
	if p.Ruling == nil || p.Ruling.Wish == nil {
		return "", ""
	}
	return wishOutcome(p.Ruling.Wish.Outcome), p.Ruling.Tells
}

// wishStressLine tells the storyteller what the stress of Wish does to the character, or "".
func wishStressLine(stats []byte, now int) string {
	stress, err := srd521.DecodeWishStress(stats)
	if err != nil || stress == nil {
		return ""
	}
	out := []string{}
	if stress.Strained {
		out = append(out, "is hurt by each spell they cast until their next Long Rest, because of the stress of Wish")
	}
	if stress.Weakened() {
		out = append(out, "is weakened by the stress of Wish: their Strength is at most 3 for "+srd521.TimeLeft(stress.RecoversAt-now)+" more")
	}
	if stress.Lost {
		out = append(out, "can never cast Wish again")
	}
	return strings.Join(out, "; ")
}

// strainNote warns of what casting spells of these levels costs a caster whom Wish put
// under stress, or "".
func strainNote(stats []byte, levels []int) string {
	sum := 0
	for _, level := range levels {
		sum += level
	}
	stress, err := srd521.DecodeWishStress(stats)
	if err != nil || stress == nil || !stress.Strained || sum < 1 {
		return ""
	}
	return fmt.Sprintf("The stress of Wish: casting this deals you %dd10 Necrotic damage, and nothing reduces it.", sum)
}
