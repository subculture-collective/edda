# Fights underwater

A fight that the story brings can take place underwater. This note covers the rules
Edda applies there, the Octopus's Ink Cloud (#1717) and what stays with the story.
The rules are from SRD 5.2.1, pages 16, 189 and 357
([attribution](srd-5.2.1-conformance.md)).

## How a fight gets there

The storyteller stages the fight with `stage_fight` and says `underwater`: `calm`, or
`strong-current`. The card on the web and the text in the TUI then say that the fight
is underwater, and so does the preview of its start.

- The water is the whole scene's. Every creature is in it from the first turn to the
  last, and nobody swims out of it or flies.
- An owner's [foe ruling](gm-rulings.md#add-foes-to-a-fight) has no field for water.
  A new ruling for the same creature puts its fight on land.
- Whether the character can breathe, and what the depth does, stays with the story.
- Outside a fight none of these rules apply.

The water is stored as `srd521_bandit_admissions.water` until the fight starts, and then
as `water` on the encounter.

## What the water changes

- **Swimming.** Each foot costs 1 extra foot of movement for a creature without a Swim
  Speed. One with a Swim Speed moves with it. A character's Swim Speed comes from its
  sheet. Freedom of Movement gives a Swim Speed equal to Speed; a Ring of Free Action
  doesn't.
- **Melee weapons.** A creature without a Swim Speed has Disadvantage on the attack
  roll, unless the weapon deals Piercing damage.
- **Ranged weapons**, thrown ones too, have Disadvantage. Beyond the normal range they
  always miss. Edda doesn't let the character make such an attack and says why, so
  no ammunition or attack is lost. Creatures don't make one either.
- **Fire.** Everything in the fight has Resistance to Fire damage, and so have the
  [things in the scene](scene-objects.md). Nothing starts burning.

The two attack rules are for weapons only. A bite, a claw, a tentacle, an Unarmed Strike
or a spell attack isn't affected. A stat block doesn't say which attacks use a weapon, so
Edda goes by the name: a Spear, a Greataxe or a giant's Rock is one, a Slam isn't.

## Ink Cloud

An Octopus releases its ink by itself, as a foe, as a companion beside the character or
as a familiar. It does so when all of these are true:

- An enemy ends its turn within 5 feet of it.
- The fight is in calm water. A strong current would disperse the ink at once, so there
  the Octopus keeps its ink.
- It has its Reaction, can act and has somewhere to swim to.
- It hasn't used its ink since its last Long Rest.

It then swims straight away from that enemy, up to its Swim Speed of 30 feet. Nobody gets
an Opportunity Attack, because the ink hides it as it goes.

- **What the ink hides.** Edda keeps no map. The ink hides the Octopus from every other
  creature of the fight, and them from it, until one of the two moves. The character sees past it after
  moving 5 feet. A creature that Edda plays does so at the start of its turn, when it can
  move.
- **How long.** The ink lasts for 1 minute, which is 10 rounds. Until then the Octopus
  doesn't go back to its enemies. It still attacks one that comes within its reach.
- **When it comes back.** Only a Long Rest that the Octopus itself completes returns the
  use. It takes one when it rests where the character does
  ([rests](multi-creature-encounters.md#allies)). Dawn doesn't return it.

The preview of ending your turn says that the ink is coming and how far the Octopus will
swim. The spent use is saved on the creature as `srd521_ink` and never sent to clients.

## Not played

- The Giant Octopus's Ink Cloud, which it releases when it takes damage. The fight's
  preview lists it as left out.
- The Seahorse's and Giant Seahorse's Bubble Dash.
- The ink of a character in the shape of an Octopus, or of a creature that Polymorph
  turned into one.

## Verification

- `internal/rules/srd521/underwater_test.go`, `internal/combat/underwater_test.go`,
  `internal/combat/ink_test.go` and `internal/engine/underwater_test.go`
- `internal/handlers/underwater_integration_test.go` (PostgreSQL): the staged fight, the
  attack rules, and the ink with its preview, rollback, race, replay, second use, dawn
  and Long Rest
- `frontend/tests/browser/story-turns.spec.ts`: the card at 390 px
