# Things in the scene

In an SRD 5.2.1 campaign the storyteller can put things in the scene that the character
can aim a spell at: a glass bottle on a shelf, a stack of papers, the rope that holds a
chandelier. Edda keeps their Hit Points by the rules for Breaking Objects (SRD 5.2.1
p. 178).

## For players

1. Write what you want to do, or read the story. When a thing matters, the storyteller
   places it, and the turn shows **In the scene: Glass Bottle, 20 feet away**.
2. Open a spell on your sheet. The thing is among its targets, or among the objects in its
   area.
3. Cast the spell. The result says what the thing took, and whether it is damaged or
   broken. A broken thing can't be targeted again.
4. Go on with the story. The storyteller tells what follows, such as spilled oil.

If a thing you want isn't offered, ask about it in the story first.

## What a thing has

| Fact | Where it comes from |
|---|---|
| Material and Armor Class | the storyteller says what must break; the table gives the AC, such as 13 for glass and 15 for wood |
| Size, fragile or sturdy, and Hit Points | the storyteller says which; the table gives the average, or Edda rolls the dice of the table when the storyteller asks for that |
| Distance | the storyteller says how far it is from the character; it is in sight, with nothing in between |
| Flammable, worn or carried, magical | the storyteller says so, or it isn't |
| Container and liquid | the storyteller names one of the containers of the equipment list and how many pints are in it. Edda refuses more than it holds: 1½ pints for a Glass Bottle |

Nothing is guessed from a name. A thing called "Glass Bottle" is glass only because the
storyteller said so.

- A thing is immune to Poison and Psychic damage, and it fails every saving throw.
- A magic item has Resistance to all damage (SRD 5.2.1 p. 206): it takes half, rounded down
  for each type. A Potion or a Scroll takes the full damage.
- In a [fight underwater](underwater-combat.md) a thing has Resistance to Fire damage and
  doesn't start burning.
- Fire from a spell that sets things alight makes a flammable thing burn, unless somebody
  wears or carries it. It burns until the story puts it out.
- A coating of [Oil](item-activation.md) adds 5 Fire damage to a thing as it does to a
  creature.
- Beams or rays that hit a thing after it broke do nothing more.
- Shatter and other spells that spare magical, worn or carried things spare them.

## For the storyteller

The tool is `place_object` (`internal/tools/place_object.go`). One call places or changes
up to six things, and a turn has room for five calls. A place keeps up to 20 whole things
for a character.

- A new thing needs `name`, `made_of`, `size`, `fragile` and `distance_feet`.
- To change one, give its `object_id` from the **Things Here** section and only what
  changed: `distance_feet`, `flammable`, `worn_or_carried`, `magical`,
  `potion_or_scroll`, `description`, `container` and `pints`, `put_out`, or `gone`. The
  name, material, size and Hit Points stay.
- `gone` takes the thing out of the scene. Its row stays for the history, at no place.
- All things of one call are placed, or none.

**Things Here** lists the whole things at the character's place: what each is, the Hit
Points it has left, how far it is, and whether it burns. A thing is no person: it isn't
among **NPCs Present**, in the lists of the API or in an export, and it can't fight.

## For developers

A thing is an `npcs` row with two server-owned properties:

- `srd521_object` is the ruling that [spells read](spell-cohort.md): place, distance, AC,
  and whether it is flammable, attended or magical.
- `srd521_object_body` is `made_of`, `size`, `fragile`, `hp`, `max_hp`, for a container
  `container` and `pints`, and `potion_or_scroll` for a Potion or a Scroll. The API doesn't return it.

An object with only `srd521_object`, such as one that the campaign owner ruled, has no Hit
Points in Edda. Spells tell the damage, and the story decides what it does. The owner can
still give a Tiny fragile Glass Bottle its Hit Points with
[a ruling](gm-rulings.md#agreed-glass-bottle).

| Part | Code |
|---|---|
| Tables, capacities and damage | `internal/rules/srd521/breaking_objects.go` |
| Placing, changing and listing | `internal/game/scene_objects.go` |
| Damage in the transaction of a cast | `damageObject` in `internal/engine/scene_objects.go` |

A preview writes nothing. A cast re-reads and locks the thing, so of two casts at the same
moment one is refused, and a cast that fails leaves the thing whole. Tests:
`breaking_objects_test.go`, `place_object_test.go` and
`scene_objects_integration_test.go`.

## Not played

- A weapon can't be aimed at a thing on the sheet. The storyteller tells what happens and
  says that the thing is `gone`.
- A thing keeps its distance during a fight, wherever the character moves.
- A falling or bursting thing harms nobody by itself, and spilled liquid has no effect in
  the rules.
- An Artifact can't be damaged by a spell, so the storyteller doesn't place one.
- Fire doesn't use a thing up. The storyteller ends it.
- Things bigger than Large are placed as one section. Damage thresholds and the optional
  Vulnerability of paper or cloth to Fire aren't used.
