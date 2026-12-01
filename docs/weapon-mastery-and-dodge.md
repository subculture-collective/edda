# Sap, Dash and Dodge in the ordinary encounter (#493, #780, #782)

SRD 5.2.1 pp. 90 (Mastery Properties) and 180–181 (Dash, Dodge); adapted, see
[srd-5.2.1-conformance.md](srd-5.2.1-conformance.md).

## Sap

A Longsword attack uses the Sap mastery property only when all of these hold:

- the attacker's sheet has the Fighter's Weapon Mastery feature;
- `stats.srd521_creation.weapon_mastery` records `Longsword` (creation writes
  Longsword, Greatsword and Javelin; a malformed record makes the attack
  unavailable);
- the weapon is the equipped Longsword, whose mastery property is Sap.

The attack preview names Sap and its sources. The attack receipt has a
`mastery` object. On a hit inside an active encounter, the target has
Disadvantage on its next attack roll before the start of the player's next
turn. The encounter saves the target as `sapped`. The NPC's first attack roll
consumes it, so in a Multiattack only the first attack has Disadvantage. If the
NPC does not attack, Sap ends when the player's next turn starts. A miss, or a
hit outside an encounter, records the property with `applied: false`: outside
an encounter there is no next turn to end it. The opportunity attack uses the
same Longsword, so a hit with it saps too.

Only Sap is played. The Longsword is the one weapon a supported attack wields;
the Greatsword (Graze) and Javelin (Slow) cannot be equipped or attacked with,
and no build records a Cleave, Nick, Push, Topple or Vex weapon.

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

- Disengage: the player's own movement never provokes an Opportunity Attack in
  this fixture, so Disengage would change nothing.
- The TUI has no ordinary-encounter actions; Dash and Dodge are web-only, like
  the rest of this fixture.
