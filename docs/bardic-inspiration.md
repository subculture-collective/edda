# Bardic Inspiration, Font of Inspiration, Superior Inspiration and Cutting Words (#511, #519, #521, #526)

SRD 5.2.1 PDF pp. 31-33 and 35; adapted, see [SRD 5.2.1
conformance](srd-5.2.1-conformance.md). Every Bard has them at the levels below; see
[Bard features](bard-features.md) for the rest of the class.

## Bardic Inspiration (#511)

Action `bardic-inspiration`, with the recipient as `target_id`. The Bard spends
one use and a Bonus Action. The recipient holds one die, the Bard's current
Bardic Inspiration die (d6, d8 from level 5, d10 from 10, d12 from 15), for one
hour. Nothing is rolled.

- **Who is offered.** A creature or another character that holds no live die, within
  60 feet of the Bard, that can see or hear the Bard.
  - In a fight: the living allies within 60 feet who aren't behind total cover. One who is
    Unconscious, or both Blinded and Deafened, isn't offered.
  - Outside one: the creatures and characters that the owner or the storyteller
    [placed around the Bard](gm-rulings.md#what-a-spell-asks-about-the-scene). The
    preview asks who is there.
  - Another of the owner's characters can also carry its own trusted ruling
    `srd521_inspiration_target`: `profile` `inspiration-target-v1`, `actor_ids`
    (the Bard), `location_id`, `hidden: false`, `distance_feet` (0 to 60),
    `can_see` and `can_hear`. At least one sense must be `true`. Every field must be
    present: an unknown sense fails closed, and the model can write none of it.
- **Never offered.** The Bard itself, a creature at 61 feet, one that neither
  sees nor hears the Bard, a hidden one, one in another scene, and one that
  already holds a live die. A held die is never overwritten; an expired one is
  replaced.
- **State.** `srd521_bardic_inspiration` in the character's stats or the creature's
  properties holds `die`, `given_by`, `given_at` and `expires_at` (campaign seconds, one hour apart).
  Anything unreadable fails closed.
- **In an encounter** the Bard needs its own turn, no pending reaction and its
  Bonus Action, which the action spends. Outside one no budget is tracked.
- **Spending it.** A character's player adds the die to a failed saving throw, in
  the [failed save window](failed-save-window.md), or to a failed check or a missed attack
  ([failed roll window](failed-roll-window.md)). It is spent when it is rolled.

### Companions

A creature has no player to decide, so Edda decides for it: it rolls its die for the
first attack that misses or the first save that fails, when the highest face of the die
could still turn the roll. A natural 1 on an attack misses whatever is added, so the die
stays. A foe of the character that holds a die uses it for its saves only.

The turn's account says so (" Wat adds a Bardic Inspiration die to a failed save: 12
(1d12)."), and the attack receipt shows the die as `inspiration`.

## Font of Inspiration (#521)

Action `font-of-inspiration`, with the slot level to expend as `slot_level`.
From Bard level 5, with no action, it spends one unspent slot of that level and
regains one expended Bardic Inspiration use. It is not casting, so it counts no
cast and spends no Action, Bonus Action or Reaction, and it never changes the
encounter. It is refused at full capacity, with no slot of that level, below
level 5, and for a slot level outside 1 to 9. Rests recover uses separately.

## Superior Inspiration (#526)

At Bard level 18, rolling Initiative (the `combat-start` confirmation) regains
expended uses until two remain: 0, 1, 2 and 3 remaining become 2, 2, 2 and 3.
The threshold is 2 whatever the capacity. Only an expended use can return, so a
Bard with capacity 1 never holds more than 1. The start preview names it and the
receipt (`superior_inspiration`) lists the uses before and after. Nothing else
triggers it: not a turn or round start, and a replayed confirmation recovers
nothing again.

## Cutting Words (#519)

The College of Lore Bard (`features.subclass: "college-of-lore"`, Bard level 3
or later) may answer a foe's hit. In the encounter, a hit the Bard can see
within 60 feet that did not miss waits before any damage, as for Deflect
Attacks. Action `combat-cutting-words` with `entry_id` `attack` or `damage`
spends the Reaction and one use, rolls the Bardic Inspiration die and subtracts
it:

- **attack**: from the attack total. If it drops below the Bard's Armor Class the
  hit becomes a miss with no damage, unless the d20 was a natural 20. A bite
  that knocked the Bard Prone no longer does.
- **damage**: from the damage, to a floor of 0, before any Resistance.

Declining (`combat-decline-reaction`) spends nothing. A Bard with no use left, or
outside the College of Lore, is not offered the hit. There is no save trigger and
no hearing, language or charm-immunity condition.

The same feature answers what a foe rolls against someone else. When a foe the Bard
can see within 60 feet hits a companion or another creature, or succeeds on an ability
check, and the Bard has its Reaction and a use left, the action [stops at that
roll](failed-save-window.md#other-rolls-that-wait):

- **an attack that hits**: the die comes off the attack roll, which can turn the hit
  into a miss, or off the damage. The roll itself is offered only when the largest die
  could change it, and never on a natural 20.
- **an ability check that succeeds**, such as a search for a hidden character or an
  escape from a spell: the die comes off the check, when it could change the outcome.

## Not covered

- Damage that comes without an attack roll, such as a foe's breath weapon.
- Rolls outside a fight, and Initiative.

## Verification

- `internal/rules/srd521/bardic_inspiration_test.go`: the die, the rulings, the
  refusals, Font, the four Superior Inspiration cases and every Cutting Words
  case.
- `internal/handlers/bardic_inspiration_integration_test.go` (PostgreSQL): inert
  previews, rollback after each write (including the Bard's write failing after
  the recipient's), racing and replayed confirmations, stale rulings, and the
  encounter turn.
- `frontend/tests/ActionPreview.test.tsx` and `tui/character/class_features_test.go`.
