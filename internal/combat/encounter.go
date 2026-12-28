package combat

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const (
	EncounterStart   = "combat-start"
	EncounterEndTurn = "combat-end-turn"
	EncounterMove    = "combat-move"
	// EncounterJump spends the fixed 10 feet required by an active Jump spell.
	// Its entry is the declared distance, from 1 through 30 feet.
	EncounterJump       = "combat-jump"
	EncounterDash       = "combat-dash"
	EncounterApproach   = "combat-approach"
	EncounterRetreat    = "combat-retreat"
	EncounterDropProne  = "combat-drop-prone"
	EncounterExtinguish = "combat-extinguish-burning"
	EncounterStand      = "combat-stand"
	EncounterDodge      = "combat-dodge"
	EncounterHide       = "combat-hide"
	EncounterEscape     = "combat-escape"
	// EncounterRage enters or extends a Barbarian's Rage with a
	// Bonus Action.
	EncounterRage = "combat-rage"
	// EncounterSecondWind is a Fighter's Second Wind, a Bonus Action.
	EncounterSecondWind = "combat-second-wind"
	// EncounterUnarmed is one Unarmed Strike; the intent's entry names the
	// damage, Grapple or Shove choice.
	EncounterUnarmed = "combat-unarmed-strike"
	// EncounterBonusUnarmed spends the Bonus Action on the Monk's Martial Arts
	// Unarmed Strike. It is the cost of an EncounterUnarmed entry with
	// "+bonus", never an intent of its own.
	EncounterBonusUnarmed = "combat-unarmed-strike-bonus"
	// EncounterWholeness is the Open Hand Monk's Wholeness of Body, a Bonus
	// Action.
	EncounterWholeness = "combat-wholeness-of-body"
	// EncounterLayOnHands is a Paladin's Lay On Hands, a Bonus Action
	// that touches the Paladin itself in this two-actor encounter.
	EncounterLayOnHands = "combat-lay-on-hands"
	// EncounterChannelDivinity is a Cleric's or Paladin's Channel
	// Divinity: the entry names the effect. Every effect takes the Magic action
	// except Divine Sense, whose Bonus Action is EncounterChannelBonus, never an
	// intent's kind.
	EncounterChannelDivinity = "combat-channel-divinity"
	EncounterChannelBonus    = "channel-divinity-bonus"
	// EncounterHolyNimbus is the Oath of Devotion Paladin's Holy Nimbus: a
	// Bonus Action to manifest it. Ending it and restoring its use take no
	// action; they are entries of this intent and spend EncounterNimbusFree,
	// which is never an intent's kind.
	EncounterHolyNimbus = "combat-holy-nimbus"
	// EncounterPresence is the Berserker's Intimidating Presence: a Bonus
	// Action. Its restore entry spends a Rage use with no action and is
	// EncounterPresenceFree.
	EncounterPresence = "combat-intimidating-presence"
	// EncounterLandsAid is the Circle of the Land Druid's Land's Aid, a Magic
	// action.
	EncounterLandsAid = "combat-lands-aid"
	// EncounterSanctuary raises the Circle of the Land Druid's Nature's
	// Sanctuary (a Magic action); EncounterSanctuaryMove moves it (a Bonus
	// Action).
	EncounterSanctuary     = "combat-natures-sanctuary"
	EncounterSanctuaryMove = "combat-move-natures-sanctuary"
	EncounterPresenceFree  = "presence-free"
	EncounterNimbusFree    = "holy-nimbus-free"
	// EncounterSacredFree is what imbuing a weapon with Sacred Weapon spends: no
	// action of its own, because it is part of taking the Attack action. It is
	// never an intent's kind.
	EncounterSacredFree = "sacred-weapon-free"
	// EncounterUtilize is what an item use that takes the Utilize action spends:
	// Haste's extra action first, otherwise the action. It is never an intent's
	// kind.
	EncounterUtilize = "utilize-action"
	// EncounterRecall is the Reaction that calls a magic item back.
	EncounterRecall = "recall-item"
	// EncounterStonesDown is one Utilize action a turn, however many Ioun Stones it
	// takes down.
	EncounterStonesDown = "ioun-stones-down"
	// EncounterSleight picks a lock or a pocket, or disarms a trap (srd521.ParseSleight), with
	// the Utilize action or a Thief's Bonus Action.
	EncounterSleight = "combat-sleight-of-hand"
	// EncounterHandWeapon and EncounterHandObject take a weapon or another
	// object in hand, or put it away (HandCost).
	EncounterHandWeapon = "hand-weapon"
	EncounterHandObject = "hand-object"
	// EncounterSuperior is the Monk's Superior Defense at the start of its
	// turn. It spends Focus and none of the turn's resources.
	EncounterSuperior = "combat-superior-defense"
	// EncounterEndPalm ends the Open Hand Monk's Quivering Palm harmlessly. It
	// takes no action.
	EncounterEndPalm = "combat-end-quivering-palm"
	// EncounterStandDown ends a fight in which nobody left standing fights the
	// player. It takes no action.
	EncounterStandDown = "combat-stand-down"
	// EncounterInnateSorcery is a Sorcerer's Innate Sorcery, a Bonus
	// Action.
	EncounterInnateSorcery = "combat-innate-sorcery"
	// EncounterNaturesVeil is a Ranger's Nature's Veil, a Bonus
	// Action.
	EncounterNaturesVeil = "combat-natures-veil"
	// EncounterDragonWings is the isolated Draconic Sorcerer's Dragon Wings:
	// manifesting them is a Bonus Action. Dismissing them and restoring the use
	// with Sorcery Points take no action; they are an entry of this intent, and
	// spend EncounterWingsFree, which is never an intent's kind.
	EncounterDragonWings = "combat-dragon-wings"
	// EncounterDraconicFlight is a Dragonborn's Draconic Flight, a Bonus
	// Action. Retracting the wings takes no action: it is the "dismiss" entry
	// and spends EncounterWingsFree.
	EncounterDraconicFlight = "combat-draconic-flight"
	// EncounterBreathWeapon is a Dragonborn's Breath Weapon, which takes the
	// place of one attack of the Attack action.
	EncounterBreathWeapon = "combat-breath-weapon"
	// EncounterNightSpirit is the Boon of the Night Spirit's Merge with
	// Shadows: a Bonus Action.
	EncounterNightSpirit = "combat-night-spirit"
	// EncounterBlinkSteps is the Boon of Dimensional Travel's teleport, which
	// follows an Attack or Magic action immediately and costs nothing.
	EncounterBlinkSteps = "combat-blink-steps"
	EncounterWingsFree  = "dragon-wings-free"
	// EncounterWildShape is a Druid's Wild Shape: taking, replacing
	// or leaving a form is a Bonus Action. An "attack:" entry is one of the
	// form's attacks and spends EncounterWildShapeAttack, the Attack action,
	// which is never an intent's kind. So is a "form-attack:" entry, of the Beast
	// that Polymorph made of anyone.
	EncounterWildShape       = "combat-wild-shape"
	EncounterWildShapeAttack = "wild-shape-attack"
	// EncounterDetonatePalm and EncounterForgoAttack are only what ending
	// Quivering Palm's vibrations with an action, or by forgoing one attack of
	// the Attack action, spends; they are never an intent's kind.
	EncounterDetonatePalm = "detonate-quivering-palm"
	EncounterForgoAttack  = "forgo-attack"
	// EncounterSteadyAim is a Rogue's Steady Aim, a Bonus Action
	// taken before any movement this turn.
	EncounterSteadyAim = "combat-steady-aim"
	// EncounterLightAttack and EncounterNickAttack are what the Light
	// property's extra attack spends: the Bonus Action, or with Nick nothing,
	// as part of the Attack action. They are the cost of a weapon attack entry
	// with "+light" or "+nick", never an intent's kind.
	EncounterLightAttack = "light-extra-attack"
	EncounterNickAttack  = "nick-extra-attack"
	// EncounterSpeedAttack is what a Scimitar of Speed's attack spends, the
	// Bonus Action: the cost of an entry with "+speed".
	EncounterSpeedAttack = "speed-attack"
	// EncounterDamageChoice settles the player's Savage Attacker window
	// (savage.go). It takes nothing from the turn.
	EncounterDamageChoice = srd521.DamageChoice
	// EncounterRollChoice settles the player's failed roll window
	// (roll_window.go). It takes nothing from the turn.
	EncounterRollChoice = srd521.RollChoice
	// EncounterFree is what an order that takes no action spends. It is never an
	// intent's kind.
	EncounterFree = "free"
	// EncounterCommandUndead commands the player's Animate Dead creatures, a
	// Bonus Action (allies.go).
	EncounterCommandUndead = "combat-command-undead"
	// EncounterCommandFamiliar commands the invested familiar of Investment
	// of the Chain Master to attack, a Bonus Action.
	EncounterCommandFamiliar = "combat-command-familiar"
	// EncounterOrderFamiliar tells the player's familiar which other action to take
	// on its next turn. It always obeys, so this takes nothing from the turn.
	EncounterOrderFamiliar = "combat-order-familiar"
	// EncounterFamiliarAttack is Pact of the Chain's exchange: the player forgoes one
	// attack of the Attack action, and the familiar makes one with its Reaction.
	EncounterFamiliarAttack = "combat-familiar-attack"
)

// StunAdvantage is the label of the Advantage a successful Stunning Strike
// save gives the next attack roll against the creature.
const StunAdvantage = "Stunning Strike: the target's next attack roll against it has Advantage"

// Labels for the Disadvantage the Dodge action gives an attack, and its source.
const (
	DodgeDisadvantage = "target is Dodging"
	DodgeSource       = "srd-5.2.1:content/rules-glossary/dodge"
)

// EncounterActor is public state for the explicitly known two-actor fixture.
type EncounterActor struct {
	ID            uuid.UUID `json:"id"`
	Name          string    `json:"name"`
	Player        bool      `json:"player"`
	HP            int       `json:"hp,omitempty"`
	MaxHP         int       `json:"max_hp,omitempty"`
	Initiative    int       `json:"initiative"`
	InitiativeDie int       `json:"initiative_die"`
	// InitiativeRoll records the dice when Advantage or Disadvantage touched
	// the player's roll.
	InitiativeRoll *srd521.InitiativeRoll `json:"initiative_roll,omitempty"`
	// Lucky says a Halfling's Luck applies to this actor's Initiative roll. It
	// is read only when the encounter starts and never saved.
	Lucky bool `json:"-"`
	// InitiativeDisadvantage names what gives this actor's Initiative roll
	// Disadvantage. Like Lucky, it is never saved.
	InitiativeDisadvantage []string `json:"-"`

	Speed int `json:"speed,omitempty"`
	// Beside is the foe that an ally went to (closing.go).
	Beside uuid.UUID `json:"beside,omitzero"`
	// Height is how high up in the air the actor is, in feet (aloft.go).
	Height int `json:"height_feet,omitempty"`
	// Depth is how deep down in a fissure the actor is, in feet (quake.go).
	Depth int `json:"depth_feet,omitempty"`
	// Wrested is the weapon that a spell took away from this foe.
	Wrested *Wrested `json:"wrested,omitempty"`
	// WalkBeforeFlight preserves walking Speed when a higher Fly Speed
	// supplies the turn budget. Zero keeps the legacy walking-only model.
	WalkBeforeFlight int `json:"walk_before_flight,omitempty"`
	// Exhaustion is a character's Exhaustion level, copied from its ledger; each
	// level takes 5 feet from every Speed.
	Exhaustion int `json:"exhaustion,omitempty"`
	// AttacksPerAction is how many attacks the actor's Attack action makes on
	// its turn, from its sheet at the encounter start. Zero means one.
	AttacksPerAction int `json:"attacks_per_action,omitempty"`
	// Elusive says the player is the level 18 Rogue, from its sheet at the
	// encounter start: no attack roll against it has Advantage unless it is
	// Incapacitated.
	Elusive bool `json:"elusive,omitempty"`
	// Courage says the player is a Paladin of level 10 or more with Aura of
	// Courage, from its sheet at the encounter start: while it is not
	// Incapacitated its Frightened instances have no effect and none can be
	// applied. The instances are not deleted.
	Courage bool `json:"courage,omitempty"`
	// Devotion says the player is an Oath of Devotion Paladin of level 7 or
	// more, from its sheet at the encounter start: while it is not Incapacitated
	// its Charmed instances have no effect and none can be applied (#879).
	Devotion bool `json:"devotion,omitempty"`
	// Aura is the player's Aura of Protection, from its sheet at the encounter
	// start. The auras above cover the allies that it covers.
	Aura *Aura `json:"aura,omitempty"`
	// Glow is the light of the player's planted Rod of Alertness, which guards allies in it.
	Glow *Aura `json:"glow,omitempty"`
	// PoisonImmune says the player is a Circle of the Land Druid of level 10
	// or more with Nature's Ward, from its sheet at the encounter start: the
	// Poisoned condition can't be applied to it.
	PoisonImmune bool `json:"poison_immune,omitempty"`
	// SpellInvisible is the source of the Invisible condition a live
	// Invisibility or Greater Invisibility gives the player. It is read from
	// the caster's Concentration each time the encounter is read and never
	// saved, so it ends with that Concentration.
	SpellInvisible string `json:"-"`
	// Wards are the live ward spells on the player or an ally, read again each
	// time the encounter is read, like SpellInvisible.
	Wards srd521.Wards `json:"-"`
	// Quelled says the actor is inside the player's Antimagic Field (antimagic.go).
	Quelled bool `json:"quelled,omitempty"`
	// Resized is the live Enlarge or Reduce on this creature (srd521.EnlargeChoice or
	// ReduceChoice), read again each time the encounter is read, like SpellInvisible.
	Resized string `json:"-"`
	// Sunlit says that a live Daylight shines on this creature. It is read again each
	// time, like Resized.
	Sunlit bool `json:"-"`
	// Rotting says that the curse of a Mummy's Rotting Fist keeps this creature from
	// regaining Hit Points. It is read again each time, like Resized.
	Rotting bool `json:"-"`
	// BefuddlementCast is re-read from the NPC source ledger, never exposed on public encounter state.
	BefuddlementCast string `json:"-"`
	// FoeInvisibility is the Invisibility a roster foe cast on itself and
	// concentrates on. FoeInvisibilityHits are the damage instances whose
	// Concentration saves are not yet rolled.
	FoeInvisibility     *srd521.Concentration `json:"foe_invisibility,omitempty"`
	FoeInvisibilityHits []int                 `json:"foe_invisibility_hits,omitempty"`
	// Smite is the player's open Divine Smite window (smite.go).
	Smite *SmiteWindow `json:"smite,omitempty"`
	// Savage is the player's open Savage Attacker choice (savage.go): a hit's
	// two damage rolls wait for the player, and no damage has applied yet.
	Savage *SavageWindow `json:"savage,omitempty"`
	// Roll is the player's open choice on its own failed roll (roll_window.go):
	// the miss or failure has no effect until the player chooses.
	Roll *RollWindow `json:"roll,omitempty"`
	// Dodging is set by the Dodge action until the start of the actor's next
	// turn. Dodge reads it with the actor's current conditions and Speed.
	Dodging bool `json:"dodging,omitempty"`
	// StunAdvantageBy is the Monk whose successful Stunning Strike save gives
	// the next attack roll against this actor Advantage, until the start of
	// that Monk's next turn.
	StunAdvantageBy uuid.UUID `json:"stun_advantage_by,omitempty"`
	// Superior is the player's active Superior Defense.
	Superior *srd521.SuperiorDefense `json:"superior,omitempty"`
	// Veil is the player's active Nature's Veil (ranger.go).
	Veil *srd521.NaturesVeilState `json:"natures_veil,omitempty"`
	// Size is the creature's declared size, read when it drags a creature it
	// grapples. Empty means unknown.
	Size string `json:"size,omitempty"`
	// Rage is the player's active Rage.
	Rage *srd521.RageState `json:"rage,omitempty"`
	// SlowedFeet is the Speed a Ray of Frost took, until the start of
	// SlowedBy's next turn. NoOpportunity is Shocking Grasp's rider, which
	// ends at the start of the actor's own next turn.
	SlowedFeet    int       `json:"slowed_feet,omitempty"`
	SlowedBy      uuid.UUID `json:"slowed_by,omitempty"`
	NoOpportunity bool      `json:"no_opportunity,omitempty"`
	// ReactionSpent says a foe took its Reaction, an Opportunity Attack, since
	// the start of its last turn.
	ReactionSpent bool `json:"reaction_spent,omitempty"`
	// HamstrungBy is the Barbarian whose Hamstring Blow takes 15 feet of
	// the actor's Speed until the start of that Barbarian's next turn.
	HamstrungBy uuid.UUID `json:"hamstrung_by,omitempty"`
	// StaggeredSave is a Staggering Blow's Disadvantage on this actor's next
	// saving throw, kept until that save is rolled. StaggeredBy is the
	// Barbarian whose Staggering Blow stops its Opportunity Attacks until the
	// start of that Barbarian's next turn.
	StaggeredSave bool      `json:"staggered_save,omitempty"`
	StaggeredBy   uuid.UUID `json:"staggered_by,omitempty"`
	// MasterySlowedBy is the player whose Slow mastery hit takes
	// srd521.SlowFeet of the actor's Speed until the start of its next turn.
	MasterySlowedBy uuid.UUID `json:"mastery_slowed_by,omitempty"`
	// ChilledBy is the Goliath whose Frost's Chill takes 10 feet of the actor's
	// Speed until the start of its next turn. LargeForm marks a player in Large
	// Form (goliath.go).
	ChilledBy uuid.UUID `json:"chilled_by,omitzero"`
	// WebbedBy is the giant spider whose Web Bolt leaves the actor with a Speed of 0
	// until the start of the spider's next turn.
	WebbedBy  uuid.UUID `json:"webbed_by,omitzero"`
	LargeForm bool      `json:"large_form,omitempty"`
	// Hidden is the player's Hide state: the DC to find it (hide.go).
	Hidden *HideState `json:"hidden,omitempty"`
	// Studied is the Fighter's open Studied Attacks window (studied_attacks.go).
	Studied *StudiedWindow `json:"studied,omitempty"`
	// Reckless is set by a Reckless Attack until the start of the actor's
	// next turn.
	Reckless bool `json:"reckless,omitempty"`
	// Swims is the actor's Swim Speed in a fight underwater (underwater.go), or 0.
	Swims int `json:"swims,omitempty"`
	// FreeMovement is a live Freedom of Movement on the actor or a worn Ring of
	// Free Action, read from its saved state whenever an action is confirmed.
	// RingFree says only the ring gives it: no Swim Speed, and no escape from a
	// nonmagical restraint.
	FreeMovement bool `json:"free_movement,omitempty"`
	RingFree     bool `json:"ring_free,omitempty"`
	// Worn is what the player's magic items change about it (worn_magic.go), and
	// DisplacementOff that damage stops its Cloak of Displacement until the start of
	// its next turn.
	Worn            srd521.WornMagic `json:"worn,omitzero"`
	DisplacementOff bool             `json:"displacement_off,omitempty"`
	// Shimmers is the turn in which its Robe of Scintillating Colors began to dazzle, until
	// the end of its next turn.
	Shimmers *TurnMark `json:"shimmers,omitempty"`
	// Foe holds this foe's own facts while another foe is the encounter's
	// focus (foes.go). An ally's facts always stay here.
	Foe *FoeFacts `json:"foe,omitempty"`
	// Shape is the Beast that a live Polymorph made of the actor (shape.go).
	Shape *Shape `json:"shape,omitempty"`
	// Grappler marks a player with the Grappler feat: Advantage against the
	// creature it grapples and Fast Wrestler's free drag.
	Grappler bool `json:"grappler,omitempty"`
	// Ally marks a friendly NPC on the player's side (allies.go). It is never
	// the focus, and the encounter does not wait for it to fall.
	Ally bool `json:"ally,omitempty"`
	// SlowSpell says a failed Slow save halves the actor's Speed; the turn
	// effect of the same name holds the rest of the spell.
	SlowSpell bool `json:"slow_spell,omitempty"`
	// SpentUses lists the limited uses a roster foe has spent in this
	// encounter, such as srd521.FoeHealingWord.
	SpentUses []string `json:"spent_uses,omitempty"`
	// Lethargic says Haste's wave of lethargy leaves the actor's Speed at 0
	// (its Incapacitated instance is in Conditions); the turn effect of the
	// same name ends both.
	Lethargic bool `json:"lethargic,omitempty"`
	// HasteSpell says Haste doubles the actor's Speed; the turn effect of the
	// same name holds the rest of the spell.
	HasteSpell bool `json:"haste_spell,omitempty"`
	// Dancing says Irresistible Dance made the actor spend all its movement
	// dancing in place: its Speed is 0 until the turn effect of the same name
	// ends.
	Dancing bool `json:"dancing,omitempty"`
	// SunderedBy is the Barbarian whose Sundering Blow gives the next attack
	// roll by another creature against this actor +5, until the start of that
	// Barbarian's next turn.
	SunderedBy uuid.UUID `json:"sundered_by,omitempty"`
	// HurledBy is the Warlock whose Hurl Through Hell sent the actor through
	// the Lower Planes (hurl.go). It is away until its Incapacitated
	// instance ends at the end of that Warlock's next turn.
	HurledBy uuid.UUID `json:"hurled_by,omitzero"`
	// Banished is the Banishment or Maze cast that holds the actor in a demiplane
	// (save_spells.go): it is away until that spell ends on it.
	Banished string `json:"banished,omitempty"`
	// Conditions holds the actor's Prone, Incapacitated and Unconscious state
	// and its source-bound condition instances, under the same JSON keys as
	// stats.srd521_conditions. Standing from Prone costs half its speed.
	srd521.Conditions
}

// Public returns a detached preview without NPC HP or its unplayed tactic.
// The durable engine state retains these private mechanical inputs.
func (e *Encounter) Public() *Encounter {
	copy := *e
	copy.NPCTactic = ""
	copy.Space = publicSpace(e.Space)
	if e.HitPaused() && e.Reaction != nil {
		// The Reaction is spent. Its trigger only survives to resume the
		// foe's turn once the player has chosen what follows its hit.
		reaction := *e.Reaction
		reaction.Pending = nil
		copy.Reaction = &reaction
	}
	copy.Mocked = slices.DeleteFunc(slices.Clone(e.Mocked), func(id uuid.UUID) bool { return slices.Contains(e.PrivateMocked, id) })
	copy.PrivateMocked = nil
	copy.Violet = nil
	copy.Mount = nil
	copy.Rolls = nil
	copy.Notices = nil
	copy.Actors = append([]EncounterActor(nil), e.Actors...)
	for i := range copy.Actors {
		copy.Actors[i].Conditions = copy.Actors[i].Conditions.Clone()
		if !copy.Actors[i].Player {
			copy.Actors[i].HP, copy.Actors[i].MaxHP = 0, 0
		}
		if s := copy.Actors[i].Shape; s != nil {
			copy.Actors[i].Shape = &Shape{Cast: s.Cast, Form: s.Form, Wild: s.Wild}
		}
		if f := copy.Actors[i].Foe; f != nil {
			parked := *f
			parked.Horse = nil
			parked.Tactic = ""
			parked.Space = publicSpace(f.Space)
			copy.Actors[i].Foe = &parked
		}
	}
	return &copy
}

// TurnBudget persists the current actor's remaining turn resources.
type TurnBudget struct {
	Righted         bool `json:"righted,omitempty"`
	SpecialMovement bool `json:"special_movement,omitempty"`
	// OneAttack says the active creature makes only one attack this turn
	// (Confusion's turn table).
	OneAttack bool `json:"one_attack,omitempty"`
	// HasteAction is Haste's extra action: one attack with the Attack action,
	// Dash, Disengage or Hide.
	HasteAction    bool `json:"haste_action,omitempty"`
	SurgeAction    bool `json:"surge_action,omitempty"`
	SurgeUsed      bool `json:"surge_used,omitempty"`
	SpellSlotSpent bool `json:"spell_slot_spent,omitempty"`
	// LeveledCast records an actual level 1+ cast, including slot-free items.
	LeveledCast bool `json:"leveled_cast,omitempty"`
	// LaterUse is the spell cast on this turn that its caster can use again only on
	// later turns, or "".
	LaterUse string `json:"later_use,omitempty"`
	// Quickened says the actor used Quickened Spell this turn: no level 1 or
	// higher spell follows on it.
	Quickened bool `json:"quickened,omitempty"`
	// Motes is how many more motes of light a Ring of Shooting Stars sends with the Magic
	// action it was used with.
	Motes          int  `json:"motes,omitempty"`
	ApotheosisUsed bool `json:"apotheosis_used,omitempty"`
	Action         bool `json:"action"`
	// PunchAndGrab says the Grappler's Punch and Grab was used this turn.
	PunchAndGrab bool `json:"punch_and_grab,omitempty"`
	// Attacks is how many attacks of the current Attack action remain, from
	// Extra Attack. It ends with the turn.
	Attacks     int  `json:"attacks,omitempty"`
	BonusAction bool `json:"bonus_action"`
	// Movement is what remains at the actor's unprojected Speed.
	Movement int `json:"movement"`
	// Moved is the distance in feet stepped this turn.
	Moved int `json:"moved,omitempty"`
	// RunUp is the distance walked right before now, for a running jump. JumpDoubled is Step
	// of the Wind's doubled jump distance, for this turn.
	RunUp       int  `json:"run_up,omitempty"`
	JumpDoubled bool `json:"jump_doubled,omitempty"`
	// Run is how many feet the actor just moved straight toward the creature RunAt
	// (shape.go).
	Run   int       `json:"run,omitempty"`
	RunAt uuid.UUID `json:"run_at,omitzero"`
	// Reshaped says the actor's shape changed after it took its action: no attack is
	// left of it. Follow is the attack that a Beast's charge added to it, or "".
	Reshaped bool   `json:"reshaped,omitempty"`
	Follow   string `json:"follow,omitempty"`
	// StonesDown says a Utilize action went into taking down Ioun Stones this turn.
	StonesDown bool `json:"stones_down,omitempty"`
	// JumpUsed records Jump's one jump on each of the affected creature's turns.
	JumpUsed bool `json:"jump_used,omitempty"`
	// StrideUsed says Tree Stride took the caster through its trees this turn.
	StrideUsed bool `json:"stride_used,omitempty"`
	// Floated is how far Levitate took the player up or down this turn.
	Floated int `json:"floated,omitempty"`
	// Returned says Blink brought the player back as this turn started, and they
	// can still choose the space.
	Returned bool `json:"returned,omitempty"`
	// FoeAttack is the roster foe's attack its turn picked, kept so a turn
	// that waits for the player's Reaction resumes with the same attack.
	FoeAttack string `json:"foe_attack,omitempty"`
	// AttackRolled says the actor made an attack roll this turn.
	AttackRolled bool `json:"attack_rolled,omitempty"`
	// FrenzyDealt says a Berserker's Frenzy damaged its first target this
	// turn.
	FrenzyDealt bool `json:"frenzy_dealt,omitempty"`
	// BrutalUsed says the Barbarian chose its one Brutal Strike of this turn,
	// whether or not the attack hit.
	BrutalUsed bool `json:"brutal_used,omitempty"`
	// DivineStrikeUsed says the Cleric's Divine Strike dealt damage this turn.
	DivineStrikeUsed bool `json:"divine_strike_used,omitempty"`
	// PactExtra says the second attack of this Attack action is Thirsting
	// Blade's: for the bonded pact weapon only.
	PactExtra bool `json:"pact_extra,omitempty"`
	// LifedrinkerUsed says the Warlock's Lifedrinker dealt damage this turn.
	LifedrinkerUsed bool `json:"lifedrinker_used,omitempty"`
	// EldritchSmiteUsed says the Warlock's Eldritch Smite was used this turn.
	EldritchSmiteUsed bool `json:"eldritch_smite_used,omitempty"`
	// HurlUsed says the Warlock's Hurl Through Hell was used this turn.
	HurlUsed bool `json:"hurl_used,omitempty"`
	// PrimalStrikeUsed says the Druid's Primal Strike dealt damage this turn.
	PrimalStrikeUsed bool `json:"primal_strike_used,omitempty"`
	// CleaveUsed says the Cleave mastery made its extra attack this turn.
	CleaveUsed bool `json:"cleave_used,omitempty"`
	// ColossusSlayerUsed says the Hunter's Colossus Slayer dealt damage this
	// turn, whoever's turn it is.
	ColossusSlayerUsed bool `json:"colossus_slayer_used,omitempty"`
	// SuperiorPreyUsed says Superior Hunter's Prey dealt damage this turn,
	// whoever's turn it is.
	SuperiorPreyUsed bool `json:"superior_prey_used,omitempty"`
	// HordeBreakerUsed says the Hunter made Horde Breaker's second attack on
	// this turn of its own, and Attacked lists the creatures it attacked this
	// turn (Horde Breaker needs one it has not).
	// Attacked holds those creatures' IDs, space-separated; a string keeps the
	// budget comparable.
	HordeBreakerUsed bool   `json:"horde_breaker_used,omitempty"`
	Attacked         string `json:"attacked,omitempty"`
	// LoadingFired says a Loading weapon already fired its one shot in the
	// Attack action under way.
	LoadingFired bool `json:"loading_fired,omitempty"`
	// BreathUsed says a Breath Weapon already replaced an attack of the Attack
	// action under way.
	BreathUsed bool `json:"breath_used,omitempty"`
	// LightWeapon is the item ID of the Light weapon the Attack action last
	// attacked with this turn; LightUsed says the Light property's extra
	// attack was made.
	LightWeapon string `json:"light_weapon,omitempty"`
	LightUsed   bool   `json:"light_used,omitempty"`
	// LightThrown says that attack threw its weapon, so another one of the
	// same stack is a different weapon.
	LightThrown bool `json:"light_thrown,omitempty"`
	// Rolled says the active creature rolled the sphere it is in, and may move
	// with it this turn.
	Rolled bool `json:"rolled,omitempty"`
	// Interacted says the turn's one free object interaction is used.
	Interacted bool `json:"interacted,omitempty"`
	// WeaponSwap is the weapon the player may still draw or put away as part
	// of the attack it just made with the Attack action.
	WeaponSwap bool `json:"weapon_swap,omitempty"`
	// Commanded is the Command the active creature follows this turn.
	Commanded string `json:"commanded,omitempty"`
	// CommandedAt is the creature a commanded attack names.
	CommandedAt uuid.UUID `json:"commanded_at,omitzero"`
	// Dazed says the active creature failed Cunning Strike's Daze save: this
	// turn it has only one of a move, an action or a Bonus Action.
	Dazed bool `json:"dazed,omitempty"`
	// Turned says the active creature is held by Turn Undead: on this turn it
	// moves as far from the Cleric as it can (engine/channel_divinity.go).
	Turned bool `json:"turned,omitempty"`
	// StunUsed says the Monk already used Stunning Strike this turn.
	StunUsed bool `json:"stun_used,omitempty"`
	// SavageUsed says Savage Attacker rolled twice on a hit this turn.
	SavageUsed bool `json:"savage_used,omitempty"`
	// SneakAttackUsed says the Rogue's Sneak Attack dealt damage this turn,
	// whoever's turn it is.
	SneakAttackUsed bool `json:"sneak_attack_used,omitempty"`
	// SteadyAim says the Rogue's next attack roll this turn has Advantage;
	// SpeedZero says Steady Aim left its Speed at 0 for the rest of the turn.
	SteadyAim bool `json:"steady_aim,omitempty"`
	SpeedZero bool `json:"speed_zero,omitempty"`
	// FleetStep says the Monk's Fleet Step window is open: its last spend was
	// a Bonus Action other than Step of the Wind, and Step of the Wind may
	// follow at once without a Bonus Action. Any other spend closes it.
	FleetStep bool `json:"fleet_step,omitempty"`
	// Passenger is the willing creature the Monk's paid Step of the Wind
	// carries along until the turn ends. Its movement provokes no Opportunity
	// Attacks.
	Passenger string `json:"passenger,omitempty"`
	// Disengaged says the active actor took the Disengage action this turn:
	// its movement provokes no Opportunity Attack until the turn ends.
	Disengaged bool `json:"disengaged,omitempty"`
	// ResurgenceUsed says the Druid's Wild Resurgence gave a Wild Shape use for
	// a slot this turn.
	ResurgenceUsed bool `json:"resurgence_used,omitempty"`
	// BlinkWindow says the player's last spend was an Attack or Magic action,
	// so Blink Steps may follow it immediately; anything else closes it.
	BlinkWindow bool `json:"blink_window,omitempty"`
	// Acted says the actor spent an action, Bonus Action, attack or movement
	// this turn. Superior Defense is only chosen at the start of a turn.
	Acted bool `json:"acted,omitempty"`
}

// Encounter is the supported two-actor fixture, separate from legacy combat.
// Initiative is rolled once. Equal totals put the player first (declared tie choice).
type Encounter struct {
	// Actual current location precipitation is re-read from its GM owner.
	SceneWeather string `json:"-"`
	// Felt are the foes the player can't see but locates by Tremorsense. It is
	// worked out again for every preview and confirmation.
	Felt                          []uuid.UUID  `json:"-"`
	OilSquare                     *OilSquare   `json:"oil_square,omitempty"`
	Ice                           *SlipperyIce `json:"slippery_ice,omitempty"`
	iceStep                       string
	iceStepKind                   string
	iceStepActor, iceStepLocation uuid.UUID
	iceStepFromMoved              int
	// ruledStepExtra is an ephemeral, owner-authorized movement surcharge.
	// It is set from a revalidated next-step ruling before preview or confirm.
	ruledStepExtra int
	// ruledStepFeet is the GM-authorized ordinary movement distance. It is
	// normally five feet; Acrobatic Movement uses ten feet to cross a wall or
	// liquid surface and end on safe ground.
	ruledStepFeet int
	// between is the ruling on the creature in the player's way (between.go).
	between *Between
	// jumpFeet comes from this action's live spell check. Never save it for reuse.
	jumpFeet int
	// longJump marks jumpFeet as an ordinary Long Jump, which no magic pays for.
	longJump bool

	Mount  *MountedTurn          `json:"mounted_turn,omitempty"`
	Bandit *srd521.BanditProfile `json:"bandit,omitempty"`
	Beast  *srd521.BeastProfile  `json:"beast,omitempty"`
	// Walled names the creatures on the far side of the caster's Wind Wall, and SmallCaster
	// says that the caster is Small or smaller, whom the wind stops in flight.
	Walled      []uuid.UUID `json:"walled,omitempty"`
	SmallCaster bool        `json:"small_caster,omitempty"`
	// Walls are the walls that spells of the player keep between creatures.
	Walls []Wall `json:"walls,omitempty"`
	// Chilled are the creatures that already went through the frigid air of a
	// broken Wall of Ice this turn.
	Chilled []uuid.UUID `json:"chilled,omitempty"`
	// crossings are who went through a broken wall. They are never saved.
	crossings []Crossing
	// Laid is the player's gear on the ground (gear_ground.go), and trodden who came into
	// it. The latter is never saved.
	Laid    []LaidGear `json:"laid_gear,omitempty"`
	trodden []Tread
	// Anchor is the player's Climber's Kit.
	Anchor *Anchor `json:"anchor,omitempty"`
	// Barriers are the spells of the player that stop some creatures or some spells.
	Barriers []Barrier `json:"barriers,omitempty"`
	// Hand is the player's Arcane Hand.
	Hand *Hand `json:"hand,omitempty"`
	// Lift is the creature that the player's Telekinesis or Levitate holds (aloft.go).
	Lift *Lift `json:"lift,omitempty"`
	// barred names the barrier that stopped the active creature. It is never saved.
	barred string
	// winks says whom the Antimagic Field made vanish or come back. It is never saved.
	winks []string
	// Merged is the caster Meld into Stone hides, or nil.
	Merged uuid.UUID `json:"merged,omitzero"`
	// Blinked says Blink took the player to the Ethereal Plane, until the start
	// of their next turn.
	Blinked bool `json:"blinked,omitempty"`
	// TimeStop is the player's live Time Stop, and Extra how many turns it or a
	// Thief's second turn has put into the fight's order.
	TimeStop *TimeStop `json:"time_stop,omitempty"`
	Extra    int       `json:"extra_turns,omitempty"`
	// Reflexes is a Thief's second turn in the first round, or nil.
	Reflexes *Reflexes `json:"reflexes,omitempty"`
	// Rolls are the last round's rolls against the player's side (recent_rolls.go).
	Rolls []RecentRoll `json:"rolls,omitempty"`
	// Overgrown names who stands in plants Plant Growth thickened.
	Overgrown []uuid.UUID `json:"overgrown,omitempty"`
	// Sanctuary is the Druid's live Nature's Sanctuary, or nil.
	Sanctuary *Sanctuary `json:"natures_sanctuary,omitempty"`
	// Tangled names who else stands in plants that are Difficult Terrain.
	Tangled []uuid.UUID `json:"tangled,omitempty"`
	// Mirage is what the player's Mirage Arcane does to the ground here, or nil.
	Mirage *Mirage `json:"mirage,omitempty"`
	// Notices are what enemies make of the player's illusions, as the storyteller said.
	Notices []Notice `json:"notices,omitempty"`
	// Foe is a roster stat block (docs/foe-roster.md).
	Foe      *srd521.FoeStatBlock `json:"foe,omitempty"`
	Reaction *ReactionState       `json:"reaction,omitempty"`
	// LethargyDue lists the creatures whose Haste just ended; the engine gives
	// each its lethargy when the action settles.
	LethargyDue []uuid.UUID `json:"lethargy_due,omitempty"`
	NPCTactic   string      `json:"npc_tactic,omitempty"`
	Space       *Space      `json:"space,omitempty"`
	ID          uuid.UUID   `json:"id"`
	Status      string      `json:"status"`
	// Departed says the fight ended because magic took the player elsewhere.
	Departed bool `json:"departed,omitempty"`
	// StoodDown says it ended because nobody left standing fought the player.
	StoodDown bool             `json:"stood_down,omitempty"`
	Round     int              `json:"round"`
	Turn      int              `json:"turn"`
	Actors    []EncounterActor `json:"actors"`
	Budget    TurnBudget       `json:"budget"`
	// Delayed holds the durable damage events waiting for a turn to end.
	Delayed []srd521.DelayedDamage `json:"delayed,omitempty"`
	// Emanation is the active Spirit Guardians, if any.
	Emanation *Emanation `json:"emanation,omitempty"`
	// Sapped is the creature a player's Sap hit gave Disadvantage on its next
	// attack roll. Its first attack roll consumes it; otherwise it ends at the
	// start of the player's next turn.
	Sapped *uuid.UUID `json:"sapped,omitempty"`
	// Mocked are the creatures a Vicious Mockery gave Disadvantage on their
	// next attack roll. A creature's first attack roll consumes it; otherwise it
	// ends with that creature's next turn.
	Mocked []uuid.UUID `json:"mocked,omitempty"`
	// PrivateMocked binds pending hearing-only Vicious Mockery riders; do not serialize it to a public projection.
	PrivateMocked []uuid.UUID `json:"private_mocked,omitempty"`
	// PeerlessSpent says the Boon of Combat Prowess turned a miss into a hit:
	// it returns when the player's own turn starts.
	PeerlessSpent bool `json:"peerless_spent,omitempty"`
	// Vexed is the player's open Vex, if any.
	Vexed *VexState `json:"vexed,omitempty"`
	// RageEnded says why the player's last Rage ended.
	RageEnded string `json:"rage_ended,omitempty"`
	// Zone and Hail are the caster's live Circle spell effects;
	// Timed are condition instances a spell ends on its own schedule.
	Zone *SpellZone `json:"zone,omitempty"`
	Hail *SpellHail `json:"hail,omitempty"`
	// Bead is a Delayed Blast Fireball whose spell has ended and that is about to
	// explode.
	Bead *SpellZone `json:"bead,omitempty"`
	// Ground lists the zones no Concentration owns, which end after a span of
	// rounds: Grease and Zone of Truth. They are read beside Zone and never
	// replace it; a new cast of the same spell replaces its earlier one.
	Ground []*SpellZone     `json:"ground,omitempty"`
	Timed  []TimedCondition `json:"timed,omitempty"`
	Violet []VioletRay      `json:"prismatic_violet,omitempty"`
	// Afflictions are the fixed-span, non-Concentration conditions spells gave.
	Afflictions []Affliction `json:"afflictions,omitempty"`
	// TurnEffects are the effects that act when a creature's turn starts or
	// ends (turn_effects.go).
	TurnEffects []TurnEffect `json:"turn_effects,omitempty"`
	// Defense is the player's live Superior Hunter's Defense Resistance, until
	// the end of the turn it was used on (ranger.go).
	Defense *srd521.HuntersDefenseState `json:"hunters_defense,omitempty"`
	// HitYou lists the creatures that hit the player with an attack roll this
	// turn, for Multiattack Defense; the next turn clears it (ranger.go).
	HitYou []uuid.UUID `json:"hit_you,omitempty"`
	// Light is the scene's trusted light ruling (scene_light.go).
	Light *SceneLight `json:"light,omitempty"`
	// Water says that the fight takes place underwater, and in which water
	// (underwater.go).
	Water string `json:"water,omitempty"`
	// Ink is the ink that creatures released in this fight (ink.go).
	Ink []Ink `json:"ink,omitempty"`
	// Gaze is the player's link to a companion's senses, and from the place a spell is
	// cast from while it is not the player's own (gaze.go).
	Gaze *Gaze `json:"gaze,omitempty"`
	from *lookout
	// AlertSwap is Alert's Initiative Swap window, open between rolling
	// Initiative and the first turn (alert.go).
	AlertSwap bool `json:"alert_swap,omitempty"`
	// CriticalMove is the immediate no-action window a Champion receives after
	// scoring a Critical Hit with Remarkable Athlete.
	CriticalMove *ChampionCriticalMoveWindow `json:"champion_critical_move,omitempty"`
	// GiantHits are the hits a Goliath's benefit can still follow (goliath.go).
	GiantHits *GiantHitWindow `json:"giant_hits,omitempty"`
	// Focus is the foe whose facts are Space, Bandit, Beast, Foe and NPCTactic;
	// Target is the foe the player last aimed at. Both stay empty with one
	// foe (foes.go).
	Focus  uuid.UUID `json:"focus,omitzero"`
	Target uuid.UUID `json:"target,omitzero"`

	// clock and clockRound are set by SetClock and never saved.
	clock, clockRound int
	// Derived from the player’s live concentration, never from an older encounter snapshot.
	minorElementalsGround *srd521.Concentration
	// onStep observes approach steps and is never saved.
	onStep func() error
	// gathered marks a Gathering, which is no fight (gathering.go).
	gathered bool
	// travelled is the movement of committed steps that the area rules have not
	// followed yet. It is never saved.
	travelled []Travel
	// stood names the NPCs that stood up from Prone as their turns started and
	// is never saved.
	stood []string
	// foeSpells are the roster foe spells this confirmation resolved, for its
	// narrative and receipt.
	foeSpells []*srd521.FoeSpellReceipt
	// foeFortitude are the Undead Fortitude saves this confirmation rolled.
	foeFortitude []*srd521.UndeadFortitudeReceipt
	// protected are the creatures that Gift of the Protectors kept at 1 Hit Point in
	// this confirmation.
	protected []uuid.UUID
}

// NewEncounter rolls the ordinary fixture's initiative without model input.
// advantage names what gives the player's roll Advantage; an Incapacitated
// player, and one with InitiativeDisadvantage, rolls with Disadvantage, and the
// two cancel.
func NewEncounter(player, foe EncounterActor, dexterity int, dice srd521.Dice, advantage ...string) (*Encounter, error) {
	disadvantage := player.InitiativeDisadvantage
	if player.IsIncapacitated() && !slices.Contains(disadvantage, srd521.IncapacitatedDisadvantage) {
		disadvantage = append([]string{srd521.IncapacitatedDisadvantage}, disadvantage...)
	}
	p, roll, err := srd521.RollInitiativeDie(advantage, disadvantage, player.Lucky, dice)
	if err != nil {
		return nil, err
	}
	player.InitiativeRoll = roll
	n := dice.Intn(20) + 1
	if n < 1 || n > 20 {
		return nil, fmt.Errorf("invalid initiative dice")
	}
	player.Player, player.Initiative, player.InitiativeDie = true, p+dexterity, p
	foe.Initiative, foe.InitiativeDie = n+foe.Initiative, n
	actors := []EncounterActor{player, foe}
	if foe.Initiative > player.Initiative {
		actors[0], actors[1] = foe, player
	}
	return &Encounter{Reaction: &ReactionState{Available: true}, ID: uuid.New(), Status: "active", Round: 1, Actors: actors, Budget: TurnBudget{Action: true, BonusAction: true, Movement: actorSpeed(actors[0])}}, nil
}

// NoteAttacked records that the player attacked creature id this turn.
func (e *Encounter) NoteAttacked(id uuid.UUID) {
	if !e.AttackedThisTurn(id) {
		e.Budget.Attacked += " " + id.String()
	}
}

// AttackedThisTurn reports that the player attacked creature id this turn.
func (e *Encounter) AttackedThisTurn(id uuid.UUID) bool {
	return strings.Contains(e.Budget.Attacked, id.String())
}

// Active returns the actor whose turn owns the budget.
func (e *Encounter) Active() *EncounterActor { return &e.Actors[e.Turn] }

// Spend validates and consumes one supported resource. A move spends five feet;
// scene/range adjudication remains a separate boundary. A Slowed player can
// take an action or a Bonus Action on its turn, not both (slowTurn).
func (e *Encounter) Spend(actor uuid.UUID, kind string) error {
	if err := e.slowTurn(actor, kind); err != nil {
		return err
	}
	if err := e.cloudTurn(actor, kind); err != nil {
		return err
	}
	if (kind == EncounterMove || kind == EncounterApproach || kind == EncounterRetreat) && e.Active().ID == actor && e.RidingHorse(actor) {
		return e.ride(actor, kind)
	}
	moved := e.Budget.Moved
	if err := e.spend(actor, kind); err != nil {
		return err
	}
	e.runUp(kind, e.Budget.Moved-moved)
	return nil
}

// cloudTurn refuses everything a wisp of cloud (Wind Walk) can't spend an action on: it
// only Dashes, or begins to take its own shape again.
func (e *Encounter) cloudTurn(actor uuid.UUID, kind string) error {
	if e.Status != "active" || e.Active().ID != actor || !e.Active().Player || e.Active().Wards.Cloud == "" ||
		slices.Contains([]string{EncounterDash, EncounterBonusDash, EncounterStepDash, srd521.WindWalkTurn}, kind) {
		return nil
	}
	spent, err := e.trySpend(actor, kind)
	if err != nil || spent == nil {
		return err
	}
	if before, after := e.Budget, *spent; before.Action && !after.Action || before.SurgeAction && !after.SurgeAction || before.HasteAction && !after.HasteAction || before.BonusAction && !after.BonusAction {
		return errors.New(srd521.WindWalkReason)
	}
	return nil
}

// trySpend is the budget after a spend tried on a detached copy, so that the real
// encounter changes only if it is allowed. It is nil when the copy refuses, which the real
// encounter does in its own words.
func (e *Encounter) trySpend(actor uuid.UUID, kind string) (*TurnBudget, error) {
	raw, err := json.Marshal(e)
	if err != nil {
		return nil, err
	}
	var trial Encounter
	if err := json.Unmarshal(raw, &trial); err != nil {
		return nil, err
	}
	if trial.spend(actor, kind) != nil {
		return nil, nil
	}
	return &trial.Budget, nil
}

// slowTurn refuses the second of an action and a Bonus Action on the turn of a
// player a live Slow holds.
func (e *Encounter) slowTurn(actor uuid.UUID, kind string) error {
	if e.Status != "active" || e.Active().ID != actor || !e.Active().Player || !e.Slowed(actor) {
		return nil
	}
	spent, err := e.trySpend(actor, kind)
	if err != nil || spent == nil {
		return err
	}
	action := e.Budget.Action && !spent.Action || e.Budget.SurgeAction && !spent.SurgeAction
	bonus := e.Budget.BonusAction && !spent.BonusAction
	switch {
	case action && bonus:
		return errors.New(srd521.SlowTurnRefusal)
	case action:
		if reason := srd521.SlowTurnReason(false, !e.Budget.BonusAction, "action"); reason != "" {
			return errors.New(reason)
		}
	case bonus:
		if reason := srd521.SlowTurnReason(!e.Budget.Action, false, "bonus-action"); reason != "" {
			return errors.New(reason)
		}
	}
	return nil
}

func (e *Encounter) spend(actor uuid.UUID, kind string) error {
	// A player at 0 HP stays in the encounter but can only end its turn.
	if e.Status != "active" || e.Active().ID != actor || (e.Active().HP <= 0 && kind != EncounterEndTurn) {
		return fmt.Errorf("not this actor's turn")
	}
	move := kind == EncounterMove || kind == EncounterJump || kind == EncounterApproach || kind == EncounterRetreat || kind == EncounterStand || kind == EncounterDropProne
	if reason := e.Active().UnavailableReason(move); reason != "" && kind != EncounterEndTurn {
		return fmt.Errorf("%s", reason)
	}
	// A Savage Attacker choice holds every other action: the hit's damage has
	// not applied yet.
	if w := e.Active().Savage; w != nil && kind != EncounterDamageChoice {
		return fmt.Errorf("%s", SavageWaitingReason)
	}
	// So does a failed roll's choice: its outcome has not applied yet.
	if w := e.Active().Roll; w != nil && kind != EncounterRollChoice {
		return fmt.Errorf("%s", RollWaitingReason)
	}
	if kind == EncounterFree || kind == srd521.ItemUseFree {
		return nil
	}
	// Anything but a Bonus Action spell closes a smite window: the smite must
	// follow its hit immediately. Another Bonus Action spends the Bonus Action
	// the smite needs, so it cannot make a late smite possible.
	if kind != srd521.ConsumableUse {
		e.Active().Smite = nil
	}
	// Fleet Step's window holds only for the Step that immediately follows.
	fleet := e.Budget.FleetStep && IsStepKind(kind)
	e.Budget.FleetStep = false
	// Each attack of the Attack action lets the player draw or put away one
	// weapon, before or after it.
	swap := kind == srd521.MartialAttack || kind == EncounterUnarmed || kind == EncounterNickAttack
	freeHands, closed := false, 0
	switch kind {
	case EncounterHandWeapon, EncounterHandObject:
		freeHands = true
		switch e.HandCost(kind == EncounterHandWeapon) {
		case HandCostAttack:
			e.Budget.WeaponSwap = false
		case HandCostInteraction:
			e.Budget.Interacted = true
		default:
			freeHands = false
			if e.Budget.HasteAction {
				e.Budget.HasteAction = false
			} else if err := e.spendAction(true); err != nil {
				return fmt.Errorf("You already handled one object this turn, and drawing or putting away another takes an action: none is left")
			}
		}
	case srd521.ActionSurge:
		if e.Budget.SurgeUsed {
			return fmt.Errorf("Action Surge already used this turn")
		}
		e.Budget.SurgeUsed, e.Budget.SurgeAction = true, true
	case srd521.MartialAttack, EncounterUnarmed, EncounterForgoAttack, EncounterWildShapeAttack, EncounterBreathWeapon, EncounterFamiliarAttack:
		// A further attack of the Attack action already taken costs nothing.
		if e.Budget.Attacks > 0 {
			if kind == EncounterBreathWeapon {
				if e.Budget.BreathUsed {
					return fmt.Errorf("your Breath Weapon already replaced an attack of this Attack action")
				}
				e.Budget.BreathUsed = true
			}
			e.Budget.Attacks--
			break
		}
		if err := e.spendAction(true); err != nil {
			// Haste's extra action allows one attack, whatever Extra Attack gives.
			if !e.Budget.HasteAction {
				return err
			}
			e.Budget.HasteAction, e.Budget.Attacks, e.Budget.LoadingFired, e.Budget.BreathUsed = false, 0, false, kind == EncounterBreathWeapon
			break
		}
		// A Slowed player makes one attack with the Attack action.
		perAction := max(1, e.Active().AttacksPerAction)
		if e.Active().Player && e.Slowed(actor) {
			perAction = srd521.SlowAttacks(perAction)
		}
		e.Budget.Attacks, e.Budget.LoadingFired, e.Budget.BreathUsed = perAction-1, false, kind == EncounterBreathWeapon
	case EncounterDetonatePalm:
		if err := e.spendAction(true); err != nil {
			return err
		}
	case srd521.TirelessKind, srd521.EndGaseousForm, srd521.WindWalkTurn, EncounterChannelDivinity, EncounterLandsAid, EncounterSanctuary:
		// A Magic action: Action Surge's extra action can't be one.
		if err := e.spendAction(false); err != nil {
			return err
		}
	case EncounterBonusDash, EncounterBonusDisengage, EncounterBonusHide, EncounterBonusDashDisengage, EncounterBonusDisengageDodge, EncounterStepDash, EncounterStepDashDisengage:
		if !fleet && !e.Budget.BonusAction {
			return fmt.Errorf("bonus action already spent")
		}
		if !fleet {
			e.Budget.BonusAction = false
		}
		if (kind == EncounterBonusDash || kind == EncounterBonusDashDisengage || kind == EncounterStepDash || kind == EncounterStepDashDisengage) && !e.Budget.SpeedZero {
			e.Budget.Movement += actorSpeed(*e.Active())
		}
		if kind == EncounterBonusDisengage || kind == EncounterBonusDashDisengage || kind == EncounterStepDashDisengage || kind == EncounterBonusDisengageDodge {
			e.Budget.Disengaged = true
		}
		if kind == EncounterBonusDisengageDodge {
			e.Active().Dodging = true
		}
		if kind == EncounterStepDashDisengage {
			e.Budget.JumpDoubled = true
		}
	case EncounterStonesDown:
		if e.Budget.StonesDown {
			return nil
		}
		if err := e.Spend(actor, EncounterUtilize); err != nil {
			return err
		}
		e.Budget.StonesDown = true
	case EncounterCollectSelf, srd521.SpellCast, srd521.ItemUse, srd521.FirstAid, EncounterUtilize, EncounterDash, EncounterDodge, EncounterHide, EncounterEscape, EncounterDisengage, EncounterHelp:
		if kind == EncounterEscape && e.escapable() == nil {
			return fmt.Errorf("You are not Grappled.")
		}
		// Haste's extra action is for these four, so it goes first: the
		// action stays free for a full Attack action.
		if hasteKind := kind == EncounterDash || kind == EncounterHide || kind == EncounterDisengage || kind == EncounterUtilize; hasteKind && e.Budget.HasteAction {
			e.Budget.HasteAction = false
		} else if err := e.spendAction(kind != srd521.SpellCast); err != nil {
			return err
		}
		if kind == EncounterDash && !e.Budget.SpeedZero {
			e.Budget.Movement += actorSpeed(*e.Active())
		}
		if kind == EncounterDodge {
			e.Active().Dodging = true
		}
		if kind == EncounterDisengage {
			e.Budget.Disengaged = true
		}
	case srd521.ConsumableUse, srd521.ItemUseBonus, srd521.EndGaseousFormBonus, srd521.EndAnimalShape, srd521.BardicInspirationGive, srd521.SpeciesAction, srd521.FlexibleToSlot, srd521.FeaturePactOfTheBlade, EncounterRage, EncounterSecondWind, EncounterBonusUnarmed, EncounterSpeedAttack, EncounterWholeness, EncounterLayOnHands, EncounterInnateSorcery, EncounterNaturesVeil, EncounterDragonWings, EncounterDraconicFlight, EncounterWildShape, EncounterCommandUndead, EncounterCommandFamiliar, EncounterChannelBonus, EncounterHolyNimbus, EncounterNightSpirit, EncounterPresence, EncounterSanctuaryMove, EncounterCloudsJaunt, EncounterLargeForm, srd521.FeatureGazeTwoMinds, EncounterGaze:
		if !e.Budget.BonusAction {
			return fmt.Errorf("bonus action already spent")
		}
		e.Budget.BonusAction = false
	case EncounterRecall:
		if e.Reaction == nil || !e.Reaction.Available || e.Reaction.Pending != nil {
			return fmt.Errorf("reaction already spent")
		}
		e.Reaction.Available = false
	case EncounterLightAttack, EncounterNickAttack:
		switch {
		case e.Budget.LightWeapon == "":
			return fmt.Errorf("The Light property's extra attack follows an attack with a Light weapon you made as part of the Attack action this turn.")
		case e.Budget.LightUsed:
			return fmt.Errorf("You already made the Light property's extra attack this turn.")
		case kind == EncounterLightAttack && !e.Budget.BonusAction:
			return fmt.Errorf("bonus action already spent")
		}
		e.Budget.LightUsed = true
		if kind == EncounterLightAttack {
			e.Budget.BonusAction = false
		}
	case EncounterSteadyAim:
		switch {
		case !e.Budget.BonusAction:
			return fmt.Errorf("bonus action already spent")
		case e.Budget.Moved > 0:
			return fmt.Errorf("Steady Aim needs you not to have moved this turn.")
		}
		e.Budget.BonusAction, e.Budget.SteadyAim, e.Budget.SpeedZero, e.Budget.Movement = false, true, true, 0
	case EncounterMount, "mount-independent", "dismount", "horse-dash", "horse-disengage", "horse-dodge", "horse-move":
		return e.spendMount(kind)
	case EncounterExtinguish:
		if e.Mount != nil || e.Active().WalkBeforeFlight > 0 || e.Budget.SpecialMovement {
			return fmt.Errorf("Rolling to extinguish requires a grounded creature.")
		}
		if !e.Active().IsProne() {
			speed, _, err := e.walkingBudget()
			if err != nil {
				return err
			}
			if speed == 0 {
				return fmt.Errorf("Your Speed is 0, so you can't drop Prone.")
			}
		}
		if err := e.spendAction(true); err != nil {
			return err
		}
		if !e.Active().IsProne() {
			after, err := e.Active().WithInstance(srd521.ConditionInstance{ID: "burning-prone:" + actor.String(), Condition: srd521.ConditionProne, Source: srd521.BurningHazardSource})
			if err != nil {
				return err
			}
			e.Active().Conditions = after
		}
	case EncounterDropProne:
		if e.Active().IsProne() {
			return fmt.Errorf("You are already Prone.")
		}
		speed, _, err := e.walkingBudget()
		if err != nil {
			return err
		}
		if speed == 0 {
			return fmt.Errorf("Your Speed is 0, so you can't drop Prone.")
		}
		after, err := e.Active().WithInstance(srd521.ConditionInstance{ID: "drop-prone:" + actor.String(), Condition: srd521.ConditionProne, Source: srd521.DropProneSource})
		if err != nil {
			return err
		}
		e.Active().Conditions = after
	case EncounterStand:
		if e.Budget.SpecialMovement {
			return fmt.Errorf("Standing after using a special speed isn't supported this turn.")
		}
		speed, left, err := e.walkingBudget()
		if err != nil {
			return err
		}
		half := speed / 2
		if !e.Active().IsProne() {
			return fmt.Errorf("You are not Prone.")
		}
		if speed == 0 {
			return fmt.Errorf("Your Speed is 0, so you can't stand up.")
		}
		if left < half {
			return fmt.Errorf("Standing up requires %d feet of movement.", half)
		}
		e.Budget.Righted = true
		e.Budget.Movement -= half
		e.Active().EndProne()
	case EncounterMove, EncounterJump, EncounterApproach, EncounterRetreat:
		if ((e.IceTracked() || e.iceStep != "") && e.Active().Player && (e.iceStep == "" || e.iceStepKind != kind)) || (e.IceTracked() && !e.Active().Player && e.dragging()) {
			return fmt.Errorf("The actual ice occupancy needs a ruled movement step.")
		}
		if e.Active().WalkBeforeFlight > 0 && e.Budget.Righted {
			return fmt.Errorf("Using a special speed after standing isn't supported this turn.")
		}
		if reason := e.adrift(e.Active()); reason != "" {
			return fmt.Errorf("%s", reason)
		}
		if err := e.penned(actor, e.other().ID, kind, e.Space); err != nil {
			return err
		}
		if kind == EncounterApproach {
			if reason := e.conditionsOf(*e.Active()).CanApproach(e.other().ID.String()); reason != "" {
				return fmt.Errorf("%s", reason)
			}
		}
		var passage *Passage
		feet := e.ruledMovementFeet()
		if kind == EncounterApproach {
			var err error
			if passage, err = e.Passage(); err != nil {
				return err
			}
			if passage != nil {
				feet = passage.Feet
			}
		}
		cost, err := e.moveCostFor(kind)
		if err != nil {
			return err
		}
		// The step is paid at the Speed in force in the space being left.
		halved, err := e.Halved(actor)
		if err != nil {
			return err
		}
		if left := srd521.SwitchingMovementLeft(e.Budget.Movement, e.BaseSpeed(), halved); halved && left < cost {
			return fmt.Errorf("Inside Spirit Guardians, Speed is %d: %d feet of movement are left this turn, and this step needs %d.", srd521.HalvedSpeed(e.BaseSpeed()), max(0, left), cost)
		}
		if e.Budget.Movement < cost {
			if e.Active().IsProne() {
				return fmt.Errorf("Crawling 5 feet while Prone costs %d feet of movement; stand up or end your turn.", cost)
			}
			return fmt.Errorf("insufficient movement")
		}
		// A grappler drags the creature it grapples along, so the distance
		// between them does not change.
		if kind != EncounterMove && kind != EncounterJump && !e.dragging() {
			if e.Space == nil {
				return fmt.Errorf("Clarify spatial facts before moving.")
			}
			space := *e.Space
			height := -1
			if passage != nil {
				err = space.pass(passage)
			} else if height, err = e.climb(e.Active(), kind, &space); err == nil && height < 0 {
				err = space.Move(kind)
			}
			if err != nil {
				return err
			}
			if err := e.mirageBars(e.npc().ID, kind); err != nil {
				return err
			}
			if err := e.step(actor, e.npc().ID, e.Space.along(), &space, false); err != nil {
				return err
			}
			if e.Active().Player {
				e.follow(e.npc().ID, space.along()-e.Space.along())
			}
			closed = e.Space.along() - space.along()
			e.Space = &space
			if height >= 0 {
				e.setHeight(actor, height)
			}
			if kind == EncounterApproach {
				e.cross(actor, e.other().ID)
			}
		}
		knownStenchPair := kind != EncounterMove && kind != EncounterJump && !e.dragging()
		e.noteGhastStenchMove(actor, knownStenchPair)
		if e.dragging() {
			e.noteGhastStenchMove(e.other().ID, true)
			e.drag(e.other().ID)
		}
		e.Budget.Movement -= cost
		// A jump leaves the ground: only the ground's own steps travel over it.
		if kind != EncounterJump {
			e.travel(actor, feet)
			if e.dragging() {
				e.travel(e.other().ID, e.ruledMovementFeet())
			}
		} else {
			e.strays(actor)
		}
		if e.Active().WalkBeforeFlight > 0 {
			e.Budget.SpecialMovement = true
		}
		if kind == EncounterJump {
			e.Budget.Moved += e.jumpFeet
			e.Budget.JumpUsed = e.Budget.JumpUsed || !e.longJump
			e.jumpFeet, e.longJump = 0, false
		} else {
			e.Budget.Moved += feet
		}
		if e.Active().Player {
			e.clearEyebiteFlightRoutes()
		}
		e.ruledStepExtra = 0
		e.ruledStepFeet = 0
	case srd521.WildResurgenceUse:
		// Once on each of the Druid's turns, with no action.
		if e.Budget.ResurgenceUsed {
			return fmt.Errorf("You already used Wild Resurgence this turn.")
		}
		e.Budget.ResurgenceUsed = true
	case EncounterEndTurn, EncounterStandDown, EncounterSuperior, EncounterEndPalm, EncounterWingsFree, EncounterLargeFormFree, EncounterNimbusFree, EncounterPresenceFree:
	case EncounterSacredFree:
		// Part of taking the Attack action: it needs that action still to be taken
		// or under way, and takes nothing of its own.
		if !e.Budget.Action && e.Budget.Attacks < 1 {
			return fmt.Errorf("Sacred Weapon is used when you take the Attack action.")
		}
	case EncounterBlinkSteps:
		if !e.Budget.BlinkWindow {
			return fmt.Errorf("Blink Steps follow an Attack or Magic action immediately.")
		}
	case EncounterDamageChoice:
		if e.Active().Savage == nil {
			return fmt.Errorf("No Savage Attacker choice is open.")
		}
	case EncounterRollChoice:
		if e.Active().Roll == nil {
			return fmt.Errorf("No failed roll waits for your choice.")
		}
	default:
		return fmt.Errorf("unsupported encounter action")
	}
	if swap && e.Active().Player {
		e.Budget.WeaponSwap = true
	}
	e.ran(kind, closed)
	if !freeHands && kind != EncounterDropProne && kind != EncounterEndTurn && kind != EncounterStandDown && kind != EncounterSuperior && kind != EncounterEndPalm && kind != EncounterWingsFree && kind != EncounterLargeFormFree && kind != EncounterNimbusFree && kind != EncounterSacredFree && kind != EncounterPresenceFree && kind != srd521.WildResurgenceUse && kind != EncounterDamageChoice && kind != EncounterRollChoice {
		e.Budget.Acted = true
	}
	// Spends that take no action leave Blink Steps' window and Merge with
	// Shadows alone: the end of the turn, a free ending, a window's answer and
	// the activation itself. Blink Steps may only follow the Attack or Magic
	// action just taken, so any other action, a move included, closes it.
	free := freeHands || kind == EncounterDropProne || kind == EncounterEndTurn || kind == EncounterStandDown || kind == EncounterDamageChoice || kind == EncounterRollChoice || kind == EncounterSuperior || kind == EncounterEndPalm || kind == EncounterWingsFree || kind == EncounterLargeFormFree || kind == EncounterNimbusFree || kind == EncounterSacredFree || kind == EncounterPresenceFree || kind == srd521.WildResurgenceUse
	if !free && kind != EncounterBlinkSteps {
		e.Budget.BlinkWindow = e.Active().Player && (kind == srd521.MartialAttack || kind == EncounterUnarmed || kind == EncounterWildShapeAttack || kind == EncounterBreathWeapon || kind == srd521.SpellCast)
	}
	if kind == EncounterBlinkSteps {
		e.Budget.BlinkWindow = false
	}
	// Merge with Shadows ends immediately after any later action or Bonus
	// Action; moving doesn't end it.
	if e.Active().Player && kind != EncounterNightSpirit && !move && !free {
		e.EndMergedShadows()
	}
	e.EndGrapples()
	return nil
}

// OtherOfStack reports that the Light property's extra attack, thrown, can use
// another weapon of the stack the Attack action attacked with. spare is how
// many of the stack are not thrown away.
func (e *Encounter) OtherOfStack(throw bool, spare int) bool {
	return throw && (spare > 1 || e.Budget.LightThrown && spare > 0)
}

// What drawing or putting away an object costs the active creature.
const (
	HandCostAttack      = "attack"
	HandCostInteraction = "interaction"
	HandCostAction      = "utilize"
)

// HandCost is the cheapest way the active creature has left to take an object
// in hand or put it away: as part of the attack it just made, for a weapon;
// the turn's one free object interaction; or the Utilize action.
func (e *Encounter) HandCost(weapon bool) string {
	switch {
	case weapon && e.Budget.WeaponSwap:
		return HandCostAttack
	case !e.Budget.Interacted:
		return HandCostInteraction
	}
	return HandCostAction
}

// spendAction spends the turn's action or, when surge allows it, Action
// Surge's extra one. Taking another action ends the unused attacks of an
// earlier Attack action.
func (e *Encounter) spendAction(surge bool) error {
	switch {
	case e.Budget.Action:
		e.Budget.Action = false
	case surge && e.Budget.SurgeAction:
		e.Budget.SurgeAction = false
	default:
		return fmt.Errorf("no eligible action remains")
	}
	e.Budget.Attacks = 0
	return nil
}

// Approach moves the active NPC toward the player in 5-foot steps along the
// declared distance while it is beyond within feet and its movement and a
// clear path allow. An Octopus that fled in its ink stays away. It returns the feet closed and whether it ended within
// that distance. Unresolved spatial facts return an error before moving.
func (e *Encounter) Approach(within int) (int, bool, error) {
	if e.Space == nil {
		return 0, false, fmt.Errorf("Clarify spatial facts before moving.")
	}
	if err := e.Space.Validate(); err != nil {
		return 0, false, err
	}
	start := *e.Space
	for e.Status == "active" && *e.Space.DistanceFeet > within && !e.KeepsAway(e.Active().ID) {
		// A blocked path, an unseen target or spent movement ends the approach.
		if e.Spend(e.Active().ID, EncounterApproach) != nil {
			if d := e.Space.along(); !e.Active().Player {
				for _, b := range e.Barriers {
					if _, err := e.pass([]Barrier{b}, e.Active().ID, e.Active().ID, d, d-5, false); err != nil {
						e.barred = b.Label
					}
				}
				if e.mirageBars(e.Active().ID, EncounterApproach) != nil {
					e.barred = mirageLabel
				}
				if e.windBars(e.Active().ID, e.player().ID, e.Active().ID) {
					e.barred = windWallLabel
				}
			}
			break
		}
		if e.onStep != nil {
			if err := e.onStep(); err != nil {
				return 0, false, err
			}
		}
	}
	return max(start.along()-e.Space.along(), start.Rise-e.Space.Rise), *e.Space.DistanceFeet <= within, nil
}

// Travel is how far one creature moved over the ground, by itself or by force.
type Travel struct {
	ID   uuid.UUID
	Feet int
}

func (e *Encounter) travel(id uuid.UUID, feet int) {
	e.travelled = append(e.travelled, Travel{id, feet})
	e.strays(id)
}

// strays notes that a creature moved: it sees past an Octopus's ink, and may have stood
// beside its spectral pack. A preview's copy of the encounter shares the zone, so this
// changes a copy.
func (e *Encounter) strays(id uuid.UUID) {
	e.leavesInk(id)
	if e.Zone == nil || e.Zone.Spell != srd521.ConjureAnimalsSpell || e.Zone.CasterID != id {
		return
	}
	zone := *e.Zone
	zone.Steps++
	e.Zone = &zone
}

// TakeTravel returns the movement not yet followed, once.
func (e *Encounter) TakeTravel() []Travel {
	out := e.travelled
	e.travelled = nil
	return out
}

// Advance ends a turn, resets its budget, and increments the round on wrap.
func (e *Encounter) Advance() {
	if e.Status != "active" {
		return
	}
	e.fadeGaze()
	e.markDue()
	e.settleStealthAttack()
	e.expireStudied()
	e.expireVex()
	// Vicious Mockery ends at the end of the mocked creature's turn.
	e.Mocked = slices.DeleteFunc(slices.Clone(e.Mocked), func(id uuid.UUID) bool { return id == e.Active().ID })
	e.PrivateMocked = slices.DeleteFunc(slices.Clone(e.PrivateMocked), func(id uuid.UUID) bool { return id == e.Active().ID })
	if a := e.Active(); a.Player && a.Rage.EndsAfterTurn(e.Round) {
		reason := "it was not extended on your turn"
		if e.Round >= a.Rage.LastRound() {
			reason = "it reached 10 minutes"
		}
		e.EndRage(reason)
	}
	if !e.extraTurn() {
		e.nextTurn()
	}
	if e.Active().Player {
		e.Refocus()
	}
	back := e.Active().Player && e.Blinked
	e.Blinked = e.Blinked && !back
	e.EndGrapples()
	e.clearTurnStart()
	e.ResetBudget()
	e.swimsRoundInk()
	e.Budget.Returned = back
	e.standNPC()
	// Dodge, Reckless Attack and a player's Sap last until the start of the
	// actor's next turn.
	e.Active().Dodging, e.Active().Reckless = false, false
	if e.Active().Player {
		e.Sapped = nil
		e.PeerlessSpent = false
	}
	if e.Active().Player && e.Reaction != nil {
		e.Reaction.Available = true
	}
	e.CheckRage()
}

// OpenFleetStep opens the Monk's Fleet Step window after a spend that took the
// Bonus Action (it was free before) and was not Step of the Wind itself.
func (e *Encounter) OpenFleetStep(bonusBefore bool, kind string) {
	e.Budget.FleetStep = bonusBefore && !e.Budget.BonusAction && !IsStepKind(kind)
}

// StepFree says Step of the Wind would take no Bonus Action now: Fleet Step's
// window is open.
func (e *Encounter) StepFree() bool { return e.Budget.FleetStep }

// RageCastReason is why the player can't cast a spell now, or "": a Rage
// allows no spellcasting at all, whatever the route. A spell cast as a
// Reaction on another creature's turn is the player's cast too.
func (e *Encounter) RageCastReason() string {
	if e.PlayerRage() != nil {
		return srd521.RageNoCastingReason
	}
	return ""
}

// StartRage saves the player's new Rage.
func (e *Encounter) StartRage(r *srd521.RageState) {
	e.player().Rage = r
	e.RageEnded = ""
}

// EndRage ends the player's Rage, if any, and records why.
func (e *Encounter) EndRage(reason string) {
	if p := e.player(); p != nil && p.Rage != nil {
		p.Rage = nil
		e.RageEnded = reason
	}
}

// CheckRage ends the Rage of an Incapacitated player, or with Persistent
// Rage of an Unconscious one.
func (e *Encounter) CheckRage() {
	p := e.player()
	switch {
	case p == nil || p.Rage == nil:
	case p.Rage.Persistent && p.Unconscious:
		e.EndRage("you have the Unconscious condition")
	case !p.Rage.Persistent && p.IsIncapacitated():
		e.EndRage("you have the Incapacitated condition")
	}
}

// Pounce moves the active player feet toward the other actor as part of the
// Bonus Action that enters its Rage (Instinctive Pounce).
func (e *Encounter) Pounce(feet int) error {
	return e.FreeMove(EncounterApproach, feet, "Instinctive Pounce")
}

// FreeMove moves the active player feet toward (EncounterApproach) or away
// from (EncounterRetreat) the other actor without spending the turn's
// movement, for a feature that grants such a move: Instinctive Pounce, Tactical
// Shift or Forceful Blow's follow. It moves at most half the player's Speed and
// provokes no Opportunity Attack. Each 5-foot step costs what an ordinary step
// would, along a clear declared path. It moves all the way or not at all.
func (e *Encounter) FreeMove(kind string, feet int, feature string) error {
	if e.IceTracked() {
		return fmt.Errorf("Free movement needs a separate ice occupancy ruling.")
	}
	a := e.Active()
	if !a.Player || feet < 5 || feet%5 != 0 || (kind != EncounterApproach && kind != EncounterRetreat) {
		return fmt.Errorf("unsupported move")
	}
	if reason := a.UnavailableReason(true); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	if kind == EncounterApproach {
		if reason := e.conditionsOf(*a).CanApproach(e.other().ID.String()); reason != "" {
			return fmt.Errorf("%s", reason)
		}
	}
	if reason := e.adrift(a); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	if e.dragging() {
		return fmt.Errorf("Moving while you grapple the creature doesn't change the distance.")
	}
	if e.Space == nil {
		return fmt.Errorf("Clarify spatial facts before moving.")
	}
	half := actorSpeed(*a) / 2
	cost, err := e.moveCost()
	if err != nil {
		return err
	}
	if feet/5*cost > half {
		return fmt.Errorf("%s moves at most half your Speed: %d feet.", feature, half)
	}
	space := *e.Space
	for moved := 0; moved < feet; moved += 5 {
		if err := e.penned(a.ID, e.other().ID, kind, &space); err != nil {
			return err
		}
		if err := space.Move(kind); err != nil {
			return err
		}
	}
	if err := e.mirageBars(e.npc().ID, kind); err != nil {
		return err
	}
	if err := e.step(a.ID, e.npc().ID, e.Space.along(), &space, false); err != nil {
		return err
	}
	e.follow(e.npc().ID, space.along()-e.Space.along())
	e.Space = &space
	if kind == EncounterApproach {
		e.cross(a.ID, e.other().ID)
	}
	e.Budget.Moved += feet
	e.travel(a.ID, feet)
	e.noteGhastStenchMove(a.ID, true)
	e.clearEyebiteFlightRoutes()
	e.EndGrapples()
	return nil
}

// ForcefulPush pushes the other actor feet straight away from the player
// (Forceful Blow), along a clear declared path. It pushes all the way or not
// at all; a grapple the distance breaks ends.
func (e *Encounter) ForcefulPush(feet int) error {
	if e.Space == nil {
		return fmt.Errorf("Clarify spatial facts before pushing.")
	}
	space := *e.Space
	for moved := 0; moved < feet; moved += 5 {
		if err := e.penned(e.other().ID, e.Active().ID, EncounterRetreat, &space); err != nil {
			return err
		}
		if err := space.Move(EncounterRetreat); err != nil {
			return err
		}
	}
	if err := e.step(e.other().ID, e.npc().ID, e.Space.along(), &space, true); err != nil {
		return err
	}
	e.Space = &space
	e.travel(e.other().ID, feet)
	e.noteGhastStenchMove(e.other().ID, true)
	e.EndGrapples()
	return nil
}

// Hamstring takes HamstringFeet of target's Speed until the start of by's next
// turn (Hamstring Blow). A later Hamstring Blow replaces the earlier one; the
// two never add up.
func (e *Encounter) Hamstring(target, by uuid.UUID) {
	if a := e.actor(target); a != nil {
		a.HamstrungBy = by
	}
}

// RageOf is actor's active Rage, or nil: only the player rages.
func (e *Encounter) RageOf(actor uuid.UUID) *srd521.RageState {
	if e == nil || e.Status != "active" {
		return nil
	}
	if p := e.player(); p != nil && p.ID == actor {
		return p.Rage
	}
	return nil
}

// WithReckless is a detached copy whose player attacks recklessly, for a
// preview.
func (e *Encounter) WithReckless() *Encounter {
	copy := *e
	copy.Actors = append([]EncounterActor(nil), e.Actors...)
	copy.player().Reckless = true
	return &copy
}

// PlayerAttackRoll records that the player makes an attack roll or forces a
// saving throw on its own turn or as a Reaction. The first attack roll on its
// own turn may be a Reckless Attack; then it attacks recklessly until its next
// turn starts. Either one extends an active Rage to the end of the player's
// next turn, unless it already lasts that long or reached 10 minutes.
func (e *Encounter) PlayerAttackRoll(attackRoll, reckless bool) error {
	p := e.player()
	own := e.Active().ID == p.ID
	if reckless {
		if !own || !attackRoll || e.Budget.AttackRolled {
			return fmt.Errorf("Decide on Reckless Attack with your first attack roll on your turn.")
		}
		p.Reckless = true
	}
	if own && attackRoll {
		// Steady Aim gives only the next attack roll Advantage.
		e.Budget.AttackRolled, e.Budget.SteadyAim = true, false
	}
	if r := p.Rage; r != nil {
		// On another creature's turn the Rage reaches the end of the
		// player's next turn, which is the round after a player turn that
		// came earlier in this round.
		round := e.Round
		if !own && e.Turn < slices.IndexFunc(e.Actors, func(a EncounterActor) bool { return a.Player }) {
			round--
		}
		if r.ExtendReason(round) == "" {
			r.Round = round
		}
	}
	return nil
}

// PlayerReckless reports whether the player attacks recklessly: on its own
// turn, that it chose a Reckless Attack this turn.
func (e *Encounter) PlayerReckless() bool {
	p := e.player()
	return p != nil && p.Reckless
}

// RecklessAdvantage adds a Reckless Attack's Advantage to the player's attack
// roll with ability: only rolls that use Strength have it. PlayerAttack leaves
// it out, because it doesn't know the ability.
func (e *Encounter) RecklessAdvantage(facts *srd521.IncomingAttack, sources *[]string, ability string) {
	if e.PlayerReckless() && ability == "strength" {
		facts.Advantage = append(facts.Advantage, srd521.RecklessAdvantage)
		*sources = append(*sources, srd521.RecklessSource)
	}
}

// PlayerRage is the player's active Rage, or nil.
func (e *Encounter) PlayerRage() *srd521.RageState {
	if p := e.player(); p != nil {
		return p.Rage
	}
	return nil
}

// standNPC stands a Prone NPC up as its turn starts, for half its Speed. It
// stays Prone while its Speed is 0. The player chooses when to stand.
func (e *Encounter) standNPC() {
	actor := e.Active()
	// Hideous Laughter's target can't end its Prone condition.
	if e.Status != "active" || actor.Player || !actor.IsProne() || actor.Unconscious || actorSpeed(*actor) == 0 || e.turnEffectOn(actor.ID, TurnEffectLaughter) != nil {
		return
	}
	e.Budget.Movement -= e.StandCost()
	actor.EndProne()
	e.stood = append(slices.Clip(e.stood), actor.Name)
}

// NPCStood names the NPCs that turn changes stood up from Prone.
func (e *Encounter) NPCStood() []string { return e.stood }

// ResetBudget gives the active actor a fresh turn budget. A player who
// regains Hit Points at the start of its turn gets its Speed back this way.
func (e *Encounter) ResetBudget() {
	e.sink(e.Active())
	e.resetHorse()
	e.Chilled = nil
	e.Budget = TurnBudget{Action: true, BonusAction: true, Movement: actorSpeed(*e.Active()), HasteAction: e.Active().Player && e.Hasted(e.Active().ID)}
}

// SetHP synchronizes a committed actor change and finishes the fixture when
// the NPC is defeated. A player at 0 HP stays in it, Unconscious; the engine
// completes the encounter when the player dies.
func (e *Encounter) SetHP(id uuid.UUID, hp int) {
	for i := range e.Actors {
		if e.Actors[i].ID == id {
			if a := &e.Actors[i]; a.FoeInvisibility != nil && hp < a.HP {
				a.FoeInvisibilityHits = append(a.FoeInvisibilityHits, a.HP-hp)
			}
			e.Actors[i].HP = hp
		}
	}
	if hp <= 0 && e.Mount != nil && e.Mount.Horse == id {
		e.unseat(id)
	}
	if e.Defeated() && !e.gathered {
		e.Status = "completed"
	}
	e.EndGrapples()
}

// IncomingAttack names the facts that change an NPC attack on the player
// made from the declared distance: both creatures' conditions (see
// srd521.ConditionAttack), such as Advantage against an Unconscious or Prone
// target within 5 feet and a Critical Hit on an Unconscious one, and the
// player's Dodge. An NPC Charmed by the player cannot attack it.
func (e *Encounter) IncomingAttack() (srd521.IncomingAttack, error) {
	var target srd521.IncomingAttack
	if e.Space == nil || e.Space.DistanceFeet == nil {
		return target, fmt.Errorf("Clarify spatial facts before attacking.")
	}
	player, npc := e.player(), e.npc()
	facts, err := srd521.ConditionAttack(e.seenBy(*npc, *player), e.seenBy(*player, *npc), *e.Space.DistanceFeet <= 5, e.Sees)
	if err != nil {
		return target, err
	}
	target.Advantage, target.Disadvantage, target.CriticalOnHit = facts.Advantage, facts.Disadvantage, facts.CriticalOnHit
	target.Advantage = append(target.Advantage, e.AdvantageAgainst(player.ID, npc.ID).Labels...)
	if reason := e.dodgeDisadvantage(*player); reason != "" {
		target.Disadvantage = append(target.Disadvantage, reason)
	}
	target.Disadvantage = append(target.Disadvantage, player.Wards.AttackDisadvantage()...)
	if player.displaced() {
		target.Disadvantage = append(target.Disadvantage, srd521.DisplacementDisadvantage)
	}
	if e.dazzled(npc.ID, *player) {
		target.Disadvantage = append(target.Disadvantage, srd521.ShimmerDisadvantage)
	}
	if player.Reckless {
		target.Advantage = append(target.Advantage, srd521.RecklessTarget)
	}
	if player.Elusive && !player.IsIncapacitated() {
		target.Advantage = nil
	}
	return target, nil
}

// PlayerAttack names the facts that change the player's attack roll against
// the other actor: both creatures' conditions. A player Charmed by the target
// cannot attack it. The sources name each condition used.
func (e *Encounter) PlayerAttack() (srd521.IncomingAttack, []string, error) {
	if e.Space == nil || e.Space.DistanceFeet == nil {
		return srd521.IncomingAttack{}, nil, fmt.Errorf("Clarify spatial facts before attacking.")
	}
	return e.PlayerAttackFrom(*e.Space.DistanceFeet)
}

// PlayerAttackFrom uses the attack origin solely for proximity-dependent
// attack effects. Caster sight and every condition keep their original owner.
func (e *Encounter) PlayerAttackFrom(distance int) (srd521.IncomingAttack, []string, error) {
	facts, err := srd521.ConditionAttack(e.seenBy(*e.player(), *e.npc()), e.seenBy(*e.npc(), *e.player()), distance <= 5, e.Sees)
	if err != nil {
		return srd521.IncomingAttack{}, nil, err
	}
	if slices.Contains(e.Felt, e.npc().ID) && !slices.Contains(facts.Disadvantage, srd521.TargetObscured) {
		facts.Disadvantage = append(facts.Disadvantage, srd521.TremorsenseUnseen)
		facts.SourceIDs = append(facts.SourceIDs, srd521.TremorsenseSourceID)
	}
	exposed := e.AdvantageAgainst(e.npc().ID, e.player().ID)
	facts.Advantage = append(facts.Advantage, exposed.Labels...)
	facts.SourceIDs = append(facts.SourceIDs, exposed.Sources...)
	// A foe that took the Dodge action (Bestow Curse) is attacked with Disadvantage.
	if reason := e.dodgeDisadvantage(*e.npc()); reason != "" {
		facts.Disadvantage = append(facts.Disadvantage, reason)
		facts.SourceIDs = append(facts.SourceIDs, DodgeSource)
	}
	if e.Seared(e.player().ID) {
		facts.Disadvantage = append(facts.Disadvantage, srd521.SearedDisadvantage)
		facts.SourceIDs = append(facts.SourceIDs, srd521.SourceID(srd521.HeatMetalSpell))
	}
	if reason := e.vexAdvantage(e.npc().ID); reason != "" {
		facts.Advantage = append(facts.Advantage, reason)
		facts.SourceIDs = append(facts.SourceIDs, srd521.MasterySource(srd521.MasteryVex))
	}
	if e.player().Grappler && e.npc().HasFrom(srd521.ConditionGrappled, e.player().ID.String()) {
		facts.Advantage = append(facts.Advantage, srd521.GrapplerAdvantage)
		facts.SourceIDs = append(facts.SourceIDs, srd521.GrapplerSource)
	}
	wards, sources := e.player().Wards.Advantage("", "")
	facts.Advantage, facts.SourceIDs = append(facts.Advantage, wards...), append(facts.SourceIDs, sources...)
	if e.StudiedTarget() {
		facts.Advantage = append(facts.Advantage, srd521.StudiedAdvantage)
		facts.SourceIDs = append(facts.SourceIDs, srd521.StudiedSource)
	}
	if e.Active().Player && e.Budget.SteadyAim {
		facts.Advantage = append(facts.Advantage, srd521.SteadyAimAdvantage)
		facts.SourceIDs = append(facts.SourceIDs, srd521.SteadyAimSource)
	}
	return srd521.IncomingAttack{Advantage: facts.Advantage, Disadvantage: facts.Disadvantage, CriticalOnHit: facts.CriticalOnHit}, facts.SourceIDs, nil
}

// NPCCharmed reports whether the NPC is Charmed by the player, so it takes its
// turn without attacking.
func (e *Encounter) NPCCharmed() bool {
	return e.npc().HasFrom(srd521.ConditionCharmed, e.player().ID.String())
}

// combatant is a's view for srd521 d20 rules: its conditions and the
// obscurement of the live zone it stands in. No supported record grants a sense
// that sees Invisible creatures or through a Heavily Obscured area.
func (e *Encounter) combatant(a EncounterActor) srd521.Combatant {
	return srd521.Combatant{ID: a.ID.String(), Conditions: e.conditionsOf(a), Obscurement: e.Obscurement(a.ID)}
}

// effectiveConditions is the actor's conditions as its rules read them: an
// actor under its own Aura of Courage ignores its Frightened instances while it
// is not Incapacitated.
func (a EncounterActor) effectiveConditions() srd521.Conditions {
	conditions := a.Conditions
	if a.SpellInvisible != "" {
		conditions.Instances = append(slices.Clone(conditions.Instances), srd521.SpellInvisibleInstance(a.SpellInvisible))
	}
	if a.FoeInvisibility != nil && a.HP > 0 && !a.Quelled {
		conditions.Instances = append(slices.Clone(conditions.Instances), srd521.SpellInvisibleInstance(srd521.InvisibilitySourceOf(a.FoeInvisibility.Spell)))
	}
	if a.Courage && !conditions.IsIncapacitated() {
		conditions = srd521.SuppressFrightened(conditions)
	}
	if a.Devotion && !conditions.IsIncapacitated() {
		conditions = srd521.SuppressCharmed(conditions)
	}
	return a.Wards.Suppress(conditions)
}

// CanApproach shadows the promoted condition rule so that an actor under its
// Aura of Courage is not held back by a Frightened instance.
func (a EncounterActor) CanApproach(creature string) string {
	return a.effectiveConditions().CanApproach(creature)
}

// Sees is the declared scene ruling on whether observer has line of sight to
// creature, ignoring conditions. Sight is symmetric; a creature outside the
// encounter or an unresolved ruling is unknown. Edda keeps no ruling between two
// creatures other than the player: they see each other unless something parts them.
func (e *Encounter) Sees(observer, creature string) (bool, bool) {
	known := false
	for _, a := range e.Actors {
		known = known || a.ID.String() == creature
	}
	if player := e.player().ID.String(); known && observer != creature && observer != player && creature != player {
		from, err := uuid.Parse(observer)
		to, toErr := uuid.Parse(creature)
		return err == nil && toErr == nil && !e.Parted(from, to), err == nil && toErr == nil
	}
	space := e.spaceBetween(observer, creature)
	if !known || observer == creature || space == nil || space.LineOfSight == nil {
		return false, false
	}
	seen := space.sighted()
	return *seen.LineOfSight && seen.Cover != "total", true
}

// player and npc return the two actors; other returns the one whose turn it
// is not.
func (e *Encounter) player() *EncounterActor { return e.find(true) }

func (e *Encounter) npc() *EncounterActor { return e.find(false) }

func (e *Encounter) find(player bool) *EncounterActor {
	if !player && e.Focus != uuid.Nil {
		if a := e.actor(e.Focus); a != nil {
			return a
		}
	}
	for i := range e.Actors {
		if e.Actors[i].Player == player {
			return &e.Actors[i]
		}
	}
	return &e.Actors[0]
}

func (e *Encounter) other() *EncounterActor {
	if e.Multi() {
		if e.Active().Player {
			return e.npc()
		}
		return e.player()
	}
	for i := range e.Actors {
		if e.Actors[i].ID != e.Active().ID {
			return &e.Actors[i]
		}
	}
	return e.Active()
}

// Push moves the other actor 5 feet straight away from the active one, along a
// clear declared path. A grapple the distance now breaks ends.
func (e *Encounter) Push() error {
	if e.Space == nil {
		return fmt.Errorf("Clarify spatial facts before pushing.")
	}
	space := *e.Space
	if err := e.penned(e.other().ID, e.Active().ID, EncounterRetreat, &space); err != nil {
		return err
	}
	if err := space.Move(EncounterRetreat); err != nil {
		return err
	}
	if err := e.step(e.other().ID, e.npc().ID, e.Space.along(), &space, true); err != nil {
		return err
	}
	e.Space = &space
	e.travel(e.other().ID, 5)
	e.noteGhastStenchMove(e.other().ID, true)
	e.EndGrapples()
	return nil
}

// Grapple records that grappler grapples the other actor, from the grappler's
// trusted record: the hand it uses, its reach and the escape DC. It refuses a
// second grapple in the same hand, an Incapacitated grappler and a target out
// of reach. The Unarmed Strike's Grapple option calls it.
func (e *Encounter) Grapple(grappler uuid.UUID, instance srd521.ConditionInstance) error {
	var g, t *EncounterActor
	for i := range e.Actors {
		if e.Actors[i].ID == grappler {
			g = &e.Actors[i]
		} else {
			t = &e.Actors[i]
		}
	}
	if g != nil && e.Multi() {
		if t = e.player(); g.Player {
			t = e.npc()
		}
	}
	if g == nil || t == nil || instance.Condition != srd521.ConditionGrappled || instance.Creator != grappler.String() {
		return fmt.Errorf("the grappler must be a creature in this encounter")
	}
	if g.IsIncapacitated() {
		return fmt.Errorf("an Incapacitated creature can't grapple")
	}
	if space := e.spaceBetween(g.ID.String(), t.ID.String()); space == nil || space.DistanceFeet == nil || *space.DistanceFeet > instance.ReachFeet {
		return fmt.Errorf("the target is out of the grappler's reach")
	}
	after, err := t.WithInstance(instance)
	if err != nil {
		return err
	}
	t.Conditions = after
	return nil
}

// EndGrapples ends each grapple whose grappler is Incapacitated or defeated,
// or whose target is beyond its reach, and returns the ended instances. A
// grapple tied to a creature outside the encounter, away from it or beyond a wall
// ends too.
func (e *Encounter) EndGrapples() []srd521.ConditionInstance {
	var ended []srd521.ConditionInstance
	for i := range e.Actors {
		held := &e.Actors[i]
		ids := srd521.GrappleEndings(held.Conditions, func(id string) (srd521.Conditions, int, bool) {
			if e.Hand != nil && e.Hand.CastID.String() == id {
				return e.handGrip(held.ID)
			}
			for _, a := range e.Actors {
				if a.ID.String() != id || a.ID == held.ID {
					continue
				}
				c, feet := a.Conditions, 5
				if space := e.spaceBetween(a.ID.String(), held.ID.String()); space != nil {
					if space.DistanceFeet == nil {
						continue
					}
					feet = *space.DistanceFeet
				} else if !e.within5(a.ID, held.ID) {
					// Nothing says how far apart a foe and an ally are but that.
					continue
				}
				if a.HP <= 0 && !a.Player || e.Away(a.ID) || e.Away(held.ID) || e.Parted(a.ID, held.ID) {
					c.Incapacitated = true
				}
				return c, feet, true
			}
			return srd521.Conditions{}, 0, false
		})
		if len(ids) == 0 {
			continue
		}
		var gone []srd521.ConditionInstance
		held.Conditions, gone = held.Without(func(c srd521.ConditionInstance) bool { return slices.Contains(ids, c.ID) })
		ended = append(ended, gone...)
	}
	return ended
}

// Escapable returns the grapple the active actor's Escape action targets: its
// first Grappled instance, or nil.
func (e *Encounter) Escapable() *srd521.ConditionInstance { return e.escapable() }

func (e *Encounter) escapable() *srd521.ConditionInstance {
	for _, i := range e.Active().Instances {
		if i.Condition == srd521.ConditionGrappled || (i.Condition == srd521.ConditionRestrained && srd521.EscapableSpellSource(i.Source)) || srd521.HeldGear(i) != "" {
			return &i
		}
	}
	return nil
}

// Escape ends the active actor's grapple with the given ID after a successful
// escape check. An actor whose Speed is no longer 0 can move with it this turn.
func (e *Encounter) Escape(id string) {
	who := e.Active().ID
	e.loosens(e.Active(), func(i srd521.ConditionInstance) bool { return i.ID == id })
	// Nothing is left of it to end later.
	e.Afflictions = slices.DeleteFunc(e.Afflictions, func(a Affliction) bool { return a.TargetID == who && a.InstanceID == id })
}

// loosens takes away the conditions that kept an actor in its place. On its own turn
// it can then use the Speed it has again.
func (e *Encounter) loosens(a *EncounterActor, held func(srd521.ConditionInstance) bool) {
	stopped := actorSpeed(*a) == 0
	a.Conditions, _ = a.Without(held)
	if stopped && e.Status == "active" && a.ID == e.Active().ID && !e.Budget.SpeedZero {
		e.Budget.Movement = max(e.Budget.Movement, actorSpeed(*a)-e.Budget.Moved)
	}
}

// dragging reports whether the active actor grapples the other actor, so
// moving drags it.
func (e *Encounter) dragging() bool {
	return e.other().HasFrom(srd521.ConditionGrappled, e.Active().ID.String())
}

// dodgeDisadvantage is DodgeDisadvantage while a's Dodge works against the
// active attacker: a is Dodging, can see the attacker (its conditions, such as
// Blinded or an Invisible attacker, allow it), is not Incapacitated
// and its Speed is not 0. Each fact is read at attack time. In this two-actor
// fixture sight is symmetric, so the declared line of sight decides it; an
// unresolved sight ruling gives no benefit.
func (e *Encounter) dodgeDisadvantage(a EncounterActor) string {
	var attacker EncounterActor
	for _, o := range e.Actors {
		if o.ID != a.ID {
			attacker = o
		}
	}
	if e.Multi() {
		if attacker = *e.Active(); attacker.ID == a.ID {
			attacker = *e.npc()
		}
	}
	if !a.Dodging || a.IsIncapacitated() || actorSpeed(a) == 0 || e.Space == nil || e.Space.LineOfSight == nil || !*e.Space.LineOfSight || e.Space.Cover == "total" || !srd521.CanSee(e.seenBy(a, attacker), e.seenBy(attacker, a)) {
		return ""
	}
	return DodgeDisadvantage
}

// Sap records that the player's Sap hit target.
func (e *Encounter) Sap(target uuid.UUID) { e.Sapped = &target }

// TakeSap consumes the Sap on attacker and returns its Disadvantage label, or
// "" when attacker is not Sapped.
func (e *Encounter) TakeSap(attacker uuid.UUID) string {
	if e.Sapped == nil || *e.Sapped != attacker {
		return ""
	}
	e.Sapped = nil
	return srd521.SapDisadvantage
}

// Mock gives target Disadvantage on its next attack roll, once, as a failed
// Vicious Mockery save does. A second mockery doesn't add to the first.
func (e *Encounter) Mock(target uuid.UUID) {
	if !slices.Contains(e.Mocked, target) {
		e.Mocked = append(e.Mocked, target)
	}
	// A later visible source is no longer a private association.
	e.PrivateMocked = slices.DeleteFunc(slices.Clone(e.PrivateMocked), func(id uuid.UUID) bool { return id == target })
}

// MockPrivate marks this current source as a hearing-only private binding.
func (e *Encounter) MockPrivate(target uuid.UUID) {
	e.Mock(target)
	e.PrivateMocked = append(e.PrivateMocked, target)
}

// TakeMock consumes the Vicious Mockery on attacker and returns its
// Disadvantage label, or "" when attacker is not mocked.
func (e *Encounter) TakeMock(attacker uuid.UUID) string {
	i := slices.Index(e.Mocked, attacker)
	if i < 0 {
		return ""
	}
	e.Mocked = slices.Delete(slices.Clone(e.Mocked), i, i+1)
	e.PrivateMocked = slices.DeleteFunc(slices.Clone(e.PrivateMocked), func(id uuid.UUID) bool { return id == attacker })
	return srd521.ViciousMockeryDisadvantage
}

// NPCAttackDisadvantage previews, without consuming anything, why the active
// NPC's next attack roll has Disadvantage.
func (e *Encounter) NPCAttackDisadvantage() []string {
	var reasons []string
	if e.Sapped != nil && *e.Sapped == e.Active().ID {
		reasons = append(reasons, srd521.SapDisadvantage)
	}
	if slices.Contains(e.Mocked, e.Active().ID) && !slices.Contains(e.PrivateMocked, e.Active().ID) {
		reasons = append(reasons, srd521.ViciousMockeryDisadvantage)
	}
	for _, a := range e.Actors {
		if a.Player {
			if reason := e.dodgeDisadvantage(a); reason != "" {
				reasons = append(reasons, reason)
			}
			if a.displaced() {
				reasons = append(reasons, srd521.DisplacementDisadvantage)
			}
			if e.dazzled(e.Active().ID, a) {
				reasons = append(reasons, srd521.ShimmerDisadvantage)
			}
		}
	}
	return reasons
}

// SpendSpell enforces the SRD one-spell-slot-per-turn limit independently of
// action versus Bonus Action costs. It resets with the actor's turn budget.
func (e *Encounter) SpendSpell(actor uuid.UUID, bonus bool) error {
	if reason := srd521.OneSlotPerTurn(e.Budget.SpellSlotSpent); reason != "" {
		return errors.New(reason)
	}
	kind := srd521.SpellCast
	if bonus {
		kind = srd521.ConsumableUse
	}
	if err := e.Spend(actor, kind); err != nil {
		return err
	}
	e.Budget.SpellSlotSpent = true
	return nil
}

// MoveCost is the movement one 5-foot step costs the active actor. A Prone
// actor crawls: each foot costs 1 extra foot. So does swimming without a Swim
// Speed in a fight underwater. Difficult Terrain adds one more foot per foot, even
// when multiple effects overlap.
// A grappler dragging the creature it grapples pays 1 extra foot per foot
// unless that creature is Tiny or two sizes smaller; unknown sizes count as
// paying it here, and Spend refuses the move until they are declared.
func (e *Encounter) MoveCost() int {
	cost, err := e.moveCost()
	if err != nil {
		return cost + 5
	}
	return cost
}

func (e *Encounter) moveCost() (int, error) { return e.moveCostFor("") }

// PassageCost is the movement the step through a creature's space takes.
func (e *Encounter) PassageCost() (int, error) { return e.moveCostFor(EncounterApproach) }

// PrepareJump binds this action's declared distance to the affected
// creature. Jump moves without changing the declared range to a foe.
func (e *Encounter) PrepareJump(feet int) {
	e.jumpFeet, e.longJump = feet, false
}

func (e *Encounter) moveCostFor(kind string) (int, error) {
	if kind == EncounterJump {
		if e.Active().IsProne() {
			return 0, fmt.Errorf("stand up before jumping")
		}
		if e.dragging() || e.RidingHorse(e.Active().ID) {
			return 0, fmt.Errorf("cannot jump while mounted or dragging another creature")
		}
		if e.longJump {
			return e.longJumpCost()
		}
		return srd521.SpellJumpCost(e.jumpFeet, e.Budget.JumpUsed, e.Budget.Movement)
	}
	feet, rough := e.ruledMovementFeet(), 0
	if kind == EncounterApproach {
		passage, err := e.Passage()
		if err != nil {
			return 0, err
		}
		if passage != nil {
			feet, rough = passage.Feet, passage.Rough
		}
	}
	cost := feet + e.ruledStepExtra
	if e.Active().IsProne() {
		cost += feet
	}
	if kind == EncounterApproach && e.Headwind(e.Active().ID) {
		cost += feet
	}
	if e.wades(e.Active().ID) {
		cost += feet
	}
	switch {
	case e.Thickets(e.Active().ID):
		// Thick plants cost 4 feet a foot, in place of Difficult Terrain.
		cost += (srd521.PlantMoveFeet - 1) * feet
	case e.Difficult(e.Active().ID):
		cost += feet
	default:
		cost += min(feet, rough+e.minorElementalsGroundFeet(kind)+e.handGroundFeet(kind))
	}
	if e.dragging() {
		drag := srd521.GrappleDragExtra
		if e.Active().Grappler {
			drag = srd521.GrapplerDragExtra
		}
		extra, err := drag(e.SizeNow(e.Active().ID, e.Active().Size), e.SizeNow(e.other().ID, e.other().Size))
		if err != nil {
			return cost, err
		}
		cost += feet * extra
	}
	return cost, nil
}

func (e *Encounter) ruledMovementFeet() int {
	if e.ruledStepFeet > 0 {
		return e.ruledStepFeet
	}
	return 5
}

// PlayerAttackDisadvantage names the durable facts that give the player's
// attack rolls Disadvantage, on its own turn or as a reaction.
// The conditions' Advantage is in PlayerAttack.
func (e *Encounter) PlayerAttackDisadvantage() []string {
	attack, _, err := e.PlayerAttack()
	if err != nil && e.player().IsProne() {
		return []string{srd521.AttackerProne}
	}
	return attack.Disadvantage
}

// StandCost is the movement the active actor spends to end its Prone condition.
func (e *Encounter) StandCost() int { speed, _, _ := e.walkingBudget(); return speed / 2 }

// CurrentWalkingSpeed is the active actor's effective walking Speed, not its
// remaining Movement or a greater substitute such as Fly Speed.
func (e *Encounter) CurrentWalkingSpeed() (int, error) {
	speed, _, err := e.walkingBudget()
	return speed, err
}

func (e *Encounter) walkingBudget() (int, int, error) {
	if e.Budget.SpeedZero {
		return 0, 0, nil
	}
	halved, err := e.Halved(e.Active().ID)
	if err != nil {
		return 0, 0, err
	}
	actor := *e.Active()
	if actor.WalkBeforeFlight > 0 {
		actor.Speed = actor.WalkBeforeFlight
	}
	speed := actorSpeed(actor)
	left := srd521.SwitchingMovementLeft(e.Budget.Movement-(e.BaseSpeed()-speed), speed, halved)
	if halved {
		speed = srd521.HalvedSpeed(speed)
	}
	return speed, left, nil
}

// actorSpeed keeps historical fixtures at 30 feet while honoring pinned actors.
// An Unconscious, Paralyzed or Grappled actor's Speed is 0.
func actorSpeed(actor EncounterActor) int {
	if actor.Effects().SpeedZero {
		return 0
	}
	speed := 30
	if actor.Speed > 0 {
		speed = actor.Speed
	}
	if actor.Worn.Quick {
		speed = max(speed, actor.Worn.QuickSpeed(cmp.Or(actor.WalkBeforeFlight, actor.Speed)))
	}
	if actor.Swims > 0 {
		speed = actor.Swims
	}
	if actor.HamstrungBy != uuid.Nil {
		speed -= srd521.HamstringFeet
	}
	if actor.MasterySlowedBy != uuid.Nil {
		speed -= srd521.SlowFeet
	}
	if actor.ChilledBy != uuid.Nil {
		speed -= srd521.ChillSpeedFeet
	}
	speed -= srd521.ExhaustionSpeedFeet(actor.Exhaustion)
	speed = max(0, speed-actor.SlowedFeet)
	if actor.SlowSpell && !actor.FreeMovement && !actor.Wards.Shuts(srd521.SlowSpell) {
		speed = srd521.HalvedSpeed(speed)
	}
	if actor.HasteSpell && !actor.Quelled {
		speed *= 2
	}
	if actor.WebbedBy != uuid.Nil && !actor.FreeMovement || actor.Lethargic || actor.Dancing || actor.HasFromSource(srd521.ConditionCharmed, srd521.SourceID(srd521.IrresistibleDanceSpell)) {
		speed = 0
	}
	return speed
}

// FlySpeed is actor's current Fly Speed from the Fly Speed it has unchanged. A
// change to Speed changes every special speed equally (SRD 5.2.1 p. 188).
func FlySpeed(actor EncounterActor, fly int) int {
	actor.Speed = fly
	return actorSpeed(actor)
}
