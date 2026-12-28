package game

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// Trusted facts the spell cohort reads. The model can write none of them, and
// every field is explicit: missing, unknown, hidden and foreign-scene rulings
// are never offered.
const (
	// spellTargetKey rules one creature (an NPC's properties or another
	// character's stats) as a spell target of the named casters.
	spellTargetKey        = "srd521_spell_target"
	spellTargetProfile    = "spell-target-v1"
	remainsProfile        = "remains-v1"
	senseProfile          = "sense-v1"
	locateProfile         = "locate-object-v1"
	locateCreatureProfile = "locate-creature-v1"
	mendingProfile        = "mending-v1"
	// spellPointKey, in the caster's stats, rules one point the caster can see
	// and the creatures within 30 feet of it.
	spellPointKey     = "srd521_spell_point"
	spellPointProfile = "sphere-point-v1"
)

// CohortTarget is one server-only offered target of a cohort cast.
type CohortTarget struct {
	ResizeUnwilling bool
	SwordOrigin     bool
	ID              uuid.UUID
	// HearingNPC is a server-only binding of the offered opaque token.
	HearingNPC uuid.UUID `json:"-"`
	// Kind is "self", "character", "creature", "remains", "item", "object",
	// "reduction" or "curse".
	Kind          string
	SphereWilling bool
	// Shape is what Polymorph asks about the creature.
	Shape *ShapeTarget `json:",omitempty"`
	// JumpInvalid records an authoritative refusal that the caster cannot
	// know before spending the slot. Raw binds it to the preview revision.
	JumpInvalid bool `json:"-"`
	// Holder is the character whose reduction, curse or item this is; ID names
	// the thing held and Detail tells it apart.
	Holder   uuid.UUID
	Detail   string
	Name     string
	HP       int
	MaxHP    int
	DexSave  int
	Distance int
	// Raw is the stored row the offer depends on, for the revision.
	Raw       []byte
	UpdatedAt time.Time
	// Cover is the cover an area's origin has against this creature.
	Cover string
	// Defense is a creature's trusted Armor Class and save facts, read only
	// by the spells that need them. Object holds an object's facts.
	Defense         *SpellDefense
	Object          *ObjectFacts
	Body            *srd521.ObjectBody
	OilCoating      *srd521.OilCoating
	Burning         bool
	ScriptDispel    *ScriptDispel
	DispelDepiction *DispelDepiction
	// Instance is the condition instance a Lesser Restoration target names, or
	// the ability whose reductions a Greater Restoration target ends.
	Instance string
	// Summon is the kind of undead a cast that reasserts control would keep.
	Summon string
	// Lost marks a dead creature elsewhere that gets a new body beside the caster.
	Lost bool `json:",omitempty"`
	// Size is the creature's own size, which Enlarge/Reduce changes, or "" when Edda
	// doesn't know it.
	Size string `json:",omitempty"`
	// Leap marks a target that only a leap from an earlier target reaches.
	Leap bool `json:",omitempty"`
	// Shut marks a target that a Wish makes immune to the spell.
	Shut bool `json:",omitempty"`
}

// CohortFinding is one sensed or located fact, disclosed only on confirmation.
type CohortFinding struct {
	ID    uuid.UUID
	Name  string
	Facts SenseFacts
}

// SenseFacts is one trusted ruling for Detect Evil and Good or Detect Poison
// and Disease.
type SenseFacts struct {
	Profile   string      `json:"profile"`
	Actors    []uuid.UUID `json:"actor_ids"`
	Location  uuid.UUID   `json:"location_id"`
	Hidden    *bool       `json:"hidden"`
	Distance  *int        `json:"distance_feet"`
	Direction string      `json:"direction"`
	Barrier   string      `json:"barrier"`
	Sense     string      `json:"sense"`
	Subject   string      `json:"kind"`
}

// LocateFacts is one trusted ruling about where an object is, relative to the
// caster at the ruled scene.
type LocateFacts struct {
	Profile   string      `json:"profile"`
	Actors    []uuid.UUID `json:"actor_ids"`
	Location  uuid.UUID   `json:"location_id"`
	Object    string      `json:"kind"`
	Seen      *bool       `json:"seen_within_30_feet"`
	Distance  *int        `json:"distance_feet"`
	Direction string      `json:"direction"`
	Moving    *bool       `json:"moving"`
	Heading   string      `json:"heading"`
	LeadPath  *bool       `json:"lead_in_path"`
	// Familiar, in a Locate Creature ruling, says the caster knows this
	// creature; DifferentForm says it wears another form, such as Polymorph's.
	Familiar      *bool `json:"familiar"`
	DifferentForm *bool `json:"different_form"`
}

// LocatedObject is one object with its current ruling.
type LocatedObject struct {
	ID    uuid.UUID
	Name  string
	Facts LocateFacts
}

// CohortPlan is the server-only part of a prepared cohort cast.
type CohortPlan struct {
	// Into is the item that takes the spell instead of its effect.
	Into *StoringPlan `json:"-"`
	// HurlTargets are the stat blocks Hurl Through Hell reads on a hit.
	HurlTargets []MartialTarget `json:"-"`
	// KnockOut is the choice to knock the target of a melee spell attack out,
	// and KnockOutTargets are the stat blocks it reads outside an encounter.
	KnockOut        bool            `json:"-"`
	KnockOutTargets []MartialTarget `json:"-"`
	FamiliarTouch   *FamiliarTouchPlan
	MajorImage      *srd521.MajorImageRuling
	Illusion        *srd521.MinorIllusionRuling
	Focus           HeldFocus
	// SpeciesMaterial supplies this cast's unpriced Material component.
	SpeciesMaterial bool
	SurfaceThought  *SurfaceThought
	Spell           srd521.CohortSpell
	Choice          string
	Level           int
	// Slot is the slot level of a Create Undead cast, which sets how many
	// creatures it keeps.
	Slot       int
	MaxTargets int
	Targets    []CohortTarget
	Findings   []CohortFinding
	Objects    []LocatedObject
	Holding    *CoinHolding
	// Scribed is the Spell Scroll that a patch of a Robe of Useful Items becomes.
	Scribed          *srd521.MagicGift
	Message          *MessageState
	WordsPair        *WordsPair
	Bead             *BeadPlan
	Globe            *GlobePlan
	MagicAura        *MagicAuraPlan
	Sending          *SendingState
	Script           *ScriptPlan
	DispelLinks      map[uuid.UUID][]DispelLink
	Ongoing          map[uuid.UUID][]OngoingSpell
	ThoughtAttention *ThoughtAttention
	EvokerPotentSave bool
	MajorImageMove   *MajorImageMovePlan
	DisguiseSelf     *srd521.DisguiseRuling
	Seeming          []SeemingTargetPlan
	DancingLights    *DancingLightsPlan
	MageHand         *MageHandPlan
	// The recipient spends its action, using the concentrating caster's DC.
	DragonBreathDC     int
	DragonBreathCastID string
	// Material is the owned costly component the cast consumes.
	Material            *CohortMaterial
	Lore                *srd521.LegendLoreSubject
	IvoryStrips         []CohortMaterial
	Identify            []IdentifyFinding
	DispelEvil          *DispelEvilPlan
	Scrying             *ScryingPlan
	MagicMouth          *MagicMouthPlan
	InstantSummons      *InstantSummonsPlan
	Glibness            *GlibnessPlan
	Dead                *DeadPlan
	Contact             *ContactPlan
	ProgrammedIllusion  *ProgrammedPlan
	MisleadRuling       *MisleadRuling
	MisleadDouble       *srd521.MisleadDouble
	MisleadOperation    *MisleadOperation
	Clairvoyance        *ClairvoyancePlan
	ArcaneEye           *ArcaneEyePlan
	AlterSelfAppearance *srd521.AlterSelfAppearanceRuling
	ArcaneHand          *HandPlan
	Hallucinatory       *HallucinatoryPlan
	CircleTeleport      *CircleTeleportPlan
	// Area is the ruled area of an area spell, and Teleport Misty Step's
	// destination.
	SunburstOverlap *SunburstOverlap
	// Daylight is a prepared Daylight, or what a live one does to Darkness.
	Daylight *DaylightPlan
	// Geas is the ruled command of a prepared Geas.
	Geas *GeasPlan
	// Curses are the curses a Remove Curse would end on each offered creature.
	// It is never shown.
	Curses map[uuid.UUID]CreatureCurses
	// Immunity is what a Wish for Spell Immunity makes the creatures immune to.
	Immunity *srd521.WishedImmunity
	// Learning is the swap of feats that a Wish for Sudden Learning makes.
	Learning *WishLearning
	// Redo is the roll that a Wish for Roll Redo makes again.
	Redo *WishRedo
	// Form describes the Beast a Polymorph gives, and the creatures it can't turn.
	Form []string
	Area *CohortArea
	// Storm says that a Call Lightning's caster is outdoors in a storm, and Turn is the turn
	// that a spell with srd521.HasTurns comes to.
	Storm bool
	// Choking is whom a dust reaches that is a Dust of Sneezing and Choking in truth.
	Choking *CohortArea
	Turn    int
	// Heat is the metal object of the player's own words that a Heat Metal heats.
	Heat *HeatPlan
	// Struck are the creatures that save at once because a live area moved onto them.
	Struck   []CohortTarget
	Teleport *Teleport
	// Traps are the traps Find Traps senses, disclosed only on confirmation.
	Traps []TrapFinding
	// Weather is the ruled forecast Druidcraft's Weather Sensor shows, and
	// Found the closest Beast or Plant Locate Animals or Plants finds. Both
	// are disclosed only on confirmation.
	Weather string
	Found   *srd521.NatureFind
	// PlantEvents are what Speak with Plants hears.
	PlantEvents []srd521.PlantEvent
	// Speech is the live Speak with Plants a terrain change belongs to.
	Speech *srd521.PlantSpeech
	// Messenger is Animal Messenger's errand or ended journeys.
	Messenger *MessengerPlan
	// Stone is the ruled stone of Meld into Stone.
	Stone *StoneRuling
	// Plants is what Plant Growth's ruling says grows here.
	Plants PlantRuling
	// Chain is the ruling of who stands within 30 feet of whom. A multi-target
	// cast reads it: each later target must be near the first (ChainFromFirst)
	// or near the prior target.
	Chain          map[uuid.UUID][]uuid.UUID
	ChainFromFirst bool
	// Linked marks a spell whose later targets must be linked.
	Linked bool
	// Strikes is how many darts, rays or beams a Magic Missile, Scorching Ray
	// or Eldritch Blast cast
	// makes. A cast names one creature, which takes them all, or one entry for
	// each strike, which may repeat a creature.
	Strikes int
	// Spheres are the lightning spheres of a Ring of Shooting Stars that a Bonus Action
	// sends at creatures.
	Spheres *LightningSpheres
	// Whip is the floating whip of a Feather Token that lashes at a creature.
	Whip *StoryMagic
	// Omen and Answer are the GM's ruled omen and reply Augury and Divination
	// give, disclosed only on confirmation.
	Omen, Answer string
	// Answers are the GM's ruled answers Commune gives, Placement the space
	// Create Food and Water fills and Provisions the Sphere Purify Food and
	// Drink covers.
	Answers    []string
	Placement  *srd521.PlacementRuling
	Provisions *srd521.SphereProvisions
	// RepeatSlot is the slot level a live Vampiric Touch or Sunbeam was cast
	// with, which its repeat uses again.
	RepeatSlot int
	// BreathType is the damage type of a live Dragon's Breath's exhalation.
	BreathType string
	// Metamagic is a Sorcerer's Metamagic on this cast, or nil.
	Metamagic *CohortMetamagic
	// Power is what the Evoker's features do to this cast, or nil.
	Power *CohortPower
	// Item is the owned item the spell is cast from, or nil.
	Item *ItemCast
	// Animates are the objects Animate Objects gives life to.
	Animates []ObjectToAnimate
	// Story is a story spell's casting or later use, or nil.
	Story *StoryPlan
	// Held is what the player suggests, or does to a memory, with the
	// storyteller's answer.
	Held *heldRuling
	// HoldsNobody is set by a confirmation outside a fight whose spell took hold
	// of nobody, so there is nothing to concentrate on.
	HoldsNobody bool
}

// CohortMetamagic is the Metamagic a Sorcerer's cast carries: the priced plan
// and the options with the creatures they name. Seeking and Empowered record,
// during the confirmation, that the option rolled again; each is used once.
type CohortMetamagic struct {
	Plan      *srd521.MetamagicPlan
	Picks     []srd521.MetamagicPick
	Seeking   bool
	Empowered bool
	// Caster is the caster's sheet during the confirmation, for the options
	// that read its Charisma.
	Caster *srd521.CharacterSheet `json:"-"`
}

// Targets are the creatures the option names.
func (m *CohortMetamagic) Targets(option string) []string {
	if m != nil {
		for _, p := range m.Picks {
			if p.Option == option {
				return p.Targets
			}
		}
	}
	return nil
}

// Has reports a chosen option.
func (m *CohortMetamagic) Has(option string) bool {
	return m != nil && srd521.HasMetamagic(m.Picks, option)
}

// Names reports whether the option names the creature.
func (m *CohortMetamagic) Names(option string, id uuid.UUID) bool {
	if m == nil {
		return false
	}
	for _, p := range m.Picks {
		if p.Option == option && slices.Contains(p.Targets, id.String()) {
			return true
		}
	}
	return false
}

// metamagicLabel is an option's printed name: "careful-spell" is Careful Spell.
func metamagicLabel(option string) string {
	words := strings.Split(option, "-")
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// HeightenedHoldTargetReason requests an explicit offered target before confirmation.
const HeightenedHoldTargetReason = "Heightened Spell names one offered Hold creature."

// metamagicBlocked names what the area's creatures leave missing for Careful
// and Heightened Spell, or "".
func metamagicBlocked(m *CohortMetamagic, plan *CohortPlan, sheet *srd521.CharacterSheet, careful, heightened *CarefulRecipients) string {
	// Each creature rolls its own ray and damage, so there is no one roll to
	// roll again.
	if plan.Spell.ID == srd521.PrismaticSpraySpell && m.Has("empowered-spell") {
		return "Empowered Spell is not played with Prismatic Spray: each creature rolls its own ray and damage."
	}
	// Incarnate's client pair is qualified only for a spell with one saving
	// throw, not for ongoing spells where Heightened must persist.
	pair := m.Has("careful-spell") && m.Has("heightened-spell")
	if pair && plan.Spell.ID != srd521.BurningHandsSpell {
		return "This Careful and Heightened combination works only for Burning Hands."
	}
	for _, p := range m.Picks {
		if p.Option != "careful-spell" && p.Option != "heightened-spell" {
			continue
		}
		limit := 1
		if p.Option == "careful-spell" {
			limit = srd521.MetamagicCharismaLimit(sheet)
		}
		label := metamagicLabel(p.Option)
		if p.Option == "heightened-spell" && srd521.IsHoldSpell(plan.Spell.ID) {
			if len(p.Targets) != 1 || !slices.ContainsFunc(plan.Targets, func(t CohortTarget) bool {
				return t.Kind == "creature" && t.ID.String() == p.Targets[0]
			}) {
				return HeightenedHoldTargetReason
			}
			continue
		}
		if len(p.Targets) < 1 || len(p.Targets) > limit {
			return fmt.Sprintf("%s names 1 to %d creatures in the area: %s=<creature id>[,…].", label, limit, p.Option)
		}
		if (p.Option == "careful-spell" || pair) && (careful == nil || slices.ContainsFunc(p.Targets, func(id string) bool {
			return !slices.ContainsFunc(careful.Targets, func(target CarefulRecipient) bool { return target.ID.String() == id })
		})) {
			return label + " names a creature that is not in the spell's area or is not visible."
		}

		if p.Option == "heightened-spell" && (heightened == nil || !slices.ContainsFunc(heightened.Targets, func(t CarefulRecipient) bool {
			return t.ID.String() == p.Targets[0]
		})) {
			return "Heightened Spell names a creature that is not in the spell's area or is not visible."
		}
		for i, id := range p.Targets {
			if plan.Area == nil || slices.Contains(p.Targets[:i], id) || !slices.ContainsFunc(plan.Area.Creatures, func(t CohortTarget) bool { return t.ID.String() == id }) {
				return label + " names a creature that is not in the spell's area."
			}
		}
	}
	return ""
}

// metamagicOptions words the Metamagic for the preview.
func metamagicOptions(m *CohortMetamagic) []string {
	var charges []string
	upfront := 0
	for _, c := range m.Plan.Charges {
		if c.Option == "seeking-spell" {
			continue
		}
		charges = append(charges, fmt.Sprintf("%s (%d)", metamagicLabel(c.Option), c.Points))
		upfront += c.Points
	}
	var out []string
	if len(charges) > 0 {
		out = append(out, fmt.Sprintf("Metamagic: %s; %d Sorcery Points, %d left.", strings.Join(charges, ", "), upfront, m.Plan.PointsBefore-upfront))
	}
	if m.Plan.Transmutation != nil {
		out = append(out, fmt.Sprintf("Transmuted Spell: changes %s damage to %s only.", m.Plan.Transmutation.From, m.Plan.Transmutation.To))
	}
	if m.Has("seeking-spell") {
		out = append(out, fmt.Sprintf("Seeking Spell: if the attack roll misses, replace the originally counted d20 with the new roll, retaining any other die and modifiers (%d Sorcery Points).", m.Plan.Cost("seeking-spell")))
	}
	if m.Plan.Waived != "" {
		out = append(out, "Arcane Apotheosis waives "+metamagicLabel(m.Plan.Waived)+" once on this turn.")
	}
	if m.Has("quickened-spell") {
		out = append(out, "Quickened Spell: cast as a Bonus Action; you can't cast another level 1 or higher spell this turn.")
	}
	return out
}

// CohortMaterial is one owned item recorded as a costly component.
type CohortMaterial struct {
	ID       uuid.UUID
	Quantity int
	ValueGP  int
	// Waived says the casting needs no Material component: nothing is held and
	// nothing is consumed.
	Waived bool `json:",omitempty"`
}

// Worth reports a component that is waived or recorded at minGP or more.
func (m *CohortMaterial) Worth(minGP int) bool {
	return m != nil && (m.Waived || m.ValueGP >= minGP)
}

// readCostlyItem returns the caster's least valuable item recorded as the
// component and worth at least minGP, or nil.
func readCostlyItem(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, id string, minGP int, lock bool) (*CohortMaterial, error) {
	all, err := readCostlyItems(ctx, database, campaign, actor, id, minGP, lock)
	if err != nil || len(all) == 0 {
		return nil, err
	}
	return &all[0], nil
}

// readCostlyItems returns the caster's items recorded as the component and
// worth at least minGP, the least valuable first. An item on the equipment list,
// as Holy Water is, is worth its listed price; no other name is a price.
func readCostlyItems(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, id string, minGP int, lock bool) ([]CohortMaterial, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	identity, listed := srd521.EquipmentIdentityForSlug(id), 0
	if listing, err := srd521.EquipmentListingFor(identity); err == nil {
		listed = int(listing.PriceCP / srd521.GoldValueCP)
	}
	rows, err := database.Query(ctx, `SELECT id,quantity,COALESCE(properties->'value_gp',to_jsonb($5::int)) FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND (properties->>'srd521_id'=$3 OR properties->>'srd521_item'=$4) ORDER BY id`+locking, campaign, actor, id, identity, listed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CohortMaterial
	for rows.Next() {
		var m CohortMaterial
		var raw []byte
		if err := rows.Scan(&m.ID, &m.Quantity, &raw); err != nil {
			return nil, err
		}
		if json.Unmarshal(raw, &m.ValueGP) == nil && m.ValueGP >= minGP {
			out = append(out, m)
		}
	}
	slices.SortStableFunc(out, func(a, b CohortMaterial) int { return a.ValueGP - b.ValueGP })
	return out, rows.Err()
}

// spellPoint returns the creatures within 30 feet of the caster's ruled point:
// one the caster can see, within 60 feet, in the current scene.
func spellPoint(stats []byte, location *uuid.UUID) []uuid.UUID {
	var stored map[string]json.RawMessage
	var f struct {
		Profile   string      `json:"profile"`
		Location  uuid.UUID   `json:"location_id"`
		Hidden    *bool       `json:"hidden"`
		Distance  *int        `json:"distance_feet"`
		Sight     *bool       `json:"line_of_sight"`
		Creatures []uuid.UUID `json:"creature_ids"`
	}
	if json.Unmarshal(stats, &stored) != nil || !exactFields(stored[spellPointKey], "profile", "location_id", "hidden", "distance_feet", "line_of_sight", "creature_ids") || json.Unmarshal(stored[spellPointKey], &f) != nil {
		return nil
	}
	if f.Profile != spellPointProfile || location == nil || f.Location != *location || f.Hidden == nil || *f.Hidden || f.Sight == nil || !*f.Sight || f.Distance == nil || *f.Distance < 0 || *f.Distance > 60 {
		return nil
	}
	return f.Creatures
}

// IsCohortBuild reports a stored spell cohort caster.
func IsCohortBuild(stats []byte) bool {
	var envelope struct {
		Build struct {
			Casting struct {
				Cohort json.RawMessage `json:"spell_cohort"`
			} `json:"casting"`
		} `json:"srd521"`
	}
	return json.Unmarshal(stats, &envelope) == nil && len(envelope.Build.Casting.Cohort) > 0 && string(envelope.Build.Casting.Cohort) != "null"
}

// castsFromItems reports a stored character that can cast a spell an item
// holds, also one with no spells of its own.
func castsFromItems(stats []byte) bool {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	return json.Unmarshal(stats, &envelope) == nil && srd521.CastsFromItems(&envelope.Build)
}

// IsCohortCast reports a spell cast the spell cohort path prepared.
func (s *StoredAction) IsCohortCast() bool { return s != nil && s.Cohort != nil }

// usesItemPower reports a use of an item's own power, which casts no spell.
func (s *StoredAction) usesItemPower() bool {
	return s.IsCohortCast() && srd521.IsItemPower(s.Cohort.Spell.ID)
}

// LeveledCastAttempt uses the prepared source, never the requested slot.
// Legacy encounter spells all go through SpendSpell. Follow-ups reuse a cast.
func (s *StoredAction) LeveledCastAttempt(intent ActionIntent) bool {
	if intent.Kind == srd521.SpellCast {
		if s.Cohort == nil {
			return !IsLightIntent(intent) || s.Scroll != nil && s.Scroll.Casting.Wish
		}
		return (s.Cohort.Spell.Level > 0 || s.Cohort.Spell.Wished) && !srd521.FollowUp(s.Cohort.Choice)
	}
	if intent.Kind != srd521.ItemUse || s.Item == nil {
		return false
	}
	return s.Item.MissileLevel > 0 || s.Item.Record.ID == srd521.RingOfJumpingID
}

// CastLevels are the levels of the spells that this action casts: none for a cantrip, for a
// later use of a live spell, for an item's own power and for a spell that a Contingency
// releases. A Glyph of Warding and a Contingency cast the spell that they hold as well.
func (s *StoredAction) CastLevels(intent ActionIntent) []int {
	switch {
	case !s.LeveledCastAttempt(intent) || s.usesItemPower():
		return nil
	case intent.Kind == srd521.ItemUse:
		return []int{max(1, s.Item.MissileLevel)}
	case s.Cohort == nil:
		return []int{itemCastLevel(s.Scroll, intent.SlotLevel)}
	}
	c := s.Cohort
	if c.Choice == srd521.CohortRepeat || c.Choice == srd521.FlameAttack || c.Item != nil && c.Item.Casting.Contingent {
		return nil
	}
	levels := []int{max(itemCastLevel(c.Item, intent.SlotLevel), c.Spell.Level)}
	if c.Story != nil && c.Story.Ruling != nil && c.Story.Ruling.Ward.StoredSlot > 0 {
		levels = append(levels, c.Story.Ruling.Ward.StoredSlot)
	}
	return levels
}

// itemCastLevel is the level of a spell cast from an item, or from this slot without one.
// A Wish is a level 9 spell, whatever it duplicates.
func itemCastLevel(item *ItemCast, slot int) int {
	switch {
	case item == nil:
		return max(1, slot)
	case item.Casting.Wish:
		return srd521.WishLevel
	}
	return item.Casting.Level
}

// SpendCast takes a cast's casting time, and its one spell slot of the turn,
// from the encounter budget. A cohort cantrip takes no slot.
func (s *StoredAction) SpendCast(encounter *combat.Encounter, actor uuid.UUID, intent ActionIntent) error {
	// A Rage allows no spellcasting: this is the one validation boundary every
	// preview and confirmation of a cast passes.
	if s.IsCohortCast() && (s.Cohort.Choice == srd521.MisleadReview || s.Cohort.Choice == srd521.MisleadSense) {
		return nil
	}
	if s.IsCohortCast() && s.Cohort.Spell.ID == srd521.IllusoryScriptSpell && s.Cohort.Choice == srd521.ScriptDismiss {
		if encounter.Active().ID != actor || !encounter.Active().Player {
			return errors.New("Wait for the active actor's turn.")
		}
		if encounter.Active().IsIncapacitated() {
			return errors.New("You cannot dismiss while Incapacitated.")
		}
		return nil // Dismissal ends the caster's existing script; it is not a cast.
	}
	if s.IsCohortCast() && s.Cohort.Spell.ID+":"+s.Cohort.Choice == setsOffHeld {
		return spendHeld(encounter, actor)
	}
	if s.IsCohortCast() && srd521.StoryUse(s.Cohort.Choice) {
		return spendStoryUse(encounter, actor, s.Cohort)
	}
	if reason := encounter.RageCastReason(); reason != "" && !s.usesItemPower() {
		return errors.New(reason)
	}
	if s.Scroll.slotted() {
		return encounter.SpendSpell(actor, false)
	}
	if IsLightIntent(intent) && (s.Scroll == nil || !s.Scroll.Casting.Quick) {
		return encounter.Spend(actor, intent.Kind)
	}
	if s.Scroll != nil {
		if s.Scroll.Casting.Quick || s.Scroll.Casting.Time == srd521.CastingBonusAction {
			return encounter.Spend(actor, srd521.ConsumableUse)
		}
		return encounter.Spend(actor, intent.Kind)
	}
	if !s.IsCohortCast() {
		return encounter.SpendSpell(actor, intent.EntryID == "shield-of-faith")
	}
	// The steed's Bonus Action is its own: you only choose it on your turn.
	if s.Cohort.Choice == srd521.CohortSteedBonus {
		if encounter.Active().ID != actor || encounter.Active().IsIncapacitated() {
			return errors.New("command refused: you direct your steed on your turn, while you are not Incapacitated")
		}
		return nil
	}
	if s.Cohort.Spell.ID == srd521.WardingBondSpell && s.Cohort.Choice == srd521.CohortEnd {
		if encounter.Active().ID != actor || !encounter.Active().Player {
			return errors.New("Wait for the active actor's turn.")
		}
		if encounter.Active().IsIncapacitated() {
			return errors.New("You cannot dismiss Warding Bond while Incapacitated.")
		}
		return nil // Ends an existing cast; does not spend any encounter resource.
	}
	if s.Cohort.Choice == srd521.ScryingObserve || s.Cohort.Choice == srd521.ClairvoyancePerceive || s.Cohort.Choice == srd521.MagicMouthTrigger || s.Cohort.Choice == srd521.GeasDisobeyed || contactQuestionTarget(s, actor) || deadFollowUpTarget(s) || glibnessFollowUpTarget(s, actor) {
		return nil
	}
	// A command to a dominated creature takes no action; the commanded Reaction
	// is spent where the blow is struck.
	if srd521.DominateOrder(s.Cohort.Choice) {
		if encounter.Active().ID != actor || !encounter.Active().Player || encounter.Active().IsIncapacitated() {
			return errors.New("command refused: you give commands on your turn, while you are not Incapacitated")
		}
		return nil
	}
	// Asking plants to part or tangle costs nothing, on the caster's turn.
	if srd521.PlantTerrainChoice(s.Cohort.Choice) {
		if encounter.Active().ID != actor || encounter.Active().IsIncapacitated() {
			return errors.New("command refused: you speak to plants on your turn, while you are not Incapacitated")
		}
		return nil
	}
	// Making the bead explode ends your own spell, on your turn. Whoever touches
	// it does so with its own movement or turn.
	if s.Cohort.Choice == srd521.BeadExplode {
		if encounter.Active().ID != actor || encounter.Active().IsIncapacitated() {
			return errors.New("command refused: you end the spell on your turn, while you are not Incapacitated")
		}
		return nil
	}
	// Of what its caster does with a held Freezing Sphere, only throwing it takes an action.
	// An ally throws it on its own turn.
	if srd521.GlobeUse(s.Cohort.Choice) && (s.Cohort.Choice != srd521.ThrowGlobe || s.Cohort.Globe != nil && s.Cohort.Globe.Ordered) {
		if encounter.Active().ID != actor || encounter.Active().IsIncapacitated() {
			return errors.New("command refused: you handle the globe on your turn, while you are not Incapacitated")
		}
		return nil
	}
	// Leaving stone is 5 feet of movement; being thrown out of it costs nothing.
	if s.Cohort.Choice == srd521.MeldLeave {
		if encounter.Active().ID != actor || encounter.Budget.Movement < srd521.MeldExitFeet {
			return errors.New("command refused: leaving the stone takes 5 feet of movement on your turn")
		}
		encounter.Budget.Movement -= srd521.MeldExitFeet
		return nil
	}
	if s.Cohort.Choice == srd521.MeldExpelled {
		return nil
	}
	// Sensing again costs nothing, on the caster's turn. Detect Thoughts takes a Magic
	// action for it.
	if s.Cohort.Choice == srd521.CohortSense && s.Cohort.Story != nil && s.Cohort.Spell.ID != srd521.DetectThoughtsSpell {
		if encounter.Active().ID != actor || encounter.Active().IsIncapacitated() {
			return errors.New("command refused: you use your senses on your turn, while you are not Incapacitated")
		}
		return nil
	}
	// A strong wind disperses a cloud on its own; the caster spends nothing.
	if s.Cohort.Choice == srd521.CohortDisperse || srd521.ConjuredChoice(s.Cohort.Choice) || s.Cohort.Choice == srd521.BeadTouch || s.Cohort.Choice == srd521.MessageReadReply || s.Cohort.Choice == srd521.MessageDismiss {
		return nil
	}
	// A pillar of light or a spectral pack goes along with its caster's own movement.
	if move, _ := srd521.AreaMoveOf(s.Cohort.Spell.ID); srd521.MovesArea(s.Cohort.Choice) && move.Casting == "" {
		if encounter.Active().ID != actor || encounter.Budget.Moved == 0 {
			return errors.New("command refused: you can " + move.Does + " when you move on your turn")
		}
		return nil
	}
	// The damage type of Conjure Minor Elementals is chosen as part of an attack.
	if _, elementals := srd521.ElementalStrike(s.Cohort.Choice); elementals {
		return nil
	}
	// Letting go of a Flame Blade takes no action.
	if s.Cohort.Choice == srd521.CohortRelease {
		return nil
	}
	if s.Cohort.Spell.ID == srd521.ShootingStarsPower {
		if encounter.Budget.Motes > 0 && encounter.Active().ID == actor && !encounter.Active().IsIncapacitated() {
			encounter.Budget.Motes--
			return nil
		}
		err := encounter.Spend(actor, intent.Kind)
		if err == nil {
			encounter.Budget.Motes = srd521.MotesPerAction - 1
		}
		return err
	}
	// What an item does takes what the item says.
	if takes, _, _, ok := srd521.PowerUse(s.Cohort.Spell.ID, s.Cohort.Choice); ok || s.Cohort.Spell.NoAction {
		switch takes {
		case "":
			if encounter.Active().ID != actor || encounter.Active().IsIncapacitated() {
				return errors.New("command refused: you do that on your turn, while you are not Incapacitated")
			}
			return nil
		case srd521.EndsWithBonus:
			return encounter.Spend(actor, srd521.ConsumableUse)
		}
		return encounter.Spend(actor, intent.Kind)
	}
	if s.Cohort.Metamagic.Has("quickened-spell") {
		encounter.Budget.Quickened = true
	}
	if srd521.UsedLater(s.Cohort.Spell.ID) && s.Cohort.Choice != srd521.CohortRepeat {
		encounter.Budget.LaterUse = s.Cohort.Spell.ID
	}
	bonus := s.Cohort.Spell.CastingFor(s.Cohort.Choice) == srd521.CastingBonusAction
	switch {
	// Paladin's Smite and an item spend no slot, so they leave the turn's one
	// slotted spell. The caster's own Wish spends one, whatever it duplicates.
	case s.Cohort.Item.slotted() || intent.SlotLevel > 0 && s.Cohort.Choice != srd521.CohortPaladinSmite && s.Cohort.Item == nil:
		return encounter.SpendSpell(actor, bonus)
	case bonus:
		return encounter.Spend(actor, srd521.ConsumableUse)
	}
	return encounter.Spend(actor, intent.Kind)
}

// Select validates the explicit targets against this preparation: one offered
// target, or one to MaxTargets distinct offered targets.
func (p *CohortPlan) Select(single uuid.UUID, several []uuid.UUID) ([]CohortTarget, bool) {
	ids := several
	if p.MaxTargets <= 1 {
		if len(several) != 0 {
			return nil, false
		}
		ids = []uuid.UUID{single}
	} else if single != uuid.Nil {
		return nil, false
	}
	if len(ids) < 1 || len(ids) > max(1, p.MaxTargets) {
		return nil, false
	}
	if p.Spheres != nil && len(ids) > 1 {
		return p.offeredTargets(ids)
	}
	if p.Strikes > 0 {
		return p.selectStrikes(ids)
	}
	for i := 1; p.Linked && i < len(ids); i++ {
		from := ids[i-1]
		if p.ChainFromFirst {
			from = ids[0]
		}
		if !slices.Contains(p.Chain[from], ids[i]) {
			return nil, false
		}
	}
	out := make([]CohortTarget, 0, len(ids))
	for i, id := range ids {
		index := slices.IndexFunc(p.Targets, func(t CohortTarget) bool { return t.ID == id })
		if index < 0 || slices.Contains(ids[:i], id) || i == 0 && p.Targets[index].Leap {
			return nil, false
		}
		out = append(out, p.Targets[index])
	}
	if p.Metamagic.Has("heightened-spell") && srd521.IsHoldSpell(p.Spell.ID) &&
		!slices.ContainsFunc(out, func(t CohortTarget) bool { return p.Metamagic.Names("heightened-spell", t.ID) }) {
		return nil, false
	}
	if p.Spell.ID == srd521.CreateUndeadSpell && p.Choice == srd521.CohortReassert {
		kinds := make([]string, len(out))
		for i, t := range out {
			kinds[i] = t.Summon
		}
		if !srd521.CreateUndeadReasserts(kinds, p.Slot) {
			return nil, false
		}
	}
	if p.Spell.ID == srd521.DispelMagicLow && p.dispelRefused(out[0].ID) != "" {
		return nil, false
	}
	// Improved Blessed Strikes for another creature: the cantrip's target,
	// then one character that gets the Temporary Hit Points.
	if p.Choice == srd521.CohortPotentAlly && (len(out) != 2 || out[0].Kind != "creature" || out[1].Kind != "character") {
		return nil, false
	}
	return out, true
}

// selectStrikes validates the strikes of a Magic Missile or Scorching Ray: one
// creature that takes every strike, or exactly one entry for each strike. An
// entry may repeat a creature; it is a creature the preparation offered.
func (p *CohortPlan) selectStrikes(ids []uuid.UUID) ([]CohortTarget, bool) {
	if len(ids) == 1 {
		ids = slices.Repeat(ids, p.Strikes)
	}
	if len(ids) != p.Strikes {
		return nil, false
	}
	return p.offeredTargets(ids)
}

// offeredTargets are the creatures that the preparation offered with these IDs, one for each.
func (p *CohortPlan) offeredTargets(ids []uuid.UUID) ([]CohortTarget, bool) {
	out := make([]CohortTarget, 0, len(ids))
	for _, id := range ids {
		index := slices.IndexFunc(p.Targets, func(t CohortTarget) bool { return t.ID == id })
		if index < 0 {
			return nil, false
		}
		out = append(out, p.Targets[index])
	}
	return out, true
}

type spellTargetFacts struct {
	Profile  string      `json:"profile"`
	Actors   []uuid.UUID `json:"actor_ids"`
	Location uuid.UUID   `json:"location_id"`
	Hidden   *bool       `json:"hidden"`
	Distance *int        `json:"distance_feet"`
	Sight    *bool       `json:"line_of_sight"`
	Cover    string      `json:"cover"`
	Willing  *bool       `json:"willing"`
	MaxHP    int         `json:"max_hp"`
	DexSave  int         `json:"dexterity_save_modifier"`
}

var spellTargetKeys = []string{"profile", "actor_ids", "location_id", "hidden", "distance_feet", "line_of_sight", "cover", "willing"}

// parseSpellTarget reads one exact ruling. A creature's ruling also states its
// Hit Point maximum and Dexterity saving throw modifier.
func parseSpellTarget(raw []byte, caster uuid.UUID, location *uuid.UUID, creature bool) (spellTargetFacts, bool) {
	var f spellTargetFacts
	keys := spellTargetKeys
	if creature {
		keys = append(slices.Clone(keys), "max_hp", "dexterity_save_modifier")
	}
	if !exactFields(raw, keys...) || json.Unmarshal(raw, &f) != nil || f.Profile != spellTargetProfile || f.Hidden == nil || *f.Hidden || f.Sight == nil || f.Willing == nil || f.Distance == nil || location == nil || f.Location != *location || !slices.Contains(f.Actors, caster) {
		return f, false
	}
	if (combat.Space{DistanceFeet: f.Distance, LineOfSight: f.Sight, Cover: f.Cover}).Validate() != nil || (creature && (f.MaxHP < 1 || f.DexSave < -10 || f.DexSave > 20)) {
		return f, false
	}
	return f, true
}

// cohortNeeds is what a spell requires of an offered creature.
type cohortNeeds struct {
	rangeFeet        int
	visible, willing bool
	jump             bool
	// anywhere skips the caster's range, sight and cover: an area ruled around
	// a point decides membership instead.
	anywhere bool
}

func (n cohortNeeds) allows(f spellTargetFacts) bool {
	return n.anywhere || *f.Distance <= n.rangeFeet && f.Cover != "total" && (!n.visible || *f.Sight) && (!n.willing || *f.Willing)
}

// readCohortCharacters offers the campaign owner's other active characters in
// the caster's scene whose ruling names this caster.
func readCohortCharacters(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, needs cohortNeeds, lock bool) ([]CohortTarget, error) {
	if look, ok := ctx.Value(companyLookKey{}).(*companyLook); ok {
		look.party = true
	}
	if pc.CurrentLocationID == nil {
		return nil, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,name,hp,max_hp,updated_at,stats FROM player_characters WHERE campaign_id=$1 AND current_location_id=$2 AND id<>$3 AND user_id=$4 AND status='active' AND stats ? '`+spellTargetKey+`' ORDER BY id`+locking, campaign.ID, *pc.CurrentLocationID, pc.ID, campaign.CreatedBy)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CohortTarget
	for rows.Next() {
		t := CohortTarget{Kind: "character"}
		if err := rows.Scan(&t.ID, &t.Name, &t.HP, &t.MaxHP, &t.UpdatedAt, &t.Raw); err != nil {
			return nil, err
		}
		var stored map[string]json.RawMessage
		if json.Unmarshal(t.Raw, &stored) != nil {
			continue
		}
		raw := stored[spellTargetKey]
		f, ok := parseSpellTarget(raw, pc.ID, pc.CurrentLocationID, false)
		if !ok && needs.jump {
			f, t.JumpInvalid, ok = privateJumpTarget(raw, pc.ID, pc.CurrentLocationID)
		}
		if !ok || !needs.allows(f) {
			continue
		}
		t.Distance, t.Cover = *f.Distance, f.Cover
		out = append(out, t)
	}
	return out, rows.Err()
}

// readCohortCreatures offers living, already encountered creatures in the
// caster's scene whose ruling names this caster.
func readCohortCreatures(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, needs cohortNeeds, lock bool) ([]CohortTarget, error) {
	looksForCreatures(ctx)
	if pc.CurrentLocationID == nil {
		return nil, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE OF n"
	}
	ruled, err := readRuledSpellFacts(ctx, database, campaign.ID, pc.ID)
	if err != nil {
		return nil, err
	}
	joined := []uuid.UUID{}
	for id := range ruled {
		joined = append(joined, id)
	}
	// A creature the owner ruled into the active encounter, or into the caster's
	// company, needs no ruling of its own.
	rows, err := database.Query(ctx, `SELECT n.id,n.name,COALESCE(n.hp,0),n.updated_at,n.properties->'`+spellTargetKey+`',n.properties->'`+srd521.HPMaxReductionsKey+`' FROM npcs n WHERE n.campaign_id=$1 AND n.location_id=$2 AND n.alive AND n.hp>0 AND (n.id=ANY($3) OR n.properties ? '`+spellTargetKey+`' AND EXISTS(SELECT 1 FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved))) ORDER BY n.id`+locking, campaign.ID, *pc.CurrentLocationID, joined)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CohortTarget
	for rows.Next() {
		t := CohortTarget{Kind: "creature"}
		var reduced []byte
		if err := rows.Scan(&t.ID, &t.Name, &t.HP, &t.UpdatedAt, &t.Raw, &reduced); err != nil {
			return nil, err
		}
		if len(t.Raw) == 0 {
			t.Raw = ruled[t.ID].target
		}
		f, ok := parseSpellTarget(t.Raw, pc.ID, pc.CurrentLocationID, true)
		if !ok || !needs.allows(f) || f.MaxHP < t.HP {
			continue
		}
		t.Distance, t.MaxHP, t.DexSave, t.Cover = *f.Distance, f.MaxHP, f.DexSave, f.Cover
		// Harm's reductions lower the ruled maximum; a creature's maximum
		// never falls below 1.
		var reductions []srd521.HPMaxReduction
		if json.Unmarshal(reduced, &reductions) == nil {
			for _, r := range reductions {
				t.MaxHP = max(1, t.MaxHP-r.Amount)
			}
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// readCohortRemains offers known remains within rangeFeet: touch for most
// spells.
func readCohortRemains(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, rangeFeet int, lock bool) ([]CohortTarget, error) {
	if pc.CurrentLocationID == nil {
		return nil, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE OF n"
	}
	rows, err := database.Query(ctx, `SELECT n.id,n.name,n.updated_at,n.properties FROM npcs n WHERE n.campaign_id=$1 AND n.location_id=$2 AND NOT n.alive AND n.properties ? '`+remainsKey+`' AND `+knownCreature+` ORDER BY n.id`+locking, campaign.ID, *pc.CurrentLocationID, pc.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CohortTarget
	for rows.Next() {
		t := CohortTarget{Kind: "remains"}
		if err := rows.Scan(&t.ID, &t.Name, &t.UpdatedAt, &t.Raw); err != nil {
			return nil, err
		}
		var stored map[string]json.RawMessage
		if json.Unmarshal(t.Raw, &stored) != nil {
			continue
		}
		space, ok := recipientSpace(stored["srd521_remains"], remainsProfile, pc.ID, pc.CurrentLocationID, rangeFeet)
		if !ok {
			continue
		}
		t.Distance, t.Cover = *space.DistanceFeet, space.Cover
		out = append(out, t)
	}
	return out, rows.Err()
}

// readCohortItems offers items of the caster, or of a character the caster can
// touch, that match where. The condition is a constant of this package.
func readCohortItems(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, where string, holders []CohortTarget, lock bool) ([]CohortTarget, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	owners := []uuid.UUID{pc.ID}
	names := map[uuid.UUID]string{pc.ID: pc.Name}
	for _, h := range holders {
		owners = append(owners, h.ID)
		names[h.ID] = h.Name
	}
	rows, err := database.Query(ctx, `SELECT id,name,player_character_id,updated_at,properties FROM items WHERE campaign_id=$1 AND player_character_id=ANY($2) AND quantity=1 AND `+where+` ORDER BY id`+locking, campaign.ID, owners)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CohortTarget
	for rows.Next() {
		t := CohortTarget{Kind: "item"}
		var owner uuid.UUID
		if err := rows.Scan(&t.ID, &t.Name, &owner, &t.UpdatedAt, &t.Raw); err != nil {
			return nil, err
		}
		t.Name += " (carried by " + names[owner] + ")"
		t.Holder = owner
		out = append(out, t)
	}
	return out, rows.Err()
}

// MendingDamage reports an item's trusted ruling of exactly one break or tear
// no larger than one foot in any dimension.
func MendingDamage(properties []byte) bool {
	var stored map[string]json.RawMessage
	var f struct {
		Profile    string    `json:"profile"`
		Damage     string    `json:"damage"`
		Count      int       `json:"count"`
		Dimensions []float64 `json:"dimensions_inches"`
	}
	if json.Unmarshal(properties, &stored) != nil || !exactFields(stored["srd521_damage"], "profile", "damage", "count", "dimensions_inches") || json.Unmarshal(stored["srd521_damage"], &f) != nil {
		return false
	}
	if f.Profile != mendingProfile || (f.Damage != "break" && f.Damage != "tear") || f.Count != 1 || len(f.Dimensions) != 3 {
		return false
	}
	return !slices.ContainsFunc(f.Dimensions, func(d float64) bool { return d < 0 || d > srd521.MendingMaxInches })
}

// MagicWeaponEffect is a live Magic Weapon saved on a weapon's properties.
type MagicWeaponEffect struct {
	CastID    string    `json:"cast_id"`
	CasterID  uuid.UUID `json:"caster_id"`
	Bonus     int       `json:"bonus"`
	StartedAt int       `json:"started_at"`
	ExpiresAt int       `json:"expires_at"`
	Extended  bool      `json:"extended,omitempty"`
}

// MagicWeaponBonus is the bonus of a weapon's live Magic Weapon, or 0.
func MagicWeaponBonus(properties []byte, now int) int {
	var stored struct {
		Effect *MagicWeaponEffect `json:"srd521_magic_weapon"`
	}
	if json.Unmarshal(properties, &stored) != nil || stored.Effect == nil || stored.Effect.Bonus < 1 || stored.Effect.Bonus > 3 || stored.Effect.StartedAt > now || stored.Effect.ExpiresAt <= now {
		return 0
	}
	duration := srd521.MagicWeaponDurationSeconds
	if stored.Effect.Extended {
		duration = srd521.ExtendedOwnedSpellDuration(srd521.MagicWeaponSpell)
	}
	if stored.Effect.ExpiresAt-stored.Effect.StartedAt != duration {
		return 0
	}
	return stored.Effect.Bonus
}

// ownedComponents counts the priced components a character has that are worth minGP
// or more, such as the platinum rings of a Warding Bond: Edda has no slot for an
// ordinary ring, so whoever has one wears it. A name or a focus is not a price.
func ownedComponents(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, id string, minGP int, lock bool) (int, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT quantity,properties->'value_gp' FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND properties->>'srd521_id'=$3 ORDER BY id`+locking, campaign, actor, id)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	owned := 0
	for rows.Next() {
		var quantity, value int
		var raw []byte
		if err := rows.Scan(&quantity, &raw); err != nil {
			return 0, err
		}
		if json.Unmarshal(raw, &value) == nil && value >= minGP {
			owned += quantity
		}
	}
	return owned, rows.Err()
}

var compassDirections = []string{"north", "northeast", "east", "southeast", "south", "southwest", "west", "northwest", "up", "down"}

// creatureTypes are the types Detect Evil and Good senses.
var creatureTypes = []string{"aberration", "celestial", "elemental", "fey", "fiend", "undead"}

// readCopper finds the Copper Piece that Detect Thoughts needs and doesn't use up.
func (p *CohortPlan) readCopper(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, lock bool) (string, error) {
	if p.Item != nil {
		return "", nil
	}
	holding, reason, err := ReadCoinHolding(ctx, database, campaign, actor, lock)
	if err != nil {
		return "", err
	}
	p.Holding = holding
	if value, err := holdingValue(holding); reason != "" || err != nil || value < 1 {
		return "Detect Thoughts needs a Copper Piece in your recorded coins; it is not used up.", nil
	}
	return "", nil
}

// readSupplies finds the coins for what an item's own work uses up, such as the making of a
// golem.
func (p *CohortPlan) readSupplies(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, lock bool) (string, error) {
	holding, reason, err := ReadCoinHolding(ctx, database, campaign, actor, lock)
	if err != nil {
		return "", err
	}
	p.Holding = holding
	price := int64(p.Item.Casting.GP) * srd521.GoldValueCP
	if value, err := holdingValue(holding); reason != "" || err != nil || value < price {
		return "The supplies cost " + srd521.FormatCoinValue(price) + ", more than your recorded coins are worth.", nil
	}
	return "", nil
}

// holdingValue is the recorded coins' worth in Copper Pieces; nil is nothing.
func holdingValue(h *CoinHolding) (int64, error) {
	if h == nil {
		return 0, nil
	}
	return h.Coins.ValueCP()
}

// SenseAllows reports whether a ruling is something the spell senses within 30
// feet through an open path. Alignment is never a fact it reads.
func SenseAllows(spell string, f SenseFacts) bool {
	if f.Distance == nil || *f.Distance < 0 || *f.Distance > 30 || !slices.Contains(compassDirections, f.Direction) {
		return false
	}
	// Sense Thoughts reads its own barrier forms and senses only creatures
	// with thoughts to sense; the other senses need an open path.
	if spell == srd521.DetectThoughtsSpell {
		return f.Sense == srd521.ThoughtsSense && srd521.ThoughtsSensed(f.Subject, *f.Distance, f.Barrier)
	}
	if f.Barrier != "none" {
		return false
	}
	switch spell {
	case srd521.DetectEvilGoodSpell:
		return (f.Sense == "creature-type" && slices.Contains(creatureTypes, f.Subject)) || (f.Sense == "hallow" && f.Subject == "")
	case srd521.DetectPoisonSpell:
		return (f.Sense == "poison" || f.Sense == "poisonous-creature" || f.Sense == "magical-contagion") && strings.TrimSpace(f.Subject) != ""
	}
	return false
}

func readSenseFindings(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, spell string, lock bool) ([]CohortFinding, error) {
	out := []CohortFinding{}
	if pc.CurrentLocationID == nil {
		return out, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE OF n"
	}
	now, err := ReadSpellClock(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	rows, err := database.Query(ctx, `SELECT n.id,n.name,n.properties->'srd521_sense',n.properties->'srd521_magic_aura' FROM npcs n WHERE n.campaign_id=$1 AND n.location_id=$2 AND n.properties ? 'srd521_sense' AND EXISTS(SELECT 1 FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved)) ORDER BY n.id`+locking, campaign.ID, *pc.CurrentLocationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var f CohortFinding
		var raw, aura []byte
		if err := rows.Scan(&f.ID, &f.Name, &raw, &aura); err != nil {
			return nil, err
		}
		if !exactFields(raw, "profile", "actor_ids", "location_id", "hidden", "distance_feet", "direction", "barrier", "sense", "kind") || json.Unmarshal(raw, &f.Facts) != nil || f.Facts.Profile != senseProfile || f.Facts.Hidden == nil || *f.Facts.Hidden || f.Facts.Location != *pc.CurrentLocationID || !slices.Contains(f.Facts.Actors, pc.ID) {
			continue
		}
		if spell == srd521.DetectEvilGoodSpell && f.Facts.Sense == "creature-type" {
			f.Facts.Subject = magicTypeFromMarks(aura, f.Facts.Subject, now)
		}
		if !SenseAllows(spell, f.Facts) {
			continue
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func readLocatedObjects(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, lock bool) ([]LocatedObject, error) {
	out := []LocatedObject{}
	if pc.CurrentLocationID == nil {
		return out, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE OF n"
	}
	rows, err := database.Query(ctx, `SELECT n.id,n.name,n.properties->'srd521_locate' FROM npcs n WHERE n.campaign_id=$1 AND n.properties ? 'srd521_locate' ORDER BY n.id`+locking, campaign.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var o LocatedObject
		var raw []byte
		if err := rows.Scan(&o.ID, &o.Name, &raw); err != nil {
			return nil, err
		}
		f := &o.Facts
		if !exactFields(raw, "profile", "actor_ids", "location_id", "kind", "seen_within_30_feet", "distance_feet", "direction", "moving", "heading", "lead_in_path") || json.Unmarshal(raw, f) != nil || f.Profile != locateProfile || f.Location != *pc.CurrentLocationID || !slices.Contains(f.Actors, pc.ID) || f.Seen == nil || f.Distance == nil || *f.Distance < 0 || f.Moving == nil || f.LeadPath == nil || !slices.Contains(srd521.LocateObjectKinds, f.Object) || !slices.Contains(compassDirections, f.Direction) || (*f.Moving != slices.Contains(compassDirections, f.Heading)) {
			continue
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// readLocatedCreatures reads the creatures the GM has ruled for Locate Creature:
// each NPC's `srd521_locate_creature` ruling, for this caster at its scene. A
// ruling with a missing, unknown or extra field is not read.
func readLocatedCreatures(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, lock bool) ([]LocatedObject, error) {
	out := []LocatedObject{}
	if pc.CurrentLocationID == nil {
		return out, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE OF n"
	}
	rows, err := database.Query(ctx, `SELECT n.id,n.name,n.properties->'srd521_locate_creature' FROM npcs n WHERE n.campaign_id=$1 AND n.alive AND n.properties ? 'srd521_locate_creature' ORDER BY n.id`+locking, campaign.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var o LocatedObject
		var raw []byte
		if err := rows.Scan(&o.ID, &o.Name, &raw); err != nil {
			return nil, err
		}
		f := &o.Facts
		if !exactFields(raw, "profile", "actor_ids", "location_id", "kind", "familiar", "seen_within_30_feet", "distance_feet", "direction", "moving", "heading", "lead_in_path", "different_form") || json.Unmarshal(raw, f) != nil || f.Profile != locateCreatureProfile || f.Location != *pc.CurrentLocationID || !slices.Contains(f.Actors, pc.ID) || f.Familiar == nil || f.Seen == nil || f.DifferentForm == nil || f.Distance == nil || *f.Distance < 0 || f.Moving == nil || f.LeadPath == nil || !srd521.LocateCreatureKind(f.Object) || !slices.Contains(compassDirections, f.Direction) || (*f.Moving != slices.Contains(compassDirections, f.Heading)) {
			continue
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// LocateCreatureKindSeen reports a kind the caster has seen up close at least
// once: some ruled creature of it was seen within 30 feet.
func LocateCreatureKindSeen(kind string, creatures []LocatedObject) bool {
	return slices.ContainsFunc(creatures, func(o LocatedObject) bool { return o.Facts.Object == kind && *o.Facts.Seen })
}

// LocateCreatureResult answers one Locate Creature search: the named familiar
// creature, or the nearest of a kind seen up close. A creature beyond 1,000
// feet, behind any lead or in a different form is never found, and a kind never
// seen close finds nothing.
func LocateCreatureResult(search srd521.LocateSearch, creatures []LocatedObject) (LocatedObject, bool) {
	var found LocatedObject
	ok := false
	for _, o := range creatures {
		if *o.Facts.Distance > srd521.LocateCreatureRangeFeet || *o.Facts.LeadPath || *o.Facts.DifferentForm {
			continue
		}
		if search.ObjectID != "" {
			if o.ID.String() == search.ObjectID && *o.Facts.Familiar {
				return o, true
			}
			continue
		}
		if o.Facts.Object == search.Kind && LocateCreatureKindSeen(search.Kind, creatures) && (!ok || *o.Facts.Distance < *found.Facts.Distance) {
			found, ok = o, true
		}
	}
	return found, ok
}

// LocateResult answers one search: the named object, or the nearest of a kind.
// Beyond 1,000 feet or behind any lead it finds nothing. It discloses only a
// direction and any movement.
func LocateResult(search srd521.LocateSearch, objects []LocatedObject) (LocatedObject, bool) {
	var found LocatedObject
	ok := false
	for _, o := range objects {
		if *o.Facts.Distance > srd521.LocateObjectRangeFeet || *o.Facts.LeadPath {
			continue
		}
		if search.ObjectID != "" {
			if o.ID.String() == search.ObjectID && *o.Facts.Seen {
				return o, true
			}
			continue
		}
		if o.Facts.Object == search.Kind && (!ok || *o.Facts.Distance < *found.Facts.Distance) {
			found, ok = o, true
		}
	}
	return found, ok
}

const cohortUnavailableEncounter = "This spell is available outside encounters only."

// cohortEncounterSpells can be cast during the two-actor encounter. Dispersing
// a Fog Cloud can always be chosen.
var cohortEncounterSpells = []string{srd521.GuardianOfFaithSpell, srd521.FindSteedSpell, srd521.SpeakWithPlantsSpell, srd521.MeldStoneSpell, srd521.PlantGrowthSpell, srd521.ConjureWoodlandBeingsSpell, srd521.AlterSelfSpell, srd521.ArcaneEyeSpell, srd521.DancingLightsSpell, srd521.MageHandSpell, srd521.SacredFlameSpell, srd521.MassHealingWord, srd521.MassCureWoundsSpell, srd521.CureWoundsSpell,
	srd521.FogCloudSpell, srd521.HoldPersonSpell, srd521.FreedomOfMovementSpell, srd521.RayOfSicknessSpell, srd521.WebSpell, srd521.StinkingCloudSpell,
	srd521.AcidSplashSpell, srd521.AnimalFriendshipSpell, srd521.HuntersMarkSpell, srd521.HexSpell, srd521.ProduceFlameSpell, srd521.PoisonSpraySpell, srd521.EntangleSpell, srd521.SpikeGrowthSpell, srd521.SilenceSpell, srd521.BlightSpell, srd521.BlurSpell, srd521.BurningHandsSpell, srd521.ConeOfColdSpell, srd521.FireBoltSpell,
	srd521.FireballSpell, srd521.FlameStrikeSpell, srd521.IceStormSpell, srd521.InsectPlagueSpell, srd521.LesserRestoration, srd521.LightningBoltSpell,
	srd521.MistyStepSpell, srd521.RayOfFrostSpell, srd521.ShockingGraspSpell, srd521.SleepSpell, srd521.SleetStormSpell, srd521.WindWallSpell,
	srd521.ShieldOfFaithSpell, srd521.DivineSmiteSpell, srd521.DivineFavorSpell, srd521.SearingSmiteSpell, srd521.ShiningSmiteSpell, srd521.EnsnaringStrikeSpell, srd521.ShillelaghSpell, srd521.CommandSpell, srd521.HeroismSpell, srd521.PhantasmalKillerSpell,
	srd521.BlindnessDeafnessSpell, srd521.ChainLightningSpell, srd521.CharmMonsterSpell, srd521.CharmPersonSpell, srd521.ChillTouchSpell,
	srd521.ChromaticOrbSpell, srd521.CircleOfDeathSpell, srd521.ColorSpraySpell, srd521.AcidArrowSpell,
	srd521.BlackTentaclesSpell, srd521.DisintegrateSpell, srd521.EldritchBlastSpell, srd521.FingerOfDeathSpell, srd521.FreezingSphereSpell, srd521.HoldMonsterSpell, srd521.MagicMissileSpell,
	srd521.PowerWordStunSpell, srd521.ScorchingRaySpell, srd521.ShatterSpell, srd521.SorcerousBurstSpell, srd521.SunburstSpell, srd521.VitriolicSphereSpell,
	srd521.MisleadSpell, srd521.MindSpikeSpell, srd521.FalseLifeSpell, srd521.MageArmorSpell, srd521.InvisibilitySpell, srd521.GreaterInvisibilitySpell, srd521.FlySpell, srd521.GaseousFormSpell, srd521.ProtectionFromPoisonSpell, srd521.ProtectionFromEvilAndGoodSpell, srd521.DispelEvilAndGoodSpell,
	srd521.ThunderwaveSpell, srd521.SunbeamSpell, srd521.VampiricTouchSpell, srd521.FleshToStoneSpell,
	srd521.BefuddlementSpell, srd521.BaneSpell, srd521.RayOfEnfeeblementSpell, srd521.HideousLaughterSpell, srd521.DarknessSpell,
	srd521.HealingWordSpell, srd521.HealSpell, srd521.PowerWordHealSpell, srd521.PowerWordKillSpell, srd521.ViciousMockerySpell,
	srd521.InflictWoundsSpell, srd521.MoonbeamSpell, srd521.EnlargeReduceSpell, srd521.MessageSpell, srd521.SendingSpell, srd521.DispelMagicLow,
	srd521.DaylightSpell, srd521.GreaterRestoration, srd521.RemoveCurseSpell}

// smiteTargets is the creature the player's open smite window names: the one
// it just hit. It needs an active encounter and an open window. Divine Smite
// needs the creature's known type; Searing Smite its ruled Constitution save,
// which each of its later turns reads.
func smiteTargets(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, spell srd521.CohortSpell, lock bool) ([]CohortTarget, string, error) {
	none := spell.Label + " needs a hit you made a moment ago with a melee weapon or an Unarmed Strike, before any other action."
	trigger := srd521.SmiteTriggerKind
	if spell.ID == srd521.EnsnaringStrikeSpell {
		none, trigger = spell.Label+" needs a weapon attack that hit a moment ago, melee or ranged, before any other action.", srd521.EnsnaringTriggerKind
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, "", err
	}
	if encounter == nil || encounter.Status != "active" {
		return nil, none, nil
	}
	window := encounter.SmiteWindowOpen()
	if window == nil || !trigger(window.Kind) {
		return nil, none, nil
	}
	i := slices.IndexFunc(encounter.Actors, func(a combat.EncounterActor) bool { return !a.Player && !a.Ally && a.ID == window.TargetID && a.HP > 0 })
	if i < 0 {
		return nil, none, nil
	}
	if spell.ID == srd521.DivineSmiteSpell && (MartialTarget{Bandit: encounter.Bandit, Beast: encounter.Beast, Foe: encounter.Foe}).CreatureType() == "" {
		return nil, "The target's creature type is unknown.", nil
	}
	actor := encounter.Actors[i]
	if spell.ID == srd521.SearingSmiteSpell {
		facts, err := ReadCreatureFacts(ctx, database, campaign.ID, actor.ID, pc.ID, pc.CurrentLocationID, lock)
		if err != nil {
			return nil, "", err
		}
		if facts == nil || facts.Defense == nil {
			return nil, "Searing Smite needs the creature's ruled Constitution saving throw, which it makes at the start of each of its turns.", nil
		}
	}
	target := CohortTarget{ID: actor.ID, Kind: "creature", Name: actor.Name, Distance: max(0, encounter.FoeDistance())}
	if spell.ID == srd521.EnsnaringStrikeSpell {
		facts, err := ReadCreatureFacts(ctx, database, campaign.ID, actor.ID, pc.ID, pc.CurrentLocationID, lock)
		if err != nil {
			return nil, "", err
		}
		if facts == nil || facts.Defense == nil || facts.Defense.Strength == nil {
			return nil, "Ensnaring Strike needs the creature's ruled Strength saving throw.", nil
		}
		if _, err := CreatureSize(facts.Properties, encounter.Bandit, encounter.Beast); err != nil {
			return nil, "Ensnaring Strike needs the creature's size: a Large or larger creature saves with Advantage.", nil
		}
		target.Defense = facts.Defense
	}
	return []CohortTarget{target}, "", nil
}

// applyCohortEncounter limits a cohort cast inside an active encounter: Sacred
// Flame targets its other creature, Mass Healing Word only the caster, and Cure
// Wounds the caster or the other creature within touch of the encounter's
// current distance.
func applyCohortEncounter(result *StoredAction, encounter *combat.Encounter, pc domain.PlayerCharacter) {
	p, plan := result.Preview, result.Cohort
	if plan.ArcaneHand != nil || plan.Story != nil && plan.Story.Lift != nil {
		return
	}
	if plan.FamiliarTouch != nil {
		return
	}
	if plan.Choice == srd521.MagicMouthTrigger || plan.Choice == srd521.GeasDisobeyed || contactQuestionTarget(result, pc.ID) || deadFollowUpTarget(result) || glibnessFollowUpTarget(result, pc.ID) {
		return
	}
	if plan.Spell.ID == srd521.GlibnessSpell {
		return
	}
	if plan.Spell.ID == srd521.SpeakDeadSpell {
		plan.Targets = slices.DeleteFunc(plan.Targets, func(t CohortTarget) bool {
			s := encounter.SpaceOf(t.ID)
			return s == nil || s.Validate() != nil || s.Cover == "total" || *s.DistanceFeet > 10
		})
		p.Targets = slices.DeleteFunc(p.Targets, func(t ActionTarget) bool {
			return !slices.ContainsFunc(plan.Targets, func(x CohortTarget) bool { return x.ID == t.ID })
		})
		if len(plan.Targets) == 0 {
			p.Available = false
			p.Reason = "No corpse you know of is in range."
		}
		return
	}
	if plan.Spell.ID == srd521.ScryingSpell && plan.Choice == srd521.ScryingObserve {
		return
	}
	if plan.Spell.ID == srd521.ClairvoyanceSpell && srd521.ClairvoyanceFollowUp(plan.Choice) {
		return
	}
	if plan.Spell.ID == srd521.IllusoryScriptSpell && plan.Choice == srd521.ScriptDismiss {
		return // Only dismissal, not the new minute-long cast.
	}
	leaves := func() {
		if plan.Story != nil && plan.Story.Trip != nil && plan.Story.Trip.Fight {
			p.Options = append(p.Options, "You leave the fight. What you threw and haven't picked up stays behind.")
		}
	}
	if plan.Story != nil && plan.Story.Landing != nil {
		after, err := plan.Story.Landing.Preview(encounter)
		if err != nil {
			p.Available, p.Reason = false, err.Error()
			return
		}
		p.Options = append(p.Options, fmt.Sprintf("The space is %d feet away; %s.", plan.Story.Landing.Distance, after))
	}
	if srd521.StoryUse(plan.Choice) || plan.Story != nil && srd521.ToldUse(plan.Spell.ID, plan.Choice) {
		leaves()
		return
	}
	if timing, err := plan.Spell.CastTiming(plan.Choice, 0); err == nil && timing.MagicActionTurns > 0 {
		p.Available, p.Reason = false, srd521.LongCastEncounterReason
		return
	}
	if plan.Into != nil {
		if plan.Spell.Casting == srd521.CastingReaction {
			p.Available, p.Reason = false, srd521.IntoItemReason
		}
		return
	}
	// Sensing again is the same Detect Thoughts concentration's Magic action
	// and intentionally shifts attention. Its target is the caster, not a
	// new creature, and it offers no identity or thought content.
	if plan.Spell.ID == srd521.DetectThoughtsSpell && plan.Choice == srd521.CohortSense {
		return
	}
	if plan.Spell.ID == srd521.WardingBondSpell && plan.Choice == srd521.CohortEnd {
		return // Only dismissal of the caster's live bond, not a new cast.
	}
	if !slices.Contains(cohortEncounterSpells, plan.Spell.ID) && (plan.Story == nil || !plan.Story.Spell.Told) && plan.Choice != srd521.CohortDisperse && plan.SurfaceThought == nil && plan.Choice != srd521.CohortOtherworldlyLeap && !srd521.ConjuredChoice(plan.Choice) {
		p.Available, p.Reason = false, cohortUnavailableEncounter
		return
	}
	if plan.Story != nil && plan.Story.Trip != nil {
		leaves()
		return
	}
	if plan.Story != nil && plan.Spell.ID != srd521.TruePolymorphSpell {
		// The caster is the only target, and the storyteller plays the rest.
		if said := etherealFightLine(plan); said != "" {
			p.Options = append(p.Options, said)
		} else if noticeable(plan.Story.Spell, plan.Choice) {
			p.Options = append(p.Options, "The storyteller says what each enemy makes of it. They act on that on their next turns.")
		} else if !srd521.GivesShape(plan.Spell.ID) {
			p.Options = append(p.Options, "The fight's own rules don't use what this spell makes. The storyteller takes it up in the story.")
		}
		return
	}
	if plan.Choice == srd521.CohortPotentAlly {
		p.Available, p.Reason = false, "The encounter holds no other character to give Temporary Hit Points to; choose yourself."
		return
	}
	if plan.Spell.ID == srd521.PowerWordHealSpell && plan.Choice == srd521.PowerWordHealStand {
		i := slices.IndexFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.Player })
		if i < 0 || !encounter.Actors[i].IsProne() || encounter.Reaction == nil || !encounter.Reaction.Available || encounter.Reaction.Pending != nil {
			p.Available, p.Reason = false, "Standing up needs a Prone target with its Reaction available."
			return
		}
	}
	if reason := circleEncounterLimit(plan, encounter, pc); reason != "" {
		p.Available, p.Reason = false, reason
		return
	}
	if plan.Teleport != nil {
		if after, err := plan.Teleport.Preview(encounter); err == nil {
			p.Options = append(p.Options, fmt.Sprintf("The space is %d feet away; %s.", plan.Teleport.Distance, after))
		}
	}
	// healed keeps an ally that a healing spell can reach.
	healed := func(id uuid.UUID, sight bool) bool {
		s := encounter.SpaceOf(id)
		return encounter.IsAlly(id) && !encounter.Away(id) && s != nil && s.Validate() == nil && s.Cover != "total" &&
			*s.DistanceFeet <= max(5, plan.Spell.RangeFeet) && (!sight || *s.LineOfSight && !encounter.Unseen(id))
	}
	plan.Targets = slices.DeleteFunc(plan.Targets, func(t CohortTarget) bool {
		other := slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool { return !a.Player && !a.Ally && a.ID == t.ID })
		if srd521.ConjuredChoice(plan.Choice) || plan.Spell.ID == srd521.FindSteedSpell || plan.Spell.ID == srd521.GuardianOfFaithSpell || plan.Spell.ID == srd521.AnimateObjectsSpell || plan.Spell.ID == srd521.GiantInsectSpell || plan.Spell.ID == srd521.SummonDragonSpell {
			return false // These targets are spaces or objects, or were read from the encounter.
		}
		if srd521.IsCircleSpell(plan.Spell.ID) {
			return circleExcluded(plan, encounter, pc, t, other)
		}
		switch plan.Spell.ID {
		case srd521.MeldStoneSpell:
			return t.ID != pc.ID
		case srd521.SpeakWithPlantsSpell:
			return t.Kind != "plant-area" && t.ID != pc.ID
		case srd521.PlantGrowthSpell:
			return false // Ruled plant areas, not creatures.
		case srd521.DetectThoughtsSpell:
			// The prepared target is an opaque alias, never a roster UUID.
			// Look up the exact private creature under the current encounter.
			if plan.SurfaceThought == nil {
				return true
			}
			thought := plan.SurfaceThought
			isFoe := slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool { return !a.Player && !a.Ally && a.ID == thought.Target })
			space := encounter.SpaceOf(thought.Target)
			if !isFoe || space == nil || space.Validate() != nil || *space.DistanceFeet > 30 {
				return true
			}
			return !thought.Detected && (!*space.LineOfSight || space.Cover == "total" || encounter.Unseen(thought.Target))
		case srd521.SendingSpell:
			return false // Same-plane Sending is independent of encounter distance and visibility.
		case srd521.MessageSpell:
			if plan.Choice == srd521.MessageReadReply || plan.Choice == srd521.MessageDismiss {
				if t.ID != pc.ID {
					return true
				}
				if plan.Choice != srd521.MessageDismiss {
					return false
				}
				i := slices.IndexFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.Player && a.ID == pc.ID })
				return i < 0 || encounter.Actors[i].IsIncapacitated()
			}
			space := encounter.SpaceOf(t.ID)
			return !other || space == nil || space.Validate() != nil || *space.DistanceFeet != t.Distance || *space.DistanceFeet > 120 ||
				(plan.Message.Path.Barrier == "open" && space.Cover == "total")
		case srd521.EnthrallSpell:
			s := encounter.SpaceOf(t.ID)
			return !other || s == nil || s.Validate() != nil || !*s.LineOfSight || s.Cover == "total" || encounter.Unseen(t.ID) || *s.DistanceFeet > 60
		case srd521.HuntersMarkSpell, srd521.HexSpell:
			s := encounter.Space
			return !other || s == nil || s.Validate() != nil || !*s.LineOfSight || s.Cover == "total" || encounter.Unseen(t.ID) || *s.DistanceFeet > srd521.CohortRange(plan.Spell, 0)
		case srd521.ProduceFlameSpell:
			// Making or dismissing the flame is the caster's own; hurling it
			// needs a creature the caster can see within 60 feet.
			if plan.Choice != srd521.FlameAttack {
				return t.ID != pc.ID
			}
			s := encounter.Space
			return !other || s == nil || s.Validate() != nil || !*s.LineOfSight || s.Cover == "total" || encounter.Unseen(t.ID) || *s.DistanceFeet > srd521.ProduceFlameRange
		case srd521.AlterSelfSpell, srd521.ArcaneEyeSpell, srd521.DancingLightsSpell, srd521.MageHandSpell, srd521.PowerWordHealSpell, srd521.DaylightSpell:
			return t.ID != pc.ID
		case srd521.MassHealingWord, srd521.HealingWordSpell, srd521.HealSpell, srd521.MassHealSpell:
			return t.ID != pc.ID && !healed(t.ID, true)
		case srd521.MassCureWoundsSpell:
			// The ruling already says who is near the point.
			return t.ID != pc.ID && (!encounter.IsAlly(t.ID) || encounter.Away(t.ID))
		case srd521.SpiritGuardiansSpell:
			return other != (plan.Choice == srd521.GuardiansSpare)
		// The encounter holds one player character, so a buff touches only it.
		case srd521.ConjureWoodlandBeingsSpell, srd521.JumpSpell, srd521.MisleadSpell, srd521.FalseLifeSpell, srd521.MageArmorSpell, srd521.InvisibilitySpell, srd521.GreaterInvisibilitySpell, srd521.FlySpell, srd521.GaseousFormSpell, srd521.SpiderClimbSpell, srd521.MindBlankSpell, srd521.SanctuarySpell:
			return t.ID != pc.ID
		case srd521.ResilientSphereSpell:
			s := encounter.SpaceOf(t.ID)
			return t.ID != pc.ID && t.Kind != "object" && (!other || s == nil || s.Validate() != nil || s.Cover == "total" || *s.DistanceFeet > srd521.CohortRange(plan.Spell, 0))
		case srd521.PolymorphSpell, srd521.TruePolymorphSpell:
			// The object that comes to life has the caster's own ID.
			s := encounter.SpaceOf(t.ID)
			return t.ID != pc.ID && (!other || s == nil || s.Validate() != nil || !*s.LineOfSight || s.Cover == "total" || encounter.Unseen(t.ID) || *s.DistanceFeet > plan.Spell.RangeFeet)
		case srd521.EnlargeReduceSpell:
			s := encounter.SpaceOf(t.ID)
			return t.ID != pc.ID && (!other && !encounter.IsAlly(t.ID) || s == nil || s.Validate() != nil || !*s.LineOfSight || s.Cover == "total" || encounter.Unseen(t.ID) || *s.DistanceFeet > srd521.CohortRange(plan.Spell, 0))
		case srd521.HolyAuraSpell, srd521.BeaconOfHopeSpell, srd521.WishSpell:
			return false // Read from the encounter: the caster and its allies.
		case srd521.ShieldOfFaithSpell:
			return t.ID != pc.ID && !encounter.IsAlly(t.ID)
		case srd521.DivineFavorSpell, srd521.HeroismSpell, srd521.MirrorImageSpell, srd521.FireShieldSpell, srd521.ExpeditiousRetreatSpell, srd521.HasteSpell, srd521.ConjureMinorElementalsSpell:
			return t.ID != pc.ID
		case srd521.DivineSmiteSpell, srd521.SearingSmiteSpell, srd521.ShiningSmiteSpell, srd521.EnsnaringStrikeSpell:
			return !other
		// The ward is the caster's own. Its special functions reach a creature beside it.
		case srd521.DispelEvilAndGoodSpell:
			if !srd521.DispelEvilUse(plan.Choice) {
				return t.ID != pc.ID
			}
			s := encounter.SpaceOf(t.ID)
			return t.ID != pc.ID && (!other && !encounter.IsAlly(t.ID) || s == nil || s.Validate() != nil || s.Cover == "total" || *s.DistanceFeet > srd521.DispelEvilFeet ||
				plan.Choice == srd521.CohortDismiss && (!*s.LineOfSight || encounter.Unseen(t.ID)))
		// Flame Blade's blade is the caster's own; striking needs a foe within reach.
		case srd521.FlameBladeSpell:
			if plan.Choice != srd521.CohortRepeat {
				return t.ID != pc.ID
			}
			s := encounter.SpaceOf(t.ID)
			return !other || s == nil || s.Validate() != nil || !*s.LineOfSight || s.Cover == "total" || encounter.Unseen(t.ID) || *s.DistanceFeet > 5
		// Shillelagh changes a Club or Quarterstaff the caster holds.
		case srd521.ShillelaghSpell:
			return t.Kind != "item"
		case srd521.CureWoundsSpell:
			touching := encounter.Space != nil && encounter.Space.DistanceFeet != nil && *encounter.Space.DistanceFeet <= 5
			return t.ID != pc.ID && (!other || !touching) && !healed(t.ID, false) && plan.touchedBy(encounter, t.ID) == nil
		case srd521.DispelMagicLow:
			// Areas, lasting spells and carried objects are here with the caster. An ally that
			// a spell only binds to its caster stays in the fight.
			if t.Kind == MagicEffect || t.Kind == "item" {
				return false
			}
			ally := encounter.IsAlly(t.ID) && !slices.ContainsFunc(plan.Ongoing[t.ID], func(o OngoingSpell) bool { return o.Service })
			s := encounter.SpaceOf(t.ID)
			return t.ID != pc.ID && (!other && !ally || s == nil || s.Validate() != nil || s.Cover == "total" || encounter.Unseen(t.ID) || *s.DistanceFeet > plan.Spell.RangeFeet)
		// The encounter holds one player character: its own effects and items, and
		// for Remove Curse a creature beside it.
		case srd521.GreaterRestoration:
			return t.ID != pc.ID && t.Holder != pc.ID
		case srd521.RemoveCurseSpell:
			s := encounter.SpaceOf(t.ID)
			return t.ID != pc.ID && t.Holder != pc.ID && (!other || s == nil || s.Validate() != nil || s.Cover == "total" || *s.DistanceFeet > 5 && plan.touchedBy(encounter, t.ID) == nil)
		}
		// Sacred Flame needs a creature the caster can see.
		return !other || encounter.Unseen(t.ID)
	})
	p.Targets = slices.DeleteFunc(p.Targets, func(t ActionTarget) bool {
		return !slices.ContainsFunc(plan.Targets, func(o CohortTarget) bool { return o.ID == t.ID })
	})
	plan.deliverTouches(encounter, p)
	if len(plan.Targets) == 0 {
		p.Available, p.Reason = false, "No eligible known target in this encounter."
	}
}

var cohortRules = map[string]string{
	srd521.PassWithoutTrace:               "While you concentrate, up to 1 hour, you and up to eight creatures you choose have a +10 bonus to Dexterity (Stealth) checks within 30 feet of you. Edda does not play the tracks it hides.",
	srd521.WeirdSpell:                     "A ruled 30-foot-radius Sphere within 120 feet, Concentration up to 1 minute. Each creature in it makes a Wisdom saving throw: 10d10 Psychic damage on a failure, half on a success. A creature that fails is also Frightened and saves again at the end of each of its turns: 5d10 Psychic damage on a failure, and a success ends the spell on it. Encounter only.",
	srd521.ArcaneEyeSpell:                 "An invisible, invulnerable eye appears within 30 feet, Concentration up to 1 hour. It has Darkvision out to 30 feet and you receive what it sees, never sound. A Bonus Action moves it up to 30 feet along a route the GM has ruled. A solid barrier blocks it, but an opening 1 inch across does not.",
	srd521.KnockSpell:                     "Choose a visible object within 60 feet. Open one mundane lock, bar or obstruction, or suppress Arcane Lock for 10 minutes. The knock is audible up to 300 feet from the target.",
	srd521.ArcaneSwordSpell:               "A spectral sword appears within 90 feet while you concentrate, up to 1 minute, and makes one melee spell attack against a creature within 5 feet of it: 4d12 Force damage plus your spellcasting ability modifier. You keep the miniature sword worth 250+ GP. On your later turns, arcane-sword:repeat moves the sword up to 30 feet as a Bonus Action and attacks again. The sword isn't a creature of the fight: nothing can attack it.",
	srd521.HallucinatoryTerrainSpell:      "In ten minutes, alter a known natural 150-foot cube within 300 feet to look, sound, and smell like another natural terrain for 24 hours. No tactile, travel, equipment, structure or creature changes. A creature in the cube is fooled only by what it can see, hear or smell.",
	srd521.SendingSpell:                   "Send up to 25 words privately to a creature you have met or that a firsthand witness described. The recipient understands and can reply immediately. Different-plane delivery can fail (5%); you learn if it does.",
	srd521.MessageSpell:                   "Send a staged private whisper to one authorized creature within 120 feet. Only that recipient hears it and can reply privately within one round.",
	srd521.MagicAuraSpell:                 "Touch a willing creature or an object not worn or carried. The illusion lasts 24 hours, or until dispelled after applying it to the same target on 30 consecutive campaign days.",
	srd521.DivineSmiteSpell:               "Bonus Action immediately after you hit a creature with a melee weapon or an Unarmed Strike: it takes 2d8 Radiant damage, 1d8 more if it is a Fiend or Undead, and 1d8 more for each slot level above 1. The hit must be one you just made on this turn, before anything else.",
	srd521.SearingSmiteSpell:              "Bonus Action immediately after you hit a creature with a melee weapon or an Unarmed Strike, no Concentration, 1 minute: it takes 1d6 Fire damage, and 1d6 more for each slot level above 1. At the start of each of its turns it takes the same Fire damage, then makes a Constitution saving throw; a success ends the spell. Encounter only.",
	srd521.EnsnaringStrikeSpell:           "Bonus Action immediately after you hit a creature with a weapon attack, melee or ranged, Concentration up to 1 minute: it makes a Strength saving throw, with Advantage if it is Large or larger. Failure: the Restrained condition until the spell ends, and 1d6 Piercing damage at the start of each of its turns, 1d6 more for each slot level above 1. Success: the vines shrivel away and the spell ends. The creature can use an action to make a Strength (Athletics) check against your spell save DC; a success ends the spell. Encounter only.",
	srd521.ShillelaghSpell:                "Bonus Action, 1 minute, no Concentration: a Club or Quarterstaff you hold uses your spellcasting ability, not Strength, for its melee attack and damage rolls (the higher of the two), deals a d8 in place of its damage die (d10 from character level 5, d12 from 11, 2d6 from 17), and may deal Force damage. Casting it again ends it; so does letting go of the weapon.",
	srd521.ShiningSmiteSpell:              "Bonus Action immediately after you hit a creature with a melee weapon or an Unarmed Strike, Concentration up to 1 minute: it takes 2d6 Radiant damage, and 1d6 more for each slot level above 2. While the spell lasts it sheds Bright Light in a 5-foot radius, attack rolls against it have Advantage, and it can't benefit from the Invisible condition. Encounter only.",
	srd521.HeroismSpell:                   "A willing creature you touch, Concentration up to 1 minute: it is immune to the Frightened condition and gains Temporary Hit Points equal to your spellcasting ability modifier at the start of each of its turns; they don't add to a pool it already has. Edda’s limit: yourself, in an encounter.",
	srd521.ShieldSpell:                    "A Reaction when an attack roll hits you: until the start of your next turn you have +5 Armor Class, including against the triggering attack. Encounter only, from the reaction window a foe's hit opens before any damage, or the one a Magic Missile cast at you opens: you take no damage from Magic Missile while Shield lasts.",
	srd521.CounterspellSpell:              "A Reaction when you see a creature within 60 feet casting a spell with Verbal, Somatic or Material components: it makes a Constitution saving throw against your spell save DC, and on a failure the spell dissipates with no effect and the action used to cast it is wasted (a spell slot it used is not spent). Encounter only, from the reaction window a roster foe's spell opens; the foe spells it can meet are a Priest Acolyte's Healing Word and a Cultist Fanatic's Hold Person.",
	srd521.HellishRebukeSpell:             "A Reaction when a creature you can see within 60 feet damages you: it makes a Dexterity saving throw, taking 2d10 Fire damage on a failure or half on a success, 1d10 more for each slot level above 1. Encounter only, from the reaction window after the damaging hit.",
	srd521.BaneSpell:                      "Up to three creatures you can see within 30 feet, one more for each slot level above 1, make a Charisma saving throw, Concentration up to 1 minute. A creature that fails subtracts 1d4 from each attack roll and saving throw it makes until the spell ends; ability checks are not affected. Encounter only: the creature's rolls are made there. A creature needs its ruled Charisma save.",
	srd521.RayOfEnfeeblementSpell:         "A creature you can see within 60 feet makes a Constitution saving throw, Concentration up to 1 minute. Failure: Disadvantage on Strength-based D20 Tests and 1d8 subtracted from all its damage rolls; at the end of each of its turns it saves again, a success ending the spell. Success: its next attack roll before the start of your next turn has Disadvantage. Encounter only.",
	srd521.HideousLaughterSpell:           "A creature you can see within 30 feet, one more for each slot level above 1, makes a Wisdom saving throw, Concentration up to 1 minute. Failure: the Prone and Incapacitated conditions for the duration, and it can't end Prone on itself. At the end of each of its turns and each time it takes damage it saves again, with Advantage after damage; a success ends the spell on it. Encounter only.",
	srd521.DancingLightsSpell:             "Each light sheds Dim Light for 10 feet. Keep lights within 20 feet of another and within 120 feet of you. Concentration lasts up to 1 minute.",
	srd521.MageHandSpell:                  "A spectral hand lasts up to 1 minute within 30 feet. It can carry up to 10 pounds. It cannot attack or activate magic items.",
	srd521.ConjureWoodlandBeingsSpell:     "Magic action, Self, V/S, Concentration up to 10 minutes. Spirits flit in a 10-foot Emanation around you. In an encounter a creature you can see saves Wisdom, once a turn, when it enters the Emanation or ends its turn there: 5d8 Force damage on a failure, half on a success, +1d8 for each slot level above 4. You may spare a creature. While the spell lasts you can also Disengage with a Bonus Action.",
	srd521.DarknessSpell:                  "Magical Darkness fills a ruled 15-foot-radius Sphere at a point within 60 feet, Concentration up to 10 minutes. Darkvision can't see through it, nonmagical light can't illuminate it, and Devil's Sight can. A creature ruled inside can't be seen by one without Devil's Sight: attacks against it have Disadvantage and its own attacks Advantage. A Continual Flame on an object you carry is dispelled when you are ruled inside. Making the darkness from an object is not offered.",
	srd521.PhantasmalKillerSpell:          "A creature you can see within 120 feet makes a Wisdom saving throw, Concentration up to 1 minute. Failure: 4d10 Psychic damage, and Disadvantage on ability checks and attack rolls for the duration; at the end of each of its turns it saves again, taking the damage again on a failure and ending the spell on a success. Success: half damage, and the spell ends. +1d10 for each slot level above 4. Encounter only.",
	srd521.CommandSpell:                   "Each creature you can see within 60 feet, one for each slot level, makes a Wisdom saving throw or follows your one-word command on its next turn: Approach (it moves toward you and ends its turn within 5 feet of you), Drop (it drops what it holds and ends its turn), Flee (it spends its turn moving away from you), Grovel (it falls Prone and ends its turn) or Halt (it doesn't move and takes no action or Bonus Action). Encounter only.",
	srd521.ShieldOfFaithSpell:             "A creature of your choice within 60 feet, yourself included: Bonus Action, +2 Armor Class, Concentration up to 10 minutes. A higher slot adds nothing. In a fight you choose yourself or a creature on your side.",
	srd521.DivineFavorSpell:               "Bonus Action, no Concentration, 1 minute: each weapon attack that hits adds 1d4 Radiant damage. An Unarmed Strike is not a weapon attack, and a spell attack does not count.",
	srd521.SacredFlameSpell:               "A visible creature within 60 feet makes a Dexterity saving throw; Half and Three-Quarters Cover give no bonus, Total Cover blocks. Failure: Radiant damage, 1d8 and one more at total levels 5, 11 and 17. Success: no damage.",
	srd521.SpareTheDyingSpell:             "A creature with 0 Hit Points that is not dead becomes Stable and regains nothing. Range 15 feet, doubling at total levels 5, 11 and 17. Edda’s limit: your own characters only.",
	srd521.AidSpell:                       "Up to three creatures gain 5 Hit Point maximum and current Hit Points, plus 5 for each slot level above 2, for 8 hours. A repeated cast heals only the increase; Aid casts don't combine, so the most potent live one applies and a weaker one waits on its own 8 hours. Edda’s limit: yourself and your own characters with Hit Points.",
	srd521.MassHealingWord:                "Up to six visible creatures within 60 feet regain one shared roll of 2d4 + Wisdom, plus 1d4 for each slot level above 3.",
	srd521.TeleportCircleSpell:            "Draw a 5-foot-radius ground circle within 10 feet; one uninterrupted minute, Verbal and 50+ GP rare inks consumed. It leads to a permanent circle on the same plane whose sigils you know, and stays open until the end of your next turn. Whoever enters it is there at once.",
	srd521.DetectMagicID:                  "Sense magic the GM has recorded within 30 feet through open paths; concentration up to 10 minutes. Study visible auras with a Magic action.",
	srd521.DetectEvilGoodSpell:            "Learn where an Aberration, Celestial, Elemental, Fey, Fiend or Undead is within 30 feet, and where Hallow is active; 1 foot of stone, dirt or wood, 1 inch of metal or thin lead blocks it. Concentration up to 10 minutes. Alignment is never sensed.",
	srd521.DetectPoisonSpell:              "Learn the location and kind of poisons, poisonous or venomous creatures and magical contagions within 30 feet; the same barriers block it. Concentration up to 10 minutes.",
	srd521.GentleReposeSpell:              "Touch remains: for 10 days they do not decay or become Undead, and that time does not count against a deadline to revive them. It revives nobody. Consumes 2 Copper Pieces.",
	srd521.LocateCreatureSpell:            "Sense the direction, and any movement, of a creature within 1,000 feet: one familiar to you, or the nearest of a kind you have seen within 30 feet. A creature in a different form (Polymorph) is not located, and any lead in the path blocks it. Concentration up to 1 hour. The GM's ruling states where it is; nothing else about it is told.",
	srd521.LocateObjectSpell:              "Sense the direction, and any movement, of an object within 1,000 feet: one you have seen within 30 feet, or the nearest of a kind. Any lead in the path blocks it. Concentration up to 10 minutes.",
	srd521.MagicWeaponSpell:               "Touch a nonmagical weapon: +1 to attack and damage rolls (+2 with a level 3 to 5 slot, +3 with level 6 or higher) for 1 hour, without concentration. Ends if you cast it again.",
	srd521.WardingBondSpell:               "Another willing creature you touch gains +1 AC and saving throws and Resistance to all damage while within 60 feet, for 1 hour; you take the same damage it takes. Ends at your 0 Hit Points or a new cast on either of you. Edda’s limit: your own characters only.",
	srd521.GuidanceSpell:                  "A willing creature you touch adds 1d4 to every ability check using the chosen skill; concentration up to 1 minute. Edda’s limit: yourself and your own characters.",
	srd521.MendingSpell:                   "Repair one break or tear no larger than 1 foot in any dimension in an object you touch. It restores no magic and revives nothing. Casting takes 1 minute.",
	srd521.ResistanceSpell:                "A willing creature you touch reduces damage of the chosen type by 1d4, once per turn; concentration up to 1 minute. Edda’s limit: yourself and your own characters.",
	srd521.DispelMagicLow:                 "Choose one character or creature within 120 feet, one object with a spell on it that somebody here carries, or one spell that works where you are, such as a wall or a fog. Every ongoing spell of your slot's level or lower on it ends. For each one of a higher level you make an ability check with your spellcasting ability, DC 10 plus that level. The Magic action and the slot are spent even if nothing ends. What an Instantaneous spell did stays. An Illusory Script and a Major Image that you know to be one can be chosen outside encounters only.",
	srd521.GuardianOfFaithSpell:           "A Large spectral guardian, shaped to suit your deity, takes an unoccupied space within 30 feet that the GM has ruled, for 8 hours. It can't be harmed. An enemy that comes within 10 feet of it for the first time on a turn, or starts its turn there, makes a Dexterity save: 20 Radiant damage, or 10 on a success. It vanishes once it has dealt 60 damage.",
	srd521.FindSteedSpell:                 "A Large Otherworldly Steed (Celestial, Fey or Fiend) appears in an unoccupied space within 30 feet that the GM has ruled. It fights as your ally, takes its turn right after yours and can be ridden. It has AC 10 + the slot level and 5 + 10 per slot level Hit Points, flies from a level 4 slot, and heals with you when a level 1+ spell heals you within 5 feet of it. Casting again replaces it.",
	srd521.FindFamiliarSpell:              "Casting takes 1 hour, or 1 hour 10 minutes as a Ritual with no slot, and consumes burning incense worth 10+ GP. Choose a form: one of the pinned Challenge Rating 0 Beasts, or a Celestial, Fey or Fiend that looks like it. The familiar appears in an unoccupied space within 10 feet that the GM has ruled, acts independently on its own turn in your encounters and obeys your commands, and can't attack. You and it communicate telepathically within 100 feet; a Bonus Action shares its senses until the start of your next turn. At 0 Hit Points it disappears until you cast this spell again. A Magic action dismisses it to a pocket dimension or forever, and brings a dismissed one back within 30 feet. You have only one familiar: casting again adopts a new form.",
	srd521.AnimateDeadSpell:               "Casting takes 1 minute. Choose a pile of bones or a corpse of a Medium or Small Humanoid within 10 feet: it becomes a Skeleton (bones) or a Zombie (corpse) under your control for 24 hours, and joins your encounters on your side. On your turn, a Bonus Action commands every one of them within 60 feet: attack, or dodge; with no command each takes the Dodge action. Reassert: cast on up to four of your creatures before your control ends to keep it another 24 hours. Each slot level above 3 adds two creatures. Remains under Gentle Repose can't become Undead.",
	srd521.CreateUndeadSpell:              "Casting takes 1 minute, and works only at night (18:00 to 06:00). Choose corpses of Medium or Small Humanoids within 10 feet, with a black onyx stone worth 150+ GP for each one, which isn't used up: each becomes a Ghoul under your control for 24 hours, and joins your encounters on your side. A level 6 slot raises up to three Ghouls, level 7 four, level 8 five and level 9 six. A level 8 slot can raise two Ghasts or two Wights instead, and a level 9 slot three of either or two Mummies. On your turn, a Bonus Action commands every one of them within 120 feet: attack, or dodge; with no command each takes the Dodge action. Reassert: cast before your control ends on up to three of your creatures, or on as many Ghouls as the slot would raise, to keep it another 24 hours. Remains under Gentle Repose can't become Undead.",
	srd521.GeasSpell:                      "Casting takes 1 minute. A creature you see within 60 feet that understands your spoken command makes a Wisdom saving throw or is Charmed by you: 30 days with a level 5 or 6 slot, 365 days with level 7 or 8, until ended with level 9. A creature that can't understand you succeeds, and a command that would mean certain death ends the spell. Outside encounters only. When the GM declares that it acted directly against the command, it takes 5d10 Psychic damage, at most once each day.",
	srd521.DaylightSpell:                  "Sunlight fills a 60-foot-radius Sphere of Bright Light at a ruled point within 60 feet, with Dim Light 60 feet beyond, for 1 hour; or a 60-foot Emanation from a ruled object nobody wears or carries, which an opaque cover blocks. It dispels your Darkness of level 3 or lower that it overlaps.",
	srd521.BeaconOfHopeSpell:              "Any number of creatures within 30 feet, Concentration up to 1 minute: each has Advantage on Wisdom saving throws and Death Saving Throws and regains the most Hit Points possible from any healing. In an encounter you choose yourself and the allies on your side.",
	srd521.CureWoundsSpell:                "A creature you touch regains 2d8 + Wisdom, plus 2d8 for each slot level above 1.",
	srd521.RevivifySpell:                  "Touch a creature that died within the last minute: it revives with 1 Hit Point. Time under Gentle Repose does not count. Not a death of old age, and no missing body part is restored. A death with no recorded time and cause can't be targeted. Consumes a diamond worth 300+ GP.",
	srd521.AuraOfLifeSpell:                "30-foot Emanation from you, concentration up to 10 minutes: you and allies in it have Resistance to Necrotic damage and their Hit Point maximums can't be reduced. An ally that starts its turn with 0 Hit Points in it regains 1. Edda’s limit: allies are your own characters.",
	srd521.DeathWardSpell:                 "A creature you touch, for 8 hours: the first time it would drop to 0 Hit Points it drops to 1 instead, or an effect that would kill it without damage is negated. Either ends the spell. Edda’s limit: yourself and your own characters.",
	srd521.MassCureWoundsSpell:            "Up to six creatures in a 30-foot Sphere centred on a point you can see within 60 feet regain one shared roll of 5d8 + Wisdom, plus 1d8 for each slot level above 5.",
	srd521.AcidSplashSpell:                "Each creature in a 5-foot-radius Sphere at a ruled point within 60 feet makes a Dexterity saving throw or takes 1d6 Acid damage, one more die at total levels 5, 11 and 17. A success takes nothing.",
	srd521.BurningHandsSpell:              "Each creature in a 15-foot Cone from you makes a Dexterity saving throw, taking 3d6 Fire damage, or half on a success; +1d6 for each slot level above 1. Unworn, uncarried flammable objects in the Cone start burning.",
	srd521.FireBoltSpell:                  "A ranged spell attack against a creature or an object within 120 feet: 1d10 Fire damage, one more die at total levels 5, 11 and 17. A flammable object hit that isn't worn or carried starts burning. Disadvantage within 5 feet of a foe.",
	srd521.FireballSpell:                  "Each creature in a 20-foot-radius Sphere at a ruled point within 150 feet makes a Dexterity saving throw, taking 8d6 Fire damage, or half on a success; +1d6 for each slot level above 3. Unworn, uncarried flammable objects there start burning.",
	srd521.BlightSpell:                    "A creature you can see within 30 feet makes a Constitution saving throw, taking 8d8 Necrotic damage, or half on a success; a Plant creature fails automatically. +1d8 for each slot level above 4. Or a nonmagical plant that isn't a creature withers with no save.",
	srd521.FogCloudSpell:                  "A Heavily Obscured Sphere of fog, 20-foot radius and 20 feet more for each slot level above 1, at a ruled point within 120 feet; concentration up to 1 hour. A ruled strong wind disperses it. In an encounter a creature ruled inside can't be seen, so attacks against it have Disadvantage and its own attacks Advantage.",
	srd521.RayOfFrostSpell:                "A ranged spell attack within 60 feet: 1d8 Cold damage, one more die at total levels 5, 11 and 17, and the target's Speed drops 10 feet until the start of your next turn. Disadvantage within 5 feet of a foe.",
	srd521.SleetStormSpell:                "A 20-foot-radius, 40-foot-high Cylinder of sleet at a ruled point within 150 feet, Heavily Obscured and Difficult Terrain; concentration up to 1 minute. A creature that enters it for the first time on a turn or starts its turn there makes a Dexterity saving throw or is knocked Prone and loses Concentration. Ruled-in flames are doused.",
	srd521.FlameStrikeSpell:               "Each creature in a 10-foot-radius, 40-foot-high Cylinder at a ruled point within 60 feet makes a Dexterity saving throw, taking 5d6 Fire and 5d6 Radiant damage, or half of each on a success; +1d6 of each for every slot level above 5. Each type meets its own Resistance or Immunity. Creatures only.",
	srd521.IceStormSpell:                  "Each creature in a 20-foot-radius Cylinder at a ruled point within 300 feet makes a Dexterity saving throw, taking 2d10 Bludgeoning and 4d6 Cold damage, or half of each on a success; +1d10 Bludgeoning for each slot level above 4. The ground there is Difficult Terrain until the end of your next turn, or outside a fight for 6 seconds. Creatures only.",
	srd521.ConeOfColdSpell:                "Each creature in a 60-foot Cone from you makes a Constitution saving throw, taking 8d8 Cold damage, or half on a success; +1d8 for each slot level above 5. A creature it kills becomes a frozen statue until it thaws.",
	srd521.MistyStepSpell:                 "A Bonus Action: teleport up to 30 feet to a ruled unoccupied space you can see. It provokes no Opportunity Attack.",
	srd521.ShockingGraspSpell:             "A melee spell attack against a creature you touch: 1d8 Lightning damage, one more die at total levels 5, 11 and 17, and it can't make Opportunity Attacks until the start of its next turn.",
	srd521.SleepSpell:                     "Creatures you choose in a 5-foot-radius Sphere at a ruled point within 60 feet make a Wisdom saving throw or are Incapacitated until the end of their next turn, then save again or fall Unconscious for up to 1 minute; concentration. Damage, or an action to shake one awake, ends it on that creature. Creatures that don't sleep or are immune to Exhaustion succeed. Outside a fight the second save is made at once.",
	srd521.BlurSpell:                      "Self, concentration up to 1 minute: attack rolls against you have Disadvantage unless the attacker perceives you with Blindsight or Truesight.",
	srd521.InsectPlagueSpell:              "A 20-foot-radius Sphere of locusts at a ruled point within 300 feet, Lightly Obscured and Difficult Terrain; concentration up to 10 minutes. Each creature in it makes a Constitution saving throw, taking 4d10 Piercing damage, or half on a success; +1d10 for each slot level above 5. A creature also saves when it enters first on a turn or ends its turn there, once per turn.",
	srd521.LightningBoltSpell:             "Each creature in a 100-foot-long, 5-foot-wide Line from you makes a Dexterity saving throw, taking 8d6 Lightning damage, or half on a success; +1d6 for each slot level above 3.",
	srd521.HoldPersonSpell:                "A Humanoid you can see within 60 feet makes a Wisdom saving throw or is Paralyzed; concentration up to 1 minute. At the end of each of its turns it saves again, ending the spell on itself on a success. +1 target for each slot level above 2." + laterSaves,
	srd521.FreedomOfMovementSpell:         "A willing creature you touch, for 1 hour: Difficult Terrain doesn't slow it, and spells and other magical effects can neither reduce its Speed nor give it the Paralyzed or Restrained condition. It has a Swim Speed equal to its Speed, and can spend 5 feet of movement to escape a nonmagical restraint, such as a grapple. +1 creature for each slot level above 4. Edda’s limit: yourself and your own characters.",
	srd521.RayOfSicknessSpell:             "A ranged spell attack within 60 feet: 2d8 Poison damage and the Poisoned condition until the end of your next turn; +1d8 for each slot level above 1. A miss does neither, and no saving throw is made.",
	srd521.WebSpell:                       "A 20-foot Cube of webs at a ruled point within 60 feet, Difficult Terrain and Lightly Obscured; concentration up to 1 hour. Webs not anchored between two solid masses or layered across a surface collapse, and the spell ends at the start of your next turn. A creature that enters first on a turn or starts its turn there makes a Dexterity saving throw or is Restrained; it can use an action for a Strength (Athletics) check against your spell save DC to break free. Outside a fight you let each turn come with `web:next-turn`.",
	srd521.StinkingCloudSpell:             "A 20-foot-radius Sphere of gas at a ruled point within 90 feet, Heavily Obscured; concentration up to 1 minute, until a strong wind disperses it. A creature that starts its turn inside makes a Constitution saving throw or is Poisoned until the end of that turn and can't take an action or a Bonus Action. No damage. Outside a fight you let each turn come with `stinking-cloud:next-turn`.",
	srd521.LesserRestoration:              "A Bonus Action: a creature you touch loses one chosen Blinded, Deafened, Paralyzed or Poisoned instance. Other sources of the same or other conditions stay. Edda’s limit: yourself and your own characters.",
	srd521.AcidArrowSpell:                 "A ranged spell attack within 90 feet: 4d4 Acid damage now and 2d4 Acid damage at the end of the target's next turn; +1d4 to each for every slot level above 2. A miss splashes for half the initial damage only. Encounter only, since the later damage needs the target's turn.",
	srd521.ChillTouchSpell:                "A melee spell attack against a creature you touch: 1d10 Necrotic damage, one more die at total levels 5, 11 and 17, and it can't regain Hit Points until the end of your next turn.",
	srd521.ChromaticOrbSpell:              "A ranged spell attack within 90 feet: 3d8 damage of a type you choose (Acid, Cold, Fire, Lightning, Poison or Thunder); +1d8 for each slot level above 1. If two or more damage dice show the same number, the orb can leap to a different creature within 30 feet of the one it hit, even beyond your own range, with a new attack and damage roll. Name the targets in order. Each creature is a target once, and a slot of level L allows L leaps. Consumes nothing: it needs a diamond you own worth 50+ GP.",
	srd521.CharmPersonSpell:               "A Humanoid you can see within 30 feet makes a Wisdom saving throw, with Advantage while you or your allies fight it, or is Charmed by you for 1 hour and regards you as a friendly acquaintance. Your or your allies' damage ends it, and it then knows you charmed it. A slot of level L charms L Humanoids. Outside a fight, say in the story what you ask of it.",
	srd521.CharmMonsterSpell:              "A creature you can see within 30 feet makes a Wisdom saving throw, with Advantage while you or your allies fight it, or is Charmed by you for 1 hour and regards you as a friendly acquaintance. Your or your allies' damage ends it, and it then knows you charmed it. +1 creature for each slot level above 4. Outside a fight, say in the story what you ask of it.",
	srd521.ColorSpraySpell:                "Each creature in a 15-foot Cone from you makes a Constitution saving throw or is Blinded until the end of your next turn.",
	srd521.BlindnessDeafnessSpell:         "A creature you can see within 120 feet makes a Constitution saving throw or is Blinded or Deafened (your choice) for 1 minute; no Concentration. At the end of each of its turns it saves again, ending the spell on itself on a success. +1 creature for each slot level above 2." + laterSaves,
	srd521.ChainLightningSpell:            "A creature or object you can see within 150 feet and up to three others within 30 feet of it, even beyond your own range and sight, each make a Dexterity saving throw, taking 10d8 Lightning damage, or half on a success; an object has no Dexterity score and takes the whole roll. +1 other target for each slot level above 6. Each target is hit once.",
	srd521.CircleOfDeathSpell:             "Each creature in a 60-foot-radius Sphere at a ruled point within 150 feet makes a Constitution saving throw, taking 8d8 Necrotic damage, or half on a success; +2d8 for each slot level above 6. Consumes nothing: it needs powder of crushed black pearl you own worth 500+ GP.",
	srd521.BlackTentaclesSpell:            "A 20-foot square of ground at a ruled point within 90 feet fills with tentacles and becomes Difficult Terrain; concentration up to 1 minute. Each creature in it makes a Strength saving throw, taking 3d6 Bludgeoning damage and becoming Restrained until the spell ends on a failure. A creature saves once per turn when it enters or ends its turn there. A Restrained creature can use an action for a Strength (Athletics) check against your spell save DC to break free. Outside a fight you let each turn come with `black-tentacles:next-turn`.",
	srd521.DisintegrateSpell:              "A creature you can see within 60 feet makes a Dexterity saving throw, taking 10d6 + 40 Force damage on a failure and nothing on a success; +3d6 for each slot level above 6. A creature this damage reduces to 0 Hit Points is disintegrated: nothing but fine dust remains. The ray can hit a creation of magical force instead, such as a Wall of Force, or a nonmagical object: one that is Large or smaller turns to dust, and a 10-foot Cube of a bigger one.",
	srd521.EldritchBlastSpell:             "A beam of crackling energy: a ranged spell attack against a creature or an object you can see within 120 feet, dealing 1d10 Force damage on a hit. Two beams at character level 5, three at 11 and four at 17, each its own attack roll. Name one target to send every beam at it, or one entry for each beam.",
	srd521.FingerOfDeathSpell:             "A creature you can see within 60 feet makes a Constitution saving throw, taking 7d8 + 30 Necrotic damage on a failure and half on a success. A Humanoid it kills rises as a Zombie at the start of your next turn, or at once outside a fight. It stays until something destroys it, joins your fights and follows your spoken orders within 60 feet, attack or dodge, which take no action.",
	srd521.FreezingSphereSpell:            "Each creature in a 60-foot-radius Sphere at a ruled point within 300 feet makes a Constitution saving throw, taking 10d6 Cold damage, or half on a success; +1d6 for each slot level above 6. Where it strikes a body of water, a 30-foot square of the surface freezes 6 inches deep for 1 minute and traps whoever swims there: Restrained until a Strength (Athletics) check as an action, against your spell save DC, or until the ice is gone.",
	srd521.HoldMonsterSpell:               "A creature you can see within 90 feet makes a Wisdom saving throw or is Paralyzed; concentration up to 1 minute. At the end of each of its turns it saves again, ending the spell on itself on a success. +1 target for each slot level above 5." + laterSaves,
	srd521.MagicMissileSpell:              "Three darts of magical force, each at a creature you can see within 120 feet, each dealing 1d4 + 1 Force damage; they strike at once and never miss. +1 dart for each slot level above 1. Name one creature to send every dart at it, or one entry for each dart.",
	srd521.PowerWordStunSpell:             "A creature you can see within 60 feet with 150 Hit Points or fewer is Stunned; one with more has its Speed reduced to 0 until the start of your next turn. No saving throw at first. A Stunned creature saves Constitution at the end of each of its turns, ending the spell on itself on a success. Neither you nor Dispel Magic can end it." + laterSaves,
	srd521.ScorchingRaySpell:              "Three rays of fire, each a ranged spell attack against a creature you can see within 120 feet: 2d6 Fire damage on a hit. +1 ray for each slot level above 2. Name one creature to send every ray at it, or one entry for each ray.",
	srd521.ShatterSpell:                   "Each creature in a 10-foot-radius Sphere at a ruled point within 60 feet makes a Constitution saving throw, taking 3d8 Thunder damage, or half on a success; +1d8 for each slot level above 2.",
	srd521.SorcerousBurstSpell:            "A ranged spell attack against a creature or object within 120 feet: 1d8 damage of a type you choose (Acid, Cold, Fire, Lightning, Poison, Psychic or Thunder), with more dice at total levels 5, 11 and 17. Each d8 that shows an 8 lets you roll one more d8 and add it, up to your spellcasting modifier in extra dice for the cast.",
	srd521.SunburstSpell:                  "Each creature in a 60-foot-radius Sphere at a ruled point within 150 feet makes a Constitution saving throw, taking 12d6 Radiant damage and becoming Blinded for 1 minute on a failure, or half damage on a success. A Blinded creature saves again at the end of each of its turns, or outside a fight every 6 seconds. A fully contained, explicitly measured current spell-created Darkness sphere ends regardless of its spell level; disjoint darkness remains. Partial clipping is unavailable.",
	srd521.VitriolicSphereSpell:           "Each creature in a 20-foot-radius Sphere at a ruled point within 150 feet makes a Dexterity saving throw, taking 10d4 Acid damage now and 5d4 Acid damage at the end of its next turn on a failure, or half of the first damage and nothing later on a success; +2d4 to the first damage for each slot level above 4. Outside a fight the later damage follows at once.",
	srd521.ProtectionFromEvilAndGoodSpell: "A willing creature you touch, concentration up to 10 minutes: Aberrations, Celestials, Elementals, Fey, Fiends and Undead have Disadvantage on attack rolls against it and can't give it the Charmed or Frightened condition. Consumes a flask of Holy Water you own recorded at 25 GP or more. Edda’s limit: yourself and your own characters.",
	srd521.DispelEvilAndGoodSpell:         "Self, concentration up to 1 minute: Celestials, Elementals, Fey, Fiends and Undead have Disadvantage on attack rolls against you. Break Enchantment and Dismissal are Magic actions that end the spell.",
	srd521.ResilientSphereSpell:           "Enclose one Large or smaller creature or object within 30 feet. A willing creature or object is enclosed without a roll; an unwilling creature makes a Dexterity save. Concentration up to one minute. Nothing passes through the sphere, in or out, and nothing damages it. The creature inside can take an action to roll it at up to half its Speed.",
	srd521.PrayerOfHealingSpell:           "A 10 minute casting: up to five of your own characters that stay within 30 feet for the whole casting each regain 2d8 plus your spellcasting modifier Hit Points, plus 1d8 for each slot level above 2, from one shared roll. A character can't benefit again until its own Long Rest completes. Eligible recipients gain the Short Rest benefit and may choose to spend their Hit Dice afterward. Outside encounters only.",
	srd521.RaiseDeadSpell:                 "A 1 hour casting: a dead creature you touch returns with 1 Hit Point if it died no more than 10 days ago (Gentle Repose days don't count), was not Undead when it died, its spirit is willing and its body keeps every part it needs to live. It neutralizes the poisons the creature died with and closes mortal wounds, restores no missing body part, and leaves a -4 penalty on every D20 Test that each of the creature's completed Long Rests reduces by 1. Consumes a diamond you own recorded at 500 GP or more. Outside encounters only.",
	srd521.RemoveCurseSpell:               "A creature you touch is freed from every curse on it: a curse one of your characters carries, a creature's Geas, Bestow Curse or Hex. Or touch a cursed magic item its owner is attuned to: the Attunement ends, so the item can be taken off or discarded, and the item keeps its curse. Only a curse with a recorded source counts; no other spell is a curse. It also restores what Modify Memory changed.",
	srd521.GreaterRestoration:             "A creature you touch loses one chosen effect: the Charmed or Petrified condition from every source, one Exhaustion level, one curse, its Attunement to one cursed magic item, every reduction to one ability score, or one reduction to its Hit Point maximum, which heals nothing. A cursed item keeps its curse. Outside a fight it also frees a creature from a Geas or a Befuddlement, or restores what Modify Memory changed. Edda’s limit otherwise: yourself and your own characters. Consumes diamond dust worth 100+ GP.",
}

// living drops dead characters, and any whose 0-HP state is unreadable.
func living(characters []CohortTarget) []CohortTarget {
	return slices.DeleteFunc(characters, func(t CohortTarget) bool {
		saves, err := srd521.DecodeDeathSaves(t.Raw)
		return err != nil || saves.Dead
	})
}

// restorable lists what Greater Restoration's choice can end on one character:
// the Charmed or Petrified condition, one Exhaustion level, or each curse,
// reduced ability score and reduction to its Hit Point maximum separately, so
// exactly one is chosen.
func restorable(t CohortTarget, choice string) []CohortTarget {
	var out []CohortTarget
	held := func(id uuid.UUID, kind, instance, detail string) {
		out = append(out, CohortTarget{ID: id, Holder: t.ID, Kind: kind, Instance: instance, Name: t.Name, Detail: detail, Raw: t.Raw, UpdatedAt: t.UpdatedAt})
	}
	switch choice {
	case srd521.ConditionCharmed, srd521.ConditionPetrified:
		if conditions, err := srd521.DecodeConditions(t.Raw); err == nil && conditions.Has(choice) {
			return []CohortTarget{t}
		}
	case srd521.GreaterRestorationExhaustion:
		if e, err := srd521.DecodeExhaustion(t.Raw); err == nil && e.Level() > 0 {
			return []CohortTarget{t}
		}
	case srd521.RestoreHPMaximum:
		reductions, err := srd521.DecodeHPMaxReductions(t.Raw)
		if err != nil {
			return nil
		}
		for _, r := range reductions {
			if id, err := uuid.Parse(r.ID); err == nil {
				held(id, "reduction", "", fmt.Sprintf(" (Hit Point maximum lowered by %d)", r.Amount))
			}
		}
	case srd521.GreaterRestorationCurse:
		curses, err := srd521.DecodeCurses(t.Raw)
		if err != nil {
			return nil
		}
		for _, c := range curses {
			if id, err := uuid.Parse(c.ID); err == nil {
				held(id, "curse", "", " ("+c.Name()+" curse)")
			}
		}
	case srd521.GreaterRestorationAbility:
		reductions, err := srd521.DecodeAbilityReductions(t.Raw)
		if err != nil {
			return nil
		}
		// Every reduction to one score is one choice, named by the score.
		var seen []string
		for _, r := range reductions {
			if !slices.Contains(seen, r.Ability) {
				seen = append(seen, r.Ability)
				held(uuid.NewSHA1(t.ID, []byte(srd521.AbilityReductionsKey+":"+r.Ability)), "reduction", r.Ability, fmt.Sprintf(" (%s lowered by %d)", srd521.AbilityLabel(r.Ability), srd521.AbilityReductionTotal(reductions, r.Ability)))
			}
		}
	}
	return out
}

func prepareSpellCohort(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	result, err := prepareCohortCast(ctx, database, campaign, pc, intent, nil, lock)
	if err == nil && result.IsCohortCast() {
		if note := strainNote(pc.Stats, result.CastLevels(result.Preview.Intent)); note != "" {
			result.Preview.Options = append(result.Preview.Options, note)
		}
	}
	return result, err
}

// prepareCohortCast prepares a casting, or with held the spell that a Contingency
// held, which takes effect whatever its caster can do now.
func prepareCohortCast(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, held *ItemCast, lock bool) (*StoredAction, error) {
	preview, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	preview.Intent = intent
	result := &StoredAction{Preview: preview, SelfName: pc.Name}
	if !preview.Available && held == nil && !ofItself(intent.EntryID) {
		return result, nil
	}
	preview.Available, preview.Modifier = false, nil
	preview.Reason = "Choose one of your spells and its option."
	spell, choice, ok := srd521.ParseCohortEntry(intent.EntryID)
	if spell.ID == srd521.TrueStrikeSpell {
		preview.Available = false
		preview.Reason = "To cast True Strike, choose the equipped weapon and damage type in the True Strike weapon controls."
		return &StoredAction{Preview: preview}, nil
	}

	if !ok || intent.Ability != "" || intent.Skill != "" || (choice == "" && spell.ChoiceRequired() && spell.ID != srd521.CommuneNatureSpell) {
		return result, nil
	}
	// Magic Initiate's free cast has one level, so the player need not name it.
	if isInitiateFree(choice) && intent.SlotLevel == 0 {
		intent.SlotLevel = spell.Level
		preview.Intent = intent
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	item := held
	if err == nil {
		srd521.BindClassCasting(&envelope.Build, sheet, intent.EntryID)
		// A Cleric's own Wish needs no other name than the spell's.
		if held == nil && intent.ItemID == uuid.Nil && spell.ID == srd521.WishSpell && choice != srd521.WishRestDay && OwnWish(pc) == InterventionSource {
			intent.ItemID = InterventionSource
			preview.Intent = intent
		}
		if held != nil {
			spell = held.Casting.Supplied(spell)
		} else if intent.ItemID != uuid.Nil {
			var reason string
			if item, reason, err = readItemCast(ctx, database, campaign, pc, &envelope.Build, sheet, spell, intent.ItemID, intent.SlotLevel, lock); err != nil {
				return nil, err
			}
			if reason == "" {
				reason = item.quickly(intent, sheet, spell)
			}
			if reason == "" && len(srd521.MetamagicPicks(intent.EntryID)) > 0 {
				reason = "Metamagic can't change a spell cast from an item, nor one that a Wish duplicates."
			}
			if reason != "" {
				preview.Reason = reason
				return result, nil
			}
			// A scroll has one level and a charged item a lowest one, so the player
			// need not name it.
			if intent.SlotLevel == 0 {
				intent.SlotLevel = item.Casting.Level
				preview.Intent = intent
			}
			// It supplies the spell without the components it waives.
			spell = item.Casting.Supplied(spell)
		}
		srd521.BindItemCasting(&envelope.Build, sheet, intent.EntryID, item.casting())
	}
	if err != nil || !srd521.IsSpellCohortFixture(sheet) || pc.UserID != campaign.CreatedBy || !srd521.CohortEntitledFor(&envelope.Build, srd521.CasterClassLevel(sheet), spell, choice) {
		preview.Reason = spell.Label + " is not available to this caster."
		if err == nil && choice == srd521.CohortIntervention {
			// Divine Intervention says what it needs.
			preview.Reason = srd521.DivineInterventionReason(&envelope.Build, srd521.CasterClassLevel(sheet), spell, intent.SlotLevel)
		}
		if err == nil && item != nil {
			preview.Reason = cmp.Or(srd521.CohortAccessReasonAt(&envelope.Build, srd521.CasterClassLevel(sheet), spell, choice, intent.SlotLevel), preview.Reason)
		}
		return result, nil
	}
	if spell.ID == srd521.GlibnessSpell && choice == "" && intent.SlotLevel == 0 {
		now, err := ReadSpellClock(ctx, database, campaign.ID)
		if err != nil {
			return nil, err
		}
		turn, err := readGlibnessTurn(ctx, database, campaign.ID)
		if err != nil {
			return nil, err
		}
		if choices := GlibnessChoices(pc.Stats, now, turn); len(choices) > 0 {
			preview.Reason = "Choose a Glibness option:"
			for _, c := range choices {
				preview.Reason += " /spell glibness:" + c.ID + " — " + c.Label
			}
			return result, nil
		}
	}
	if spell.ID == srd521.SpeakDeadSpell && choice == "" && intent.SlotLevel == 0 {
		if now, err := ReadSpellClock(ctx, database, campaign.ID); err != nil {
			return nil, err
		} else if choices := DeadChoices(pc.Stats, now); len(choices) > 0 {
			preview.Reason = "Choose a live Speak with Dead question:"
			for _, c := range choices {
				preview.Reason += " /spell speak-with-dead:" + c.ID + " — " + c.Label + "."
			}
			return result, nil
		}
	}
	if spell.ID == srd521.ContactOtherPlaneSpell && choice == "" && intent.SlotLevel == 0 {
		if now, err := ReadSpellClock(ctx, database, campaign.ID); err != nil {
			return nil, err
		} else if choices := ContactChoices(pc.Stats, now); len(choices) > 0 {
			preview.Reason = "Choose a live Contact Other Plane question:"
			for _, c := range choices {
				preview.Reason += " /spell contact-other-plane:" + c.ID + " — " + c.Label + "."
			}
			return result, nil
		}
	}
	if r := readLoreRuling(pc.Stats, pc.CurrentLocationID); r != nil && spell.ID == srd521.LegendLoreSpell && choice == "" {
		preview.Reason = "Choose a subject named or described in your private GM ruling."
		for _, c := range r.Choices() {
			preview.Reason += " " + castCommand(intent, item, spell, c.ID) + " — " + c.Label + "."
		}
		return result, nil
	}
	if spell.ID == srd521.SeemingSpell && (intent.SlotLevel < 5 || len(srd521.MetamagicPicks(intent.EntryID)) > 0) {
		preview.Reason = "Cast Seeming with a level 5 or higher slot and no Metamagic."
		return result, nil
	}
	if spell.ID == srd521.DisguiseSelfSpell && ((choice == srd521.CohortMaskOfManyFaces) != (intent.SlotLevel == 0) || len(srd521.MetamagicPicks(intent.EntryID)) > 0) {
		preview.Reason = "Cast Disguise Self with a spell slot, or through Mask of Many Faces without one. Metamagic can't be used with it."
		return result, nil
	}
	if spell.ID == srd521.SilentImageSpell && ((choice == "") != srd521.DepictionInitialSlot(spell.ID, intent.SlotLevel) || len(srd521.MetamagicPicks(intent.EntryID)) > 0) {
		preview.Reason = "Cast Silent Image with a spell slot, or through Misty Visions without one. Moving your image takes no slot. Metamagic can't be used with it."
		return result, nil
	}
	if spell.ID == srd521.EnthrallSpell && intent.SlotLevel < 2 {
		preview.Reason = "Cast Enthrall with a level 2 or higher slot."
		return result, nil
	}
	if spell.ID == srd521.MajorImageSpell && ((choice == "") != srd521.DepictionInitialSlot(spell.ID, intent.SlotLevel) || len(srd521.MetamagicPicks(intent.EntryID)) > 0) {
		preview.Reason = "Cast Major Image with a level 3 or higher slot. Moving your image takes no slot. Metamagic can't be used with it."
		return result, nil
	}
	if (spell.ID == srd521.DancingLightsSpell || spell.ID == srd521.MageHandSpell) && (intent.SlotLevel != 0 || len(srd521.MetamagicPicks(intent.EntryID)) > 0) {
		preview.Reason = "Choose this cantrip without a slot or Metamagic."
		return result, nil
	}
	if spell.ID == srd521.MinorIllusionSpell && len(srd521.MetamagicPicks(intent.EntryID)) > 0 {
		preview.Reason = "Metamagic can't be used with Minor Illusion."
		return result, nil
	}
	if spell.ID == srd521.CommuneNatureSpell && choice == "" {
		preview.Reason = "Choose exactly three distinct categories from settlements, portals, creature, water, and one prevalent kind (plant, mineral, or beast). Example: " + castCommand(intent, item, spell, "settlements,creature,water")
		if item == nil {
			preview.Reason += "; for a Ritual use /spell commune-with-nature:ritual-settlements,creature,water without a slot"
		}
		preview.Reason += "."
		return result, nil
	}
	casting := envelope.Build.Casting
	if spell.ID == srd521.DispelMagicLow && (intent.SlotLevel < 3 || len(srd521.MetamagicPicks(intent.EntryID)) > 0) {
		preview.Reason = "Cast Dispel Magic with a level 3 or higher slot and no Metamagic."
		return result, nil
	}
	srd521.InitiateCastSheet(sheet, &envelope.Build, intent.EntryID)
	now, err := ReadSpellClock(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	// This is a fresh projection, so attach only the Innate Sorcery effect
	// active at the same authoritative clock used by confirmation.
	srd521.ApplyInnateSorcery(&envelope.Build, sheet, now)
	// Metamagic is priced against the spell as printed and the turn so far.
	var metamagic *CohortMetamagic
	picks := srd521.MetamagicPicks(intent.EntryID)
	var dragon srd521.DragonCast
	if spell.ID == srd521.SummonDragonSpell {
		dragon, _ = srd521.ParseDragonCast(choice)
		if srd521.HasDragonCompanion(&envelope.Build, srd521.SorcererLevel(sheet)) {
			spell.Costly, spell.MaterialText = false, ""
		}
	}
	if len(picks) > 0 {
		encounter, readErr := ReadEncounter(ctx, database, campaign.ID)
		if readErr != nil {
			return nil, readErr
		}
		active := encounter != nil && encounter.Status == "active"
		cast := srd521.MetamagicCast{Spell: spell, Choice: choice, PaidSlot: intent.SlotLevel, Waive: srd521.MetamagicWaiver(picks), Transmutation: srd521.MetamagicTransmutation(picks)}
		if active {
			cast.OwnUnspentTurn = encounter.Active().ID == pc.ID && !encounter.Budget.ApotheosisUsed
			cast.LeveledSpellThisTurn, cast.QuickenedThisTurn = encounter.Budget.LeveledCast || encounter.Budget.SpellSlotSpent, encounter.Budget.Quickened
		}
		priced, planErr := srd521.PlanMetamagic(&envelope.Build, sheet, srd521.MetamagicOptionNames(picks), cast)
		switch {
		case !spell.NeedsComponents(choice):
			preview.Reason = "Metamagic modifies a spell as you cast it; this option casts nothing."
			return result, nil
		case planErr != nil:
			preview.Reason = strings.ToUpper(planErr.Error()[:1]) + planErr.Error()[1:] + "."
			return result, nil
		case srd521.HasMetamagic(picks, "extended-spell") && spell.ID == srd521.GreaseSpell && !active:
			preview.Reason = "Extended Spell on Grease requires an encounter that tracks the Ground zone duration."
			return result, nil
		case srd521.HasMetamagic(picks, "quickened-spell") && !active:
			preview.Reason = "Quickened Spell changes the casting time, which only an active encounter tracks."
			return result, nil
		}
		metamagic = &CohortMetamagic{Plan: priced, Picks: picks}
		if metamagic.Has("quickened-spell") {
			spell.Casting = srd521.CastingBonusAction
		}
	}
	// A cantrip works at its caster's level: a scribed scroll keeps its scribe's.
	level := pc.Level
	if item != nil && item.Scroll != nil && spell.Level == 0 {
		level = item.Scroll.CantripLevel(pc.Level)
	}
	rangeFeet := srd521.CohortRange(spell, level)
	// Improved Potent Spellcasting lengthens a Druid cantrip's range.
	extended := srd521.PotentRange(sheet, spell, rangeFeet)
	extended += srd521.EldritchSpearBonus(sheet, spell, rangeFeet)
	if metamagic.Has("distant-spell") {
		extended, _ = srd521.DistantSpellRange(spell, extended)
	}
	spell.RangeFeet += extended - rangeFeet
	rangeFeet = extended
	if srd521.FamiliarDelivers(spell) {
		if encounter, readErr := ReadEncounter(ctx, database, campaign.ID); readErr != nil {
			return nil, readErr
		} else if encounter != nil && encounter.Status == "active" && slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool { return encounter.TouchedBy(a.ID) != nil }) {
			// applyCohortEncounter keeps the creatures that the caster or the familiar can touch.
			rangeFeet = srd521.FamiliarTouchFeet + srd521.CohortRange(spell, level)
		}
	}
	plan := &CohortPlan{EvokerPotentSave: srd521.EvokerPotentSaveEligible(sheet, spell), Spell: spell, Choice: choice, Level: level, MaxTargets: spell.MaxTargets, Metamagic: metamagic, Item: item}
	if item == nil && ownsGear(pc.Stats) && materialReplaced(&envelope.Build, spell, choice) {
		casting.Focus = false
	}
	if !casting.Focus && materialReplaced(&envelope.Build, spell, choice) {
		if plan.Focus, err = materialOnHand(ctx, database, campaign.ID, pc, &envelope.Build, spell, choice, lock); err != nil {
			return nil, err
		}
		casting.Focus = plan.Focus.ID != uuid.Nil
	}
	if !casting.Focus && srd521.SpeciesMaterial(&envelope.Build, pc.Level, spell.ID) {
		casting.Focus, plan.SpeciesMaterial = true, true
	}

	self := CohortTarget{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}
	characters := func(needs cohortNeeds) ([]CohortTarget, error) {
		return readCohortCharacters(ctx, database, campaign, pc, needs, lock)
	}
	touch := cohortNeeds{rangeFeet: rangeFeet, willing: true}
	// blocked names a missing prerequisite other than a target.
	blocked := ""
	bare := *plan
	switch {
	case srd521.StoryUse(choice):
		blocked, err = prepareStory(ctx, database, campaign, pc, plan, self, intent.SlotLevel, now, lock)
	case spell.ID == srd521.WishSpell:
		blocked, err = prepareWish(ctx, database, campaign, pc, plan, self, now, lock)
	case spell.ID == srd521.ArcaneHandSpell:
		blocked, err = prepareArcaneHand(ctx, database, campaign, pc, sheet, plan, intent.SlotLevel, now, lock)
	case srd521.IsRestorationSpell(spell.ID):
		blocked, err = prepareRestoration(ctx, database, campaign, pc, plan, self, characters, rangeFeet, now, lock)
	case spell.ID == srd521.EnthrallSpell:
		blocked, err = prepareEnthrall(ctx, database, campaign, pc, plan, lock)
	case srd521.PlantTerrainChoice(choice):
		blocked = preparePlantTerrain(pc, plan, now)
	case spell.ID == srd521.AnimalMessengerSpell:
		blocked, err = prepareMessenger(ctx, database, campaign, pc, plan, self, now, lock)
	case spell.ID == srd521.MeldStoneSpell:
		blocked, err = prepareMeld(ctx, database, campaign, pc, plan, self, now)
	case srd521.DominateOrder(choice):
		blocked, err = prepareDominateOrder(ctx, database, campaign, pc, plan, casting, now)
	case srd521.Compels(choice):
		blocked, err = prepareCompulsion(ctx, database, campaign, pc, plan, self, casting, now)
	case srd521.ConjuredChoice(choice):
		blocked, err = prepareConjured(ctx, database, campaign, pc, plan, self)
	case spell.ID == srd521.DispelMagicLow:
		preview.Options = append(preview.Options, "Spells cast at or below your slot's level end. Each higher spell needs its own "+srd521.AbilityLabel(sheet.Spellcasting.Ability)+" check.")
		blocked, err = prepareDispelLow(ctx, database, campaign, pc, plan, self, intent.SlotLevel, lock)
	case srd521.FamiliarTouchEntry(intent.EntryID):
		if envelope.Build.Class != "wizard" || sheet.Spellcasting == nil || sheet.Spellcasting.Ability != "intelligence" || len(picks) > 0 {
			blocked = "Only a Wizard can deliver this spell through a familiar, without Metamagic."
		} else {
			blocked, err = prepareFamiliarTouch(ctx, database, campaign, pc, plan, now, lock)
		}
	case srd521.IsCoverage3Spell(spell.ID) || srd521.IsCoverage6SelfSpell(spell.ID):
		blocked, err = prepareCoverage3(ctx, database, campaign, pc, plan, casting, now)
	case srd521.IsCoverage4Spell(spell.ID):
		blocked, err = prepareCoverage4(ctx, database, campaign, pc, plan, casting, now, lock)
	case spell.ID != srd521.MessageSpell && srd521.IsRangerSpell(spell.ID):
		var handled bool
		if blocked, handled, err = prepareWave2(ctx, database, campaign, pc, plan, intent.SlotLevel, lock); err == nil && !handled {
			blocked, err = prepareRanger(ctx, database, campaign, pc, plan, intent.SlotLevel, rangeFeet, lock)
		}
	case spell.ID == srd521.GeasSpell:
		blocked, err = prepareGeas(ctx, database, campaign, pc, plan, now, lock)
	case spell.ID == srd521.DaylightSpell:
		blocked, err = prepareDaylight(ctx, database, campaign, pc, casting, plan, now, lock)
	case srd521.IsWardSpell(spell.ID):
		blocked, err = prepareWard(ctx, database, campaign, pc, plan, self, characters, rangeFeet, lock)
	case spell.ID == srd521.BeaconOfHopeSpell:
		blocked, err = prepareBeaconOfHope(ctx, database, campaign, pc, plan, self, rangeFeet, lock)
	case spell.ID == srd521.AlterSelfSpell:
		blocked = prepareAlterSelf(pc, plan, now, self)
	case srd521.ResizesObject(choice):
		blocked, err = prepareStory(ctx, database, campaign, pc, plan, self, intent.SlotLevel, now, lock)
	case spell.ID == srd521.EnlargeReduceSpell:
		blocked, err = resizeTargets(ctx, database, campaign, pc, plan, self, rangeFeet, now, lock)
	case srd521.IsBuffSpell(spell.ID):
		blocked, err = prepareBuff(ctx, database, campaign, pc, plan, intent.SlotLevel, rangeFeet, lock)
	case spell.ID == srd521.HallucinatoryTerrainSpell:
		blocked, err = prepareHallucinatoryTerrain(ctx, database, campaign, pc, plan, now, lock)
	case spell.ID == srd521.ResilientSphereSpell:
		if len(picks) > 0 {
			blocked = "Metamagic can't be used with Resilient Sphere."
		} else {
			plan.Targets, err = sphereTargets(ctx, database, campaign, pc, self, lock)
		}
	case spell.ID == srd521.PolymorphSpell:
		blocked, err = polymorphTargets(ctx, database, campaign, pc, plan, self, casting.Concentration, rangeFeet, lock)
	case spell.ID == srd521.SummonDragonSpell:
		blocked, err = prepareSummonDragon(ctx, database, campaign, pc, plan, rangeFeet, lock)
	case spell.ID == srd521.KnockSpell:
		conditions, conditionErr := casterConditions(ctx, database, campaign, pc)
		if conditionErr != nil {
			err = conditionErr
			break
		}
		if conditions.Has(srd521.ConditionBlinded) {
			blocked = "Knock requires a visible object."
			break
		}
		plan.MaxTargets = 1
		plan.Targets, err = readCohortObjects(ctx, database, campaign, pc, nil, cohortNeeds{rangeFeet: rangeFeet, visible: true}, lock)
		if err == nil {
			plan.Targets = slices.DeleteFunc(plan.Targets, func(t CohortTarget) bool {
				return t.Object == nil || !knockable(t.Object, now)
			})
			if len(plan.Targets) == 0 {
				blocked = "No visible object within 60 feet has a ruled lock, bar or obstruction for Knock."
			}
		}
	case spell.ID == srd521.ArcaneEyeSpell:
		blocked, err = prepareArcaneEye(ctx, database, campaign, pc, plan, casting, now)
	case spell.ID == srd521.DancingLightsSpell:
		blocked, err = prepareDancingLights(ctx, database, campaign, pc, plan, now, lock)
	case spell.ID == srd521.MageHandSpell:
		blocked, err = prepareMageHand(ctx, database, campaign, pc, plan, now, lock)
	case srd521.IsStorySpell(spell.ID) || spell.ID == srd521.DisintegrateSpell && choice == srd521.DisintegrateObject:
		blocked, err = prepareStory(ctx, database, campaign, pc, plan, self, intent.SlotLevel, now, lock)
	case srd521.IsArcaneUtility(spell.ID):
		blocked, err = prepareUtility(ctx, database, campaign, pc, plan, casting, rangeFeet, now, intent.SlotLevel, lock)
	case srd521.IsListSelfSpell(spell.ID):
		plan.Targets = []CohortTarget{self}
		if plan.Choice == srd521.GuardiansSpare {
			blocked, err = prepareSparedFoes(ctx, database, campaign, plan)
		}
	case srd521.IsCircleSpell(spell.ID):
		blocked, err = prepareCircle(ctx, database, campaign, pc, plan, casting, intent.SlotLevel, rangeFeet, now, lock)
	case spell.ID == srd521.HellishRebukeSpell:
		// It is cast only from the reaction window a foe's damaging hit opens.
		plan.Targets = []CohortTarget{self}
		blocked = HellishRebukeWindowReason
	case spell.ID == srd521.ShieldSpell:
		// It is cast only from the reaction window a foe's hit opens.
		plan.Targets = []CohortTarget{self}
		blocked = ShieldWindowReason
	case spell.ID == srd521.CounterspellSpell:
		// It is cast only from the reaction window a foe's spell opens.
		plan.Targets = []CohortTarget{self}
		blocked = CounterspellWindowReason
	case choice == srd521.CohortEnd:
		plan.Targets = []CohortTarget{self}
		conditions, decodeErr := casterConditions(ctx, database, campaign, pc)
		if decodeErr != nil {
			blocked = "Your conditions are unreadable."
		} else {
			blocked = srd521.WardingBondDismissal(casting.SpellCohort.Bond, pc.ID.String(), conditions.IsIncapacitated(), now)
		}
	case choice == srd521.CohortSense || choice == srd521.CohortStudyAura:
		plan.Targets = []CohortTarget{self}
		if c := casting.Concentration; c == nil || c.Spell != spell.ID || c.StartedAt > now || c.ExpiresAt <= now {
			blocked = spell.Label + " concentration is required."
		} else if spell.ID == srd521.DetectMagicID {
			// toldPlays takes over a casting that the storyteller answers.
			blocked = "Study with Detect Magic to see the auras that the GM recorded here."
		}
	case spell.ID == srd521.HeroismSpell:
		plan.Targets = []CohortTarget{self}
		if encounter, readErr := ReadEncounter(ctx, database, campaign.ID); readErr != nil {
			err = readErr
		} else if encounter == nil || encounter.Status != "active" {
			blocked = "Heroism needs an active encounter: its Temporary Hit Points come at the start of your turns, which are tracked only there."
		}
	case spell.ID == srd521.SendingSpell:
		stage := ReadSending(pc.Stats)
		if choice == srd521.MessageReadReply {
			if stage.Last == nil || !ValidSending(stage.Last.Reply) {
				blocked = "No private Sending reply has arrived."
				break
			}
			plan.Targets = []CohortTarget{self}
			plan.Sending = &stage
			break
		}
		c := stage.Contact
		if c == nil || !c.Valid() || !ValidSending(stage.Draft) || pc.CurrentLocationID == nil || c.Scene != *pc.CurrentLocationID || c.At != now {
			blocked = "No current authorized Sending contact and draft."
			break
		}
		var target *CohortTarget
		var scene uuid.UUID
		target, scene, err = SendingKnownCreature(ctx, database, campaign.ID, pc.ID, c.Recipient, lock)
		if err != nil {
			break
		}
		if target == nil || scene != c.To {
			blocked = "No current authorized Sending contact and draft."
			break
		}
		if c.Witness != uuid.Nil {
			var witness *CohortTarget
			witness, _, err = SendingKnownCreature(ctx, database, campaign.ID, pc.ID, c.Witness, lock)
			if err != nil {
				break
			}
			if witness == nil {
				blocked = "No current authorized Sending contact and draft."
				break
			}
		}
		plan.Targets = []CohortTarget{*target}
		plan.Sending = &stage
	case spell.ID == srd521.MessageSpell:
		stage := ReadMessageState(pc.Stats)
		if choice == srd521.MessageReadReply {
			plan.Targets = []CohortTarget{self}
			if stage.Last == nil || !ValidWhisper(stage.Last.Reply) {
				blocked = "No private reply has arrived."
				break
			}
			plan.Message = &stage
			break
		}
		if choice == srd521.MessageDismiss {
			plan.Targets = []CohortTarget{self}
			if stage.Last == nil || now < stage.Last.SentAt || now >= stage.Last.ExpiresAt {
				blocked = "No active Message to dismiss."
				break
			}
			conditions, readErr := srd521.DecodeConditions(pc.Stats)
			if readErr != nil || conditions.IsIncapacitated() {
				blocked = "Message can be dismissed only while not Incapacitated."
				break
			}
			plan.Message = &stage
			break
		}

		if stage.Path == nil || !stage.Path.Passes() || !ValidWhisper(stage.Draft) ||
			pc.CurrentLocationID == nil || stage.Path.Scene != *pc.CurrentLocationID || stage.Path.At != now {
			blocked = "No current authorized Message path and draft."
			break
		}
		var known []CohortTarget
		known, err = readCohortCreatures(ctx, database, campaign, pc, cohortNeeds{anywhere: true}, lock)
		if err != nil {
			break
		}
		for _, t := range known {
			if t.ID == stage.Path.Recipient && t.Distance == *stage.Path.Distance && (stage.Path.Barrier != "open" || t.Cover != "total") {
				plan.Targets = []CohortTarget{t}
				break
			}
		}
		if len(plan.Targets) == 0 {
			blocked = "No current authorized Message path and draft."
			break
		}
		plan.Message = &stage
	case spell.ID == srd521.MagicAuraSpell:
		var target *CohortTarget
		plan.MagicAura, target, err = ReadMagicAuraTarget(ctx, database, campaign, pc, self, now, lock)
		if err != nil {
			break
		}
		if target == nil {
			if blocked = "No authorized touch for a willing creature or an unattended object."; choice == "" {
				blocked = "Choose what the creature or the object that you touch should seem to be."
			}
			break
		}
		if plan.MagicAura.Mode == "false-aura" {
			if !srd521.ValidFalseAura(choice) {
				blocked = "Choose how the touched object should appear."
				break
			}
			plan.MagicAura.FalseAura = choice
		} else if choice != "" {
			kind, ok := srd521.MagicMaskChoice(choice)
			if !ok || plan.MagicAura.ActualType == "" || kind == plan.MagicAura.ActualType {
				blocked = "Choose a different creature type for the willing touched creature with a pinned actual type."
				break
			}
			plan.MagicAura.MaskType = kind
		}
		plan.Targets = []CohortTarget{*target}
	case spell.ID == srd521.DetectThoughtsSpell:
		plan.Targets = []CohortTarget{self}
		if choice == srd521.CohortReadThoughts || choice == srd521.CohortReadThoughtsAgain || choice == srd521.CohortProbeThoughts {
			c := casting.Concentration
			follow := choice == srd521.CohortReadThoughtsAgain || choice == srd521.CohortProbeThoughts
			plan.Targets = nil
			if follow && (c == nil || c.Spell != spell.ID || c.StartedAt > now || c.ExpiresAt <= now) {
				blocked = "Detect Thoughts concentration is required."
				break
			}
			var target *CohortTarget
			plan.SurfaceThought, target, err = ReadSurfaceThought(ctx, database, campaign, pc, c, follow, now, lock)
			if err != nil {
				break
			}
			if target == nil {
				blocked = "No current surface thought is available to read."
				break
			}
			plan.Targets = []CohortTarget{*target}
			if choice == srd521.CohortProbeThoughts {
				a := ReadThoughtAttention(pc.Stats)
				encounter, readErr := ReadEncounter(ctx, database, campaign.ID)
				if readErr != nil {
					err = readErr
					break
				}
				if encounter == nil || !ProbeAttention(encounter, pc.ID, a, plan.SurfaceThought, c) {
					blocked = "Probe the same known creature on the next turn after reading its surface thought."
					break
				}
				plan.ThoughtAttention = &a
			}
			if follow {
				break
			}
		}
		blocked, err = plan.readCopper(ctx, database, campaign.ID, pc.ID, lock)
	case srd521.DispelEvilUse(choice):
		if c := casting.Concentration; c == nil || c.Spell != spell.ID || c.StartedAt > now || c.ExpiresAt <= now {
			plan.Targets, blocked = []CohortTarget{self}, "Dispel Evil and Good concentration is required."
			break
		}
		blocked, err = prepareDispelEvil(ctx, database, campaign, pc, plan, self, now, lock)
	case spell.ID == srd521.DetectMagicID || spell.ID == srd521.DetectEvilGoodSpell || spell.ID == srd521.DetectPoisonSpell || spell.ID == srd521.AuraOfLifeSpell || spell.ID == srd521.DivineFavorSpell || spell.ID == srd521.DispelEvilAndGoodSpell:
		plan.Targets = []CohortTarget{self}
	case spell.ID == srd521.ShieldOfFaithSpell:
		plan.Targets, err = faithTargets(ctx, database, campaign, pc, self, rangeFeet, lock)
	case spell.ID == srd521.DivineSmiteSpell || spell.ID == srd521.SearingSmiteSpell || spell.ID == srd521.ShiningSmiteSpell:
		plan.Targets, blocked, err = smiteTargets(ctx, database, campaign, pc, spell, lock)
	case spell.ID == srd521.CureWoundsSpell:
		needs := cohortNeeds{rangeFeet: rangeFeet}
		var found, creatures []CohortTarget
		if found, err = characters(needs); err == nil {
			creatures, err = readCohortCreatures(ctx, database, campaign, pc, needs, lock)
		}
		plan.Targets = append(append([]CohortTarget{self}, living(found)...), creatures...)
	case spell.ID == srd521.HealSpell:
		needs := cohortNeeds{rangeFeet: rangeFeet, visible: true}
		var found, creatures []CohortTarget
		if found, err = characters(needs); err == nil {
			creatures, err = readCohortCreatures(ctx, database, campaign, pc, needs, lock)
		}
		plan.Targets = slices.Concat([]CohortTarget{self}, living(found), creatures)
	case spell.ID == srd521.DeathWardSpell:
		var found []CohortTarget
		found, err = characters(cohortNeeds{rangeFeet: rangeFeet})
		plan.Targets = append([]CohortTarget{self}, living(found)...)
	case spell.ID == srd521.MassCureWoundsSpell:
		point := spellPoint(pc.Stats, pc.CurrentLocationID)
		if len(point) == 0 {
			blocked = "Mass Cure Wounds needs a ruled point you can see within 60 feet."
			break
		}
		needs := cohortNeeds{anywhere: true}
		var found, creatures []CohortTarget
		if found, err = characters(needs); err == nil {
			creatures, err = readCohortCreatures(ctx, database, campaign, pc, needs, lock)
		}
		plan.Targets = slices.DeleteFunc(append(append([]CohortTarget{self}, living(found)...), creatures...), func(t CohortTarget) bool {
			return !slices.Contains(point, t.ID)
		})
	case spell.ID == srd521.RevivifySpell:
		var found, remains []CohortTarget
		if found, err = characters(cohortNeeds{rangeFeet: rangeFeet}); err == nil {
			remains, err = readCohortRemains(ctx, database, campaign, pc, rangeFeet, lock)
		}
		if err != nil {
			break
		}
		// Only a death known to be recent enough is offered.
		plan.Targets = slices.DeleteFunc(append(found, remains...), func(t CohortTarget) bool {
			saves, decodeErr := srd521.DecodeDeathSaves(t.Raw)
			return (t.Kind == "character" && (decodeErr != nil || !saves.Dead)) || !srd521.Revivable(t.Raw, now)
		})
		if plan.Material, err = plan.costly(ctx, database, campaign.ID, pc.ID, srd521.RevivifyDiamondID, srd521.RevivifyDiamondMinGP, lock); err == nil && plan.Material == nil {
			blocked = "Revivify consumes a diamond you own recorded at 300 GP or more."
		}
	case spell.ID == srd521.ProtectionFromEvilAndGoodSpell:
		var found []CohortTarget
		if found, err = characters(touch); err != nil {
			break
		}
		plan.Targets = []CohortTarget{self}
		for _, t := range found {
			if t.HP > 0 {
				plan.Targets = append(plan.Targets, t)
			}
		}
		if plan.Material, err = plan.costly(ctx, database, campaign.ID, pc.ID, srd521.HolyWaterID, srd521.HolyWaterMinGP, lock); err == nil && plan.Material == nil {
			blocked = "Protection from Evil and Good consumes a flask of Holy Water you own recorded at 25 GP or more."
		}
	case spell.ID == srd521.RaiseDeadSpell:
		var found, remains []CohortTarget
		if found, err = characters(cohortNeeds{rangeFeet: rangeFeet}); err == nil {
			remains, err = readCohortRemains(ctx, database, campaign, pc, rangeFeet, lock)
		}
		if err != nil {
			break
		}
		// Only a creature known to be raisable is offered: a recorded death within
		// ten days, and a full ruling of its state. A refusal never says which
		// fact failed.
		plan.Targets = slices.DeleteFunc(append(found, remains...), func(t CohortTarget) bool {
			saves, decodeErr := srd521.DecodeDeathSaves(t.Raw)
			return (t.Kind == "character" && (decodeErr != nil || !saves.Dead)) || !srd521.Raisable(t.Raw, now)
		})
		if plan.Material, err = plan.costly(ctx, database, campaign.ID, pc.ID, srd521.RevivifyDiamondID, srd521.RaiseDeadDiamondMinGP, lock); err == nil && plan.Material == nil {
			blocked = "Raise Dead consumes a diamond you own recorded at 500 GP or more."
		}
	case spell.ID == srd521.AnimateDeadSpell || spell.ID == srd521.CreateUndeadSpell:
		blocked, err = prepareRaising(ctx, database, campaign, pc, plan, intent.SlotLevel, now, lock)
	case spell.ID == srd521.FindFamiliarSpell:
		blocked, err = prepareFamiliar(ctx, database, campaign, pc, plan, lock)
	case spell.ID == srd521.GuardianOfFaithSpell:
		blocked = prepareGuardian(pc, plan)
	case spell.ID == srd521.FindSteedSpell:
		blocked, err = prepareSteed(ctx, database, campaign, pc, plan, lock)
	case spell.ID == srd521.AnimateObjectsSpell:
		blocked, err = prepareAnimateObjects(ctx, database, campaign, pc, plan, sheet)
	case spell.ID == srd521.GiantInsectSpell:
		blocked = prepareGiantInsect(pc, plan)
	case spell.ID == srd521.GreaterRestoration:
		var found []CohortTarget
		if found, err = characters(cohortNeeds{rangeFeet: rangeFeet}); err != nil {
			break
		}
		found = living(found)
		for _, t := range append([]CohortTarget{self}, found...) {
			plan.Targets = append(plan.Targets, restorable(t, choice)...)
		}
		if slices.Contains([]string{srd521.ConditionCharmed, srd521.GreaterRestorationMemory, srd521.GreaterRestorationMind}, choice) {
			var held []CohortTarget
			if held, err = restorableCreatures(ctx, database, campaign, pc, choice, rangeFeet, now, lock); err != nil {
				break
			}
			plan.Targets = append(plan.Targets, held...)
		}
		if choice == srd521.GreaterRestorationCurse {
			var items []CohortTarget
			if items, err = readCohortItems(ctx, database, campaign, pc, cursedAttunements, found, lock); err != nil {
				break
			}
			for _, t := range items {
				t.Detail = " (cursed item; ends the Attunement)"
				plan.Targets = append(plan.Targets, t)
			}
		}
		if plan.Material, err = plan.costly(ctx, database, campaign.ID, pc.ID, srd521.RestorationDustID, srd521.RestorationDustMinGP, lock); err == nil && plan.Material == nil {
			blocked = "Greater Restoration consumes diamond dust you own recorded at 100 GP or more."
		}
	case spell.ID == srd521.RemoveCurseSpell:
		var found []CohortTarget
		if found, err = characters(cohortNeeds{rangeFeet: rangeFeet}); err == nil {
			err = prepareRemoveCurse(ctx, database, campaign, pc, plan, append([]CohortTarget{self}, living(found)...), rangeFeet, now, lock)
		}
	case spell.ID == srd521.SacredFlameSpell:
		conditions, conditionErr := casterConditions(ctx, database, campaign, pc)
		if conditionErr != nil {
			err = conditionErr
			break
		}
		if conditions.Has(srd521.ConditionBlinded) {
			blocked = "Sacred Flame needs a creature you can see, and you are Blinded."
			break
		}
		plan.Targets, err = readCohortCreatures(ctx, database, campaign, pc, cohortNeeds{rangeFeet: rangeFeet, visible: true}, lock)
		if err != nil || (choice != srd521.CohortPotentSelf && choice != srd521.CohortPotentAlly) {
			break
		}
		// Improved Blessed Strikes: the creature the cantrip damages first,
		// then, for another recipient, one of the caster's characters within
		// 60 feet.
		if srd521.ImprovedPotentTempHP(sheet, spell) == 0 {
			blocked = "Improved Blessed Strikes gives Temporary Hit Points only to a Cleric of level 14 with Potent Spellcasting and a positive Wisdom modifier."
		} else if choice == srd521.CohortPotentAlly {
			var found []CohortTarget
			if found, err = characters(cohortNeeds{rangeFeet: srd521.ImprovedPotentRangeFeet}); err == nil {
				plan.MaxTargets = 2
				plan.Targets = append(plan.Targets, living(found)...)
			}
		}
	case spell.ID == srd521.SpareTheDyingSpell:
		var found []CohortTarget
		found, err = characters(cohortNeeds{rangeFeet: rangeFeet})
		for _, t := range found {
			saves, decodeErr := srd521.DecodeDeathSaves(t.Raw)
			if decodeErr == nil && t.HP == 0 && !saves.Dead && !saves.Stable {
				plan.Targets = append(plan.Targets, t)
			}
		}
	case spell.ID == srd521.AidSpell:
		var found []CohortTarget
		found, err = characters(cohortNeeds{rangeFeet: rangeFeet})
		for _, t := range append([]CohortTarget{self}, found...) {
			// A weaker Aid is offered too: it waits while a stronger one applies.
			if _, decodeErr := srd521.DecodeAid(t.Raw); decodeErr == nil && t.HP > 0 {
				plan.Targets = append(plan.Targets, t)
			}
		}
	case spell.ID == srd521.PrayerOfHealingSpell:
		var found []CohortTarget
		found, err = characters(cohortNeeds{rangeFeet: rangeFeet})
		// Only living characters that have not benefited since their last Long
		// Rest are offered; a refusal never names which one had.
		for _, t := range append([]CohortTarget{self}, found...) {
			if saves, decodeErr := srd521.DecodeDeathSaves(t.Raw); decodeErr == nil && !saves.Dead && !srd521.PrayerLocked(t.Raw) {
				plan.Targets = append(plan.Targets, t)
			}
		}
	case spell.ID == srd521.EyebiteSpell:
		encounter, readErr := ReadEncounter(ctx, database, campaign.ID)
		if readErr != nil {
			err = readErr
			break
		}
		if encounter == nil || encounter.Status != "active" {
			blocked = "Eyebite needs an active encounter for its target's saving throw and duration."
			break
		}
		if choice == srd521.CohortShake {
			plan.MaxTargets = 1
			if casting.SpellCohort.Eyebite.Live(casting.Concentration, now) {
				for _, actor := range encounter.Actors {
					if encounter.EyebiteSleeper(casting.Concentration.ID, actor.ID) != nil {
						plan.Targets = append(plan.Targets, CohortTarget{ID: actor.ID, Name: actor.Name, Kind: "creature"})
					}
				}
			}
			if len(plan.Targets) == 0 {
				blocked = "No creature asleep from this Eyebite is within 5 feet."
			}
			break
		}
		if _, retarget := srd521.EyebiteRetargetChoice(choice); retarget {
			if encounter.Active() == nil || encounter.Active().ID != pc.ID || !casting.SpellCohort.Eyebite.Live(casting.Concentration, now) {
				blocked = "Retargeting Eyebite requires your current turn and live concentration."
				break
			}
		}
		plan.MaxTargets = 1
		plan.Targets, err = readCohortCreatures(ctx, database, campaign, pc, cohortNeeds{rangeFeet: srd521.EyebiteRange, visible: true}, lock)
		if err != nil {
			break
		}
		plan.Targets = slices.DeleteFunc(plan.Targets, func(t CohortTarget) bool {
			space := encounter.SpaceOf(t.ID)
			return !encounter.IsFoe(t.ID) || !encounter.Living(t.ID) || space == nil || space.Validate() != nil || space.Cover == "total" || *space.DistanceFeet > srd521.EyebiteRange || !encounter.PlayerSees(t.ID)
		})
		plan.Targets, err = withDefense(ctx, database, campaign.ID, plan.Targets, lock)
		if _, retarget := srd521.EyebiteRetargetChoice(choice); retarget {
			ledger := casting.SpellCohort.Eyebite
			plan.Targets = slices.DeleteFunc(plan.Targets, func(t CohortTarget) bool { return slices.Contains(ledger.Succeeded, t.ID.String()) })
		}
		if len(plan.Targets) == 0 && blocked == "" {
			blocked = "No eligible visible hostile creature is available for Eyebite."
		}
	case spell.ID == srd521.PowerWordKillSpell:
		plan.Targets, err = readCohortCreatures(ctx, database, campaign, pc, cohortNeeds{rangeFeet: rangeFeet, visible: true}, lock)
	case spell.ID == srd521.PowerWordHealSpell:
		// Its ending of conditions is the shared adapter's, which serves a
		// player character: yourself and your own characters are offered.
		var found []CohortTarget
		found, err = characters(cohortNeeds{rangeFeet: rangeFeet, visible: true})
		plan.Targets = []CohortTarget{self}
		for _, t := range found {
			if saves, decodeErr := srd521.DecodeDeathSaves(t.Raw); decodeErr == nil && !saves.Dead {
				plan.Targets = append(plan.Targets, t)
			}
		}
		if choice == srd521.PowerWordHealStand {
			// Reactions are tracked only in an encounter, where the player's
			// own character is the one creature that can use one.
			if encounter, readErr := ReadEncounter(ctx, database, campaign.ID); readErr != nil {
				err = readErr
			} else if encounter == nil || encounter.Status != "active" {
				blocked = "Standing up with the target's Reaction needs an active encounter, where Reactions are tracked."
			}
		}
	case spell.ID == srd521.MassHealingWord || spell.ID == srd521.HealingWordSpell:
		needs := cohortNeeds{rangeFeet: rangeFeet, visible: true}
		var found, creatures []CohortTarget
		if found, err = characters(needs); err == nil {
			creatures, err = readCohortCreatures(ctx, database, campaign, pc, needs, lock)
		}
		plan.Targets = []CohortTarget{self}
		for _, t := range found {
			if saves, decodeErr := srd521.DecodeDeathSaves(t.Raw); decodeErr == nil && !saves.Dead {
				plan.Targets = append(plan.Targets, t)
			}
		}
		plan.Targets = append(plan.Targets, creatures...)
	case spell.ID == srd521.GuidanceSpell || spell.ID == srd521.ResistanceSpell:
		var found []CohortTarget
		found, err = characters(touch)
		plan.Targets = []CohortTarget{self}
		for _, t := range found {
			if t.HP > 0 {
				plan.Targets = append(plan.Targets, t)
			}
		}
	case spell.ID == srd521.WardingBondSpell:
		var found []CohortTarget
		if found, err = characters(touch); err != nil {
			break
		}
		// The rings are its Material component, which an item's casting waives.
		var own int
		if item == nil {
			if own, err = ownedComponents(ctx, database, campaign.ID, pc.ID, srd521.PlatinumRingID, srd521.PlatinumRingMinGP, lock); err != nil {
				break
			}
			if own == 0 {
				blocked = "Warding Bond needs a platinum ring worth 50 GP or more on you and another on the target."
			}
		}
		for _, t := range found {
			// The caster can put the second ring of a pair on the target.
			ringed := item != nil || own > 1
			if !ringed {
				var theirs int
				if theirs, err = ownedComponents(ctx, database, campaign.ID, t.ID, srd521.PlatinumRingID, srd521.PlatinumRingMinGP, lock); err != nil {
					break
				}
				ringed = theirs > 0
			}
			if ringed && t.HP > 0 {
				plan.Targets = append(plan.Targets, t)
			}
		}
	case spell.ID == srd521.GentleReposeSpell:
		if plan.Targets, err = readCohortRemains(ctx, database, campaign, pc, rangeFeet, lock); err != nil {
			break
		}
		if item != nil {
			break
		}
		var reason string
		if plan.Holding, reason, err = ReadCoinHolding(ctx, database, campaign.ID, pc.ID, lock); err == nil && (reason != "" || plan.Holding == nil || plan.Holding.Coins.CP < srd521.GentleReposeCopper) {
			blocked = "Gentle Repose consumes 2 Copper Pieces from your recorded coins; they are not there."
		}
	case spell.ID == srd521.MagicWeaponSpell || spell.ID == srd521.MendingSpell:
		var holders []CohortTarget
		if holders, err = characters(touch); err != nil {
			break
		}
		// A nonmagical weapon needs an explicit ruling; unknown is not offered.
		where := `item_type='weapon' AND properties->'srd521_magical'='false'::jsonb`
		if spell.ID == srd521.MendingSpell {
			where = `properties ? 'srd521_damage'`
		}
		var items []CohortTarget
		items, err = readCohortItems(ctx, database, campaign, pc, where, holders, lock)
		for _, item := range items {
			// Another caster's live Magic Weapon makes the weapon magical.
			var stored struct {
				Properties *MagicWeaponEffect `json:"srd521_magic_weapon"`
			}
			magical := spell.ID == srd521.MagicWeaponSpell && MagicWeaponBonus(item.Raw, now) > 0 && json.Unmarshal(item.Raw, &stored) == nil && stored.Properties.CasterID != pc.ID
			if !magical && (spell.ID != srd521.MendingSpell || MendingDamage(item.Raw)) {
				plan.Targets = append(plan.Targets, item)
			}
		}
	case spell.ID == srd521.LocateCreatureSpell:
		if plan.Objects, err = readLocatedCreatures(ctx, database, campaign, pc, lock); err != nil {
			break
		}
		if choice != "specific" {
			plan.Targets = []CohortTarget{self}
			if kind, nearest := strings.CutPrefix(choice, "nearest-"); nearest && !LocateCreatureKindSeen(kind, plan.Objects) {
				blocked = "You have not seen a creature of that kind up close, within 30 feet."
			}
			break
		}
		// Only creatures familiar to the caster can be named. Listing them says
		// nothing about where they are now.
		for _, o := range plan.Objects {
			if *o.Facts.Familiar {
				plan.Targets = append(plan.Targets, CohortTarget{ID: o.ID, Kind: "located", Name: o.Name})
			}
		}
	case spell.ID == srd521.LocateObjectSpell:
		if plan.Objects, err = readLocatedObjects(ctx, database, campaign, pc, lock); err != nil {
			break
		}
		if choice != "specific" {
			plan.Targets = []CohortTarget{self}
			break
		}
		// Only objects the player has seen can be named. Listing them says
		// nothing about where they are now.
		for _, o := range plan.Objects {
			if *o.Facts.Seen {
				plan.Targets = append(plan.Targets, CohortTarget{ID: o.ID, Kind: "object", Name: o.Name})
			}
		}
	}
	var magicRevision string
	if err == nil && spell.ID == srd521.DetectMagicID {
		result.Magic, magicRevision, err = readDetectMagicSubjects(ctx, database, campaign, pc, lock)
	} else if err == nil && srd521.SensesAround(spell.ID, choice) && spell.ID != srd521.FindTrapsSpell {
		plan.Findings, err = readSenseFindings(ctx, database, campaign, pc, spell.ID, lock)
	}
	if err == nil && toldPlays(plan, pc, now, blocked, len(plan.Findings)+len(plan.Traps)+len(srd521.SensedDetectMagic(result.Magic)) > 0) {
		*plan = bare
		blocked, err = prepareStory(ctx, database, campaign, pc, plan, self, intent.SlotLevel, now, lock)
	}
	if err != nil {
		return nil, err
	}
	if endsBead(casting, spell, choice, intent.SlotLevel, now) {
		blocked = beadFirst
	}
	if endsGravity(casting, spell, choice, intent.SlotLevel, now) {
		enc, err := ReadEncounter(ctx, database, campaign.ID)
		if err != nil {
			return nil, err
		}
		// In a fight the falls come with the new cast.
		if enc == nil || enc.Status != "active" {
			blocked = gravityFirst
		}
	}
	if blocked == "" && spell.ID == srd521.DarknessSpell {
		blocked = prepareDarknessInDaylight(pc, plan, intent.SlotLevel, now)
	}
	if blocked == "" && spell.ID == srd521.SunburstSpell && plan.Area != nil {
		enc, err := ReadEncounter(ctx, database, campaign.ID)
		if err != nil {
			return nil, err
		}
		plan.SunburstOverlap, blocked, err = ReadSunburstOverlap(ctx, database, campaign.ID, pc, enc, now)
		if err != nil {
			return nil, err
		}
		if plan.SunburstOverlap != nil {
			preview.Options = append(preview.Options, "Current GM source overlap: the exact own Darkness sphere is "+srd521.SunburstDarknessRelation(*plan.SunburstOverlap.Centers)+". Sunburst has no darkness spell-level limit.")
		}
	}
	var careful, heightened *CarefulRecipients
	if blocked == "" && (metamagic.Has("careful-spell") || metamagic.Has("heightened-spell") && plan.Area != nil) {
		public, err := publicCarefulRecipients(ctx, database, campaign, pc, plan.Area, sheet, lock)
		if err != nil {
			return nil, err
		}
		if metamagic.Has("careful-spell") {
			careful = public
		}
		if metamagic.Has("heightened-spell") && plan.Area != nil {
			heightened = &CarefulRecipients{Limit: 1, Targets: slices.Clone(public.Targets)}
			if slices.ContainsFunc(plan.Area.Creatures, func(t CohortTarget) bool { return t.ID == pc.ID }) {
				heightened.Targets = append(heightened.Targets, CarefulRecipient{ID: pc.ID, Label: pc.Name + " (self)"})
			}
		}
	}
	if plan.MajorImage != nil && spell.ID == srd521.MajorImageSpell {
		if intent.SlotLevel >= 4 {
			preview.Options = append(preview.Options, "This image lasts until dispelled, without Concentration. The 20-foot cube limit still applies.")
		} else {
			preview.Options = append(preview.Options, "This image needs Concentration and lasts up to 10 minutes. The 20-foot cube limit still applies.")
		}
	}
	if metamagic != nil && blocked == "" {
		blocked = metamagicBlocked(metamagic, plan, sheet, careful, heightened)
	}

	if spell.ID == srd521.LocateObjectSpell && choice == srd521.CohortSense && plan.Story == nil {
		if plan.Objects, err = readLocatedObjects(ctx, database, campaign, pc, lock); err != nil {
			return nil, err
		}
		if casting.SpellCohort.Locate == nil || casting.SpellCohort.Locate.Creature {
			blocked = "Locate Object concentration is required."
		}
	}
	if spell.ID == srd521.LocateCreatureSpell && choice == srd521.CohortSense && plan.Story == nil {
		if plan.Objects, err = readLocatedCreatures(ctx, database, campaign, pc, lock); err != nil {
			return nil, err
		}
		if c := casting.Concentration; casting.SpellCohort.Locate == nil || !casting.SpellCohort.Locate.Creature || c == nil || c.Spell != spell.ID || c.StartedAt > now || c.ExpiresAt <= now {
			blocked = "Locate Creature concentration is required."
		}
	}
	// One with Shadows needs the ruled light at the Warlock's own space.
	var light []any
	if choice == srd521.CohortOneShadows && blocked == "" {
		level, ruled, err := PlayerLight(ctx, database, campaign.ID, pc.ID, pc.Stats, pc.CurrentLocationID, now)
		if err != nil {
			return nil, err
		}
		blocked, light = srd521.OneWithShadowsReason(level, ruled), []any{level, ruled}
	}
	// Actual rain either immediately douses a qualified open flame or
	// requires its physical exposure classification before a new ignition.
	// The independent magical flame effects don't enter this path.
	var rainRevision []any
	if blocked == "" {
		if spell.ID == srd521.FireBoltSpell {
			filtered := plan.Targets[:0]
			skipped := false
			for _, t := range plan.Targets {
				if t.Kind == "object" && t.Object != nil && !t.Burning {
					known, _, rev, err := RainIgnition(ctx, database, campaign.ID, t)
					if err != nil {
						return nil, err
					}
					rainRevision = append(rainRevision, rev)
					if !known {
						skipped = true
						continue
					}
				}
				filtered = append(filtered, t)
			}
			plan.Targets = filtered
			if skipped && len(filtered) == 0 {
				blocked = "Rain requires a known physical flame exposure ruling before igniting this object."
			}
		}
		if area, ok := srd521.AreaSpellByID(spell.ID); ok && area.Ignites && plan.Area != nil && (!area.Waits || plan.Bead != nil || spell.ID == srd521.FlamingSphereSpell) {
			objects := plan.Area.Objects
			if plan.Bead != nil && plan.Bead.Landing != nil {
				objects = slices.Concat(objects, plan.Bead.Landing.Objects)
			}
			for _, t := range objects {
				if t.Burning {
					continue
				}
				known, _, rev, err := RainIgnition(ctx, database, campaign.ID, t)
				if err != nil {
					return nil, err
				}
				rainRevision = append(rainRevision, rev)
				if !known {
					blocked = "Rain requires known physical flame exposure for all ruled ignition objects."
					break
				}
			}
		}
	}
	if srd521.BardLevel(sheet) == srd521.WordsOfCreationLevel && srd521.HasFeature(sheet, srd521.FeatureWordsOfCreation) &&
		(spell.ID == srd521.PowerWordKillSpell || spell.ID == srd521.PowerWordHealSpell && choice != srd521.PowerWordHealStand) {
		enc, err := ReadEncounter(ctx, database, campaign.ID)
		if err != nil {
			return nil, err
		}
		if pair := ReadWordsPair(pc.Stats, pc.CurrentLocationID, now, enc, plan.Targets); pair != nil {
			plan.WordsPair = pair
			plan.MaxTargets, plan.Linked, plan.ChainFromFirst = 2, true, true
			plan.Chain = map[uuid.UUID][]uuid.UUID{pair.First: {pair.Second}, pair.Second: {pair.First}}
		}
	}
	result.Cohort = plan
	hurl, hurlSlot := srd521.HurlEntry(intent.EntryID)
	if hurl {
		if _, attacks := srd521.AttacksWith(spell.ID, choice); !attacks {
			preview.Reason = "Hurl Through Hell needs an attack roll, which this spell does not make."
			return result, nil
		}
		if reason := srd521.HurlChoiceReason(sheet, hurlSlot, intent.SlotLevel); reason != "" {
			preview.Reason = reason
			return result, nil
		}
		if plan.HurlTargets, err = readMartialTargets(ctx, database, campaign, pc, lock, true); err != nil {
			return nil, err
		}
	}
	if plan.KnockOut = srd521.KnockOutEntry(intent.EntryID); plan.KnockOut {
		if reason := srd521.KnockOutSpellReason(spell.ID, choice); reason != "" {
			preview.Reason = reason
			return result, nil
		}
		if plan.KnockOutTargets, err = readMartialTargets(ctx, database, campaign, pc, lock); err != nil {
			return nil, err
		}
	}
	// A caster Charmed by a creature can't attack it with a spell.
	var charmed *combat.Encounter
	if _, attacks := srd521.AttacksWith(spell.ID, choice); attacks {
		var err error
		if charmed, err = ReadEncounter(ctx, database, campaign.ID); err != nil {
			return nil, err
		}
	}
	if item != nil {
		// A scroll is used up, so it can't be the object its own spell changes.
		plan.Targets = slices.DeleteFunc(plan.Targets, func(t CohortTarget) bool {
			return t.ID == intent.ItemID || item.Casting.Self && t.Kind != "self"
		})
		if item.Casting.Self {
			plan.MaxTargets = 1
		}
	}
	for _, t := range plan.Targets {
		label := t.Name
		switch t.Kind {
		case "self":
			label += " (self)"
		case "character":
			label += " (your character)"
		case "creature":
			label += " (known creature)"
		case "remains":
			label += " (remains; touch)"
			if spell.ID == srd521.AnimateDeadSpell || spell.ID == srd521.CreateUndeadSpell || spell.ID == srd521.SpeakDeadSpell {
				label = t.Name + " (remains)"
			}
		case "summon":
			label += " (your undead)"
		case "familiar":
			label += " (your familiar)"
		case "steed":
			label += " (your steed)"
		case "space":
			label += fmt.Sprintf(" (within %d feet)", t.Distance)
		case "object":
			label += " (object)"
			if spell.ID == srd521.LocateObjectSpell {
				label = t.Name + " (seen object)"
			}
		case "located":
			label += " (familiar creature)"
		case "plant":
			label += " (nonmagical plant)"
		}
		label += t.Detail
		if (spell.ID == srd521.RevivifySpell || spell.ID == srd521.RaiseDeadSpell || srd521.IsRevivalSpell(spell.ID)) && t.Kind == "character" {
			label = t.Name + " (your character; dead)"
		}
		if t.Lost {
			label = t.Name + " (dead; a new body beside you)"
		}
		target := ActionTarget{ID: t.ID, Label: label}
		if spell.ID == srd521.PrayerOfHealingSpell {
			target.PrayerHitDice = srd521.PrayerHitDiceAvailable(t.Raw)
		}
		if plan.Spell.ID == srd521.DispelMagicLow {
			target.UnavailableReason = plan.dispelRefused(t.ID)
		}
		if spell.ID == srd521.IronBandsID {
			if target.UnavailableReason, err = tooBigForBands(ctx, database, campaign.ID, pc, charmed, t); err != nil {
				return nil, err
			}
		}
		if charmed.PlayerCharmedBy(t.ID) {
			target.UnavailableReason = "You are Charmed by this creature and can't attack it."
		}
		if (t.Kind == "character" || t.Kind == "creature" || t.Kind == "audible" || t.Kind == "script-effect" || t.Kind == "depiction-effect") && spell.ID != srd521.MessageSpell {
			distance := t.Distance
			target.DistanceFeet, target.ReachFeet = &distance, rangeFeet
			if t.Leap {
				target.ReachFeet = 0
			}
		}
		if (metamagic.Has("careful-spell") || metamagic.Has("heightened-spell")) && t.Kind == "area" {
			target.Label = "Ruled area"
		}

		preview.Targets = append(preview.Targets, target)
	}
	if plan.MaxTargets > 1 {
		preview.MaxTargets = plan.MaxTargets
	}
	// The revision covers every fact the cast depends on, without disclosing it.
	var holding srd521.Coins
	if plan.Holding != nil {
		holding = plan.Holding.Coins
	}
	var worn []bool
	if spell.ID == srd521.WardingBondSpell {
		worn = []bool{blocked == ""}
	}
	revision := []any{preview.ExpectedRevision, plan.Targets, plan.Findings, plan.Objects, result.Magic, holding, worn, plan.Material, plan.Area, plan.SunburstOverlap, plan.Teleport, plan.Traps, plan.Weather, plan.Found, plan.PlantEvents, plan.Plants, plan.Stone, plan.Messenger, plan.Speech, now, plan.Chain, plan.Omen, plan.Answer, plan.RepeatSlot, plan.BreathType, plan.Daylight, plan.Geas}
	if plan.Curses != nil {
		revision = append(revision, plan.Curses)
	}
	if plan.Immunity != nil {
		revision = append(revision, plan.Immunity)
	}
	if plan.Learning != nil {
		revision = append(revision, plan.Learning)
	}
	if plan.Redo != nil {
		revision = append(revision, plan.Redo)
	}
	if plan.Storm || plan.Turn > 0 {
		revision = append(revision, plan.Storm, plan.Turn)
	}
	if item != nil {
		revision = append(revision, item)
	}
	if plan.Story != nil {
		revision = append(revision, plan.Story)
	}
	if plan.Held != nil {
		revision = append(revision, plan.Held)
	}
	if plan.Heat != nil {
		revision = append(revision, plan.Heat)
	}
	if plan.ArcaneHand != nil {
		revision = append(revision, plan.ArcaneHand)
	}
	if plan.AlterSelfAppearance != nil {
		revision = append(revision, plan.AlterSelfAppearance)
	}
	if plan.ArcaneEye != nil {
		revision = append(revision, plan.ArcaneEye)
	}
	if plan.DancingLights != nil || plan.MageHand != nil {
		revision = append(revision, plan.DancingLights, plan.MageHand)
	}
	if len(plan.Struck) > 0 {
		revision = append(revision, plan.Struck)
	}
	if plan.FamiliarTouch != nil {
		revision = append(revision, plan.FamiliarTouch)
	}
	if plan.CircleTeleport != nil {
		revision = append(revision, plan.CircleTeleport)
	}
	if plan.Spell.ID == srd521.ScryingSpell {
		revision = append(revision, plan.Scrying)
	}
	if plan.Clairvoyance != nil {
		revision = append(revision, plan.Clairvoyance)
	}
	if plan.Hallucinatory != nil {
		revision = append(revision, plan.Hallucinatory)
	}
	if srd521.DepictionSpell(plan.Spell.ID) {
		revision = append(revision, plan.MajorImage, plan.MajorImageMove)
	}
	if plan.Spell.ID == srd521.SeemingSpell {
		revision = append(revision, plan.Seeming)
	}
	if plan.Spell.ID == srd521.DisguiseSelfSpell {
		revision = append(revision, plan.DisguiseSelf)
	}
	if plan.Spell.ID == srd521.MinorIllusionSpell {
		revision = append(revision, plan.Illusion)
	}
	if plan.ProgrammedIllusion != nil {
		revision = append(revision, plan.ProgrammedIllusion)
	}
	if plan.Spell.ID == srd521.MagicMouthSpell {
		revision = append(revision, plan.MagicMouth)
	}
	if plan.Spell.ID == srd521.InstantSummonsSpell {
		revision = append(revision, plan.InstantSummons)
	}
	if plan.Spell.ID == srd521.MisleadSpell {
		revision = append(revision, plan.MisleadRuling, plan.MisleadDouble, plan.MisleadOperation)
	}
	if plan.Spell.ID == srd521.GlibnessSpell {
		revision = append(revision, plan.Glibness)
	}
	if plan.Spell.ID == srd521.SpeakDeadSpell {
		revision = append(revision, plan.Dead)
	}
	if plan.Spell.ID == srd521.IllusoryScriptSpell {
		revision = append(revision, plan.Script)
	}
	if plan.Spell.ID == srd521.ContactOtherPlaneSpell {
		revision = append(revision, plan.Contact)
	}
	if plan.Spell.ID == srd521.IdentifySpell {
		revision = append(revision, plan.Identify)
	}
	if plan.Spell.ID == srd521.LegendLoreSpell {
		revision = append(revision, plan.Lore, plan.IvoryStrips)
	}
	if len(plan.Answers) > 0 {
		revision = append(revision, plan.Answers)
	}
	if len(rainRevision) > 0 {
		revision = append(revision, rainRevision)
	}
	if plan.Placement != nil || plan.Provisions != nil {
		revision = append(revision, plan.Placement, plan.Provisions)
	}
	if metamagic != nil {
		revision = append(revision, metamagic.Plan, metamagic.Picks, careful, heightened)
	}
	if light != nil {
		revision = append(revision, light)
	}
	if plan.SurfaceThought != nil {
		revision = append(revision, *plan.SurfaceThought, plan.SurfaceThought.Detected, casting.Concentration, plan.ThoughtAttention)
	}
	if plan.Sending != nil {
		revision = append(revision, *plan.Sending)
	}
	if plan.Message != nil {
		revision = append(revision, *plan.Message)
	}
	if plan.WordsPair != nil {
		revision = append(revision, *plan.WordsPair)
	}
	if plan.Bead != nil {
		revision = append(revision, *plan.Bead)
	}
	if plan.Globe != nil {
		revision = append(revision, *plan.Globe)
	}
	if magicRevision != "" {
		revision = append(revision, magicRevision)
	}
	if plan.MagicAura != nil {
		revision = append(revision, *plan.MagicAura)
	}
	if plan.DispelLinks != nil {
		revision = append(revision, plan.DispelLinks, plan.Ongoing)
	}
	if plan.Focus.ID != uuid.Nil {
		revision = append(revision, plan.Focus.ID, plan.Focus.Source)
	}

	encoded, err := json.Marshal(revision)
	if err != nil {
		return nil, err
	}
	preview.ExpectedRevision = fmt.Sprintf("spell-cohort-v1:%x", sha256.Sum256(encoded))
	preview.CostStatus = "fixture-only"
	preview.SourceIDs = []string{srd521.SourceID(spell.ID)}
	if spell.ID == srd521.SpeakWithAnimalsSpell && srd521.DruidLevel(sheet) > 0 {
		preview.SourceIDs = append(preview.SourceIDs, srd521.DruidicSource)
	}
	rules := cohortRules[spell.ID]
	if srd521.WildCompanionCast(choice) {
		rules = "Wild Companion: a Magic action with no Material component. The familiar is Fey, takes the chosen Challenge Rating 0 Beast form, acts on its own turn, can't attack, and disappears when you complete a Long Rest."
	}
	if srd521.ChainCast(choice) {
		rules = strings.Replace(rules, "Casting takes 1 hour, or 1 hour 10 minutes as a Ritual with no slot, and consumes", "Pact of the Chain takes a Magic action without a spell slot and consumes", 1)
	}
	if metamagic != nil && metamagic.Plan.ExtendsSpell(spell.ID) {
		switch spell.ID {
		case srd521.MagicWeaponSpell:
			rules = strings.Replace(rules, "1 hour", "2 hours", 1)
		case srd521.GreaseSpell:
			rules = strings.Replace(rules, "1 minute", "2 minutes", 1)
		case srd521.PrestidigitationSpell:
			rules = strings.Replace(rules, "1 hour", "2 hours", 1)
		case srd521.FeatherFallSpell:
			rules = strings.NewReplacer("1 minute", "2 minutes", "the minute", "the two minutes", "600 feet", "1,200 feet").Replace(rules)
		}
	}
	switch {
	case plan.Story != nil:
		rules = plan.Story.rules(choice, intent.SlotLevel, metamagic)
	case spell.ID == srd521.WishSpell:
		rules = wishRules(plan, pc.ID)
	}
	preview.Options = []string{spell.Label + ": " + rules}
	if spell.ID == srd521.WishSpell && !srd521.FollowUp(choice) {
		preview.Options = append(preview.Options, wishStrain)
	}
	if plan.Spheres != nil {
		preview.Options = append(preview.Options, plan.Spheres.line())
	}
	if said := plan.Held.said(); said != "" {
		preview.Options = append(preview.Options, said)
	}
	if plan.KnockOut {
		preview.Options = append(preview.Options, srd521.KnockOutPreview())
		preview.SourceIDs = append(preview.SourceIDs, srd521.KnockOutSource)
	}
	if hand := plan.MageHand; hand != nil {
		detail := fmt.Sprintf("Create the hand %d feet away.", hand.Ruling.PointDistance)
		if hand.Mark != nil {
			detail = fmt.Sprintf("Move the hand %d feet to a point %d feet away. Its original duration continues.", hand.Ruling.MoveFeet, hand.Ruling.PointDistance)
		}
		if hand.Ruling.Operation != "" {
			detail += " Selected operation: " + strings.ReplaceAll(hand.Ruling.Operation, "-", " ") + "."
		}
		preview.Options = append(preview.Options, detail)
	}
	if lights := plan.DancingLights; lights != nil {
		detail := fmt.Sprintf("Create %d torch-sized lights.", len(lights.Ruling.Lights))
		if lights.Ruling.Mode == "form" {
			detail = "Combine four lights into one Medium humanlike form."
		}
		if lights.Prior != nil {
			detail = "Move the existing lights up to 60 feet without extending their duration."
		}
		preview.Options = append(preview.Options, detail)
	}
	if plan.Clairvoyance != nil && plan.Clairvoyance.Sensor != nil {
		mode := plan.Clairvoyance.Sensor.Mode
		if choice == srd521.ClairvoyanceSwitch {
			preview.Options = []string{fmt.Sprintf("Switch Clairvoyance from %s to %s as a Bonus Action. No new cast, slot, component or sensor.", mode, srd521.OtherClairvoyanceSense(mode))}
		} else {
			preview.Options = []string{fmt.Sprintf("Perceive through your sensor's selected %s sense. No action or slot; other sense stays unavailable until you switch.", mode)}
		}
	}
	if plan.ArcaneEye != nil {
		switch choice {
		case srd521.ArcaneEyeMove:
			preview.Options = []string{fmt.Sprintf("Move your Arcane Eye %d feet through the authorized route as a Bonus Action.", *plan.ArcaneEye.Ruling.DistanceFeet)}
		case srd521.ArcaneEyePerceive:
			preview.Options = []string{"Receive only the current GM-authorized visual observation through your Arcane Eye. No hearing."}
		default:
			preview.Options = append(preview.Options, "Create an invisible, invulnerable Arcane Eye at the authorized visible point within 30 feet. It has Darkvision 30 feet.")
		}
	}

	if plan.FamiliarTouch != nil {
		preview.SourceIDs = append(preview.SourceIDs, srd521.FamiliarTouchSource)
		preview.Options = append(preview.Options, "Deliver this touch through your familiar. Spend its own Reaction, not yours, alongside the normal spell cast.")
	}
	if plan.CircleTeleport != nil {
		preview.Options = append(preview.Options, plan.CircleTeleport.Text)
	}
	if plan.EvokerPotentSave {
		preview.Options = append(preview.Options, "Potent Cantrip: a creature that succeeds on its saving throw takes half damage, rounded down, with no additional effect.")
		preview.SourceIDs = append(preview.SourceIDs, srd521.EvokerPotentAttackSource)
	}
	if srd521.EvokerPotentAttackEligible(sheet, spell) {
		preview.Options = append(preview.Options, "Potent Cantrip: a missed attack against a creature deals half damage, rounded down, and no rider. Objects are unaffected on a miss.")
		preview.SourceIDs = append(preview.SourceIDs, srd521.EvokerPotentAttackSource)
	}

	if spell.ID == srd521.ScryingSpell && plan.Scrying != nil && plan.Scrying.Sensor != nil {
		preview.Options = []string{"See and hear through your live Scrying sensor using only current GM-authorized observations. No new cast or slot."}
	} else if spell.ID == srd521.ScryingSpell && plan.Scrying != nil && plan.Scrying.Fixed != nil {
		cost := ""
		if item == nil {
			cost = fmt.Sprintf(" and a slot, retaining your %d GP focus", plan.Scrying.Focus.ValueGP)
		}
		preview.Options = []string{"Scrying: ten uninterrupted minutes" + cost + ". A stationary invisible, intangible sensor appears at an authorized previously seen location; no creature save."}
	} else if spell.ID == srd521.ScryingSpell && plan.Scrying != nil {
		focus := ""
		if item == nil {
			focus = fmt.Sprintf(" Retain your focus (worth %d GP).", plan.Scrying.Focus.ValueGP)
		}
		preview.Options = append(preview.Options, fmt.Sprintf("Your declared subject: %s.%s Target's roll and facts remain private.", plan.Scrying.Subject.Name, focus))
	}
	if spell.ID == srd521.SummonDragonSpell && len(plan.Targets) > 0 {
		duration := "up to one hour with Concentration"
		if dragon.Brief {
			duration = "one minute without Concentration"
		}
		material := " You keep your object with the engraved dragon."
		switch {
		case item != nil:
			material = ""
		case !spell.Costly:
			preview.SourceIDs = append(preview.SourceIDs, srd521.DragonCompanionSource())
			material = " Dragon Companion waives the Material component."
		}
		preview.Options = append(preview.Options, fmt.Sprintf("The spirit stays for %s.%s You have Resistance to %s damage until the spell ends, and it breathes %s.", duration, material, dragon.Resistance, dragon.Breath))
	}
	if spell.ID == srd521.ProgrammedIllusionSpell && plan.ProgrammedIllusion != nil {
		if srd521.FollowUp(choice) {
			preview.Options = []string{"Review or resolve the authorized illusion event. No action, spell slot or material is spent."}
		} else if item == nil {
			preview.Options = append(preview.Options, fmt.Sprintf("Keep the jade dust (worth %d GP).", plan.Material.ValueGP))
		}
	}
	if plan.Daylight != nil {
		preview.Options = append(preview.Options, plan.Daylight.Notes...)
	}
	if plan.Geas != nil {
		if plan.Geas.Violation != nil {
			preview.Options = []string{"Resolve the declared act against your Geas: 5d10 Psychic damage, at most once each day. No action, slot, attack or save."}
		}
		preview.Options = append(preview.Options, "Your command: "+plan.Geas.Command)
	}
	if choice == srd521.MagicMouthTrigger {
		preview.Options = []string{"Resolve only the authorized current event for the marked object. No new cast or cost. Recitation is private to its authorized witness."}
	} else if spell.ID == srd521.MagicMouthSpell && plan.MagicMouth != nil {
		d := plan.MagicMouth.Declaration
		preview.Options = append(preview.Options, fmt.Sprintf("Confirm your spoken message (%d seconds): %s", d.DeliverySeconds, d.Message), fmt.Sprintf("Your %s trigger: %s; repeat: %t", d.TriggerSense, d.Trigger, *d.Repeat))
	}
	if spell.ID == srd521.InstantSummonsSpell && plan.InstantSummons != nil {
		preview.Options = append(preview.Options, fmt.Sprintf("It links to %s, worth %d GP, which you keep. That sapphire can't be linked to anything else.", plan.InstantSummons.GemName, plan.InstantSummons.Gem.ValueGP))
	}
	if spell.ID == srd521.GlibnessSpell && plan.Glibness != nil && plan.Glibness.Window != nil {
		die, _ := srd521.GlibnessKept(plan.Glibness.Window.Receipt)
		preview.Options = append(preview.Options, fmt.Sprintf("Original kept d20 %d, total %d; replace with 15 for a total of %d only if you choose it.", die, plan.Glibness.Window.Receipt.Total, plan.Glibness.Window.Receipt.Total-die+15))
	}
	if plan.MagicAura != nil && plan.MagicAura.Prior != nil {
		prior := plan.MagicAura.Prior
		switch {
		case prior.Permanent:
			preview.Options = append(preview.Options, "Your previous Magic Aura on this target lasts until dispelled.")
		case prior.Live(now):
			preview.Options = append(preview.Options, "Your previous Magic Aura on this target is still active.")
		default:
			preview.Options = append(preview.Options, "Your previous Magic Aura on this target has expired.")
		}
	}
	if spell.ID == srd521.IllusoryScriptSpell && plan.Script != nil && plan.Script.Declaration != nil {
		preview.Options = append(preview.Options, "Confirm your declared original text: "+plan.Script.Declaration.Original, fmt.Sprintf("Reader designation fixed: %d; alternate mode: %s", len(plan.Script.Declaration.Readers), plan.Script.Declaration.Mode))
	}
	if spell.ID == srd521.ContactOtherPlaneSpell {
		if plan.Contact != nil && plan.Contact.Dismiss {
			preview.Options = append(preview.Options, "Dismiss the live contact; no action or spell slot.")
		} else if plan.Contact != nil && plan.Contact.Question != nil {
			preview.Options = append(preview.Options, "Ask: "+plan.Contact.Question.Question)
		} else {
			for _, c := range ContactChoices(pc.Stats, now) {
				preview.Options = append(preview.Options, "/spell contact-other-plane:"+c.ID+" — "+c.Label)
			}
		}
	}
	if plan.Lore != nil {
		subject := "Subject: " + plan.Lore.Subject + "."
		if item == nil {
			subject += " Four individually valued ivory strips are retained."
		}
		preview.Options = append(preview.Options, subject)
		if plan.Lore.Prior != "" {
			preview.Options = append(preview.Options, "Your prior knowledge: "+plan.Lore.Prior)
		}
	}
	if plan.WordsPair != nil {
		var names []string
		for _, t := range plan.Targets {
			if t.ID == plan.WordsPair.First || t.ID == plan.WordsPair.Second {
				names = append(names, t.Name)
			}
		}
		preview.SourceIDs = append(preview.SourceIDs, srd521.WordsOfCreationSource)
		preview.Options = append(preview.Options, fmt.Sprintf("Words of Creation: optionally select both %s for the same cast. Any other eligible target may still be selected on its own.", strings.Join(names, " and ")))
	}
	if metamagic != nil && metamagic.Plan.ExtendsSpell(spell.ID) && spell.Concentrates(intent.SlotLevel) {
		preview.Options = append(preview.Options, "Extended Spell doubles this cast's Concentration duration and gives Advantage on every save to maintain it.")
	}
	if plan.Focus.ID != uuid.Nil {
		preview.Options = append(preview.Options, plan.Focus.option())
		preview.SourceIDs = append(preview.SourceIDs, plan.Focus.Source)
	}

	if plan.ArcaneHand != nil {
		preview.Options = append(preview.Options, plan.ArcaneHand.options...)
	}
	preview.Options = append(preview.Options, plan.Form...)
	if plan.Story != nil && plan.Story.Lift != nil {
		preview.Options = append(preview.Options, plan.Story.Lift.options...)
	}
	if spell.ID == srd521.ReverseGravitySpell && plan.Area != nil {
		preview.Options = append(preview.Options, plan.gravityOption())
	}
	if spell.ID == srd521.EarthquakeSpell && plan.Area != nil {
		preview.Options = append(preview.Options, plan.quakeOption())
	}
	if plan.Heat != nil {
		preview.Options = append(preview.Options, plan.Heat.option(max(intent.SlotLevel, plan.RepeatSlot), srd521.SpellSaveDC(sheet)))
	}
	if plan.Storm {
		preview.Options = append(preview.Options, "You are outdoors in a storm: each bolt deals 1d10 more.")
	}
	if _, attacks := srd521.AttackSpellByID(spell.ID); attacks && !spell.Concentrates(intent.SlotLevel) {
		if note := elementalsNote(sheet, now, ""); note != "" {
			preview.Options = append(preview.Options, note)
		}
	}
	if choice == srd521.HoldGlobe {
		preview.Options = append(preview.Options, holdOption(srd521.SpellSaveDC(sheet), intent.SlotLevel))
	}
	if water := plan.Area.waterOption(); water != "" {
		preview.Options = append(preview.Options, water)
	}
	if plan.Area != nil && srd521.MovesArea(choice) {
		preview.Options = append(preview.Options, plan.moveOption())
	} else if plan.Area != nil && spell.ID == srd521.GustOfWindSpell {
		preview.Options = append(preview.Options, "In the Line: "+plan.Area.Names()+".")
	} else if plan.Area != nil && spell.ID == srd521.ConjureCelestialSpell && len(plan.Area.Creatures) > 0 {
		preview.Options = append(preview.Options, lightsText(plan.Area.Ruling, plan.Area.Creatures))
	}
	if srd521.FollowUp(choice) {
		if intent.SlotLevel != 0 {
			preview.Reason = "This option spends no slot."
			return result, nil
		}
		if takes, _, _, _ := srd521.PowerUse(spell.ID, choice); srd521.HandLater(choice) || takes != "" {
			preview.Costs = []ActionCost{{ResourceID: cmp.Or(takes, "bonus") + "-action", Amount: 1}}
		}
		if move, _ := srd521.AreaMoveOf(spell.ID); srd521.MovesArea(choice) {
			cost := "magic-action"
			if move.Casting == srd521.CastingBonusAction {
				cost = "bonus-action"
			}
			if preview.Costs = nil; move.Casting != "" {
				preview.Costs = []ActionCost{{ResourceID: cost, Amount: 1}}
			}
		}
		if _, changing := srd521.AlterSelfChange(choice); changing {
			preview.Costs = []ActionCost{{ResourceID: "magic-action", Amount: 1}}
			preview.Options = []string{"Change your active Alter Self form as a Magic action. The concentration deadline stays the same."}
		}
		if _, _, lifts := srd521.LiftChoice(choice); lifts && choice != srd521.FloatRise || srd521.WaterAgain(choice) != "" {
			preview.Costs = []ActionCost{{ResourceID: "magic-action", Amount: 1}}
		}
		switch choice {
		case srd521.NextTurn:
			if plan.Turn > 0 {
				preview.Options = []string{plan.turnOption(casting.Concentration.SaveDCFor(spell.ID, srd521.SpellSaveDC(sheet)))}
			}
		case srd521.BeadExplode, srd521.BeadTouch:
			preview.Options = plan.beadOptions(sheet)
		case srd521.ThrowGlobe, srd521.GiveGlobe, srd521.DropGlobe, srd521.TakeGlobe:
			preview.Options = plan.globeOptions(pc.ID, sheet)
			if choice == srd521.ThrowGlobe && plan.Globe != nil && plan.Globe.By == pc.ID {
				preview.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
			}
		case srd521.MeldLeave:
			preview.Costs = []ActionCost{{ResourceID: "movement", Amount: srd521.MeldExitFeet}}
		case srd521.StoryStep:
			preview.Costs = []ActionCost{{ResourceID: "movement", Amount: plan.passage()}}
		case srd521.StoryStride:
			preview.Costs = []ActionCost{{ResourceID: "movement", Amount: srd521.TreeStrideMovement}}
		case srd521.MeldExpelled:
			preview.Options = []string{"The ruled ruin of your stone deals Force damage, puts you in the closest unoccupied space and leaves you Prone."}
		case srd521.DominateReaction:
			preview.Costs = []ActionCost{{ResourceID: "reaction", Amount: 1}}
		case srd521.WishRestDay:
			preview.Costs = []ActionCost{{ResourceID: "campaign-minute", Amount: 24 * 60}}
		case srd521.TeleportCircleStudy:
			preview.Costs = []ActionCost{{ResourceID: "campaign-minute", Amount: 1}}
			preview.Options = append(preview.Options, "Spend one uninterrupted minute studying the observed sigil; no spell or component is used.")
		case srd521.EyebiteRetarget + srd521.EyebiteAsleep, srd521.EyebiteRetarget + srd521.EyebitePanicked, srd521.EyebiteRetarget + srd521.EyebiteSickened:
			preview.Costs = []ActionCost{{ResourceID: "magic-action", Amount: 1}}
		case srd521.MisleadMove:
			preview.Costs = []ActionCost{{ResourceID: "magic-action", Amount: 1}}
			if plan.MisleadOperation != nil && plan.MisleadOperation.Route != nil {
				preview.Options = append(preview.Options, fmt.Sprintf("Direct your double along the authorized %d-foot route and use your staged performance.", *plan.MisleadOperation.Route.Distance))
			}
		case srd521.MageHandControl, srd521.SilentImageMove, srd521.MajorImageMove, srd521.CohortBreak, srd521.CohortDismiss, srd521.StoryRecall, srd521.StoryHide, srd521.StoryHound, srd521.StoryImage, srd521.StoryToJar, srd521.StoryHome:
			preview.Costs = []ActionCost{{ResourceID: "magic-action", Amount: 1}}
		case srd521.StoryRoll, srd521.StoryPossess, srd521.StoryReturn:
			preview.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
		case srd521.CohortShake:
			if spell.ID == srd521.EyebiteSpell {
				preview.Options = []string{"Use your action to shake the selected creature awake. Eyebite continues on other targets."}
			}
			preview.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
		case srd521.DancingLightsMove, srd521.CohortMove, srd521.CohortFamiliarSenses, srd521.CohortReinvoke, srd521.ClairvoyanceSwitch, srd521.ArcaneEyeMove, srd521.CompelAway, srd521.CompelToward, srd521.StoryCommand:
			preview.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
		case srd521.CohortFamiliarDismiss, srd521.CohortFamiliarDismissForever, srd521.CohortFamiliarReappear:
			preview.Costs = []ActionCost{{ResourceID: "magic-action", Amount: 1}}
		case srd521.CohortReadThoughtsAgain, srd521.CohortProbeThoughts, srd521.CohortStudyAura:
			preview.Costs = []ActionCost{{ResourceID: "magic-action", Amount: 1}}
		case srd521.CohortSense:
			// Detect Thoughts senses again with a Magic action; the others are free.
			if spell.ID == srd521.DetectThoughtsSpell {
				preview.Costs = []ActionCost{{ResourceID: "magic-action", Amount: 1}}
			}
		}
		preview.Available, preview.Reason = blocked == "", blocked
		return result, nil
	}
	action := "magic-action"
	switch spell.CastingFor(choice) {
	case srd521.CastingBonusAction:
		action = "bonus-action"
	case srd521.CastingReaction:
		action = "reaction"
	}
	if spell.Utilize {
		action = srd521.ActionUtilize + "-action"
	}
	if spell.ID == srd521.ShootingStarsPower {
		fight, err := ReadEncounter(ctx, database, campaign.ID)
		if err != nil {
			return nil, err
		}
		if fight != nil && fight.Status == "active" && fight.Budget.Motes > 0 {
			spell.NoAction, plan.Spell.NoAction = true, true
			preview.Options = append(preview.Options, "It goes with the Magic action that you took this turn.")
		}
	}
	if preview.Costs = []ActionCost{{ResourceID: action, Amount: 1}}; spell.NoAction {
		preview.Costs = nil
	}
	if spell.ID == srd521.PowerWordHealSpell && choice == srd521.PowerWordHealStand {
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: "reaction", Amount: 1})
	}
	switch {
	case srd521.IsRitualChoice(choice):
		preview.Costs = []ActionCost{}
		preview.Options = append(preview.Options, "Ritual: no spell slot; casting takes its normal time plus 10 minutes, a Magic action on each turn while concentrating, confirmed uninterrupted, and ends current concentration.")
	case spell.Wished && spell.ID == srd521.HeroesFeastSpell:
		preview.Costs = []ActionCost{{ResourceID: "campaign-minute", Amount: srd521.HeroesFeastMeal / 60}}
		preview.Options = append(preview.Options, "Confirm the hour the guests eat.")
	case !spell.Wished && spell.ID == srd521.PlantGrowthSpell && choice == srd521.PlantEnrichment:
		preview.Costs = []ActionCost{{ResourceID: "campaign-minute", Amount: srd521.EnrichmentCastSeconds / 60}}
		preview.Options = append(preview.Options, "Confirm eight uninterrupted hours of casting; it ends current concentration.")
	case spell.Casting == srd521.CastingEightHours:
		preview.Costs = []ActionCost{{ResourceID: "campaign-minute", Amount: 8 * 60}}
		preview.Options = append(preview.Options, "Confirm eight uninterrupted hours of casting; it ends current concentration.")
	case spell.Casting == srd521.CastingTwelveHours:
		preview.Costs = []ActionCost{{ResourceID: "campaign-minute", Amount: 12 * 60}}
		preview.Options = append(preview.Options, "Confirm twelve uninterrupted hours of casting; it ends current concentration.")
	case spell.Casting == srd521.CastingDay:
		preview.Costs = []ActionCost{{ResourceID: "campaign-minute", Amount: 24 * 60}}
		preview.Options = append(preview.Options, "Confirm 24 uninterrupted hours of casting; it ends current concentration.")
	case srd521.WorkDays(spell.Casting) > 0:
		days := srd521.WorkDays(spell.Casting)
		preview.Costs = []ActionCost{{ResourceID: "campaign-minute", Amount: days * 24 * 60}}
		preview.Options = append(preview.Options, fmt.Sprintf("Confirm %d days of work without interruption; it ends current concentration.", days))
	case spell.Casting == srd521.CastingMinute:
		preview.Costs = []ActionCost{{ResourceID: "campaign-minute", Amount: 1}}
		preview.Options = append(preview.Options, "Confirm one uninterrupted minute of casting; it ends current concentration.")
	case spell.ID == srd521.HeroesFeastSpell:
		preview.Costs = []ActionCost{{ResourceID: "campaign-minute", Amount: 10 + srd521.HeroesFeastMeal/60}}
		preview.Options = append(preview.Options, "Confirm ten uninterrupted minutes of casting and the hour the guests eat; casting ends current concentration.")
	case spell.Casting == srd521.CastingTenMinutes:
		preview.Costs = []ActionCost{{ResourceID: "campaign-minute", Amount: 10}}
		preview.Options = append(preview.Options, "Confirm ten uninterrupted minutes of casting, with every recipient staying in range; it ends current concentration.")
	case spell.Casting == srd521.CastingHour:
		preview.Costs = []ActionCost{{ResourceID: "campaign-minute", Amount: 60}}
		preview.Options = append(preview.Options, "Confirm one uninterrupted hour of casting; it ends current concentration.")
	case spell.Concentrates(intent.SlotLevel) && choice != srd521.CohortRepeat:
		preview.Options = append(preview.Options, "Replaces your current concentration.")
	}
	slotMissing := ""
	switch {
	case item != nil:
		// The item pays, with itself or its charges: no slot and no feature.
		preview.Costs = append(preview.Costs, item.cost(sheet)...)
		preview.Options = append([]string{item.itemNote(sheet, spell)}, preview.Options...)
		preview.SourceIDs = append(preview.SourceIDs, item.Casting.Source)
		if item.Scroll != nil && item.Scroll.Scribe != nil {
			preview.SourceIDs = append(preview.SourceIDs, srd521.ScrollScribingSourceID)
		}
	case spell.Level == 0 || srd521.IsRitualChoice(choice) || choice == srd521.CohortRepeat:
		if intent.SlotLevel != 0 {
			slotMissing = "This casting spends no slot."
		}
	case srd521.MyriadFormsCast(&envelope.Build, srd521.CasterClassLevel(sheet), spell, choice):
		preview.SourceIDs = append(preview.SourceIDs, srd521.MyriadFormsSource)
		preview.Options = append(preview.Options, "Master of Myriad Forms: the selected Alter Self form uses its usual components and Magic action, no spell slot.")
	case srd521.FaithfulSteedChoice(choice):
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.ResourceFaithfulSteed, Amount: 1})
		preview.Options = append(preview.Options, "Faithful Steed: cast at level 2 without a spell slot, once per Long Rest.")
	case dragon.Free:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.FeatureDragonCompanion, Amount: 1})
		preview.Options = append(preview.Options, "Cast at level 5 without a spell slot, once per Long Rest.")
	case !srd521.ChainCast(choice) && !srd521.WildCompanionShapeCast(choice) && choice != srd521.ContactPatronChoice && choice != srd521.CohortWhispersGrave && choice != srd521.CohortMaskOfManyFaces && choice != srd521.CohortMistyVisions && choice != srd521.CohortDistantRealms && choice != srd521.CohortOtherworldlyLeap && choice != srd521.CohortAscendantStep && (intent.SlotLevel < spell.Level || intent.SlotLevel > 9):
		slotMissing = fmt.Sprintf("%s needs a level %d or higher slot.", spell.Label, spell.Level)
	case choice == srd521.CohortSignature:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: "signature-spells", Amount: 1})
	case choice == srd521.CohortPaladinSmite:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.ResourcePaladinsSmite, Amount: 1})
	case choice == srd521.CohortFavoredEnemy:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.FeatureFavoredEnemy, Amount: 1})
		preview.Options = append(preview.Options, "Favored Enemy: Hunter's Mark at level 1 with no spell slot, for one hour; it is never cast at a higher level.")
	case choice == srd521.CohortMastery:
	case choice == srd521.CohortNatural:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.ResourceNaturalRecovery, Amount: 1})
	case choice == srd521.CohortIntervention:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.ResourceDivineIntervention, Amount: 1})
	case srd521.ArcanumCast(&envelope.Build, spell, choice):
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: fmt.Sprintf("mystic-arcanum-%d", spell.Level), Amount: 1})
	case choice == srd521.CohortShadows || choice == srd521.CohortVigor || choice == srd521.CohortOneShadows:
	case srd521.WildCompanionShapeCast(choice):
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.FeatureWildShape, Amount: 1})
	case srd521.ChainCast(choice):
		preview.SourceIDs = append(preview.SourceIDs, srd521.PactOfTheChainSource)
		preview.Options = append(preview.Options, "Pact of the Chain: Magic action, no spell slot; consumes burning incense worth 10+ GP. The supported special forms are the Venomous Snake and the Sphinx of Wonder; giving up one of your attacks for the familiar's is unavailable. With Investment of the Chain Master the casting chooses a Fly or Swim Speed, and you command its attack with a Bonus Action.")
	case choice == srd521.CohortDistantRealms:
		preview.SourceIDs = append(preview.SourceIDs, srd521.DistantRealmsSource)
		preview.Options = append(preview.Options, "Visions of Distant Realms: cast Arcane Eye with its usual components and Magic action, no spell slot.")
	case choice == srd521.CohortMistyVisions:
		preview.SourceIDs = append(preview.SourceIDs, srd521.MistyVisionsSource)
		preview.Options = append(preview.Options, "Misty Visions: cast Silent Image with its usual components and Magic action, no spell slot.")
	case choice == srd521.CohortMaskOfManyFaces:
		preview.SourceIDs = append(preview.SourceIDs, srd521.MaskOfManyFacesSource)
		preview.Options = append(preview.Options, "Mask of Many Faces: cast Disguise Self with its usual components and Magic action, no spell slot.")
	case choice == srd521.CohortOtherworldlyLeap:
		preview.SourceIDs = append(preview.SourceIDs, srd521.OtherworldlyLeapSource)
		preview.Options = append(preview.Options, "Otherworldly Leap: cast Jump on yourself without a slot. Normal components and Bonus Action apply.")
	case choice == srd521.CohortAscendantStep:
		preview.SourceIDs = append(preview.SourceIDs, srd521.AscendantStepSource)
		preview.Options = append(preview.Options, "Ascendant Step: cast Levitate on yourself without a slot. Its components and Magic action apply.")
	case choice == srd521.CohortWhispersGrave:
		preview.SourceIDs = append(preview.SourceIDs, srd521.WhispersGraveSource)
		preview.Options = append(preview.Options, "Whispers of the Grave casts Speak with Dead without a spell slot. No separate undead control or action is created.")
	case choice == srd521.ContactPatronChoice:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.FeatureContactPatron, Amount: 1})
		preview.SourceIDs = append(preview.SourceIDs, srd521.ContactPatronSource)
		preview.Options = append(preview.Options, "Contact your own GM-authorized patron; no spell slot and automatic success on the Intelligence saving throw.")
	case choice == srd521.CohortDepths:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.FeatureGiftOfTheDepths, Amount: 1})
	case isInitiateFree(choice):
		resource, _ := srd521.GrantedFreeCast(spell.ID, choice)
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: resource, Amount: 1})
	case srd521.CastSlotsLeft(sheet, intent.SlotLevel) < 1:
		slotMissing = fmt.Sprintf("No level %d spell slot remains.", intent.SlotLevel)
	default:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.SlotResource(sheet, intent.SlotLevel), Amount: 1})
		if srd521.PactSlot(sheet, intent.SlotLevel) {
			preview.SourceIDs = append(preview.SourceIDs, srd521.PactMagicSource)
			preview.Options = append(preview.Options, fmt.Sprintf("One level %d slot from your Pact Magic pool; this is not a Mystic Arcanum use or a generic multiclass slot.", intent.SlotLevel))
		}

		if srd521.SpellRecallApplies(sheet, intent.SlotLevel) {
			preview.Options = append(preview.Options, fmt.Sprintf("Boon of Spell Recall: confirming rolls a d4; if it shows %d, the slot is not expended.", intent.SlotLevel))
		}
	}
	// Preparation, a Ritual from the spellbook and the free castings.
	if reason := srd521.CohortAccessReasonAt(&envelope.Build, srd521.CasterClassLevel(sheet), spell, choice, intent.SlotLevel); slotMissing == "" && reason != "" {
		slotMissing = reason
	}
	component := spell.ID
	if item != nil {
		component = ""
	}
	switch component {
	case srd521.RevivifySpell, srd521.RaiseDeadSpell, srd521.ResurrectionSpell, srd521.TrueResurrectionSpell:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.RevivifyDiamondID, Amount: 1})
	case srd521.ReincarnateSpell:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.RareOilsID, Amount: 1})
	case srd521.ProtectionFromEvilAndGoodSpell:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.HolyWaterID, Amount: 1})
	case srd521.GreaterRestoration, srd521.StoneskinSpell, srd521.NondetectionSpell:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.RestorationDustID, Amount: 1})
	case srd521.LegendLoreSpell, srd521.DivinationSpell, srd521.FindFamiliarSpell:
		if srd521.WildCompanionCast(choice) {
			preview.SourceIDs = append(preview.SourceIDs, srd521.WildCompanionSource)
			break
		}
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.IncenseID, Amount: 1})
	case srd521.TeleportCircleSpell:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.TeleportCircleInk, Amount: 1})
	case srd521.MagicMouthSpell:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.MagicMouthJadeID, Amount: 1})
	case srd521.IllusoryScriptSpell:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: "ink", Amount: 1})
	case srd521.ContinualFlameSpell:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.RubyDustID, Amount: 1})
	case srd521.HeroesFeastSpell:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.HeroesFeastBowl, Amount: 1})
	case srd521.TrueSeeingSpell:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.MushroomPowderID, Amount: 1})
	case srd521.ArcaneLockSpell, srd521.SequesterSpell, srd521.AwakenSpell, srd521.GlyphSpell, srd521.SymbolSpell, srd521.CloneSpell, srd521.HallowSpell:
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: storyMaterials[spell.ID].id, Amount: 1})
	}
	if plan.Story != nil {
		preview.Costs = append(preview.Costs, plan.Story.Astral.costs()...)
	}
	if plan.Story != nil && plan.Story.Ruling != nil && plan.Story.Ruling.Ward.StoredSlot > 0 {
		preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.SlotResource(sheet, plan.Story.Ruling.Ward.StoredSlot), Amount: 1})
		if plan.Story.HeldMaterial != nil {
			preview.Costs = append(preview.Costs, ActionCost{ResourceID: heldMaterials[plan.Story.Ruling.Ward.Stored].id, Amount: 1})
		}
	}
	if metamagic != nil {
		upfront := metamagic.Plan.Total
		if metamagic.Has("seeking-spell") {
			upfront -= metamagic.Plan.Cost("seeking-spell")
		}
		if upfront > 0 {
			preview.Costs = append(preview.Costs, ActionCost{ResourceID: srd521.ResourceSorceryPoints, Amount: upfront})
		}
		preview.Options = append(preview.Options, metamagicOptions(metamagic)...)
		if level := metamagic.Plan.EffectiveLevel; level != 0 {
			preview.Options = append(preview.Options, fmt.Sprintf("Twinned Spell: effective level %d for up to %d creatures; spend only the level %d slot.", level, plan.MaxTargets, intent.SlotLevel))
		}
		if careful != nil {
			var protected []string
			for _, target := range careful.Targets {
				if metamagic.Names("careful-spell", target.ID) {
					protected = append(protected, target.Label)
				}
			}
			if len(protected) > 0 {
				preview.Options = append(preview.Options, "Careful Spell protects: "+strings.Join(protected, ", ")+".")
			}
		}

		preview.SourceIDs = append(preview.SourceIDs, metamagic.Plan.SourceIDs...)
	}
	if evokerBlocked, err := prepareEvoker(ctx, database, campaign, pc, plan, &envelope.Build, sheet, intent, preview, lock); err != nil {
		return nil, err
	} else if blocked == "" {
		blocked = evokerBlocked
	}
	switch {
	case spell.NeedsComponents(choice) && srd521.MetamagicComponentsFor(&envelope.Build, spell, choice, picks) != "":
		preview.Reason = srd521.MetamagicComponentsFor(&envelope.Build, spell, choice, picks)
		// Name the focus to have when it is all that is missing.
		if !casting.Focus && materialReplaced(&envelope.Build, spell, choice) {
			casting.Focus = true
			if srd521.MetamagicComponentsFor(&envelope.Build, spell, choice, picks) == "" {
				preview.Reason = materialReason(&envelope.Build, spell, choice)
			}
			casting.Focus = false
		}
	case slotMissing != "":
		preview.Reason = slotMissing
	case blocked != "":
		if careful != nil && len(careful.Targets) > 0 &&
			slices.ContainsFunc(metamagic.Picks, func(p srd521.MetamagicPick) bool { return p.Option == "careful-spell" && len(p.Targets) == 0 }) {
			preview.CarefulRecipients = careful
		}

		if heightened != nil && len(heightened.Targets) > 0 &&
			slices.ContainsFunc(metamagic.Picks, func(p srd521.MetamagicPick) bool { return p.Option == "heightened-spell" && len(p.Targets) == 0 }) {
			preview.HeightenedRecipients = heightened
		}
		preview.Reason = blocked
	case len(plan.Targets) == 0:
		preview.Reason = "No eligible known target."
	default:
		preview.Available, preview.Reason = true, ""
		if hurl {
			preview.Options = append(preview.Options, srd521.HurlPreview(sheet, hurlSlot))
			preview.SourceIDs = append(preview.SourceIDs, srd521.HurlThroughHellSource)
		}
	}
	return result, nil
}

// ShieldWindowReason refuses Shield outside the reaction window a foe's hit
// opens.
const ShieldWindowReason = "Shield is a Reaction to being hit by an attack roll: cast it from the reaction window while the hit waits."

// isInitiateFree reports a free cast of a Magic Initiate or species spell.
func isInitiateFree(choice string) bool {
	_, ok := srd521.GrantedFreeCast("", choice)
	return ok
}

// HellishRebukeWindowReason refuses Hellish Rebuke outside the reaction window
// a foe's damaging hit opens.
const HellishRebukeWindowReason = "Hellish Rebuke is a Reaction to taking damage from a creature you can see within 60 feet: cast it from the reaction window after the damaging hit."
