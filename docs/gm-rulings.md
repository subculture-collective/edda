# GM rulings

Some SRD 5.2.1 facts are rulings the game master makes, not facts the model
may invent: the distance, terrain and road of a travel route, a known ordinary door, a fall, and the accuracy of a book. The
campaign owner acts as game master and declares them through the web character sheet, trusted TUI or HTTP routes.
No model tool writes them.

| Route | Body | Writes |
| --- | --- | --- |
| `PUT /campaigns/{id}/locations/{from}/routes/{to}` | the [route facts](travel-segments.md#route-facts) object | `location_connections.srd521_route` on the one connection from `from` to `to`, or a bidirectional connection from `to` to `from` |
| `POST /campaigns/{id}/character/fall` | `actor_id` and the [declared fall](declared-fall.md#declaration) facts without `id` | `player_characters.stats.srd521_fall`, with an `id` the server assigns |
| `GET /campaigns/{id}/rulings/scene?actor_id={actor}` | none | Read only. Current location and unambiguous known exits for the owner’s active character. |
| `POST /campaigns/{id}/rulings/doors` | `actor_id`, `location_id`, `name`, `state`, `distance_feet`, `hidden: false`, `locked: false` | One ordinary scene object and its history link. |
| `POST /campaigns/{id}/character/book-check` | The public facts below | One pending ruling in `player_characters.stats.srd521_book_check` and a history entry. |
| `POST /campaigns/{id}/character/geas-violation` | `actor_id`, `cast_id`, `target_id` and `act` ([below](#an-act-against-a-geas)) | One pending act in `player_characters.stats.srd521_geas_violation` and a history entry. |
| `PUT /campaigns/{id}/rulings/space` | `actor_id`, `location_id` and either `teleport` or `large_room` ([Goliath traits](species-traits-goliath.md#gm-rulings-on-space)) | `player_characters.stats.srd521_teleport` or `srd521_large_form_space`, and a history entry. |
| `POST /campaigns/{id}/rulings/creature-between` | `actor_id`, `location_id`, `revision`, `creature_id` (null withdraws), `size` when the record allows two, and `foe_ids` | One ruling on [the creature between a Halfling and its foes](species-traits-halfling.md#a-creature-in-the-way) in `player_characters.stats.srd521_creature_between` and a history entry. |
| `POST /campaigns/{id}/rulings/spell-scene` | `actor_id`, `location_id`, `spell`, `choice` and `slot_level` when the form has them, `revision`, and `values` ([below](#what-a-spell-asks-about-the-scene)) | The spell's scene facts on the caster, and on the creatures and characters the answers are about, listed under [Trusted facts](spell-cohort.md#trusted-facts), and a history entry. |
| `POST /campaigns/{id}/rulings/spell-scene/ask` | The same body, with `values` only for what the player decides, and an optional `note` of up to 400 characters | The same facts, with the [storyteller's answers](#let-the-storyteller-answer), and a history entry. |

## What a spell asks about the scene

Edda has no map. A spell that needs to know who stands in an area, how far away
a point is or what an omen says can't be cast until the campaign owner says so.
The preview of such a spell carries a form in `scene_form`: a title, a sentence
of help and a list of fields. Only the owner, previewing their own character,
gets it.

| Field `kind` | Answer |
| --- | --- |
| `many` | Any number of the field's `options`, by ID |
| `one` | One option ID. When `optional`, none |
| `number` | A whole number from `min` to `max` |
| `text` | One line of up to `max` characters |

A field with `within` applies only to the creatures chosen for the field it
names, such as cover inside an area. A field with `when` is asked only once its
`option` is chosen in its `field`. A `text` field with `stat_block` takes a name
from the form's `stat_blocks`. `value` is what holds now. `needed` is true
while the spell can't be used without an answer.

Send the answers in `values`, a list of strings for each field ID. The server
builds the same form again and checks them. It refuses with 409 when `revision`
no longer matches, because someone moved or something else changed, and with 422
when the answers contradict the distances already declared. For example, two
creatures 5 and 90 feet away can't stand in one 20-foot-radius Sphere.

The forms cover:

- who is with the caster outside a fight, for every spell that reaches someone
  ([below](#who-is-with-you));
- whose remains the caster can touch ([below](#the-dead));
- what a corpse answers, for [Speak with Dead](#speak-with-dead);
- area spells, from Burning Hands to Sunburst, and a Dragonborn's Breath
  Weapon: who is in the area, their cover, the objects in it, and what one
  spell needs besides, such as what holds a Web or who stands by the hot side
  of a Wall of Fire;
- whom a Spiritual Weapon can reach once anyone has moved;
- the space Misty Step, Blink Steps and Cloud's Jaunt teleport to, with its
  distance from each creature in a fight;
- who stands near enough for Mass Cure Wounds, Chain Lightning and Chromatic Orb;
- the GM's answers for Augury, Divination, Commune, Druidcraft's weather, Speak
  with Plants and Locate Animals or Plants;
- where a familiar, a steed, a guardian or created food appears, the food Purify
  Food and Drink cleans, the plants Plant Growth thickens or enriches, the stone
  for Meld into Stone, the command for Geas, and the light of Daylight;
- a Druid's Nature's Sanctuary.

In a fight a ruling about an area, or about the space a teleport reaches, holds
until a creature moves. A teleport uses up its ruling. One casting uses up the
answers for Augury, Divination, Commune, Druidcraft, Mass Cure Wounds, Chain
Lightning, Chromatic Orb, Create Food and Water, Geas, Find Familiar and Find
Steed. The next one asks again.

Some answers and effects last while creatures come and go. `live_areas` in
`GET /rulings/scene` lists who is with the caster, whose remains lie within
reach, and a form for each of the caster's own effects: an area such as a
Web, fire that reaches the webs, the light of Daylight, a Guardian of Faith, the
stone that holds a caster, and a Nature's Sanctuary.

- **Web.** The questions appear under the preview. Answer them, choose **Review
  answers**, then **Confirm answers**; the action is previewed again. The lasting
  effects are under **GM rulings**.
- **Terminal.** `/gm scene` asks what the last previewed spell needs.
  `/gm scene SPELL[:OPTION] [slot=LEVEL]` asks for one by name, as `/spell`
  writes it, `/gm scene company` asks who is with the caster and
  `/gm scene bodies` whose remains lie within reach, and `/gm` lists the lasting effects with their commands. Answer by
  number, such as `/gm answer 1=1,2; 2=15`, then `/confirm-gm`. `none` chooses
  nobody or leaves a question blank. A question you leave out keeps its present
  answer.

### Let the storyteller answer

The storyteller can answer a form for you. It reads the story so far, who is
there and what you want, and answers every question that isn't yours to decide.

- **Web.** Write what you are trying to do and choose **Ask the storyteller**.
- **Terminal.** `/gm ask` after a preview or `/gm scene`, with your aim behind it
  if you like: `/gm ask catch the two by the door`.

Its answers are saved at once, as if you had confirmed them, and the action is
previewed again. Nothing is cast yet. You don't see the answers themselves: an
omen or a reply from the dead reaches you when you cast the spell. Who stands in
an area shows in the preview. If you disagree, answer the form yourself; your
answers replace the storyteller's.

Some questions stay yours:

- **What you ask.** Augury needs your plan, Divination your question and Commune
  up to three questions. Write them where the form asks for them.
- **What your character chooses.** The corpse, the language and the questions for
  Speak with Dead, the target and command for Geas, and what Daylight shines from.
  Answer these first. In the terminal they are marked "(yours)": `/gm ask 1=1;
  3=Common; 4=Who killed you?`.

A form in the API has `asks` when the storyteller needs a `note`, and a field has
`player: true` when the player decides it. The server keeps the model to the
form's options and checks its answers like an owner's. It asks up to three times
and then returns 502, and nothing is saved. When the scene changed in the
meantime it returns 409.

Still without a form: the Beast that carries an Animal Messenger, and where
Prismatic Spray's violet ray sends a creature.

### Who is with you

Outside a fight a spell reaches nobody but the caster until the owner says who
is there. The form offers the owner's other living characters in the same place
and the creatures the caster knows there, and asks:

- which of them the caster sees with nothing in the way;
- which are within 5 feet, and how far away the farthest of the others is. Edda
  counts all the others as that far away;
- which creatures are willing to have a spell cast on them. The owner's own
  characters always are;
- what each creature is: any of the 330 stat blocks in SRD 5.2.1, by name, such
  as Commoner. Only the [Bandit](bandit-encounter.md), the
  [Wolf and Brown Bear](beast-encounter.md) and the [roster foes](foe-roster.md)
  can fight. The others give a creature its Armor Class, saving throws, size,
  type, Resistances and Immunities for a spell to read.

A creature with no recorded Hit Points gets its stat block's average. The answer
holds until the caster leaves or a fight starts, so one answer serves many
spells. A stat block that offers two sizes counts as Medium when Medium is one
of them. What a stat block leaves to the GM isn't applied, such as the damage
type a Half-Dragon resists.

Naming a creature here changes nothing for a spell that works only in a fight,
such as Charm Person.

### The dead

A spell on the dead needs remains within 5 feet. The form offers the owner's
dead characters and the dead creatures the caster knows in the same place, with
how long ago each died. It asks only what the spell reads: whether only bones
are left, whether the spirit is free and willing to return, whether the body
lacks a part it needs to live, and what the creature was. Edda refuses bodies
that turned to dust and deaths it has no time for, whatever the answers say.

## Consulting a book

On the Web character sheet, the campaign owner can open **GM rulings →
Book Study ruling** and choose an exact purchased ordinary Book belonging to
that character. Verify it is accurate nonfiction on the exact public topic,
choose the skill and DC, then review and confirm. This records one ruling;
it does not roll the check. If delivery is uncertain, check campaign history
and current Consult availability. Neither a current Consult option nor its
absence proves which request was saved; the control does not retry the write.

The owner can also use the existing HTTP route. Supply the character
and inventory UUIDs in `actor_id` and `item_id`. Choose one carried ordinary
Book. Set `accurate` and `nonfiction` to true only after verifying both.
Use the same public identifier for the book's `subject` and the question's
`topic`, for example `occult-lore`. Set `skill` to `arcana`, `history`,
`nature` or `religion` and `dc` to an integer from 1 through 30.
The topic, skill and DC appear in history. A new declaration replaces
the character's pending ruling and invalidates the previous preview.

In the trusted terminal, use `/as NAME /gm book-study list` to list this
character's exact owned purchased Books. Then use, for example,
`/as NAME /gm book-study review 1 arcana 15 occult-lore accurate-nonfiction`.
Only attest accurate nonfiction after verifying it. Review the public topic,
skill and DC, and whether the existing pending ruling will be replaced.
Use `/confirm-gm` or `/cancel-gm`. A changed ruling or selected Book needs a
fresh list and review. If delivery is uncertain, check history and list again;
the terminal does not retry the write. The existing terminal Consult action
still uses the default character; selecting another character for authoring
does not change or add a Consult command.

Outside combat, select Consult in inventory or use `/consult` with the
item UUID in the terminal. Previewing or cancelling leaves the ruling
available. Confirming rolls one Intelligence check with +5 for the
matching topic (SRD 5.2.1 p. 96). Success and failure both consume the
ruling. The character keeps the book.

## An act against a Geas

A creature under a [Geas](spell-cohort.md#paladin-tracker-spells-later-items)
takes 5d10 Psychic damage when it acts directly against the command, at most once
a day. Edda never decides that a creature disobeyed. The owner declares the act:

```json
{"actor_id": "<the caster>", "cast_id": "<the Geas>", "target_id": "<the creature>", "act": "direct"}
```

`cast_id` is the `cast_id` in the creature's `srd521_geas`. `act` must be
`direct`. An `indirect` or `uncertain` act is refused with 422, because only an
act the GM is certain was directly counter to the command counts. The server
assigns the event's ID and the time. It answers 409 when the creature is not
under that Geas of that caster, when the Geas has ended, when the creature is not
Charmed by it in the encounter, and when the Geas has already dealt its damage
that campaign day. A later declaration replaces one that is still pending.

The declaration rolls nothing. The caster resolves it from the spell menu, or
with `/spell geas:disobeyed` in the terminal, and the dice roll when they
confirm. The declaration is then spent. There is no form for it on the web sheet
and no `/gm` command yet; use the HTTP route.

## Add foes to a fight

The campaign owner can put existing creatures in a fight with any supported
character. This works in an active SRD 5.2.1 campaign for an active character
of any level, class, species and background, with Hit Points and a current
location, outside an encounter.

The creature must already exist in the character's current scene. You need its
exact existing name; this control does not browse the NPC directory or suggest
hidden names. You choose its stat block: the [Bandit](bandit-encounter.md), the
[Wolf or Brown Bear](beast-encounter.md) or any [roster foe](foe-roster.md).
Each is listed with its Challenge Rating and XP, next to the
[XP budget](encounter-budgets.md) of one character of that level and the XP of
the foes already added. The budget is advice; nothing enforces it. In a story
turn the storyteller can
[put a fight in front of the character](srd-5.2.1-story-turns.md#fights-the-story-brings)
the same way, within the high budget.

On the Web, open **Character → GM rulings → Foes for the next fight**.

1. Enter **Exact existing creature name** and choose **Review name disclosure**.
   Verify the name, then select **Confirm player-log name disclosure**.
   Only the name is shared in the player log. This does not reveal HP or
   geometry, add the creature to a fight, or start an encounter.
2. Choose **Refresh the list**, pick the **Stat block**, then select that
   **Disclosed creature**. Verify its distance (0–80 feet), cover and light,
   that it is visible and unobscured, and that the ground path is clear. If
   prompted, attest that it is fresh and uninjured only if you know that to be
   true. Choose **Review foe details**, then **Confirm foe review**. This
   only saves the foe for the next fight; it does not roll initiative.
3. Repeat for each other foe, up to six. Each has its own stat block, distance,
   cover and light.
4. Separately, under **Character action**, choose **Start ordinary encounter**
   and **Preview action**. Select one of these creatures in **Attack target**,
   then **Confirm action**. Every creature you added joins that fight.

In the terminal app the owner uses:

- `/gm foe-name EXACT NAME`, then `/confirm-gm`, to disclose a name.
- `/gm foes [STAT-BLOCK]` to list the creatures, stat blocks and budget.
- `/gm foe NUMBER STAT-BLOCK FEET COVER LIGHT visible-clear [fresh-uninjured]`,
  then `/confirm-gm`, to add the numbered creature.
- `/gm foe-withdraw NUMBER`, then `/confirm-gm`.

Any supported character starts the fight from the terminal with
`/fight TARGET-ID`, then `/confirm-fight`. `/fight` alone lists the creatures.
Add a weapon's item ID after the target to choose it; without one, a character
who needs a weapon to start uses the first equipped weapon that can. On the
player's turn, `/fight approach`, `/fight retreat`, `/fight move` and
`/fight end-turn` work the same way. When a creature gives the character an
Opportunity Attack, `/fight react [WEAPON-ID]` takes it and `/fight decline` lets
it go. `/champion-initiative` still works for a Champion Fighter.

To remove a foe before initiative, select it, check **Remove this foe**, then
choose **Review foe removal** and **Confirm foe review**. Removal does not undo
the public name disclosure. If delivery is uncertain, check the player log and
refresh the list before reviewing again. The list does not prove which request took effect,
and the Web controls do not retry writes.

A creature whose Hit Points are uninitialized gets the stat block's average
when it joins. A creature with recorded Hit Points keeps them, and is offered
only for a stat block whose average is at least that many. A creature is not
eligible if its NPC data carries a `srd521_` property that says what it is, such
as a pinned stat block. What a spell or an earlier fight left on it doesn't
matter: a creature under a Geas, one with a condition and one that already gave
XP can all fight, and the last gives no XP again. A ruled foe uses its default behaviour, with no `tactic`,
special form or declared pack ally.

### Spells and weapons against a ruled foe

Spells that read a spell target or spell defense ruling take those facts for a
ruled foe in the fight from two places. The ruling gives distance, sight,
cover and light. The stat block gives Armor Class, saving throws, Hit Points,
creature type, resistances, immunities and vulnerabilities. A ruling written on
the creature still takes precedence.

Edda keeps no map. The ruling states how far each creature is from the
player, not its direction or how far the creatures are from each other. So
without an area ruling from the GM for the caster, a cone, cube, line, sphere
or cylinder works only when exactly one creature of the fight is within its
reach. With two or more in reach, the preview refuses, says so and
[asks who is in the area](#what-a-spell-asks-about-the-scene). Spells that leave
a zone behind, restrain, or choose "up to" a number of creatures, and Web, need
that answer even with one creature.

Sleep also asks which of the creatures never sleep, unless a stat block makes one
immune to Exhaustion, because nothing else says so. Grapple and Shove
refuse a ruled foe whose size, or the player's size, is not stated. Weapon
attacks and damaging Unarmed Strikes work for every class whose weapon
training is on the character record.

The routes are `GET` and `PUT /campaigns/{id}/rulings/bandit-admission`. `GET`
takes `actor_id` and an optional `stat_block`. `PUT` takes an optional
`stat_block`. Without it the ruling is a Bandit and replaces every other
foe waiting for the next fight.

### Shield of Faith during that encounter

On the Human Acolyte Cleric’s turn, choose **Shield of Faith** under
**Character action** and select **Preview action**. The already-disclosed
Bandit added for this Cleric can appear under **Spell target** when it
is the one opponent that actually joined this encounter, is within
60 feet, and remains in clear sight without total cover. Select it and
choose **Confirm action** to spend a Bonus Action and one level 1 spell
slot. If the Bandit isn’t offered, don’t assume it is eligible.

The action help still describes self-casting; use the current preview’s
target choices. Neither way changes self-casting or eligibility in other
encounters.

### Shield of Faith on another creature

Outside an encounter, a level 1 Human Acolyte Cleric can cast Shield of Faith
on a creature in its current scene once you record what the Cleric can see.

1. Open **GM rulings** and find **Shield of Faith recipient ruling**. It lists
   only creatures the player log has already shown.
2. Choose a **Faith recipient**. Enter the distance (0–60 feet) and the cover,
   and confirm line of sight. Choose **Review Faith recipient ruling**, then
   **Confirm Faith recipient ruling**. This does not cast the spell or spend a
   slot.
3. Under **Character action**, preview **Shield of Faith**, select the creature
   under **Spell target**, and confirm. In the TUI use `/faith` with the caster
   and recipient IDs, then `/confirm-faith`.

If the scene, the Cleric or the creature changes, record the ruling again.

## Owner controls

Open **GM rulings** on the web character sheet. Select the ruling, enter
the facts, and review before confirming. Cancel discards the draft. A
confirmed fall still needs a separate player action to resolve damage.

In the trusted TUI, the launcher checks the signed-in local user against
the campaign owner. Use `/gm` to request the current character and numbered
known exits, then enter one of these commands.

- `/gm route 1 5280 forest no-road` sets the route to exit 1. Use `road`
  for a good road. The [terrain list](travel-segments.md#route-facts) applies.
- `/gm fall 30 solid` declares a 30-foot fall. Choose `solid` or `water`
  only when there is no flight, landing on a creature or fall prevention.
- `/gm fly-height 30 solid` records the height of an active Fly recipient.
  Use zero when grounded. See [Fly endings](declared-fall.md#record-height-during-fly-1336).
- `/gm door closed 5 Oak gate` declares a known, unlocked door five feet
  away. Choose `closed` or `open` and a distinct name in this scene.

Use `/confirm-gm` or `/cancel-gm`. Reading the scene and reviewing a
draft do not write facts or advance history. After uncertain delivery,
check history and reload the scene before preparing a new declaration.
The ruling routes do not provide action-receipt replay.

A door declaration creates a new `ordinary-door-v1` object at the named
actor’s current location outside encounters. The door and its
`npcs_involved` history reference commit together. The existing door
action checks reach and state when the player tries to open it.
[Detect Magic](detect-magic.md#doors-and-barriers) uses independent facts.

## Coin rulings

[Coin actions](coin-actions.md#gm-rulings) add owner-only routes under
`/campaigns/{id}/economy/`. Their history entries name the kind of ruling only.
The storyteller also [names prices and opens shops](srd-5.2.1-story-turns.md#prices-shops-and-items).
A price it asks for never replaces a charge of yours.

## Transport rulings

[Animals, vehicles and ships](transport-actions.md#gm-rulings) add owner-only
routes under `/campaigns/{id}/transport/`. Their history entries name table rows
and, for ship damage, the amount, type and resulting Hit Points. They never name
an item, an instance or an attacker.

## Crafting rulings

[Crafting projects](crafting-actions.md#gm-rulings) add owner-only routes under
`/campaigns/{id}/crafting/rulings`. Their history entries carry no kind or value
until a ruling is disclosed.

## Checks

- The routes sit behind the campaign ownership check: another user's campaign returns
  404 and writes nothing. A location, connection or character outside the
  campaign also returns 404.
- Rulings apply only to SRD 5.2.1 campaigns; a legacy campaign returns 422.
- Facts are decoded strictly and checked with the same code the previews use
  (`game.ParseTravelRoute` and `game.DeclaredFall.Validate`). A refusal returns
  422 with the reason and writes nothing.
- Current state returns 409: two connections between the same locations, an
  unresolved fall already declared, an active encounter, a turn in progress or
  a turn that needs recovery.

## Audit

Each route, door or fall ruling takes the campaign turn lock and, in the same transaction as the
fact, adds a `meta` entry to the session log. Its text states the ruling, for
example "GM ruling: the route from Gate to Wood is 5280 feet of forest terrain
with no road.", and its tool call `gm_declare_route` or `gm_declare_fall`
carries the stored facts.

**Decision: keep the history entry for confirmed route, fall and ordinary
door rulings.** Each accepted declaration records one visible history turn
with the fact, so players can tell what the GM decided and when. Door
declarations use `gm_declare_door` and a generic public audit message.
Recording a ruling closes an open Tactical Mind opportunity: the ruling
can change the context of the prior check, and Tactical Mind requires
that check to remain the latest session-log turn. Resolve any open
opportunity before confirming if you still want to use it. The web review
and TUI confirmation warn about this before recording the ruling.

Reading the scene, reviewing or canceling a draft, and a refused or rolled-back
declaration do not add a history turn or close the window. The declaration
routes do not provide action-receipt replay: a request the server accepts
again can add a new entry, even when its route facts are identical. After
uncertain delivery, check history and reload the scene before resubmitting.
This decision does not change which facts a ruling may disclose, or require
history for separate private rulings.

## Not supported

World creation
does not declare route facts, and the model cannot propose a ruling.

## Private alignment approval

The campaign owner acting as GM can use
`PUT /campaigns/{id}/character/alignment-approval` with
`{"actor_id":"<character UUID>","alignment":"Lawful Evil","approved":true}`.
Only an active isolated creation fixture with the exact choice still open
accepts a ruling for Lawful Evil, Neutral Evil or Chaotic Evil. Repeat the
request with `false` to revoke before confirmation. Both operations return
204 on success and take the campaign turn lock without publishing a log entry.
The ruling grants no entitlement. The player still confirms through the shared
action path, which rechecks approval. The private sheet shows saved alignment
and languages, including Common, without showing the ruling.

## Published campaign backgrounds

The campaign owner acting as GM publishes one immutable version with
`PUT /campaigns/{id}/backgrounds`. For example, this Deckhand package includes
Navigator’s Tools worth 25 GP and 25 GP in coins.

```json
{
  "version_id": "b90cdb50-ec1f-4001-86cc-53483fb94dcb",
  "source_version": "5.2.1",
  "definition": {
    "name": "Deckhand",
    "abilities": ["strength", "dexterity", "wisdom"],
    "feat": "skilled",
    "skills": ["athletics", "perception"],
    "tool": "srd-5.2.1:content/items/navigators-tools/variant/standard",
    "items": [
      {"identity": "srd-5.2.1:content/items/navigators-tools/variant/standard", "quantity": 1}
    ],
    "gold": 25
  }
}
```

The GM supplies catalogue variant IDs. The server calculates the total in
copper pieces and rejects armor, Shields, Martial weapons and unlisted costs.
A successful request or exact replay returns 204. Reusing the UUID with a
changed definition returns 409. Use a fresh UUID for a revision or a customized
printed background. Existing characters keep the selected version.

Publication alone grants nothing. The isolated level-one feat fixture needs
a pending `background_choice` at version `5.2.1` with a server-supplied
`campaign.assignment` containing the score method, base scores matching the
build and any trusted rolls. The player chooses a package or 50 GP and a legal
score increase in the character action menu or through `/choices`. For example,
`/choose background/gm/b90cdb50-ec1f-4001-86cc-53483fb94dcb/a/210` previews
the package with +2 Strength and +1 Dexterity. Use `/cancel-choice` or
`/confirm-choice`. Skilled and Magic Initiate retain their existing linked
feat choices. Public character creation does not supply this fixture.

Rules adapted from SRD 5.2.1 pp. 19, 83 and 192–193 under CC BY 4.0.
See [attribution and adaptation notice](srd-5.2.1-conformance.md).

## Climbing and swimming

During the active character's encounter turn, the GM scene returns an opaque
movement revision. Declare the next ordinary five-foot step with
`POST /campaigns/{id}/rulings/movement-step`: `actor_id`, `location_id`,
`revision` from that scene, `mode` (`walk`, `climb` or `swim`), and
`check` (`not-required`, `required-unresolved` or `required-passed`).
Only the GM may confirm that a required check has already been successfully
adjudicated. This ruling neither rolls a check nor grants movement, and
unresolved checks block the next step. The scene's actor, encounter state
and movement revision must still match at declaration and action preview.

In the web GM form choose **Next movement step**; in the TUI use
`/gm movement climb required-passed` (or the appropriate mode and check),
review and confirm as for the other rulings. Preview the existing ordinary
movement action (TUI `/step`), which shows the source-bound total cost before
confirmation. A climb or swim without a matching Speed costs an extra foot
per foot, plus Difficult Terrain when present. A matching Speed equal to
walking Speed uses ordinary movement costs. The successful action consumes
the ruling by changing its encounter fingerprint and records its receipt
atomically. A subsequent step requires a fresh ruling, including a return
to ordinary walking (which clears the special-step constraint). Unequal special speed budgets, active flight, mount,
Prone combinations, and climbing/swimming along target-relative paths
remain unavailable in this bounded movement slice. Jumps and landing
geometry are not implemented here.

The same form supports a 10-foot [Acrobatic Movement](monk-and-unarmed-strike.md#acrobatic-movement-805)
crossing. Choose `acrobatic-wall` or `acrobatic-liquid` only when the Monk can
finish on safe ground. In the terminal, use `/gm movement acrobatic-wall
not-required` or `/gm movement acrobatic-liquid not-required` when the crossing
requires no check. After `/confirm-gm`, the player uses `/step` to review the
cost and `/confirm-step` or `/cancel-step` to decide.

### Enrolled walking travel party (T01)

From the owner GM scene, select the enrolled walking travel party and explicitly
choose the co-located characters that will travel together, including the actor
(up to twelve explicitly identified PCs within this fixture).
The trusted TUI exposes the same choices as numbered travellers in `/gm`;
`/gm party 1 2` reviews that exact roster, followed by `/confirm-gm`
or `/cancel-gm`. The owner can replace the roster (including selecting just
the actor), but a stale roster revision or moved member must be refreshed.
No character is inferred from proximity. Only the campaign owner's characters
may enroll; an absent character stays at their own location.

The supported walking fixture requires a source-derived normal Speed of 30 feet.
The current Speed is reduced by the persisted Exhaustion ledger; at half of
normal Speed or less, the entire enrolled roster travels only at Slow pace,
even on a good road. At higher current Speed the route's existing terrain and
road cap applies. Speed 0, absent or unsupported base Speed, active encounter,
pending fall, Prone, constraining conditions, flight, Wild Shape and live
transient Speed effects fail closed instead of changing the party's pace by
assumption. This does not add extended travel, vehicles, mounts, other party
types or sustained alternate Speed rules.

Existing solo #144 travel is unchanged for characters outside any roster.
Prepare the same Travel action and known route; the confirmation fingerprints
the explicit roster revision, every enrolled character's saved state, route,
departure and clock. It moves every enrolled PC, persists individual travel
time, advances the shared campaign clock once, updates the party position and
saves the receipt/history in one transaction. No additional player-facing
eligibility is granted; the party owner declaration is a GM ruling. A stale
member, roster or departure requires a new preview. Changing the action
selection or cancelling the GM review is inert. A lost action response can be
recovered with the existing action ID rather than paying for travel again.
SRD 5.2.1 pp. 12, 192; explicit roster and scoped fixture are Edda adaptations.
### Commune with Nature (isolated spell fixture)

The campaign owner can set a private scene ruling with
`PUT /campaigns/{campaign-id}/character/commune-nature`, supplying
`{"actor_id":"<owned character UUID>","ruling":{"profile":"commune-nature-v1","location_id":"<current location UUID>","terrain":"outdoors","facts":{...}}}`.
The terrain is exactly `outdoors` (3 miles/15,840 feet), `natural-underground`
(300 feet), or `constructed` (no facts). Fact categories are
`settlements`, `portals`, `creature`, `plant`, `mineral`, `beast`, and
`water`. Each present category must contain an array: an explicit empty
array means none within the ruled area, and absence of the category means
no authoritative knowledge. Each named place has a `text` and measured
`distance_feet`; the GM chooses at most one creature, additionally recording
its eligible `creature_type` and integer `cr` of at least 10. Each prevalent
kind is one `text` describing the GM-ruled most common kind in the area.
Constructed terrain requires an empty facts map.

No facts appear in the preview or either character's raw response, nor do
they enter public session history. Select exactly three categories (only
one prevalent kind) from the prepared spell on the shared web client, or
use `/spell commune-with-nature:settlements,creature,water slot=5` in the
terminal, then choose self and confirm. The Ritual variant prefixes the
choice with `ritual-` and omits the slot. Normal casting takes one minute,
ritual casting eleven, outside encounters. Only the authenticated saved
receipt gives the selected facts. A changed location or ruling invalidates
the previous preview. This is a bounded isolated fixture, not public class
admission.

### Legend Lore (isolated caster fixture)

The campaign owner can set the private subjects with
`PUT /campaigns/{campaign-id}/character/legend-lore`:
`{"actor_id":"<owned caster UUID>","ruling":{"profile":"legend-lore-v1","location_id":"<current location UUID>","subjects":[{"id":"<subject UUID>","subject":"Bronze crown","kind":"object","prior":"It last belonged to a queen","famous":true,"summary":"The accurate GM-ruled lore appropriate to that already-known context"}]}}`.
A subject is a player-known name or description of a person, place or object.
The GM explicitly supplies fame and a brief, accurate summary for famous
subjects; it can be figurative. Prior knowledge is a GM-authorized fact already
known to this character, not an inferred memory. More detailed prior knowledge
allows the GM to supply a more precise summary. For an unfamous subject set
`famous:false` and use an empty summary. The spell then fails with sad
trombone notes, still spending its slot and consumed incense.

The caster selects one of the ruled names in the shared spell options, or uses
`/spell legend-lore:subject-<subject UUID> slot=5` in the terminal. Bare
`/spell legend-lore` shows the authorized names and exact choice syntax.
Confirm self after reviewing the 10-minute casting and the costs. The existing
class source and slot tables govern eligibility. Incense worth at least
250 GP is consumed. Four individually recorded ivory-strip items each worth
at least 50 GP are retained; a bundle priced as one unit does not qualify.
No private summary or fame appears in the preview, raw character response,
or public session history. Only the authenticated saved receipt discloses
the selected result. No public class admission is changed.

### Identify (owned object fixture)

The campaign owner can set the trusted continuous-touch ruling with
`PUT /campaigns/{campaign-id}/character/identify-touch`:
`{"actor_id":"<owned caster UUID>","ruling":{"profile":"identify-touch-v1","location_id":"<current location UUID>","items":[{"item_id":"<owned item UUID>","touch_seconds":660,"continuous":true}]}}`.
This is an explicit authority that the caster can touch the object for the
whole casting, not an inference from being in the same room. Normal casting
takes 60 seconds and a Ritual 660 seconds. The source requires an owned
pearl recorded as worth at least 100 GP; it is retained.

The object adapter reads the real source-linked owned item: the Wands of
Magic Missiles and Magic Detection, four existing attunement-required
items, source-identified mundane objects, and live Goodberries created by
the spell. It reads active object-bound Light, Continual Flame, Magic
Weapon, and Shillelagh from their saved effect owners. Other magic item
variants, malformed state, class-feature-bound objects and unknown source
items remain unavailable: no guessed properties, charge count or source
effect. Wands report their actual charges at casting completion, after the
existing dawn recharge owner when applicable.
Knowing an effect does not grant a new activation, item or character.

Select Identify normally or as a Ritual and the known object in the shared
web action panel. In the terminal use `/spell identify slot=1` or
`/spell identify:ritual`, then select the numbered target and confirm.
The preview names only known objects and costs; the authenticated private
receipt reports magic properties, Attunement, actual charges, ongoing
spells and creating spell. Public history contains no such findings.

### Contact Other Plane (ordinary isolated Wizard/Warlock source)

The campaign owner can authorize the other-planar entity and its true
answers at `PUT /campaigns/{campaign-id}/character/contact-plane`:
`{"actor_id":"<owned caster UUID>","ruling":{"profile":"contact-plane-v1","entity_id":"<entity UUID>","entity_kind":"long-dead-sage","other_plane":true,"questions":[{"id":"<question UUID>","question":"Is the gate open?","answer":"Yes"}]}}`.
Entity kind may be `demigod`, `long-dead-sage`, or
`knowledgeable-entity`. A GM-authorized answer is one word; an explicitly
`misleading_word:true` ruling permits a short phrase when one word would
mislead. No answer is guessed or shown before confirmation.

Use the ordinary prepared spell and a qualifying slot, or its Ritual
variant. Cast time is one or eleven minutes respectively; the caster then
makes the real DC 15 Intelligence saving throw. Success opens exactly one
minute of campaign time and a maximum of five confirmed questions. Select
an authorized question using the shared spell options, or use
`/spell contact-other-plane:ask-<question UUID>` and select self. Bare
`/spell contact-other-plane` lists live question commands. Asking spends no
slot or action. The caster can dismiss the active contact with no action
while not Incapacitated. A changed GM answer invalidates an outstanding preview;
the same entity and active cast remain required. Unknown or exhausted
questions do not disclose any answer. Failed saves roll six d6 Psychic
damage and apply a source-bound Incapacitated instance. Only that actor's
actual completed Long Rest or a real Greater Restoration resolution on
that recipient ends it; other sources remain. A Short Rest does not end
it. Optional failed-save features without a supported resume contract
remain unavailable in this fixture; no broad Contact Patron free-cast or
automatic-success admission is added. Only private authenticated receipts
contain the question and answer.


### Exact scaled enrolled travel (T02)

For an explicitly enrolled walking party, the GM may declare a connection as
one exact printed travel scale rather than an ordinary route segment. The
pinned SRD 5.2.1 p. 12 table states distinct distances per minute, hour and
day; do not derive one by multiplying another:

| Pace | One minute | One hour | One travel day |
| --- | ---: | ---: | ---: |
| Fast | 400 feet | 4 miles | 30 miles |
| Normal | 300 feet | 3 miles | 24 miles |
| Slow | 200 feet | 2 miles | 18 miles |

A travel day spends eight travel hours (p. 192); this owner accepts only the
exact distance for its selected scale and pace, not extrapolated partial
units or a segment crossing a campaign-day boundary. Existing road and
terrain caps, every enrolled member's Speed and the eight-hour limit remain
enforced. T03 will own extended travel and day-splitting later.

Choose **Route scale** and optionally one public departure pace check in the
GM route form. In the TUI use
`/gm route-scale NUMBER FEET TERRAIN road|no-road minute|hour|day [perception|survival|stealth DC]`
and confirm the ruling. This is separate from legacy forest navigation/search
rulings. A route may have a single declared check, not both. The declaration
binds the route facts, expected departure, clock and roster through the
existing confirmation fingerprint.

Use **Enrolled scaled travel** in the owner character panel, not the ordinary
up-to-one-hour Travel menu. The TUI uses `/travel scaled:fast` (or
`scaled:normal`, `scaled:slow`) and the offered destination number, then
the same `/confirm-travel` or `/cancel-travel`. The route's choice labels
state exact scale, duration, ability, skill and public DC. Preparation does
not roll; the actual one declared departure check is resolved only inside
the confirmed journey, with the shared check resolver and current effect
sources. Fast disadvantages all three named checks, Normal disadvantages
Stealth only and Slow advantages Perception/Survival only. Other advantages
and disadvantages combine under the existing one/two-d20 rule, never stack
extra dice. No unrelated check before or after inherits pace; no ongoing
check or hidden DC is inferred. Receipt, movement, clock and individual
travel ledgers commit together, with replay by the same action ID.

### Extended travel by an enrolled walking party (T03)

Use **Extended Travel** in the owner character panel, or
`/travel extended:normal` (also `extended:fast` or `extended:slow`) with a
known ordinary route of at most one hour. This explicit choice confirms the
risk of Exhaustion. The ordinary and full-day scaled paths keep their
existing eight-hour admission limits; no solo character or unenrolled
absentee gains a new Extended Travel action.

Each enrolled member's actual travelled seconds are recorded separately
against the campaign calendar, not merely campaign time since morning. The
first eight completed travel hours require no Extended Travel save. When
the individual's ninth hour finishes, roll a Constitution save at DC 11;
the tenth at DC 12, and each later completed extra hour raises the DC by one
(PDF p. 192). A partial hour never rolls early. Failure calls the existing
source-bound Exhaustion owner and adds exactly one level; success adds none.
The save uses the individual's real sheet, conditions, and supported live
modifiers at the boundary; pace effects affect ability checks, not this save.

A segment that crosses midnight is split across the actual two calendar
days. A completed extra hour at midnight belongs to the day it finished;
the next day's elapsed travel starts from zero. Prior day totals and the
individual saving throw receipts are archived, so changing pace, splitting a
journey, reloading or retrying a confirmation cannot duplicate a save.
Movement, elapsed campaign time, all individual travel ledgers, Exhaustion,
and the action receipt commit atomically. The public action history displays
only the actor's own save; the owner can inspect that selected character's
private ledger in the Extended Travel control or trusted TUI `/gm` scene
(use `/as NAME /gm` for another owned character). Other enrolled characters'
rolls, outcomes and IDs are not repeated in the actor's public receipt.

If a possible failure would require a mid-route pace change or stop, the
whole unsupported route is unavailable before rolling: choose a safe Slow
pace or a shorter declared segment with an actual endpoint. A creature that
could reach Speed 0/death from this save likewise requires an interruption
owner. No intermediate position, landing or split encounter is invented.
This scoped fixture doesn't extend full-day routes, vehicles, mounts or
other nonordinary movement. SRD5.2.1 p.192, with private ledger and
explicit confirmation ownership as Edda adaptations.

### Sustained high-Speed special movement (T04)

The GM may explicitly declare a known **Special movement** route with a
positive distance, terrain, road fact and one to eight whole travel hours.
In the trusted TUI, `/gm route-special NUMBER FEET TERRAIN road|no-road HOURS`
reviews that declaration. No ruling can assert a Speed, immunity or flight.
Use the separate owner **Special movement travel** control or
`/travel special:fast|special:normal|special:slow` with the destination number.

The qualified source is a paid, active Riding Horse Wild Shape on every
enrolled traveller. The pinned form's 60-foot walking Speed comes from the
actual Druid transformation, not a mounted ride, Dash, one movement
action or temporary assumed boost. Its source revision and the
half-Druid-level duration must remain valid through the whole declared leg.
Current Speed includes the actual Exhaustion reduction. Every enrolled
member must have the same supported sustained high Speed; an ordinary
walker cannot borrow another member's movement. An expired source or
unqualified different speed requires a shorter declared route or a new
actual source, not invented intermediate travel.

SRD 5.2.1 p. 192 uses the normal rate of Speed divided by ten in miles per
hour. For the explicitly declared number of hours, preserve the resulting
normal distance exactly. Fast and Slow multiply that travel-day amount by
four-thirds and two-thirds respectively, rounding down in miles only.
At Speed 60, the normal rate is 6 mph and an eight-hour leg covers 48 miles
(Normal), 64 (Fast) or 32 (Slow). At Speed 55 the normal rate is 5.5 mph,
and eight-hour Fast/Slow distances floor to 58 and 29 miles. No minute
rate or partial route is extrapolated from these daily fractions. One complete
special movement block uses an unused calendar-day travel ledger; splitting
and rounding the same day twice is unavailable.

Road and terrain caps still apply. A real, source-bound Freedom of Movement
casting (p. 134) lets a traveller move without the effect of Difficult
Terrain during its one-hour duration. The p. 192 special movement exception
can lift the terrain cap only if each member's actual effect covers the
entire leg. A partial duration, other unsupported movement, or no such
effect retains the ordinary cap. This does not infer actual flight, mount
travel, special terrain hazards, or additional daily travel. Special legs
remain within each member's eight travel hours and one calendar day; the
separate Extended Travel route owner does not extend these legs.

Preview is inert; confirmation fingerprints the source, current member
state, route and arrival clock. Individual ledgers, shared clock and group
location commit exactly once with the receipt. Source expiry before arrival
fails closed without recalculating a guessed intermediate path.

## Private hearing contacts and Vicious Mockery

A GM can record that one active character hears a living creature in their exact current scene. Unlike an ordinary scene ruling, this fact does **not** identify the creature in campaign history. It is a listener-scoped, current observation, not a general target permission. Vicious Mockery can consume a current heard-only contact for a separately known encounter foe whose turns are tracked (#1645). An unknown or non-encounter creature is not offered by the spell because the private target's next attack and turn ending cannot otherwise be resolved. Its actual Wisdom save, damage and next-attack rider resolve normally, while the cast's public receipt omits the target's identity, the private token and private damage details. Pending private encounter state is restored separately from public history.

- `POST /campaigns/{id}/rulings/hearing` (campaign owner) takes `listener_id`, `location_id`, `npc_id`, `distance_feet` (0–60), and explicit `clear_sound_path: true`. The listener must belong to the owner and both living actors must currently occupy that scene. In an encounter its exact declared distance and cover must agree; Total Cover is unsupported. No NPC identity or name is returned. Exact duplicate delivery returns the same random contact token.
- `GET /campaigns/{id}/character/hearing-contacts?listener_id={actor}` returns only that actor's current contact tokens, generic labels and ruled distances, with `Cache-Control: no-store`. It does not return a target NPC identifier. The trusted terminal's `/gm hearing` reads the same projection for its selected actor. The owner-only web GM panel has a separate Private hearing contacts section; declarations show a generic review before confirmation and can be canceled or revoked.
- `DELETE /campaigns/{id}/rulings/hearing/{token}?listener_id={actor}` revokes only that listener's token. Changed campaign, actor, target or active encounter revisions invalidate the previous token; a GM must re-declare the current fact. Deafened or Unconscious listeners see no contacts.

The record is private and no model/player intent writes it. Only Vicious Mockery consumes the token; ordinary target enumeration and other spell permissions are unchanged.

## Warlock Contact Patron (level 9)

The owner can specify an actor's private patron identity via `patron_id` in the Contact Other Plane ruling. It must match the authorized `entity_id` to use `/spell contact-other-plane:patron`; this completes a one-minute cast, automatically succeeds on the save, and spends one Contact Patron use (not a Pact Magic slot). Ordinary casts still roll the save. A completed Long Rest restores the special use. The spell remains prepared from the class feature independently of chosen spell capacity.

## Speak with Dead

Preview Speak with Dead to get its form, or use `/gm scene speak-with-dead` in the terminal. Choose the corpse, say whether it still has a mouth and which language it knew, and write up to five questions, each with a brief answer. A question with no answer is one the corpse can't answer. The player asks those questions one at a time once the spell is cast.

`PUT /character/speak-with-dead` does the same without a form: it privately authorizes a known, recorded corpse for the eligible caster. Use a corpse ID and recorded death time, mouth and death creature type, languages known in life, and GM-authored intelligible questions. Lifetime knowledge permits brief, cryptic or repetitive responses (untruthful only when antagonistic/recognized as enemy); unknown post-death or future facts return no knowledge. A real cast spends a slot and targets known remains within 10 feet; ten days between targetings are enforced on the corpse across casters. Ask up to five questions in ten minutes via `/spell speak-with-dead:dead-ask-<uuid>`. The effect never revives or returns a soul. Dismiss with `/spell speak-with-dead:dead-dismiss`.

A Warlock of own class level 7 or higher can explicitly choose **Whispers of the Grave**. Use `/spell speak-with-dead:whispers` (no slot parameter). It uses the same recorded corpse and lifetime question owner, including all components and the ten-day targeting rule; it does not prepare a Pact Magic spell or grant any undead control.

## Deep-water continuous swimming (SRD 5.2.1 p.195)

Declare a single out-of-combat swimming interval in the current scene via
**Declared swimming hour** or `/gm swim-hour DEPTH not-required|required-unresolved|required-passed air`.
The GM must know the depth, explicitly adjudicate continuous swimming and
breathing throughout the hour, and resolve any required water movement check.
A ruling alone neither advances time nor rolls. A changed scene or clock
requires a fresh ruling. Use **Swimming hour** or `/swim-hour`, then
`/confirm-swim-hour` (or cancel) to resolve exactly one hour and advance the
campaign clock atomically with its receipt. At 100 feet or less no deep-water
save is due. Beyond 100 feet a DC 10 Constitution saving throw is required
unless the actor's actual projected Swim Speed covers the entire interval.
Failure grants one Exhaustion level from the existing Exhaustion owner.
Roving and Gift of the Depths must be actually projected; Freedom of
Movement must be live throughout the hour. A partial or expired effect does
not exempt the hour. The actor's source-linked receipt and prior intervals are
private and available from the owner scene; public history records only that
a declared hour completed. This narrow fixture does not infer depth, distance,
underwater geometry, breathing capacity, a movement check result, combat
swimming, other hazards, or potentially lethal rescue/interruptions.

### High-altitude residence and travel (SRD 5.2.1 p.195)

Record **Current altitude residence** (or `/gm altitude FEET native|not-native`)
for every explicitly enrolled traveller at their actual location. Native status
is a GM-authorized fact, never inferred from species or location. This ruling
starts at the current campaign clock; repeating identical uninterrupted facts
retains its source and start. It cannot backdate acclimation. A movement to a
different location invalidates residence unless an actual confirmed route has
certified the same elevation across the whole leg and both endpoints.

Declare an ordinary route with known elevation throughout (or
`/gm route-altitude NUMBER FEET TERRAIN road|no-road ELEVATION`). No elevation
is inferred from terrain names. At 10,000 feet and higher, unacclimated travel
charges two hours against the daily travel limit for each actual hour; below
10,000 feet the normal rate applies. After 30 actual days at that elevation
the charge returns to normal, except above 20,000 feet where the traveller
must also be native to the elevation. The wall clock always advances only by
the actual route duration. Each traveller's ledger and weighted Extended
Travel boundaries are independent, and absent characters remain behind.
Known altitude cannot be bypassed by omitting the route's elevation.

This scoped fixture admits ordinary same-elevation routes with matching
residence declarations and current-position proof, not unknown elevation
changes, scaled/special altitude travel, or inferred native status. Split a
leg at an acclimation boundary or where two additional effective hours would
require multiple in-transit saves and possible interruption. Use the ordinary
travel preview or Extended Travel for a qualifying extra-hour boundary.
The owner scene reports complete residence days and acclimation, and the
owner's private travel record shows actual minutes and weighted charge.

## Glibness

A qualified Bard or Warlock Mystic Arcanum grants one hour of Glibness to its own caster. Immediately after the caster's actual confirmed Charisma check, choose `/spell glibness:glibness-replace` or `/spell glibness:glibness-keep`; replacement changes only the kept rolled number to 15, retaining its original dice and all modifiers, and takes no action or slot. No decision is forced. The truth-magic effect remains unqualified.

Instant Summons marks: `PUT /character/instant-summons` is the owner-only source for continuous touch of separate, individually recorded sapphires and exact longest dimensions of the caster's known source-weighed objects. A valid spell (one minute or eleven as a Ritual) binds a unique unused 1,000+ GP sapphire to an object no heavier than 10 pounds or longer than 6 feet; both rows retain private source mark IDs and the gem remains physical, though it cannot mark again. The mark has no scheduled expiry. Recall remains unavailable. The carried-object branch is described below.

### Burning creature hazard (SRD 5.2.1 pp.12, 178)

The existing spell owner can ignite a known, flammable, unattended object.
On the acting character's own encounter turn, use **Caught fire from known
object** (or `/gm burning NUMBER caught ground|no-ground`) only when the GM
has actually adjudicated that the creature caught fire through contact with
a currently burning object. Only known visible objects with a confirmed
ignition cast are offered. This records one creature hazard; it rolls no
damage until that creature's next actual turn start. Each subsequent start
deals 1d4 Fire damage through the shared HP, Resistance, Concentration and
zero-HP owner; retries and other actions on that turn do not repeat it.

The GM can certify safe ground at the current position with **Ground for
extinguishing** (or `/gm burning-ground`). A changed position, turn, or
unsupported mounted or flying state needs a fresh ground ruling. **Extinguish
Burning** (or `/extinguish-burning`, then confirm or cancel) spends one
Action to drop Prone and roll. It ends only this creature's burning hazard,
not the separate object flame, spell effects such as Searing Smite, or other
damage sources. Normal standing costs still apply. No generic Fire damage
implies ignition. This narrow fixture does not infer contact, hidden geometry,
dousing, submersion, suffocation of flames, or unsupported object/NPC turn
ownership. The original object/cast provenance stays private.

### Suffocation, non-water airless exposure (SRD 5.2.1 pp.12, 189)

On the acting character's own encounter turn, choose **Air and suffocation
exposure** (or `/gm air airless-nonwater|choking|breathing`). The GM must
adjudicate an actual non-water lack of breathable air or actual choking,
not infer either from terrain or damage. Holding breath lasts
`max(30, (1 + actual Constitution modifier) × 60)` seconds beginning at
the current campaign clock. Repetition retains the existing exposure's
start; choking begins the turn-end penalty immediately and cannot reset
to a new breath hold without actual resumed breathing.

Ordinary **End turn** previews the remaining breath or the one additional
Exhaustion level due at the character's own turn end. The encounter's
existing six-second complete-round clock owns the elapsed time; one
source-linked receipt is committed at each actual own turn end. Level six
uses the existing Exhaustion death owner, closes the encounter and ends
Concentration without inventing damage. A declaration of actual resumed
breathing removes all and only the currently held suffocation levels,
preserving independent Exhaustion. In an active encounter with such levels,
the scoped fixture requires a known ordinary own-turn movement account to
restore Speed. Any movement already paid remains spent; it never refunds
movement or reconstructs prior ambiguous Dash or special movement costs. A completed encounter with unresolved exposure needs GM
adjudication before ordinary non-encounter actions. Underwater respiration,
changing forms, ambiguous location/air changes and unsupported time/budget
states are not inferred. The owner scene displays the actual remaining
breath; raw source state is private.

### Known flame exposure and whole-scene precipitation (SRD 5.2.1, p. 195)

The campaign owner can classify an explicitly known, currently burning
ordinary object as open or protected, after the server has verified its own
completed target-specific ignition receipt. The ruling is tied to the actual
object profile, location, previous ignition and current scene revision. A
later ignition during heavy rain must have that same valid classification;
an open flame cannot persist and an unresolved flame is unavailable. No
flame is inferred from a room name, weather name or narrated fire.

Once all ordinary flame exposure facts are resolved, the owner may explicitly
adjudicate heavy rain throughout the current known location. Rain extinguishes
classified open ordinary flames atomically; protected ordinary flames and
separate magical flames remain. Heavy snow does not extinguish flames. The
scene is lightly obscured (existing heavier obscurement takes precedence),
and all Wisdom (Perception) checks have Disadvantage there, including
non-sight checks; independent Advantage cancels it normally. Clearing heavy
precipitation does not reignite flames. Unclassified or hidden burning
objects and unresolved creature-fire exposure prevent adjudicating rain
without disclosing those sources. This does not infer an outdoor weather
system, storm duration, open/protected creature fire, or unknown geometry.

Web: GM rulings → Known flame exposure / Whole-scene precipitation.
TUI: /gm, /gm flame NUMBER open|protected, /gm weather
clear|heavy-rain|heavy-snow whole-scene, then /confirm-gm or /cancel-gm.

### Detect Thoughts: private surface reading

The GM may authorize one current thought for an entitled caster in the current
scene with `PUT /campaigns/{id}/character/surface-thought`:

```json
{
  "actor_id": "<caster UUID>",
  "ruling": {"target_id": "<known living creature UUID>", "text": "The red pennant is the signal."}
}
```

The server stamps the scene and current campaign second. Refresh the ruling
when that second or the thought changes; it never falls back to earlier
text. The creature must have its own language or telepathy ruling. The
spell offers visible creatures within 30 feet and, while that exact casting
is still active, creatures that its own Sense Thoughts actually found.
Previously sensed targets that are no longer visible appear only by an
opaque contact. Sense itself still gives no names, directions or thoughts.

Choose **Read a current surface thought** when casting (in the TUI,
`/spell detect-thoughts:read slot=2 1`) or **Read a current surface thought
while concentrating** for a Magic action without a slot
(`/spell detect-thoughts:read-again 1`). Only confirmed private receipts
contain the text. It is not part of the character response, preview, or
session history. Deeper probing is not enabled.

### Message: private recipient and reply

An entitled Ranger using Druidic Warrior can send Message to a known,
GM-controlled creature. The GM first declares the current recipient and path
using `PUT /campaigns/{id}/character/spell-message` with `mode: "path"`,
`actor_id` (the Ranger), and a `path` object:

```json
{"recipient_id":"<known NPC UUID>","distance_feet":120,"magical_silence":false,"barrier":"metal","barrier_inches":11,"familiar":true,"known_beyond":true}
```

The caster stages their own text using the same route with `mode: "draft"`,
`actor_id`, and `text`. Neither text nor hidden path facts appear in preview.
Choose **Message** on the sheet or `/spell message 1` in the terminal, then
confirm. Replacing the path requires a fresh draft. The cast uses a Magic
action and the usual Somatic and unpriced Material components, not a Verbal
component or a spell slot.

The GM controls this fixture's sole recipient. For actual delivery and its
optional response, use `mode: "received"` or `mode: "reply"` with the
same caster `actor_id`, exact `recipient_id`, and `cast_id` from confirmation;
a reply also requires `text`. A new reply is refused at or after the sixth
campaign second, and another recipient cannot access or answer the message.
No reply is generated. The caster can read an explicitly committed answer
with **Read the private reply receipt** or `/spell message:read-reply 1`;
retrieval spends no game action. While not Incapacitated, the caster can
**Dismiss the current Message** without an action; an undelivered reply
then becomes unavailable. Neither whisper appears in public history.

### Words of Creation: pair distance

A GM can declare the current distance between two distinct known creatures for
an entitled level-20 Bard with
`PUT /campaigns/{id}/character/words-of-creation-pair`:

```json
{
  "actor_id": "<Bard UUID>",
  "ruling": {"first_id": "<creature UUID>", "second_id": "<creature UUID>", "feet": 10}
}
```

The declaration is specific to the Bard, current scene, campaign second, and
current encounter snapshot if any. Both creatures must still be eligible for
the base Power Word and both visible and within 60 feet of the Bard. If the
declared distance is 10 feet or less, the preview names the optional pair;
either spell keeps its usual one action and one slot. A target can still be
selected alone. Power Word Heal uses its existing eligible player characters
and does not add another player character to a running encounter. Its
separate stand-with-Reaction mode remains single-target.

### Arcanist’s Magic Aura: touch and duration

For an entitled Wizard, the GM may declare actual touch of one known target
with `PUT /campaigns/{id}/character/magic-aura-touch`:

```json
{"actor_id":"<Wizard UUID>","ruling":{"target_id":"<known target UUID>","kind":"object","touch":true}}
```

Use `kind: "creature"` for a willing creature. An object must have its
existing world-object ruling and be neither worn nor carried. The touch
authorization applies to the current caster, scene and campaign second; range
alone does not authorize touch. The Wizard confirms the spell through the
ordinary spell preview. In the TUI use `/spell arcanists-magic-aura slot=2 1`
for a creature, or add the exact object choice after the spell ID, for example
`/spell arcanists-magic-aura:appear-transmutation slot=2 1`.

The cast records the appropriate illusion source for 24 hours. Only the
same caster affecting the same target on 30 consecutive campaign days makes
it last until dispelled. Same-day recasts do not advance the count, and a
skipped day resets it. The preview can report the caster’s own previous
effect active, expired, or lasting until dispelled. False Aura changes only
[Detect Magic’s](detect-magic.md) apparent result for a known object; the Mask
creature-type reader is separate.

### Slippery ice step (SRD 5.2.1, p. 195)

For the ordinary grounded two-actor encounter, the owner can explicitly
adjudicate the next five-foot movement as entering ice from dry ground.
The ruling identifies the exact current actor, encounter, location and
movement action (step, approach or retreat), not a guessed map coordinate.
Once entered, every later movement must be explicitly ruled as staying,
leaving, entering again or staying outside. Where the step is on or enters
ice it costs Difficult Terrain, once even when another terrain cause
overlaps. A leaving step is charged for the ice traversed from its
confirmed occupied space. Prone crawling retains its separate movement cost.

The actual paid step entering ice for the first time during a turn calls for
a DC 10 Dexterity saving throw; failure applies Prone. Further entry in the
same turn does not duplicate it. A later own turn beginning on confirmed
ice independently requires the save, whether or not the creature is already
Prone. Outcomes and occupancy commit with the existing encounter and action
receipt, and replay never rerolls. A preview or unspent step cannot advance
occupancy. This fixture does not infer ice from weather or identify hidden
paths. Flight, teleportation, mounts, dragged movement and other unsupported
position changes cannot silently change the tracked player's occupancy; no
thin ice thickness, load, breakage, or general occupancy map is claimed.

Web: GM rulings → Slippery ice step, choose exact movement and transition,
review and confirm the ruling, then separately preview and confirm movement.
TUI: /gm ice enter|stay|leave|outside step|approach|retreat,
/confirm-gm, then the corresponding movement action.

### Complete tracked food day (SRD 5.2.1, p. 185)

To record measured intake for a new Human Acolyte Cleric, choose **Crunch**
during Web campaign creation. On character confirmation, set
**Human size (optional)** to **Small** or **Medium** before selecting **Begin
adventure**. **Leave unspecified** does not assign a size or enable measured
hydration for that character. Terminal campaign setup does not offer this
size choice. Setting a size does not start tracking or provide food, water,
or equipment.

One explicitly tracked living Small or Medium player actor in a known
scene outside encounters can settle the current actual campaign day. The
GM declares all food eaten for that day and stable size, then reviews and
confirms. A carried day-ration can come from a completed equipment-pack
unpack whose receipt names the generated stack and owner, or from a listed
ordinary market purchase of Rations whose receipt names the exact owned
item. Both appear in the same settlement choices. The owner chooses none,
quarter, half, three quarters or a full day package. A partial package
must explicitly discard the remainder; exactly one owned package is
consumed, without deriving edible weight from gross carrying weight.
Merely named, unverified, foraged or inaccessible items are not eligible
for this settlement.

The day closes at the next actual midnight. A positive amount below half
requires a DC 10 Constitution saving throw; exactly half needs no save.
No food on the first four consecutive days needs no save or gain. The
fifth and every subsequent zero-food day gain one Exhaustion level, and
any positive food resets the consecutive-zero count. Each malnutrition
level is non-removable until the creature eats the full required daily
amount. A full day package unlocks only those source levels; it does
not itself remove them. An actual completed Long Rest or other existing
qualified recovery event may then remove one normally.

The private history, actual item consumption, save/Exhaustion, immutable
owner proof, and clock commit in one transaction. Resending the exact
same declaration returns the saved private receipt. A tracked day cannot
be skipped by any calendar writer, including an ordinary action that
would cross midnight; settle the day's actual food first. Ordinary in-day
actions and untracked campaigns are unaffected. Unresolved clocks,
ambiguous other tracked actors, unsupported size changes and encounter
time are not guessed. This bounded owner does not infer food for absent
creatures, automatically consume provisions, simulate fractional remnant
inventory, or authorize prior-day backfills. Explicit history/clock reset
is not supported for an active tracked food chronology.

Web: GM rulings → Daily food and water settlement. TUI: /gm food 0,
/gm food 1|2|3 NUMBER discard, or /gm food 4 NUMBER; then /confirm-gm
or /cancel-gm. Refresh /gm for the last private receipt.

### Record completed water intake with a Waterskin

The campaign owner may choose a carried Waterskin from a verified pack
unpack or a verified ordinary market purchase in the same daily-intake
form. Record only drinking that already happened at the actor's current
location: name the known potable source there, enter the measured pints
available for this drinking, and record each fully drunk fill (1–4 pints).
The Waterskin must have started and ended empty. Confirming closes the
actual day without consuming the Waterskin. Resending the same declaration
returns the private receipt without recording the intake again.

Web: GM rulings → Daily food and water settlement. TUI: refresh `/gm`
to see the numbered Waterskins. For example, if no food is tracked,
`/gm water skip 8 1 spring 8 4,4 empty` records two fully drunk
four-pint fills using Waterskin 1; then use `/confirm-gm` or `/cancel-gm`.
If both food and water are tracked, settle both together. This records
completed intake only, not stored water, source stock, ongoing potable
access, or environmental exposure.

### Sending: known contact and private reply

An entitled Wizard can use `PUT /campaigns/{id}/character/spell-sending`
to stage a contact, then a draft. The campaign owner supplies the trusted
contact, including whether the recipient is on the same plane and would
recognize the Wizard. For a creature the Wizard met, use:

```json
{"actor_id":"<Wizard UUID>","mode":"contact","contact":{"recipient_id":"<known NPC UUID>","met":true,"same_plane":true,"recognizes_sender":true}}
```

For a described creature set `met: false` and name a known NPC in
`firsthand_witness_id`, with `witness_met: true` and
`witness_described: true`. This records the GM's adjudication that the witness
met the creature and described it to this Wizard. A draft uses
`{"actor_id":"<Wizard UUID>","mode":"draft","text":"Up to 25 words."}`.
The ordinary spell preview and confirm (or `/spell sending slot=3 1`) commits
one cast. Distance, shared language, visibility, and physical barriers don't
gate Sending. An explicit different-plane contact rolls one d20: on a 1 the
paid cast does not deliver, and only the caster’s private receipt reports the
failure. Same-plane contact never makes this roll.

The GM, acting as the exact NPC recipient, may read with `mode: "received"`
and the cast and recipient UUIDs. That receipt names the sender only if the
recipient recognizes them. To reply immediately, use the same IDs and
`mode: "reply"` with explicit `text`. An intervening confirmed action or
elapsed campaign second closes the reply window. No reply is generated on the
NPC's behalf. The same recipient can use `mode: "block"` with the exact cast
and recipient IDs immediately upon successful delivery. This blocks Sending
from that caster to that recipient for exactly eight hours. A repeated block
request for the same delivery never restarts the clock. The block is not
shown in preview; if a subsequent cast is confirmed while blocked, it still
spends its slot and privately reports that the sender is blocked. It does not
deliver or roll for a different-plane failure. The Wizard uses the spell's **Read the private reply** option or
`/spell sending:read-reply 1`; reading spends no action or slot. Neither text
appears in public history or the public character record.
### Magic Mouth: observed triggers

A Magic Mouth implant can replay its existing spoken words after a confirmed
event. When authoring the original declaration, include
`"playback":{"spoken_volume":"a low speaking voice","mouth_like":true}`
to record the GM-attested volume and whether the object has a mouth-like
feature. Playback retains the original caster’s voice and this exact volume.
Older implants without these facts stay unavailable for playback.

When the actual visual or audible event occurs, the GM can stage it with
`PUT /campaigns/{id}/character/magic-mouth-trigger`:

```json
{"actor_id":"<caster and current object holder UUID>","observation":{"event_id":"<unique occurrence UUID>","cast_id":"<implant action UUID>","object_id":"<marked item UUID>","sense":"audible","object_distance_feet":30,"perceived_from_object":true,"matches_trigger":true,"witness_heard":true}}
```

Distance is from the **marked object**, not the caster. The GM attests that
the event actually occurred, was perceptible from the object in the stated
sense, and matched the implant’s existing trigger text. That text isn’t run as
an instruction or used to invent an event. An observation is scoped to the
current scene, campaign second and turn. The same occurrence cannot retrigger
the same implant. An unmatched, out-of-range, or stale event leaves it intact.

To record playback, select **Resolve an observed trigger** in the spell menu
or use `/spell magic-mouth:observe-trigger 1`. This spends no action, slot,
material, or campaign time. If the witness heard it, their private receipt
records the original words, volume, voice and position. No audio is generated.
A one-shot implant ends after recitation even when nobody hears it. Repeatable
implants remain available for distinct qualifying events. Public action history
never contains the spoken message or the trigger details.
### Conjure Minor Elementals: ground in the Emanation

For the isolated Druid or Wizard cast, set `ground_path: true` on a known
foe’s existing trusted encounter space ruling only when an unobstructed
ground-level route between that foe and the caster is confirmed. The existing
exact distance is still required. The movement owner charges one extra foot
per foot walked inside the caster’s 15-foot Emanation, including just the
inside portion of a step crossing the boundary. Overlapping Difficult Terrain
does not charge twice. The caster and allies are unaffected, as are creatures
under Freedom of Movement and paths that are airborne or unknown. Movement
without a resolved path is not interpreted as ground movement.

This uses the actual caster’s live Concentration and ends on its loss or at
its ten-minute expiry. It does not change the extra damage or slot scaling.
### Private Sanctum: known scene cube

For an entitled Wizard, the GM can stage a known cube through
`PUT /campaigns/{id}/character/private-sanctum`:

```json
{"actor_id":"<Wizard UUID>","placement":{"location_id":"<current location UUID>","point_id":"<stable known point UUID>","minimum_corner_feet":[0,0,0],"cube_side_feet":100,"distance_feet":120,"known_point":true,"clear_path":true}}
```

The axes are the scene frame; the minimum corner is both an actual point on
the cube boundary and the point whose range the GM confirms. Each side
extends in the positive direction on its axis. A cube side is 5–100 feet before expansion. Confirmation uses ten minutes and one level-4 or higher slot,
with Verbal, Somatic and the unpriced, retained lead component or its valid
substitute. It fixes the cube to that scene for 24 hours from cast completion. Select
**Expand the cube** when paying a higher slot to add exactly 100 feet to
each side per slot level above four. The base size is retained without
this option. A 100-foot base therefore expands to 300 feet with a paid
level-6 slot.

Casts completed on 365 consecutive campaign dates at the same site and
on the same cube footprint make that ward last until dispelled. Two casts
on the same date count once; skipping a date starts a new streak. A different
footprint at the same point has its own independent record and cannot borrow
days or replace a permanent ward.

Choose **Review your ward** or use `/spell private-sanctum:ward-status 1`
to check the most recently placed footprint at the selected point without spending
campaign time or a slot. The geometry is private to the authorized record;
creature membership and blocking properties remain separate contracts.

### Programmed Illusion: script and observed performance

Use the authenticated `PUT /campaigns/{id}/character/programmed-illusion`
with the caster’s `actor_id` and a `declaration` to authorize a known
unobstructed scene cube and one fixed script:

```json
{"actor_id":"<caster UUID>","declaration":{"site":{"location_id":"<current scene>","point_id":"<known origin>","minimum_corner_feet":[0,0,0],"side_feet":30},"known_point":true,"clear_path":true,"distance_feet":120,"phenomenon":"creature","appearance":"A brass raven","behavior":"It warns everyone away from the door","sounds":"A quiet chiming voice","performance_seconds":300,"trigger_sense":"audible","trigger_description":"A silver bell ringing"}}
```

Choose `object`, `creature`, or `other-visible-phenomenon`. A script can run
up to 300 seconds; use empty `sounds` for a silent performance. The caster
confirms with the ordinary spell preview or `/spell programmed-illusion
slot=6 1`. It retains separate owned jade dust worth at least 25 GP. The
script is imperceptible until activated.

The GM uses the same route with an `observation` instead of a declaration
when a real event matches the saved trigger:

```json
{"actor_id":"<caster UUID>","observation":{"event_id":"<unique actual event>","cast_id":"<implant action UUID>","point_id":"<known origin>","sense":"audible","distance_from_area_feet":30,"perceptible_from_area":true,"matches_trigger":true,"witness_sees_performance":true,"witness_hears_performance":true}}
```

Distance is from the **area**, not the caster. A staged event never creates
a sound or sight on its own. Choose **Resolve an observed trigger** or
`/spell programmed-illusion:observe-illusion-trigger 1` with no slot or
action. Activation records the authorized witness’s actual observations in
the private receipt. When the scripted duration ends, nothing is visible or
audible for ten minutes; a distinct qualifying event can activate it again
after that boundary. **Review your illusion’s current phase** reports the
caster’s saved state without replaying its performance. The game does not
generate audio or interpret scripts as instructions. Contact-based discovery
and Study remain separate.
### Agreed Glass Bottle (bounded Shatter and Fire Bolt target)

The campaign owner can POST `/rulings/glass-bottle` with `actor_id`,
`location_id`, `object_id` and profile `tiny-fragile-glass-bottle-13-2-v1`.
This confirms one previously known, visible, nonmagical, unattended scene
object with explicit AC 13 as a Tiny fragile Glass Bottle (2 HP). Its printed
capacity is 1½ pints; this adapter neither fills it nor tracks liquid. It does
not infer material, capacity, liquid contents, or hit points for other glass
objects. Shatter now damages this exact object persistently and a bottle at
zero HP no longer appears among spell targets. A second ruling cannot
replace the profile or reset HP. The damage receipt does not publish GM-only
object properties. Ordinary Shatter spell confirmation is unchanged; no general
object action, filling, spilled-liquid effects, alternate
rolled HP selector, or True Polymorph mode is supplied. #1731 remains open.

The same profile now accepts actual Fire Bolt damage and Oil target
dousing. It has no ability scores, so Oil uses the pinned automatic
failed-save rule; the source adds exactly 5 Fire only on actual damage
before the saved coating expires. Generic world data does not expose raw
object HP or coating receipts.
### Instant Summons: another character carrying the marked object

The owner can confirm an accepted physical handoff of the caster's existing
marked singleton with `POST /rulings/summons-handoff`: supply
`from_actor_id`, `to_actor_id`, `object_id`, the actors' common saved
`location_id`, and `accepted: true`. Both actors must be active, co-located,
and out of an encounter. The object must be a carried, unequipped singleton
with the caster's mark; it cannot be loaded cargo. This records the actual
item transfer, not a player request to transfer arbitrary equipment.

The caster can then use **Marked sapphires** or `/crush-summons SAPPHIRE-ID`
and confirm. This Magic action speaks the object's name, consumes the gem,
and privately reports the actual other character and current saved location
without moving the item. The spell mark ends and unrelated inscriptions stay.
This bounded branch does not infer NPC inventory, cargo, unknown carriers,
unheld stashes, in-encounter disclosure, or the separate recall effect.
### Known level Oil square

The `/rulings/oil-square` owner route (TUI `/gm oil-square FEET current|step [creature IDs]`) binds the adjudicated five-foot level square to its current location, encounter revision, and actual known membership. The declaration never consumes or ignites Oil. Initial membership is current, later declarations identify the same square; a next-step ruling may change only the walking actor's membership, never invent NPC movement. Changing current observed burning membership settles on an actual end-turn action. The server binds each ruling to its own private receipt, rejects forged/stale/replayed writes, and exposes known names only.

### Stationary Flaming Sphere placement
The owner route `/rulings/flaming-sphere` and terminal `/gm flaming-sphere FEET [contact=NUMBER] [light=NUMBER:FEET]` require an adjudicated unoccupied ground space with a clear path within 60 feet, exactly five-foot diameter. Select only actual touching flammable unworn/uncarried objects. Each optional light distance is measured from the sphere itself to a known target; unknown or conflicting geometry is not inferred. The rule itself is inert until the caster confirms their qualified spell. The isolated placement does not grant movement, forced movement, creature damage, or combat ending events.

### Ready Tinderbox fire fuel
Use the GM “Known ready fire fuel” ruling or `/gm tinderbox-fire NUMBER exposed|prepared-unexposed`. Choose a known nearby ordinary flammable object only after confirming its actual ready fuel. Confirming the rule does not ignite it. The actor separately previews and confirms `/tinderbox-fire TINDERBOX-ID`; the server derives the action timing from the latest verified rule, never from a client-selected instant ignition. Hidden, distant, attended, magical, already burning, and unqualified objects remain unavailable.

### Bullseye Lantern directional cone
Use the GM “Bullseye Lantern directional cone” ruling or `/gm bullseye NUMBER [target NUMBER ...]`. Select the actual carried lantern and known targets inside its actual directional beam; the server checks current target distances and binds the rule to the lantern and scene. Outside and unknown direction remain dark unless another source illuminates them. The ruling does not light the lantern or spend fuel. Its separate ignition and extinguishing use the normal lamp item confirmation, and its light ends with the actual fuel.

### Otherworldly Leap
An entitled Warlock of level 2 or higher who selected Otherworldly Leap may cast Jump on themself as a Bonus Action with its normal components and no spell slot. Use /spell jump:otherworldly-leap 1 and confirm. The existing Jump movement, expiry, and dismissal owners remain authoritative.

### Conjure Animals: spectral pack

To place the pack for any caster with the spell, use **Spectral pack ruling** or
`/gm pack-place FEET wolves|serpents|birds visible-clear-unoccupied` followed
by `/confirm-gm`. The GM confirms a visible, clear, unoccupied space within
60 feet and chooses the pack's appearance. Preview and confirm Conjure
Animals separately. The single Large pack is intangible and lasts while the
caster concentrates, up to ten minutes.

The caster's Strength saves have Advantage with a current measured distance
of five feet or less. If movement or another position change invalidates
the measurement, use **Measure range to current pack** or
`/gm pack-range FEET` followed by `/confirm-gm`. This records distance to the
same pack, not movement of the pack.

To move the pack, use **Move the current pack** or
`/gm pack-move TRAVEL DISTANCE visible-clear-unoccupied [NUMBER...]` followed by
`/confirm-gm`. TRAVEL is how far the pack moves (1 to 30 feet), DISTANCE is from
the caster to the destination, and the numbers name the creatures within 10 feet
of it that the caster sees. `/gm` lists them. The caster then confirms
`conjure-animals:move-pack`; the [Ranger spells](spell-cohort.md#ranger-spells)
table gives the saves and damage. The pack has no creature body and takes no
ability test or attack.

### Dimension Door: surveyed map points

Any class that has Dimension Door casts it with a level-4 or higher
slot and a Verbal Magic action, outside an encounter. It does not open a
reusable portal. Choose a player-known existing location used as a mapped
arrival point, not an entire ambiguous room or an unnamed space. As GM, record
the actual signed east/north/up displacement from the caster and verify the
precise arrival point is unoccupied and large enough. An unseen exact point
can be described by its surveyed distance and direction; seen and visualized
points likewise need exact measurements. Distances are checked against 500
feet, and co-location is never used to infer reach.

For one other controlled character, use a separate actual displacement from
the caster (within 5 feet) and independently mapped vacant location within 5
feet of the caster's arrival. Select that character in the separate **Respond as** control to accept or
decline its specific offer. The cast is unavailable until that
character accepts. Old acceptance does not apply to a changed or newly
recorded offer. Treat each destination location as the exact position the GM
surveyed; the system cannot infer room coordinates, occupancy, line of sight,
or willingness. A ruled spot must still exist, be known, and have no saved
living occupant when the spell resolves.

TUI: `/gm` lists known points, companions, and invitations. Use
`/gm dimension-door DESTINATION mapped E,N,U free [COMPANION START-E,N,U ARRIVAL END-E,N,U free]`
and `/confirm-gm` to record a map. Use `/as COMPANION /gm` to list its offers, then
`/as COMPANION /gm dimension-consent NUMBER accept|decline` and `/confirm-gm`. Then return
to the caster and preview `/spell dimension-door slot=4`. In web, use
**GM rulings → Dimension Door mapped travel**, then preview the spell from
the caster's action list. Neither ruling spends a slot or moves a character.
Cross-scene encounter turns are unavailable.

For a spell whose arrival may be blocked, select **Resolve arrival at spell
confirmation** rather than declaring the points verified vacant. For each
traveler, independently survey its precise arrival: list the existing
physical object IDs at that point, and mark completely filled only when those
objects together leave no space. An empty list explicitly means no surveyed
objects. The TUI uses `resolve:none`, `resolve:partial:ID[,ID...]`, or
`resolve:full:ID[,ID...]` instead of `free` on both arrival points. This
mode does not let the spell preview inspect living occupants or disclose
the contents of the survey.

At confirmation, a living creature occupying either point or a current,
completely filled object survey causes the spell to fail. The slot is still
spent, neither traveler moves, and each takes its own 4d6 Force damage
through the standard character damage owner. Partially filling objects do
not trigger the failure. No replacement point is chosen. The private cast
receipt records the attempt and damage without identifying what obstructed
it; public history does not include the dice or locations.

### Dispel a known Major Image

Outside encounters, an authenticated owner can authorize a clear, measured
path to one current Major Image within 120 feet. Use **Authorize known Major
Image**, or `/gm dispel-image SOURCE-ACTOR-ID CAST-ID FEET clear` followed by
`/confirm-gm`. Give the actual caster and the initial cast ID (not a movement
action ID). The actor must be the image caster or have discerned this exact
image through a confirmed interaction or Study. Merely seeing an image does
not qualify.

The ruling does not cast the spell. Preview Dispel Magic and choose **Known
Major Image effect**, then confirm that action. If the actor changes or the
image moves or ends, refresh the ruling. Only this image ends; other spell
effects, the scene and items remain. Existing creature-recipient and written
Illusory Script object targeting are unchanged. Other object or effect sources
need their own verified runtime owner.

A Major Image cast with slot 3 lasts up to ten minutes with
Concentration. Slots 4–9 last until dispelled and leave the caster's current
Concentration alone. These images keep their own cast IDs, can move only
through the existing measured Magic-action ruling, and do not gain physical
effects or a larger cube. Use the initial cast ID for a subsequent movement
or Dispel ruling, not its latest movement receipt.

### Teleportation Circle in the trusted TUI

Use this with an already-qualified caster outside an active encounter. Run
`/gm`, then `/gm circle`. This lists the current scene's registered floors
and the selected caster's known destination addresses separately. Copy the
IDs from those lists; the commands below use placeholders, not literal IDs.
The list does not reveal unlearned sigil sequences.

1. **Survey a new floor.** With an established campaign calendar, use
   `/gm circle floor PLANE X Y Z` with the measured center in feet of a
   solid, 5-foot-radius floor in the current scene. Use `/confirm-gm` to
   register it or `/cancel-gm` to discard the draft. After confirmation,
   run `/gm` and `/gm circle` again to get its floor ID. The optional
   `existing-sigil=SEQUENCE` is only for a different, already-established
   world circle verified by the GM; omit it when building a new circle.
   The TUI takes the sequence as one token.
2. **Place and cast.** Use
   `/gm circle place FLOOR-ID DESTINATION-ID FEET` with the surveyed floor
   ID, an already-known destination address on the same plane, and its
   measured distance from the caster to the surveyed floor (0 through 10
   feet). Use `/confirm-gm`, then preview
   `/spell teleportation-circle slot=5 1` (target 1 is the caster). Use
   `/confirm-spell` to cast or `/cancel-spell` to leave the spell unspent.
   The confirmed cast takes one uninterrupted minute, spends the slot and
   consumes rare inks worth at least 50 GP. The ruling itself spends none
   of those. The portal lasts one round; entering it is not supported by
   this workflow.
3. **Make the floor permanent.** Repeat placement and the paid cast on
   that same floor with the same caster. Progress counts at most once per
   campaign day, by the time the cast completes. The 365th consecutive
   qualifying day makes the floor permanent. Missing a day breaks the
   streak; extra casts on a day still cost resources but do not add progress.
4. **Observe and study.** With an eligible caster who does not know the
   sequence in the permanent circle's scene, refresh `/gm` and `/gm circle`.
   Use `/gm circle study WORLD-ID` with its permanent floor ID, then
   `/confirm-gm`. That records the observation but does not teach the sigil.
   Preview `/spell teleportation-circle:study-sigils 1` and use
   `/confirm-spell` to study for one minute without a slot or inks. The
   private receipt gives the sequence, and a fresh Circle list includes its
   address among that caster's known destinations.

If a GM confirmation is uncertain, refresh both lists and check the saved
state before repeating the ruling. If a spell confirmation is uncertain and
still pending in the TUI, retry `/confirm-spell` rather than starting a new cast.
