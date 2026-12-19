package srd521

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"slices"
)

const MajorImageSpell = "major-image"
const SilentImageSpell = "silent-image"
const SilentImageSource = prefix + "spells/silent-image"
const SilentImageMove = "move-silent-image"
const SilentImageObserve = "observe-silent-depiction"
const SilentImageStudy = "study-silent-depiction"
const SilentImageTouch = "interact-silent-depiction"
const SilentImageRulingKey = "srd521_silent_image_ruling"
const SilentImageMoveKey = "srd521_silent_image_move"
const SilentImageMarkKey = "srd521_silent_image_mark"
const SilentImageDiscernedKey = "srd521_silent_image_discerned"

func DepictionSpell(id string) bool { return id == MajorImageSpell || id == SilentImageSpell }
func DepictionMoveChoice(id string) string {
	if id == SilentImageSpell {
		return SilentImageMove
	}
	if id == MajorImageSpell {
		return MajorImageMove
	}
	return ""
}
func DepictionStudyEntry(id string) string {
	if id == SilentImageSpell {
		return SilentImageStudy
	}
	if id == MajorImageSpell {
		return MajorImageStudy
	}
	return ""
}
func DepictionTouchKind(id string) string {
	if id == SilentImageSpell {
		return SilentImageTouch
	}
	if id == MajorImageSpell {
		return MajorImageTouch
	}
	return ""
}
func DepictionRulingKey(id string) string {
	if id == SilentImageSpell {
		return SilentImageRulingKey
	}
	if id == MajorImageSpell {
		return MajorImageRulingKey
	}
	return ""
}
func DepictionMoveKey(id string) string {
	if id == SilentImageSpell {
		return SilentImageMoveKey
	}
	if id == MajorImageSpell {
		return MajorImageMoveKey
	}
	return ""
}
func DepictionMarkKey(id string) string {
	if id == SilentImageSpell {
		return SilentImageMarkKey
	}
	if id == MajorImageSpell {
		return MajorImageMarkKey
	}
	return ""
}
func DepictionDiscernedKey(id string) string {
	if id == SilentImageSpell {
		return SilentImageDiscernedKey
	}
	if id == MajorImageSpell {
		return MajorImageDiscernedKey
	}
	return ""
}
func DepictionInitialSlot(id string, slot int) bool {
	return (id == MajorImageSpell && slot >= 3 && slot <= 9) || (id == SilentImageSpell && slot >= 1 && slot <= 9)
}
func DepictionObserverSpell(kind, entry string) string {
	if kind == SilentImageObserve || kind == SilentImageTouch || (kind == AbilityCheck && entry == SilentImageStudy) {
		return SilentImageSpell
	}
	if kind == MajorImageObserve || kind == MajorImageTouch || (kind == AbilityCheck && entry == MajorImageStudy) {
		return MajorImageSpell
	}
	return ""
}

const MajorImageSource = prefix + "spells/major-image"
const MajorImageObserve = "observe-scene-image"
const MajorImageMove = "move-image"
const MajorImageStudy = "study-scene-depiction"
const MajorImageTouch = "interact-scene-depiction"
const MajorImageMoveKey = "srd521_major_image_move"
const MajorImageDiscernedKey = "srd521_major_image_discerned"
const MajorImageRulingKey = "srd521_major_image_ruling"
const MajorImagePermanentKey = "srd521_major_images_permanent"
const MajorImagePermanentCapacity = 16

const MajorImageMarkKey = "srd521_major_image_mark"
const MajorImageSeconds = 600

// MajorImageRuling is a GM-attested fixed scene point and nonharmful sensory
// depiction. These fields never grant a world creature, object or damage.
type MajorImageRuling struct {
	Scene          uuid.UUID   `json:"scene"`
	Point          string      `json:"point"`
	Distance       *int        `json:"distance_feet"`
	ClearPath      *bool       `json:"clear_path"`
	Visible        *bool       `json:"visible"`
	Kind           string      `json:"kind"`
	Dimensions     []int       `json:"dimensions_feet"`
	Appearance     string      `json:"appearance"`
	Sound          string      `json:"sound"`
	Smell          string      `json:"smell"`
	Temperature    string      `json:"temperature"`
	Observers      []uuid.UUID `json:"observers"`
	TouchObservers []uuid.UUID `json:"touch_observers,omitempty"`
	Spell          string      `json:"spell,omitempty"`
}

func (d MajorImageRuling) SpellID() string {
	if d.Spell == SilentImageSpell {
		return SilentImageSpell
	}
	if d.Spell == "" {
		return MajorImageSpell
	}
	return ""
}
func (d MajorImageRuling) Valid() bool     { return d.valid(true) }
func (d MajorImageRuling) ValidMove() bool { return d.valid(false) }
func (d MajorImageRuling) valid(placement bool) bool {
	spell := d.SpellID()
	limit, cube := 120, 20
	if spell == SilentImageSpell {
		limit, cube = 60, 15
	}
	if !DepictionSpell(spell) || d.Scene == uuid.Nil || !illusionText(d.Point) || d.Distance == nil || *d.Distance < 0 || *d.Distance > limit || d.ClearPath == nil || (placement && !*d.ClearPath) || d.Visible == nil || (placement && spell == MajorImageSpell && !*d.Visible) || !slices.Contains([]string{"object", "creature", "phenomenon"}, d.Kind) || len(d.Dimensions) != 3 || !illusionText(d.Appearance) || len(d.Observers) < 1 || len(d.Observers) > 16 {
		return false
	}
	if spell == SilentImageSpell {
		if d.Sound != "" || d.Smell != "" || d.Temperature != "" {
			return false
		}
	} else if !illusionText(d.Sound) || !illusionText(d.Smell) || !slices.Contains([]string{"cold", "cool", "neutral", "warm", "hot"}, d.Temperature) {
		return false
	}
	for _, v := range d.Dimensions {
		if v < 1 || v > cube {
			return false
		}
	}

	seen := map[uuid.UUID]bool{}
	for _, v := range d.Observers {
		if v == uuid.Nil || seen[v] {
			return false
		}
		seen[v] = true
	}
	seenTouch := map[uuid.UUID]bool{}
	for _, id := range d.TouchObservers {
		if !seen[id] || seenTouch[id] {
			return false
		}
		seenTouch[id] = true
	}
	return true
}

type MajorImageMoveRuling struct {
	Cast            uuid.UUID        `json:"cast_id"`
	FromAction      uuid.UUID        `json:"from_action_id"`
	PriorPoint      string           `json:"prior_point"`
	CurrentDistance *int             `json:"current_distance_feet"`
	Destination     MajorImageRuling `json:"destination"`
}

func (d MajorImageMoveRuling) ValidFor(m MajorImageMark) bool {
	return d.Cast == m.Cast && d.FromAction == m.Action() && d.PriorPoint == m.Ruling.Point && ((m.Ruling.SpellID() == MajorImageSpell && d.CurrentDistance != nil && *d.CurrentDistance >= 0 && *d.CurrentDistance <= 120) || (m.Ruling.SpellID() == SilentImageSpell && (d.CurrentDistance == nil || *d.CurrentDistance >= 0))) && d.Destination.SpellID() == m.Ruling.SpellID() && d.Destination.ValidMove() && d.Destination.Scene == m.Ruling.Scene && d.Destination.Point != m.Ruling.Point && d.Destination.Kind == m.Ruling.Kind && slices.Equal(d.Destination.Dimensions, m.Ruling.Dimensions) && d.Destination.Smell == m.Ruling.Smell && d.Destination.Temperature == m.Ruling.Temperature
}

type MajorImageMark struct {
	Cast         uuid.UUID        `json:"cast_id"`
	Caster       uuid.UUID        `json:"caster_id"`
	Start        int              `json:"started_at"`
	DC           int              `json:"caster_dc"`
	Ruling       MajorImageRuling `json:"ruling"`
	Latest       *uuid.UUID       `json:"latest_action_id,omitempty"`
	OriginDigest string           `json:"origin_digest,omitempty"`
	Slot         int              `json:"slot,omitempty"`
	Choice       string           `json:"choice,omitempty"`
}

func (m MajorImageMark) InitialSlot() int {
	if m.Ruling.SpellID() == SilentImageSpell || m.Permanent() {
		return m.Slot
	}
	return 3
}
func (m MajorImageMark) Permanent() bool {
	return m.Ruling.SpellID() == MajorImageSpell && m.Slot >= 4 && m.Slot <= 9
}
func (m MajorImageMark) End() int {
	if m.Permanent() {
		return 0
	}
	return m.Start + MajorImageSeconds
}

func (m MajorImageMark) Live(c *Concentration, now int) bool {
	ancestry := (m.Latest == nil && m.OriginDigest == "") || (m.Latest != nil && *m.Latest != uuid.Nil && *m.Latest != m.Cast && len(m.OriginDigest) == 64)
	if !ancestry || m.Cast == uuid.Nil || m.Caster == uuid.Nil || m.Start < 0 || now < m.Start || m.DC < 1 || m.DC > 30 ||
		!(m.Latest == nil && m.Ruling.Valid() || m.Latest != nil && m.Ruling.ValidMove()) ||
		!DepictionInitialSlot(m.Ruling.SpellID(), m.InitialSlot()) ||
		(m.Choice != "" && !(m.Choice == CohortMistyVisions && m.Ruling.SpellID() == SilentImageSpell && m.Slot == 1)) {
		return false
	}
	if m.Permanent() {
		return true
	}
	return (m.Ruling.SpellID() != MajorImageSpell || m.Slot == 0) && c != nil && c.ID == m.Cast.String() && c.Spell == m.Ruling.SpellID() &&
		c.StartedAt == m.Start && c.ExpiresAt == m.End() && c.Choice == "" && len(c.RecipientIDs) == 0 &&
		c.RecipientID == "" && !c.Extended && now < c.ExpiresAt
}
func (m MajorImageMark) PerceivedBy(actor uuid.UUID) bool {
	return actor != m.Caster && slices.Contains(m.Ruling.Observers, actor)
}
func (m MajorImageMark) Action() uuid.UUID {
	if m.Latest != nil {
		return *m.Latest
	}
	return m.Cast
}
func (m MajorImageMark) Touchable(actor uuid.UUID) bool {
	return m.PerceivedBy(actor) && slices.Contains(m.Ruling.TouchObservers, actor)
}
func (m MajorImageMark) Digest() string {
	raw, _ := json.Marshal(m)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

type MajorImageCastReceipt struct {
	Cast           uuid.UUID  `json:"cast_id"`
	End            int        `json:"expires_at"`
	UntilDispelled bool       `json:"until_dispelled,omitempty"`
	Digest         string     `json:"digest"`
	Latest         *uuid.UUID `json:"latest_action_id,omitempty"`
	OriginDigest   string     `json:"origin_digest,omitempty"`
}

func CanDismissMajorImage(b *Build, sheet *CharacterSheet, now int) bool {
	return canDismissDepiction(b, sheet, now, MajorImageSpell)
}
func CanDismissSilentImage(b *Build, sheet *CharacterSheet, now int) bool {
	return canDismissDepiction(b, sheet, now, SilentImageSpell)
}
func canDismissDepiction(b *Build, sheet *CharacterSheet, now int, id string) bool {
	if b == nil || (b.Class != "sorcerer" && !(b.Class == "warlock" && id == SilentImageSpell)) || b.Casting == nil || sheet == nil || !IsClassFeatureFixture(sheet) || sheet.HP.Value <= 0 {
		return false
	}
	c := b.Casting.Concentration
	spell, known := CohortSpellByID(id)
	return known && c != nil && c.Spell == id && validMajorImageID(c.ID) && c.StartedAt <= now && now < c.ExpiresAt && c.ExpiresAt-c.StartedAt == MajorImageSeconds && c.Choice == "" && (b.Class == "warlock" || CohortEntitledFor(b, CasterClassLevel(sheet), spell, ""))
}
func DismissMajorImage(b *Build, sheet *CharacterSheet, now int) *EffectReceipt {
	c := b.Casting.Concentration
	r := &EffectReceipt{RulesVersion: "srd-5.2.1", Kind: EndConcentration, Before: c, TimeBefore: now, TimeAfter: now, SlotsBefore: totalCastSlots(sheet), SlotsAfter: totalCastSlots(sheet), HPBefore: sheet.HP.Value, HPAfter: sheet.HP.Value, HitDiceBefore: b.HitDice, HitDiceAfter: b.HitDice, SourceIDs: []string{SourceID(c.Spell), prefix + "rules-glossary/concentration"}, Reason: "The image concentration ended voluntarily; no action or spell slot."}
	b.Casting.Concentration = nil
	return r
}

func validMajorImageID(id string) bool { v, err := uuid.Parse(id); return err == nil && v != uuid.Nil }

type MajorImageDiscerned struct {
	Cast   uuid.UUID `json:"cast_id"`
	Action uuid.UUID `json:"action_id"`
	End    int       `json:"expires_at"`
}
type MajorImageStudyReceipt struct {
	CheckReceipt
	Cast        uuid.UUID `json:"cast_id"`
	Discerned   bool      `json:"discerned"`
	OutcomeText string    `json:"outcome_text"`
}
type MajorImageTouchReceipt struct {
	Cast        uuid.UUID `json:"cast_id"`
	Discerned   bool      `json:"discerned"`
	OutcomeText string    `json:"outcome_text"`
}
