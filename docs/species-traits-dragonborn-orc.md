# Dragonborn and Orc traits

How Edda plays the active traits of the two species (SRD 5.2.1 PDF pp. 84 and
86). Darkvision and the Dragonborn's Damage Resistance need no action and are on
the character sheet.

In a Wild Shape form a Druid can't use any of these four traits.

## Breath Weapon (Dragonborn)

On your turn in an encounter, choose **Breath Weapon** under *Dragonborn* in the
action list, as a 15-foot Cone or a 30-foot Line 5 feet wide.

- It takes the place of one attack of your Attack action. With Extra Attack the
  other attack stays, before or after the breath. One Attack action holds one
  breath; Action Surge's extra action can hold another. Haste's one attack can be
  replaced too.
- Each creature in the area makes a Dexterity saving throw against 8 + your
  Constitution modifier + your Proficiency Bonus. All of them share one damage
  roll of your ancestry's type: 1d10, 2d10 from level 5, 3d10 from level 11 and
  4d10 from level 17. A success takes half, rounded down. A target's Resistance
  then halves what is left.
- Uses equal your Proficiency Bonus and come back on a Long Rest.
- It is not a spell. You can use it in a Rage, which it extends as an attack
  would, and it neither needs nor breaks Concentration. It is magical, so Magic
  Resistance helps against it.

Edda has to know who is in the area. It reads the GM's ruling of the area, or, if
there is none, the initiative ruling when exactly one foe is close enough and in
sight. With several foes in reach and no ruling, the breath is unavailable and the
preview says why. No GM screen sets an area ruling for the breath yet.

## Draconic Flight (Dragonborn, level 5)

Choose **Draconic Flight** to bring out spectral wings: a Bonus Action in an
encounter, and possible outside one. For 10 minutes you have a Fly Speed equal to
your Speed. You can do this once per Long Rest. Armor doesn't matter.

The wings go when you retract them (no action), when the 10 minutes are up, when
you are Incapacitated, when you die, or when you take a Wild Shape form. The use
stays spent.

While the wings are out, the campaign owner can record your height, as for the Fly
spell, outside encounters. If the wings go while you are in the air and nothing
else holds you up, that height becomes a fall to resolve.

## Adrenaline Rush (Orc)

On your turn in an encounter, choose **Adrenaline Rush** under *Orc*. It is a Dash
with your Bonus Action, and it gives Temporary Hit Points equal to your
Proficiency Bonus. If you already have Temporary Hit Points, they don't add
together: you choose which to keep.

Uses equal your Proficiency Bonus and come back on a Short or Long Rest. Outside
an encounter there is no Bonus Action to spend, so it is unavailable.

## Relentless Endurance (Orc)

When damage would drop you to 0 Hit Points without killing you outright, you drop
to 1 instead. It works once per Long Rest, by itself, whatever dealt the damage,
and the history says so.

More than one effect can keep a character up. Edda tries them in this order and
stops at the first that works:

1. Death Ward, which costs the character nothing of its own.
2. Relentless Rage's saving throw, which can be tried again.
3. A Warlock's Gift of the Protectors.
4. Relentless Endurance.

So the Orc's one use is spent only when nothing else helped. Death outright leaves
nothing to answer: damage that leaves a remainder of at least your Hit Point
maximum, being turned to dust, or a Hit Point maximum of 0.

The SRD lets an Orc decline Relentless Endurance. Edda doesn't ask: it always
applies.

## The terminal app

- `/fight breath cone` or `/fight breath line` previews the Breath Weapon.
- `/fight wings` brings out the Dragonborn's wings and `/fight wings dismiss`
  retracts them, in or out of an encounter.
- `/fight rush` previews Adrenaline Rush.

Confirm each with `/confirm-fight`. Relentless Endurance applies by itself.
