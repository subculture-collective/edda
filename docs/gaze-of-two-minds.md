# Gaze of Two Minds

SRD 5.2.1 p. 73 (#1511, #1540, #1541), for a Warlock of level 5 or higher with the invocation. It works in two ways: a link to a companion in a fight, which needs no ruling, and a link between two player characters, which the campaign owner rules.

## In a fight

- **Link**: a Bonus Action (`combat-gaze`, entry `link`). It touches a companion within 5 feet, and companions are willing. The link lasts until the end of the Warlock's next turn.
- **Keep**: a Bonus Action (entry `keep`) on a later turn makes the link last until the end of the turn after that one. It needs no touch and no particular distance.
- The link ends sooner when the companion drops to 0 Hit Points, leaves the fight or goes to another plane.
- **Senses**: the Warlock sees what the companion sees, with its Darkvision, Blindsight or Truesight, measured from the companion. The Warlock keeps its own senses. Edda takes the better view of each creature. A companion that is Blinded or Unconscious shows nothing.
- **Casting from there**: while the companion is within 60 feet, a spell's preview lists `origins`: the Warlock's own space and the companion's. The web app shows them as "Cast from". In the terminal, add `from=companion` to `/spell`.

What changes for a spell cast from the companion's space:

- Its range, its targets, its cover and Disadvantage at close range are measured from the companion.
- An area that starts at the caster starts at the companion, leaves the companion out and can catch the Warlock. The questions about the scene are asked for that space, and an answer given for one space doesn't count for the other.
- Whoever the spell pushes or pulls moves away from the companion or toward it.
- The components, the slot, Concentration and everything else stay the Warlock's.

Edda keeps no map. Two creatures declared beside each other are 5 feet apart with nothing between them. For any other pair Edda takes the difference of their distances from the Warlock, but at least 10 feet, and the cover that the Warlock itself would face.

These start only from the Warlock's own space, and say so: a later use of a spell already cast, a teleport, Arcane Hand, a spell the storyteller plays, a spell on a place, and a spell that reaches nobody but the caster.

## Between two player characters

The owner authorizes the contact, whether both are on the same plane, and what the linked character can see. The web's Gaze controls or `/gm gaze JSON` with `/confirm-gm` record it. `/connect-gaze`, `/maintain-gaze` and `/perceive-gaze` use it, and the first two have their own confirm and cancel commands. The view is private: history shows only that the Bonus Action was used. This way has no casting from the other character's space.

## Code

- `internal/combat/gaze.go`: the link, the shared senses, and the fight measured from another space (`LookFrom`, `LookBack`).
- `internal/game/gaze_cast.go`: the preview, the origins and what can't be cast from there.
- `internal/combat/gaze_test.go`, `internal/handlers/gaze_cast_integration_test.go`: the tests.
- `internal/game/gaze.go`, `internal/engine/gaze.go`: the link between two player characters.
