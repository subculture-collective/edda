# Weapon attacks, weapon mastery, Dash and Dodge

SRD 5.2.1 pp. 14-15 (Attack Rolls), 38 (Blessed Strikes), 89-91 (Weapons,
Properties, Mastery Properties) and 180-181 (Dash, Dodge); adapted, see
[srd-5.2.1-conformance.md](srd-5.2.1-conformance.md).

## The shared weapon attack (#2150)

`martial-attack` takes the ID of an equipped weapon whose `srd521_id` names a
row of the pinned Weapons table (batches #247-#249, 36 weapons). The entry may
add choices after a `+`: `+no-mastery`, `+divine-radiant` or
`+divine-necrotic`, Cunning Strike's `+cunning-<effect>` (up to two with
Improved Cunning Strike, see [the Rogue](rogue.md#features)), and
`+shillelagh-force` on a Club or Quarterstaff under a live Shillelagh (see
[Ranger spells](spell-cohort.md#ranger-spells)). A live Shillelagh also
changes the weapon's die and the ability the attack rolls.

- **Who attacks.** A character of any class, once its starting equipment is
  confirmed. Its first class's training decides whether the Proficiency Bonus is
  added; an untrained weapon attacks without it. The weapon must be in hand, or
  the attack draws it: see [holding weapons](hands.md).
- **Ability.** Strength for a melee weapon, Dexterity for a Ranged weapon, and
  the higher of the two with Finesse (a tie uses Dexterity). `+finesse-strength`
  and `+finesse-dexterity` choose for any Finesse weapon.
- **Damage.** The weapon's dice and type plus the same ability modifier; a
  Critical Hit doubles the dice. A Versatile weapon is used in one hand unless
  the entry adds `+two-hands`. The Blowgun's printed damage is a flat 1, which a
  Critical Hit does not double.
- **Reach and range.** A melee weapon reaches 5 feet, or 10 with Reach. A
  Ranged weapon reaches its long range; beyond its normal range, or within 5
  feet of a foe that is not Incapacitated, the roll has Disadvantage.
- **Heavy.** Disadvantage with Strength (melee) or Dexterity (Ranged) under 13.
- **Two-Handed.** Refused while a Shield or another weapon is equipped.
- **Riders.** Extra Attack counts each attack. Rage Damage applies to a
  Strength attack while raging, Sneak Attack to a Finesse or Ranged hit,
  Radiant Strikes to a melee weapon hit, Hunter's Mark to a hit on the marked
  creature, and Divine Strike when chosen. A [Barbarian](barbarian-rage-and-rest.md#reckless-attack-441)
  adds Reckless Attack, Brutal Strike and Frenzy, and a [Monk](monk-and-unarmed-strike.md#martial-arts-786)
  Martial Arts and Stunning Strike.

The Longsword and the Rogue's Dagger go through the same attack.

## Versatile, Thrown, ammunition and Loading (#2357)

Part of #2357 (I01, I02, I04 and the spending half of I03).

- **Two hands (`+two-hands`).** A Versatile weapon (Battleaxe, Longsword,
  Quarterstaff, Spear, Trident, War Pick, Warhammer) rolls its two-handed die,
  the d10 or d8 the table prints. It needs both hands, with the same checks as
  a Two-Handed weapon: no Shield and no second weapon. Great Weapon Fighting
  counts it. The receipt names the weapon "(two hands)".
- **Throw (`+throw`).** A Thrown weapon (Dagger, Dart, Handaxe, Javelin, Light
  Hammer, Spear, Trident) makes a ranged attack at its Thrown range, with the
  ability its melee attack uses. Beyond its normal range, or with a hostile
  creature within 5 feet, the roll has Disadvantage. It is not both thrown and
  held in two hands. In an encounter the thrown weapon leaves the hand: a
  stack of Javelins keeps the rest, and a character with only thrown weapons
  has nothing to attack with. `properties.srd521_thrown` counts them, and the
  end of the encounter picks them all up. Outside an encounter it is picked up
  at once.
- **Ammunition.** A weapon with the Ammunition property spends one piece from
  the character's stack on each attack, hit or miss: `arrows` for the bows,
  `bolts` for the crossbows, `needles` for the Blowgun, `bullets-sling` for the
  Sling and `bullets-firearm` for the Musket and Pistol. With no stack, the
  attack is refused. In an encounter, `properties.srd521_expended` counts the
  pieces spent with actual encounter and location markers; a confirmed minute
  of searching after the encounter recovers half, rounded down by ammunition
  type across stacks. Outside an encounter nothing is found. Known quivers
  and bolt cases enforce their twenty-piece limits; see below.
- **Loading.** A Loading weapon fires one shot per Attack action, whatever
  Extra Attack gives; `Budget.LoadingFired` remembers it until the next Attack
  action starts. The Light extra attack of the Hand Crossbow is a new Bonus
  Action and is not blocked. A Reaction shot is not played: the Opportunity
  Attack uses only the Longsword.

The Whip and the Heavy Crossbow (batch #250) are in the table. The Lance (batch
#248, p. 91) needs two hands on foot. A rider on a confirmed Riding Horse
may attack with one hand and keep a Shield. This applies both to controlled
and independent horses. Dismounting ends the exception even though the horse
keeps its turn budget. The one-handed attack keeps Heavy, Reach and Topple
and cannot benefit from Great Weapon Fighting. No client flag grants a mount.

## Weapon mastery

A property applies only when the attacker's sheet has Weapon Mastery, the
build recorded the weapon in `stats.srd521_creation.weapon_mastery` by its
table name, and the entry does not say `+no-mastery`. Creation records
Longsword, Greatsword and Javelin, so Sap, Graze and Slow come from a real
build; Push, Topple and Vex need an isolated record naming such a weapon.

- **Sap (#493).** A hit in an encounter gives the target Disadvantage on its
  next attack roll before the start of the player's next turn. The NPC's first
  attack roll consumes it.
- **Graze (#490).** A miss deals damage equal to the attack's ability modifier,
  if positive, of the weapon's type. No Rage Damage or Magic Weapon bonus adds
  to it.
- **Push (#492).** A hit pushes a Large or smaller target up to 10 feet
  straight away, stopping where the declared path is blocked. An unknown size
  applies nothing.
- **Slow (#494).** A hit that deals damage takes 10 feet of the target's Speed
  until the start of the player's next turn. A second Slow does not add to it.
- **Topple (#495).** A hit forces a Constitution saving throw against
  DC 8 + the attack's ability modifier + Proficiency Bonus; on a failure the
  target has the Prone condition. A target without a stat block, one already
  Prone, or one immune to Prone is not affected.
- **Vex (#496).** A hit that deals damage gives the player's next attack roll
  against that creature Advantage before the end of the player's next turn. The
  roll consumes it.

Outside an encounter only Graze applies; the others record why they did not.
Cleave (#489) is described in [multi-creature encounters](multi-creature-encounters.md).

## Light and Nick (#491)

After an attack with a Light weapon as part of the Attack action on its own
turn, the player can make one extra attack that turn with a different Light
weapon: the entry `+light` spends the Bonus Action. With the Nick mastery of
the weapon making the extra attack, `+nick` makes it as part of the Attack
action and spends nothing more. Either way it is once per turn, and its
damage adds no positive ability modifier. The encounter records the Light
weapon's item ID in `Budget.LightWeapon` and the extra attack in
`Budget.LightUsed`; the next turn clears both. A weapon without the Light
property, the same weapon, a second extra attack, a spent Bonus Action and
Nick without that mastery choice are refused. Nick itself has no effect on a
hit. The web offers `+light` on the SRD Light weapons and `+nick` on the Nick
ones. A Scimitar of Speed has a Bonus Action attack of its own, `+speed`
([named magic weapons](item-activation.md#named-magic-weapons)).

## Divine Strike (#570)

The isolated Cleric of level 7 or more whose fixture records
`features.blessed_strikes: "divine-strike"` may add `+divine-radiant` or
`+divine-necrotic`. Once on each of its turns in an encounter, a weapon hit
deals an extra 1d8 (2d8 from level 14) of that type, doubled on a Critical Hit.
It is a separate damage part with its own Resistance. A miss, another
creature's turn or a second hit in the turn adds nothing.

## Dash

Dash spends the action (or Action Surge's extra action) and adds the actor's
current Speed to this turn's movement: 15 feet for a Speed of 15, never a fixed
30. The next turn's budget starts from Speed again, so nothing carries over.

## Dodge

Dodge spends the action and sets `dodging` on the player's encounter actor
until the start of the player's next turn. An NPC attack roll against the
player has Disadvantage while the player is Dodging, can see the attacker
(declared line of sight and no total cover in this two-actor fixture), is not
Incapacitated and has a Speed above 0. Each fact is read when the attack is
rolled, not when Dodge was taken. The end-turn preview names the Disadvantage
the NPC's next attack will have from Sap or Dodge.

Dodge also gives Advantage on Dexterity saving throws. No Dexterity saving
throw happens inside an encounter yet, so that half has nothing to apply to.

## Not covered

- Generic pouch capacity is not inferred: the source gives volume, not a piece count for bullets or needles. Quiver and bolt-case whole-stack storage, exact 20-piece limits, and purchased bundles converted to pieces are supported for the qualified inventory scope.
- Poison and magic ammunition, and catching a thrown weapon.
- The Opportunity Attack still uses only the Longsword.
- A Reaction's weapon attack takes no class options: no Stunning Strike on an
  Opportunity Attack.
- Disengage: the player's own movement never provokes an Opportunity Attack in
  this fixture, so Disengage would change nothing.
- The TUI has no ordinary-encounter actions; weapon attacks, Dash and Dodge are
  web-only, like the rest of this fixture.

### Explicit ammunition storage and battlefield search (SRD 5.2.1 pp. 94, 96, 99)

An owned quiver holds an aggregate twenty arrows, and an owned crossbow bolt
case holds an aggregate twenty bolts. Each stored stack retains its own item
identity; store/remove actions cannot move other actors' gear or guess the
capacity of a pouch. Empty a store before sale or cargo loading. Web inventory
offers a preview; terminal uses `/ammo-store AMMO-ID STORE-ID` or
`/ammo-store AMMO-ID remove`, followed by `/confirm-ammo`.

A ranged weapon preview binds the real eligible ammunition stacks, so
changing their ownership, quantities, or store placement requires a new
preview. A one-handed weapon also needs its actual other hand free to
load ([hands](hands.md)). Each attack spends one matching piece even on a miss. A qualified
Horde Breaker second shot can draw from another eligible stack if the first
shot emptied its stack. Web and `/weapon-attack WEAPON-ID TARGET-ID` use
the same prepared action and confirmation.

Each newly spent piece is recorded against the actor, actual encounter and
battlefield location. After the fight, the participant may choose
`/recover-ammo` or the web battlefield recovery preview. Confirmation spends
60 campaign seconds once, and recovers half of the spent pieces per ammunition
type (floor rounded across stacks). Receipt replay does not spend another
minute or return more pieces. A replacement encounter abandons the old
opportunity. Legacy rows that already held an unbound expenditure counter
continue the old encounter-end behavior; new bound rows never use it.
