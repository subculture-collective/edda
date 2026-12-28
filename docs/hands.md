# Holding weapons, foci and Shields

A character has two hands. Edda keeps track of what each one holds, because
attacks, spells and Shields depend on it (SRD 5.2.1 PDF pp. 12, 89–91, 105–106
and 176; see [attribution](srd-5.2.1-conformance.md)).

## What a hand can hold

- A weapon, ordinary or [magic](item-activation.md#magic-items-you-wear-and-hold).
  A Two-Handed weapon, or a Versatile one used with two hands, needs the other
  hand empty when it attacks.
- A Wand of Magic Detection, Magic Missiles, Binding, Fear, Fireballs, Lightning
  Bolts, Paralysis, the War Mage or Web, or a Rod of Resurrection.
- A Staff of Charming, Fire, Frost, Healing, Swarming Insects or the Woodlands,
  which is also a Quarterstaff.
- A Shield, which is put on and taken off as armor is.
- A Spellcasting Focus: an Arcane Focus or a Druidic Focus. A focus made as a
  staff is also a Quarterstaff.
- The Wizard's own spellbook, which is that Wizard's focus.
- A grappled creature, for each grapple.

A Holy Symbol can be worn or shown on a Shield, so it takes no hand. Bards, Rangers and
Sorcerers only have to carry their focus. A Component Pouch, which is carried too, stands
in for any of them; see
[Spellcasting Focus and Component Pouch](adventuring-gear.md#spellcasting-focus-and-component-pouch).

An item inside a Backpack or loaded as cargo has to come out first. A character
in Wild Shape has no hands for any of this.

## Holding an item and putting it away

- **Web:** in the action menu, choose **Hold …** or **Put away …** for the item,
  then preview and confirm.
- **Terminal:** `/hold ITEM-ID` or `/stow ITEM-ID`, then `/confirm-equipment`. The
  inventory lists the IDs. Armor, Shields, rings, cloaks and other worn items use
  `/don` and `/doff`.

Outside an encounter this costs nothing. On the character's turn in one, the
preview names the first of these that applies:

1. After an attack made with the Attack action, one weapon can be drawn or put
   away as part of that attack.
2. The turn's one free object interaction.
3. The Utilize action.

An attack can also draw the weapon it uses, if a hand is free. That works only
on the character's own turn in an encounter. The Light property's extra attack
draws a weapon only when it throws it.

## Opportunity Attacks

An Opportunity Attack uses a melee weapon already in hand. With more than one,
the player picks which: the web shows a list, and the terminal takes
`/fight react WEAPON-ID`. `/fight react` alone uses the first. An Unarmed Strike
can't be used for one yet.

## Casting spells

A spell with a Somatic component needs a free hand. The hand that holds the
caster's Spellcasting Focus also counts when the spell has a Material component
the focus can replace. A Warlock with Pact of the Blade can use the pact weapon
as its focus, and a Cleric or Paladin can use a Shield that shows its Holy
Symbol. Subtle Spell and casting from a magic item need no hand.

When no hand will do, the preview says what is in the way, and the character can
put something away first.

## Tests

`TestIntegrationHoldAndPutAwayWeapons`, `TestIntegrationHandlingWeaponsOnATurn`,
`TestIntegrationOpportunityAttackUsesTheWeaponInHand` and
`TestIntegrationCastingNeedsAHand` in `internal/handlers`, and the unit tests in
`internal/rules/srd521/hands_test.go`.
