# Opportunity Attacks against the player

Source: SRD 5.2.1 PDF p. 181 (Opportunity Attacks), Disengage on the rules
glossary pages, Cunning Action on PDF p. 62 and Step of the Wind on PDF p. 51.
Adapted under CC-BY-4.0; see [the conformance notes](srd-5.2.1-conformance.md).

## When a foe attacks

A `combat-retreat` step that takes the player from within 5 feet of the foe it
moves away from to 10 feet gives that foe one Opportunity Attack, before the
step. Every supported foe attack has a 5-foot reach. The foe attacks only when:

- it is standing (above 0 Hit Points) and has its Reaction;
- it is not Incapacitated and not Charmed by the player;
- no Shocking Grasp or Addle mark stops its Opportunity Attacks, and no
  Staggering Blow of the player's own is still in force (it ends when the
  player's next turn starts);
- it can see the player: the declared line of sight, no Total Cover, and no
  Blinded foe or Invisible (for example hidden) player;
- the player has not taken Disengage this turn and is not dragging the foe in a
  grapple.

The foe makes one melee attack from its stat block: the Bandit's Scimitar, the
Beast's first listed attack (the Wolf's Bite, the Brown Bear's Bite) or the
fixture's Unarmed Strike. Its attack roll uses the same conditions, Dodge, Sap,
Bless, Blur and Phantasmal Killer rules as its turn's attacks, and its damage
goes through the player's resistances, Concentration saves and 0 HP rules. The
receipt is the first entry of `npc_receipts`. A hit that leaves the player
unable to move ends the step where the player stands.

## Answering the hit

A hit that the player can answer waits before its damage, on the player's own
turn and before the step. The answers are the ones a hit on the foe's turn
offers: Improve Fate first, then Deflect Attacks, Uncanny Dodge, Cutting Words,
Shield or Stone's Endurance. After the damage, Hellish Rebuke, Retaliation,
Superior Hunter's Defense and Storm's Thunder are offered.

While the hit waits (`leaving` on the pending trigger), nothing else can be done.
After the answer, or after declining, the hit is settled and the player's turn
goes on where it stands. The step was not taken and cost no movement. The player
can retreat again, and the foe has no Reaction left to answer that.

Shield and Hellish Rebuke take the turn's one spell slot here, because it is the
player's own turn: neither is offered with a slot after another slot was spent
this turn, and neither at all after Quickened Spell.

When the player has no answer, the hit and the step are resolved together.

## The foe's Reaction

The foe's Reaction returns at the start of its next turn
(`reaction_spent` on the actor). With several foes, a retreat changes only the
distance to the foe it names, so only that foe can be provoked.

Moves that say they provoke nothing still provoke nothing: Instinctive Pounce,
Tactical Shift, Forceful Blow's follow, Cunning Strike's Withdraw and
teleports.

## Disengage

`combat-disengage` takes the action (Action Surge's extra action can be used).
Until the turn ends, the player's movement provokes no Opportunity Attacks.
The Rogue's Cunning Action (level 2, entry `cunning-action`) takes Dash,
Disengage or Hide with the Bonus Action instead. The Monk's Step of the Wind
(level 2) takes Dash with the Bonus Action, or for 1 Focus Point Disengage and
Dash.

## Command's Flee

A creature that fails Command's save and must Flee from within 5 feet stops
before its first step out of reach. The player can take the Longsword
Opportunity Attack or decline it, as with a withdrawing NPC; then the creature
keeps moving away as far as its Speed allows.

## Not covered

- Leaving reach by any move other than `combat-retreat` cannot happen in the
  distance model.
- Feats such as Mobile are not in the pinned source.
