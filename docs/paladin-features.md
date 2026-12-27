# Paladin fixture and features (#851, #852, #853, #854, #855, #856, #857, #859, #858, #863, #865, #877, #880, #884 to #904, #866, #868, #870, #871, #872, #873, #874, #875, #879, #881, #882, #883, #910, #911, #963, #964)

Part of #2156. These run on the isolated [class feature
fixtures](class-features.md): an entitled Paladin of any level from 1 to 20,
built like the Fighter in [class resources](class-resources.md). Characters
[made in play](class-creation.md) use the same rules, also with [levels in several
classes](multiclassing.md). Source facts are adapted from SRD 5.2.1 PDF pp. 23,
53–56 and 92–99.

## Entry

`stats.srd521` is a `paladin` build with the usual `features` object
(`profile: "class-features-isolated-v1"`, `isolated_entitlement: true`,
optional `armor_class`; see [armor and
Shields](action-previews.md#armor-and-shields)), no `casting` and no older
Fighter fields. Hit
Die is d10; later levels take the fixed 6 plus Constitution, except one saved
advancement. Saves are Wisdom and Charisma. The one extra field is
`features.lay_on_hands_spent`. A counter above the pool, below 0 or set on another
class makes the build unreadable.

The class table (#884 to #903). Each level keeps the rows of the levels before
it; the resources are the spell slots, the Lay On Hands pool and the uses below.

| Level | Added rows | Added resources |
|---|---|---|
| 1 | Lay On Hands, Spellcasting (slots; casts only with the [cast entitlement](#spellcasting-855)), Weapon Mastery | |
| 2 | Paladin's Smite; the [Fighting Style choice](#fighting-style-and-blessed-warrior-861-862) | 1 Paladin's Smite cast |
| 3 | Channel Divinity, Paladin subclass | 2 Channel Divinity uses |
| 4, 8, 12, 16 | Ability Score Improvement or a feat (recorded, not playable) | |
| 5 | Extra Attack, Faithful Steed | 1 Faithful Steed cast |
| 6 | Aura of Protection | |
| 9 | Abjure Foes | |
| 10 | Aura of Courage | |
| 11 | Radiant Strikes | a third Channel Divinity use |
| 14 | Restoring Touch | |
| 18 | Aura Expansion | |
| 19 | Epic Boon or a feat (recorded, not playable) | |

The subclass is the Oath of Devotion: from level 3 a Paladin with none saved is
offered it as a `choose-subclass` choice, once. Its features are Sacred Weapon
and the oath's spells at 3, Aura of Devotion at 7, Smite of Protection at 15 and
Holy Nimbus at 20. The fixture shows the half caster slots (the table of the
[Ranger](ranger.md), which has the same slots).

A later-class level 1 Paladin (#904) is the [multiclass entry](#multiclass-entry-854).

## Preparing spells (#857)

The `paladin-spell-choice` action changes the entitlement's prepared spells
through the usual preview, confirmation and receipt. `learn-paladin-spell/<spell>`
(listed on the sheet and in `/choose`) prepares one more spell while fewer than
the table's count are held: 2, 3, 4, 5, 6, 6, 7, 7, 9, 9, 10, 10, 11, 11, 12,
12, 14, 14, 15 and 15 by level. `swap-paladin-spell/<old>/<new>` replaces one,
once for each completed Long Rest; the web sheet shows two pickers then. A spell
must be on the Paladin list, castable by the fixture and of a level the Paladin
has Paladin slots for. Always-prepared spells are never learned, replaced or
counted.

## Paladin's Smite (#863)

From level 2 Divine Smite is always prepared, and its `paladins-smite` casting
option casts it at level 1 with no slot, once until a Long Rest
(`features.paladins_smite_spent`). It still needs the hit, the Bonus Action and
the Verbal component. A slot can still be spent on it.

## Oath of Devotion spells (#877)

| Level | Always prepared |
|---|---|
| 3 | Protection from Evil and Good, Shield of Faith |
| 5 | Aid, Zone of Truth |
| 9 | Beacon of Hope, Dispel Magic |
| 13 | Freedom of Movement, Guardian of Faith |
| 17 | Commune, Flame Strike |

They use Charisma and don't count against the prepared spells. Shield of Faith is
cast on the Paladin only: a Bonus Action, +2 Armor Class for up to 10 minutes of
Concentration.

## Faithful Steed (#869)

From level 5 the Paladin always has [Find Steed](summons.md#find-steed-918-921-and-faithful-steed-869)
prepared, outside its prepared spell count, with one cast without a slot until a
Long Rest (`features.faithful_steed_spent`, `faithful-steed-free-cast` on the
sheet).

## Smite of Protection (#880)

From level 15, every Divine Smite, with or without a slot, gives the Paladin and
its allies in its Aura of Protection Half Cover until the start of the Paladin's
next turn: +2 to Armor Class and Dexterity saving throws. An ally is in the aura
while its ruled distance from the Paladin is within 10 feet, or 30 feet from
level 18; an unresolved distance is outside it. The cover never adds to other
cover, and there is none while the Paladin is Incapacitated.

## Channel Divinity (#864)

From Paladin level 3 the fixture has one Channel Divinity pool shared by every
class effect: two uses at levels 3 to 10 and three from 11. The ledger field is
`features.channel_divinity_spent`. A Short Rest regains one expended use, a Long
Rest all of them, and a build that spends a use before level 3 or more than the
pool is unreadable. A Fighter or any other class has none. Divine Sense (#865)
and Abjure Foes (#871) spend a use, and so does the Oath of Devotion's Sacred
Weapon (#878). See [Channel Divinity](channel-divinity.md#sacred-weapon-878).

## Oath of Devotion (#866, #879, #881, #882, #883)

`features.subclass: "oath-of-devotion"` from Paladin level 3. Aura of Devotion
(level 7) makes the Paladin and its allies in the aura immune to Charmed, and
Holy Nimbus (level 20) burns enemies that start a turn in the aura and gives the
Paladin Advantage on saves forced by a Fiend or an Undead (Holy Ward). See [Channel
Divinity](channel-divinity.md#aura-of-devotion-879).

## Spell slots (#858)

The five half caster columns (level 17: 4, 3, 3, 3 and 1) are resources of the
fixture. A Short Rest recovers none; a Long Rest recovers all.

## Hit Points and advancement (#851)

See [character advancement](character-advancement.md#paladin-851): one d10 Hit
Die, fixed 6 or a d10 roll, plus Constitution, at least 1, through the shared
transaction.

## Traits and skills (#852) and starting equipment (#853)

`PreviewClassOrigin` accepts `paladin`: Strength and Charisma primary, Wisdom and
Charisma saves, Simple and Martial weapons, Light, Medium and Heavy armor and
Shields, and exactly two distinct skills from Athletics, Insight, Intimidation,
Medicine, Persuasion and Religion, each with its own source. See [creation
choices](creation-choices.md#first-class-traits-and-orders-432-553-559-634-641-729-784).
The two starting packages are in [creation
choices](creation-choices.md#paladin-starting-equipment-853).

## Spell list (#856)

The 38 printed Paladin entries (PDF pp. 55–56), 13, 11, 6, 4 and 4 by spell
level, are in `internal/rules/srd521/testdata/paladin_spell_list.json` with level,
school, casting time and the Ritual, Concentration and Material flags.
`PaladinSpellList` and `PaladinListSpell` read it. A test checks every entry
against the pinned spell records. Divine Smite is a member; the Cleric's Sacred
Flame and every cantrip are not. Membership grants no casting by itself: a spell runs only when the
[cast entitlement](#spellcasting-855) prepares it. Blessed Warrior and Oath of Devotion spells are separate exceptions,
and the four-class #503 list is unchanged.

## Lay On Hands (#859)

The pool is 5 points per Paladin level and a Long Rest refills all of it. The
action is a Bonus Action touch. Spending `N` points heals up to `N` Hit Points;
removing the Poisoned condition costs 5 more points and those 5 heal nothing.
The server refuses a pool that cannot pay the whole cost, healing past the
target's maximum, a removal on a creature that is not Poisoned and a target beyond 5
feet.

In the web client the intent is `combat-lay-on-hands` with the entry `heal-N`,
`heal-max`, `poison`, or a heal entry joined with `+poison`. `heal-max` heals what
is missing, up to the points left after any removal. It needs 1 Hit Point and, in a
fight, the Paladin's own turn and its Bonus Action; the preview is inert and states
the cost. Its `choices` lead on to the other amounts and to each condition of a
creature within reach that the touch can end, so a client needs no list of its own.
The pool, Hit Points, ended Poisoned instances and the spent Bonus Action save
together, and a replayed confirmation returns the saved receipt.

**On an ally.** The request's `target_id` names the touched creature: the
Paladin (or none) or an ally within 5 feet. In a fight the ally has to be
alive, which an ally at 0 Hit Points there is not. Outside one it may be dying, and
wakes. The preview lists each
with its own availability, and the web asks which one. An ally's Hit Points
are private: on an ally the entry must name its points (`heal-N`, not
`heal-max`), a refusal never says how many it is missing, and the receipt and
narrative give the healing, not its Hit Points. A foe is refused. [Outside a
fight](class-actions.md#outside-a-fight) the hands reach the companions that the
storyteller says are close enough to touch.
Restoring Touch (#874, below) shares this pool.

## Extra Attack (#868)

From Paladin level 5 the Attack action on the Paladin's own turn makes two
attacks. `AttacksPerAction` takes the largest total, so it never stacks with
another class's count; an Opportunity Attack, a Reaction and the Magic action
remain single attacks. The fixture's attack is the Unarmed Strike.

## Aura of Protection (#870)

From Paladin level 6, while not Incapacitated (from any source, including
Paralyzed and Stunned), the Paladin adds its Charisma modifier, at least +1, to
its own saving throws. `ResolveCheck` and the declared saving throw apply it, the
action preview shows it, and an area spell's save does too. Unknown conditions
give nothing, and an ability check never takes it.

`srd521.ChooseAura` decides which aura a creature takes. An aura reaches a
creature that is the Paladin or its ally, within 10 feet, of a Paladin of level 6
or more who is not Incapacitated. An unknown distance reaches no one. A creature
in two auras must choose exactly one by Paladin ID, never both, and a choice that
names an aura that does not reach it is refused. From Paladin level 18 the radius
is 30 feet (#875).

A level 18 Paladin's Emanation is one 30-foot aura that replaces the 10-foot one
(`srd521.AuraRadius`): never a second aura and never 10 + 30. Aura of Courage
and every other feature that reads the aura's membership use the same
`auraReaches`, so the larger radius and an Incapacitated source reach them too.
A source at 31 feet, or a level 17 Paladin's source at 11, reaches no one.

In a fight the aura covers the Paladin's allies too
(`internal/combat/paladin_aura.go`): an ally's saving throw adds the bonus while its
ruled distance from the Paladin is within the radius, and the result says so. It does
not reach an ally at an unknown distance, one with a wall or Total Cover between them,
or one that is off the battlefield.

**Limit.** An encounter holds one player character, so no creature is ever in two
auras. `ChooseAura` and the recipient choice are rules functions with tests; nothing
saves a recipient's choice yet.

## Radiant Strikes (#873)

From Paladin level 11 every melee weapon or Unarmed Strike that hits an attack roll adds 1d8
Radiant damage, twice the dice on a Critical Hit, with no once-per-turn limit. It
is its own damage part: a Resistance to the strike's type does not reduce it, and
the target's Radiant Resistance applies to it alone. A miss, a ranged weapon, a
saving-throw effect and a Paladin below level 11 get nothing. Weapon attacks go
through the shared weapon attack, so Extra Attack gives two such hits a turn.

## Aura of Courage (#872)

From Paladin level 10, the Paladin and its allies in its Aura of Protection are
immune to the Frightened condition while the aura is active
(`srd521.CourageImmune`, which reads `auraReaches`). An enemy, a creature outside
the radius, an Incapacitated Paladin's aura, an unknown distance and a Paladin
below level 10 give no immunity.

A creature that is already Frightened and is in the aura has no effect from it
(`srd521.SuppressFrightened`), and the instance is **not deleted**: its source,
creator and expiry stay, so it applies again, from the same source, when the
creature leaves the aura or the aura goes inactive. In play:

- `ResolveCheck` ignores a Frightened instance on the Paladin's own ability
  checks while its own aura covers it.
- An ally in the aura takes no new Frightened instance, and one that it holds has no
  effect on it while it stays there (`Encounter.AuraWards`).
- The encounter actor carries `courage` from its sheet at the start.
  `Encounter.combatant` and `CanApproach` read its conditions without the
  Frightened instances, so a Frightened instance no longer gives the attack
  Disadvantage or stops the Paladin from approaching.
- `engine.ApplyConditionInstance` refuses a new Frightened instance on a Paladin
  with `courage` that is not Incapacitated.

Outside a fight the Paladin's own immunity comes from its sheet, so a new Frightened
instance is refused there too.

**Limit.** The Paladin's companions have the immunity only in a fight, where Edda
knows their distance.

## Restoring Touch (#874)

From Paladin level 14, a Lay On Hands use may also end one or more instances of
Blinded, Charmed, Deafened, Frightened, Paralyzed and Stunned (not Restrained,
Poisoned, Exhaustion or any other condition), at 5 pool points for each. Those
points heal nothing. The entry names each instance:

```
heal-3+end:<instance id>+end:<instance id>
heal-max+poison+end:<instance id>
end:<instance id>
```

An entry holds an optional `heal-N` or `heal-max`, then `poison` and any number
of `end:<id>`, each once. `heal-max` heals what is missing, up to the pool left
after every removal. The pool, the Hit Points and every ended instance save in one
receipt (`restoring_ended` has one `ConditionEndReceipt` for each), and a failure
saves none. Another instance of the same condition, an Incapacitated flag from
another source and every other condition stay. The server refuses an instance
the target does not have, one named twice, a condition outside the six, an entry
the pool cannot pay and any ending before level 14. `ResolveConditionEnd` ends
exactly one named instance per event for the Restoring Touch source, as it does
for Lesser Restoration, and Blinded and Deafened keep their own trusted endings
(#963, #964; see [source-bound
conditions](source-bound-conditions.md#ending-conditions-through-a-trusted-effect)).

The web and the terminal offer each instance by its condition and its creature
("Also end Frightened (5 points): Bram") among the preview's `choices`.

## Multiclass entry (#854)

The isolated [multiclass fixture](character-advancement.md#multiclass-entry-431-509-555-636-822-1219) admits the Paladin as its
first class or as the class it enters. Entering needs Strength and Charisma 13
together, plus every current class's own prerequisite; either at 12 fails
independently. The entry gives a d10 Hit Die (the fixed 6 plus Constitution, or a
roll), Martial weapons, Light and Medium armor and Shields, and the Paladin's
level 1 features only: no Heavy armor, no Simple weapons, no saving throws,
skills or equipment, and no feature from the character level. Its slots add half
its Paladin level, rounded up, to the multiclass caster level; with no other
caster the single-class Paladin table applies. It prepares spells from its own
Paladin level (`PaladinPreparedCount`), never from the combined slots, and Extra
Attack counts once with any other class's.

## Spellcasting (#855)

A Paladin of the class feature fixture casts through the same [spell
cohort](spell-cohort.md) preview and confirmation path as the cohort Cleric, the
Sorcerer and the Wizard. The entitlement is `stats.srd521.casting.spell_cohort`
with profile `paladin-cast-isolated-v1`, `isolated_entitlement` and the prepared
`spells`, beside `verbal`, `somatic` and `focus` (the Holy Symbol). No public API
writes it, and it holds no slots.

| Rule | Paladin |
|---|---|
| Ability | Charisma. Spell attack bonus is Proficiency Bonus plus Charisma; save DC is 8 plus both. Charisma 16 at level 2 gives attack +5 and DC 13, never Wisdom. |
| Slots | The half caster table in the class feature ledger (level 1: 2, level 5: 4 and 2, level 17: 4, 3, 3, 3 and 1). |
| Prepared | At most `PaladinPreparedCount(level)` distinct spells (2 at level 1, 6 at level 5, 15 at level 20), each on the printed Paladin list ([#856](#spell-list-856)), a cohort spell and of a level the Paladin has slots for. |
| Focus | A Holy Symbol replaces only a Material component that has no price and isn't consumed. Costly or consumed components (Gentle Repose, Warding Bond, Revivify, Greater Restoration) need the owned item. |
| Components | Verbal, Somatic with a free hand, and armor training, through the shared adapters. One slotted spell on a turn. |
| Rituals | A prepared spell with the Ritual tag casts as a Ritual: no slot, 10 minutes longer, no upcast, and no Ritual Adept feature. |
| No free casts | Spell Mastery and Signature Spells are the Wizard's; the Paladin has none. |

The cohort spells on the Paladin list that it can prepare today are Cure Wounds,
Detect Evil and Good, Detect Magic, Detect Poison and Disease, Aid, Gentle
Repose, Lesser Restoration, Locate Object, Magic Weapon, Warding Bond, Revivify,
Aura of Life, Death Ward, Greater Restoration, Divine Smite and Divine Favor. The
later items ([spell cohort](spell-cohort.md#paladin-tracker-spells-later-items))
add Beacon of Hope, Geas, Remove Curse and Daylight.
Casting Detect Magic with a class slot, or as a prepared Ritual, is the Paladin
extension of the Detect Magic study (#906): it behaves as the Cleric's does, and
no Magic Initiate free use is read or recharged.

## Fighting Style and Blessed Warrior (#861, #862)

At Paladin level 2 the class feature fixture takes one Fighting Style choice
through the shared preview and confirmation path (`paladin-style-choice`, the
action menu on the web and `/choose` in the terminal):

| Entry | Effect |
|---|---|
| `paladin-style/<feat>` | Saves Archery, Defense, Great Weapon Fighting or Two-Weapon Fighting. |
| `paladin-style/blessed-warrior` | Saves Blessed Warrior. |
| `paladin-style/blessed-cantrips/<a>/<b>` | Learns exactly two different Cleric cantrips. Guidance and Sacred Flame are the offered recommendation. |
| `paladin-style/swap-cantrip/<old>/<new>` | Replaces one of them, once for each Paladin level. |

The cantrips are Guidance, Light, Mending, Resistance, Sacred Flame, Spare the
Dying and Thaumaturgy. They count as Paladin spells, use Charisma, don't use the
prepared spell count and cast through the [cast
entitlement](#spellcasting-855). Light casts on a touched object as the Cleric's
[Light](spell-actions.md) does, with the Paladin's Holy Symbol.

## Divine Smite and Divine Favor (#911, #910)

Both are Paladin-only: a Cleric's cohort entitlement does not give them.

**Divine Smite** is a Bonus Action cast with Verbal only, immediately after a
hit with a melee weapon or an Unarmed Strike. It deals 2d8 Radiant, 1d8 more to a
Fiend or Undead, and 1d8 more for each slot level above 1 (a level 2 slot is 3d8,
4d8 against a Fiend). Edda has no map or turn log of its own to prove a hit, so
the server keeps a **smite window**: the Unarmed Strike's hit on the Paladin's
own turn opens one on the creature it hit (`Encounter.OpenSmite`). The window
closes when the Paladin spends anything but a Bonus Action spell, makes another
attack, ends the turn, or casts the smite. A miss, a reaction attack, a late
cast, a spent Bonus Action, another turn and an unknown creature type all leave
the cast unavailable. The target's creature type comes from its pinned stat
block; an NPC without one fails closed. The damage is its own Radiant part, so
the target's Resistance applies to it alone, and a Critical Hit does not double
it.

**Divine Favor** is a Bonus Action cast with no Concentration. It saves
`stats.srd521_divine_favor` (one minute) and adds 1d4 Radiant to each weapon
attack that hits (`ApplyDivineFavor`), with no once-per-turn limit. An Unarmed
Strike and a spell attack get nothing. A new cast replaces the earlier one.

**Limits.** The fixture attacks only with the Unarmed Strike, so Divine Favor has
no hit in play yet: `DivineFavorApplies` and `ApplyDivineFavor` are rules
functions with tests, and the attack path that generalises weapon attacks must
call them and `Encounter.OpenSmite(target, srd521.StrikeMeleeWeapon)` after a
hit. Searing Smite and Shining Smite reuse the window (below).

## Searing Smite, Shining Smite, Heroism and Command (#916, #917, #928, #912, #907)

These cast through the same cohort path and use [turn effects](turn-effects.md).

- **Searing Smite** (level 1, Bonus Action, Verbal, no Concentration) follows
  an open smite window: the slot's d6 Fire on the hit (2d6 at level 2), then
  the same dice at the start of each of the target's turns, followed by a
  Constitution save that ends it on a success. It needs the target's ruled
  Constitution save. Paladin only.
- **Shining Smite** (level 2, Bonus Action, Verbal, Concentration up to 1
  minute) follows the same window: 2d6 Radiant, 1d6 more for each slot level
  above 2. Until it ends, attack rolls against the target (the player's
  weapon, Unarmed Strike and spell attacks, and allies' attacks) have
  Advantage and its Invisible instances are ignored, not deleted. Paladin only.
- **Heroism** (level 1, Action, Concentration up to 1 minute) touches the
  Paladin in an encounter: immune to Frightened, and Temporary Hit Points equal
  to the Charisma modifier at the start of each of its turns, with no minimum.
  Pools keep the higher, so they never stack.
- **Command** (level 1, Action, Verbal) makes each chosen foe it can see within
  60 feet, one per slot level, save Wisdom or follow Approach, Drop, Flee,
  Grovel or Halt on its next turn.

## Not covered

The Bless extension (#905; [Bless](bless-recipients.md) itself is played),
Banishment, Magic Circle and the other feature and level applications of #846
stay in their own items. The [Paladin wave 3 spells](spell-cohort.md#paladin-tracker-spells-wave-3)
and the [later items](spell-cohort.md#paladin-tracker-spells-later-items)
are in the spell cohort document. Both clients list Lay On
Hands, Channel Divinity and Holy Nimbus as [class actions](class-actions.md). The
web casts through the cohort spell panel, the terminal through `/spell`.
