# Paladin fixture and features (#851, #852, #853, #856, #859, #868, #870, #873, #963, #964)

Part of #2156. These run on the isolated [class feature
fixtures](class-features.md): an entitled Paladin of any level from 1 to 20,
built like the Fighter in [class resources](class-resources.md). No player can
reach one, and nothing here adds class creation, multiclass entry, spellcasting
or production eligibility. Source facts are adapted from SRD 5.2.1 PDF pp. 23,
53–56 and 92–99.

## Entry

`stats.srd521` is a `paladin` build with the usual `features` object
(`profile: "class-features-isolated-v1"`, `isolated_entitlement: true`,
`armor_class`), `armor: "none"`, no `casting` and no older Fighter fields. Hit
Die is d10; later levels take the fixed 6 plus Constitution, except one saved
advancement. Saves are Wisdom and Charisma. The one extra field is
`features.lay_on_hands_spent`. A counter above the pool, below 0 or set on another
class makes the build unreadable.

| Level | Capability rows |
|---|---|
| 1 | Lay On Hands |
| 5 | Extra Attack |
| 6 | Aura of Protection |
| 11 | Radiant Strikes |

Spellcasting, Weapon Mastery, Fighting Style, Channel Divinity, the subclass and
every other Paladin feature are not on the fixture.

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
Flame and every cantrip are not. Membership grants no casting: no spell runs from
the list. Blessed Warrior and Oath of Devotion spells are separate exceptions,
and the four-class #503 list is unchanged.

## Lay On Hands (#859)

The pool is 5 points per Paladin level and a Long Rest refills all of it. The
action is a Bonus Action touch. Spending `N` points heals up to `N` Hit Points;
removing the Poisoned condition costs 5 more points and those 5 heal nothing.
The server refuses a pool that cannot pay the whole cost, healing past the
target's maximum, a removal on a creature that is not Poisoned, a target below 1
Hit Point and a target beyond 5 feet.

In the web client the intent is `combat-lay-on-hands` with the entry `heal-N`,
`heal-max`, `poison`, or a heal entry joined with `+poison`. `heal-max` heals what
is missing, up to the points left after any removal. It needs the Paladin's own
turn, its Bonus Action and 1 Hit Point; the preview is inert and states the cost.
The pool, Hit Points, ended Poisoned instances and the spent Bonus Action save
together, and a replayed confirmation returns the saved receipt.

**Limit.** The two-actor encounter has no allied participant, so the only creature
the action touches is the Paladin itself. `srd521.ResolveLayOnHands` already takes
any target within touch, with its own Hit Points and conditions, but nothing
offers another creature, and the action is not available outside an encounter.
Restoring Touch shares this pool but is not implemented (#874).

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
names an aura that does not reach it is refused. The 30-foot radius at level 18
(#875) is not modelled.

**Limit.** The encounter has no ally, so only the Paladin's own saves use the aura
in play. `ChooseAura` and the recipient choice are rules functions with tests;
nothing saves a recipient's choice yet.

## Radiant Strikes (#873)

From Paladin level 11 every melee weapon or Unarmed Strike that hits an attack roll adds 1d8
Radiant damage, twice the dice on a Critical Hit, with no once-per-turn limit. It
is its own damage part: a Resistance to the strike's type does not reduce it, and
the target's Radiant Resistance applies to it alone. A miss, a ranged weapon, a
saving-throw effect and a Paladin below level 11 get nothing. Weapon attacks go
through the shared weapon attack, so Extra Attack gives two such hits a turn.

## Ending Blinded and Deafened (#963, #964)

Restoring Touch is a trusted source for Blinded and Deafened; see [source-bound
conditions](source-bound-conditions.md#ending-conditions-through-a-trusted-effect).

## Not covered

Paladin spells and the 54 feature and level applications of #846 stay in their own
items. The web offers Lay On Hands; the terminal lists the capabilities and says
it has no encounter command.
