package srd521

import (
	"fmt"
)

// Item strikes (SRD 5.2.1 PDF pp. 210–250; adapted, see Attribution) are powers of items
// that act on creatures by the rules: a horn that blasts a Cone, pipes that frighten, a
// rope that entangles. Each works like a spell of its shape (area_spells.go,
// arcane_spells.go), and nothing is cast.

// itemStrike is one of them. It has an area, an attack or a hold.
type itemStrike struct {
	CohortSpell
	area   *AreaSpell
	attack *AttackSpell
	// hold is a condition that each target gets unless it saves, and condition which.
	hold      *Affliction
	condition string
	// many says that its user chooses any number of creatures.
	many bool
	// binds says that it holds its target like a piece of gear (see gearHolds).
	binds bool
	// line is what a failed save does, and held what the storyteller reads of it.
	line, held string
	// rule tells the player what it does.
	rule string
	// after is what it does to its user and to the item once it has struck.
	after StrikeEnd
	// needs is the power that its user must have at work, and unmet what to say without it.
	needs, unmet string
}

// StrikeEnd is what a strike does to its user and to the item.
type StrikeEnd struct {
	// Shimmers says that until the end of the user's next turn it sheds light, and that
	// attackers who can see its user have Disadvantage.
	Shimmers bool
	// Explodes is the number that a d100 must not roll above for the item to explode, which
	// harms the user by Harm. 0 is an item that doesn't explode.
	Explodes int
	Harm     DamageDice
}

// SparedKey holds, in a creature's properties, the campaign seconds until which strikes
// that it saved against can't affect it, by the strike's ID.
const SparedKey = "srd521_spared"

// LoudItem reports an item's power that everybody around hears.
func LoudItem(power string) bool {
	return power == hornBlast || power == pipesFrighten
}

// IsItemStrike reports a power of an item that acts on creatures by the rules.
func IsItemStrike(id string) bool { return itemStrikes[id].rule != "" }

// StrikeBinds reports a strike that puts the item itself around its target.
func StrikeBinds(id string) bool { return itemStrikes[id].binds }

// StrikeAfter is what a strike does to its user and to the item.
func StrikeAfter(id string) StrikeEnd { return itemStrikes[id].after }

// StrikeUnmet is why a strike can't be used while the powers that live reports aren't at work,
// or "".
func StrikeUnmet(id string, live func(power string) bool) string {
	if s := itemStrikes[id]; s.needs != "" && !live(s.needs) {
		return s.unmet
	}
	return ""
}

// ShootingStarsPower sends up to MotesPerAction motes of light for one Magic action.
const (
	ShootingStarsPower = starsShoot
	MotesPerAction     = 3
)

// StrikePush is how many feet away a hit with the strike pushes its target, for the charges
// it was given.
func StrikePush(id string, charges int) int {
	if id == ramCharges {
		return 5 * charges
	}
	return 0
}

// The robe's light while it dazzles, as radii in feet: bright, and dim beyond that.
const ShimmerBright, ShimmerDim = 30, 30

const (
	gemBeam        = "gem-beam"
	gemFlare       = "gem-flare"
	pipesFrighten  = "pipes-of-haunting"
	rodRules       = "rod-of-rulership"
	maceTerror     = "mace-of-terror"
	hornBlast      = "horn-of-blasting"
	robeDazzles    = "robe-of-scintillating-colors"
	beansBurst     = "beans-burst"
	starsShoot     = "shooting-stars"
	ramCharges     = "ring-of-the-ram"
	geyserStrikes  = "geyser"
	dustParches    = "dust-parches"
	sphereDevours  = "sphere-strikes"
	dustVanishes   = "dust-of-disappearance"
	dustChokes     = "dust-of-sneezing-and-choking"
	beadBursts     = "bead-of-force"
	ropeEntangles  = "rope-of-entanglement"
	bandsHold      = "iron-bands"
	talismanGood   = "talisman-of-pure-good"
	talismanEvil   = "talisman-of-ultimate-evil"
	repeatsPerTurn = " and saves again at the end of each of its turns"
)

// blinded and frightened are what the storyteller reads of a creature with the condition.
const (
	blindedEffect    = "Whoever it affects is Blinded: it can't see and fails whatever needs sight. Attack rolls against it have Advantage, and its own have Disadvantage."
	deafenedEffect   = "Whoever it affects is Deafened: it can't hear and fails whatever needs hearing."
	invisibleEffect  = "Whoever it affects is Invisible, with what they wear and carry, until they make an attack roll, deal damage or cast a spell."
	frightenedEffect = "Whoever it affects is Frightened: while it sees the user it has Disadvantage on ability checks and attack rolls, and it can't willingly come closer."
)

// itemStrikes are all of them.
const fissureRule = "A flaming fissure opens under one creature on the ground that you can see within 120 feet, which makes a Dexterity saving throw. On a failure it falls in and is destroyed, leaving no remains. On a success it takes 4d6 Psychic damage. The fissure then closes. "

// fissure is what a Talisman of Pure Good or of Ultimate Evil opens under a creature. These
// kinds have Disadvantage on the save.
func fissure(hinders ...string) *AreaSpell {
	return &AreaSpell{Shape: "creature", Ability: "dexterity", Damage: []DamageDice{{"psychic", 4, 6}}, Swallows: true, Hinders: hinders}
}

var itemStrikes = map[string]itemStrike{
	gemBeam: {CohortSpell: CohortSpell{Label: "Beam of Light", RangeFeet: 60}, condition: ConditionBlinded,
		hold: &Affliction{Ability: "constitution", Seconds: 60, Repeat: true}, line: "is Blinded for up to 1 minute" + repeatsPerTurn, held: blindedEffect + repeatsConstitution,
		rule: "The gem fires a beam of light at one creature you can see within 60 feet, which makes a Constitution saving throw or is Blinded for 1 minute. It saves again at the end of each of its turns."},
	gemFlare: {CohortSpell: CohortSpell{Label: "Flare"},
		area: &AreaSpell{Shape: "cone", SizeFeet: 30, FromCaster: true, Ability: "constitution", Condition: ConditionBlinded, ConditionSeconds: 60}, held: blindedEffect + repeatsConstitution,
		rule: "The gem flares in a 30-foot Cone. Each creature in it makes a Constitution saving throw or is Blinded for 1 minute. It saves again at the end of each of its turns."},
	pipesFrighten: {CohortSpell: CohortSpell{Label: "Eerie Tune", RangeFeet: 30}, condition: ConditionFrightened, many: true,
		hold: &Affliction{Ability: "wisdom", Seconds: 60, Repeat: true, Creator: true, Spares: 24 * 3600}, line: "is Frightened of you for up to 1 minute" + repeatsPerTurn, held: frightenedEffect + repeatsWisdom,
		rule: "Each creature of your choice within 30 feet makes a Wisdom saving throw or is Frightened of you for 1 minute. It saves again at the end of each of its turns. Whoever succeeds is immune to the pipes for 24 hours."},
	rodRules: {CohortSpell: CohortSpell{Label: "Command Obedience", RangeFeet: 120}, condition: ConditionCharmed, many: true,
		hold: &Affliction{Ability: "wisdom", Seconds: 8 * 3600, DamageEnds: true, PlainSave: true, Creator: true},
		line: "is Charmed by you for 8 hours and regards you as its trusted leader; your or your allies' harm ends it, and so does a command against its nature",
		held: "Whoever it affects is Charmed by the user and regards them as its trusted leader. It ends when the user or an ally harms the creature, or when the user commands it to do something that is against its nature.",
		rule: "Each creature of your choice that you can see within 120 feet makes a Wisdom saving throw or is Charmed by you for 8 hours, and regards you as its trusted leader. Harm by you or your allies ends it, and so does a command against its nature."},
	WonderBurst: {CohortSpell: CohortSpell{Label: "Burst of Light"},
		area: &AreaSpell{Shape: "emanation", SizeFeet: 30, FromCaster: true, Ability: "constitution", Condition: ConditionBlinded, ConditionSeconds: 60}, held: blindedEffect + repeatsConstitution,
		rule: "Colorful, shimmering light bursts from you. Each creature within 30 feet of you makes a Constitution saving throw or is Blinded for 1 minute. It saves again at the end of each of its turns."},
	WonderGems: {CohortSpell: CohortSpell{Label: "Stream of Gems"},
		area: &AreaSpell{Shape: "line", SizeFeet: 30, FromCaster: true},
		rule: "Gems worth 1 GP each shoot out of the wand in a Line 30 feet long and 5 feet wide toward the point. Each deals 1 Bludgeoning damage, and the damage is divided equally among all creatures in the Line."},
	WonderStone: {CohortSpell: CohortSpell{Label: "Turn to Stone", RangeFeet: wonderFeet}, condition: ConditionRestrained,
		hold: &Affliction{Ability: "constitution", Seconds: 60, Repeat: true}, line: "is Restrained and begins to turn to stone; it saves again at the end of its next turn, and is Petrified if it fails",
		rule: "The creature nearest to the point makes a Constitution saving throw or is Restrained as it begins to turn to stone. It saves again at the end of its next turn. If it fails, it is Petrified until Greater Restoration or similar magic frees it."},
	maceTerror: {CohortSpell: CohortSpell{Label: "Wave of Terror", RangeFeet: 30}, condition: ConditionFrightened, many: true,
		hold: &Affliction{Ability: "wisdom", Seconds: 60, Repeat: true, Creator: true, Flees: true}, line: "is Frightened of you for up to 1 minute, must flee from you on its turns" + repeatsPerTurn,
		held: frightenedEffect + " On its turns it can only flee from the user as far as it can, and it makes no Opportunity Attacks." + repeatsWisdom,
		rule: "Each creature of your choice within 30 feet makes a Wisdom saving throw or is Frightened of you for 1 minute. On its turns it can only Dash away from you. It saves again at the end of each of its turns."},
	hornBlast: {CohortSpell: CohortSpell{Label: "Thunderous Blast"},
		area:  &AreaSpell{Shape: "cone", SizeFeet: 30, FromCaster: true, Ability: "constitution", Damage: []DamageDice{{"thunder", 5, 8}}, HalfOnSave: true, Condition: ConditionDeafened, ConditionSeconds: 60, Steady: true},
		held:  deafenedEffect,
		rule:  "Each creature in a 30-foot Cone makes a Constitution saving throw. On a failure it takes 5d8 Thunder damage and is Deafened for 1 minute, on a success half as much damage only. The blast is heard 600 feet away. Glass and crystal in the Cone that nobody wears or carries take 10d8 Thunder damage. Each use has a 20 percent chance that the horn explodes: it is destroyed, and you take 10d6 Force damage.",
		after: StrikeEnd{Explodes: 20, Harm: DamageDice{"force", 10, 6}}},
	robeDazzles: {CohortSpell: CohortSpell{Label: "Dazzling Hues"},
		area:  &AreaSpell{Shape: "emanation", SizeFeet: 30, FromCaster: true, Ability: "wisdom", Condition: ConditionStunned},
		rule:  "Until the end of your next turn the robe sheds Bright Light in a 30-foot radius and Dim Light for 30 feet more, and creatures that can see you have Disadvantage on attack rolls against you. Each creature in the Bright Light that can see you makes a Wisdom saving throw or is Stunned for as long.",
		after: StrikeEnd{Shimmers: true}},
	beansBurst: {CohortSpell: CohortSpell{Label: "Dump the beans out"},
		area: &AreaSpell{Shape: "emanation", SizeFeet: 10, FromCaster: true, Ability: "dexterity", Damage: []DamageDice{{"force", 5, 4}}, HalfOnSave: true, User: true},
		rule: "The beans that you dump out explode around you in a 10-foot-radius Sphere and are gone. Each creature in it, you too, makes a Dexterity saving throw and takes 5d4 Force damage, or half as much on a success."},
	starsShoot: {CohortSpell: CohortSpell{Label: "Shooting Star", RangeFeet: 60},
		area: &AreaSpell{Shape: "cube", SizeFeet: 15, Ability: "dexterity", Damage: []DamageDice{{"radiant", 5, 4}}, HalfOnSave: true},
		rule: "A mote of light flies to a point you can see within 60 feet. Each creature in a 15-foot Cube from there makes a Dexterity saving throw and takes 5d4 Radiant damage, or half as much on a success. With the same Magic action you can launch up to three motes, for 1 charge each: the two after the first take no action on this turn."},
	ramCharges: {CohortSpell: CohortSpell{Label: "Ram", Level: 1, RangeFeet: 60}, attack: &AttackSpell{Sides: 10, Type: "force", Ranged: true, Dice: 2, Step: 2},
		rule: "Make a ranged spell attack, +7 to hit, against one creature you can see within 60 feet. For each charge that you spend, up to 3, a hit deals 2d10 Force damage and pushes the target 5 feet away from you."},
	geyserStrikes: {CohortSpell: CohortSpell{Label: "Geyser at a creature", RangeFeet: 30},
		area: &AreaSpell{Shape: "creature", Ability: "strength", Damage: []DamageDice{{"bludgeoning", 1, 4}}, Topples: true},
		rule: "The decanter gushes 30 gallons of water at one creature you can see within 30 feet, which makes a Strength saving throw or takes 1d4 Bludgeoning damage and falls Prone."},
	dustParches: {CohortSpell: CohortSpell{Label: "Sprinkle dust on a water Elemental", RangeFeet: 5, Utilize: true},
		area: &AreaSpell{Shape: "creature", Ability: "constitution", Damage: []DamageDice{{"necrotic", 10, 6}}, HalfOnSave: true, Kinds: []string{"elemental"}},
		rule: "One Elemental within 5 feet that is mostly water, such as a Water Elemental, makes a Constitution saving throw and takes 10d6 Necrotic damage, or half as much on a success."},
	ropeEntangles: {CohortSpell: CohortSpell{Label: "Entangle", RangeFeet: 20}, binds: true, area: &AreaSpell{Shape: "creature", Ability: "dexterity"},
		rule: "While you hold one end, the other darts forward to entangle one creature you can see within 20 feet, which makes a Dexterity saving throw or is Restrained. It gets out with an action and a DC 15 Strength (Athletics) or Dexterity (Acrobatics) check. You release it with a Bonus Action, or when you let go of the rope. When it gets out, a Reaction coils the rope up in your hand."},
	bandsHold: {CohortSpell: CohortSpell{Label: "Throw the bands", RangeFeet: 60}, binds: true, attack: &AttackSpell{Ranged: true, Fixed: true},
		rule: "Throw the sphere at one Huge or smaller creature you can see within 60 feet: a ranged attack roll with your Dexterity modifier and Proficiency Bonus. A hit opens it into metal bands, and the creature is Restrained until you release it with a Bonus Action. Someone who can touch the bands can break them with an action and a DC 20 Strength (Athletics) check, which destroys them; whoever fails can't try again for 24 hours."},
	beadBursts: {CohortSpell: CohortSpell{Label: "Throw a bead", RangeFeet: 60}, area: &AreaSpell{Shape: "sphere", SizeFeet: 10, Ability: "dexterity", Damage: []DamageDice{{"force", 5, 4}}},
		rule: "The bead explodes where it lands, up to 60 feet away, and is gone. Each creature in a 10-foot-radius Sphere makes a Dexterity saving throw or takes 5d4 Force damage. For 1 minute a sphere of force then holds whoever failed, and whoever succeeded is pushed out of the area. Only breathable air passes through the sphere: no attack and no other effect does."},
	dustVanishes: {CohortSpell: CohortSpell{Label: "Throw the dust", Utilize: true},
		area: &AreaSpell{Shape: "emanation", SizeFeet: 10, FromCaster: true, User: true, Effect: EffectVanish}, held: invisibleEffect,
		rule: "You and every creature and object within 10 feet of you are Invisible for 2d4 minutes. It ends early on a creature that makes an attack roll, deals damage or casts a spell."},
	dustChokes: {CohortSpell: CohortSpell{Label: "Throw the dust", Utilize: true},
		area: &AreaSpell{Shape: "emanation", SizeFeet: 30, FromCaster: true, User: true, Ability: "constitution", Condition: ConditionIncapacitated, ConditionSeconds: 60, Spares: []string{"construct", "elemental", "ooze", "plant", "undead"}},
		rule: "You and every creature within 30 feet of you make a Constitution saving throw. Whoever fails sneezes and chokes: it is Incapacitated and suffocating, which gives it 1 Exhaustion level at the end of each of its turns, and at 6 levels it dies. It saves again at the end of each of its turns, and a success ends the effect. Constructs, Elementals, Oozes, Plants and Undead succeed automatically."},
	talismanGood: {CohortSpell: CohortSpell{Label: "Pure Rebuke", RangeFeet: 120}, area: fissure("fiend", "undead"),
		rule: fissureRule + "A Fiend or an Undead has Disadvantage on the save."},
	talismanEvil: {CohortSpell: CohortSpell{Label: "Ultimate End", RangeFeet: 120}, area: fissure("celestial"),
		rule: fissureRule + "A Celestial has Disadvantage on the save."},
	WhipStrike: {CohortSpell: CohortSpell{Label: "Lash with the whip", RangeFeet: 120, Casting: CastingBonusAction}, needs: WhipID, unmet: "Throw the token first: its whip has to float here.",
		attack: &AttackSpell{Sides: 6, Type: "force", Dice: 1, Fixed: true, Plus: 5},
		rule:   "Make a melee spell attack, +9 to hit, against a creature within 10 feet of the whip. A hit deals 1d6 + 5 Force damage. The first time that is a creature within 20 feet of where you threw the token. Later the whip first flies up to 20 feet, so it reaches a creature within 30 feet of the one that it lashed at last."},
	SpheresStrike: {CohortSpell: CohortSpell{Label: "Send lightning spheres", RangeFeet: spheresReach, Casting: CastingBonusAction}, needs: LightningSpheresID, unmet: "Create lightning spheres with the ring first.",
		area: &AreaSpell{Shape: "creature", Ability: "dexterity", Damage: sphereDice[:1], HalfOnSave: true},
		rule: "Each of your lightning spheres moves up to 30 feet. One that comes within 5 feet of a creature discharges at it and is gone: the creature makes a Dexterity saving throw and takes the sphere's Lightning damage, or half as much on a success. Choose one creature for all the spheres, or one creature for each sphere that you send. Edda keeps no map: it plays every sphere as near enough to a creature that you can see within 125 feet, and the spheres that you don't send as clear of everybody."},
	sphereDevours: {CohortSpell: CohortSpell{Label: "Move the sphere into a creature", RangeFeet: 60, Casting: CastingBonusAction}, needs: sphereControl, unmet: "Take control of the sphere first.",
		area: &AreaSpell{Shape: "creature", Ability: "dexterity", Damage: []DamageDice{{"force", 8, 10}}, Obliterates: true},
		rule: "The sphere that you control moves up to 5 feet for each point of your Intelligence modifier, at least 5 feet, into a creature's space. The creature makes a Dexterity saving throw or takes 8d10 Force damage. A creature that drops to 0 Hit Points is obliterated and leaves only its possessions."},
}

// The items with strikes.
const (
	GemOfBrightnessID = "gem-of-brightness"
	RobeOfHuesID      = robeDazzles
	MaceOfTerrorID    = maceTerror
	IronBandsID       = bandsHold
	EntanglingRopeID  = ropeEntangles
	VanishingDustID   = dustVanishes
	ChokingDustID     = dustChokes
	// WhipID is what a Feather Token becomes, and WhipStrike its attack.
	WhipID     = "feather-token-whip"
	WhipStrike = "whip-lashes"
	// WhipReachFeet is how far from where the token was thrown the whip lashes, and
	// WhipFliesFeet how far from whom it lashed at last: it flies 20 feet first.
	WhipReachFeet    = 20
	WhipFliesFeet    = 30
	BeadOfForceID    = beadBursts
	starsRing        = "ring-of-shooting-stars"
	fireballNecklace = "necklace-of-fireballs"
	ramBreaks        = "ram-breaks"
)

const maceGives = "you can take a Magic action and spend 1 charge to release a wave of terror: creatures of your choice within 30 feet that fail a Wisdom saving throw are Frightened of you and flee for up to 1 minute"

var strikeItems = map[string]spellItem{
	GemOfBrightnessID: {recharge: recharge{max: 50}, uses: true, open: true, held: wornEffect{bright: 30, dim: 30, lit: true}, ends: "loses its magic and is a jewel worth 50 GP", plain: true,
		also:   "you can take a Magic action to make it shed Bright Light in a 30-foot radius and Dim Light for 30 feet more, until you take a Bonus Action to put it out or use its charges",
		power:  "you can take a Magic action to fire a beam for 1 charge at one creature within 60 feet, or to make it flare in a 30-foot Cone for 5 charges: whoever fails a Constitution saving throw is Blinded for up to 1 minute",
		spells: []itemSpell{{id: gemBeam, cost: 1, dc: 15}, {id: gemFlare, cost: 5, dc: 15}}},
	pipesFrighten: {recharge: detectionCharges, place: placeTouched, open: true,
		power:  "you can take a Magic action and spend 1 charge to play an eerie tune: creatures of your choice within 30 feet that fail a Wisdom saving throw are Frightened of you for up to 1 minute",
		spells: []itemSpell{{id: pipesFrighten, cost: 1, dc: 15}}},
	rodRules: {power: "once until the next dawn you can take a Magic action to command obedience from creatures of your choice within 120 feet: whoever fails a Wisdom saving throw is Charmed by you for 8 hours",
		spells: []itemSpell{{id: rodRules, daily: true, dc: 15}}},
	maceTerror: {recharge: detectionCharges,
		power:  maceGives,
		spells: []itemSpell{{id: maceTerror, cost: 1, dc: 15}}},
	hornBlast: carried("you can take a Magic action to blow it at a 30-foot Cone: 5d8 Thunder damage and 1 minute of deafness, or half the damage on a DC 15 Constitution saving throw; each time it explodes on a d100 of 20 or lower, which deals you 10d6 Force damage", itemSpell{id: hornBlast, dc: 15}),
	robeDazzles: {recharge: detectionCharges, place: placeWorn,
		power:  "you can take a Magic action and spend 1 charge to make it shift in dazzling hues until the end of your next turn: it sheds light, attackers who see you have Disadvantage, and creatures within 30 feet that see you and fail a Wisdom saving throw are Stunned",
		spells: []itemSpell{{id: robeDazzles, cost: 1, dc: 15}}},
	starsRing: {recharge: recharge{max: 6, die: 6}, place: placeWorn,
		power: "you can cast Dancing Lights or Light from it at will and Faerie Fire for 1 charge, or take a Magic action: to launch up to 3 motes of light for 1 charge each, with 5d4 Radiant damage in a 15-foot Cube, or half as much on a Dexterity saving throw; or to create 1 to 4 lightning spheres for 2 charges, which a Bonus Action sends at creatures while you concentrate, for up to 1 minute (4d12 Lightning damage each for one, 5d4 for two, 2d6 for three, 2d4 for four, or half as much on a Dexterity saving throw)",
		spells: []itemSpell{{id: DancingLightsSpell}, {id: LightSpell}, {id: FaerieFireSpell, cost: 1, dc: 15},
			{id: starsShoot, cost: 1, dc: 15}, {id: LightningSpheresID, cost: spheresCost}, {id: SpheresStrike, dc: 15}}},
	ramCharges: {recharge: detectionCharges, place: placeWorn,
		power:  "you can take a Magic action and spend 1 to 3 charges to ram a creature within 60 feet (+7 to hit; 2d10 Force damage and a push of 5 feet for each charge), or an object there (a Strength check with +5 for each charge to break it)",
		spells: []itemSpell{{id: ramCharges, cost: 1, most: 3, attack: 7}, {id: ramBreaks, cost: 1, most: 3}}},
	ropeEntangles: {open: true, power: "you can take a Magic action to entangle a creature within 20 feet, which is Restrained if it fails a Dexterity saving throw; it gets out with a DC 15 Strength (Athletics) or Dexterity (Acrobatics) check, and you release it with a Bonus Action",
		spells: []itemSpell{{id: ropeEntangles, dc: 15}}},
	bandsHold:    carried("once until the next dawn you can take a Magic action to throw it at a Huge or smaller creature within 60 feet, with your Dexterity modifier and Proficiency Bonus to hit: metal bands leave it Restrained until you release it with a Bonus Action, or until a DC 20 Strength (Athletics) check breaks them", itemSpell{id: bandsHold, daily: true, thrown: true}),
	beadBursts:   supply("bead", foundDice{1, 4, 4}, "you can take a Magic action to throw one up to 60 feet, where it explodes in a 10-foot-radius Sphere: whoever fails a Dexterity saving throw takes 5d4 Force damage and is held in a sphere of force for 1 minute", itemSpell{id: beadBursts, cost: 1, dc: 15}),
	dustVanishes: dust("you can take a Utilize action to throw it into the air, which leaves you and every creature and object within 10 feet Invisible for 2d4 minutes, each until it makes an attack roll, deals damage or casts a spell; there is enough for one use", itemSpell{id: dustVanishes}),
	dustChokes:   dust("a Utilize action throws it into the air, and you and every creature within 30 feet that fails a Constitution saving throw sneeze and choke until they succeed on one; it looks like Dust of Disappearance, and there is enough for one use", itemSpell{id: dustChokes, dc: ChokingDC}),
	talismanGood: {recharge: recharge{max: 7}, place: placeWorn, classes: []string{"cleric", "paladin"}, sure: true, ends: "scatters into motes of light and is destroyed", held: wornEffect{spellAttack: 2},
		also:  "you can use it as a Holy Symbol; a Fiend or an Undead that touches it takes 8d6 Radiant damage, and again each time it ends its turn holding or carrying it",
		power: fissurePower + ", with Disadvantage for a Fiend or an Undead", spells: []itemSpell{{id: talismanGood, cost: 1, dc: 20}}},
	talismanEvil: {recharge: recharge{max: 6}, place: placeWorn, sure: true, ends: "dissolves into foul-smelling slime and is destroyed", held: wornEffect{spellAttack: 2},
		also:  "you can use it as a Holy Symbol; any creature but a Fiend or an Undead that touches it takes 8d6 Necrotic damage, and again each time it ends its turn holding or carrying it",
		power: fissurePower + ", with Disadvantage for a Celestial", spells: []itemSpell{{id: talismanEvil, cost: 1, dc: 20}}},
	"feather-token/whip": carried("you can take a Magic action to throw it to a point within 10 feet, where a whip floats for 1 hour, which uses the token up: a Bonus Action lashes with it at a creature within 10 feet of it (+9 to hit, 1d6 + 5 Force damage), and each later one can fly it 20 feet first", itemSpell{id: WhipID}, itemSpell{id: WhipStrike, attack: 9}),
	fireballNecklace: {recharge: recharge{max: 9}, uses: true, unit: "bead", gone: true, found: foundDice{1, 6, 3}, rolls: "number of beads", place: placeTouched, open: true,
		power:  "you can take a Magic action to throw 1 bead up to 60 feet, where it explodes as a level 3 Fireball with save DC 15; each further bead that you throw with it, up to 5 in all, adds 1d6 damage",
		spells: []itemSpell{{id: FireballSpell, cost: 1, most: 5, dc: 15, reach: 60, note: "Each bead beyond the first adds 1d6 damage, as a higher spell level would."}}},
}

const fissurePower = "you can take a Magic action and spend 1 charge to open a flaming fissure under a creature on the ground within 120 feet: whoever fails a Dexterity saving throw is destroyed, and whoever succeeds takes 4d6 Psychic damage"

// HolyTalismans are the magic items that whoever is attuned to them can use as a Holy Symbol.
var HolyTalismans = []string{talismanGood, talismanEvil}

// HarmsHolder says why no character can carry a magic item: its touch would kill them. It is
// "" for every other item.
func HarmsHolder(id string) string {
	if id != talismanEvil {
		return ""
	}
	return "Whoever isn't a Fiend or an Undead takes 8d6 Necrotic damage at the touch of a Talisman of Ultimate Evil, and again at the end of each turn that they hold or carry it. No character can keep it"
}

// strikePowers are the powers of these items that the storyteller plays.
var strikePowers = map[string]toldItem{
	WhipID: {spends: true, CohortSpell: CohortSpell{Label: "Whip", Casting: CastingAction},
		toldSpell: toldSpell{StorySpell: StorySpell{Seconds: storyHour, Here: true, Effect: "The token disappears, and a whip floats at a point within 10 feet of whoever threw it. It vanishes when they are Incapacitated or die."},
			Uses: []toldUse{{ID: "power-dismiss", Label: "Dismiss the whip (Magic action)", Quiet: true, Takes: ActionMagic, Ends: true, Does: "The whip vanishes."}}}},
	LightningSpheresID: {CohortSpell: CohortSpell{Label: "Create lightning spheres", Casting: CastingAction, Concentration: 60},
		toldSpell: toldSpell{StorySpell: StorySpell{Effect: "Spheres of lightning, 3 feet across, appear within 120 feet of the user of the ring, and each sheds Dim Light in a 30-foot radius. A Bonus Action moves each of them up to 30 feet, no farther than 120 feet from the user. The first time that a sphere comes within 5 feet of a creature that isn't behind Total Cover, but for the user, it discharges at it and is gone."}}},
	ramBreaks: {breaks: 5, CohortSpell: CohortSpell{Label: "Ram an object", Level: 1, Casting: CastingAction},
		toldSpell: toldSpell{StorySpell: StorySpell{Asks: "The object that you ram", Check: "Does the user see it within 60 feet, is it nonmagical, and does nobody wear or carry it?",
			Breaks: "The DC of a Strength check to break the object", Effect: "The ring makes a Strength check with a +5 bonus for each charge spent. If it succeeds, the object breaks."}}},
}

// litItem is an item in the hand that its holder lights and puts out.
type litItem struct {
	attune bool
	// on and off are the actions that takes, and lights and out what the holder does then.
	on, off, lights, out string
}

const bonusAction = "bonus"

var litItems = map[string]litItem{
	FlameTongueID: {attune: true, on: bonusAction, off: bonusAction, lights: "say its command word and flames engulf it: 2d6 extra Fire damage on each hit, until you put them out or put the weapon away",
		out: "say its command word and its flames go out"},
	GemOfBrightnessID: {on: ActionMagic, off: bonusAction, lights: "say its command word and it sheds Bright Light in a 30-foot radius and Dim Light for 30 feet more, until you put it out, use its charges or put it away",
		out: "say its command word and its light goes out"},
}

// LightToggle is what lighting an item in the hand takes, or putting out one that is lit,
// and what its holder does. It is false for an item that isn't lit like that.
func LightToggle(id string, lit bool) (action, does string, ok bool) {
	i, ok := litItems[id]
	if lit {
		return i.off, i.out, ok
	}
	return i.on, i.lights, ok
}

// LightToggleReason says why the actor can't light the item or put it out now, or "".
func LightToggleReason(item ItemFacts) string {
	i, ok := litItems[item.ID]
	switch {
	case !item.Owned || !ok || !item.Held && !i.attune:
		return "You must hold the " + itemLabel(item.ID) + "."
	case !item.Held || i.attune && !item.Attuned:
		return "You must hold the weapon and be attuned to it."
	}
	return ""
}

func init() {
	for id, i := range litItems {
		if i.on != bonusAction {
			itemActivations[id] = i.on
		}
	}
	for id, s := range itemStrikes {
		s.CohortSpell.ID, s.CohortSpell.NoVerbal = id, true
		if s.Casting == "" {
			s.CohortSpell.Casting = CastingAction
		}
		itemPowers[id] = s.CohortSpell
		source := SourceID(id)
		switch {
		case s.area != nil:
			area := *s.area
			area.Source = source
			areaSpells[id] = area
			if area.ConditionSeconds > 0 {
				after := AfterEffect{Condition: area.Condition, Source: source, Seconds: area.ConditionSeconds, Words: fmt.Sprintf("it has the %s condition for 1 minute", titleWord(area.Condition))}
				if !area.Steady {
					after.Ability, after.Words = area.Ability, fmt.Sprintf("it has the %s condition for up to 1 minute and saves again about every 6 seconds of game time", titleWord(area.Condition))
				}
				afterEffects[id] = after
			}
		case s.attack != nil:
			attackSpells[id] = *s.attack
		case s.hold != nil:
			hold := *s.hold
			hold.Source = source
			afflictions[id] = hold
		}
		if s.held != "" {
			heldEffects[id] = s.held
		}
	}
}

// ItemStrikes are the rules of each item's strike, by its ID.
func ItemStrikes() map[string]string {
	out := map[string]string{}
	for id, s := range itemStrikes {
		out[id] = s.rule
	}
	return out
}
