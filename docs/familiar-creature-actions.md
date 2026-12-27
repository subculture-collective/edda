# Familiar creature actions

The Imp, Quasit, Sprite and Pseudodragon play their special actions as foes in
the [foe roster](foe-roster.md) (see [attribution](srd-5.2.1-conformance.md)).
A Warlock's familiar in one of these forms takes them
[when its caster says so](summons.md#pact-of-the-chain-special-forms-1535-1536). "You"
below is the target. For a familiar's action that is a foe, whose saving throw and damage
come from its stat block.

A foe acts during the confirmation that reaches its turn. The preview says what
it will do. Dice roll on confirmation, and a replay returns the saved result.
The result and narrative name the action, the saving throw and what happened to
the player.

## Which action a foe takes

A Pseudodragon stings while the player is not Poisoned. It bites otherwise.

Every other action is the GM's `tactic` in the `srd521_target` ruling. A foe
takes it in place of its attack. It attacks as usual when the action can't apply.

| `tactic` | Foe | The foe takes it while |
|---|---|---|
| `invisibility` | Imp, Quasit, Sprite | it is not already invisible from this spell |
| `scare` | Quasit | its use is unspent and you are not already Frightened by a Scare |
| `heart-sight` | Sprite | it has not used it in this encounter |
| `shape-shift-bat`, `shape-shift-centipede`, `shape-shift-toad`, `shape-shift-true` | Quasit | it is in another form |
| `shape-shift-rat`, `shape-shift-raven`, `shape-shift-spider`, `shape-shift-true` | Imp | it is in another form |

Sting, Scare and Heart Sight are not used on a player who has Charmed the foe.

## Sting

Range 5 feet. You make a DC 12 Constitution saving throw.

- A failure deals 2d4 Poison damage and gives the Poisoned condition for 1 hour.
- A failure by 5 or more also makes you Unconscious and Prone.
- Damage wakes you. So does an ally within 5 feet that takes its action to do
  it. A summoned creature only follows commands, so it does not.
- Only damage wakes a creature that a familiar stung: nobody on the foes' side does.
- If the encounter ends while you sleep, a standing ally wakes you. With none,
  the campaign clock moves to the end of the Sting's hour.
- Poisoned stays after the encounter. It ends when the campaign clock passes its
  hour.

## Scare

Range 20 feet, once until the Quasit completes a Long Rest. You make a DC 10
Wisdom saving throw. A failure gives the Frightened condition. You repeat the
save at the end of each of your turns, and it ends after 1 minute.

The use is saved on the Quasit as `srd521_scare`. It does not return at dawn. It
returns when the Quasit itself completes a Long Rest, which is saved on the NPC:

```json
"srd521_long_rest": {"completed_at": 36000}
```

`completed_at` is campaign time in seconds. The use returns when the rest
finished at least 8 hours after the Scare and is not in the future. A character's
completed Long Rest writes it for a creature that rests
[at the same place](multi-creature-encounters.md#allies). For any other creature the
GM records it.

## Invisibility

The foe casts the Invisibility spell on itself, with
its duration and Concentration. It still moves that turn.

It ends when the foe makes an attack roll or deals damage, when it is
Incapacitated or defeated, when an hour passes, or when it fails a Constitution
save to keep Concentration. The DC is half the damage, at least 10 and at most
30, once for each instance of damage. These saves settle when the confirmation
that dealt the damage finishes, so two hits in one confirmation both treat the
foe as invisible.

The effect lasts only for the encounter.

## Shape-Shift

The Imp or the Quasit takes a new form and keeps its statistics and Hit Points.
Only its Speed changes. The Quasit has 10 feet as a bat and 40 feet as a
centipede, toad or itself. The Imp walks 20 feet in every form. The Fly, Climb
and Swim Speeds of the forms are not played, except that the Imp and the Quasit fly only
in a form with a Fly Speed. A familiar moves at the form's faster of walking and flying.
The form stays on the creature after the encounter.

## Enchanting Bow

A Sprite shoots it from beyond 5 feet: +6 to hit, range 40/160 feet, 1
Piercing damage. A hit gives the Charmed condition until the start of the
Sprite's next turn, with no saving throw.

While Charmed you can't make an attack roll against the Sprite, with a weapon or
a spell. A spell that forces a save can still name it.

## Heart Sight

Range 5 feet, on a creature the Sprite sees. You make a DC 10 Charisma saving
throw. Celestials, Fiends and Undead fail automatically. A player character is a
Humanoid, so you always roll. Edda uses it once per encounter.

On a failure the Sprite learns your alignment, from your character's creation
choices, or `unknown`. Edda records no emotions, so those are `unknown`. The
knowledge is saved on the Sprite as `srd521_heart_sight` and is never sent to
clients. The narrative says only that the save failed and the Sprite read you.

A Sprite familiar shares what it learns with its caster, so the narrative names the
alignment in the target's stat block.

## Limits

- Protection from Poison gives no Advantage on the Sting's save.
- The Unconscious condition from a Sting drops no held items.
- The clients have no control that records the Long Rest of an NPC that rests
  somewhere else.

## Verification

- `internal/rules/srd521/creature_actions_test.go`
- `internal/combat/creature_actions_test.go`
- `internal/handlers/familiar_creature_actions_integration_test.go` and
  `internal/handlers/chain_forms_integration_test.go` (PostgreSQL)
